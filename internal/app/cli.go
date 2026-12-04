package app

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"harnfac/internal/domain"
	"harnfac/internal/engine/agent"
	"harnfac/internal/engine/architecture"
	"harnfac/internal/engine/contract"
	"harnfac/internal/engine/dependency"
	"harnfac/internal/engine/generator"
	"harnfac/internal/engine/module"
	"harnfac/internal/engine/requirement"
	"harnfac/internal/engine/validation"
	"harnfac/internal/llm"

	"gopkg.in/yaml.v3"
)

// ExitCode maps a domain error to a process exit code.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	switch domain.CodeOf(err) {
	case domain.CodeInvalidInput:
		return 2
	case domain.CodeContractViolation:
		return 3
	case domain.CodeValidationFailed:
		return 4
	case domain.CodeLLMFailure:
		return 5
	case domain.CodeIOFailure:
		return 6
	case domain.CodeApprovalRequired:
		return 7
	default:
		return 1
	}
}

// RunCLI executes the CLI with args and returns exit code.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprintln(stderr, "usage: harnfac <generate|validate|graph|export>")
		return 2
	}
	switch args[0] {
	case "generate":
		return runGenerate(ctx, args[1:], stdout, stderr)
	case "validate":
		return runValidate(ctx, args[1:], stdout, stderr)
	case "graph":
		return runGraph(ctx, args[1:], stdout, stderr)
	case "export":
		return runExport(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprintln(stdout, "usage: harnfac <generate|validate|graph|export>")
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n", args[0])
		return 2
	}
}

func reorderArgs(args []string, flagsWithValue map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			name := strings.TrimLeft(a, "-")
			if eq := strings.IndexByte(name, '='); eq >= 0 {
				name = name[:eq]
				flags = append(flags, a)
				continue
			}
			flags = append(flags, a)
			if flagsWithValue[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
		} else {
			pos = append(pos, a)
		}
	}
	return append(flags, pos...)
}
func runGenerate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	goal := fs.String("goal", "", "goal text or file path")
	out := fs.String("out", "", "output directory")
	projectType := fs.String("type", "", "project type")
	assumeYes := fs.Bool("assume-yes", false, "approve blocking questions")
	dryRun := fs.Bool("dry-run", false, "validate only")
	fixture := fs.String("llm-fixture", os.Getenv("HARNFAC_LLM_FIXTURE"), "comma-separated LLM fixture files")
	baseURL := fs.String("llm-base-url", os.Getenv("HARNFAC_LLM_BASE_URL"), "OpenAI-compatible base URL")
	apiKey := fs.String("llm-api-key", os.Getenv("HARNFAC_LLM_API_KEY"), "LLM API key")
	model := fs.String("llm-model", os.Getenv("HARNFAC_LLM_MODEL"), "LLM model")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"goal": true, "out": true, "type": true, "llm-fixture": true, "llm-base-url": true, "llm-api-key": true, "llm-model": true})); err != nil {
		return 2
	}
	if strings.TrimSpace(*goal) == "" || strings.TrimSpace(*out) == "" {
		fmt.Fprintln(stderr, "generate requires --goal and --out")
		return 2
	}
	goalText, err := readGoal(*goal)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return ExitCode(err)
	}
	llmClient, err := buildLLM(*fixture, *baseURL, *apiKey, *model)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return ExitCode(err)
	}
	p := buildPipeline(llmClient)
	pkg, report, err := p.Run(ctx, domain.GoalInput{Goal: goalText, ProjectType: domain.ProjectType(*projectType)}, domain.Options{OutDir: *out, AssumeYes: *assumeYes, DryRun: *dryRun})
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		if report.CheckedAt.IsZero() == false {
			_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": report.Passed, "score": report.Score.Total, "findings": len(report.Findings)})
		}
		return ExitCode(err)
	}
	_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": report.Passed, "score": report.Score.Total, "files": len(pkg.Files), "out": *out})
	return 0
}

func readGoal(goal string) (string, error) {
	if st, err := os.Stat(goal); err == nil && !st.IsDir() {
		b, err := os.ReadFile(goal)
		if err != nil {
			return "", domain.WrapError(domain.CodeIOFailure, "read goal file", err)
		}
		return string(b), nil
	}
	return goal, nil
}

func buildLLM(fixture, baseURL, apiKey, model string) (domain.LLM, error) {
	if strings.TrimSpace(fixture) != "" {
		parts := strings.Split(fixture, ",")
		responses := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return nil, domain.WrapError(domain.CodeIOFailure, "read llm fixture", err)
			}
			responses = append(responses, string(b))
		}
		if len(responses) == 1 {
			return &llm.Fixture{Content: responses[0]}, nil
		}
		return &llm.Sequence{Responses: responses}, nil
	}
	if baseURL == "" {
		return nil, domain.NewError(domain.CodeInvalidInput, "llm configuration required: set --llm-fixture or HARNFAC_LLM_BASE_URL")
	}
	return llm.NewOpenAICompatible(llm.Config{BaseURL: baseURL, APIKey: apiKey, Model: model}), nil
}

func buildPipeline(client domain.LLM) *Pipeline {
	return NewPipeline(
		requirement.New(client, ""),
		architecture.New(client, ""),
		module.New(client, ""),
		contract.New(client, ""),
		dependency.New(),
		agent.New(3),
		validation.New(),
		generator.New(),
	)
}

func runValidate(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(reorderArgs(args, map[string]bool{})); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "validate requires <package-dir>")
		return 2
	}
	dir := fs.Arg(0)
	report, err := validatePackageDir(dir)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": false, "error": err.Error()})
		return ExitCode(err)
	}
	_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": report.Passed, "score": report.Score.Total, "findings": len(report.Findings)})
	if !report.Passed {
		return 4
	}
	return 0
}

func validatePackageDir(dir string) (domain.ValidationReport, error) {
	manifestPath := filepath.Join(dir, "manifest.json")
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return domain.ValidationReport{}, domain.WrapError(domain.CodeIOFailure, "read manifest", err)
	}
	var manifest domain.PackageManifest
	if err := json.Unmarshal(b, &manifest); err != nil {
		return domain.ValidationReport{}, domain.WrapError(domain.CodeValidationFailed, "parse manifest", err)
	}
	if manifest.SchemaVersion == "" || manifest.ProjectID == "" {
		return domain.ValidationReport{}, domain.NewError(domain.CodeValidationFailed, "invalid manifest")
	}
	// check expected files exist
	expected := []string{"project.json", "requirement.json", "architecture.json", "modules.json", "contracts.json", "dependency-graph.json", "execution-plan.json", "data-flow.json", "agent-plan.json", "validation-report.json"}
	findings := []domain.Finding{}
	for _, name := range expected {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			findings = append(findings, domain.Finding{ID: fmt.Sprintf("F-%03d", len(findings)+1), Severity: domain.SeverityHigh, Criterion: "package completeness", Expected: name + " exists", Actual: "missing", Evidence: p})
		}
	}
	// if validation-report.json exists, try to load it
	repPath := filepath.Join(dir, "validation-report.json")
	if rb, err := os.ReadFile(repPath); err == nil {
		var embedded domain.ValidationReport
		if err := json.Unmarshal(rb, &embedded); err == nil {
			if !embedded.Passed {
				for i := range embedded.Findings {
					f := embedded.Findings[i]
					f.ID = fmt.Sprintf("F-%03d", len(findings)+1)
					findings = append(findings, f)
				}
			}
		}
	}
	passed := len(findings) == 0
	score := domain.QualityScore{Total: 100, Dimensions: map[string]float64{}}
	for _, d := range domain.QualityDimensions {
		switch d {
		case domain.DimensionRequirementCoverage, domain.DimensionContractCompleteness:
			score.Dimensions[d] = 20
		case domain.DimensionModuleBoundaryQuality, domain.DimensionDataFlowConsistency:
			score.Dimensions[d] = 15
		default:
			score.Dimensions[d] = 10
		}
	}
	if !passed {
		score.Total = 0
		for _, d := range domain.QualityDimensions {
			score.Dimensions[d] = 0
		}
	}
	return domain.ValidationReport{Passed: passed, Findings: findings, Score: score, CheckedAt: manifest.GeneratedAt}, nil
}

func runGraph(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("graph", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(reorderArgs(args, map[string]bool{})); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "graph requires <package-dir>")
		return 2
	}
	dir := fs.Arg(0)
	depB, err := os.ReadFile(filepath.Join(dir, "dependency-graph.json"))
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 6
	}
	flowB, err := os.ReadFile(filepath.Join(dir, "data-flow.json"))
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 6
	}
	var dep any
	var flow any
	if err := json.Unmarshal(depB, &dep); err != nil {
		fmt.Fprintln(stderr, "invalid dependency-graph.json: "+err.Error())
		return 4
	}
	if err := json.Unmarshal(flowB, &flow); err != nil {
		fmt.Fprintln(stderr, "invalid data-flow.json: "+err.Error())
		return 4
	}
	_ = json.NewEncoder(stdout).Encode(map[string]any{"dependency_graph": dep, "data_flow_graph": flow})
	return 0
}

func runExport(_ context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	format := fs.String("format", "json", "export format: json|yaml")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"format": true})); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "export requires <package-dir>")
		return 2
	}
	dir := fs.Arg(0)
	manifestB, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 6
	}
	if *format == "json" {
		stdout.Write(manifestB)
		if len(manifestB) == 0 || manifestB[len(manifestB)-1] != '\n' {
			fmt.Fprintln(stdout)
		}
		return 0
	}
	if *format == "yaml" {
		var v any
		if err := json.Unmarshal(manifestB, &v); err != nil {
			fmt.Fprintln(stderr, "invalid manifest: "+err.Error())
			return 4
		}
		yb, err := yaml.Marshal(v)
		if err != nil {
			fmt.Fprintln(stderr, "yaml marshal: "+err.Error())
			return 4
		}
		stdout.Write(yb)
		return 0
	}
	fmt.Fprintln(stderr, "unsupported format: "+*format)
	return 2
}
