package contract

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

const systemPrompt = `You generate contract artifacts as strict JSON. Return only JSON matching the schema. Do not invent frozen status. Reference global schema names for schemas. Ensure every module provide has a contract entry and every reference is resolvable.`

const outputSchema = `{
  "version":"1.0.0",
  "global_schema":"global-schema.yaml",
  "modules":[{"module":"id","version":"1.0.0","status":"draft|under_review|approved|deprecated","provides":[{"id":"id","kind":"api|event|data","description":"string"}],"consumes":[{"module":"id","interface":"id","type":"compile|contract|runtime"}],"owns":["Entity"],"emits":["event-id"],"accepts":["event-id"],"constraints":["string"],"acceptance":["string"]}],
  "apis":[{"id":"id","module":"id","method":"GET|POST|PUT|PATCH|DELETE","path":"/path","request_schema":"Schema","response_schema":"Schema","errors":["ERR"]}],
  "events":[{"id":"id","producer":"id","consumers":["id"],"version":"1.0.0","schema":"Schema","delivery":"sync|async","idempotent":true}],
  "errors":[{"code":"UPPER_SNAKE","http_status":400,"retryable":false,"description":"string"}],
  "security":{"authentication":"string","authorization":"string","secrets":["string"],"sensitive_data":["string"]}
}`

var knownSchemaEntities = map[string]struct{}{
	"APIContract": {}, "AgentPlan": {}, "AgentTeam": {}, "ArchitectureDecision": {}, "ArchitectureSpec": {},
	"Artifact": {}, "Assumption": {}, "Boundary": {}, "BusinessRule": {}, "Capability": {},
	"Component": {}, "ContractSet": {}, "DataFlow": {}, "DataFlowGraph": {}, "DependencyEdge": {},
	"DependencyGraph": {}, "DependencyNode": {}, "DependencyRef": {}, "ErrorContract": {}, "EventContract": {},
	"ExecutionBatch": {}, "ExecutionPlan": {}, "Finding": {}, "GoalInput": {}, "HarnessDraft": {},
	"HarnessPackage": {}, "InterfaceRef": {}, "LLMRequest": {}, "LLMResponse": {}, "Module": {},
	"ModuleContract": {}, "ModuleMap": {}, "NonFunctionalRequirement": {}, "Options": {}, "PackageManifest": {},
	"ProjectProfile": {}, "QualityScore": {}, "Question": {}, "RequirementSpec": {}, "ResourceBudget": {},
	"SecurityContract": {}, "TechnologyStack": {}, "ValidationReport": {},
}

// Designer implements domain.ContractDesigner using an LLM port.
type Designer struct {
	llm       domain.LLM
	model     string
	maxTokens int
}

// New creates a ContractDesigner. Model defaults when empty.
func New(llm domain.LLM, model string) *Designer {
	if model == "" {
		model = defaultModel
	}
	return &Designer{llm: llm, model: model, maxTokens: defaultMaxTokens}
}

// Design converts a ModuleMap into a validated ContractSet.
func (d *Designer) Design(ctx context.Context, in domain.ModuleMap) (domain.ContractSet, error) {
	if d == nil || d.llm == nil {
		return domain.ContractSet{}, domain.NewError(domain.CodeInvalidInput, "contract designer llm is required")
	}
	if err := in.Validate(); err != nil {
		return domain.ContractSet{}, err
	}
	resp, err := d.llm.Complete(ctx, d.request(in))
	if err != nil {
		return domain.ContractSet{}, domain.WrapError(domain.CodeLLMFailure, "complete contract prompt", err)
	}
	set, err := parseResponse(resp.Content)
	if err != nil {
		return domain.ContractSet{}, err
	}
	normalize(&set)
	if err := set.Validate(); err != nil {
		return domain.ContractSet{}, err
	}
	if err := validateBusinessRules(in, set); err != nil {
		return domain.ContractSet{}, err
	}
	return set, nil
}

func (d *Designer) request(in domain.ModuleMap) domain.LLMRequest {
	modulesJSON, _ := json.Marshal(in)
	var b strings.Builder
	b.WriteString("Convert this ModuleMap into a ContractSet JSON object.\n")
	b.WriteString("ModuleMap:\n")
	b.Write(modulesJSON)
	b.WriteString("\nRules:\n")
	b.WriteString("- Output JSON only, no markdown.\n")
	b.WriteString("- Every module in ModuleMap must have a ModuleContract.\n")
	b.WriteString("- Every provides interface must appear in ModuleContract.provides and have an API/Event entry when kind is api/event.\n")
	b.WriteString("- All schema/module/event references must resolve.\n")
	b.WriteString("- API method+path must be unique.\n")
	b.WriteString("- No data ownership conflicts.\n")
	b.WriteString("- Initial module contract status must not be frozen.\n")
	b.WriteString("- Use global schema names for schemas; do not duplicate public data structures.\n")
	b.WriteString("Schema:\n")
	b.WriteString(outputSchema)
	return domain.LLMRequest{
		Model:     d.model,
		System:    systemPrompt,
		Prompt:    b.String(),
		Schema:    outputSchema,
		MaxTokens: d.maxTokens,
	}
}

func parseResponse(content string) (domain.ContractSet, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return domain.ContractSet{}, domain.NewError(domain.CodeLLMFailure, "llm response is empty")
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(content)))
	dec.DisallowUnknownFields()
	var set domain.ContractSet
	if err := dec.Decode(&set); err != nil {
		return domain.ContractSet{}, domain.WrapError(domain.CodeLLMFailure, "parse contract response", err)
	}
	if err := ensureEOF(dec); err != nil {
		return domain.ContractSet{}, err
	}
	return set, nil
}

func ensureEOF(dec *json.Decoder) error {
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return domain.NewError(domain.CodeLLMFailure, "parse contract response: trailing content")
	} else if !errors.Is(err, io.EOF) {
		return domain.WrapError(domain.CodeLLMFailure, "parse contract response", err)
	}
	return nil
}

func normalize(set *domain.ContractSet) {
	sort.Slice(set.Modules, func(i, j int) bool { return set.Modules[i].Module < set.Modules[j].Module })
	for i := range set.Modules {
		m := &set.Modules[i]
		sort.Slice(m.Provides, func(a, b int) bool { return m.Provides[a].ID < m.Provides[b].ID })
		sort.Slice(m.Consumes, func(a, b int) bool {
			if m.Consumes[a].Module != m.Consumes[b].Module {
				return m.Consumes[a].Module < m.Consumes[b].Module
			}
			return m.Consumes[a].Interface < m.Consumes[b].Interface
		})
		sort.Strings(m.Owns)
		sort.Strings(m.Emits)
		sort.Strings(m.Accepts)
		sort.Strings(m.Constraints)
		sort.Strings(m.Acceptance)
		if len(m.Consumes) == 0 {
			m.Consumes = nil
		}
		if len(m.Emits) == 0 {
			m.Emits = nil
		}
		if len(m.Accepts) == 0 {
			m.Accepts = nil
		}
	}
	sort.Slice(set.APIs, func(i, j int) bool { return set.APIs[i].ID < set.APIs[j].ID })
	for i := range set.APIs {
		sort.Strings(set.APIs[i].Errors)
	}
	sort.Slice(set.Events, func(i, j int) bool { return set.Events[i].ID < set.Events[j].ID })
	for i := range set.Events {
		sort.Strings(set.Events[i].Consumers)
	}
	sort.Slice(set.Errors, func(i, j int) bool { return set.Errors[i].Code < set.Errors[j].Code })
	if len(set.APIs) == 0 {
		set.APIs = nil
	}
	if len(set.Events) == 0 {
		set.Events = nil
	}
	if len(set.Errors) == 0 {
		set.Errors = nil
	}
}

func validateBusinessRules(in domain.ModuleMap, set domain.ContractSet) error {
	byModule := make(map[string]domain.Module, len(in.Modules))
	for _, m := range in.Modules {
		byModule[m.ID] = m
	}
	contractByModule := make(map[string]domain.ModuleContract, len(set.Modules))
	for _, c := range set.Modules {
		if c.Status == domain.ModuleStatusFrozen {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module contract %q must not be frozen initially", c.Module))
		}
		contractByModule[c.Module] = c
	}
	for _, m := range in.Modules {
		c, ok := contractByModule[m.ID]
		if !ok {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q missing module contract", m.ID))
		}
		if !sameStringSet(m.Owns, c.Owns) {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q contract owns must match module map", m.ID))
		}
		provides := make(map[string]domain.InterfaceRef, len(c.Provides))
		for _, p := range c.Provides {
			provides[p.ID] = p
		}
		for _, p := range m.Provides {
			cp, ok := provides[p.ID]
			if !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q provide %q missing from contract", m.ID, p.ID))
			}
			if cp.Kind != p.Kind {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q provide %q kind mismatch", m.ID, p.ID))
			}
		}
	}
	for _, c := range set.Modules {
		if _, ok := byModule[c.Module]; !ok {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("contract references unknown module %q from module map", c.Module))
		}
	}
	allowedSchemas := make(map[string]struct{}, len(knownSchemaEntities))
	for k := range knownSchemaEntities {
		allowedSchemas[k] = struct{}{}
	}
	for _, c := range set.Modules {
		for _, own := range c.Owns {
			allowedSchemas[own] = struct{}{}
		}
	}
	providedByModule := make(map[string]map[string]struct{}, len(set.Modules))
	for _, c := range set.Modules {
		m := make(map[string]struct{}, len(c.Provides))
		for _, p := range c.Provides {
			m[p.ID] = struct{}{}
		}
		providedByModule[c.Module] = m
	}
	errorCodes := make(map[string]struct{}, len(set.Errors))
	for _, e := range set.Errors {
		errorCodes[e.Code] = struct{}{}
	}
	apiIDs := make(map[string]struct{}, len(set.APIs))
	for _, a := range set.APIs {
		apiIDs[a.ID] = struct{}{}
	}
	eventIDs := make(map[string]struct{}, len(set.Events))
	for _, e := range set.Events {
		eventIDs[e.ID] = struct{}{}
	}
	for i, a := range set.APIs {
		if a.RequestSchema != "" {
			if _, ok := allowedSchemas[a.RequestSchema]; !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("apis[%d].request_schema %q is not resolvable", i, a.RequestSchema))
			}
		}
		if _, ok := allowedSchemas[a.ResponseSchema]; !ok {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("apis[%d].response_schema %q is not resolvable", i, a.ResponseSchema))
		}
		for _, code := range a.Errors {
			if _, ok := errorCodes[code]; !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("apis[%d].errors references unknown error code %q", i, code))
			}
		}
		if provides, ok := providedByModule[a.Module]; ok {
			if _, ok := provides[a.ID]; !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("APIContract %q not declared in module %q provides", a.ID, a.Module))
			}
		}
	}
	for i, e := range set.Events {
		if _, ok := allowedSchemas[e.Schema]; !ok {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("events[%d].schema %q is not resolvable", i, e.Schema))
		}
		if provides, ok := providedByModule[e.Producer]; ok {
			if _, ok := provides[e.ID]; !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("EventContract %q not declared in module %q provides", e.ID, e.Producer))
			}
		}
	}
	for _, c := range set.Modules {
		for _, p := range c.Provides {
			switch p.Kind {
			case domain.InterfaceAPI:
				if _, ok := apiIDs[p.ID]; !ok {
					return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("api provide %q missing APIContract", p.ID))
				}
				for _, api := range set.APIs {
					if api.ID == p.ID && api.Module != c.Module {
						return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("api provide %q owned by %q but APIContract.module is %q", p.ID, c.Module, api.Module))
					}
				}
			case domain.InterfaceEvent:
				if _, ok := eventIDs[p.ID]; !ok {
					return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("event provide %q missing EventContract", p.ID))
				}
				for _, ev := range set.Events {
					if ev.ID == p.ID && ev.Producer != c.Module {
						return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("event provide %q owned by %q but EventContract.producer is %q", p.ID, c.Module, ev.Producer))
					}
				}
			}
		}
		for i, dep := range c.Consumes {
			provides, ok := providedByModule[dep.Module]
			if !ok {
				continue
			}
			if _, ok := provides[dep.Interface]; !ok {
				return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q consumes[%d] references interface %q not provided by %q", c.Module, i, dep.Interface, dep.Module))
			}
		}
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]struct{}, len(a))
	for _, v := range a {
		set[v] = struct{}{}
	}
	for _, v := range b {
		if _, ok := set[v]; !ok {
			return false
		}
	}
	return true
}
