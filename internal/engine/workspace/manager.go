package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"harnfac/internal/domain"
)

// Manager implements domain.WorkspaceManager using local filesystem directories.
type Manager struct {
	baseDir string
	keep    int
}

// DefaultKeep bounds retained workspaces per project/task so runs do not fill the disk.
const DefaultKeep = 10

// New creates a workspace manager rooted at baseDir that keeps the newest 10
// workspaces per project/task.
func New(baseDir string) *Manager {
	return NewWithRetention(baseDir, DefaultKeep)
}

// NewWithRetention creates a manager that keeps the newest keep workspaces per
// project/task. keep <= 0 disables pruning.
func NewWithRetention(baseDir string, keep int) *Manager {
	return &Manager{baseDir: filepath.Clean(baseDir), keep: keep}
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
	// Retention is best-effort: failing to delete an old run must not fail this one.
	m.prune(ctx, req.ProjectID, req.TaskID, wsPath)
	return ws, nil
}

// prune removes the oldest workspaces for one project/task beyond the retention
// limit, never the current workspace.
func (m *Manager) prune(ctx context.Context, projectID, taskID, current string) {
	if m.keep <= 0 {
		return
	}
	dir := filepath.Join(m.baseDir, projectID, taskID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	candidates := make([]candidate, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := ensureWithin(m.baseDir, path); err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		candidates = append(candidates, candidate{path: path, mod: info.ModTime()})
	}
	remaining := len(candidates)
	if remaining <= m.keep {
		return
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].mod.Equal(candidates[j].mod) {
			return candidates[i].path < candidates[j].path
		}
		return candidates[i].mod.Before(candidates[j].mod)
	})
	for _, c := range candidates {
		if remaining <= m.keep {
			return
		}
		if filepath.Clean(c.path) == filepath.Clean(current) {
			continue
		}
		if err := m.Cleanup(ctx, domain.Workspace{Path: c.path}); err == nil {
			remaining--
		}
	}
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
