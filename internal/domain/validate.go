package domain

import (
	"fmt"
	"math"
	"path"
	"reflect"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	idPattern        = regexp.MustCompile(`^[a-z][a-z0-9.-]{1,63}$`)
	versionPattern   = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	batchPattern     = regexp.MustCompile(`^B[0-9]+$`)
	errorCodePattern = regexp.MustCompile(`^[A-Z][A-Z0-9_]{2,63}$`)
)

func contractf(format string, args ...any) error {
	return Errorf(CodeContractViolation, format, args...)
}

func invalidf(format string, args ...any) error {
	return Errorf(CodeInvalidInput, format, args...)
}

func requireText(field, value string, code Code) error {
	if strings.TrimSpace(value) == "" {
		return Errorf(code, "%s is required", field)
	}
	return nil
}

func requireID(field, value string) error {
	if !idPattern.MatchString(value) {
		return contractf("%s %q must match %s", field, value, idPattern.String())
	}
	return nil
}

func requireVersion(field, value string) error {
	if !versionPattern.MatchString(value) {
		return contractf("%s %q must be a semantic version", field, value)
	}
	return nil
}

func requireList(field string, values []string) error {
	if len(values) == 0 {
		return contractf("%s must not be empty", field)
	}
	seen := make(map[string]struct{}, len(values))
	for i, value := range values {
		if strings.TrimSpace(value) == "" {
			return contractf("%s[%d] must not be empty", field, i)
		}
		if _, ok := seen[value]; ok {
			return contractf("%s contains duplicate %q", field, value)
		}
		seen[value] = struct{}{}
	}
	return nil
}

func requireUnique(field string, values []string) error {
	seen := make(map[string]struct{}, len(values))
	for i, value := range values {
		if strings.TrimSpace(value) == "" {
			return contractf("%s[%d] must not be empty", field, i)
		}
		if _, ok := seen[value]; ok {
			return contractf("%s contains duplicate %q", field, value)
		}
		seen[value] = struct{}{}
	}
	return nil
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]struct{}, len(a))
	for _, value := range a {
		set[value] = struct{}{}
	}
	for _, value := range b {
		if _, ok := set[value]; !ok {
			return false
		}
	}
	return true
}

// Validate checks the natural-language goal at the trust boundary.
func (g GoalInput) Validate() error {
	if strings.TrimSpace(g.Goal) == "" {
		return invalidf("goal is required")
	}
	if utf8.RuneCountInString(g.Goal) > 20000 {
		return invalidf("goal exceeds 20000 characters")
	}
	if g.ProjectType != "" && !g.ProjectType.Valid() {
		return invalidf("project_type %q is not supported", g.ProjectType)
	}
	if g.Locale != "" && strings.TrimSpace(g.Locale) == "" {
		return invalidf("locale must not be blank when provided")
	}
	return nil
}

// Validate checks pipeline options.
func (o Options) Validate() error {
	if strings.TrimSpace(o.OutDir) == "" {
		return invalidf("out_dir is required")
	}
	if o.MaxParallel < 0 || o.MaxParallel > 8 {
		return invalidf("max_parallel must be 0 or between 1 and 8")
	}
	return nil
}

// Validate checks a project profile.
func (p ProjectProfile) Validate() error {
	if err := requireText("project.name", p.Name, CodeContractViolation); err != nil {
		return err
	}
	if !p.Type.Valid() {
		return contractf("project.type %q is not supported", p.Type)
	}
	return requireText("project.summary", p.Summary, CodeContractViolation)
}

// Validate checks the requirement specification.
func (r RequirementSpec) Validate() error {
	if err := r.Project.Validate(); err != nil {
		return fmt.Errorf("project: %w", err)
	}
	if len(r.Capabilities) == 0 {
		return contractf("capabilities must not be empty")
	}
	seen := make(map[string]struct{}, len(r.Capabilities))
	for i, capability := range r.Capabilities {
		field := fmt.Sprintf("capabilities[%d]", i)
		if err := requireID(field+".id", capability.ID); err != nil {
			return err
		}
		if _, ok := seen[capability.ID]; ok {
			return contractf("capabilities contains duplicate id %q", capability.ID)
		}
		seen[capability.ID] = struct{}{}
		if err := requireText(field+".name", capability.Name, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText(field+".description", capability.Description, CodeContractViolation); err != nil {
			return err
		}
		if !capability.Confidence.Valid() {
			return contractf("%s.confidence %q is not supported", field, capability.Confidence)
		}
		if err := requireText(field+".source", capability.Source, CodeContractViolation); err != nil {
			return err
		}
	}
	nfrSeen := make(map[string]struct{}, len(r.NonFunctional))
	for i, item := range r.NonFunctional {
		field := fmt.Sprintf("non_functional[%d]", i)
		if err := requireID(field+".id", item.ID); err != nil {
			return err
		}
		if _, ok := nfrSeen[item.ID]; ok {
			return contractf("non_functional contains duplicate id %q", item.ID)
		}
		nfrSeen[item.ID] = struct{}{}
		if err := requireText(field+".category", item.Category, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText(field+".requirement", item.Requirement, CodeContractViolation); err != nil {
			return err
		}
		if !item.Confidence.Valid() {
			return contractf("%s.confidence %q is not supported", field, item.Confidence)
		}
	}
	ruleSeen := make(map[string]struct{}, len(r.Rules))
	for i, rule := range r.Rules {
		field := fmt.Sprintf("rules[%d]", i)
		if err := requireID(field+".id", rule.ID); err != nil {
			return err
		}
		if _, ok := ruleSeen[rule.ID]; ok {
			return contractf("rules contains duplicate id %q", rule.ID)
		}
		ruleSeen[rule.ID] = struct{}{}
		if err := requireText(field+".statement", rule.Statement, CodeContractViolation); err != nil {
			return err
		}
		if !rule.Confidence.Valid() {
			return contractf("%s.confidence %q is not supported", field, rule.Confidence)
		}
	}
	assumptionSeen := make(map[string]struct{}, len(r.Assumptions))
	for i, assumption := range r.Assumptions {
		field := fmt.Sprintf("assumptions[%d]", i)
		if err := requireID(field+".id", assumption.ID); err != nil {
			return err
		}
		if _, ok := assumptionSeen[assumption.ID]; ok {
			return contractf("assumptions contains duplicate id %q", assumption.ID)
		}
		assumptionSeen[assumption.ID] = struct{}{}
		if err := requireText(field+".statement", assumption.Statement, CodeContractViolation); err != nil {
			return err
		}
		if !assumption.Impact.Valid() {
			return contractf("%s.impact %q is not supported", field, assumption.Impact)
		}
	}
	questionSeen := make(map[string]struct{}, len(r.Questions))
	for i, question := range r.Questions {
		field := fmt.Sprintf("questions[%d]", i)
		if err := requireID(field+".id", question.ID); err != nil {
			return err
		}
		if _, ok := questionSeen[question.ID]; ok {
			return contractf("questions contains duplicate id %q", question.ID)
		}
		questionSeen[question.ID] = struct{}{}
		if err := requireText(field+".text", question.Text, CodeContractViolation); err != nil {
			return err
		}
		if !question.Impact.Valid() {
			return contractf("%s.impact %q is not supported", field, question.Impact)
		}
	}
	return nil
}

// Validate checks the architecture specification.
func (a ArchitectureSpec) Validate() error {
	if err := requireText("architecture.style", a.Style, CodeContractViolation); err != nil {
		return err
	}
	if err := requireText("architecture.summary", a.Summary, CodeContractViolation); err != nil {
		return err
	}
	if len(a.Components) == 0 {
		return contractf("components must not be empty")
	}
	componentSeen := make(map[string]struct{}, len(a.Components))
	for i, component := range a.Components {
		field := fmt.Sprintf("components[%d]", i)
		if err := requireID(field+".id", component.ID); err != nil {
			return err
		}
		if _, ok := componentSeen[component.ID]; ok {
			return contractf("components contains duplicate id %q", component.ID)
		}
		componentSeen[component.ID] = struct{}{}
		if err := requireText(field+".name", component.Name, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText(field+".responsibility", component.Responsibility, CodeContractViolation); err != nil {
			return err
		}
	}
	if err := requireText("stack.language", a.Stack.Language, CodeContractViolation); err != nil {
		return err
	}
	if len(a.Boundaries) == 0 {
		return contractf("boundaries must not be empty")
	}
	for i, boundary := range a.Boundaries {
		field := fmt.Sprintf("boundaries[%d]", i)
		if err := requireID(field+".module_hint", boundary.ModuleHint); err != nil {
			return err
		}
		if err := requireList(field+".owns", boundary.Owns); err != nil {
			return err
		}
		if err := requireText(field+".rationale", boundary.Rationale, CodeContractViolation); err != nil {
			return err
		}
	}
	decisionSeen := make(map[string]struct{}, len(a.Decisions))
	for i, decision := range a.Decisions {
		field := fmt.Sprintf("decisions[%d]", i)
		if err := requireID(field+".id", decision.ID); err != nil {
			return err
		}
		if _, ok := decisionSeen[decision.ID]; ok {
			return contractf("decisions contains duplicate id %q", decision.ID)
		}
		decisionSeen[decision.ID] = struct{}{}
		if err := requireText(field+".decision", decision.Decision, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText(field+".rationale", decision.Rationale, CodeContractViolation); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks module boundaries, data ownership, and acceptance criteria.
func (m ModuleMap) Validate() error {
	if len(m.Modules) == 0 {
		return contractf("modules must not be empty")
	}
	moduleSeen := make(map[string]struct{}, len(m.Modules))
	owners := make(map[string]string)
	for i, module := range m.Modules {
		field := fmt.Sprintf("modules[%d]", i)
		if err := requireID(field+".id", module.ID); err != nil {
			return err
		}
		if _, ok := moduleSeen[module.ID]; ok {
			return contractf("modules contains duplicate id %q", module.ID)
		}
		moduleSeen[module.ID] = struct{}{}
		if err := requireText(field+".responsibility", module.Responsibility, CodeContractViolation); err != nil {
			return err
		}
		if err := requireList(field+".scope", module.Scope); err != nil {
			return err
		}
		for j, capabilityID := range module.Scope {
			if err := requireID(fmt.Sprintf("%s.scope[%d]", field, j), capabilityID); err != nil {
				return err
			}
		}
		if err := requireList(field+".owns", module.Owns); err != nil {
			return err
		}
		for _, entity := range module.Owns {
			if previous, ok := owners[entity]; ok {
				return contractf("data %q has multiple owners: %s and %s", entity, previous, module.ID)
			}
			owners[entity] = module.ID
		}
		if len(module.Provides) == 0 {
			return contractf("%s.provides must not be empty", field)
		}
		provided := make(map[string]struct{}, len(module.Provides))
		for j, ref := range module.Provides {
			refField := fmt.Sprintf("%s.provides[%d]", field, j)
			if err := requireID(refField+".id", ref.ID); err != nil {
				return err
			}
			if _, ok := provided[ref.ID]; ok {
				return contractf("%s.provides contains duplicate id %q", field, ref.ID)
			}
			provided[ref.ID] = struct{}{}
			if !ref.Kind.Valid() {
				return contractf("%s.kind %q is not supported", refField, ref.Kind)
			}
			if err := requireText(refField+".description", ref.Description, CodeContractViolation); err != nil {
				return err
			}
		}
		for j, ref := range module.Consumes {
			refField := fmt.Sprintf("%s.consumes[%d]", field, j)
			if err := requireID(refField+".module", ref.Module); err != nil {
				return err
			}
			if err := requireID(refField+".interface", ref.Interface); err != nil {
				return err
			}
			if !ref.Type.Valid() {
				return contractf("%s.type %q is not supported", refField, ref.Type)
			}
			if ref.Module == module.ID {
				return contractf("%s must not consume itself", refField)
			}
		}
		if err := requireUnique(field+".dependencies", module.Dependencies); err != nil {
			return err
		}
		for _, dependency := range module.Dependencies {
			if dependency == module.ID {
				return contractf("%s.dependencies must not include itself", field)
			}
		}
		if err := requireList(field+".deliverables", module.Deliverables); err != nil {
			return err
		}
		if err := requireList(field+".acceptance", module.Acceptance); err != nil {
			return err
		}
	}
	for i, module := range m.Modules {
		for _, dependency := range module.Dependencies {
			if _, ok := moduleSeen[dependency]; !ok {
				return contractf("modules[%d] depends on unknown module %q", i, dependency)
			}
		}
		for j, ref := range module.Consumes {
			if _, ok := moduleSeen[ref.Module]; !ok {
				return contractf("modules[%d].consumes[%d] references unknown module %q", i, j, ref.Module)
			}
		}
	}
	return nil
}

// ValidateCoverage ensures every capability is mapped to at least one module.
// Module.Scope entries are capability IDs.
func (m ModuleMap) ValidateCoverage(req RequirementSpec) error {
	mapped := make(map[string]struct{})
	for _, module := range m.Modules {
		for _, capabilityID := range module.Scope {
			mapped[capabilityID] = struct{}{}
		}
	}
	for _, capability := range req.Capabilities {
		if _, ok := mapped[capability.ID]; !ok {
			return contractf("capability %q is not mapped to any module scope", capability.ID)
		}
	}
	return nil
}

// Validate checks one module contract.
func (c ModuleContract) Validate() error {
	if err := requireID("module", c.Module); err != nil {
		return err
	}
	if err := requireVersion("version", c.Version); err != nil {
		return err
	}
	if !c.Status.Valid() {
		return contractf("status %q is not supported", c.Status)
	}
	if len(c.Provides) == 0 {
		return contractf("module contract %q provides must not be empty", c.Module)
	}
	provided := make(map[string]struct{}, len(c.Provides))
	for i, ref := range c.Provides {
		if err := requireID(fmt.Sprintf("provides[%d].id", i), ref.ID); err != nil {
			return err
		}
		if _, ok := provided[ref.ID]; ok {
			return contractf("module contract %q provides duplicate id %q", c.Module, ref.ID)
		}
		provided[ref.ID] = struct{}{}
		if !ref.Kind.Valid() {
			return contractf("provides[%d].kind %q is not supported", i, ref.Kind)
		}
	}
	for i, ref := range c.Consumes {
		if err := requireID(fmt.Sprintf("consumes[%d].module", i), ref.Module); err != nil {
			return err
		}
		if err := requireID(fmt.Sprintf("consumes[%d].interface", i), ref.Interface); err != nil {
			return err
		}
		if !ref.Type.Valid() {
			return contractf("consumes[%d].type %q is not supported", i, ref.Type)
		}
		if ref.Module == c.Module {
			return contractf("module contract %q must not consume itself", c.Module)
		}
	}
	if err := requireList("owns", c.Owns); err != nil {
		return err
	}
	if err := requireUnique("emits", c.Emits); err != nil {
		return err
	}
	if err := requireUnique("accepts", c.Accepts); err != nil {
		return err
	}
	if err := requireList("constraints", c.Constraints); err != nil {
		return err
	}
	return requireList("acceptance", c.Acceptance)
}

// Validate checks contract completeness and references.
func (c ContractSet) Validate() error {
	if err := requireVersion("contracts.version", c.Version); err != nil {
		return err
	}
	if err := requireText("contracts.global_schema", c.GlobalSchema, CodeContractViolation); err != nil {
		return err
	}
	if len(c.Modules) == 0 {
		return contractf("contracts.modules must not be empty")
	}
	moduleSet := make(map[string]struct{}, len(c.Modules))
	owners := make(map[string]string)
	for i, contract := range c.Modules {
		field := fmt.Sprintf("contracts.modules[%d]", i)
		if err := contract.Validate(); err != nil {
			return fmt.Errorf("%s: %w", field, err)
		}
		if _, ok := moduleSet[contract.Module]; ok {
			return contractf("contracts.modules contains duplicate module %q", contract.Module)
		}
		moduleSet[contract.Module] = struct{}{}
		for _, entity := range contract.Owns {
			if previous, ok := owners[entity]; ok {
				return contractf("contracts give data %q multiple owners: %s and %s", entity, previous, contract.Module)
			}
			owners[entity] = contract.Module
		}
	}
	apiSeen := make(map[string]struct{}, len(c.APIs))
	routeSeen := make(map[string]string, len(c.APIs))
	for i, api := range c.APIs {
		field := fmt.Sprintf("contracts.apis[%d]", i)
		if err := requireID(field+".id", api.ID); err != nil {
			return err
		}
		if _, ok := apiSeen[api.ID]; ok {
			return contractf("contracts.apis contains duplicate id %q", api.ID)
		}
		apiSeen[api.ID] = struct{}{}
		if err := requireID(field+".module", api.Module); err != nil {
			return err
		}
		if _, ok := moduleSet[api.Module]; !ok {
			return contractf("%s references unknown module %q", field, api.Module)
		}
		if !api.Method.Valid() {
			return contractf("%s.method %q is not supported", field, api.Method)
		}
		if !strings.HasPrefix(api.Path, "/") {
			return contractf("%s.path must start with /", field)
		}
		route := string(api.Method) + " " + api.Path
		if previous, ok := routeSeen[route]; ok {
			return contractf("contracts.apis contains duplicate route %q in %s and %s", route, previous, api.ID)
		}
		routeSeen[route] = api.ID
		if err := requireText(field+".response_schema", api.ResponseSchema, CodeContractViolation); err != nil {
			return err
		}
	}
	eventSeen := make(map[string]struct{}, len(c.Events))
	for i, event := range c.Events {
		field := fmt.Sprintf("contracts.events[%d]", i)
		if err := requireID(field+".id", event.ID); err != nil {
			return err
		}
		if _, ok := eventSeen[event.ID]; ok {
			return contractf("contracts.events contains duplicate id %q", event.ID)
		}
		eventSeen[event.ID] = struct{}{}
		if err := requireID(field+".producer", event.Producer); err != nil {
			return err
		}
		if _, ok := moduleSet[event.Producer]; !ok {
			return contractf("%s references unknown producer %q", field, event.Producer)
		}
		if err := requireList(field+".consumers", event.Consumers); err != nil {
			return err
		}
		for _, consumer := range event.Consumers {
			if _, ok := moduleSet[consumer]; !ok {
				return contractf("%s references unknown consumer %q", field, consumer)
			}
		}
		if err := requireVersion(field+".version", event.Version); err != nil {
			return err
		}
		if err := requireText(field+".schema", event.Schema, CodeContractViolation); err != nil {
			return err
		}
		if !event.Delivery.Valid() {
			return contractf("%s.delivery %q is not supported", field, event.Delivery)
		}
	}
	errorSeen := make(map[string]struct{}, len(c.Errors))
	for i, item := range c.Errors {
		field := fmt.Sprintf("contracts.errors[%d]", i)
		if !errorCodePattern.MatchString(item.Code) {
			return contractf("%s.code %q must match %s", field, item.Code, errorCodePattern.String())
		}
		if _, ok := errorSeen[item.Code]; ok {
			return contractf("contracts.errors contains duplicate code %q", item.Code)
		}
		errorSeen[item.Code] = struct{}{}
		if item.HTTPStatus < 100 || item.HTTPStatus > 599 {
			return contractf("%s.http_status must be between 100 and 599", field)
		}
		if err := requireText(field+".description", item.Description, CodeContractViolation); err != nil {
			return err
		}
	}
	for i, contract := range c.Modules {
		for j, eventID := range contract.Emits {
			if _, ok := eventSeen[eventID]; !ok {
				return contractf("contracts.modules[%d].emits[%d] references unknown event %q", i, j, eventID)
			}
		}
		for j, eventID := range contract.Accepts {
			if _, ok := eventSeen[eventID]; !ok {
				return contractf("contracts.modules[%d].accepts[%d] references unknown event %q", i, j, eventID)
			}
		}
	}
	if c.Security != nil {
		if err := requireText("contracts.security.authentication", c.Security.Authentication, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText("contracts.security.authorization", c.Security.Authorization, CodeContractViolation); err != nil {
			return err
		}
		if err := requireList("contracts.security.secrets", c.Security.Secrets); err != nil {
			return err
		}
	}
	return nil
}

func validateBatches(batches []ExecutionBatch) error {
	if len(batches) == 0 {
		return contractf("batches must not be empty")
	}
	seenID := make(map[string]struct{}, len(batches))
	seenModule := make(map[string]string)
	for i, batch := range batches {
		field := fmt.Sprintf("batches[%d]", i)
		if !batchPattern.MatchString(batch.ID) {
			return contractf("%s.id %q must match %s", field, batch.ID, batchPattern.String())
		}
		if _, ok := seenID[batch.ID]; ok {
			return contractf("batches contains duplicate id %q", batch.ID)
		}
		seenID[batch.ID] = struct{}{}
		if len(batch.Modules) == 0 {
			return contractf("%s.modules must not be empty", field)
		}
		for j, module := range batch.Modules {
			if err := requireID(fmt.Sprintf("%s.modules[%d]", field, j), module); err != nil {
				return err
			}
			if previous, ok := seenModule[module]; ok {
				return contractf("module %q appears in both %s and %s", module, previous, batch.ID)
			}
			seenModule[module] = batch.ID
		}
		if err := requireList(field+".entry", batch.Entry); err != nil {
			return err
		}
		if err := requireList(field+".exit", batch.Exit); err != nil {
			return err
		}
		if err := requireUnique(field+".fixtures", batch.Fixtures); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks the development dependency graph, including acyclicity and
// batch ordering. Same-batch dependencies are allowed only for contract
// dependencies backed by fixtures.
func (g DependencyGraph) Validate() error {
	if len(g.Nodes) == 0 {
		return contractf("nodes must not be empty")
	}
	nodeSet := make(map[string]struct{}, len(g.Nodes))
	for i, node := range g.Nodes {
		field := fmt.Sprintf("nodes[%d]", i)
		if err := requireID(field+".id", node.ID); err != nil {
			return err
		}
		if _, ok := nodeSet[node.ID]; ok {
			return contractf("nodes contains duplicate id %q", node.ID)
		}
		nodeSet[node.ID] = struct{}{}
		if node.Level < 0 {
			return contractf("%s.level must not be negative", field)
		}
	}
	edgeSeen := make(map[string]struct{}, len(g.Edges))
	adjacency := make(map[string][]string, len(g.Nodes))
	for i, edge := range g.Edges {
		field := fmt.Sprintf("edges[%d]", i)
		if _, ok := nodeSet[edge.Module]; !ok {
			return contractf("%s references unknown module %q", field, edge.Module)
		}
		if _, ok := nodeSet[edge.DependsOn]; !ok {
			return contractf("%s references unknown dependency %q", field, edge.DependsOn)
		}
		if edge.Module == edge.DependsOn {
			return contractf("%s must not depend on itself", field)
		}
		if !edge.Type.Valid() {
			return contractf("%s.type %q is not supported", field, edge.Type)
		}
		if err := requireText(field+".reason", edge.Reason, CodeContractViolation); err != nil {
			return err
		}
		key := edge.Module + "\x00" + edge.DependsOn
		if _, ok := edgeSeen[key]; ok {
			return contractf("edges contains duplicate %q -> %q", edge.Module, edge.DependsOn)
		}
		edgeSeen[key] = struct{}{}
		adjacency[edge.DependsOn] = append(adjacency[edge.DependsOn], edge.Module)
	}
	if err := validateBatches(g.Batches); err != nil {
		return fmt.Errorf("batches: %w", err)
	}
	batchIndex := make(map[string]int, len(nodeSet))
	for i, batch := range g.Batches {
		for _, module := range batch.Modules {
			if _, ok := nodeSet[module]; !ok {
				return contractf("batch %s contains module %q missing from nodes", batch.ID, module)
			}
			batchIndex[module] = i
		}
	}
	if len(batchIndex) != len(nodeSet) {
		return contractf("batch modules do not cover all nodes")
	}
	for _, edge := range g.Edges {
		fromIndex, fromOK := batchIndex[edge.Module]
		toIndex, toOK := batchIndex[edge.DependsOn]
		if !fromOK || !toOK {
			continue
		}
		if fromIndex < toIndex {
			return contractf("module %q is scheduled before its dependency %q", edge.Module, edge.DependsOn)
		}
		if fromIndex == toIndex && edge.Type != DependencyContract {
			return contractf("same-batch dependency %q -> %q must be a contract dependency", edge.Module, edge.DependsOn)
		}
		// Fixtures are opaque strings (paths, globs, or descriptions); mapping a
		// fixture to its module is semantic and belongs to dependency-engine.
		// shortcut: same-batch only requires a non-empty fixture list until the
		// fixture-to-module mapping is structured, revisit in T-005/AT-03.
		if fromIndex == toIndex && len(g.Batches[fromIndex].Fixtures) == 0 {
			return contractf("same-batch dependency %q -> %q requires a fixture in batch %s", edge.Module, edge.DependsOn, g.Batches[fromIndex].ID)
		}
	}
	if cycle := findCycle(g.Nodes, adjacency); len(cycle) > 0 {
		return contractf("dependency cycle: %s", strings.Join(cycle, " -> "))
	}
	return nil
}

func findCycle(nodes []DependencyNode, adjacency map[string][]string) []string {
	state := make(map[string]int, len(nodes))
	stack := make([]string, 0, len(nodes))
	var cycle []string
	var visit func(string) bool
	visit = func(node string) bool {
		state[node] = 1
		stack = append(stack, node)
		for _, next := range adjacency[node] {
			switch state[next] {
			case 0:
				if visit(next) {
					return true
				}
			case 1:
				start := 0
				for i, item := range stack {
					if item == next {
						start = i
						break
					}
				}
				cycle = append(append([]string(nil), stack[start:]...), next)
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[node] = 2
		return false
	}
	for _, node := range nodes {
		if state[node.ID] == 0 && visit(node.ID) {
			return cycle
		}
	}
	return nil
}

// Validate checks an execution plan in isolation.
func (p ExecutionPlan) Validate() error {
	return validateBatches(p.Batches)
}

// Validate checks the runtime data flow graph.
func (g DataFlowGraph) Validate() error {
	seen := make(map[string]struct{}, len(g.Flows))
	for i, flow := range g.Flows {
		field := fmt.Sprintf("flows[%d]", i)
		if err := requireText(field+".id", flow.ID, CodeContractViolation); err != nil {
			return err
		}
		if _, ok := seen[flow.ID]; ok {
			return contractf("flows contains duplicate id %q", flow.ID)
		}
		seen[flow.ID] = struct{}{}
		if err := requireID(field+".from_module", flow.FromModule); err != nil {
			return err
		}
		if err := requireID(field+".to_module", flow.ToModule); err != nil {
			return err
		}
		if flow.FromModule == flow.ToModule {
			return contractf("%s must not flow to itself", field)
		}
		if err := requireText(field+".artifact", flow.Artifact, CodeContractViolation); err != nil {
			return err
		}
		if err := requireText(field+".protocol", flow.Protocol, CodeContractViolation); err != nil {
			return err
		}
		if !flow.Delivery.Valid() {
			return contractf("%s.delivery %q is not supported", field, flow.Delivery)
		}
		if err := requireText(field+".schema", flow.Schema, CodeContractViolation); err != nil {
			return err
		}
	}
	return nil
}

// Validate checks the agent team plan.
func (a AgentPlan) Validate() error {
	if len(a.Teams) == 0 {
		return contractf("teams must not be empty")
	}
	if err := requireList("profiles", a.Profiles); err != nil {
		return err
	}
	profiles := make(map[string]struct{}, len(a.Profiles))
	for _, p := range a.Profiles {
		if err := requireText("profiles", p, CodeContractViolation); err != nil {
			return err
		}
		profiles[p] = struct{}{}
	}
	teamSeen := make(map[string]struct{}, len(a.Teams))
	for i, team := range a.Teams {
		field := fmt.Sprintf("teams[%d]", i)
		if err := requireID(field+".id", team.ID); err != nil {
			return err
		}
		if _, ok := teamSeen[team.ID]; ok {
			return contractf("teams contains duplicate id %q", team.ID)
		}
		teamSeen[team.ID] = struct{}{}
		if err := requireList(field+".modules", team.Modules); err != nil {
			return err
		}
		for _, module := range team.Modules {
			if err := requireID(field+".modules", module); err != nil {
				return err
			}
		}
		if len(team.Roles) < 2 {
			return contractf("%s.roles must contain at least two roles", field)
		}
		if err := requireUnique(field+".roles", team.Roles); err != nil {
			return err
		}
		hasGen, hasEval := false, false
		for _, role := range team.Roles {
			if _, ok := profiles[role]; !ok {
				return contractf("%s.roles references unknown profile %q", field, role)
			}
			if role == "generator" {
				hasGen = true
			}
			if role == "evaluator" {
				hasEval = true
			}
		}
		if !hasGen || !hasEval {
			return contractf("%s.roles must include generator and evaluator", field)
		}
		if team.Budget.MaxContextTokens <= 0 {
			return contractf("%s.budget.max_context_tokens must be positive", field)
		}
		if team.Budget.MaxFixRounds <= 0 {
			return contractf("%s.budget.max_fix_rounds must be positive", field)
		}
		if team.Budget.MaxWallClockMinutes <= 0 {
			return contractf("%s.budget.max_wall_clock_minutes must be positive", field)
		}
	}
	return requireText("permissions", a.Permissions, CodeContractViolation)
}

func validateQualityScore(score QualityScore) error {
	if math.IsNaN(score.Total) || math.IsInf(score.Total, 0) || score.Total < 0 || score.Total > 100 {
		return contractf("score.total must be between 0 and 100")
	}
	if len(score.Dimensions) != len(QualityDimensions) {
		return contractf("score.dimensions must contain exactly %d dimensions", len(QualityDimensions))
	}
	for _, dimension := range QualityDimensions {
		value, ok := score.Dimensions[dimension]
		if !ok {
			return contractf("score.dimensions is missing %q", dimension)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 100 {
			return contractf("score.dimensions[%q] must be between 0 and 100", dimension)
		}
	}
	return nil
}

// Validate checks the validation report and prevents passing with high severity
// findings.
func (r ValidationReport) Validate() error {
	if r.CheckedAt.IsZero() {
		return contractf("checked_at is required")
	}
	if err := validateQualityScore(r.Score); err != nil {
		return err
	}
	seen := make(map[string]struct{}, len(r.Findings))
	for i, finding := range r.Findings {
		field := fmt.Sprintf("findings[%d]", i)
		if err := requireText(field+".id", finding.ID, CodeContractViolation); err != nil {
			return err
		}
		if _, ok := seen[finding.ID]; ok {
			return contractf("findings contains duplicate id %q", finding.ID)
		}
		seen[finding.ID] = struct{}{}
		if !finding.Severity.Valid() {
			return contractf("%s.severity %q is not supported", field, finding.Severity)
		}
		for _, value := range []struct {
			name  string
			value string
		}{
			{"criterion", finding.Criterion},
			{"expected", finding.Expected},
			{"actual", finding.Actual},
			{"evidence", finding.Evidence},
		} {
			if err := requireText(field+"."+value.name, value.value, CodeContractViolation); err != nil {
				return err
			}
		}
		if r.Passed && (finding.Severity == SeverityCritical || finding.Severity == SeverityHigh) {
			return contractf("passed report must not contain %s finding %q", finding.Severity, finding.ID)
		}
	}
	return nil
}

// Validate checks a package artifact path and metadata. Paths must be relative
// and must not escape the package root.
func (a Artifact) Validate() error {
	if err := requireText("artifact.path", a.Path, CodeContractViolation); err != nil {
		return err
	}
	if err := requireText("artifact.media_type", a.MediaType, CodeContractViolation); err != nil {
		return err
	}
	if strings.ContainsRune(a.Path, '\\') {
		return contractf("artifact.path %q must use forward slashes", a.Path)
	}
	if path.IsAbs(a.Path) {
		return contractf("artifact.path %q must be relative", a.Path)
	}
	cleaned := path.Clean(a.Path)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return contractf("artifact.path %q escapes the package root", a.Path)
	}
	return nil
}

// Validate checks a generated package.
func (p HarnessPackage) Validate() error {
	if err := requireText("manifest.schema_version", p.Manifest.SchemaVersion, CodeContractViolation); err != nil {
		return err
	}
	if err := requireID("manifest.project_id", p.Manifest.ProjectID); err != nil {
		return err
	}
	if p.Manifest.GeneratedAt.IsZero() {
		return contractf("manifest.generated_at is required")
	}
	if err := requireText("manifest.source_hash", p.Manifest.SourceHash, CodeContractViolation); err != nil {
		return err
	}
	if math.IsNaN(p.Manifest.QualityScore) || p.Manifest.QualityScore < 0 || p.Manifest.QualityScore > 100 {
		return contractf("manifest.quality_score must be between 0 and 100")
	}
	if len(p.Files) == 0 {
		return contractf("files must not be empty")
	}
	seen := make(map[string]struct{}, len(p.Files))
	for i, file := range p.Files {
		if err := file.Validate(); err != nil {
			return fmt.Errorf("files[%d]: %w", i, err)
		}
		cleaned := path.Clean(file.Path)
		if _, ok := seen[cleaned]; ok {
			return contractf("files contains duplicate path %q", cleaned)
		}
		seen[cleaned] = struct{}{}
	}
	return nil
}

// Validate checks the complete draft and cross-phase invariants.
func (d HarnessDraft) Validate() error {
	if err := d.Project.Validate(); err != nil {
		return fmt.Errorf("project: %w", err)
	}
	if err := d.Requirement.Validate(); err != nil {
		return fmt.Errorf("requirement: %w", err)
	}
	if d.Requirement.Project.Name != d.Project.Name || d.Requirement.Project.Type != d.Project.Type {
		return contractf("project and requirement.project must describe the same project")
	}
	if err := d.Architecture.Validate(); err != nil {
		return fmt.Errorf("architecture: %w", err)
	}
	if err := d.Modules.Validate(); err != nil {
		return fmt.Errorf("modules: %w", err)
	}
	if err := d.Modules.ValidateCoverage(d.Requirement); err != nil {
		return fmt.Errorf("modules: %w", err)
	}
	if err := d.Contracts.Validate(); err != nil {
		return fmt.Errorf("contracts: %w", err)
	}
	if err := d.DependencyGraph.Validate(); err != nil {
		return fmt.Errorf("dependency_graph: %w", err)
	}
	if err := d.ExecutionPlan.Validate(); err != nil {
		return fmt.Errorf("execution_plan: %w", err)
	}
	if !reflect.DeepEqual(d.DependencyGraph.Batches, d.ExecutionPlan.Batches) {
		return contractf("dependency_graph.batches and execution_plan.batches must match")
	}
	if err := d.DataFlowGraph.Validate(); err != nil {
		return fmt.Errorf("data_flow_graph: %w", err)
	}
	if err := d.AgentPlan.Validate(); err != nil {
		return fmt.Errorf("agent_plan: %w", err)
	}
	moduleSet := make(map[string]struct{}, len(d.Modules.Modules))
	for _, module := range d.Modules.Modules {
		moduleSet[module.ID] = struct{}{}
	}
	contractSet := make(map[string]ModuleContract, len(d.Contracts.Modules))
	for _, contract := range d.Contracts.Modules {
		contractSet[contract.Module] = contract
	}
	for module := range moduleSet {
		if _, ok := contractSet[module]; !ok {
			return contractf("module %q has no contract", module)
		}
	}
	for module := range contractSet {
		if _, ok := moduleSet[module]; !ok {
			return contractf("contract references module %q missing from module map", module)
		}
	}
	for _, module := range d.Modules.Modules {
		contract := contractSet[module.ID]
		if !sameStringSet(module.Owns, contract.Owns) {
			return contractf("module %q ownership does not match its contract", module.ID)
		}
	}
	for i, flow := range d.DataFlowGraph.Flows {
		if _, ok := moduleSet[flow.FromModule]; !ok {
			return contractf("flows[%d] references unknown source module %q", i, flow.FromModule)
		}
		if _, ok := moduleSet[flow.ToModule]; !ok {
			return contractf("flows[%d] references unknown target module %q", i, flow.ToModule)
		}
	}
	for i, event := range d.Contracts.Events {
		if _, ok := moduleSet[event.Producer]; !ok {
			return contractf("events[%d] references unknown producer %q", i, event.Producer)
		}
		for _, consumer := range event.Consumers {
			if _, ok := moduleSet[consumer]; !ok {
				return contractf("events[%d] references unknown consumer %q", i, consumer)
			}
		}
	}
	covered := make(map[string]struct{}, len(d.AgentPlan.Teams))
	for i, team := range d.AgentPlan.Teams {
		for _, module := range team.Modules {
			if _, ok := moduleSet[module]; !ok {
				return contractf("teams[%d] references unknown module %q", i, module)
			}
			covered[module] = struct{}{}
		}
	}
	for module := range moduleSet {
		if _, ok := covered[module]; !ok {
			return contractf("module %q is not assigned to any agent team", module)
		}
	}
	graphNodes := make(map[string]struct{}, len(d.DependencyGraph.Nodes))
	for _, node := range d.DependencyGraph.Nodes {
		graphNodes[node.ID] = struct{}{}
		if _, ok := moduleSet[node.ID]; !ok {
			return contractf("dependency graph node %q is missing from module map", node.ID)
		}
	}
	for module := range moduleSet {
		if _, ok := graphNodes[module]; !ok {
			return contractf("module %q is missing from dependency graph", module)
		}
	}
	return nil
}

// Validate checks a workspace request.
func (r WorkspaceRequest) Validate() error {
	if err := requireID("workspace_request.project_id", r.ProjectID); err != nil {
		return err
	}
	if err := requireID("workspace_request.task_id", r.TaskID); err != nil {
		return err
	}
	if err := requireText("workspace_request.base_dir", r.BaseDir, CodeInvalidInput); err != nil {
		return err
	}
	if strings.ContainsRune(r.BaseDir, '\\') {
		return invalidf("workspace_request.base_dir %q must use forward slashes", r.BaseDir)
	}
	cleaned := path.Clean(r.BaseDir)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return invalidf("workspace_request.base_dir %q escapes root", r.BaseDir)
	}
	if r.Branch != "" && strings.TrimSpace(r.Branch) == "" {
		return invalidf("workspace_request.branch must not be blank when set")
	}
	return nil
}

// Validate checks a prepared workspace.
func (w Workspace) Validate() error {
	if err := requireID("workspace.workspace_id", w.WorkspaceID); err != nil {
		return err
	}
	if err := requireID("workspace.project_id", w.ProjectID); err != nil {
		return err
	}
	if err := requireID("workspace.task_id", w.TaskID); err != nil {
		return err
	}
	if err := requireText("workspace.path", w.Path, CodeContractViolation); err != nil {
		return err
	}
	if !w.Status.Valid() {
		return contractf("workspace.status %q is invalid", w.Status)
	}
	if w.CreatedAt.IsZero() {
		return contractf("workspace.created_at is required")
	}
	if w.CleanupPolicy != "" && strings.TrimSpace(w.CleanupPolicy) == "" {
		return contractf("workspace.cleanup_policy must not be blank when set")
	}
	return nil
}

// Validate checks an agent run request.
func (r AgentRunRequest) Validate() error {
	if err := requireID("agent_run_request.run_id", r.RunID); err != nil {
		return err
	}
	if err := requireID("agent_run_request.task_id", r.TaskID); err != nil {
		return err
	}
	if err := requireID("agent_run_request.agent_id", r.AgentID); err != nil {
		return err
	}
	if err := requireID("agent_run_request.workspace_id", r.WorkspaceID); err != nil {
		return err
	}
	if err := requireText("agent_run_request.workspace_path", r.WorkspacePath, CodeInvalidInput); err != nil {
		return err
	}
	if strings.ContainsRune(r.WorkspacePath, '\\') {
		return invalidf("agent_run_request.workspace_path %q must use forward slashes", r.WorkspacePath)
	}
	cleanedWS := path.Clean(r.WorkspacePath)
	if cleanedWS == ".." || strings.HasPrefix(cleanedWS, "../") {
		return invalidf("agent_run_request.workspace_path %q escapes root", r.WorkspacePath)
	}
	if len(r.Command) == 0 && strings.TrimSpace(r.Prompt) == "" {
		return invalidf("agent_run_request requires command or prompt")
	}
	if len(r.Command) > 0 && strings.TrimSpace(r.Prompt) != "" {
		return invalidf("agent_run_request command and prompt are mutually exclusive")
	}
	for i, arg := range r.Command {
		if strings.TrimSpace(arg) == "" {
			return invalidf("agent_run_request.command[%d] must not be empty", i)
		}
	}
	if problem := taskOutputPathProblem(r.OutputPath); problem != "" {
		return invalidf("agent_run_request.output_path %q %s", r.OutputPath, problem)
	}
	if r.MaxTokens < 0 {
		return invalidf("agent_run_request.max_tokens must be >= 0")
	}
	if r.TimeoutSeconds < 0 {
		return invalidf("agent_run_request.timeout_seconds must be >= 0")
	}
	return nil
}

// taskOutputPathProblem returns why an optional workspace-relative path is unsafe.
func taskOutputPathProblem(p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	if strings.ContainsRune(p, '\\') {
		return "must use forward slashes"
	}
	if path.IsAbs(p) {
		return "must be relative"
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "escapes workspace"
	}
	return ""
}

// Validate checks an agent run status.
func (s AgentRunStatus) Validate() error {
	if err := requireID("agent_run_status.run_id", s.RunID); err != nil {
		return err
	}
	if err := requireID("agent_run_status.task_id", s.TaskID); err != nil {
		return err
	}
	if !s.Status.Valid() {
		return contractf("agent_run_status.status %q is invalid", s.Status)
	}
	if s.ExitCode != nil && *s.ExitCode < 0 {
		return contractf("agent_run_status.exit_code must be >= 0")
	}
	if s.Status.Terminal() && s.FinishedAt.IsZero() {
		return contractf("agent_run_status.finished_at is required for terminal status %q", s.Status)
	}
	if s.LogPath != "" {
		if strings.ContainsRune(s.LogPath, '\\') {
			return contractf("agent_run_status.log_path %q must use forward slashes", s.LogPath)
		}
		cleaned := path.Clean(s.LogPath)
		if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
			return contractf("agent_run_status.log_path %q escapes root", s.LogPath)
		}
	}
	return nil
}

// Validate checks an approval request.
func (r ApprovalRequest) Validate() error {
	if err := requireID("approval_request.approval_id", r.ApprovalID); err != nil {
		return err
	}
	if err := requireID("approval_request.run_id", r.RunID); err != nil {
		return err
	}
	if err := requireText("approval_request.reason", r.Reason, CodeContractViolation); err != nil {
		return err
	}
	if !r.Status.Valid() {
		return contractf("approval_request.status %q is invalid", r.Status)
	}
	if r.RequestedAt.IsZero() {
		return contractf("approval_request.requested_at is required")
	}
	if r.Status != ApprovalStatusPending && r.DecidedAt.IsZero() {
		return contractf("approval_request.decided_at is required for status %q", r.Status)
	}
	return nil
}

// Validate checks an audit event.
func (e AuditEvent) Validate() error {
	if err := requireID("audit_event.event_id", e.EventID); err != nil {
		return err
	}
	if e.RunID != "" {
		if err := requireID("audit_event.run_id", e.RunID); err != nil {
			return err
		}
	}
	if e.TaskID != "" {
		if err := requireID("audit_event.task_id", e.TaskID); err != nil {
			return err
		}
	}
	if err := requireText("audit_event.type", e.Type, CodeContractViolation); err != nil {
		return err
	}
	if err := requireText("audit_event.actor", e.Actor, CodeContractViolation); err != nil {
		return err
	}
	if e.Timestamp.IsZero() {
		return contractf("audit_event.timestamp is required")
	}
	return nil
}

// Validate checks an orchestration request.
func (r OrchestrationRequest) Validate() error {
	if err := requireID("orchestration_request.project_id", r.ProjectID); err != nil {
		return err
	}
	if err := requireText("orchestration_request.plan_path", r.PlanPath, CodeInvalidInput); err != nil {
		return err
	}
	if r.MaxParallel < 0 {
		return invalidf("orchestration_request.max_parallel must be >= 0")
	}
	return nil
}

// Validate checks an orchestration report.
func (r OrchestrationReport) Validate() error {
	if err := requireID("orchestration_report.project_id", r.ProjectID); err != nil {
		return err
	}
	if !r.Status.Valid() {
		return contractf("orchestration_report.status %q is invalid", r.Status)
	}
	if err := requireText("orchestration_report.audit_log_path", r.AuditLogPath, CodeContractViolation); err != nil {
		return err
	}
	for i, run := range r.Runs {
		if err := run.Validate(); err != nil {
			return fmt.Errorf("runs[%d]: %w", i, err)
		}
	}
	for i, approval := range r.Approvals {
		if err := approval.Validate(); err != nil {
			return fmt.Errorf("approvals[%d]: %w", i, err)
		}
	}
	return nil
}

// Validate checks a single orchestration task.
func (t OrchestrationTask) Validate() error {
	if err := requireID("orchestration_task.id", t.ID); err != nil {
		return err
	}
	for i, dep := range t.DependsOn {
		if err := requireID(fmt.Sprintf("orchestration_task.depends_on[%d]", i), dep); err != nil {
			return err
		}
		if dep == t.ID {
			return contractf("orchestration_task %q depends on itself", t.ID)
		}
	}
	if err := requireID("orchestration_task.agent_id", t.AgentID); err != nil {
		return err
	}
	if len(t.Command) == 0 && strings.TrimSpace(t.Prompt) == "" {
		return contractf("orchestration_task %q requires command or prompt", t.ID)
	}
	if len(t.Command) > 0 && strings.TrimSpace(t.Prompt) != "" {
		return contractf("orchestration_task %q command and prompt are mutually exclusive", t.ID)
	}
	for i, arg := range t.Command {
		if strings.TrimSpace(arg) == "" {
			return contractf("orchestration_task %q command[%d] must not be empty", t.ID, i)
		}
	}
	if problem := taskOutputPathProblem(t.OutputPath); problem != "" {
		return contractf("orchestration_task %q output_path %q %s", t.ID, t.OutputPath, problem)
	}
	if t.MaxAttempts < 0 {
		return contractf("orchestration_task %q max_attempts must be >= 0", t.ID)
	}
	if t.TimeoutSeconds < 0 {
		return contractf("orchestration_task %q timeout_seconds must be >= 0", t.ID)
	}
	return nil
}

// Validate checks an orchestration plan: unique IDs, known dependencies, no cycles.
func (p OrchestrationPlan) Validate() error {
	if err := requireID("orchestration_plan.project_id", p.ProjectID); err != nil {
		return err
	}
	if len(p.Tasks) == 0 {
		return contractf("orchestration_plan.tasks must not be empty")
	}
	byID := make(map[string]OrchestrationTask, len(p.Tasks))
	for i, task := range p.Tasks {
		if err := task.Validate(); err != nil {
			return fmt.Errorf("tasks[%d]: %w", i, err)
		}
		if _, ok := byID[task.ID]; ok {
			return contractf("orchestration_plan contains duplicate task %q", task.ID)
		}
		byID[task.ID] = task
	}
	indegree := make(map[string]int, len(p.Tasks))
	children := make(map[string][]string, len(p.Tasks))
	for id := range byID {
		indegree[id] = 0
	}
	for _, task := range p.Tasks {
		for _, dep := range task.DependsOn {
			if _, ok := byID[dep]; !ok {
				return contractf("orchestration_task %q depends on unknown task %q", task.ID, dep)
			}
			indegree[task.ID]++
			children[dep] = append(children[dep], task.ID)
		}
	}
	queue := make([]string, 0, len(p.Tasks))
	for id, deg := range indegree {
		if deg == 0 {
			queue = append(queue, id)
		}
	}
	visited := 0
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		visited++
		for _, child := range children[id] {
			indegree[child]--
			if indegree[child] == 0 {
				queue = append(queue, child)
			}
		}
	}
	if visited != len(p.Tasks) {
		return contractf("orchestration_plan contains a dependency cycle")
	}
	return nil
}
