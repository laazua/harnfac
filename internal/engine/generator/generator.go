package generator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"harnfac/internal/domain"
	"harnfac/pkg/schema"

	"gopkg.in/yaml.v3"
)

var absolutePathRE = regexp.MustCompile(`(?m)(^|[\s"'(:=])((/(?:home|Users|opt|var|etc|root|srv|mnt|data|tmp|usr|workspaces?|bin|sbin|lib|lib64|proc|sys|dev|run)/[^\s"'` + "`" + `]+)|([A-Za-z]:\\[^\s"'` + "`" + `]+))`)
var placeholderRE = regexp.MustCompile(`\{\{[^}]+\}\}`)
var secretRE = regexp.MustCompile(`(?i)(-----BEGIN [A-Z ]*PRIVATE KEY-----|AWS_SECRET_ACCESS_KEY|AKIA[0-9A-Z]{16}|sk-[A-Za-z0-9]{20,}|ghp_[A-Za-z0-9]{20,})`)

// Generator implements domain.HarnessGenerator.
type Generator struct{}

// New creates a HarnessGenerator.
func New() *Generator { return &Generator{} }

// Generate serializes a validated draft into a HarnessPackage and writes it to outDir.
func (g *Generator) Generate(ctx context.Context, draft domain.HarnessDraft, report domain.ValidationReport, outDir string) (domain.HarnessPackage, error) {
	if err := ctx.Err(); err != nil {
		return domain.HarnessPackage{}, domain.WrapError(domain.CodeInvalidInput, "generate harness package", err)
	}
	if err := report.Validate(); err != nil {
		return domain.HarnessPackage{}, domain.WrapError(domain.CodeValidationFailed, "invalid validation report", err)
	}
	if !report.Passed {
		return domain.HarnessPackage{}, domain.NewError(domain.CodeValidationFailed, "cannot generate package from failed validation report")
	}
	if err := draft.Validate(); err != nil {
		return domain.HarnessPackage{}, domain.WrapError(domain.CodeValidationFailed, "invalid draft", err)
	}
	if err := validateOutDir(outDir); err != nil {
		return domain.HarnessPackage{}, err
	}

	pkg, err := buildPackage(draft, report)
	if err != nil {
		return domain.HarnessPackage{}, err
	}
	if err := validatePackage(pkg, outDir); err != nil {
		return domain.HarnessPackage{}, err
	}
	if err := writePackage(outDir, pkg); err != nil {
		return domain.HarnessPackage{}, err
	}
	return pkg, nil
}

func validateOutDir(outDir string) error {
	if strings.TrimSpace(outDir) == "" {
		return domain.NewError(domain.CodeInvalidInput, "outDir is required")
	}
	clean := filepath.Clean(outDir)
	if clean == "." || clean == string(filepath.Separator) {
		return domain.NewError(domain.CodeInvalidInput, "outDir is not safe")
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return domain.NewError(domain.CodeInvalidInput, "outDir contains path traversal")
	}
	if vol := filepath.VolumeName(clean); vol != "" && clean == vol+string(filepath.Separator) {
		return domain.NewError(domain.CodeInvalidInput, "outDir is not safe")
	}
	return nil
}

func buildPackage(draft domain.HarnessDraft, report domain.ValidationReport) (domain.HarnessPackage, error) {
	files, err := buildFiles(draft, report)
	if err != nil {
		return domain.HarnessPackage{}, err
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	hash, err := sourceHash(draft)
	if err != nil {
		return domain.HarnessPackage{}, err
	}
	manifest := domain.PackageManifest{
		SchemaVersion: schema.Version,
		ProjectID:     draft.Project.Name,
		GeneratedAt:   report.CheckedAt,
		SourceHash:    hash,
		QualityScore:  report.Score.Total,
	}
	return domain.HarnessPackage{Manifest: manifest, Files: files}, nil
}

func buildFiles(draft domain.HarnessDraft, report domain.ValidationReport) ([]domain.Artifact, error) {
	files := make([]domain.Artifact, 0, 32)
	add := func(path, media, content string) {
		files = append(files, domain.Artifact{Path: path, MediaType: media, Content: content})
	}
	addJSON := func(path string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return domain.WrapError(domain.CodeValidationFailed, "marshal "+path, err)
		}
		add(path, "application/json", string(b)+"\n")
		return nil
	}
	addYAML := func(path string, v any) error {
		b, err := yaml.Marshal(v)
		if err != nil {
			return domain.WrapError(domain.CodeValidationFailed, "marshal "+path, err)
		}
		add(path, "application/yaml", string(b))
		return nil
	}
	addText := func(path, media, content string) {
		if !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		add(path, media, content)
	}

	if err := addYAML("harness.yaml", renderHarness(draft)); err != nil {
		return nil, err
	}
	if err := addYAML("contracts/global-schema.yaml", renderGlobalSchema()); err != nil {
		return nil, err
	}
	if err := addYAML("contracts/module-contracts.yaml", renderModuleContracts(draft)); err != nil {
		return nil, err
	}
	if err := addJSON("dependencies/dependency-graph.json", draft.DependencyGraph); err != nil {
		return nil, err
	}
	if err := addJSON("dependencies/data-flow-graph.json", draft.DataFlowGraph); err != nil {
		return nil, err
	}
	if err := addYAML("dependencies/execution-plan.yaml", renderExecutionPlan(draft)); err != nil {
		return nil, err
	}
	if err := addYAML("agents/agent-profiles.yaml", renderAgentProfiles()); err != nil {
		return nil, err
	}
	if err := addYAML("agents/team-definitions.yaml", renderTeamDefinitions(draft)); err != nil {
		return nil, err
	}
	if err := addYAML("agents/tool-permissions.yaml", renderToolPermissions()); err != nil {
		return nil, err
	}
	if err := addYAML("workflows/development-workflow.yaml", renderDevelopmentWorkflow()); err != nil {
		return nil, err
	}
	if err := addYAML("workflows/evaluation-workflow.yaml", renderEvaluationWorkflow()); err != nil {
		return nil, err
	}
	if err := addYAML("workflows/integration-workflow.yaml", renderIntegrationWorkflow()); err != nil {
		return nil, err
	}
	if err := addYAML("validation/quality-gates.yaml", renderQualityGates()); err != nil {
		return nil, err
	}
	if err := addYAML("validation/acceptance-tests.yaml", renderAcceptanceTests()); err != nil {
		return nil, err
	}
	if err := addYAML("architecture/module-map.yaml", draft.Modules); err != nil {
		return nil, err
	}
	if err := addYAML("architecture/technology-stack.yaml", draft.Architecture.Stack); err != nil {
		return nil, err
	}
	addText("architecture/project-architecture.md", "text/markdown", renderArchitectureMD(draft))
	addText("state/PROJECT_STATE.md", "text/markdown", "# Project State\n\nstatus: generated\n")
	addText("state/HANDOFF.md", "text/markdown", "# Handoff\n\nGenerated harness package.\n")
	addText("state/DECISIONS.md", "text/markdown", "# Decisions\n\n- Generated from draft.\n")
	if err := addJSON("validation/validation-report.json", report); err != nil {
		return nil, err
	}
	// keep machine-readable draft snapshots for tooling
	if err := addJSON("artifacts/draft.json", draft); err != nil {
		return nil, err
	}
	return files, nil
}

func renderHarness(draft domain.HarnessDraft) map[string]any {
	mods := make([]map[string]any, 0, len(draft.Modules.Modules))
	for _, m := range draft.Modules.Modules {
		item := map[string]any{"id": m.ID, "contract": "contracts/module-contracts.yaml#" + m.ID}
		if len(m.Dependencies) > 0 {
			item["depends_on"] = m.Dependencies
		} else {
			item["depends_on"] = []string{}
		}
		mods = append(mods, item)
	}
	return map[string]any{
		"schema_version": "harness/v1",
		"project": map[string]any{
			"id":   draft.Project.Name,
			"name": draft.Project.Name,
			"type": draft.Project.Type,
			"goal": draft.Requirement.Project.Summary,
		},
		"modules": mods,
		"references": map[string]any{
			"global_schema":    "contracts/global-schema.yaml",
			"module_contracts": "contracts/module-contracts.yaml",
			"dependency_graph": "dependencies/dependency-graph.json",
			"data_flow_graph":  "dependencies/data-flow-graph.json",
			"execution_plan":   "dependencies/execution-plan.yaml",
			"agent_profiles":   "agents/agent-profiles.yaml",
			"team_definitions": "agents/team-definitions.yaml",
			"tool_permissions": "agents/tool-permissions.yaml",
			"quality_gates":    "validation/quality-gates.yaml",
			"acceptance_tests": "validation/acceptance-tests.yaml",
		},
	}
}

func renderGlobalSchema() map[string]any {
	return map[string]any{"schema_version": "schema/v1", "name": "generated-global-schema"}
}

func renderModuleContracts(draft domain.HarnessDraft) map[string]any {
	mods := make([]map[string]any, 0, len(draft.Contracts.Modules))
	for _, c := range draft.Contracts.Modules {
		provides := make([]map[string]any, 0, len(c.Provides))
		for _, p := range c.Provides {
			provides = append(provides, map[string]any{"id": p.ID, "kind": p.Kind, "description": p.Description})
		}
		consumes := make([]map[string]any, 0, len(c.Consumes))
		for _, dep := range c.Consumes {
			consumes = append(consumes, map[string]any{"module": dep.Module, "interface": dep.Interface, "type": dep.Type})
		}
		mods = append(mods, map[string]any{
			"id":          c.Module,
			"version":     c.Version,
			"status":      c.Status,
			"provides":    provides,
			"consumes":    consumes,
			"owns":        c.Owns,
			"constraints": c.Constraints,
			"acceptance":  c.Acceptance,
		})
	}
	return map[string]any{"schema_version": "contract-registry/v1", "project": draft.Project.Name, "modules": mods}
}

func renderExecutionPlan(draft domain.HarnessDraft) map[string]any {
	batches := make([]map[string]any, 0, len(draft.ExecutionPlan.Batches))
	for _, b := range draft.ExecutionPlan.Batches {
		batches = append(batches, map[string]any{"id": b.ID, "modules": b.Modules, "entry": b.Entry, "exit": b.Exit, "fixtures": b.Fixtures})
	}
	return map[string]any{"schema_version": "execution-plan/v1", "project": draft.Project.Name, "batches": batches}
}

func renderAgentProfiles() map[string]any {
	return map[string]any{"schema_version": "agent-profiles/v1", "profiles": []map[string]any{{"id": "generator", "role": "generator"}, {"id": "evaluator", "role": "evaluator"}}}
}

func renderTeamDefinitions(draft domain.HarnessDraft) map[string]any {
	teams := make([]map[string]any, 0, len(draft.AgentPlan.Teams))
	for _, t := range draft.AgentPlan.Teams {
		teams = append(teams, map[string]any{"id": t.ID, "modules": t.Modules, "roles": t.Roles, "budget": t.Budget})
	}
	return map[string]any{"schema_version": "team-definitions/v1", "teams": teams}
}

func renderToolPermissions() map[string]any {
	return map[string]any{"schema_version": "tool-permissions/v1", "permissions": "default"}
}

func renderDevelopmentWorkflow() map[string]any {
	return map[string]any{"schema_version": "workflow/v1", "name": "development"}
}

func renderEvaluationWorkflow() map[string]any {
	return map[string]any{"schema_version": "workflow/v1", "name": "evaluation"}
}

func renderIntegrationWorkflow() map[string]any {
	return map[string]any{"schema_version": "workflow/v1", "name": "integration"}
}

func renderQualityGates() map[string]any {
	return map[string]any{"schema_version": "quality-gates/v1", "gates": []string{"G0", "G1", "G2", "G3"}}
}

func renderAcceptanceTests() map[string]any {
	return map[string]any{"schema_version": "acceptance-tests/v1", "tests": []any{}}
}

func renderArchitectureMD(draft domain.HarnessDraft) string {
	var b strings.Builder
	b.WriteString("# Project Architecture\n\n")
	b.WriteString(draft.Architecture.Summary)
	b.WriteString("\n")
	return b.String()
}

func sourceHash(draft domain.HarnessDraft) (string, error) {
	b, err := json.Marshal(draft)
	if err != nil {
		return "", domain.WrapError(domain.CodeValidationFailed, "marshal draft for hash", err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}

func validatePackage(pkg domain.HarnessPackage, outDir string) error {
	seen := map[string]struct{}{}
	for i, f := range pkg.Files {
		if err := f.Validate(); err != nil {
			return err
		}
		if err := validateArtifactPath(f.Path); err != nil {
			return err
		}
		if _, ok := seen[f.Path]; ok {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("duplicate artifact path %q", f.Path))
		}
		seen[f.Path] = struct{}{}
		if err := scanContent(f.Path, f.Content); err != nil {
			return err
		}
		if strings.TrimSpace(f.MediaType) == "" {
			return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("files[%d].media_type required", i))
		}
	}
	_ = outDir
	return nil
}

func validateArtifactPath(p string) error {
	if strings.TrimSpace(p) == "" {
		return domain.NewError(domain.CodeInvalidInput, "artifact path is empty")
	}
	clean := filepath.Clean(p)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("artifact path %q is not safe", p))
	}
	if strings.Contains(p, "\\") {
		return domain.NewError(domain.CodeContractViolation, fmt.Sprintf("artifact path %q contains backslash", p))
	}
	return nil
}

func scanContent(path, content string) error {
	if placeholderRE.MatchString(content) {
		return domain.NewError(domain.CodeValidationFailed, fmt.Sprintf("artifact %q contains unreplaced placeholder", path))
	}
	if secretRE.MatchString(content) {
		return domain.NewError(domain.CodeValidationFailed, fmt.Sprintf("artifact %q contains potential secret", path))
	}
	if absolutePathRE.MatchString(content) {
		return domain.NewError(domain.CodeValidationFailed, fmt.Sprintf("artifact %q contains absolute path", path))
	}
	return nil
}

func writePackage(outDir string, pkg domain.HarnessPackage) error {
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "resolve outDir", err)
	}
	if absOut == string(filepath.Separator) {
		return domain.NewError(domain.CodeInvalidInput, "outDir is not safe")
	}
	if cwd, err := os.Getwd(); err == nil && filepath.Clean(cwd) == absOut {
		return domain.NewError(domain.CodeInvalidInput, "outDir must not be current working directory")
	}
	parent := filepath.Dir(absOut)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create parent dir", err)
	}
	tmp, err := os.MkdirTemp(parent, ".harnfac-tmp-*")
	if err != nil {
		return domain.WrapError(domain.CodeIOFailure, "create temp dir", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.RemoveAll(tmp)
		}
	}()

	manifestB, err := json.MarshalIndent(pkg.Manifest, "", "  ")
	if err != nil {
		return domain.WrapError(domain.CodeValidationFailed, "marshal manifest", err)
	}
	manifestContent := append(manifestB, '\n')
	if err := scanContent(schema.ManifestFile, string(manifestContent)); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(tmp, schema.ManifestFile), manifestContent); err != nil {
		return err
	}
	for _, f := range pkg.Files {
		target := filepath.Join(tmp, filepath.FromSlash(f.Path))
		if !isWithin(tmp, target) {
			return domain.NewError(domain.CodeInvalidInput, fmt.Sprintf("artifact path %q escapes output dir", f.Path))
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return domain.WrapError(domain.CodeIOFailure, "create artifact dir", err)
		}
		if err := writeFileAtomic(target, []byte(f.Content)); err != nil {
			return err
		}
	}

	if err := os.RemoveAll(absOut); err != nil && !os.IsNotExist(err) {
		return domain.WrapError(domain.CodeIOFailure, "remove existing outDir", err)
	}
	if err := os.Rename(tmp, absOut); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "rename temp dir", err)
	}
	cleanup = false
	return nil
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return domain.WrapError(domain.CodeIOFailure, "write temp file", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return domain.WrapError(domain.CodeIOFailure, "rename temp file", err)
	}
	return nil
}

func isWithin(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
