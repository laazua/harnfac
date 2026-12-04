package dependency_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/dependency"
)

func validContractSet() domain.ContractSet {
	return domain.ContractSet{
		Version:      "1.0.0",
		GlobalSchema: "global-schema.yaml",
		Modules: []domain.ModuleContract{
			{
				Module: "order-module", Version: "1.0.0", Status: domain.ModuleStatusApproved,
				Provides:    []domain.InterfaceRef{{ID: "order.create", Kind: domain.InterfaceAPI, Description: "Create order"}},
				Consumes:    []domain.DependencyRef{{Module: "user-module", Interface: "user.get", Type: domain.DependencyContract}},
				Owns:        []string{"Order"},
				Constraints: []string{"c"},
				Acceptance:  []string{"a"},
			},
			{
				Module: "user-module", Version: "1.0.0", Status: domain.ModuleStatusApproved,
				Provides:    []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "Get user"}},
				Owns:        []string{"User"},
				Constraints: []string{"c"},
				Acceptance:  []string{"a"},
			},
		},
		APIs: []domain.APIContract{
			{ID: "order.create", Module: "order-module", Method: domain.MethodPost, Path: "/orders", ResponseSchema: "Order"},
			{ID: "user.get", Module: "user-module", Method: domain.MethodGet, Path: "/users/{id}", ResponseSchema: "User"},
		},
	}
}

func TestAnalyzeValid(t *testing.T) {
	a := dependency.New()
	dg, df, ep, err := a.Analyze(context.Background(), validContractSet())
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if len(dg.Nodes) != 2 {
		t.Fatalf("nodes=%d", len(dg.Nodes))
	}
	if len(dg.Batches) == 0 || len(ep.Batches) == 0 {
		t.Fatal("expected batches")
	}
	if len(df.Flows) == 0 {
		t.Fatal("expected data flows")
	}
	// all modules covered
	seen := map[string]bool{}
	for _, b := range dg.Batches {
		for _, m := range b.Modules {
			if seen[m] {
				t.Fatalf("module %s duplicated in batches", m)
			}
			seen[m] = true
		}
	}
	if !seen["order-module"] || !seen["user-module"] {
		t.Fatalf("missing modules in batches: %#v", seen)
	}
	// flows have existing producer/consumer
	mods := map[string]struct{}{"order-module": {}, "user-module": {}}
	for _, f := range df.Flows {
		if _, ok := mods[f.FromModule]; !ok {
			t.Fatalf("unknown from %s", f.FromModule)
		}
		if _, ok := mods[f.ToModule]; !ok {
			t.Fatalf("unknown to %s", f.ToModule)
		}
	}
}

func TestAnalyzeCycle(t *testing.T) {
	cs := validContractSet()
	cs.Modules[1].Consumes = []domain.DependencyRef{{Module: "order-module", Interface: "order.create", Type: domain.DependencyContract}}
	cs.Modules[1].Emits = []string{"user.updated"}
	cs.Modules[0].Accepts = []string{"user.updated"}
	cs.Events = append(cs.Events, domain.EventContract{ID: "user.updated", Producer: "user-module", Consumers: []string{"order-module"}, Version: "1.0.0", Schema: "UserUpdated", Delivery: domain.DeliveryAsync, Idempotent: true})
	cs.Modules[1].Provides = append(cs.Modules[1].Provides, domain.InterfaceRef{ID: "user.updated", Kind: domain.InterfaceEvent, Description: "d"})
	_, _, _, err := dependency.New().Analyze(context.Background(), cs)
	if err == nil {
		t.Fatal("expected cycle error")
	}
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q want %q err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestAnalyzeStable(t *testing.T) {
	a := dependency.New()
	dg1, df1, ep1, err := a.Analyze(context.Background(), validContractSet())
	if err != nil {
		t.Fatal(err)
	}
	dg2, df2, ep2, err := a.Analyze(context.Background(), validContractSet())
	if err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal([]any{dg1, df1, ep1})
	j2, _ := json.Marshal([]any{dg2, df2, ep2})
	if string(j1) != string(j2) {
		t.Fatalf("unstable:\n%s\n%s", j1, j2)
	}
}

func TestAnalyzeBatchOrder(t *testing.T) {
	dg, _, _, err := dependency.New().Analyze(context.Background(), validContractSet())
	if err != nil {
		t.Fatal(err)
	}
	pos := map[string]int{}
	for i, b := range dg.Batches {
		for _, m := range b.Modules {
			pos[m] = i
		}
	}
	// order-module consumes user-module => order-module must be in same or later batch (and can't be same batch without fixture; our builder puts deps earlier)
	if pos["order-module"] < pos["user-module"] {
		t.Fatalf("batch order violated: %+v", pos)
	}
}

func TestAnalyzeInvalidInput(t *testing.T) {
	_, _, _, err := dependency.New().Analyze(context.Background(), domain.ContractSet{})
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q want %q err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestAnalyzeContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _, err := dependency.New().Analyze(ctx, validContractSet())
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestAnalyzeNoFlows(t *testing.T) {
	cs := domain.ContractSet{
		Version: "1.0.0", GlobalSchema: "global-schema.yaml",
		Modules: []domain.ModuleContract{
			{Module: "a-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "a.op", Kind: domain.InterfaceAPI, Description: "d"}}, Owns: []string{"A"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
		},
		APIs: []domain.APIContract{{ID: "a.op", Module: "a-module", Method: domain.MethodGet, Path: "/a", ResponseSchema: "A"}},
	}
	_, df, _, err := dependency.New().Analyze(context.Background(), cs)
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if len(df.Flows) != 0 {
		t.Fatalf("expected empty flows, got %+v", df.Flows)
	}
}

func TestAnalyzeRuntimeDependency(t *testing.T) {
	cs := domain.ContractSet{
		Version: "1.0.0", GlobalSchema: "global-schema.yaml",
		Modules: []domain.ModuleContract{
			{Module: "a-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "a.op", Kind: domain.InterfaceAPI, Description: "d"}}, Consumes: []domain.DependencyRef{{Module: "b-module", Interface: "b.op", Type: domain.DependencyRuntime}}, Owns: []string{"A"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
			{Module: "b-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "b.op", Kind: domain.InterfaceAPI, Description: "d"}}, Owns: []string{"B"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
		},
		APIs: []domain.APIContract{
			{ID: "a.op", Module: "a-module", Method: domain.MethodGet, Path: "/a", ResponseSchema: "A"},
			{ID: "b.op", Module: "b-module", Method: domain.MethodGet, Path: "/b", ResponseSchema: "B"},
		},
	}
	dg, df, _, err := dependency.New().Analyze(context.Background(), cs)
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if len(df.Flows) != 1 || df.Flows[0].Delivery != domain.DeliveryAsync {
		t.Fatalf("flows=%+v", df.Flows)
	}
	if len(dg.Edges) != 1 || dg.Edges[0].Type != domain.DependencyRuntime {
		t.Fatalf("edges=%+v", dg.Edges)
	}
}

func TestAnalyzeEventFlowAndCompileDep(t *testing.T) {
	cs := domain.ContractSet{
		Version: "1.0.0", GlobalSchema: "global-schema.yaml",
		Modules: []domain.ModuleContract{
			{Module: "a-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "a.op", Kind: domain.InterfaceAPI, Description: "d"}, {ID: "a.done", Kind: domain.InterfaceEvent, Description: "d"}}, Owns: []string{"A"}, Emits: []string{"a.done"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
			{Module: "b-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "b.op", Kind: domain.InterfaceAPI, Description: "d"}}, Consumes: []domain.DependencyRef{{Module: "a-module", Interface: "a.op", Type: domain.DependencyCompile}}, Accepts: []string{"a.done"}, Owns: []string{"B"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
		},
		APIs: []domain.APIContract{
			{ID: "a.op", Module: "a-module", Method: domain.MethodGet, Path: "/a", ResponseSchema: "A"},
			{ID: "b.op", Module: "b-module", Method: domain.MethodGet, Path: "/b", ResponseSchema: "B"},
		},
		Events: []domain.EventContract{{ID: "a.done", Producer: "a-module", Consumers: []string{"b-module"}, Version: "1.0.0", Schema: "ADone", Delivery: domain.DeliveryAsync, Idempotent: true}},
	}
	dg, df, _, err := dependency.New().Analyze(context.Background(), cs)
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if len(df.Flows) < 2 {
		t.Fatalf("flows=%+v", df.Flows)
	}
	foundEvent := false
	for _, f := range df.Flows {
		if f.Protocol == "event" {
			foundEvent = true
		}
	}
	if !foundEvent {
		t.Fatalf("expected event flow: %+v", df.Flows)
	}
	if len(dg.Edges) != 1 || dg.Edges[0].Type != domain.DependencyCompile {
		t.Fatalf("edges=%+v", dg.Edges)
	}
}

func TestFixtureValidDAG(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("testdata", "valid-dag.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var v struct {
		DependencyGraph struct {
			Nodes []domain.DependencyNode `json:"nodes"`
			Edges []domain.DependencyEdge `json:"edges"`
		} `json:"dependency_graph"`
		DataFlowGraph domain.DataFlowGraph `json:"data_flow_graph"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(v.DependencyGraph.Nodes) == 0 || len(v.DataFlowGraph.Flows) == 0 {
		t.Fatalf("fixture incomplete: %+v", v)
	}
}
