package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harnfac/internal/app"
	"harnfac/internal/domain"
)

func writePlan(t *testing.T, dir string, plan domain.OrchestrationPlan) string {
	t.Helper()
	b, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "plan.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCLIOrchestrateSuccess(t *testing.T) {
	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"bash", "-c", "true"}},
		},
	})
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), `"succeeded"`) {
		t.Fatalf("stdout missing succeeded: %s", stdout.String())
	}
	if _, err := os.Stat(filepath.Join(dir, ".harnfac", "state", "report.json")); err != nil {
		t.Fatalf("report missing: %v", err)
	}
}

func TestCLIOrchestrateApprovalFlow(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "approved.marker")
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", ApprovalRequired: true, Command: []string{"bash", "-c", "touch " + marker}},
		},
	})
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr)
	if code != 7 {
		t.Fatalf("blocked code=%d stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("task ran before approval")
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"approve", "--plan", planPath, "--task", "task-1"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("approve code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"approved"`) {
		t.Fatalf("approve output: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--resume"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("resume code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("approved task did not run: %v", err)
	}
}

func TestCLIOrchestrateFailureExit(t *testing.T) {
	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"bash", "-c", "exit 3"}},
		},
	})
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr)
	if code != 4 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
}

func TestCLIHelpOrchestrate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"help", "orchestrate"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(stdout.String(), "orchestrate") {
		t.Fatalf("help output: %s", stdout.String())
	}
}

func TestCLIApproveList(t *testing.T) {
	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", ApprovalRequired: true, Command: []string{"true"}},
		},
	})
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr); code != 7 {
		t.Fatalf("blocked code=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"approve", "--plan", planPath, "--list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("list code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"pending"`) || !strings.Contains(stdout.String(), "task-1") {
		t.Fatalf("list output: %s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"approve", "--plan", planPath, "--task", "task-1"}, &stdout, &stderr); code != 0 {
		t.Fatalf("approve code=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"approve", "--plan", planPath, "--list"}, &stdout, &stderr); code != 0 {
		t.Fatalf("list code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"approved"`) {
		t.Fatalf("list after approve: %s", stdout.String())
	}
}

func TestCLIKeepWorkspaces(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "ws")
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"true"}},
		},
	})
	for i := 0; i < 3; i++ {
		var stdout, stderr bytes.Buffer
		if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--workspace-base", base, "--keep-workspaces", "1"}, &stdout, &stderr); code != 0 {
			t.Fatalf("run %d code=%d stderr=%s", i, code, stderr.String())
		}
	}
	entries, err := os.ReadDir(filepath.Join(base, "proj-1", "task-1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("retained %d workspaces, want 1", len(entries))
	}
}

func TestCLIOrchestrateTimeoutExit(t *testing.T) {
	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", TimeoutSeconds: 1, Command: []string{"bash", "-c", "sleep 5"}},
		},
	})
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr); code != 8 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}

func TestCLIOrchestrateCanceledExit(t *testing.T) {
	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"bash", "-c", "sleep 5"}},
		},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(ctx, []string{"orchestrate", "--plan", planPath}, &stdout, &stderr); code != 9 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
}

func TestCLIOrchestratePromptWithFixture(t *testing.T) {
	dir := t.TempDir()
	fixture := filepath.Join(dir, "llm.txt")
	if err := os.WriteFile(fixture, []byte("hello from llm"), 0o644); err != nil {
		t.Fatal(err)
	}
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Prompt: "SECRET-PROMPT", OutputPath: "notes/out.md"},
		},
	})
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--llm-fixture", fixture}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".harnfac", "workspaces", "proj-1", "task-1", "*", "notes", "out.md"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("output workspace missing: %v %v", matches, err)
	}
	b, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello from llm" {
		t.Fatalf("output=%q", b)
	}
	logs, _ := filepath.Glob(filepath.Join(filepath.Dir(matches[0]), "..", ".harnfac", "runs", "run-task-1", "log.txt"))
	if len(logs) != 1 {
		t.Fatalf("run log missing: %v", logs)
	}
	for _, log := range logs {
		lb, _ := os.ReadFile(log)
		if strings.Contains(string(lb), "SECRET-PROMPT") {
			t.Fatalf("log leaked prompt: %s", lb)
		}
	}
}

func TestCLIOrchestrateLLMFailureExit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"SECRET-PROMPT boom"}}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Prompt: "SECRET-PROMPT"},
		},
	})
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{
		"orchestrate", "--plan", planPath,
		"--llm-base-url", srv.URL, "--llm-model", "test-model",
	}, &stdout, &stderr)
	if code != 5 {
		t.Fatalf("code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if strings.Contains(stdout.String()+stderr.String(), "SECRET-PROMPT") {
		t.Fatalf("prompt leaked: stdout=%s stderr=%s", stdout.String(), stderr.String())
	}
}
