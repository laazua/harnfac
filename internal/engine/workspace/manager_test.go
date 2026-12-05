package workspace

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"harnfac/internal/domain"
)

func TestPrepareCreatesWorkspace(t *testing.T) {
	base := t.TempDir()
	m := New(base)
	ws, err := m.Prepare(context.Background(), domain.WorkspaceRequest{
		ProjectID: "proj-1",
		TaskID:    "task-1",
		BaseDir:   base,
	})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if ws.Status != domain.WorkspaceStatusReady {
		t.Fatalf("status = %q, want ready", ws.Status)
	}
	if ws.Path == "" {
		t.Fatal("expected path")
	}
	if !filepath.IsAbs(ws.Path) {
		t.Fatalf("path not absolute: %q", ws.Path)
	}
	rel, err := filepath.Rel(base, ws.Path)
	if err != nil || rel == ".." || len(rel) >= 2 && rel[:2] == ".." {
		t.Fatalf("path %q escapes base %q", ws.Path, base)
	}
	if _, err := os.Stat(ws.Path); err != nil {
		t.Fatalf("workspace path missing: %v", err)
	}
}

func TestPrepareRejectsPathTraversal(t *testing.T) {
	base := t.TempDir()
	m := New(base)
	_, err := m.Prepare(context.Background(), domain.WorkspaceRequest{
		ProjectID: "proj-1",
		TaskID:    "../escape",
		BaseDir:   base,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeInvalidInput && domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("unexpected code: %v", err)
	}
}

func TestCleanupRemovesWorkspace(t *testing.T) {
	base := t.TempDir()
	m := New(base)
	ws, err := m.Prepare(context.Background(), domain.WorkspaceRequest{
		ProjectID: "proj-1",
		TaskID:    "task-1",
		BaseDir:   base,
	})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if err := m.Cleanup(context.Background(), ws); err != nil {
		t.Fatalf("Cleanup: %v", err)
	}
	if _, err := os.Stat(ws.Path); !os.IsNotExist(err) {
		t.Fatalf("workspace still exists: %v", err)
	}
}

func TestCleanupRejectsOutsideBase(t *testing.T) {
	base := t.TempDir()
	m := New(base)
	err := m.Cleanup(context.Background(), domain.Workspace{
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
		TaskID:      "task-1",
		Path:        filepath.Join(base, "..", "outside"),
		Status:      domain.WorkspaceStatusReady,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPrepareRejectsBaseMismatch(t *testing.T) {
	base := t.TempDir()
	other := t.TempDir()
	m := New(base)
	_, err := m.Prepare(context.Background(), domain.WorkspaceRequest{
		ProjectID: "proj-1",
		TaskID:    "task-1",
		BaseDir:   other,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeContractViolation {
		t.Fatalf("unexpected code: %v", err)
	}
}

func TestPreparePrunesOldWorkspaces(t *testing.T) {
	base := t.TempDir()
	m := NewWithRetention(base, 2)
	var paths []string
	for i := 0; i < 4; i++ {
		ws, err := m.Prepare(context.Background(), domain.WorkspaceRequest{
			ProjectID: "proj-1",
			TaskID:    "task-1",
			BaseDir:   base,
		})
		if err != nil {
			t.Fatalf("Prepare %d: %v", i, err)
		}
		paths = append(paths, ws.Path)
	}
	dir := filepath.Dir(paths[0])
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("retained %d workspaces, want 2", len(entries))
	}
	if _, err := os.Stat(paths[len(paths)-1]); err != nil {
		t.Fatalf("current workspace removed: %v", err)
	}
}

func TestPrepareKeepZeroDisablesPruning(t *testing.T) {
	base := t.TempDir()
	m := NewWithRetention(base, 0)
	var last domain.Workspace
	for i := 0; i < 3; i++ {
		ws, err := m.Prepare(context.Background(), domain.WorkspaceRequest{ProjectID: "proj-1", TaskID: "task-1", BaseDir: base})
		if err != nil {
			t.Fatal(err)
		}
		last = ws
	}
	entries, err := os.ReadDir(filepath.Dir(last.Path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("retained %d workspaces, want 3", len(entries))
	}
}
