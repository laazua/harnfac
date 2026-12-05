package agentexec

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"harnfac/internal/domain"
)

type fakeLLM struct {
	content string
	err     error
	wait    bool
	got     domain.LLMRequest
}

func (f *fakeLLM) Complete(ctx context.Context, req domain.LLMRequest) (domain.LLMResponse, error) {
	f.got = req
	if f.wait {
		<-ctx.Done()
		return domain.LLMResponse{}, ctx.Err()
	}
	if f.err != nil {
		return domain.LLMResponse{}, f.err
	}
	return domain.LLMResponse{Content: f.content, Model: "fake"}, nil
}

func request(ws string) domain.AgentRunRequest {
	return domain.AgentRunRequest{
		RunID:         "run-task-1",
		TaskID:        "task-1",
		AgentID:       "agent-1",
		WorkspaceID:   "ws-1",
		WorkspacePath: ws,
		Prompt:        "summarize the repo",
		SystemPrompt:  "be brief",
		Model:         "fake-model",
	}
}

func TestExecuteWritesOutput(t *testing.T) {
	ws := t.TempDir()
	fake := &fakeLLM{content: "hello"}
	st, err := New(fake).Execute(context.Background(), request(ws))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if st.Status != domain.RunStatusSucceeded {
		t.Fatalf("status=%q message=%q", st.Status, st.Message)
	}
	b, err := os.ReadFile(filepath.Join(ws, defaultOutputPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Fatalf("output=%q", b)
	}
	if fake.got.Prompt != "summarize the repo" || fake.got.System != "be brief" || fake.got.Model != "fake-model" {
		t.Fatalf("request not forwarded: %+v", fake.got)
	}
	log, err := os.ReadFile(st.LogPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "summarize the repo") {
		t.Fatalf("log leaked prompt: %s", log)
	}
}

func TestExecuteCustomOutputPath(t *testing.T) {
	ws := t.TempDir()
	req := request(ws)
	req.OutputPath = "docs/out.md"
	if _, err := New(&fakeLLM{content: "x"}).Execute(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ws, "docs", "out.md")); err != nil {
		t.Fatal(err)
	}
}

func TestExecuteLLMError(t *testing.T) {
	ws := t.TempDir()
	req := request(ws)
	st, err := New(&fakeLLM{err: errors.New("boom summarize the repo")}).Execute(context.Background(), req)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if st.Status != domain.RunStatusFailed || st.ErrorCode != string(domain.CodeLLMFailure) {
		t.Fatalf("status=%q code=%q", st.Status, st.ErrorCode)
	}
	if strings.Contains(st.Message, "summarize the repo") {
		t.Fatalf("status leaked prompt: %q", st.Message)
	}
}

func TestExecuteTimeout(t *testing.T) {
	ws := t.TempDir()
	req := request(ws)
	req.TimeoutSeconds = 1
	st, err := New(&fakeLLM{wait: true}).Execute(context.Background(), req)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if st.Status != domain.RunStatusTimedOut || st.ErrorCode != "timeout" {
		t.Fatalf("status=%q code=%q", st.Status, st.ErrorCode)
	}
	if time.Since(st.StartedAt) < time.Second {
		t.Fatal("returned before timeout")
	}
}
