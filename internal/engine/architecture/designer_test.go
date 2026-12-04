package architecture_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/architecture"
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

func readGolden(t *testing.T, name string) domain.ArchitectureSpec {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var s domain.ArchitectureSpec
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func validReq() domain.RequirementSpec {
	return domain.RequirementSpec{
		Project: domain.ProjectProfile{Name: "task-board", Type: domain.ProjectTypeWeb, Summary: "Task board"},
		Capabilities: []domain.Capability{
			{ID: "task-create", Name: "Create task", Description: "Create tasks", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
			{ID: "task-track", Name: "Track task", Description: "Track tasks", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
		},
	}
}

func TestDesignValid(t *testing.T) {
	d := architecture.New(&fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "architecture-valid.json")}}, "m")
	got, err := d.Design(context.Background(), validReq())
	if err != nil {
		t.Fatalf("Design() error: %v", err)
	}
	want := readGolden(t, "valid.golden.json")
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.MarshalIndent(got, "", "  ")
		wj, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("mismatch\n got: %s\nwant: %s", gj, wj)
	}
}

func TestDesignRejectsInvalidRequirement(t *testing.T) {
	d := architecture.New(&fakeLLM{}, "m")
	_, err := d.Design(context.Background(), domain.RequirementSpec{})
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeContractViolation, err)
	}
}

func TestDesignNilLLM(t *testing.T) {
	d := architecture.New(nil, "m")
	_, err := d.Design(context.Background(), validReq())
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf() = %q, want %q", domain.CodeOf(err), domain.CodeInvalidInput)
	}
}

func TestDesignLLMError(t *testing.T) {
	d := architecture.New(&fakeLLM{err: os.ErrClosed}, "m")
	_, err := d.Design(context.Background(), validReq())
	if domain.CodeOf(err) != domain.CodeLLMFailure {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeLLMFailure, err)
	}
}

func TestDesignIllegalResponse(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    domain.Code
	}{
		{"empty", "", domain.CodeLLMFailure},
		{"bad json", "{", domain.CodeLLMFailure},
		{"unknown field", `{"style":"s","summary":"s","components":[{"id":"c1","name":"n","responsibility":"r"}],"stack":{"language":"go"},"boundaries":[{"module_hint":"m1","owns":["E"],"rationale":"r"}],"decisions":[{"id":"d1","decision":"d","rationale":"r"}],"extra":1}`, domain.CodeLLMFailure},
		{"trailing", `{"style":"s","summary":"s","components":[{"id":"c1","name":"n","responsibility":"task-create task-track"}],"stack":{"language":"go"},"boundaries":[{"module_hint":"m1","owns":["E"],"rationale":"r"}],"decisions":[{"id":"d1","decision":"d","rationale":"r"}]} {}`, domain.CodeLLMFailure},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := architecture.New(&fakeLLM{resp: domain.LLMResponse{Content: tt.content}}, "m")
			_, err := d.Design(context.Background(), validReq())
			if err == nil {
				t.Fatal("expected error")
			}
			if got := domain.CodeOf(err); got != tt.want {
				t.Fatalf("CodeOf()=%q want %q err=%v", got, tt.want, err)
			}
		})
	}
}

func TestDesignRequiresDecisions(t *testing.T) {
	content := `{"style":"s","summary":"s","components":[{"id":"c1","name":"n","responsibility":"task-create task-track"}],"stack":{"language":"go"},"boundaries":[{"module_hint":"m1","owns":["E"],"rationale":"r"}],"decisions":[]}`
	d := architecture.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validReq())
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf()=%q want %q err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestDesignRequiresCapabilityCoverage(t *testing.T) {
	content := `{"style":"s","summary":"s","components":[{"id":"c1","name":"n","responsibility":"does something else"}],"stack":{"language":"go"},"boundaries":[{"module_hint":"m1","owns":["E"],"rationale":"unrelated"}],"decisions":[{"id":"d1","decision":"d","rationale":"r"}]}`
	d := architecture.New(&fakeLLM{resp: domain.LLMResponse{Content: content}}, "m")
	_, err := d.Design(context.Background(), validReq())
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf()=%q want %q err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestDesignStable(t *testing.T) {
	d := architecture.New(&fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "architecture-valid.json")}}, "m")
	a, err := d.Design(context.Background(), validReq())
	if err != nil {
		t.Fatal(err)
	}
	b, err := d.Design(context.Background(), validReq())
	if err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatalf("unstable:\n%s\n%s", ja, jb)
	}
}
