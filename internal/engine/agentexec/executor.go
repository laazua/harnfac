// Package agentexec executes prompt-based agent tasks with an LLM.
package agentexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"harnfac/internal/domain"
)

const defaultOutputPath = "agent-output.md"

// Executor implements domain.AgentExecutor over a provider-neutral LLM.
type Executor struct {
	llm domain.LLM
}

// New creates an LLM task executor.
func New(llm domain.LLM) *Executor { return &Executor{llm: llm} }

// Execute sends the task prompt to the LLM and writes the response into the workspace.
func (e *Executor) Execute(ctx context.Context, req domain.AgentRunRequest) (domain.AgentRunStatus, error) {
	if e == nil || e.llm == nil {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "agent executor requires an llm client")
	}
	if err := req.Validate(); err != nil {
		return domain.AgentRunStatus{}, err
	}
	if len(req.Command) > 0 {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "agent executor requires prompt, not command")
	}
	if req.ApprovalRequired {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeApprovalRequired, "agent task requires approval")
	}
	wsPath := filepath.Clean(req.WorkspacePath)
	if !filepath.IsAbs(wsPath) {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "workspace_path must be absolute")
	}
	if st, err := os.Stat(wsPath); err != nil || !st.IsDir() {
		return domain.AgentRunStatus{}, domain.WrapError(domain.CodeInvalidInput, "workspace_path is not a directory", err)
	}
	outputPath := req.OutputPath
	if outputPath == "" {
		outputPath = defaultOutputPath
	}

	runDir := filepath.Join(wsPath, ".harnfac", "runs", req.RunID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		return domain.AgentRunStatus{}, domain.WrapError(domain.CodeIOFailure, "create run dir", err)
	}
	logPath := filepath.Join(runDir, "log.txt")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return domain.AgentRunStatus{}, domain.WrapError(domain.CodeIOFailure, "open log file", err)
	}
	defer logFile.Close()

	timeout := req.TimeoutSeconds
	if timeout <= 0 {
		timeout = 3600
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	started := time.Now().UTC()
	resp, llmErr := e.llm.Complete(runCtx, domain.LLMRequest{
		Model:     req.Model,
		System:    req.SystemPrompt,
		Prompt:    req.Prompt,
		MaxTokens: req.MaxTokens,
	})
	finished := time.Now().UTC()
	st := domain.AgentRunStatus{
		RunID:      req.RunID,
		TaskID:     req.TaskID,
		StartedAt:  started,
		FinishedAt: finished,
		LogPath:    logPath,
	}

	if llmErr != nil {
		switch {
		case errors.Is(runCtx.Err(), context.DeadlineExceeded):
			st.Status = domain.RunStatusTimedOut
			st.ErrorCode = "timeout"
			st.Message = "llm call timed out"
		case errors.Is(ctx.Err(), context.Canceled):
			st.Status = domain.RunStatusCanceled
			st.ErrorCode = "canceled"
			st.Message = "llm call canceled"
		default:
			st.Status = domain.RunStatusFailed
			st.ErrorCode = string(domain.CodeLLMFailure)
			st.Message = sanitizeError(llmErr, req.Prompt, req.SystemPrompt)
		}
		fmt.Fprintf(logFile, "status=%s error=%s\n", st.Status, st.ErrorCode)
		if err := writeStatus(runDir, st); err != nil {
			return domain.AgentRunStatus{}, err
		}
		return st, nil
	}

	if err := writeOutput(wsPath, outputPath, resp.Content); err != nil {
		st.Status = domain.RunStatusFailed
		st.ErrorCode = string(domain.CodeIOFailure)
		st.Message = "write agent output failed"
		fmt.Fprintf(logFile, "status=%s error=%s\n", st.Status, st.ErrorCode)
		if werr := writeStatus(runDir, st); werr != nil {
			return domain.AgentRunStatus{}, werr
		}
		return st, nil
	}
	st.Status = domain.RunStatusSucceeded
	fmt.Fprintf(logFile, "status=%s model=%s prompt_bytes=%d output_bytes=%d output=%s\n",
		st.Status, resp.Model, len(req.Prompt), len(resp.Content), outputPath)
	if err := writeStatus(runDir, st); err != nil {
		return domain.AgentRunStatus{}, err
	}
	return st, nil
}

func writeOutput(wsPath, rel, content string) error {
	path := filepath.Join(wsPath, filepath.FromSlash(rel))
	if err := ensureWithin(wsPath, path); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create output dir", err)
	}
	return writeFileAtomic(path, []byte(content))
}

// sanitizeError keeps diagnostics useful without persisting prompts or secrets.
func sanitizeError(err error, secrets ...string) string {
	msg := err.Error()
	for _, s := range secrets {
		if strings.TrimSpace(s) != "" {
			msg = strings.ReplaceAll(msg, s, "[redacted]")
		}
	}
	runes := []rune(msg)
	if len(runes) > 300 {
		msg = string(runes[:300]) + "..."
	}
	return msg
}

func ensureWithin(base, target string) error {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return domain.WrapError(domain.CodeInvalidInput, "resolve output path", err)
	}
	if rel == ".." || len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator) {
		return domain.Errorf(domain.CodeInvalidInput, "output path %q escapes workspace", target)
	}
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create temp output", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "write temp output", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "sync temp output", err)
	}
	if err := tmp.Close(); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "close temp output", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "chmod temp output", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "rename temp output", err)
	}
	syncDir(dir)
	return nil
}

func syncDir(dir string) {
	d, err := os.Open(dir)
	if err != nil {
		return
	}
	defer d.Close()
	_ = d.Sync()
}

func writeStatus(runDir string, st domain.AgentRunStatus) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "marshal run status", err)
	}
	b = append(b, '\n')
	if err := writeFileAtomic(filepath.Join(runDir, "status.json"), b); err != nil {
		return err
	}
	return nil
}
