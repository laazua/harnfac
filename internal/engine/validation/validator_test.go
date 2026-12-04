package validation_test

import (
	"context"
	"encoding/json"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/validation"
)

func validDraft() domain.HarnessDraft {
	return domain.HarnessDraft{
		Project: domain.ProjectProfile{Name: "app", Type: domain.ProjectTypeWeb, Summary: "s"},
		Requirement: domain.RequirementSpec{
			Project: domain.ProjectProfile{Name: "app", Type: domain.ProjectTypeWeb, Summary: "s"},
			Capabilities: []domain.Capability{
				{ID: "order-create", Name: "Order Create", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
				{ID: "user-query", Name: "User Query", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
			},
		},
		Architecture: domain.ArchitectureSpec{
			Style: "modular-monolith", Summary: "s",
			Components: []domain.Component{{ID: "c1", Name: "C1", Responsibility: "r"}},
			Stack:      domain.TechnologyStack{Language: "go"},
			Boundaries: []domain.Boundary{{ModuleHint: "order-module", Owns: []string{"Order"}, Rationale: "r"}},
			Decisions:  []domain.ArchitectureDecision{{ID: "d1", Decision: "d", Rationale: "r"}},
		},
		Modules: domain.ModuleMap{Modules: []domain.Module{
			{ID: "order-module", Responsibility: "Order", Scope: []string{"order-create"}, Owns: []string{"Order"}, Provides: []domain.InterfaceRef{{ID: "order.create", Kind: domain.InterfaceAPI, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
			{ID: "user-module", Responsibility: "User", Scope: []string{"user-query"}, Owns: []string{"User"}, Provides: []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
		}},
		Contracts: domain.ContractSet{
			Version: "1.0.0", GlobalSchema: "global-schema.yaml",
			Modules: []domain.ModuleContract{
				{Module: "order-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "order.create", Kind: domain.InterfaceAPI, Description: "d"}}, Consumes: []domain.DependencyRef{{Module: "user-module", Interface: "user.get", Type: domain.DependencyContract}}, Owns: []string{"Order"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
				{Module: "user-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "d"}}, Owns: []string{"User"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
			},
			APIs: []domain.APIContract{
				{ID: "order.create", Module: "order-module", Method: domain.MethodPost, Path: "/orders", ResponseSchema: "Order"},
				{ID: "user.get", Module: "user-module", Method: domain.MethodGet, Path: "/users/{id}", ResponseSchema: "User"},
			},
		},
		DependencyGraph: domain.DependencyGraph{
			Nodes: []domain.DependencyNode{{ID: "user-module", Level: 0}, {ID: "order-module", Level: 1}},
			Edges: []domain.DependencyEdge{{Module: "order-module", DependsOn: "user-module", Type: domain.DependencyContract, Reason: "consumes"}},
			Batches: []domain.ExecutionBatch{
				{ID: "B0", Modules: []string{"user-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
				{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
			},
		},
		ExecutionPlan: domain.ExecutionPlan{Batches: []domain.ExecutionBatch{
			{ID: "B0", Modules: []string{"user-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
			{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
		}},
		DataFlowGraph: domain.DataFlowGraph{Flows: []domain.DataFlow{
			{ID: "df-01", FromModule: "user-module", ToModule: "order-module", Artifact: "user.get", Protocol: "interface-call", Delivery: domain.DeliverySync, Schema: "user.get"},
		}},
		AgentPlan: domain.AgentPlan{
			Teams: []domain.AgentTeam{{
				ID: "team-01", Modules: []string{"order-module", "user-module"}, Roles: []string{"evaluator", "generator"},
				Budget: domain.ResourceBudget{MaxContextTokens: 128000, MaxFixRounds: 3, MaxWallClockMinutes: 60},
			}},
			Profiles:    []string{"evaluator", "generator"},
			Permissions: "docs/harness/agents/tool-permissions.yaml",
		},
	}
}

func TestValidatePass(t *testing.T) {
	r, err := validation.New().Validate(context.Background(), validDraft())
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if !r.Passed {
		t.Fatalf("expected passed, findings=%+v", r.Findings)
	}
	if r.Score.Total < 0 || r.Score.Total > 100 {
		t.Fatalf("total=%v", r.Score.Total)
	}
	if len(r.Score.Dimensions) != 7 {
		t.Fatalf("dims=%d", len(r.Score.Dimensions))
	}
}

func TestValidateCycle(t *testing.T) {
	d := validDraft()
	d.DependencyGraph.Edges = append(d.DependencyGraph.Edges, domain.DependencyEdge{Module: "user-module", DependsOn: "order-module", Type: domain.DependencyContract, Reason: "cycle"})
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
	hasCritical := false
	for _, f := range r.Findings {
		if f.Severity == domain.SeverityCritical {
			hasCritical = true
		}
	}
	if !hasCritical {
		t.Fatalf("expected critical finding: %+v", r.Findings)
	}
}

func TestValidateMissingContract(t *testing.T) {
	d := validDraft()
	d.Contracts.Modules = d.Contracts.Modules[:1]
	d.Contracts.APIs = d.Contracts.APIs[:1]
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateMissingAcceptance(t *testing.T) {
	d := validDraft()
	d.Modules.Modules[0].Acceptance = nil
	d.Contracts.Modules[0].Acceptance = nil
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed for missing acceptance")
	}
}

func TestValidateUnmappedRequirement(t *testing.T) {
	d := validDraft()
	d.Modules.Modules[0].Scope = []string{"order-create"} // user-query unmapped
	d.Modules.Modules[1].Scope = nil
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed for unmapped requirement")
	}
}

func TestValidateCriticalImpliesNotPassed(t *testing.T) {
	d := validDraft()
	d.Contracts.Modules = nil
	d.Contracts.APIs = nil
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	for _, f := range r.Findings {
		if f.Severity == domain.SeverityCritical && r.Passed {
			t.Fatalf("critical finding but passed=true: %+v", f)
		}
	}
}

func TestValidateStable(t *testing.T) {
	d := validDraft()
	v := validation.New()
	a, err := v.Validate(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	b, err := v.Validate(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("unstable:\n%s\n%s", ja, jb)
	}
}

func TestValidateContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := validation.New().Validate(ctx, validDraft())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidateAgentRoleMissing(t *testing.T) {
	d := validDraft()
	d.AgentPlan.Teams[0].Roles = []string{"generator", "planner"} // missing evaluator
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateModuleUncoveredByAgent(t *testing.T) {
	d := validDraft()
	d.AgentPlan.Teams[0].Modules = []string{"order-module"}
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateDataFlowUnknown(t *testing.T) {
	d := validDraft()
	d.DataFlowGraph.Flows[0].FromModule = "ghost-module"
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateBatchesMismatch(t *testing.T) {
	d := validDraft()
	d.ExecutionPlan.Batches[0].Modules = []string{"order-module", "user-module"}
	d.ExecutionPlan.Batches = d.ExecutionPlan.Batches[:1]
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateDependencyNodeMissing(t *testing.T) {
	d := validDraft()
	d.DependencyGraph.Nodes = d.DependencyGraph.Nodes[:1]
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateContractAcceptanceMissing(t *testing.T) {
	d := validDraft()
	d.Contracts.Modules[0].Acceptance = nil
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateEventUnknownConsumer(t *testing.T) {
	d := validDraft()
	d.Contracts.Events = []domain.EventContract{{ID: "order.created", Producer: "order-module", Consumers: []string{"ghost-module"}, Version: "1.0.0", Schema: "S", Delivery: domain.DeliveryAsync, Idempotent: true}}
	d.Contracts.Modules[0].Emits = []string{"order.created"}
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateOrphanContract(t *testing.T) {
	d := validDraft()
	d.Contracts.Modules = append(d.Contracts.Modules, domain.ModuleContract{Module: "ghost-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "ghost.op", Kind: domain.InterfaceAPI, Description: "d"}}, Owns: []string{"Ghost"}, Constraints: []string{"c"}, Acceptance: []string{"a"}})
	d.Contracts.APIs = append(d.Contracts.APIs, domain.APIContract{ID: "ghost.op", Module: "ghost-module", Method: domain.MethodGet, Path: "/ghost", ResponseSchema: "Ghost"})
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateOwnershipMismatch(t *testing.T) {
	d := validDraft()
	d.Contracts.Modules[0].Owns = []string{"Different"}
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateBatchDuplicate(t *testing.T) {
	d := validDraft()
	d.DependencyGraph.Batches = []domain.ExecutionBatch{
		{ID: "B0", Modules: []string{"order-module", "user-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
		{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
	}
	d.ExecutionPlan.Batches = d.DependencyGraph.Batches
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateAgentUnknownModule(t *testing.T) {
	d := validDraft()
	d.AgentPlan.Teams[0].Modules = []string{"ghost-module"}
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestValidateProfilesEmpty(t *testing.T) {
	d := validDraft()
	d.AgentPlan.Profiles = nil
	// also remove from teams to keep domain-validateable? AgentPlan.Validate now requires roles in profiles.
	// but checkAgentPlan is our validator; it should report finding. The draft may fail structure validation.
	r, err := validation.New().Validate(context.Background(), d)
	if err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if r.Passed {
		t.Fatal("expected failed")
	}
}

func TestNewWithNowNil(t *testing.T) {
	v := validation.NewWithNow(nil)
	r, err := v.Validate(context.Background(), validDraft())
	if err != nil {
		t.Fatal(err)
	}
	if r.CheckedAt.IsZero() {
		t.Fatal("checked_at zero")
	}
}
