package generator_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"harnfac/internal/domain"
	"harnfac/internal/engine/generator"
)

func validDraft() domain.HarnessDraft {
	return domain.HarnessDraft{
		Project: domain.ProjectProfile{Name: "app", Type: domain.ProjectTypeWeb, Summary: "s"},
		Requirement: domain.RequirementSpec{
			Project: domain.ProjectProfile{Name: "app", Type: domain.ProjectTypeWeb, Summary: "s"},
			Capabilities: []domain.Capability{
				{ID: "order-create", Name: "Order Create", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
				{ID: "user-query", Name: "User Query", Description: "d", Confidence: domain.ConfidenceConfirmed, Source: "goal"},
			},
		},
		Architecture: domain.ArchitectureSpec{
			Style: "modular-monolith", Summary: "s",
			Components: []domain.Component{{ID: "c1", Name: "C1", Responsibility: "r"}},
			Stack:      domain.TechnologyStack{Language: "go"},
			Boundaries: []domain.Boundary{{ModuleHint: "order-module", Owns: []string{"Order"}, Rationale: "r"}},
			Decisions:  []domain.ArchitectureDecision{{ID: "d1", Decision: "d", Rationale: "r"}},
		},
		Modules: domain.ModuleMap{Modules: []domain.Module{
			{ID: "order-module", Responsibility: "Order", Scope: []string{"order-create"}, Owns: []string{"Order"}, Provides: []domain.InterfaceRef{{ID: "order.create", Kind: domain.InterfaceAPI, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
			{ID: "user-module", Responsibility: "User", Scope: []string{"user-query"}, Owns: []string{"User"}, Provides: []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "d"}}, Deliverables: []string{"d"}, Acceptance: []string{"a"}},
		}},
		Contracts: domain.ContractSet{
			Version: "1.0.0", GlobalSchema: "global-schema.yaml",
			Modules: []domain.ModuleContract{
				{Module: "order-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "order.create", Kind: domain.InterfaceAPI, Description: "d"}}, Consumes: []domain.DependencyRef{{Module: "user-module", Interface: "user.get", Type: domain.DependencyContract}}, Owns: []string{"Order"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
				{Module: "user-module", Version: "1.0.0", Status: domain.ModuleStatusApproved, Provides: []domain.InterfaceRef{{ID: "user.get", Kind: domain.InterfaceAPI, Description: "d"}}, Owns: []string{"User"}, Constraints: []string{"c"}, Acceptance: []string{"a"}},
			},
			APIs: []domain.APIContract{
				{ID: "order.create", Module: "order-module", Method: domain.MethodPost, Path: "/orders", ResponseSchema: "Order"},
				{ID: "user.get", Module: "user-module", Method: domain.MethodGet, Path: "/users/{id}", ResponseSchema: "User"},
			},
		},
		DependencyGraph: domain.DependencyGraph{
			Nodes: []domain.DependencyNode{{ID: "user-module", Level: 0}, {ID: "order-module", Level: 1}},
			Edges: []domain.DependencyEdge{{Module: "order-module", DependsOn: "user-module", Type: domain.DependencyContract, Reason: "consumes"}},
			Batches: []domain.ExecutionBatch{
				{ID: "B0", Modules: []string{"user-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
				{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
			},
		},
		ExecutionPlan: domain.ExecutionPlan{Batches: []domain.ExecutionBatch{
			{ID: "B0", Modules: []string{"user-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
			{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"e"}, Exit: []string{"x"}},
		}},
		DataFlowGraph: domain.DataFlowGraph{Flows: []domain.DataFlow{
			{ID: "df-01", FromModule: "user-module", ToModule: "order-module", Artifact: "user.get", Protocol: "interface-call", Delivery: domain.DeliverySync, Schema: "user.get"},
		}},
		AgentPlan: domain.AgentPlan{
			Teams:       []domain.AgentTeam{{ID: "team-01", Modules: []string{"order-module", "user-module"}, Roles: []string{"evaluator", "generator"}, Budget: domain.ResourceBudget{MaxContextTokens: 128000, MaxFixRounds: 3, MaxWallClockMinutes: 60}}},
			Profiles:    []string{"evaluator", "generator"},
			Permissions: "docs/harness/agents/tool-permissions.yaml",
		},
	}
}

func passingReport(t *testing.T, _ domain.HarnessDraft) domain.ValidationReport {
	t.Helper()
	dims := map[string]float64{}
	for _, d := range domain.QualityDimensions {
		switch d {
		case domain.DimensionRequirementCoverage, domain.DimensionContractCompleteness:
			dims[d] = 20
		case domain.DimensionModuleBoundaryQuality, domain.DimensionDataFlowConsistency:
			dims[d] = 15
		default:
			dims[d] = 10
		}
	}
	return domain.ValidationReport{
		Passed:    true,
		Findings:  []domain.Finding{},
		Score:     domain.QualityScore{Total: 100, Dimensions: dims},
		CheckedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC),
	}
}

func TestGenerateSuccess(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	pkg, err := generator.New().Generate(context.Background(), d, r, out)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if pkg.Manifest.ProjectID != "app" {
		t.Fatalf("project id: %q", pkg.Manifest.ProjectID)
	}
	if _, err := os.Stat(filepath.Join(out, "manifest.json")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}
	for _, f := range pkg.Files {
		if _, err := os.Stat(filepath.Join(out, f.Path)); err != nil {
			t.Fatalf("file %s missing: %v", f.Path, err)
		}
	}
}

func TestGenerateFailedReport(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	r.Passed = false
	r.Findings = append(r.Findings, domain.Finding{ID: "F-001", Severity: domain.SeverityCritical, Criterion: "c", Expected: "e", Actual: "a", Evidence: "ev"})
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("outDir should not exist, stat err=%v", err)
	}
}

func TestGeneratePathTraversal(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	_, err := generator.New().Generate(context.Background(), d, r, "../escape")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateByteIdentical(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out1 := filepath.Join(t.TempDir(), "pkg1")
	out2 := filepath.Join(t.TempDir(), "pkg2")
	g := generator.New()
	_, err := g.Generate(context.Background(), d, r, out1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.Generate(context.Background(), d, r, out2)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(filepath.Join(out1, "manifest.json"))
	b2, _ := os.ReadFile(filepath.Join(out2, "manifest.json"))
	if string(b1) != string(b2) {
		t.Fatalf("manifest differs\n%s\n%s", b1, b2)
	}
	files1, _ := os.ReadDir(out1)
	files2, _ := os.ReadDir(out2)
	if len(files1) != len(files2) {
		t.Fatalf("file count differs: %d vs %d", len(files1), len(files2))
	}
	for i := range files1 {
		c1, _ := os.ReadFile(filepath.Join(out1, files1[i].Name()))
		c2, _ := os.ReadFile(filepath.Join(out2, files2[i].Name()))
		if string(c1) != string(c2) {
			t.Fatalf("file %s differs", files1[i].Name())
		}
	}
}

func TestGenerateRejectsInvalidReport(t *testing.T) {
	d := validDraft()
	r := domain.ValidationReport{} // invalid
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateRejectsPlaceholder(t *testing.T) {
	d := validDraft()
	d.Project.Summary = "has {{placeholder}}"
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err == nil {
		t.Fatal("expected error")
	}
	if domain.CodeOf(err) != domain.CodeValidationFailed {
		t.Fatalf("CodeOf()=%q err=%v", domain.CodeOf(err), err)
	}
}

func TestGenerateRejectsSecret(t *testing.T) {
	d := validDraft()
	d.Project.Summary = "key sk-abcdefghijklmnopqrstuvwxyz123456"
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateRejectsAbsolutePath(t *testing.T) {
	for _, p := range []string{"/home/user/secret", "/workspaces/foo"} {
		d := validDraft()
		d.Project.Summary = "see " + p
		r := passingReport(t, d)
		out := filepath.Join(t.TempDir(), "pkg")
		_, err := generator.New().Generate(context.Background(), d, r, out)
		if err == nil {
			t.Fatalf("expected error for %s", p)
		}
	}
}

func TestGenerateEmptyOutDir(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	_, err := generator.New().Generate(context.Background(), d, r, "")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateContextCanceled(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := generator.New().Generate(ctx, d, r, filepath.Join(t.TempDir(), "pkg"))
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateOverwritesExisting(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "stale.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "stale.txt")); !os.IsNotExist(err) {
		t.Fatalf("stale file should be removed, err=%v", err)
	}
}

func TestGenerateGoldenManifest(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "manifest.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("manifest mismatch\n got: %s\nwant: %s", got, want)
	}
}

func TestGenerateRejectsDotOutDir(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	_, err := generator.New().Generate(context.Background(), d, r, ".")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestGenerateAllowsDoubleDotInName(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "my..pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err != nil {
		t.Fatalf("Generate() error: %v", err)
	}
}

func TestGenerateGoldenPackage(t *testing.T) {
	d := validDraft()
	r := passingReport(t, d)
	out := filepath.Join(t.TempDir(), "pkg")
	_, err := generator.New().Generate(context.Background(), d, r, out)
	if err != nil {
		t.Fatal(err)
	}
	golden := filepath.Join("testdata", "golden-package")
	var wantPaths []string
	if err := filepath.Walk(golden, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(golden, p)
		wantPaths = append(wantPaths, rel)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, rel := range wantPaths {
		wantB, err := os.ReadFile(filepath.Join(golden, rel))
		if err != nil {
			t.Fatal(err)
		}
		gotB, err := os.ReadFile(filepath.Join(out, rel))
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}
		if string(gotB) != string(wantB) {
			t.Fatalf("file %s mismatch", rel)
		}
	}
}
