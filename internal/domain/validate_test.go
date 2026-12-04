package domain

import (
	"math"
	"strings"
	"testing"
	"time"
)

func requireCode(t *testing.T, err error, want Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error with code %q, got nil", want)
	}
	if got := CodeOf(err); got != want {
		t.Fatalf("expected code %q, got %q (err: %v)", want, got, err)
	}
}

func TestGoalInputValidate(t *testing.T) {
	tests := []struct {
		name string
		in   GoalInput
		code Code
	}{
		{"valid", validGoal(), ""},
		{"empty goal", GoalInput{}, CodeInvalidInput},
		{"blank goal", GoalInput{Goal: "   "}, CodeInvalidInput},
		{"too long", GoalInput{Goal: strings.Repeat("a", 20001)}, CodeInvalidInput},
		{"bad project type", GoalInput{Goal: "x", ProjectType: "mainframe"}, CodeInvalidInput},
		{"blank locale", GoalInput{Goal: "x", Locale: " "}, CodeInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			requireCode(t, err, tt.code)
		})
	}
}

func TestOptionsValidate(t *testing.T) {
	tests := []struct {
		name string
		in   Options
		code Code
	}{
		{"valid", validOptions(), ""},
		{"default parallelism", Options{OutDir: "/tmp/out"}, ""},
		{"empty out dir", Options{}, CodeInvalidInput},
		{"negative parallelism", Options{OutDir: "/tmp/out", MaxParallel: -1}, CodeInvalidInput},
		{"too much parallelism", Options{OutDir: "/tmp/out", MaxParallel: 9}, CodeInvalidInput},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.in.Validate()
			if tt.code == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			requireCode(t, err, tt.code)
		})
	}
}

func TestOptionsNormalize(t *testing.T) {
	if got := (Options{OutDir: "/tmp/out"}).Normalize().MaxParallel; got != DefaultMaxParallel {
		t.Fatalf("Normalize().MaxParallel = %d, want %d", got, DefaultMaxParallel)
	}
	if got := (Options{OutDir: "/tmp/out", MaxParallel: 5}).Normalize().MaxParallel; got != 5 {
		t.Fatalf("Normalize() overwrote explicit MaxParallel: %d", got)
	}
}

func TestProjectProfileValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ProjectProfile)
	}{
		{"missing name", func(p *ProjectProfile) { p.Name = "" }},
		{"bad type", func(p *ProjectProfile) { p.Type = "quantum" }},
		{"missing summary", func(p *ProjectProfile) { p.Summary = "" }},
	}
	if err := validProject().Validate(); err != nil {
		t.Fatalf("valid project rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validProject()
			tt.mutate(&p)
			requireCode(t, p.Validate(), CodeContractViolation)
		})
	}
}

func TestRequirementSpecValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*RequirementSpec)
	}{
		{"bad project", func(r *RequirementSpec) { r.Project.Name = "" }},
		{"no capabilities", func(r *RequirementSpec) { r.Capabilities = nil }},
		{"duplicate capability", func(r *RequirementSpec) { r.Capabilities[1].ID = r.Capabilities[0].ID }},
		{"bad capability id", func(r *RequirementSpec) { r.Capabilities[0].ID = "Bad ID" }},
		{"missing capability name", func(r *RequirementSpec) { r.Capabilities[0].Name = "" }},
		{"missing capability description", func(r *RequirementSpec) { r.Capabilities[0].Description = "" }},
		{"bad confidence", func(r *RequirementSpec) { r.Capabilities[0].Confidence = "maybe" }},
		{"missing source", func(r *RequirementSpec) { r.Capabilities[0].Source = "" }},
		{"duplicate non functional", func(r *RequirementSpec) { r.NonFunctional = append(r.NonFunctional, r.NonFunctional[0]) }},
		{"bad non functional", func(r *RequirementSpec) { r.NonFunctional[0].Category = "" }},
		{"bad rule confidence", func(r *RequirementSpec) { r.Rules[0].Confidence = "sure" }},
		{"bad assumption impact", func(r *RequirementSpec) { r.Assumptions[0].Impact = "huge" }},
		{"bad question impact", func(r *RequirementSpec) { r.Questions[0].Impact = "huge" }},
		{"duplicate question", func(r *RequirementSpec) { r.Questions = append(r.Questions, r.Questions[0]) }},
	}
	if err := validRequirement().Validate(); err != nil {
		t.Fatalf("valid requirement rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validRequirement()
			tt.mutate(&r)
			requireCode(t, r.Validate(), CodeContractViolation)
		})
	}
}

func TestArchitectureSpecValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ArchitectureSpec)
	}{
		{"missing style", func(a *ArchitectureSpec) { a.Style = "" }},
		{"missing summary", func(a *ArchitectureSpec) { a.Summary = "" }},
		{"no components", func(a *ArchitectureSpec) { a.Components = nil }},
		{"duplicate component", func(a *ArchitectureSpec) { a.Components = append(a.Components, a.Components[0]) }},
		{"bad component id", func(a *ArchitectureSpec) { a.Components[0].ID = "API" }},
		{"missing component name", func(a *ArchitectureSpec) { a.Components[0].Name = "" }},
		{"missing component responsibility", func(a *ArchitectureSpec) { a.Components[0].Responsibility = "" }},
		{"missing stack language", func(a *ArchitectureSpec) { a.Stack.Language = "" }},
		{"no boundaries", func(a *ArchitectureSpec) { a.Boundaries = nil }},
		{"bad boundary hint", func(a *ArchitectureSpec) { a.Boundaries[0].ModuleHint = "Order Module" }},
		{"no boundary ownership", func(a *ArchitectureSpec) { a.Boundaries[0].Owns = nil }},
		{"missing boundary rationale", func(a *ArchitectureSpec) { a.Boundaries[0].Rationale = "" }},
		{"bad decision id", func(a *ArchitectureSpec) { a.Decisions[0].ID = "Use Go" }},
		{"missing decision", func(a *ArchitectureSpec) { a.Decisions[0].Decision = "" }},
		{"missing decision rationale", func(a *ArchitectureSpec) { a.Decisions[0].Rationale = "" }},
	}
	if err := validArchitecture().Validate(); err != nil {
		t.Fatalf("valid architecture rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := validArchitecture()
			tt.mutate(&a)
			requireCode(t, a.Validate(), CodeContractViolation)
		})
	}
}

func TestModuleMapValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ModuleMap)
	}{
		{"no modules", func(m *ModuleMap) { m.Modules = nil }},
		{"duplicate module", func(m *ModuleMap) { m.Modules[1].ID = m.Modules[0].ID }},
		{"bad module id", func(m *ModuleMap) { m.Modules[0].ID = "Order Module" }},
		{"missing responsibility", func(m *ModuleMap) { m.Modules[0].Responsibility = "" }},
		{"empty scope", func(m *ModuleMap) { m.Modules[0].Scope = nil }},
		{"bad scope id", func(m *ModuleMap) { m.Modules[0].Scope = []string{"Orders"} }},
		{"empty ownership", func(m *ModuleMap) { m.Modules[0].Owns = nil }},
		{"duplicate ownership", func(m *ModuleMap) { m.Modules[1].Owns = []string{"Order"} }},
		{"no provides", func(m *ModuleMap) { m.Modules[0].Provides = nil }},
		{"duplicate provides", func(m *ModuleMap) { m.Modules[0].Provides = append(m.Modules[0].Provides, m.Modules[0].Provides[0]) }},
		{"bad provide kind", func(m *ModuleMap) { m.Modules[0].Provides[0].Kind = "socket" }},
		{"missing provide description", func(m *ModuleMap) { m.Modules[0].Provides[0].Description = "" }},
		{"self consume", func(m *ModuleMap) {
			m.Modules[0].Consumes = []DependencyRef{{Module: "order-module", Interface: "x", Type: DependencyContract}}
		}},
		{"unknown consume", func(m *ModuleMap) {
			m.Modules[0].Consumes = []DependencyRef{{Module: "missing-module", Interface: "x", Type: DependencyContract}}
		}},
		{"bad consume type", func(m *ModuleMap) {
			m.Modules[0].Consumes = []DependencyRef{{Module: "user-module", Interface: "x", Type: "link"}}
		}},
		{"duplicate dependencies", func(m *ModuleMap) { m.Modules[0].Dependencies = []string{"user-module", "user-module"} }},
		{"self dependency", func(m *ModuleMap) { m.Modules[0].Dependencies = []string{"order-module"} }},
		{"unknown dependency", func(m *ModuleMap) { m.Modules[0].Dependencies = []string{"missing-module"} }},
		{"empty deliverables", func(m *ModuleMap) { m.Modules[0].Deliverables = nil }},
		{"empty acceptance", func(m *ModuleMap) { m.Modules[0].Acceptance = nil }},
	}
	if err := validModuleMap().Validate(); err != nil {
		t.Fatalf("valid module map rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := validModuleMap()
			tt.mutate(&m)
			requireCode(t, m.Validate(), CodeContractViolation)
		})
	}
}

func TestModuleMapValidateCoverage(t *testing.T) {
	if err := validModuleMap().ValidateCoverage(validRequirement()); err != nil {
		t.Fatalf("valid coverage rejected: %v", err)
	}
	req := validRequirement()
	req.Capabilities = append(req.Capabilities, Capability{ID: "payments", Name: "Payments", Description: "Pay", Confidence: ConfidenceConfirmed, Source: "goal"})
	requireCode(t, validModuleMap().ValidateCoverage(req), CodeContractViolation)
}

func TestModuleContractValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ModuleContract)
	}{
		{"bad module id", func(c *ModuleContract) { c.Module = "Order" }},
		{"bad version", func(c *ModuleContract) { c.Version = "v1" }},
		{"bad status", func(c *ModuleContract) { c.Status = "done" }},
		{"no provides", func(c *ModuleContract) { c.Provides = nil }},
		{"duplicate provides", func(c *ModuleContract) { c.Provides = append(c.Provides, c.Provides[0]) }},
		{"bad provide kind", func(c *ModuleContract) { c.Provides[0].Kind = "socket" }},
		{"self consume", func(c *ModuleContract) {
			c.Consumes = []DependencyRef{{Module: c.Module, Interface: "x", Type: DependencyContract}}
		}},
		{"bad consume type", func(c *ModuleContract) {
			c.Consumes = []DependencyRef{{Module: "user-module", Interface: "x", Type: "link"}}
		}},
		{"bad consume interface", func(c *ModuleContract) {
			c.Consumes = []DependencyRef{{Module: "user-module", Interface: "User Feed", Type: DependencyContract}}
		}},
		{"no ownership", func(c *ModuleContract) { c.Owns = nil }},
		{"duplicate emits", func(c *ModuleContract) { c.Emits = []string{"order.created", "order.created"} }},
		{"no constraints", func(c *ModuleContract) { c.Constraints = nil }},
		{"no acceptance", func(c *ModuleContract) { c.Acceptance = nil }},
	}
	if err := validContracts().Modules[0].Validate(); err != nil {
		t.Fatalf("valid contract rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validContracts().Modules[0]
			tt.mutate(&c)
			requireCode(t, c.Validate(), CodeContractViolation)
		})
	}
}

func TestContractSetValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ContractSet)
	}{
		{"bad version", func(c *ContractSet) { c.Version = "one" }},
		{"no global schema", func(c *ContractSet) { c.GlobalSchema = "" }},
		{"no modules", func(c *ContractSet) { c.Modules = nil }},
		{"duplicate module", func(c *ContractSet) { c.Modules = append(c.Modules, c.Modules[0]) }},
		{"duplicate ownership", func(c *ContractSet) { c.Modules[1].Owns = []string{"Order"} }},
		{"invalid module contract", func(c *ContractSet) { c.Modules[0].Status = "done" }},
		{"duplicate api", func(c *ContractSet) { c.APIs = append(c.APIs, c.APIs[0]) }},
		{"duplicate route", func(c *ContractSet) {
			c.APIs = append(c.APIs, APIContract{ID: "order.create.v2", Module: "order-module", Method: MethodPost, Path: "/orders", ResponseSchema: "Order"})
		}},
		{"unknown api module", func(c *ContractSet) { c.APIs[0].Module = "missing-module" }},
		{"bad method", func(c *ContractSet) { c.APIs[0].Method = "FETCH" }},
		{"bad path", func(c *ContractSet) { c.APIs[0].Path = "orders" }},
		{"missing response schema", func(c *ContractSet) { c.APIs[0].ResponseSchema = "" }},
		{"duplicate event", func(c *ContractSet) { c.Events = append(c.Events, c.Events[0]) }},
		{"unknown producer", func(c *ContractSet) { c.Events[0].Producer = "missing-module" }},
		{"no consumers", func(c *ContractSet) { c.Events[0].Consumers = nil }},
		{"unknown consumer", func(c *ContractSet) { c.Events[0].Consumers = []string{"missing-module"} }},
		{"bad event version", func(c *ContractSet) { c.Events[0].Version = "1" }},
		{"missing event schema", func(c *ContractSet) { c.Events[0].Schema = "" }},
		{"bad delivery", func(c *ContractSet) { c.Events[0].Delivery = "later" }},
		{"duplicate error", func(c *ContractSet) { c.Errors = append(c.Errors, c.Errors[0]) }},
		{"unknown emitted event", func(c *ContractSet) { c.Modules[0].Emits = []string{"order.shipped"} }},
		{"unknown accepted event", func(c *ContractSet) { c.Modules[1].Accepts = []string{"order.shipped"} }},
		{"bad error code", func(c *ContractSet) { c.Errors[0].Code = "bad" }},
		{"bad http status", func(c *ContractSet) { c.Errors[0].HTTPStatus = 42 }},
		{"missing error description", func(c *ContractSet) { c.Errors[0].Description = "" }},
		{"missing authentication", func(c *ContractSet) {
			c.Security = &SecurityContract{Authorization: "rbac", Secrets: []string{"JWT_SECRET"}}
		}},
		{"missing authorization", func(c *ContractSet) {
			c.Security = &SecurityContract{Authentication: "jwt", Secrets: []string{"JWT_SECRET"}}
		}},
		{"missing secrets", func(c *ContractSet) {
			c.Security = &SecurityContract{Authentication: "jwt", Authorization: "rbac"}
		}},
	}
	if err := validContracts().Validate(); err != nil {
		t.Fatalf("valid contract set rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := validContracts()
			tt.mutate(&c)
			requireCode(t, c.Validate(), CodeContractViolation)
		})
	}
}

func TestDependencyGraphValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*DependencyGraph)
	}{
		{"no nodes", func(g *DependencyGraph) { g.Nodes = nil }},
		{"duplicate node", func(g *DependencyGraph) { g.Nodes = append(g.Nodes, g.Nodes[0]) }},
		{"bad node id", func(g *DependencyGraph) { g.Nodes[0].ID = "User" }},
		{"negative level", func(g *DependencyGraph) { g.Nodes[0].Level = -1 }},
		{"unknown edge module", func(g *DependencyGraph) { g.Edges[0].Module = "missing-module" }},
		{"unknown dependency", func(g *DependencyGraph) { g.Edges[0].DependsOn = "missing-module" }},
		{"self edge", func(g *DependencyGraph) { g.Edges[0].DependsOn = g.Edges[0].Module }},
		{"bad edge type", func(g *DependencyGraph) { g.Edges[0].Type = "link" }},
		{"missing reason", func(g *DependencyGraph) { g.Edges[0].Reason = "" }},
		{"duplicate edge", func(g *DependencyGraph) { g.Edges = append(g.Edges, g.Edges[0]) }},
		{"no batches", func(g *DependencyGraph) { g.Batches = nil }},
		{"bad batch id", func(g *DependencyGraph) { g.Batches[0].ID = "batch-0" }},
		{"duplicate batch id", func(g *DependencyGraph) { g.Batches[1].ID = g.Batches[0].ID }},
		{"empty batch modules", func(g *DependencyGraph) { g.Batches[0].Modules = nil }},
		{"duplicate batch module", func(g *DependencyGraph) { g.Batches[1].Modules = []string{"user-module"} }},
		{"empty entry", func(g *DependencyGraph) { g.Batches[0].Entry = nil }},
		{"empty exit", func(g *DependencyGraph) { g.Batches[0].Exit = nil }},
		{"batch module missing node", func(g *DependencyGraph) { g.Batches[1].Modules = []string{"missing-module"} }},
		{"nodes not covered", func(g *DependencyGraph) { g.Batches = g.Batches[:1] }},
		{"dependency scheduled later", func(g *DependencyGraph) { g.Batches[0], g.Batches[1] = g.Batches[1], g.Batches[0] }},
		{"same batch compile dependency", func(g *DependencyGraph) {
			g.Batches = []ExecutionBatch{
				{ID: "B0", Modules: []string{"user-module", "order-module"}, Entry: []string{"x"}, Exit: []string{"y"}},
			}
			g.Edges[0].Type = DependencyCompile
		}},
		{"same batch contract dependency without fixtures", func(g *DependencyGraph) {
			g.Batches = []ExecutionBatch{
				{ID: "B0", Modules: []string{"user-module", "order-module"}, Entry: []string{"x"}, Exit: []string{"y"}},
			}
		}},
		{"blank fixture", func(g *DependencyGraph) {
			g.Batches[0].Fixtures = []string{" "}
		}},
		{"duplicate fixture", func(g *DependencyGraph) {
			g.Batches[0].Fixtures = []string{"user-module", "user-module"}
		}},
		{"cycle", func(g *DependencyGraph) {
			g.Batches = []ExecutionBatch{
				{ID: "B0", Modules: []string{"user-module", "order-module"}, Entry: []string{"x"}, Exit: []string{"y"}, Fixtures: []string{"user-module", "order-module"}},
			}
			g.Edges = append(g.Edges, DependencyEdge{Module: "user-module", DependsOn: "order-module", Type: DependencyContract, Reason: "cycle"})
		}},
	}
	if err := validGraph().Validate(); err != nil {
		t.Fatalf("valid graph rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := validGraph()
			tt.mutate(&g)
			requireCode(t, g.Validate(), CodeContractViolation)
		})
	}
}

func TestDependencyGraphAllowsSameBatchContractWithFixture(t *testing.T) {
	g := validGraph()
	g.Batches = []ExecutionBatch{
		{ID: "B0", Modules: []string{"user-module", "order-module"}, Entry: []string{"x"}, Exit: []string{"y"}, Fixtures: []string{"testdata/fixtures/module-map/valid.yaml"}},
	}
	if err := g.Validate(); err != nil {
		t.Fatalf("same-batch contract dependency with fixture rejected: %v", err)
	}
}

func TestExecutionPlanAcceptsFilesystemFixtures(t *testing.T) {
	plan := ExecutionPlan{Batches: []ExecutionBatch{
		{
			ID:       "B1",
			Modules:  []string{"requirement-engine", "contract-engine"},
			Entry:    []string{"B0 passed"},
			Exit:     []string{"tests pass"},
			Fixtures: []string{"testdata/fixtures/module-map/valid.yaml", "testdata/llm/requirement-*.json", "testdata/projects/", "三个样例项目目标"},
		},
	}}
	if err := plan.Validate(); err != nil {
		t.Fatalf("execution plan with filesystem fixtures rejected: %v", err)
	}
}

func TestExecutionPlanValidate(t *testing.T) {
	if err := (ExecutionPlan{Batches: validBatches()}).Validate(); err != nil {
		t.Fatalf("valid plan rejected: %v", err)
	}
	requireCode(t, (ExecutionPlan{}).Validate(), CodeContractViolation)
}

func TestDataFlowGraphValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*DataFlowGraph)
	}{
		{"duplicate id", func(g *DataFlowGraph) { g.Flows = append(g.Flows, g.Flows[0]) }},
		{"bad source", func(g *DataFlowGraph) { g.Flows[0].FromModule = "Order" }},
		{"bad target", func(g *DataFlowGraph) { g.Flows[0].ToModule = "User" }},
		{"self flow", func(g *DataFlowGraph) { g.Flows[0].ToModule = g.Flows[0].FromModule }},
		{"missing artifact", func(g *DataFlowGraph) { g.Flows[0].Artifact = "" }},
		{"missing protocol", func(g *DataFlowGraph) { g.Flows[0].Protocol = "" }},
		{"bad delivery", func(g *DataFlowGraph) { g.Flows[0].Delivery = "later" }},
		{"missing schema", func(g *DataFlowGraph) { g.Flows[0].Schema = "" }},
	}
	if err := validDataFlow().Validate(); err != nil {
		t.Fatalf("valid data flow rejected: %v", err)
	}
	if err := (DataFlowGraph{}).Validate(); err != nil {
		t.Fatalf("empty data flow graph should be valid: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := validDataFlow()
			tt.mutate(&g)
			requireCode(t, g.Validate(), CodeContractViolation)
		})
	}
}

func TestAgentPlanValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*AgentPlan)
	}{
		{"no teams", func(a *AgentPlan) { a.Teams = nil }},
		{"duplicate team", func(a *AgentPlan) { a.Teams = append(a.Teams, a.Teams[0]) }},
		{"bad team id", func(a *AgentPlan) { a.Teams[0].ID = "Team" }},
		{"no modules", func(a *AgentPlan) { a.Teams[0].Modules = nil }},
		{"one role", func(a *AgentPlan) { a.Teams[0].Roles = []string{"generator"} }},
		{"duplicate roles", func(a *AgentPlan) { a.Teams[0].Roles = []string{"generator", "generator"} }},
		{"zero context", func(a *AgentPlan) { a.Teams[0].Budget.MaxContextTokens = 0 }},
		{"zero fix rounds", func(a *AgentPlan) { a.Teams[0].Budget.MaxFixRounds = 0 }},
		{"zero wall clock", func(a *AgentPlan) { a.Teams[0].Budget.MaxWallClockMinutes = 0 }},
		{"no profiles", func(a *AgentPlan) { a.Profiles = nil }},
		{"missing permissions", func(a *AgentPlan) { a.Permissions = "" }},
	}
	if err := validAgentPlan().Validate(); err != nil {
		t.Fatalf("valid agent plan rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := validAgentPlan()
			tt.mutate(&a)
			requireCode(t, a.Validate(), CodeContractViolation)
		})
	}
}

func TestValidationReportValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*ValidationReport)
	}{
		{"zero time", func(r *ValidationReport) { r.CheckedAt = time.Time{} }},
		{"bad total", func(r *ValidationReport) { r.Score.Total = 101 }},
		{"nan total", func(r *ValidationReport) { r.Score.Total = math.NaN() }},
		{"infinite total", func(r *ValidationReport) { r.Score.Total = math.Inf(1) }},
		{"missing dimension", func(r *ValidationReport) { delete(r.Score.Dimensions, DimensionRequirementCoverage) }},
		{"extra dimension", func(r *ValidationReport) { r.Score.Dimensions["extra"] = 1 }},
		{"bad dimension", func(r *ValidationReport) { r.Score.Dimensions[DimensionRequirementCoverage] = -1 }},
		{"duplicate finding", func(r *ValidationReport) {
			r.Findings = []Finding{
				{ID: "F1", Severity: SeverityLow, Criterion: "c", Expected: "e", Actual: "a", Evidence: "v"},
				{ID: "F1", Severity: SeverityLow, Criterion: "c", Expected: "e", Actual: "a", Evidence: "v"},
			}
		}},
		{"bad severity", func(r *ValidationReport) {
			r.Findings = []Finding{{ID: "F1", Severity: "huge", Criterion: "c", Expected: "e", Actual: "a", Evidence: "v"}}
		}},
		{"missing evidence", func(r *ValidationReport) {
			r.Findings = []Finding{{ID: "F1", Severity: SeverityLow, Criterion: "c", Expected: "e", Actual: "a"}}
		}},
		{"passed with high finding", func(r *ValidationReport) {
			r.Findings = []Finding{{ID: "F1", Severity: SeverityHigh, Criterion: "c", Expected: "e", Actual: "a", Evidence: "v"}}
		}},
		{"passed with critical finding", func(r *ValidationReport) {
			r.Findings = []Finding{{ID: "F1", Severity: SeverityCritical, Criterion: "c", Expected: "e", Actual: "a", Evidence: "v"}}
		}},
	}
	if err := validReport().Validate(); err != nil {
		t.Fatalf("valid report rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := validReport()
			tt.mutate(&r)
			requireCode(t, r.Validate(), CodeContractViolation)
		})
	}
}

func TestHarnessPackageValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*HarnessPackage)
	}{
		{"missing schema version", func(p *HarnessPackage) { p.Manifest.SchemaVersion = "" }},
		{"bad project id", func(p *HarnessPackage) { p.Manifest.ProjectID = "Shop Project" }},
		{"zero generated at", func(p *HarnessPackage) { p.Manifest.GeneratedAt = time.Time{} }},
		{"missing source hash", func(p *HarnessPackage) { p.Manifest.SourceHash = "" }},
		{"bad quality score", func(p *HarnessPackage) { p.Manifest.QualityScore = -1 }},
		{"no files", func(p *HarnessPackage) { p.Files = nil }},
		{"missing media type", func(p *HarnessPackage) { p.Files[0].MediaType = "" }},
		{"absolute path", func(p *HarnessPackage) { p.Files[0].Path = "/etc/passwd" }},
		{"backslash path", func(p *HarnessPackage) { p.Files[0].Path = `a\b` }},
		{"parent traversal", func(p *HarnessPackage) { p.Files[0].Path = "../secret" }},
		{"dot path", func(p *HarnessPackage) { p.Files[0].Path = "." }},
		{"duplicate path", func(p *HarnessPackage) { p.Files = append(p.Files, p.Files[0]) }},
	}
	if err := validPackage().Validate(); err != nil {
		t.Fatalf("valid package rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := validPackage()
			tt.mutate(&p)
			requireCode(t, p.Validate(), CodeContractViolation)
		})
	}
}

func TestHarnessDraftValidate(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*HarnessDraft)
	}{
		{"project mismatch", func(d *HarnessDraft) { d.Project.Name = "other" }},
		{"bad requirement", func(d *HarnessDraft) { d.Requirement.Capabilities = nil }},
		{"bad architecture", func(d *HarnessDraft) { d.Architecture.Style = "" }},
		{"bad modules", func(d *HarnessDraft) { d.Modules.Modules[0].Owns = nil }},
		{"unmapped capability", func(d *HarnessDraft) { d.Modules.Modules[0].Scope = []string{"users"} }},
		{"bad contracts", func(d *HarnessDraft) { d.Contracts.Version = "v1" }},
		{"bad graph", func(d *HarnessDraft) { d.DependencyGraph.Nodes = nil }},
		{"bad execution plan", func(d *HarnessDraft) { d.ExecutionPlan.Batches = nil }},
		{"plan mismatch", func(d *HarnessDraft) { d.ExecutionPlan.Batches[0].ID = "B9" }},
		{"bad data flow", func(d *HarnessDraft) { d.DataFlowGraph.Flows[0].Artifact = "" }},
		{"unknown flow source", func(d *HarnessDraft) { d.DataFlowGraph.Flows[0].FromModule = "missing-module" }},
		{"unknown event producer", func(d *HarnessDraft) { d.Contracts.Events[0].Producer = "missing-module" }},
		{"unknown event consumer", func(d *HarnessDraft) { d.Contracts.Events[0].Consumers = []string{"missing-module"} }},
		{"bad agent plan", func(d *HarnessDraft) { d.AgentPlan.Teams[0].Roles = []string{"generator"} }},
		{"unknown team module", func(d *HarnessDraft) { d.AgentPlan.Teams[0].Modules = []string{"missing-module"} }},
		{"unassigned module", func(d *HarnessDraft) {
			d.AgentPlan.Teams[0].Modules = []string{"order-module"}
			d.AgentPlan.Teams[0].ID = "team-orders"
		}},
		{"module without contract", func(d *HarnessDraft) { d.Contracts.Modules = d.Contracts.Modules[:1] }},
		{"contract without module", func(d *HarnessDraft) { d.Modules.Modules = d.Modules.Modules[:1] }},
		{"module missing from graph", func(d *HarnessDraft) { d.DependencyGraph.Nodes = d.DependencyGraph.Nodes[:1] }},
		{"graph node not in modules", func(d *HarnessDraft) {
			d.DependencyGraph.Nodes = append(d.DependencyGraph.Nodes, DependencyNode{ID: "ghost-module", Level: 2})
		}},
		{"ownership mismatch", func(d *HarnessDraft) { d.Modules.Modules[0].Owns = []string{"OrderLine"} }},
	}
	if err := validDraft().Validate(); err != nil {
		t.Fatalf("valid draft rejected: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := validDraft()
			tt.mutate(&d)
			requireCode(t, d.Validate(), CodeContractViolation)
		})
	}
}
