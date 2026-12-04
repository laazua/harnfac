package requirement_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harnfac/internal/domain"
	"harnfac/internal/engine/requirement"
)

type fakeLLM struct {
	resp    domain.LLMResponse
	err     error
	lastReq domain.LLMRequest
	calls   int
}

func (f *fakeLLM) Complete(_ context.Context, req domain.LLMRequest) (domain.LLMResponse, error) {
	f.calls++
	f.lastReq = req
	if f.err != nil {
		return domain.LLMResponse{}, f.err
	}
	return f.resp, nil
}

func readFixture(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join("..", "..", "..", "testdata", "llm", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture %s: %v", path, err)
	}
	return string(data)
}

func readGolden(t *testing.T, name string) domain.RequirementSpec {
	t.Helper()
	path := filepath.Join("testdata", name)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	var spec domain.RequirementSpec
	if err := json.Unmarshal(data, &spec); err != nil {
		t.Fatalf("unmarshal golden %s: %v", path, err)
	}
	return spec
}

func TestAnalyzeSampleGoals(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		golden     string
		goal       domain.GoalInput
		wantMinCap int
	}{
		{
			name:    "web",
			fixture: "requirement-web.json",
			golden:  "web.golden.json",
			goal: domain.GoalInput{
				Goal:        "Build a web task board where users can create and track tasks",
				ProjectType: domain.ProjectTypeWeb,
			},
			wantMinCap: 1,
		},
		{
			name:    "backend",
			fixture: "requirement-backend.json",
			golden:  "backend.golden.json",
			goal: domain.GoalInput{
				Goal:        "Build a backend API for managing orders",
				ProjectType: domain.ProjectTypeBackend,
			},
			wantMinCap: 1,
		},
		{
			name:    "cli",
			fixture: "requirement-cli.json",
			golden:  "cli.golden.json",
			goal: domain.GoalInput{
				Goal:        "Build a CLI tool that generates reports from files",
				ProjectType: domain.ProjectTypeCLI,
			},
			wantMinCap: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			llm := &fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, tt.fixture), Model: "fixture"}}
			a := requirement.New(llm, "fixture-model")
			got, err := a.Analyze(context.Background(), tt.goal)
			if err != nil {
				t.Fatalf("Analyze() error: %v", err)
			}
			if len(got.Capabilities) < tt.wantMinCap {
				t.Fatalf("capabilities = %d, want >= %d", len(got.Capabilities), tt.wantMinCap)
			}
			for i, c := range got.Capabilities {
				if c.ID == "" || c.Confidence == "" || c.Source == "" {
					t.Fatalf("capabilities[%d] missing required fields: %+v", i, c)
				}
			}
			want := readGolden(t, tt.golden)
			if !reflect.DeepEqual(got, want) {
				gotJSON, _ := json.MarshalIndent(got, "", "  ")
				wantJSON, _ := json.MarshalIndent(want, "", "  ")
				t.Fatalf("Analyze() mismatch\n got: %s\nwant: %s", gotJSON, wantJSON)
			}
		})
	}
}

func TestAnalyzeVagueGoalProducesBlockingQuestion(t *testing.T) {
	llm := &fakeLLM{resp: domain.LLMResponse{Content: readFixture(t, "requirement-vague.json")}}
	a := requirement.New(llm, "")
	got, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "build me an app"})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	found := false
	for _, q := range got.Questions {
		if q.Blocking {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected blocking question, got %+v", got.Questions)
	}
	want := readGolden(t, "vague.golden.json")
	if !reflect.DeepEqual(got, want) {
		gotJSON, _ := json.MarshalIndent(got, "", "  ")
		wantJSON, _ := json.MarshalIndent(want, "", "  ")
		t.Fatalf("vague golden mismatch\n got: %s\nwant: %s", gotJSON, wantJSON)
	}
}

func TestAnalyzeIllegalLLMResponse(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    domain.Code
	}{
		{"empty", "", domain.CodeLLMFailure},
		{"invalid json", "{", domain.CodeLLMFailure},
		{"unknown field", `{"project":{"name":"x","type":"cli","summary":"s"},"capabilities":[],"extra":1}`, domain.CodeLLMFailure},
		{"trailing content", `{"project":{"name":"x","type":"cli","summary":"s"},"capabilities":[{"id":"c1","name":"n","description":"d","confidence":"confirmed","source":"goal"}]} {}`, domain.CodeLLMFailure},
		{"missing capability fields", `{"project":{"name":"x","type":"cli","summary":"s"},"capabilities":[{"id":"c1","name":"n","description":"d","confidence":"confirmed"}]}`, domain.CodeContractViolation},
		{"no capabilities", `{"project":{"name":"x","type":"cli","summary":"s"},"capabilities":[]}`, domain.CodeContractViolation},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			llm := &fakeLLM{resp: domain.LLMResponse{Content: tt.content}}
			a := requirement.New(llm, "m")
			_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a CLI for reports"})
			if err == nil {
				t.Fatal("expected error")
			}
			if got := domain.CodeOf(err); got != tt.want {
				t.Fatalf("CodeOf() = %q, want %q, err=%v", got, tt.want, err)
			}
		})
	}
}

func TestAnalyzeSameFixtureStable(t *testing.T) {
	content := readFixture(t, "requirement-web.json")
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	input := domain.GoalInput{Goal: "Build a web task board where users can create and track tasks", ProjectType: domain.ProjectTypeWeb}

	first, err := a.Analyze(context.Background(), input)
	if err != nil {
		t.Fatalf("first Analyze() error: %v", err)
	}
	second, err := a.Analyze(context.Background(), input)
	if err != nil {
		t.Fatalf("second Analyze() error: %v", err)
	}
	b1, _ := json.Marshal(first)
	b2, _ := json.Marshal(second)
	if string(b1) != string(b2) {
		t.Fatalf("output not stable:\n%s\n%s", b1, b2)
	}
}

func TestAnalyzeRejectsInvalidInput(t *testing.T) {
	a := requirement.New(&fakeLLM{}, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{})
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf() = %q, want %q", domain.CodeOf(err), domain.CodeInvalidInput)
	}
}

func TestAnalyzeRejectsNilLLM(t *testing.T) {
	a := requirement.New(nil, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "build a cli"})
	if domain.CodeOf(err) != domain.CodeInvalidInput {
		t.Fatalf("CodeOf() = %q, want %q", domain.CodeOf(err), domain.CodeInvalidInput)
	}
}

func TestAnalyzeLLMError(t *testing.T) {
	llm := &fakeLLM{err: os.ErrClosed}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a backend API"})
	if domain.CodeOf(err) != domain.CodeLLMFailure {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeLLMFailure, err)
	}
}

func TestAnalyzeNormalizesOrder(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"cli","summary":"s"},
  "capabilities": [
    {"id":"z-cap","name":"Z","description":"d","confidence":"confirmed","source":"goal"},
    {"id":"a-cap","name":"A","description":"d","confidence":"confirmed","source":"goal"}
  ],
  "questions": [
    {"id":"q2","text":"t2","blocking":false,"impact":"low"},
    {"id":"q1","text":"t1","blocking":false,"impact":"low"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	got, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a CLI report generator for CSV files"})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
	if got.Capabilities[0].ID != "a-cap" || got.Capabilities[1].ID != "z-cap" {
		t.Fatalf("capabilities not sorted: %+v", got.Capabilities)
	}
	if got.Questions[0].ID != "q1" || got.Questions[1].ID != "q2" {
		t.Fatalf("questions not sorted: %+v", got.Questions)
	}
}

func TestAnalyzeRejectsConfirmedFromAssumption(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"cli","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"confirmed","source":"assumed by model"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a CLI report generator"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeVagueGoalWithoutBlockingQuestionFails(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"unknown","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"assumed","source":"assumed"}
  ],
  "questions": [
    {"id":"q1","text":"maybe?","blocking":false,"impact":"low"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "build me an app"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeRejectsConfirmedNFRWithoutEvidence(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"backend","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"confirmed","source":"goal"}
  ],
  "non_functional": [
    {"id":"n1","category":"security","requirement":"Must use hardware security module","confidence":"confirmed"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a backend API for orders"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeRejectsConfirmedRuleWithoutEvidence(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"backend","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"confirmed","source":"goal"}
  ],
  "rules": [
    {"id":"r1","statement":"All payments must be settled through blockchain","confidence":"confirmed"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a backend API for orders"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeAllowsConfirmedNFRWithEvidence(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"backend","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"confirmed","source":"goal"}
  ],
  "non_functional": [
    {"id":"n1","category":"security","requirement":"Must use HTTPS for all requests","confidence":"confirmed"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a backend API for orders, must use HTTPS for all requests"})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
}

func TestAnalyzeArchitectureUnknownRequiresBlockingQuestion(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"unknown","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"N","description":"d","confidence":"confirmed","source":"goal"}
  ],
  "questions": [
    {"id":"q1","text":"maybe?","blocking":false,"impact":"low"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build an order management backend for small shops"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeShortClearGoalNotRejectedAsVague(t *testing.T) {
	content := `{
  "project": {"name":"todo-cli","type":"cli","summary":"s"},
  "capabilities": [
    {"id":"c1","name":"Manage todos","description":"d","confidence":"confirmed","source":"goal"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "CLI TODO app"})
	if err != nil {
		t.Fatalf("Analyze() error: %v", err)
	}
}

func TestAnalyzeRejectsConfirmedNFRTokenOverlapBypass(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"backend","summary":"Order API backend"},
  "capabilities": [
    {"id":"c1","name":"Orders","description":"Manage orders via API","confidence":"confirmed","source":"goal"}
  ],
  "non_functional": [
    {"id":"n1","category":"storage","requirement":"Orders must be stored in blockchain ledger","confidence":"confirmed"}
  ],
  "assumptions": [
    {"id":"a1","statement":"Data will be persisted in a database","impact":"medium"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build a backend API for orders"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}

func TestAnalyzeRejectsKnownTypeWithoutArchitectureSignal(t *testing.T) {
	content := `{
  "project": {"name":"p","type":"backend","summary":"Order management backend"},
  "capabilities": [
    {"id":"c1","name":"Orders","description":"Manage shop orders","confidence":"confirmed","source":"goal"}
  ],
  "assumptions": [
    {"id":"a1","statement":"The team is small","impact":"low"}
  ]
}`
	llm := &fakeLLM{resp: domain.LLMResponse{Content: content}}
	a := requirement.New(llm, "m")
	_, err := a.Analyze(context.Background(), domain.GoalInput{Goal: "Build an order management backend for small shops"})
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf() = %q, want %q, err=%v", domain.CodeOf(err), domain.CodeValidationFailed, err)
	}
}
