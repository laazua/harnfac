package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"harnfac/internal/app"
	"harnfac/internal/domain"
)

// TestHelperOrchestrateProcess is the child half of the SIGKILL crash test.
func TestHelperOrchestrateProcess(t *testing.T) {
	plan := os.Getenv("HARNFAC_HELPER_PLAN")
	if plan == "" {
		return
	}
	os.Exit(app.RunCLI(context.Background(), []string{"orchestrate", "--plan", plan}, os.Stdout, os.Stderr))
}

// AT-17 (real crash): kill the orchestrator mid-task, then resume from disk.
func TestIntegrationCrashThenResume(t *testing.T) {
	dir := t.TempDir()
	started := filepath.Join(dir, "started.marker")
	pidFile := filepath.Join(dir, "task.pid")
	recovered := filepath.Join(dir, "recovered.marker")
	planPath := writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{{
			ID:      "task-1",
			AgentID: "agent-1",
			Command: []string{"bash", "-c", fmt.Sprintf("echo $$ > %s; touch %s; sleep 30", pidFile, started)},
		}},
	})

	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperOrchestrateProcess$")
	cmd.Env = append(os.Environ(), "HARNFAC_HELPER_PLAN="+planPath)
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}

	if !waitForFile(started, 5*time.Second) {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("task never started; output:\n%s", output.String())
	}
	if err := cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("kill orchestrator: %v", err)
	}
	_ = cmd.Wait()

	// The runtime gives the task its own process group; clean it up.
	if b, err := os.ReadFile(pidFile); err == nil {
		var pid int
		if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &pid); err == nil && pid > 0 {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}

	stateFile := filepath.Join(dir, ".harnfac", "state", "tasks", "task-1.json")
	if _, err := os.Stat(stateFile); !os.IsNotExist(err) {
		t.Fatalf("killed task left a terminal state file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".harnfac", "state", "audit.jsonl")); err != nil {
		t.Fatalf("audit log missing after crash: %v", err)
	}

	// Resume with a fast command; the interrupted task must run again.
	planPath = writePlan(t, dir, domain.OrchestrationPlan{
		ProjectID: "proj-1",
		Tasks: []domain.OrchestrationTask{{
			ID:      "task-1",
			AgentID: "agent-1",
			Command: []string{"bash", "-c", "touch " + recovered},
		}},
	})
	var stdout, stderr bytes.Buffer
	if code := app.RunCLI(context.Background(), []string{"orchestrate", "--plan", planPath, "--resume"}, &stdout, &stderr); code != 0 {
		t.Fatalf("resume code=%d stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	if _, err := os.Stat(recovered); err != nil {
		t.Fatalf("interrupted task did not resume: %v", err)
	}
}

func waitForFile(path string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}
