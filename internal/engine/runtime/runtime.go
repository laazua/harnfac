package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"harnfac/internal/domain"
)

// Runner implements domain.AgentRuntime by executing local processes.
type Runner struct{}

// New creates an AgentRuntime.
func New() *Runner { return &Runner{} }

// Run executes the requested command and returns a terminal run status.
func (r *Runner) Run(ctx context.Context, req domain.AgentRunRequest) (domain.AgentRunStatus, error) {
	if r == nil {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "runtime is nil")
	}
	if err := req.Validate(); err != nil {
		return domain.AgentRunStatus{}, err
	}
	if len(req.Command) == 0 {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "agent runtime requires command")
	}
	if req.ApprovalRequired {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeApprovalRequired, "agent run requires approval")
	}
	wsPath := filepath.Clean(req.WorkspacePath)
	if !filepath.IsAbs(wsPath) {
		return domain.AgentRunStatus{}, domain.NewError(domain.CodeInvalidInput, "workspace_path must be absolute")
	}
	if st, err := os.Stat(wsPath); err != nil || !st.IsDir() {
		return domain.AgentRunStatus{}, domain.WrapError(domain.CodeInvalidInput, "workspace_path is not a directory", err)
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

	cmd := exec.CommandContext(runCtx, req.Command[0], req.Command[1:]...)
	cmd.Dir = wsPath
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Env = mergeEnv(req.Env)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	started := time.Now().UTC()
	runErr := cmd.Start()
	if runErr != nil {
		st := domain.AgentRunStatus{
			RunID:      req.RunID,
			TaskID:     req.TaskID,
			Status:     domain.RunStatusFailed,
			StartedAt:  started,
			FinishedAt: time.Now().UTC(),
			LogPath:    logPath,
			ErrorCode:  string(domain.CodeIOFailure),
			Message:    "start command failed",
		}
		_ = writeStatus(runDir, st)
		return st, nil
	}

	waitErr := cmd.Wait()
	finished := time.Now().UTC()
	st := domain.AgentRunStatus{
		RunID:      req.RunID,
		TaskID:     req.TaskID,
		StartedAt:  started,
		FinishedAt: finished,
		LogPath:    logPath,
	}

	switch {
	case waitErr == nil:
		code := 0
		st.Status = domain.RunStatusSucceeded
		st.ExitCode = &code
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		killProcessGroup(cmd)
		st.Status = domain.RunStatusTimedOut
		st.ErrorCode = "timeout"
		st.Message = "command timed out"
		if code, ok := exitCode(waitErr); ok {
			st.ExitCode = &code
		}
	case errors.Is(ctx.Err(), context.Canceled):
		killProcessGroup(cmd)
		st.Status = domain.RunStatusCanceled
		st.ErrorCode = "canceled"
		st.Message = "command canceled"
		if code, ok := exitCode(waitErr); ok {
			st.ExitCode = &code
		}
	default:
		st.Status = domain.RunStatusFailed
		st.ErrorCode = "exit_error"
		st.Message = "command exited with error"
		if code, ok := exitCode(waitErr); ok {
			st.ExitCode = &code
		} else {
			st.Message = fmt.Sprintf("command failed: %v", waitErr)
		}
	}

	if err := writeStatus(runDir, st); err != nil {
		return domain.AgentRunStatus{}, err
	}
	return st, nil
}

func mergeEnv(extra map[string]string) []string {
	if len(extra) == 0 {
		return os.Environ()
	}
	env := os.Environ()
	for k, v := range extra {
		if strings.TrimSpace(k) == "" {
			continue
		}
		env = append(env, k+"="+v)
	}
	return env
}

func exitCode(err error) (int, bool) {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), true
	}
	return 0, false
}

func killProcessGroup(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	pgid, err := syscall.Getpgid(cmd.Process.Pid)
	if err == nil && pgid > 0 {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		return
	}
	_ = cmd.Process.Kill()
}

func writeStatus(runDir string, st domain.AgentRunStatus) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "marshal run status", err)
	}
	b = append(b, '\n')
	path := filepath.Join(runDir, "status.json")
	tmp, err := os.CreateTemp(runDir, ".tmp-*")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create temp status", err).WithDetail("path", path)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "write temp status", err).WithDetail("path", path)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return domain.WrapError(domain.CodeIOFailure, "sync temp status", err).WithDetail("path", path)
	}
	if err := tmp.Close(); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "close temp status", err).WithDetail("path", path)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "chmod temp status", err).WithDetail("path", path)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "rename temp status", err).WithDetail("path", path)
	}
	syncDir(runDir)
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
