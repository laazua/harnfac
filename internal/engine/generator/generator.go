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
)

var absolutePathRE = regexp.MustCompile(`(?m)(^|[\s"\'(:=])((/(?:home|Users|opt|var|etc|root|srv|mnt|data|tmp|usr|workspace|bin|sbin|lib|lib64|proc|sys|dev|run)/[^\s"\'` + "`" + `]+)|([A-Za-z]:\\[^\s"\'` + "`" + `]+))`)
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
	type named struct {
		path string
		v    any
	}
	items := []named{
		{path: "project.json", v: draft.Project},
		{path: "requirement.json", v: draft.Requirement},
		{path: "architecture.json", v: draft.Architecture},
		{path: "modules.json", v: draft.Modules},
		{path: "contracts.json", v: draft.Contracts},
		{path: "dependency-graph.json", v: draft.DependencyGraph},
		{path: "execution-plan.json", v: draft.ExecutionPlan},
		{path: "data-flow.json", v: draft.DataFlowGraph},
		{path: "agent-plan.json", v: draft.AgentPlan},
		{path: "validation-report.json", v: report},
	}
	files := make([]domain.Artifact, 0, len(items)+1)
	for _, it := range items {
		b, err := json.MarshalIndent(it.v, "", "  ")
		if err != nil {
			return nil, domain.WrapError(domain.CodeValidationFailed, "marshal "+it.path, err)
		}
		files = append(files, domain.Artifact{Path: it.path, MediaType: "application/json", Content: string(b) + "\n"})
	}
	return files, nil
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
	if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") || strings.Contains(clean, `..`+string(filepath.Separator)) || clean == ".." {
		return domain.NewError(domain.CodeInvalidInput, fmt.Sprintf("artifact path %q is not safe", p))
	}
	if strings.Contains(p, "\\") {
		// normalize: reject backslashes to avoid ambiguity
		return domain.NewError(domain.CodeInvalidInput, fmt.Sprintf("artifact path %q contains backslash", p))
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

	// write manifest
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
