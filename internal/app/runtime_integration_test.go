package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harnfac/internal/app"
	"harnfac/internal/domain"
)

// AT-16: a rejected approval terminates the task and leaves an audit trail.
func TestIntegrationApprovalRejection(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "rejected.marker")
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", ApprovalRequired: true, Command: []string{"bash", "-c", "touch " + marker}},
		},
	})

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath}, &stdout, &stderr); code != 7 {
		t.Fatalf("blocked code=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"approve", "--plan", planPath, "--task", "task-1", "--reject"}, &stdout, &stderr); code != 0 {
		t.Fatalf("reject code=%d stderr=%s", code, stderr.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--resume"}, &stdout, &stderr); code != 4 {
		t.Fatalf("rejected run code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("rejected task executed")
	}
	audit, err := os.ReadFile(filepath.Join(dir, ".harnfac", "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(audit), `"approval_rejected"`) {
		t.Fatalf("audit missing rejection event:\n%s", audit)
	}
}

// AT-17: resume trusts persisted state, skips finished tasks, runs the rest.
func TestIntegrationResumeFromPersistedState(t *testing.T) {
	dir := t.TempDir()
	done := filepath.Join(dir, "task-1.marker")
	next := filepath.Join(dir, "task-2.marker")
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{
			{ID: "task-1", AgentID: "agent-1", Command: []string{"bash", "-c", "touch " + done}},
			{ID: "task-2", AgentID: "agent-1", DependsOn: []string{"task-1"}, Command: []string{"bash", "-c", "touch " + next}},
		},
	})

	stateDir := filepath.Join(dir, ".harnfac", "state", "tasks")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	finished := domain.AgentRunStatus{
		RunID:      "run-task-1",
		TaskID:     "task-1",
		Status:     domain.RunStatusSucceeded,
		StartedAt:  time.Now().Add(-time.Minute).UTC(),
		FinishedAt: time.Now().Add(-time.Minute).UTC(),
	}
	b, err := json.Marshal(finished)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "task-1.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--resume"}, &stdout, &stderr); code != 0 {
		t.Fatalf("resume code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(done); !os.IsNotExist(err) {
		t.Fatal("succeeded task re-executed on resume")
	}
	if _, err := os.Stat(next); err != nil {
		t.Fatalf("dependent task did not run: %v", err)
	}
	audit, err := os.ReadFile(filepath.Join(dir, ".harnfac", "state", "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(audit), `"resume":"true"`) {
		t.Fatalf("audit missing resume marker:\n%s", audit)
	}
}
