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
	"harnfac/internal/engine/agentexec"
	"harnfac/internal/engine/architecture"
	"harnfac/internal/engine/contract"
	"harnfac/internal/engine/dependency"
	"harnfac/internal/engine/generator"
	"harnfac/internal/engine/module"
	"harnfac/internal/engine/requirement"
	"harnfac/internal/engine/runtime"
	"harnfac/internal/engine/scheduler"
	"harnfac/internal/engine/validation"
	"harnfac/internal/engine/workspace"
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
const mainHelp = `harnfac - generate a verifiable Harness Package from a project goal

Usage:
  harnfac <command> [options]

Commands:
  generate     Generate a Harness Package from a goal
  validate     Validate a package directory or draft file
  graph        Output dependency and data-flow graphs from a package
  export       Export package manifest as JSON or YAML
  orchestrate  Execute a runtime orchestration plan
  approve      Approve or reject a blocked task
  help         Show help for a command

Use "harnfac help <command>" for command details.

Exit codes:
  0  Success  2  Invalid input  3  Contract violation  4  Validation failed
  5  LLM failure  6  I/O failure  7  Approval required
`

const generateHelp = `Usage:
  harnfac generate --goal <text|file> --out <dir> [options]

Generate a Harness Package from a natural-language goal.

Options:
  --goal <text|file>        Goal text or path to goal file (required)
  --out <dir>               Output directory (required)
  --type <type>             Project type hint: web|backend|fullstack|cli|...
  --assume-yes              Approve blocking questions automatically
  --dry-run                 Run analysis/validation without writing package
  --llm-fixture <files>     Comma-separated fixture response files (deterministic, no network)
  --llm-provider <name>     Provider preset: openai|deepseek|openrouter|ollama|together|groq|siliconflow|moonshot
  --llm-base-url <url>      OpenAI-compatible base URL (overrides preset)
  --llm-api-key <key>       LLM API key
  --llm-model <model>       LLM model (overrides preset)

Environment variables:
  HARNFAC_LLM_FIXTURE, HARNFAC_LLM_PROVIDER, HARNFAC_LLM_BASE_URL,
  HARNFAC_LLM_API_KEY, HARNFAC_LLM_MODEL

Examples:
  harnfac generate --goal "Build a task board API" --out ./out --llm-provider deepseek --llm-api-key $KEY --llm-model deepseek-chat
  HARNFAC_LLM_FIXTURE=req.json,arch.json,mod.json,con.json harnfac generate --goal goal.md --out ./out
`

const validateHelp = `Usage:
  harnfac validate <package-dir|draft-file>

Validate a generated package directory or a draft file.

Exit code boundary:
  6 (io_failure)         Manifest missing or unreadable
  4 (validation_failed)  Manifest readable but package/draft invalid
  0                      Valid
`

const graphHelp = `Usage:
  harnfac graph <package-dir>

Output dependency and data-flow graphs from a generated package as JSON.
`

const exportHelp = `Usage:
  harnfac export <package-dir> [--format json|yaml]

Export package manifest. Default format: json.
`

const orchestrateHelp = `Usage:
  harnfac orchestrate --plan <plan.json> [options]

Execute a runtime orchestration plan (DAG of agent tasks).

Options:
  --plan <file>            Orchestration plan JSON (required)
  --project <id>           Project id (defaults to plan project_id)
  --max-parallel <n>       Max concurrent tasks (default 3)
  --resume                 Skip tasks already succeeded
  --workspace-base <dir>   Workspace root (default <plan-dir>/.harnfac/workspaces)
  --keep-workspaces <n>    Workspaces to keep per project/task (default 10, 0 keeps all)
  --llm-fixture <files>    Comma-separated fixture responses (offline prompt mode)
  --llm-provider <name>    LLM provider preset
  --llm-base-url <url>     OpenAI-compatible base URL
  --llm-api-key <key>      LLM API key
  --llm-model <name>       LLM model

Exit codes:
  0  All tasks succeeded
  2  Invalid input or another run holds the plan lock
  4  A task failed
  6  I/O failure
  7  Blocked awaiting approval
  8  A task timed out
  9  Run canceled
`

const approveHelp = `Usage:
  harnfac approve --plan <plan.json> --task <task-id> [--reject] [--by <name>]
  harnfac approve --plan <plan.json> --list

Approve or reject a task that is blocked by an approval gate, or list decisions.
`

func commandHelp(cmd string) (string, bool) {
	switch cmd {
	case "generate":
		return generateHelp, true
	case "validate":
		return validateHelp, true
	case "graph":
		return graphHelp, true
	case "export":
		return exportHelp, true
	case "orchestrate":
		return orchestrateHelp, true
	case "approve":
		return approveHelp, true
	default:
		return "", false
	}
}

func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) < 1 {
		fmt.Fprint(stderr, mainHelp)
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
	case "orchestrate":
		return runOrchestrate(ctx, args[1:], stdout, stderr)
	case "approve":
		return runApprove(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		if len(args) > 1 {
			if h, ok := commandHelp(args[1]); ok {
				fmt.Fprint(stdout, h)
				return 0
			}
			fmt.Fprintf(stderr, "unknown help topic: %s\n\n%s", args[1], mainHelp)
			return 2
		}
		fmt.Fprint(stdout, mainHelp)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n\n%s", args[0], mainHelp)
		return 2
	}
}

func hasHelpArg(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			return true
		}
	}
	return false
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
	if hasHelpArg(args) {
		fmt.Fprint(stdout, generateHelp)
		return 0
	}
	fs := flag.NewFlagSet("generate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	goal := fs.String("goal", "", "goal text or file path")
	out := fs.String("out", "", "output directory")
	projectType := fs.String("type", "", "project type")
	assumeYes := fs.Bool("assume-yes", false, "approve blocking questions")
	dryRun := fs.Bool("dry-run", false, "validate only")
	fixture := fs.String("llm-fixture", os.Getenv("HARNFAC_LLM_FIXTURE"), "comma-separated LLM fixture files")
	provider := fs.String("llm-provider", os.Getenv("HARNFAC_LLM_PROVIDER"), "LLM provider preset (openai|deepseek|openrouter|ollama|together|groq)")
	baseURL := fs.String("llm-base-url", os.Getenv("HARNFAC_LLM_BASE_URL"), "OpenAI-compatible base URL")
	apiKey := fs.String("llm-api-key", os.Getenv("HARNFAC_LLM_API_KEY"), "LLM API key")
	model := fs.String("llm-model", os.Getenv("HARNFAC_LLM_MODEL"), "LLM model")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"goal": true, "out": true, "type": true, "llm-fixture": true, "llm-provider": true, "llm-base-url": true, "llm-api-key": true, "llm-model": true})); err != nil {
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
	llmClient, err := buildLLM(*fixture, *provider, *baseURL, *apiKey, *model)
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

func buildLLM(fixture, provider, baseURL, apiKey, model string) (domain.LLM, error) {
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
	provider = strings.ToLower(strings.TrimSpace(provider))
	baseURL = strings.TrimSpace(baseURL)
	model = strings.TrimSpace(model)
	if preset, ok := llmProviderPresets()[provider]; ok {
		if baseURL == "" {
			baseURL = preset.BaseURL
		}
		if model == "" {
			model = preset.Model
		}
	} else if provider != "" {
		return nil, domain.NewError(domain.CodeInvalidInput, fmt.Sprintf("unknown llm provider %q", provider))
	}
	if baseURL == "" {
		return nil, domain.NewError(domain.CodeInvalidInput, "llm configuration required: set --llm-fixture, --llm-provider, or --llm-base-url")
	}
	return llm.NewOpenAICompatible(llm.Config{BaseURL: baseURL, APIKey: apiKey, Model: model}), nil
}

type llmPreset struct {
	BaseURL string
	Model   string
}

func llmProviderPresets() map[string]llmPreset {
	return map[string]llmPreset{
		"openai":      {BaseURL: "https://api.openai.com/v1", Model: "gpt-4o-mini"},
		"deepseek":    {BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"},
		"openrouter":  {BaseURL: "https://openrouter.ai/api/v1", Model: ""},
		"ollama":      {BaseURL: "http://localhost:11434/v1", Model: ""},
		"together":    {BaseURL: "https://api.together.xyz/v1", Model: ""},
		"groq":        {BaseURL: "https://api.groq.com/openai/v1", Model: ""},
		"siliconflow": {BaseURL: "https://api.siliconflow.cn/v1", Model: ""},
		"moonshot":    {BaseURL: "https://api.moonshot.cn/v1", Model: ""},
	}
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

func runValidate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if hasHelpArg(args) {
		fmt.Fprint(stdout, validateHelp)
		return 0
	}
	fs := flag.NewFlagSet("validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	if err := fs.Parse(reorderArgs(args, map[string]bool{})); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "validate requires <package-dir|draft-file>")
		return 2
	}
	target := fs.Arg(0)
	if st, err := os.Stat(target); err == nil && !st.IsDir() {
		report, err := validateDraftFile(ctx, target)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": false, "error": err.Error()})
			return ExitCode(err)
		}
		_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": report.Passed, "score": report.Score.Total, "findings": report.Findings})
		if !report.Passed {
			return 4
		}
		return 0
	}
	report, err := validatePackageDir(target)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": false, "error": err.Error()})
		return ExitCode(err)
	}
	_ = json.NewEncoder(stdout).Encode(map[string]any{"passed": report.Passed, "score": report.Score.Total, "findings": report.Findings})
	if !report.Passed {
		return 4
	}
	return 0
}

func validateDraftFile(ctx context.Context, path string) (domain.ValidationReport, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return domain.ValidationReport{}, domain.WrapError(domain.CodeIOFailure, "read draft", err)
	}
	var draft domain.HarnessDraft
	if err := json.Unmarshal(b, &draft); err != nil {
		var raw any
		if err2 := yaml.Unmarshal(b, &raw); err2 != nil {
			return domain.ValidationReport{}, domain.WrapError(domain.CodeInvalidInput, "parse draft", err)
		}
		jb, err2 := json.Marshal(raw)
		if err2 != nil {
			return domain.ValidationReport{}, domain.WrapError(domain.CodeInvalidInput, "parse draft", err2)
		}
		if err2 := json.Unmarshal(jb, &draft); err2 != nil {
			return domain.ValidationReport{}, domain.WrapError(domain.CodeInvalidInput, "parse draft", err2)
		}
	}
	report, err := validation.New().Validate(ctx, draft)
	if err != nil {
		return domain.ValidationReport{}, err
	}
	return report, nil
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

	findings := []domain.Finding{}
	addFinding := func(criterion, expected, actual, evidence string) {
		findings = append(findings, domain.Finding{ID: fmt.Sprintf("F-%03d", len(findings)+1), Severity: domain.SeverityHigh, Criterion: criterion, Expected: expected, Actual: actual, Evidence: evidence})
	}

	harnessPath := filepath.Join(dir, "harness.yaml")
	hb, err := os.ReadFile(harnessPath)
	if err != nil {
		addFinding("package completeness", "harness.yaml exists", "missing", harnessPath)
	} else {
		var harness map[string]any
		if err := yaml.Unmarshal(hb, &harness); err != nil {
			addFinding("harness parseable", "valid yaml", err.Error(), harnessPath)
		} else {
			if sv, _ := harness["schema_version"].(string); sv == "" {
				addFinding("harness schema_version", "schema_version present", "missing", harnessPath)
			}
			if refs, ok := harness["references"].(map[string]any); ok {
				for k, v := range refs {
					p, _ := v.(string)
					if p == "" {
						addFinding("reference path", "reference path string", "empty", k)
						continue
					}
					if _, err := os.Stat(filepath.Join(dir, p)); err != nil {
						addFinding("reference exists", p+" exists", "missing", k)
					}
				}
			}
			modIDs := map[string]struct{}{}
			if mods, ok := harness["modules"].([]any); ok {
				for _, m := range mods {
					if mm, ok := m.(map[string]any); ok {
						if id, _ := mm["id"].(string); id != "" {
							modIDs[id] = struct{}{}
						}
					}
				}
			}
			mcPath := filepath.Join(dir, "contracts", "module-contracts.yaml")
			if mcb, err := os.ReadFile(mcPath); err == nil {
				var mc map[string]any
				if err := yaml.Unmarshal(mcb, &mc); err == nil {
					contractIDs := map[string]struct{}{}
					if mods, ok := mc["modules"].([]any); ok {
						for _, m := range mods {
							if mm, ok := m.(map[string]any); ok {
								if id, _ := mm["id"].(string); id != "" {
									contractIDs[id] = struct{}{}
								}
							}
						}
					}
					for id := range modIDs {
						if _, ok := contractIDs[id]; !ok {
							addFinding("module contract coverage", "all harness modules in module-contracts", "missing "+id, mcPath)
						}
					}
				}
			} else {
				addFinding("package completeness", "contracts/module-contracts.yaml exists", "missing", mcPath)
			}
		}
	}

	repPath := filepath.Join(dir, "validation", "validation-report.json")
	if rb, err := os.ReadFile(repPath); err == nil {
		var embedded domain.ValidationReport
		if err := json.Unmarshal(rb, &embedded); err == nil && !embedded.Passed {
			for i := range embedded.Findings {
				f := embedded.Findings[i]
				f.ID = fmt.Sprintf("F-%03d", len(findings)+1)
				findings = append(findings, f)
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
	if hasHelpArg(args) {
		fmt.Fprint(stdout, graphHelp)
		return 0
	}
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
	depPath := filepath.Join(dir, "dependencies", "dependency-graph.json")
	flowPath := filepath.Join(dir, "dependencies", "data-flow-graph.json")
	if _, err := os.Stat(depPath); err != nil {
		depPath = filepath.Join(dir, "dependency-graph.json")
	}
	if _, err := os.Stat(flowPath); err != nil {
		flowPath = filepath.Join(dir, "data-flow.json")
	}
	depB, err := os.ReadFile(depPath)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 6
	}
	flowB, err := os.ReadFile(flowPath)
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
	if hasHelpArg(args) {
		fmt.Fprint(stdout, exportHelp)
		return 0
	}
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

func runOrchestrate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if hasHelpArg(args) {
		fmt.Fprint(stdout, orchestrateHelp)
		return 0
	}
	fs := flag.NewFlagSet("orchestrate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	plan := fs.String("plan", "", "orchestration plan JSON")
	project := fs.String("project", "", "project id (defaults to plan project_id)")
	maxParallel := fs.Int("max-parallel", 0, "max concurrent tasks")
	resume := fs.Bool("resume", false, "skip tasks already succeeded")
	wsBase := fs.String("workspace-base", "", "workspace root")
	keepWorkspaces := fs.Int("keep-workspaces", workspace.DefaultKeep, "workspaces to keep per project/task (0 keeps all)")
	fixture := fs.String("llm-fixture", os.Getenv("HARNFAC_LLM_FIXTURE"), "comma-separated LLM fixture files")
	provider := fs.String("llm-provider", os.Getenv("HARNFAC_LLM_PROVIDER"), "LLM provider preset")
	baseURL := fs.String("llm-base-url", os.Getenv("HARNFAC_LLM_BASE_URL"), "OpenAI-compatible base URL")
	apiKey := fs.String("llm-api-key", os.Getenv("HARNFAC_LLM_API_KEY"), "LLM API key")
	model := fs.String("llm-model", os.Getenv("HARNFAC_LLM_MODEL"), "LLM model")
	if err := fs.Parse(reorderArgs(args, map[string]bool{
		"plan": true, "project": true, "max-parallel": true, "workspace-base": true, "keep-workspaces": true,
		"llm-fixture": true, "llm-provider": true, "llm-base-url": true, "llm-api-key": true, "llm-model": true,
	})); err != nil {
		return 2
	}
	if *keepWorkspaces < 0 {
		fmt.Fprintln(stderr, "--keep-workspaces must be >= 0")
		return 2
	}
	if strings.TrimSpace(*plan) == "" {
		fmt.Fprintln(stderr, "orchestrate requires --plan")
		return 2
	}
	planPath, err := filepath.Abs(*plan)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}
	b, err := os.ReadFile(planPath)
	if err != nil {
		e := domain.WrapError(domain.CodeIOFailure, "read plan", err)
		fmt.Fprintln(stderr, e.Error())
		return ExitCode(e)
	}
	var p domain.OrchestrationPlan
	if err := json.Unmarshal(b, &p); err != nil {
		e := domain.WrapError(domain.CodeInvalidInput, "parse plan", err)
		fmt.Fprintln(stderr, e.Error())
		return ExitCode(e)
	}
	projectID := strings.TrimSpace(*project)
	if projectID == "" {
		projectID = p.ProjectID
	}
	base := strings.TrimSpace(*wsBase)
	if base == "" {
		base = filepath.Join(filepath.Dir(planPath), ".harnfac", "workspaces")
	}
	s := scheduler.New(workspace.NewWithRetention(base, *keepWorkspaces), runtime.New(), base)
	hasPrompt := false
	for _, task := range p.Tasks {
		if task.Prompt != "" {
			hasPrompt = true
			break
		}
	}
	if hasPrompt {
		llmClient, err := buildLLM(*fixture, *provider, *baseURL, *apiKey, *model)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			return ExitCode(err)
		}
		s.WithExecutor(agentexec.New(llmClient))
	}
	report, err := s.Orchestrate(ctx, domain.OrchestrationRequest{
		ProjectID:   projectID,
		PlanPath:    planPath,
		MaxParallel: *maxParallel,
		Resume:      *resume,
	})
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return ExitCode(err)
	}
	_ = json.NewEncoder(stdout).Encode(report)
	switch report.Status {
	case domain.RunStatusSucceeded:
		return 0
	case domain.RunStatusBlockedApproval:
		return 7
	default:
		for _, run := range report.Runs {
			switch run.Status {
			case domain.RunStatusTimedOut:
				return 8
			case domain.RunStatusCanceled:
				return 9
			case domain.RunStatusFailed:
				if run.ErrorCode == string(domain.CodeLLMFailure) {
					return 5
				}
				return 4
			}
		}
		return 4
	}
}

func runApprove(_ context.Context, args []string, stdout, stderr io.Writer) int {
	if hasHelpArg(args) {
		fmt.Fprint(stdout, approveHelp)
		return 0
	}
	fs := flag.NewFlagSet("approve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	plan := fs.String("plan", "", "orchestration plan JSON")
	task := fs.String("task", "", "task id")
	reject := fs.Bool("reject", false, "reject instead of approve")
	list := fs.Bool("list", false, "list approval decisions")
	by := fs.String("by", "human", "decider identity")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"plan": true, "task": true, "by": true})); err != nil {
		return 2
	}
	if strings.TrimSpace(*plan) == "" {
		fmt.Fprintln(stderr, "approve requires --plan")
		return 2
	}
	planPath, err := filepath.Abs(*plan)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return 2
	}
	if *list {
		approvals, err := scheduler.ListApprovals(planPath)
		if err != nil {
			fmt.Fprintln(stderr, err.Error())
			return ExitCode(err)
		}
		_ = json.NewEncoder(stdout).Encode(approvals)
		return 0
	}
	if strings.TrimSpace(*task) == "" {
		fmt.Fprintln(stderr, "approve requires --plan and --task (or --list)")
		return 2
	}
	approval, err := scheduler.ResolveApproval(planPath, *task, !*reject, *by)
	if err != nil {
		fmt.Fprintln(stderr, err.Error())
		return ExitCode(err)
	}
	_ = json.NewEncoder(stdout).Encode(approval)
	return 0
}
