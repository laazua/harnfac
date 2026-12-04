package requirement

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"harnfac/internal/domain"
)

const defaultModel = "gpt-4.1-mini"
const defaultMaxTokens = 4096

const systemPrompt = `You extract software requirements into strict JSON. Return only JSON matching the schema. Do not invent confirmed facts. Mark user-stated facts as confirmed with source citing goal/user/constraint. Mark inferred facts as inferred. Mark gaps as assumptions or blocking questions. If an unknown affects architecture, scope, security, data ownership, or delivery, add a blocking question.`

const outputSchema = `{
  "project": {"name":"string","type":"web|backend|fullstack|mobile|desktop|cli|library|unknown","summary":"string"},
  "capabilities":[{"id":"kebab-case-id","name":"string","description":"string","confidence":"confirmed|inferred|assumed|unknown","source":"string"}],
  "non_functional":[{"id":"kebab-case-id","category":"string","requirement":"string","confidence":"confirmed|inferred|assumed|unknown"}],
  "rules":[{"id":"kebab-case-id","statement":"string","confidence":"confirmed|inferred|assumed|unknown"}],
  "assumptions":[{"id":"kebab-case-id","statement":"string","impact":"critical|high|medium|low"}],
  "questions":[{"id":"kebab-case-id","text":"string","blocking":true,"impact":"critical|high|medium|low"}]
}`

// Analyzer implements domain.RequirementAnalyzer using an LLM port.
type Analyzer struct {
	llm       domain.LLM
	model     string
	maxTokens int
}

// New creates a RequirementAnalyzer. Model defaults when empty.
func New(llm domain.LLM, model string) *Analyzer {
	if model == "" {
		model = defaultModel
	}
	return &Analyzer{llm: llm, model: model, maxTokens: defaultMaxTokens}
}

// Analyze converts a goal into a validated RequirementSpec.
func (a *Analyzer) Analyze(ctx context.Context, in domain.GoalInput) (domain.RequirementSpec, error) {
	if a == nil || a.llm == nil {
		return domain.RequirementSpec{}, domain.NewError(domain.CodeInvalidInput, "requirement analyzer llm is required")
	}
	if err := in.Validate(); err != nil {
		return domain.RequirementSpec{}, err
	}
	resp, err := a.llm.Complete(ctx, a.request(in))
	if err != nil {
		return domain.RequirementSpec{}, domain.WrapError(domain.CodeLLMFailure, "complete requirement prompt", err)
	}
	spec, err := parseResponse(resp.Content)
	if err != nil {
		return domain.RequirementSpec{}, err
	}
	normalize(&spec)
	if err := spec.Validate(); err != nil {
		return domain.RequirementSpec{}, err
	}
	if err := validateBusinessRules(in, spec); err != nil {
		return domain.RequirementSpec{}, err
	}
	return spec, nil
}

func (a *Analyzer) request(in domain.GoalInput) domain.LLMRequest {
	var b strings.Builder
	b.WriteString("Convert this project goal into a RequirementSpec JSON object.\n")
	b.WriteString("Goal:\n")
	b.WriteString(in.Goal)
	b.WriteString("\n")
	if in.ProjectType != "" {
		fmt.Fprintf(&b, "ProjectTypeHint: %s\n", in.ProjectType)
	}
	if in.Locale != "" {
		fmt.Fprintf(&b, "Locale: %s\n", in.Locale)
	}
	if len(in.Constraints) > 0 {
		b.WriteString("Constraints:\n")
		for _, c := range in.Constraints {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}
	b.WriteString("Rules:\n")
	b.WriteString("- Output JSON only, no markdown.\n")
	b.WriteString("- Include at least one capability.\n")
	b.WriteString("- Every capability must have id, confidence, and source.\n")
	b.WriteString("- Do not mark unconfirmed content as confirmed.\n")
	b.WriteString("- Architecture-impacting unknowns must be blocking questions.\n")
	b.WriteString("Schema:\n")
	b.WriteString(outputSchema)
	return domain.LLMRequest{
		Model:     a.model,
		System:    systemPrompt,
		Prompt:    b.String(),
		Schema:    outputSchema,
		MaxTokens: a.maxTokens,
	}
}

func parseResponse(content string) (domain.RequirementSpec, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return domain.RequirementSpec{}, domain.NewError(domain.CodeLLMFailure, "llm response is empty")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(content)))
	dec.DisallowUnknownFields()
	var spec domain.RequirementSpec
	if err := dec.Decode(&spec); err != nil {
		return domain.RequirementSpec{}, domain.WrapError(domain.CodeLLMFailure, "parse requirement response", err)
	}
	if err := ensureEOF(dec); err != nil {
		return domain.RequirementSpec{}, err
	}
	return spec, nil
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return domain.NewError(domain.CodeLLMFailure, "parse requirement response: trailing content")
	} else if !errors.Is(err, io.EOF) {
		return domain.WrapError(domain.CodeLLMFailure, "parse requirement response", err)
	}
	return nil
}

func normalize(spec *domain.RequirementSpec) {
	sort.Slice(spec.Capabilities, func(i, j int) bool { return spec.Capabilities[i].ID < spec.Capabilities[j].ID })
	sort.Slice(spec.NonFunctional, func(i, j int) bool { return spec.NonFunctional[i].ID < spec.NonFunctional[j].ID })
	sort.Slice(spec.Rules, func(i, j int) bool { return spec.Rules[i].ID < spec.Rules[j].ID })
	sort.Slice(spec.Assumptions, func(i, j int) bool { return spec.Assumptions[i].ID < spec.Assumptions[j].ID })
	sort.Slice(spec.Questions, func(i, j int) bool { return spec.Questions[i].ID < spec.Questions[j].ID })
	if len(spec.NonFunctional) == 0 {
		spec.NonFunctional = nil
	}
	if len(spec.Rules) == 0 {
		spec.Rules = nil
	}
	if len(spec.Assumptions) == 0 {
		spec.Assumptions = nil
	}
	if len(spec.Questions) == 0 {
		spec.Questions = nil
	}
}

func validateBusinessRules(in domain.GoalInput, spec domain.RequirementSpec) error {
	if len(spec.Capabilities) == 0 {
		return domain.NewError(domain.CodeValidationFailed, "requirement spec must include at least one capability")
	}
	for i, c := range spec.Capabilities {
		if err := checkConfirmedSource(fmt.Sprintf("capabilities[%d]", i), c.Confidence, c.Source); err != nil {
			return err
		}
	}
	for i, n := range spec.NonFunctional {
		if err := checkConfirmedText(fmt.Sprintf("non_functional[%d]", i), n.Confidence, n.Requirement, in); err != nil {
			return err
		}
	}
	for i, r := range spec.Rules {
		if err := checkConfirmedText(fmt.Sprintf("rules[%d]", i), r.Confidence, r.Statement, in); err != nil {
			return err
		}
	}
	if hasArchitectureUnknown(spec, in) && !hasBlockingQuestion(spec.Questions) {
		return domain.NewError(domain.CodeValidationFailed, "architecture-impacting unknowns must produce at least one blocking question")
	}
	if isVagueGoal(in.Goal) && !hasBlockingQuestion(spec.Questions) {
		return domain.NewError(domain.CodeValidationFailed, "vague goal must produce at least one blocking question")
	}
	return nil
}

func checkConfirmedSource(field string, confidence domain.Confidence, source string) error {
	if confidence != domain.ConfidenceConfirmed {
		return nil
	}
	s := strings.ToLower(strings.TrimSpace(source))
	if s == "" {
		return domain.NewError(domain.CodeValidationFailed, field+" confirmed item requires source")
	}
	for _, bad := range []string{"assum", "infer", "guess", "llm"} {
		if strings.Contains(s, bad) {
			return domain.NewError(domain.CodeValidationFailed, field+" cannot be confirmed from "+source)
		}
	}
	return nil
}

func checkConfirmedText(field string, confidence domain.Confidence, text string, in domain.GoalInput) error {
	if confidence != domain.ConfidenceConfirmed {
		return nil
	}
	if hasTextEvidence(in, text) {
		return nil
	}
	return domain.NewError(domain.CodeValidationFailed, field+" cannot be confirmed without explicit user evidence")
}

func hasTextEvidence(in domain.GoalInput, text string) bool {
	haystack := strings.ToLower(in.Goal + "\n" + strings.Join(in.Constraints, "\n"))
	tokens := evidenceTokens(text)
	if len(tokens) == 0 {
		return false
	}
	matches := 0
	for _, t := range tokens {
		if strings.Contains(haystack, t) {
			matches++
		}
	}
	if matches >= 2 {
		return true
	}
	// Allow single strong match only when the claim is mostly covered by goal/constraints.
	if matches == 1 && len(tokens) == 1 {
		return true
	}
	normalizedClaim := strings.Join(tokens, " ")
	if len([]rune(normalizedClaim)) >= 12 && strings.Contains(strings.Join(evidenceTokens(haystack), " "), normalizedClaim) {
		return true
	}
	return false
}

func evidenceTokens(text string) []string {
	stop := map[string]struct{}{
		"the": {}, "and": {}, "for": {}, "with": {}, "that": {}, "this": {}, "from": {}, "must": {},
		"should": {}, "shall": {}, "will": {}, "are": {}, "has": {}, "have": {}, "all": {}, "any": {},
		"system": {}, "application": {}, "service": {}, "support": {}, "requires": {}, "requirement": {},
	}
	parts := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 0x4e00 && r <= 0x9fff)
	})
	seen := make(map[string]struct{}, len(parts))
	var tokens []string
	for _, p := range parts {
		if len([]rune(p)) < 3 {
			continue
		}
		if _, ok := stop[p]; ok {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		tokens = append(tokens, p)
	}
	return tokens
}

func hasArchitectureUnknown(spec domain.RequirementSpec, in domain.GoalInput) bool {
	if spec.Project.Type == domain.ProjectTypeUnknown {
		return true
	}
	for _, a := range spec.Assumptions {
		if a.Impact == domain.SeverityCritical || a.Impact == domain.SeverityHigh {
			return true
		}
	}
	switch spec.Project.Type {
	case domain.ProjectTypeBackend, domain.ProjectTypeWeb, domain.ProjectTypeFullstack, domain.ProjectTypeMobile, domain.ProjectTypeDesktop:
		if !hasArchitectureSignal(spec, in) {
			return true
		}
	default:
	}
	return false
}

func hasArchitectureSignal(spec domain.RequirementSpec, in domain.GoalInput) bool {
	var b strings.Builder
	b.WriteString(in.Goal)
	b.WriteByte('\n')
	b.WriteString(strings.Join(in.Constraints, "\n"))
	b.WriteByte('\n')
	b.WriteString(spec.Project.Summary)
	b.WriteByte('\n')
	for _, a := range spec.Assumptions {
		b.WriteString(a.Statement)
		b.WriteByte('\n')
	}
	for _, q := range spec.Questions {
		b.WriteString(q.Text)
		b.WriteByte('\n')
	}
	for _, c := range spec.Capabilities {
		b.WriteString(c.Description)
		b.WriteByte('\n')
	}
	for _, n := range spec.NonFunctional {
		b.WriteString(n.Requirement)
		b.WriteByte('\n')
	}
	for _, r := range spec.Rules {
		b.WriteString(r.Statement)
		b.WriteByte('\n')
	}
	hay := strings.ToLower(b.String())
	groups := [][]string{
		{"auth", "authentication", "login", "oauth", "jwt", "permission", "鉴权", "认证", "登录"},
		{"database", "postgres", "mysql", "sqlite", "mongo", "redis", "storage", "persist", "数据库", "存储"},
		{"deploy", "deployment", "docker", "kubernetes", "k8s", "cloud", "server", "host", "infra", "部署", "服务器"},
		{"api", "rest", "grpc", "graphql", "http", "https", "endpoint", "接口", "服务"},
	}
	hits := 0
	for _, g := range groups {
		for _, kw := range g {
			if strings.Contains(hay, kw) {
				hits++
				break
			}
		}
	}
	return hits >= 1
}

func isVagueGoal(goal string) bool {
	g := strings.ToLower(strings.TrimSpace(goal))
	if g == "" {
		return true
	}
	words := strings.Fields(g)
	if len(words) <= 2 {
		return true
	}
	patterns := []string{
		"build me an app", "make an app", "build an app", "create an app",
		"build a system", "make a system", "create a system",
		"build something", "make something", "do something",
		"做个系统", "做个app", "做个应用", "随便做个", "弄个系统",
	}
	for _, p := range patterns {
		if g == p {
			return true
		}
	}
	genericOnly := true
	generic := map[string]struct{}{
		"build": {}, "make": {}, "create": {}, "develop": {}, "design": {}, "want": {}, "need": {},
		"please": {}, "for": {}, "me": {}, "a": {}, "an": {}, "the": {}, "some": {}, "simple": {},
		"new": {}, "app": {}, "application": {}, "system": {}, "platform": {}, "project": {},
		"tool": {}, "software": {}, "website": {}, "something": {}, "anything": {},
	}
	for _, w := range words {
		w = strings.Trim(w, ".,!?;:\"'()[]{}")
		if w == "" {
			continue
		}
		if _, ok := generic[w]; !ok {
			genericOnly = false
			break
		}
	}
	return genericOnly
}

func hasBlockingQuestion(qs []domain.Question) bool {
	for _, q := range qs {
		if q.Blocking {
			return true
		}
	}
	return false
}
