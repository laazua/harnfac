package validation

import (
	"context"
	"fmt"
	"sort"
	"time"

	"harnfac/internal/domain"
)

var weights = map[string]float64{
	domain.DimensionRequirementCoverage:          20,
	domain.DimensionModuleBoundaryQuality:        15,
	domain.DimensionContractCompleteness:         20,
	domain.DimensionDataFlowConsistency:          15,
	domain.DimensionDependencyAndParallelism:     10,
	domain.DimensionAgentCapabilityMatching:      10,
	domain.DimensionTestabilityAndRecoverability: 10,
}

// Validator implements domain.HarnessValidator deterministically.
type Validator struct {
	now func() time.Time
}

// New creates a HarnessValidator.
func New() *Validator {
	return &Validator{now: func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }}
}

// NewWithNow creates a HarnessValidator with a deterministic clock.
func NewWithNow(now func() time.Time) *Validator {
	if now == nil {
		now = func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }
	}
	return &Validator{now: now}
}

// Validate evaluates a HarnessDraft and returns a ValidationReport.
func (v *Validator) Validate(ctx context.Context, draft domain.HarnessDraft) (domain.ValidationReport, error) {
	if err := ctx.Err(); err != nil {
		return domain.ValidationReport{}, domain.WrapError(domain.CodeInvalidInput, "validate harness draft", err)
	}
	if v == nil {
		v = New()
	}
	findings := make([]domain.Finding, 0)
	add := func(f domain.Finding) { findings = append(findings, f) }

	checkStructure(draft, add)
	checkCoverage(draft, add)
	checkContracts(draft, add)
	checkDataFlow(draft, add)
	checkDependencies(draft, add)
	checkAgentPlan(draft, add)
	checkTestability(draft, add)

	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Severity != findings[j].Severity {
			return severityRank(findings[i].Severity) < severityRank(findings[j].Severity)
		}
		if findings[i].Criterion != findings[j].Criterion {
			return findings[i].Criterion < findings[j].Criterion
		}
		if findings[i].Evidence != findings[j].Evidence {
			return findings[i].Evidence < findings[j].Evidence
		}
		return findings[i].Actual < findings[j].Actual
	})
	for i := range findings {
		findings[i].ID = fmt.Sprintf("F-%03d", i+1)
	}
	score := scoreFindings(findings)
	passed := true
	for _, f := range findings {
		if f.Severity == domain.SeverityCritical || f.Severity == domain.SeverityHigh {
			passed = false
			break
		}
	}
	report := domain.ValidationReport{Passed: passed, Findings: findings, Score: score, CheckedAt: v.now()}
	if err := report.Validate(); err != nil {
		return domain.ValidationReport{}, err
	}
	return report, nil
}

func severityRank(s domain.Severity) int {
	switch s {
	case domain.SeverityCritical:
		return 0
	case domain.SeverityHigh:
		return 1
	case domain.SeverityMedium:
		return 2
	case domain.SeverityLow:
		return 3
	default:
		return 4
	}
}

func finding(sev domain.Severity, criterion, expected, actual, evidence, fix string) domain.Finding {
	return domain.Finding{Severity: sev, Criterion: criterion, Expected: expected, Actual: actual, Evidence: evidence, SuggestedFix: fix}
}

func checkStructure(d domain.HarnessDraft, add func(domain.Finding)) {
	if err := d.Project.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "project valid", "valid project profile", err.Error(), "draft.project", "fix project profile"))
	}
	if err := d.Requirement.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "requirement valid", "valid requirement spec", err.Error(), "draft.requirement", "fix requirement spec"))
	}
	if err := d.Architecture.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "architecture valid", "valid architecture spec", err.Error(), "draft.architecture", "fix architecture spec"))
	}
	if err := d.Modules.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "modules valid", "valid module map", err.Error(), "draft.modules", "fix module map"))
	}
	if err := d.Contracts.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "contracts valid", "valid contract set", err.Error(), "draft.contracts", "fix contract set"))
	}
	if err := d.DependencyGraph.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "dependency graph valid", "valid dependency graph", err.Error(), "draft.dependency_graph", "fix dependency graph"))
	}
	if err := d.ExecutionPlan.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "execution plan valid", "valid execution plan", err.Error(), "draft.execution_plan", "fix execution plan"))
	}
	if err := d.DataFlowGraph.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "data flow valid", "valid data flow graph", err.Error(), "draft.data_flow_graph", "fix data flow graph"))
	}
	if err := d.AgentPlan.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "agent plan valid", "valid agent plan", err.Error(), "draft.agent_plan", "fix agent plan"))
	}
}

func checkCoverage(d domain.HarnessDraft, add func(domain.Finding)) {
	if err := d.Modules.ValidateCoverage(d.Requirement); err != nil {
		add(finding(domain.SeverityCritical, "requirement coverage", "every capability mapped to at least one module", err.Error(), "draft.modules.scope", "map missing capability to module scope"))
	}
	moduleSet := map[string]struct{}{}
	for _, m := range d.Modules.Modules {
		moduleSet[m.ID] = struct{}{}
	}
	for _, m := range d.Modules.Modules {
		if len(m.Acceptance) == 0 {
			add(finding(domain.SeverityHigh, "module acceptance", "every module has acceptance criteria", fmt.Sprintf("module %q has no acceptance", m.ID), "draft.modules.modules["+m.ID+"].acceptance", "add acceptance criteria"))
		}
		if len(m.Scope) == 0 {
			add(finding(domain.SeverityHigh, "module scope", "every module has scope/capability mapping", fmt.Sprintf("module %q has empty scope", m.ID), "draft.modules.modules["+m.ID+"].scope", "add capability scope"))
		}
	}
	_ = moduleSet
}

func checkContracts(d domain.HarnessDraft, add func(domain.Finding)) {
	moduleSet := map[string]struct{}{}
	for _, m := range d.Modules.Modules {
		moduleSet[m.ID] = struct{}{}
	}
	contractSet := map[string]domain.ModuleContract{}
	for _, c := range d.Contracts.Modules {
		contractSet[c.Module] = c
	}
	for id := range moduleSet {
		if _, ok := contractSet[id]; !ok {
			add(finding(domain.SeverityCritical, "contract completeness", "every module has a contract", fmt.Sprintf("module %q missing contract", id), "draft.contracts.modules", "add module contract"))
		}
	}
	for id := range contractSet {
		if _, ok := moduleSet[id]; !ok {
			add(finding(domain.SeverityHigh, "contract orphan", "every contract maps to a module", fmt.Sprintf("contract %q has no module", id), "draft.contracts.modules", "remove orphan contract or add module"))
		}
	}
	for _, m := range d.Modules.Modules {
		c, ok := contractSet[m.ID]
		if !ok {
			continue
		}
		if !sameStringSet(m.Owns, c.Owns) {
			add(finding(domain.SeverityHigh, "ownership consistency", "module owns matches contract owns", fmt.Sprintf("module %q owns mismatch", m.ID), "draft.modules/draft.contracts", "align owns"))
		}
	}
}

func checkDataFlow(d domain.HarnessDraft, add func(domain.Finding)) {
	moduleSet := map[string]struct{}{}
	for _, m := range d.Modules.Modules {
		moduleSet[m.ID] = struct{}{}
	}
	for i, f := range d.DataFlowGraph.Flows {
		if _, ok := moduleSet[f.FromModule]; !ok {
			add(finding(domain.SeverityCritical, "data flow producer", "flow producer exists", fmt.Sprintf("flows[%d] unknown producer %q", i, f.FromModule), "draft.data_flow_graph.flows", "fix producer"))
		}
		if _, ok := moduleSet[f.ToModule]; !ok {
			add(finding(domain.SeverityCritical, "data flow consumer", "flow consumer exists", fmt.Sprintf("flows[%d] unknown consumer %q", i, f.ToModule), "draft.data_flow_graph.flows", "fix consumer"))
		}
	}
	for i, e := range d.Contracts.Events {
		if _, ok := moduleSet[e.Producer]; !ok {
			add(finding(domain.SeverityCritical, "event producer", "event producer exists", fmt.Sprintf("events[%d] unknown producer %q", i, e.Producer), "draft.contracts.events", "fix event producer"))
		}
		for _, c := range e.Consumers {
			if _, ok := moduleSet[c]; !ok {
				add(finding(domain.SeverityCritical, "event consumer", "event consumer exists", fmt.Sprintf("event %q unknown consumer %q", e.ID, c), "draft.contracts.events", "fix event consumer"))
			}
		}
	}
}

func checkDependencies(d domain.HarnessDraft, add func(domain.Finding)) {
	if err := d.DependencyGraph.Validate(); err != nil {
		add(finding(domain.SeverityCritical, "dependency graph", "dependency graph is acyclic and valid", err.Error(), "draft.dependency_graph", "fix dependency graph"))
	}
	moduleSet := map[string]struct{}{}
	for _, m := range d.Modules.Modules {
		moduleSet[m.ID] = struct{}{}
	}
	nodeSet := map[string]struct{}{}
	for _, n := range d.DependencyGraph.Nodes {
		nodeSet[n.ID] = struct{}{}
		if _, ok := moduleSet[n.ID]; !ok {
			add(finding(domain.SeverityHigh, "dependency node", "graph nodes map to modules", fmt.Sprintf("node %q not in modules", n.ID), "draft.dependency_graph.nodes", "remove or add module"))
		}
	}
	for id := range moduleSet {
		if _, ok := nodeSet[id]; !ok {
			add(finding(domain.SeverityHigh, "dependency coverage", "all modules present in dependency graph", fmt.Sprintf("module %q missing from graph", id), "draft.dependency_graph.nodes", "add node"))
		}
	}
	batchMods := map[string]struct{}{}
	for _, b := range d.DependencyGraph.Batches {
		for _, m := range b.Modules {
			if _, ok := batchMods[m]; ok {
				add(finding(domain.SeverityHigh, "batch uniqueness", "module appears in one batch", fmt.Sprintf("module %q duplicated in batches", m), "draft.dependency_graph.batches", "fix batch assignment"))
			}
			batchMods[m] = struct{}{}
		}
	}
	if !sameBatches(d.DependencyGraph.Batches, d.ExecutionPlan.Batches) {
		add(finding(domain.SeverityHigh, "execution plan consistency", "dependency graph batches match execution plan", "batches differ", "draft.dependency_graph.batches/draft.execution_plan.batches", "align batches"))
	}
}

func checkAgentPlan(d domain.HarnessDraft, add func(domain.Finding)) {
	moduleSet := map[string]struct{}{}
	for _, m := range d.Modules.Modules {
		moduleSet[m.ID] = struct{}{}
	}
	covered := map[string]struct{}{}
	for _, t := range d.AgentPlan.Teams {
		hasGen, hasEval := false, false
		for _, r := range t.Roles {
			if r == "generator" {
				hasGen = true
			}
			if r == "evaluator" {
				hasEval = true
			}
		}
		if !hasGen || !hasEval {
			add(finding(domain.SeverityHigh, "agent role coverage", "each team has generator and evaluator", fmt.Sprintf("team %q missing generator/evaluator", t.ID), "draft.agent_plan.teams", "add required roles"))
		}
		for _, m := range t.Modules {
			if _, ok := moduleSet[m]; !ok {
				add(finding(domain.SeverityHigh, "agent module mapping", "team modules exist", fmt.Sprintf("team %q references unknown module %q", t.ID, m), "draft.agent_plan.teams", "fix module reference"))
			}
			covered[m] = struct{}{}
		}
	}
	for id := range moduleSet {
		if _, ok := covered[id]; !ok {
			add(finding(domain.SeverityHigh, "agent coverage", "every module assigned to a team", fmt.Sprintf("module %q not assigned", id), "draft.agent_plan.teams", "assign module to team"))
		}
	}
	if len(d.AgentPlan.Profiles) == 0 {
		add(finding(domain.SeverityMedium, "agent profiles", "profiles declared", "no profiles", "draft.agent_plan.profiles", "declare profiles"))
	}
}

func checkTestability(d domain.HarnessDraft, add func(domain.Finding)) {
	for _, m := range d.Modules.Modules {
		if len(m.Acceptance) == 0 {
			add(finding(domain.SeverityHigh, "testability", "module has acceptance criteria", fmt.Sprintf("module %q has no acceptance", m.ID), "draft.modules.modules", "add acceptance criteria"))
		}
	}
	for _, c := range d.Contracts.Modules {
		if len(c.Acceptance) == 0 {
			add(finding(domain.SeverityHigh, "contract testability", "contract has acceptance criteria", fmt.Sprintf("contract %q has no acceptance", c.Module), "draft.contracts.modules", "add acceptance criteria"))
		}
	}
}

func scoreFindings(findings []domain.Finding) domain.QualityScore {
	dims := make(map[string]float64, len(domain.QualityDimensions))
	for _, d := range domain.QualityDimensions {
		dims[d] = weights[d]
	}
	for _, f := range findings {
		dim := dimensionForFinding(f)
		deduction := deductionFor(f.Severity)
		dims[dim] -= deduction
		if dims[dim] < 0 {
			dims[dim] = 0
		}
	}
	total := 0.0
	for _, d := range domain.QualityDimensions {
		total += dims[d]
	}
	if total < 0 {
		total = 0
	}
	if total > 100 {
		total = 100
	}
	return domain.QualityScore{Total: total, Dimensions: dims}
}

func dimensionForFinding(f domain.Finding) string {
	c := f.Criterion
	switch c {
	case "requirement coverage", "module scope":
		return domain.DimensionRequirementCoverage
	case "module acceptance", "ownership consistency", "contract orphan":
		return domain.DimensionModuleBoundaryQuality
	case "contract completeness", "project valid", "requirement valid", "architecture valid", "modules valid", "contracts valid":
		return domain.DimensionContractCompleteness
	case "data flow producer", "data flow consumer", "event producer", "event consumer", "data flow valid":
		return domain.DimensionDataFlowConsistency
	case "dependency graph", "dependency node", "dependency coverage", "batch uniqueness", "execution plan consistency", "dependency graph valid", "execution plan valid":
		return domain.DimensionDependencyAndParallelism
	case "agent role coverage", "agent module mapping", "agent coverage", "agent profiles", "agent plan valid":
		return domain.DimensionAgentCapabilityMatching
	case "testability", "contract testability":
		return domain.DimensionTestabilityAndRecoverability
	default:
		return domain.DimensionContractCompleteness
	}
}

func deductionFor(s domain.Severity) float64 {
	switch s {
	case domain.SeverityCritical:
		return 20
	case domain.SeverityHigh:
		return 8
	case domain.SeverityMedium:
		return 3
	case domain.SeverityLow:
		return 1
	default:
		return 1
	}
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	am := map[string]int{}
	for _, v := range a {
		am[v]++
	}
	for _, v := range b {
		am[v]--
		if am[v] < 0 {
			return false
		}
	}
	for _, v := range am {
		if v != 0 {
			return false
		}
	}
	return true
}

func sameBatches(a, b []domain.ExecutionBatch) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			return false
		}
		if !sameStringSlice(a[i].Modules, b[i].Modules) || !sameStringSlice(a[i].Entry, b[i].Entry) || !sameStringSlice(a[i].Exit, b[i].Exit) || !sameStringSlice(a[i].Fixtures, b[i].Fixtures) {
			return false
		}
	}
	return true
}

func sameStringSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
