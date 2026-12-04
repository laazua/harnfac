package app_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harnfac/internal/app"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCLIGenerateValidateGraphExport(t *testing.T) {
	dir := t.TempDir()
	req := writeFile(t, dir, "req.json", reqJSON())
	arch := writeFile(t, dir, "arch.json", archJSON())
	mod := writeFile(t, dir, "mod.json", moduleJSON())
	con := writeFile(t, dir, "con.json", contractJSON())
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"generate", "--goal", "Build a web application with order creation API and user query API, using Go and PostgreSQL", "--out", out, "--llm-fixture", strings.Join([]string{req, arch, mod, con}, ",")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("generate code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"validate", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("validate code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"graph", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("graph code=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "dependency_graph") {
		t.Fatalf("graph output missing dependency_graph: %s", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"export", out, "--format", "json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("export code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "project_id") {
		t.Fatalf("export missing project_id: %s", stdout.String())
	}
}

func TestCLIValidateInvalid(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"validate", dir}, &stdout, &stderr)
	if code == 0 {
		t.Fatal("expected non-zero exit")
	}
}

func TestCLIUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"nope"}, &stdout, &stderr)
	if code != 2 {
		t.Fatalf("code=%d", code)
	}
}

func TestCLIGraphCorrupt(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "dependency-graph.json"), []byte("{"), 0o644)
	os.WriteFile(filepath.Join(dir, "data-flow.json"), []byte("{}"), 0o644)
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"graph", dir}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero, stdout=%s", stdout.String())
	}
}

func TestCLIExportYAML(t *testing.T) {
	dir := t.TempDir()
	req := writeFile(t, dir, "req.json", reqJSON())
	arch := writeFile(t, dir, "arch.json", archJSON())
	mod := writeFile(t, dir, "mod.json", moduleJSON())
	con := writeFile(t, dir, "con.json", contractJSON())
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	code := app.RunCLI(context.Background(), []string{"generate", "--goal", "Build a web application with order creation API and user query API, using Go and PostgreSQL", "--out", out, "--llm-fixture", strings.Join([]string{req, arch, mod, con}, ",")}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("generate failed: %d %s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = app.RunCLI(context.Background(), []string{"export", "--format", "yaml", out}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("export yaml code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "project_id:") {
		t.Fatalf("expected yaml output, got: %s", stdout.String())
	}
}
