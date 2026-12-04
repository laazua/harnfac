package module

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

const systemPrompt = `You decompose architecture into business-capability modules as strict JSON. Return only JSON. Split by business boundaries, not technical layers. Each module must have unique responsibility, owns, provides, deliverables, acceptance.`

const outputSchema = `{
  "modules":[{"id":"id","responsibility":"string","scope":["capability-id"],"owns":["Entity"],"provides":[{"id":"id","kind":"api|event|data","description":"string"}],"consumes":[{"module":"id","interface":"id","type":"compile|contract|runtime"}],"dependencies":["id"],"deliverables":["string"],"acceptance":["string"]}]
}`

// Decomposer implements domain.ModuleDecomposer using an LLM port.
type Decomposer struct {
	llm       domain.LLM
	model     string
	maxTokens int
}

// New creates a ModuleDecomposer.
func New(llm domain.LLM, model string) *Decomposer {
	if model == "" {
		model = defaultModel
	}
	return &Decomposer{llm: llm, model: model, maxTokens: defaultMaxTokens}
}

// Decompose converts an ArchitectureSpec into a validated ModuleMap.
func (d *Decomposer) Decompose(ctx context.Context, req domain.RequirementSpec, arch domain.ArchitectureSpec) (domain.ModuleMap, error) {
	if d == nil || d.llm == nil {
		return domain.ModuleMap{}, domain.NewError(domain.CodeInvalidInput, "module decomposer llm is required")
	}
	if err := req.Validate(); err != nil {
		return domain.ModuleMap{}, err
	}
	if err := arch.Validate(); err != nil {
		return domain.ModuleMap{}, err
	}
	resp, err := d.llm.Complete(ctx, d.request(req, arch))
	if err != nil {
		return domain.ModuleMap{}, domain.WrapError(domain.CodeLLMFailure, "complete module prompt", err)
	}
	out, err := parseResponse(resp.Content)
	if err != nil {
		return domain.ModuleMap{}, err
	}
	normalize(&out)
	if err := out.Validate(); err != nil {
		return domain.ModuleMap{}, err
	}
	if err := out.ValidateCoverage(req); err != nil {
		return domain.ModuleMap{}, err
	}
	if err := validateBusinessRules(out); err != nil {
		return domain.ModuleMap{}, err
	}
	return out, nil
}

func (d *Decomposer) request(req domain.RequirementSpec, arch domain.ArchitectureSpec) domain.LLMRequest {
	archJSON, _ := json.Marshal(arch)
	reqJSON, _ := json.Marshal(req)
	var p strings.Builder
	p.WriteString("Convert this architecture into a ModuleMap JSON object.\nRequirementSpec:\n")
	p.Write(reqJSON)
	p.WriteString("\nArchitectureSpec:\n")
	p.Write(archJSON)
	p.WriteString("\nRules:\n")
	p.WriteString("- Output JSON only, no markdown.\n")
	p.WriteString("- Split by business boundaries, not technical layers.\n")
	p.WriteString("- Each module must have unique id, responsibility, scope, owns, provides, deliverables, acceptance.\n")
	p.WriteString("- Every capability in RequirementSpec must be mapped to at least one module scope.\n")
	p.WriteString("- No duplicate data ownership.\n")
	p.WriteString("- Module count driven by business boundaries.\n")
	p.WriteString("Schema:\n")
	p.WriteString(outputSchema)
	return domain.LLMRequest{Model: d.model, System: systemPrompt, Prompt: p.String(), Schema: outputSchema, MaxTokens: d.maxTokens}
}

func parseResponse(content string) (domain.ModuleMap, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return domain.ModuleMap{}, domain.NewError(domain.CodeLLMFailure, "llm response is empty")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(content)))
	dec.DisallowUnknownFields()
	var out domain.ModuleMap
	if err := dec.Decode(&out); err != nil {
		return domain.ModuleMap{}, domain.WrapError(domain.CodeLLMFailure, "parse module response", err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return domain.ModuleMap{}, domain.NewError(domain.CodeLLMFailure, "parse module response: trailing content")
	} else if !errors.Is(err, io.EOF) {
		return domain.ModuleMap{}, domain.WrapError(domain.CodeLLMFailure, "parse module response", err)
	}
	return out, nil
}

func normalize(out *domain.ModuleMap) {
	sort.Slice(out.Modules, func(i, j int) bool { return out.Modules[i].ID < out.Modules[j].ID })
	for i := range out.Modules {
		m := &out.Modules[i]
		sort.Strings(m.Scope)
		sort.Strings(m.Owns)
		sort.Strings(m.Dependencies)
		sort.Strings(m.Deliverables)
		sort.Strings(m.Acceptance)
		sort.Slice(m.Provides, func(a, b int) bool { return m.Provides[a].ID < m.Provides[b].ID })
		sort.Slice(m.Consumes, func(a, b int) bool {
			if m.Consumes[a].Module != m.Consumes[b].Module {
				return m.Consumes[a].Module < m.Consumes[b].Module
			}
			return m.Consumes[a].Interface < m.Consumes[b].Interface
		})
		if len(m.Consumes) == 0 {
			m.Consumes = nil
		}
		if len(m.Dependencies) == 0 {
			m.Dependencies = nil
		}
	}
}

func validateBusinessRules(out domain.ModuleMap) error {
	seenResp := map[string]struct{}{}
	for _, m := range out.Modules {
		r := strings.ToLower(strings.TrimSpace(m.Responsibility))
		if _, ok := seenResp[r]; ok {
			return domain.NewError(domain.CodeValidationFailed, fmt.Sprintf("duplicate module responsibility %q", m.Responsibility))
		}
		seenResp[r] = struct{}{}
	}
	return nil
}
