package architecture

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
const defaultMaxTokens = 8192

const systemPrompt = `You generate software architecture specs as strict JSON. Return only JSON. Define style, stack, components, boundaries, and decisions. Do not add capabilities not present in requirements. Record major unknowns as decisions/assumptions rationale. Do not output detailed API contracts.`

const outputSchema = `{
  "style":"string",
  "summary":"string",
  "components":[{"id":"id","name":"string","responsibility":"string"}],
  "stack":{"language":"string","frameworks":["string"],"datastore":["string"],"messaging":["string"]},
  "boundaries":[{"module_hint":"id","owns":["string"],"rationale":"string"}],
  "decisions":[{"id":"id","decision":"string","rationale":"string"}]
}`

// Designer implements domain.ArchitectureDesigner using an LLM port.
type Designer struct {
	llm       domain.LLM
	model     string
	maxTokens int
}

// New creates an ArchitectureDesigner.
func New(llm domain.LLM, model string) *Designer {
	if model == "" {
		model = defaultModel
	}
	return &Designer{llm: llm, model: model, maxTokens: defaultMaxTokens}
}

// Design converts a RequirementSpec into a validated ArchitectureSpec.
func (d *Designer) Design(ctx context.Context, in domain.RequirementSpec) (domain.ArchitectureSpec, error) {
	if d == nil || d.llm == nil {
		return domain.ArchitectureSpec{}, domain.NewError(domain.CodeInvalidInput, "architecture designer llm is required")
	}
	if err := in.Validate(); err != nil {
		return domain.ArchitectureSpec{}, err
	}
	resp, err := d.llm.Complete(ctx, d.request(in))
	if err != nil {
		return domain.ArchitectureSpec{}, domain.WrapError(domain.CodeLLMFailure, "complete architecture prompt", err)
	}
	spec, err := parseResponse(resp.Content)
	if err != nil {
		return domain.ArchitectureSpec{}, err
	}
	normalize(&spec)
	if err := spec.Validate(); err != nil {
		return domain.ArchitectureSpec{}, err
	}
	if err := validateBusinessRules(in, spec); err != nil {
		return domain.ArchitectureSpec{}, err
	}
	return spec, nil
}

func (d *Designer) request(in domain.RequirementSpec) domain.LLMRequest {
	reqJSON, _ := json.Marshal(in)
	var b strings.Builder
	b.WriteString("Convert this RequirementSpec into an ArchitectureSpec JSON object.\n")
	b.WriteString("RequirementSpec:\n")
	b.Write(reqJSON)
	b.WriteString("\nRules:\n")
	b.WriteString("- Output JSON only, no markdown.\n")
	b.WriteString("- Include stack, components, boundaries, and decisions.\n")
	b.WriteString("- Every capability must be covered by at least one component or boundary; mention capability id in responsibility/rationale.\n")
	b.WriteString("- Do not add core capabilities not present in requirements.\n")
	b.WriteString("- Record major unknowns as decisions with rationale.\n")
	b.WriteString("- Do not output detailed API contracts.\n")
	b.WriteString("Schema:\n")
	b.WriteString(outputSchema)
	return domain.LLMRequest{Model: d.model, System: systemPrompt, Prompt: b.String(), Schema: outputSchema, MaxTokens: d.maxTokens}
}

func parseResponse(content string) (domain.ArchitectureSpec, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return domain.ArchitectureSpec{}, domain.NewError(domain.CodeLLMFailure, "llm response is empty")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(content)))
	dec.DisallowUnknownFields()
	var spec domain.ArchitectureSpec
	if err := dec.Decode(&spec); err != nil {
		return domain.ArchitectureSpec{}, domain.WrapError(domain.CodeLLMFailure, "parse architecture response", err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return domain.ArchitectureSpec{}, domain.NewError(domain.CodeLLMFailure, "parse architecture response: trailing content")
	} else if !errors.Is(err, io.EOF) {
		return domain.ArchitectureSpec{}, domain.WrapError(domain.CodeLLMFailure, "parse architecture response", err)
	}
	return spec, nil
}

func normalize(spec *domain.ArchitectureSpec) {
	sort.Slice(spec.Components, func(i, j int) bool { return spec.Components[i].ID < spec.Components[j].ID })
	sort.Slice(spec.Boundaries, func(i, j int) bool { return spec.Boundaries[i].ModuleHint < spec.Boundaries[j].ModuleHint })
	sort.Slice(spec.Decisions, func(i, j int) bool { return spec.Decisions[i].ID < spec.Decisions[j].ID })
	sort.Strings(spec.Stack.Frameworks)
	sort.Strings(spec.Stack.Datastore)
	sort.Strings(spec.Stack.Messaging)
	if len(spec.Stack.Frameworks) == 0 {
		spec.Stack.Frameworks = nil
	}
	if len(spec.Stack.Datastore) == 0 {
		spec.Stack.Datastore = nil
	}
	if len(spec.Stack.Messaging) == 0 {
		spec.Stack.Messaging = nil
	}
	if len(spec.Decisions) == 0 {
		spec.Decisions = nil
	}
}

func validateBusinessRules(in domain.RequirementSpec, spec domain.ArchitectureSpec) error {
	if len(spec.Decisions) == 0 {
		return domain.NewError(domain.CodeValidationFailed, "architecture spec must include decisions")
	}
	for _, cap := range in.Capabilities {
		if !capabilityCovered(cap, spec) {
			return domain.NewError(domain.CodeValidationFailed, fmt.Sprintf("capability %q is not covered by components or boundaries", cap.ID))
		}
	}
	return nil
}

func capabilityCovered(cap domain.Capability, spec domain.ArchitectureSpec) bool {
	id := strings.ToLower(cap.ID)
	name := strings.ToLower(cap.Name)
	for _, c := range spec.Components {
		text := strings.ToLower(c.ID + " " + c.Name + " " + c.Responsibility)
		if strings.Contains(text, id) || (name != "" && strings.Contains(text, name)) {
			return true
		}
	}
	for _, b := range spec.Boundaries {
		text := strings.ToLower(b.ModuleHint + " " + b.Rationale + " " + strings.Join(b.Owns, " "))
		if strings.Contains(text, id) || (name != "" && strings.Contains(text, name)) {
			return true
		}
	}
	for _, d := range spec.Decisions {
		text := strings.ToLower(d.ID + " " + d.Decision + " " + d.Rationale)
		if strings.Contains(text, id) || (name != "" && strings.Contains(text, name)) {
			return true
		}
	}
	return false
}
