package module_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/module"
)

type fakeLLM struct {
	resp domain.LLMResponse
	err  error
}

func (f *fakeLLM) Complete(_ context.Context, _ domain.LLMRequest) (domain.LLMResponse, error) {
	if f.err != nil {
		return domain.LLMResponse{}, f.err
	}
	return f.resp, nil
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "llm", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func readGolden(t *testing.T, name string) domain.ModuleMap {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var m domain.ModuleMap
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func validReq() domain.RequirementSpec {
	return domain.RequirementSpec{
		Project: domain.ProjectProfile{Name: "app", Type: domain.ProjectTypeBackend, Summary: "s"},
		Capabilities: []domain.Capability{
			{ID: "order-create", Name: "Order Create", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
			{ID: "order-query", Name: "Order Query", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
			{ID: "user-query", Name: "User Query", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
		},
	}
}

func validArch() domain.ArchitectureSpec {
	return domain.ArchitectureSpec{
		Style: "modular-monolith", Summary: "s",
		Components: []domain.Component{{ID: "task", Name: "Task", Responsibility: "task"}},
		Stack:      domain.TechnologyStack{Language: "go"},
		Boundaries: []domain.Boundary{{ModuleHint: "task-module", Owns: []string{"Task"}, Rationale: "r"}},
		Decisions:  []domain.ArchitectureDecision{{ID: "d1", Decision: "d", Rationale: "r"}},
	}
}

func TestDecomposeValid(t *testing.T) {
	d := module.New(&fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "module-valid.json")}}, "m")
	got, err := d.Decompose(context.Background(), validReq(), validArch())
	if err != nil {
		t.Fatalf("Decompose() error: %v", err)
	}
	want := readGolden(t, "valid.golden.json")
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", "  ")
		wj, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("mismatch\n got: %s\nwant: %s", gj, wj)
	}
	for _, m := range got.Modules {
		if len(m.Scope) == 0 || len(m.Provides) == 0 || len(m.Deliverables) == 0 || len(m.Acceptance) == 0 {
			t.Fatalf("module %s missing required fields", m.ID)
		}
	}
}

func TestDecomposeInvalidInput(t *testing.T) {
	d := module.New(&fakeLLM{}, "m")
	_, err := d.Decompose(context.Background(), domain.RequirementSpec{}, validArch())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
	_, err = d.Decompose(context.Background(), validReq(), domain.ArchitectureSpec{})
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDecomposeNilLLM(t *testing.T) {
	_, err := module.New(nil, "m").Decompose(context.Background(), validReq(), validArch())
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDecomposeOwnershipConflict(t *testing.T) {
	content := `{"modules":[{"id":"a-module","responsibility":"A","scope":["order-create","order-query","user-query"],"owns":["X"],"provides":[{"id":"a.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]},{"id":"b-module","responsibility":"B","scope":[],"owns":["X"],"provides":[{"id":"b.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]}]}`
	_, err := module.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m").Decompose(context.Background(), validReq(), validArch())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDecomposeCapabilityCoverage(t *testing.T) {
	content := `{"modules":[{"id":"a-module","responsibility":"A","scope":["order-create"],"owns":["X"],"provides":[{"id":"a.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]}]}`
	_, err := module.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m").Decompose(context.Background(), validReq(), validArch())
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDecomposeIllegalResponse(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    domain.Code
	}{
		{"empty", "", domain.CodeLLMFailure},
		{"bad json", "{", domain.CodeLLMFailure},
		{"unknown field", `{"modules":[],"extra":1}`, domain.CodeLLMFailure},
		{"trailing", `{"modules":[{"id":"a-module","responsibility":"A","scope":["order-create","order-query","user-query"],"owns":["X"],"provides":[{"id":"a.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]}]} {}`, domain.CodeLLMFailure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := module.New(&fakeLLM{resp: domain.LLMResponse{Content: tt.content}}, "m").Decompose(context.Background(), validReq(), validArch())
			if err == nil {
				t.Fatal("expected error")
			}
			if got := domain.CodeOf(err); got != tt.want {
				t.Fatalf("CodeOf()=%q want %q err=%v", got, tt.want, err)
			}
		})
	}
}

func TestDecomposeStable(t *testing.T) {
	d := module.New(&fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "module-valid.json")}}, "m")
	a, err := d.Decompose(context.Background(), validReq(), validArch())
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Decompose(context.Background(), validReq(), validArch())
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("unstable")
	}
}

func TestDecomposeLLMError(t *testing.T) {
	_, err := module.New(&fakeLLM{err: os.ErrClosed}, "m").Decompose(context.Background(), validReq(), validArch())
	if domain.CodeOf(err) != domain.CodeLLMFailure {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestDecomposeDuplicateResponsibility(t *testing.T) {
	content := `{"modules":[{"id":"a-module","responsibility":"Same thing","scope":["order-create","order-query"],"owns":["X"],"provides":[{"id":"a.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]},{"id":"b-module","responsibility":"same thing","scope":["user-query"],"owns":["Y"],"provides":[{"id":"b.op","kind":"api","description":"d"}],"deliverables":["d"],"acceptance":["a"]}]}`
	_, err := module.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m").Decompose(context.Background(), validReq(), validArch())
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}
