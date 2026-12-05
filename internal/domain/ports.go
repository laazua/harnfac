package domain

import "context"

// LLM is the provider-neutral completion port. Implementations live outside
// the domain package and must not leak provider errors into domain types.
type LLM interface {
	Complete(ctx context.Context, req LLMRequest) (LLMResponse, error)
}

// RequirementAnalyzer turns a natural-language goal into a requirement spec.
type RequirementAnalyzer interface {
	Analyze(ctx context.Context, in GoalInput) (RequirementSpec, error)
}

// ArchitectureDesigner turns requirements into an architecture spec.
type ArchitectureDesigner interface {
	Design(ctx context.Context, in RequirementSpec) (ArchitectureSpec, error)
}

// ModuleDecomposer splits an architecture into business-capability modules.
type ModuleDecomposer interface {
	Decompose(ctx context.Context, req RequirementSpec, arch ArchitectureSpec) (ModuleMap, error)
}

// ContractDesigner generates module, API, event, error, and security contracts.
type ContractDesigner interface {
	Design(ctx context.Context, in ModuleMap) (ContractSet, error)
}

// DependencyAnalyzer derives the development DAG, data flow, and execution plan.
type DependencyAnalyzer interface {
	Analyze(ctx context.Context, in ContractSet) (DependencyGraph, DataFlowGraph, ExecutionPlan, error)
}

// AgentTeamDesigner assigns teams, roles, budgets, and permissions to modules.
type AgentTeamDesigner interface {
	Design(ctx context.Context, modules ModuleMap, contracts ContractSet) (AgentPlan, error)
}

// HarnessValidator runs deterministic checks and computes the quality score.
type HarnessValidator interface {
	Validate(ctx context.Context, draft HarnessDraft) (ValidationReport, error)
}

// HarnessGenerator serializes a validated draft into a Harness package.
type HarnessGenerator interface {
	Generate(ctx context.Context, draft HarnessDraft, report ValidationReport, outDir string) (HarnessPackage, error)
}

// Pipeline runs every phase in order and returns the package and report.
type Pipeline interface {
	Run(ctx context.Context, in GoalInput, opts Options) (HarnessPackage, ValidationReport, error)
}

// WorkspaceManager prepares and cleans isolated execution workspaces.
type WorkspaceManager interface {
	Prepare(ctx context.Context, req WorkspaceRequest) (Workspace, error)
	Cleanup(ctx context.Context, ws Workspace) error
}

// AgentRuntime runs command-based agent tasks in a workspace.
type AgentRuntime interface {
	Run(ctx context.Context, req AgentRunRequest) (AgentRunStatus, error)
}

// AgentExecutor runs LLM prompt-based agent tasks in a workspace.
type AgentExecutor interface {
	Execute(ctx context.Context, req AgentRunRequest) (AgentRunStatus, error)
}

// SchedulerOrchestrator schedules and executes orchestration plans.
type SchedulerOrchestrator interface {
	Orchestrate(ctx context.Context, req OrchestrationRequest) (OrchestrationReport, error)
}
