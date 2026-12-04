package agent_test

import (
	"context"
	"encoding/json"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/agent"
)

func modules(ids ...string) domain.ModuleMap {
	ms := make([]domain.Module, 0, len(ids))
	for _, id := range ids {
		ms = append(ms, domain.Module{
			ID: id, Responsibility: id + " responsibility", Scope: []string{id + "-cap"},
			Owns: []string{id + "-Entity"}, Provides: []domain.InterfaceRef{{ID: id + ".op", Kind: domain.InterfaceAPI, Description: "d"}},
			Deliverables: []string{"d"}, Acceptance: []string{"a"},
		})
	}
	return domain.ModuleMap{Modules: ms}
}

func contracts(ids ...string) domain.ContractSet {
	cs := domain.ContractSet{Version: "1.0.0", GlobalSchema: "global-schema.yaml"}
	for _, id := range ids {
		cs.Modules = append(cs.Modules, domain.ModuleContract{
			Module: id, Version: "1.0.0", Status: domain.ModuleStatusApproved,
			Provides: []domain.InterfaceRef{{ID: id + ".op", Kind: domain.InterfaceAPI, Description: "d"}},
			Owns:     []string{id + "-Entity"}, Constraints: []string{"c"}, Acceptance: []string{"a"},
		})
		cs.APIs = append(cs.APIs, domain.APIContract{ID: id + ".op", Module: id, Method: domain.MethodGet, Path: "/" + id, ResponseSchema: id + "-Entity"})
	}
	return cs
}

func TestDesignAssignsAllModules(t *testing.T) {
	ids := []string{"a-module", "b-module", "c-module", "d-module"}
	plan, err := agent.New(3).Design(context.Background(), modules(ids...), contracts(ids...))
	if err != nil {
		t.Fatalf("Design() error: %v", err)
	}
	seen := map[string]int{}
	for _, tm := range plan.Teams {
		for _, m := range tm.Modules {
			seen[m]++
		}
		hasGen, hasEval := false, false
		for _, r := range tm.Roles {
			if r == "generator" {
				hasGen = true
			}
			if r == "evaluator" {
				hasEval = true
			}
		}
		if !hasGen || !hasEval {
			t.Fatalf("team %s missing roles: %+v", tm.ID, tm.Roles)
		}
		if tm.Budget.MaxContextTokens <= 0 || tm.Budget.MaxFixRounds <= 0 || tm.Budget.MaxWallClockMinutes <= 0 {
			t.Fatalf("invalid budget: %+v", tm.Budget)
		}
	}
	for _, id := range ids {
		if seen[id] != 1 {
			t.Fatalf("module %s assigned %d times", id, seen[id])
		}
	}
	if len(plan.Teams) > 3 {
		t.Fatalf("too many teams: %d", len(plan.Teams))
	}
	for _, tm := range plan.Teams {
		for _, r := range tm.Roles {
			found := false
			for _, p := range plan.Profiles {
				if p == r {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("role %q not in profiles", r)
			}
		}
	}
}

func TestDesignStable(t *testing.T) {
	ids := []string{"b-module", "a-module"}
	d := agent.New(2)
	a, err := d.Design(context.Background(), modules(ids...), contracts(ids...))
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Design(context.Background(), modules(ids...), contracts(ids...))
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("unstable:\n%s\n%s", ja, jb)
	}
}

func TestDesignRejectsInvalidModuleMap(t *testing.T) {
	_, err := agent.New(1).Design(context.Background(), domain.ModuleMap{}, contracts("a-module"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDesignRejectsMissingContract(t *testing.T) {
	_, err := agent.New(1).Design(context.Background(), modules("a-module"), contracts())
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDesignDefaultMaxParallel(t *testing.T) {
	plan, err := agent.New(0).Design(context.Background(), modules("a-module"), contracts("a-module"))
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Teams) != 1 {
		t.Fatalf("teams=%d", len(plan.Teams))
	}
}

func TestDesignContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := agent.New(1).Design(ctx, modules("a-module"), contracts("a-module"))
	if err == nil {
		t.Fatal("expected error")
	}
}
