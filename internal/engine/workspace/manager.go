package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"harnfac/internal/domain"
)

// Manager implements domain.WorkspaceManager using local filesystem directories.
type Manager struct {
	baseDir string
}

// New creates a workspace manager rooted at baseDir.
func New(baseDir string) *Manager {
	return &Manager{baseDir: filepath.Clean(baseDir)}
}

// Prepare validates the request and creates an isolated workspace directory.
func (m *Manager) Prepare(ctx context.Context, req domain.WorkspaceRequest) (domain.Workspace, error) {
	if m == nil {
		return domain.Workspace{}, domain.NewError(domain.CodeInvalidInput, "workspace manager is nil")
	}
	if err := req.Validate(); err != nil {
		return domain.Workspace{}, err
	}
	base, err := m.resolveBase(req.BaseDir)
	if err != nil {
		return domain.Workspace{}, err
	}
	if err := validateSegment("project_id", req.ProjectID); err != nil {
		return domain.Workspace{}, err
	}
	if err := validateSegment("task_id", req.TaskID); err != nil {
		return domain.Workspace{}, err
	}

	id, err := newID()
	if err != nil {
		return domain.Workspace{}, domain.WrapError(domain.CodeIOFailure, "generate workspace id", err)
	}
	wsPath := filepath.Join(base, req.ProjectID, req.TaskID, id)
	if err := ensureWithin(base, wsPath); err != nil {
		return domain.Workspace{}, err
	}
	if req.Branch != "" {
		if err := m.addWorktree(ctx, base, wsPath, req.Branch); err != nil {
			return domain.Workspace{}, err
		}
	} else {
		if err := os.MkdirAll(wsPath, 0o755); err != nil {
			return domain.Workspace{}, domain.WrapError(domain.CodeIOFailure, "create workspace directory", err).WithDetail("path", wsPath)
		}
	}

	ws := domain.Workspace{
		WorkspaceID:   "ws-" + id,
		ProjectID:     req.ProjectID,
		TaskID:        req.TaskID,
		Path:          wsPath,
		Status:        domain.WorkspaceStatusReady,
		CreatedAt:     time.Now().UTC(),
		CleanupPolicy: "manual",
	}
	if err := ws.Validate(); err != nil {
		_ = os.RemoveAll(wsPath)
		return domain.Workspace{}, err
	}
	return ws, nil
}

// Cleanup removes a workspace directory if it is within the manager base.
func (m *Manager) Cleanup(ctx context.Context, ws domain.Workspace) error {
	if m == nil {
		return domain.NewError(domain.CodeInvalidInput, "workspace manager is nil")
	}
	if strings.TrimSpace(ws.Path) == "" {
		return domain.NewError(domain.CodeInvalidInput, "workspace.path is required")
	}
	if err := ensureWithin(m.baseDir, ws.Path); err != nil {
		return err
	}
	// Never delete the base itself.
	if filepath.Clean(ws.Path) == m.baseDir {
		return domain.NewError(domain.CodeContractViolation, "refusing to delete workspace base dir")
	}
	if err := m.removeWorktreeIfPresent(ctx, ws.Path); err != nil {
		return err
	}
	if _, err := os.Stat(ws.Path); os.IsNotExist(err) {
		return nil
	}
	if err := os.RemoveAll(ws.Path); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "cleanup workspace", err).WithDetail("path", ws.Path)
	}
	return nil
}

func (m *Manager) resolveBase(reqBase string) (string, error) {
	base := filepath.Clean(reqBase)
	if base == "" {
		return "", domain.NewError(domain.CodeInvalidInput, "workspace_request.base_dir is required")
	}
	// Request base must match manager base to avoid escaping approved root.
	if base != m.baseDir {
		return "", domain.NewError(domain.CodeContractViolation, "workspace_request.base_dir must match manager base")
	}
	return base, nil
}

func validateSegment(field, value string) error {
	if strings.TrimSpace(value) == "" {
		return domain.Errorf(domain.CodeInvalidInput, "%s is required", field)
	}
	if value == "." || value == ".." {
		return domain.Errorf(domain.CodeInvalidInput, "%s %q is invalid", field, value)
	}
	if strings.Contains(value, "/") || strings.Contains(value, "\\") {
		return domain.Errorf(domain.CodeInvalidInput, "%s %q must not contain path separators", field, value)
	}
	if filepath.Clean(value) != value {
		return domain.Errorf(domain.CodeInvalidInput, "%s %q is not a clean segment", field, value)
	}
	return nil
}

func ensureWithin(base, target string) error {
	base = filepath.Clean(base)
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return domain.WrapError(domain.CodeInvalidInput, "resolve workspace path", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return domain.Errorf(domain.CodeContractViolation, "path %q escapes base %q", target, base)
	}
	return nil
}

func newID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func (m *Manager) addWorktree(ctx context.Context, base, wsPath, branch string) error {
	if !isGitRepo(base) {
		return domain.NewError(domain.CodeInvalidInput, "workspace branch requested but base_dir is not a git repository")
	}
	if err := os.MkdirAll(filepath.Dir(wsPath), 0o755); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create workspace parent directory", err)
	}
	cmd := exec.CommandContext(ctx, "git", "worktree", "add", "--detach", wsPath, branch)
	cmd.Dir = base
	out, err := cmd.CombinedOutput()
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "git worktree add failed", err).WithDetail("output", strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) removeWorktreeIfPresent(ctx context.Context, wsPath string) error {
	// A git worktree has a .git file pointing to the main repo.
	gitEntry := filepath.Join(wsPath, ".git")
	info, err := os.Stat(gitEntry)
	if err != nil {
		return nil
	}
	if info.IsDir() {
		return nil // regular git repo, not a worktree; let RemoveAll handle cautiously? better skip
	}
	cmd := exec.CommandContext(ctx, "git", "worktree", "remove", "--force", wsPath)
	cmd.Dir = m.baseDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "git worktree remove failed", err).WithDetail("output", strings.TrimSpace(string(out)))
	}
	return nil
}

func isGitRepo(dir string) bool {
	cmd := exec.Command("git", "-C", dir, "rev-parse", "--git-dir")
	return cmd.Run() == nil
}
