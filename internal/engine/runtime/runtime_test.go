package runtime

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"harnfac/internal/domain"
)

func TestRunSuccess(t *testing.T) {
	ws := t.TempDir()
	r := New()
	st, err := r.Run(context.Background(), domain.AgentRunRequest{
		RunID:         "run-1",
		TaskID:        "task-1",
		AgentID:       "agent-1",
		WorkspaceID:   "ws-1",
		WorkspacePath: ws,
		Command:       []string{"bash", "-c", "echo hello"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if st.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q message=%q", st.Status, st.Message)
	}
	if st.ExitCode == nil || *st.ExitCode != 0 {
		t.Fatalf("exit_code=%v", st.ExitCode)
	}
	if st.LogPath == "" {
		t.Fatal("expected log path")
	}
	b, err := os.ReadFile(st.LogPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if !strings.Contains(string(b), "hello") {
		t.Fatalf("log missing output: %q", string(b))
	}
}

func TestRunFailureExitCode(t *testing.T) {
	ws := t.TempDir()
	r := New()
	st, err := r.Run(context.Background(), domain.AgentRunRequest{
		RunID:         "run-2",
		TaskID:        "task-1",
		AgentID:       "agent-1",
		WorkspaceID:   "ws-1",
		WorkspacePath: ws,
		Command:       []string{"bash", "-c", "exit 7"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if st.Status != domain.RunStatusFailed {
		t.Fatalf("status=%q", st.Status)
	}
	if st.ExitCode == nil || *st.ExitCode != 7 {
		t.Fatalf("exit_code=%v", st.ExitCode)
	}
}

func TestRunTimeout(t *testing.T) {
	ws := t.TempDir()
	r := New()
	st, err := r.Run(context.Background(), domain.AgentRunRequest{
		RunID:          "run-3",
		TaskID:         "task-1",
		AgentID:        "agent-1",
		WorkspaceID:    "ws-1",
		WorkspacePath:  ws,
		Command:        []string{"bash", "-c", "sleep 10"},
		TimeoutSeconds: 1,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if st.Status != domain.RunStatusTimedOut {
		t.Fatalf("status=%q message=%q", st.Status, st.Message)
	}
}

func TestRunCancel(t *testing.T) {
	ws := t.TempDir()
	r := New()
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(200 * time.Millisecond)
		cancel()
	}()
	st, err := r.Run(ctx, domain.AgentRunRequest{
		RunID:         "run-4",
		TaskID:        "task-1",
		AgentID:       "agent-1",
		WorkspaceID:   "ws-1",
		WorkspacePath: ws,
		Command:       []string{"bash", "-c", "sleep 10"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if st.Status != domain.RunStatusCanceled {
		t.Fatalf("status=%q message=%q", st.Status, st.Message)
	}
}

func TestRunDoesNotLogEnvSecrets(t *testing.T) {
	ws := t.TempDir()
	r := New()
	secret := "super-secret-value"
	st, err := r.Run(context.Background(), domain.AgentRunRequest{
		RunID:         "run-5",
		TaskID:        "task-1",
		AgentID:       "agent-1",
		WorkspaceID:   "ws-1",
		WorkspacePath: ws,
		Command:       []string{"bash", "-c", "echo ok"},
		Env:           map[string]string{"MY_SECRET": secret},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	b, err := os.ReadFile(st.LogPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	if strings.Contains(string(b), secret) {
		t.Fatalf("log leaked secret")
	}
	statusB, err := os.ReadFile(strings.TrimSuffix(st.LogPath, "log.txt") + "status.json")
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	if strings.Contains(string(statusB), secret) {
		t.Fatalf("status leaked secret")
	}
}
