// Package domain defines the shared types, ports, errors, and invariants used by
// every harnfac module. It depends only on the Go standard library and performs
// no I/O, LLM calls, or serialization.
package domain

import "time"

// Confidence states how strongly a requirement is supported by user input.
type Confidence string

const (
	ConfidenceConfirmed Confidence = "confirmed"
	ConfidenceInferred  Confidence = "inferred"
	ConfidenceAssumed   Confidence = "assumed"
	ConfidenceUnknown   Confidence = "unknown"
)

// Valid reports whether c is a known confidence value.
func (c Confidence) Valid() bool {
	switch c {
	case ConfidenceConfirmed, ConfidenceInferred, ConfidenceAssumed, ConfidenceUnknown:
		return true
	default:
		return false
	}
}

// ProjectType classifies the target project.
type ProjectType string

const (
	ProjectTypeWeb       ProjectType = "web"
	ProjectTypeBackend   ProjectType = "backend"
	ProjectTypeFullstack ProjectType = "fullstack"
	ProjectTypeMobile    ProjectType = "mobile"
	ProjectTypeDesktop   ProjectType = "desktop"
	ProjectTypeCLI       ProjectType = "cli"
	ProjectTypeLibrary   ProjectType = "library"
	ProjectTypeUnknown   ProjectType = "unknown"
)

// Valid reports whether p is a known project type.
func (p ProjectType) Valid() bool {
	switch p {
	case ProjectTypeWeb, ProjectTypeBackend, ProjectTypeFullstack, ProjectTypeMobile,
		ProjectTypeDesktop, ProjectTypeCLI, ProjectTypeLibrary, ProjectTypeUnknown:
		return true
	default:
		return false
	}
}

// ModuleStatus is the lifecycle state of a module contract.
type ModuleStatus string

const (
	ModuleStatusDraft       ModuleStatus = "draft"
	ModuleStatusUnderReview ModuleStatus = "under_review"
	ModuleStatusApproved    ModuleStatus = "approved"
	ModuleStatusFrozen      ModuleStatus = "frozen"
	ModuleStatusDeprecated  ModuleStatus = "deprecated"
)

// Valid reports whether s is a known module status.
func (s ModuleStatus) Valid() bool {
	switch s {
	case ModuleStatusDraft, ModuleStatusUnderReview, ModuleStatusApproved,
		ModuleStatusFrozen, ModuleStatusDeprecated:
		return true
	default:
		return false
	}
}

// TaskStatus is the lifecycle state of a task.
type TaskStatus string

const (
	TaskStatusPending    TaskStatus = "pending"
	TaskStatusReady      TaskStatus = "ready"
	TaskStatusDeveloping TaskStatus = "developing"
	TaskStatusTesting    TaskStatus = "testing"
	TaskStatusBlocked    TaskStatus = "blocked"
	TaskStatusAccepted   TaskStatus = "accepted"
)

// Valid reports whether s is a known task status.
func (s TaskStatus) Valid() bool {
	switch s {
	case TaskStatusPending, TaskStatusReady, TaskStatusDeveloping,
		TaskStatusTesting, TaskStatusBlocked, TaskStatusAccepted:
		return true
	default:
		return false
	}
}

// Severity ranks a risk or finding.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
)

// Valid reports whether s is a known severity.
func (s Severity) Valid() bool {
	switch s {
	case SeverityCritical, SeverityHigh, SeverityMedium, SeverityLow:
		return true
	default:
		return false
	}
}

// DependencyType describes why one module depends on another.
type DependencyType string

const (
	DependencyCompile  DependencyType = "compile"
	DependencyContract DependencyType = "contract"
	DependencyRuntime  DependencyType = "runtime"
)

// Valid reports whether t is a known dependency type.
func (t DependencyType) Valid() bool {
	switch t {
	case DependencyCompile, DependencyContract, DependencyRuntime:
		return true
	default:
		return false
	}
}

// Delivery describes whether a flow is synchronous or asynchronous.
type Delivery string

const (
	DeliverySync  Delivery = "sync"
	DeliveryAsync Delivery = "async"
)

// Valid reports whether d is a known delivery mode.
func (d Delivery) Valid() bool {
	return d == DeliverySync || d == DeliveryAsync
}

// InterfaceKind classifies an interface provided by a module.
type InterfaceKind string

const (
	InterfaceAPI   InterfaceKind = "api"
	InterfaceEvent InterfaceKind = "event"
	InterfaceData  InterfaceKind = "data"
)

// Valid reports whether k is a known interface kind.
func (k InterfaceKind) Valid() bool {
	switch k {
	case InterfaceAPI, InterfaceEvent, InterfaceData:
		return true
	default:
		return false
	}
}

// HTTPMethod is an allowed API contract method.
type HTTPMethod string

const (
	MethodGet    HTTPMethod = "GET"
	MethodPost   HTTPMethod = "POST"
	MethodPut    HTTPMethod = "PUT"
	MethodPatch  HTTPMethod = "PATCH"
	MethodDelete HTTPMethod = "DELETE"
)

// Valid reports whether m is a known HTTP method.
func (m HTTPMethod) Valid() bool {
	switch m {
	case MethodGet, MethodPost, MethodPut, MethodPatch, MethodDelete:
		return true
	default:
		return false
	}
}

// GoalInput is the natural-language project goal supplied by the user.
type GoalInput struct {
	Goal        string      `json:"goal"`
	Constraints []string    `json:"constraints,omitempty"`
	ProjectType ProjectType `json:"project_type,omitempty"`
	Locale      string      `json:"locale,omitempty"`
}

// Options controls a pipeline run.
type Options struct {
	OutDir      string `json:"out_dir"`
	MaxParallel int    `json:"max_parallel,omitempty"`
	Seed        string `json:"seed,omitempty"`
	DryRun      bool   `json:"dry_run,omitempty"`
	AssumeYes   bool   `json:"assume_yes,omitempty"`
}

// DefaultMaxParallel is used when Options.MaxParallel is left at zero.
const DefaultMaxParallel = 3

// Normalize returns a copy with documented defaults applied. Callers should
// normalize before validating or running the pipeline.
func (o Options) Normalize() Options {
	if o.MaxParallel == 0 {
		o.MaxParallel = DefaultMaxParallel
	}
	return o
}

// LLMRequest is a provider-neutral completion request.
type LLMRequest struct {
	Model       string  `json:"model"`
	System      string  `json:"system"`
	Prompt      string  `json:"prompt"`
	Schema      string  `json:"schema"`
	Temperature float64 `json:"temperature,omitempty"`
	MaxTokens   int     `json:"max_tokens"`
}

// LLMResponse is a provider-neutral completion response.
type LLMResponse struct {
	Content      string `json:"content"`
	Model        string `json:"model"`
	InputTokens  int    `json:"input_tokens,omitempty"`
	OutputTokens int    `json:"output_tokens,omitempty"`
}

// ProjectProfile identifies the generated project.
type ProjectProfile struct {
	Name    string      `json:"name"`
	Type    ProjectType `json:"type"`
	Summary string      `json:"summary"`
}

// Capability is a functional requirement extracted from the goal.
type Capability struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Confidence  Confidence `json:"confidence"`
	Source      string     `json:"source"`
}

// NonFunctionalRequirement captures quality attributes and constraints.
type NonFunctionalRequirement struct {
	ID          string     `json:"id"`
	Category    string     `json:"category"`
	Requirement string     `json:"requirement"`
	Confidence  Confidence `json:"confidence"`
}

// BusinessRule is a rule the generated system must enforce.
type BusinessRule struct {
	ID         string     `json:"id"`
	Statement  string     `json:"statement"`
	Confidence Confidence `json:"confidence"`
}

// Assumption records something the generator assumed to keep designing.
type Assumption struct {
	ID        string   `json:"id"`
	Statement string   `json:"statement"`
	Impact    Severity `json:"impact"`
}

// Question is an open question that may block generation.
type Question struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Blocking bool     `json:"blocking"`
	Impact   Severity `json:"impact"`
}

// RequirementSpec is the normalized output of the requirement phase.
type RequirementSpec struct {
	Project       ProjectProfile             `json:"project"`
	Capabilities  []Capability               `json:"capabilities"`
	NonFunctional []NonFunctionalRequirement `json:"non_functional,omitempty"`
	Rules         []BusinessRule             `json:"rules,omitempty"`
	Assumptions   []Assumption               `json:"assumptions,omitempty"`
	Questions     []Question                 `json:"questions,omitempty"`
}

// Component is a named architectural building block.
type Component struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Responsibility string `json:"responsibility"`
}

// TechnologyStack records the selected languages and infrastructure.
type TechnologyStack struct {
	Language   string   `json:"language"`
	Frameworks []string `json:"frameworks,omitempty"`
	Datastore  []string `json:"datastore,omitempty"`
	Messaging  []string `json:"messaging,omitempty"`
}

// Boundary is a proposed module boundary with data ownership.
type Boundary struct {
	ModuleHint string   `json:"module_hint"`
	Owns       []string `json:"owns"`
	Rationale  string   `json:"rationale"`
}

// ArchitectureDecision records a chosen design and its rationale.
type ArchitectureDecision struct {
	ID        string `json:"id"`
	Decision  string `json:"decision"`
	Rationale string `json:"rationale"`
}

// ArchitectureSpec is the output of the architecture phase.
type ArchitectureSpec struct {
	Style      string                 `json:"style"`
	Summary    string                 `json:"summary"`
	Components []Component            `json:"components"`
	Stack      TechnologyStack        `json:"stack"`
	Boundaries []Boundary             `json:"boundaries"`
	Decisions  []ArchitectureDecision `json:"decisions,omitempty"`
}

// InterfaceRef identifies an interface provided by a module.
type InterfaceRef struct {
	ID          string        `json:"id"`
	Kind        InterfaceKind `json:"kind"`
	Description string        `json:"description"`
}

// DependencyRef identifies a module interface consumed by another module.
type DependencyRef struct {
	Module    string         `json:"module"`
	Interface string         `json:"interface"`
	Type      DependencyType `json:"type"`
}

// Module is a business-capability module in the generated project. Scope
// entries are capability IDs, which provides the requirement-to-module
// traceability required by the global contract.
type Module struct {
	ID             string          `json:"id"`
	Responsibility string          `json:"responsibility"`
	Scope          []string        `json:"scope"`
	Owns           []string        `json:"owns"`
	Provides       []InterfaceRef  `json:"provides"`
	Consumes       []DependencyRef `json:"consumes,omitempty"`
	Dependencies   []string        `json:"dependencies,omitempty"`
	Deliverables   []string        `json:"deliverables"`
	Acceptance     []string        `json:"acceptance"`
}

// ModuleMap is the output of the module decomposition phase.
type ModuleMap struct {
	Modules []Module `json:"modules"`
}

// ModuleContract is the generated contract for one module.
type ModuleContract struct {
	Module      string          `json:"module"`
	Version     string          `json:"version"`
	Status      ModuleStatus    `json:"status"`
	Provides    []InterfaceRef  `json:"provides"`
	Consumes    []DependencyRef `json:"consumes,omitempty"`
	Owns        []string        `json:"owns"`
	Emits       []string        `json:"emits,omitempty"`
	Accepts     []string        `json:"accepts,omitempty"`
	Constraints []string        `json:"constraints"`
	Acceptance  []string        `json:"acceptance"`
}

// APIContract describes a synchronous interface.
type APIContract struct {
	ID             string     `json:"id"`
	Module         string     `json:"module"`
	Method         HTTPMethod `json:"method"`
	Path           string     `json:"path"`
	RequestSchema  string     `json:"request_schema,omitempty"`
	ResponseSchema string     `json:"response_schema"`
	Errors         []string   `json:"errors,omitempty"`
}

// EventContract describes an asynchronous interface.
type EventContract struct {
	ID         string   `json:"id"`
	Producer   string   `json:"producer"`
	Consumers  []string `json:"consumers"`
	Version    string   `json:"version"`
	Schema     string   `json:"schema"`
	Delivery   Delivery `json:"delivery"`
	Idempotent bool     `json:"idempotent"`
}

// ErrorContract defines a stable error exposed across module boundaries.
type ErrorContract struct {
	Code        string `json:"code"`
	HTTPStatus  int    `json:"http_status"`
	Retryable   bool   `json:"retryable"`
	Description string `json:"description"`
}

// SecurityContract records authentication, authorization, and secret handling.
type SecurityContract struct {
	Authentication string   `json:"authentication"`
	Authorization  string   `json:"authorization"`
	Secrets        []string `json:"secrets"`
	SensitiveData  []string `json:"sensitive_data,omitempty"`
}

// ContractSet is the output of the contract design phase.
type ContractSet struct {
	Version      string            `json:"version"`
	GlobalSchema string            `json:"global_schema"`
	Modules      []ModuleContract  `json:"modules"`
	APIs         []APIContract     `json:"apis,omitempty"`
	Events       []EventContract   `json:"events,omitempty"`
	Errors       []ErrorContract   `json:"errors,omitempty"`
	Security     *SecurityContract `json:"security,omitempty"`
}

// DependencyNode is one module in the development dependency graph.
type DependencyNode struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
}

// DependencyEdge means Module depends on DependsOn.
type DependencyEdge struct {
	Module    string         `json:"module"`
	DependsOn string         `json:"depends_on"`
	Type      DependencyType `json:"type"`
	Reason    string         `json:"reason"`
}

// ExecutionBatch is a group of modules that may be developed concurrently.
type ExecutionBatch struct {
	ID       string   `json:"id"`
	Modules  []string `json:"modules"`
	Entry    []string `json:"entry"`
	Exit     []string `json:"exit"`
	Fixtures []string `json:"fixtures,omitempty"`
}

// ExecutionPlan is the ordered set of development batches.
type ExecutionPlan struct {
	Batches []ExecutionBatch `json:"batches"`
}

// DependencyGraph is the output of the dependency analysis phase.
type DependencyGraph struct {
	Nodes   []DependencyNode `json:"nodes"`
	Edges   []DependencyEdge `json:"edges"`
	Batches []ExecutionBatch `json:"batches"`
}

// DataFlow describes runtime data moving from one module to another.
type DataFlow struct {
	ID          string   `json:"id"`
	FromModule  string   `json:"from_module"`
	ToModule    string   `json:"to_module"`
	Artifact    string   `json:"artifact"`
	Protocol    string   `json:"protocol"`
	Delivery    Delivery `json:"delivery"`
	Schema      string   `json:"schema"`
	Reliability string   `json:"reliability,omitempty"`
}

// DataFlowGraph models module interactions derived from contract consumes.
// It includes compile, contract, and runtime dependencies for planning and validation.
type DataFlowGraph struct {
	Flows []DataFlow `json:"flows"`
}

// ResourceBudget limits an Agent team.
type ResourceBudget struct {
	MaxContextTokens    int `json:"max_context_tokens"`
	MaxFixRounds        int `json:"max_fix_rounds"`
	MaxWallClockMinutes int `json:"max_wall_clock_minutes"`
}

// AgentTeam assigns roles to the modules a team owns.
type AgentTeam struct {
	ID      string         `json:"id"`
	Modules []string       `json:"modules"`
	Roles   []string       `json:"roles"`
	Budget  ResourceBudget `json:"budget"`
}

// AgentPlan is the output of the agent design phase.
type AgentPlan struct {
	Teams       []AgentTeam `json:"teams"`
	Profiles    []string    `json:"profiles"`
	Permissions string      `json:"permissions"`
}

// HarnessDraft aggregates every phase before validation.
type HarnessDraft struct {
	Project         ProjectProfile   `json:"project"`
	Requirement     RequirementSpec  `json:"requirement"`
	Architecture    ArchitectureSpec `json:"architecture"`
	Modules         ModuleMap        `json:"modules"`
	Contracts       ContractSet      `json:"contracts"`
	DependencyGraph DependencyGraph  `json:"dependency_graph"`
	ExecutionPlan   ExecutionPlan    `json:"execution_plan"`
	DataFlowGraph   DataFlowGraph    `json:"data_flow_graph"`
	AgentPlan       AgentPlan        `json:"agent_plan"`
}

// Finding is one validation problem with evidence.
type Finding struct {
	ID           string   `json:"id"`
	Severity     Severity `json:"severity"`
	Criterion    string   `json:"criterion"`
	Expected     string   `json:"expected"`
	Actual       string   `json:"actual"`
	Evidence     string   `json:"evidence"`
	SuggestedFix string   `json:"suggested_fix,omitempty"`
}

// Quality dimension names used by the validator.
const (
	DimensionRequirementCoverage          = "requirement_coverage"
	DimensionModuleBoundaryQuality        = "module_boundary_quality"
	DimensionContractCompleteness         = "contract_completeness"
	DimensionDataFlowConsistency          = "data_flow_consistency"
	DimensionDependencyAndParallelism     = "dependency_and_parallelism"
	DimensionAgentCapabilityMatching      = "agent_capability_matching"
	DimensionTestabilityAndRecoverability = "testability_and_recoverability"
)

// QualityDimensions is the fixed set of scored dimensions, in report order.
var QualityDimensions = []string{
	DimensionRequirementCoverage,
	DimensionModuleBoundaryQuality,
	DimensionContractCompleteness,
	DimensionDataFlowConsistency,
	DimensionDependencyAndParallelism,
	DimensionAgentCapabilityMatching,
	DimensionTestabilityAndRecoverability,
}

// QualityScore is the weighted quality result.
type QualityScore struct {
	Total      float64            `json:"total"`
	Dimensions map[string]float64 `json:"dimensions"`
}

// ValidationReport is the output of the validation phase.
type ValidationReport struct {
	Passed    bool         `json:"passed"`
	Findings  []Finding    `json:"findings"`
	Score     QualityScore `json:"score"`
	CheckedAt time.Time    `json:"checked_at"`
}

// PackageManifest identifies a generated Harness package.
type PackageManifest struct {
	SchemaVersion string    `json:"schema_version"`
	ProjectID     string    `json:"project_id"`
	GeneratedAt   time.Time `json:"generated_at"`
	SourceHash    string    `json:"source_hash"`
	QualityScore  float64   `json:"quality_score"`
}

// Artifact is one file inside a Harness package.
type Artifact struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Content   string `json:"content"`
}

// HarnessPackage is the final generator output.
type HarnessPackage struct {
	Manifest PackageManifest `json:"manifest"`
	Files    []Artifact      `json:"files"`
}

// RunStatus is the lifecycle state of an Agent/Orchestration run.
type RunStatus string

const (
	RunStatusQueued          RunStatus = "queued"
	RunStatusRunning         RunStatus = "running"
	RunStatusBlockedApproval RunStatus = "blocked_approval"
	RunStatusSucceeded       RunStatus = "succeeded"
	RunStatusFailed          RunStatus = "failed"
	RunStatusCanceled        RunStatus = "canceled"
	RunStatusTimedOut        RunStatus = "timed_out"
	RunStatusRetrying        RunStatus = "retrying"
)

// Valid reports whether s is a known run status.
func (s RunStatus) Valid() bool {
	switch s {
	case RunStatusQueued, RunStatusRunning, RunStatusBlockedApproval, RunStatusSucceeded,
		RunStatusFailed, RunStatusCanceled, RunStatusTimedOut, RunStatusRetrying:
		return true
	default:
		return false
	}
}

// Terminal reports whether the run status is terminal.
func (s RunStatus) Terminal() bool {
	switch s {
	case RunStatusSucceeded, RunStatusFailed, RunStatusCanceled, RunStatusTimedOut:
		return true
	default:
		return false
	}
}

// ApprovalStatus is the state of an approval request.
type ApprovalStatus string

const (
	ApprovalStatusPending  ApprovalStatus = "pending"
	ApprovalStatusApproved ApprovalStatus = "approved"
	ApprovalStatusRejected ApprovalStatus = "rejected"
	ApprovalStatusExpired  ApprovalStatus = "expired"
)

// Valid reports whether s is a known approval status.
func (s ApprovalStatus) Valid() bool {
	switch s {
	case ApprovalStatusPending, ApprovalStatusApproved, ApprovalStatusRejected, ApprovalStatusExpired:
		return true
	default:
		return false
	}
}

// WorkspaceStatus is the lifecycle state of an execution workspace.
type WorkspaceStatus string

const (
	WorkspaceStatusCreating WorkspaceStatus = "creating"
	WorkspaceStatusReady    WorkspaceStatus = "ready"
	WorkspaceStatusInUse    WorkspaceStatus = "in_use"
	WorkspaceStatusCleaning WorkspaceStatus = "cleaning"
	WorkspaceStatusRemoved  WorkspaceStatus = "removed"
	WorkspaceStatusFailed   WorkspaceStatus = "failed"
)

// Valid reports whether s is a known workspace status.
func (s WorkspaceStatus) Valid() bool {
	switch s {
	case WorkspaceStatusCreating, WorkspaceStatusReady, WorkspaceStatusInUse,
		WorkspaceStatusCleaning, WorkspaceStatusRemoved, WorkspaceStatusFailed:
		return true
	default:
		return false
	}
}

// WorkspaceRequest asks the workspace manager to prepare an isolated workspace.
type WorkspaceRequest struct {
	ProjectID string `json:"project_id"`
	TaskID    string `json:"task_id"`
	BaseDir   string `json:"base_dir"`
	Branch    string `json:"branch,omitempty"`
	ReadOnly  bool   `json:"read_only,omitempty"`
}

// Workspace is a prepared execution workspace.
type Workspace struct {
	WorkspaceID   string          `json:"workspace_id"`
	ProjectID     string          `json:"project_id"`
	TaskID        string          `json:"task_id"`
	Path          string          `json:"path"`
	Status        WorkspaceStatus `json:"status"`
	CreatedAt     time.Time       `json:"created_at"`
	CleanupPolicy string          `json:"cleanup_policy,omitempty"`
}

// AgentRunRequest asks the runtime or LLM executor to run an agent task.
// Command and Prompt are mutually exclusive.
type AgentRunRequest struct {
	RunID            string            `json:"run_id"`
	TaskID           string            `json:"task_id"`
	AgentID          string            `json:"agent_id"`
	WorkspaceID      string            `json:"workspace_id"`
	WorkspacePath    string            `json:"workspace_path"`
	Command          []string          `json:"command,omitempty"`
	Prompt           string            `json:"prompt,omitempty"`
	SystemPrompt     string            `json:"system_prompt,omitempty"`
	Model            string            `json:"model,omitempty"`
	OutputPath       string            `json:"output_path,omitempty"`
	MaxTokens        int               `json:"max_tokens,omitempty"`
	Env              map[string]string `json:"env,omitempty"`
	TimeoutSeconds   int               `json:"timeout_seconds,omitempty"`
	ApprovalRequired bool              `json:"approval_required,omitempty"`
}

// AgentRunStatus reports the current/terminal state of an agent run.
type AgentRunStatus struct {
	RunID      string    `json:"run_id"`
	TaskID     string    `json:"task_id"`
	Status     RunStatus `json:"status"`
	ExitCode   *int      `json:"exit_code,omitempty"`
	StartedAt  time.Time `json:"started_at,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitempty"`
	LogPath    string    `json:"log_path,omitempty"`
	ErrorCode  string    `json:"error_code,omitempty"`
	Message    string    `json:"message,omitempty"`
}

// ApprovalRequest records a human approval gate.
type ApprovalRequest struct {
	ApprovalID  string         `json:"approval_id"`
	RunID       string         `json:"run_id"`
	Reason      string         `json:"reason"`
	Status      ApprovalStatus `json:"status"`
	RequestedAt time.Time      `json:"requested_at"`
	DecidedAt   time.Time      `json:"decided_at,omitempty"`
	DecidedBy   string         `json:"decided_by,omitempty"`
}

// AuditEvent is an append-only runtime audit record.
type AuditEvent struct {
	EventID   string            `json:"event_id"`
	RunID     string            `json:"run_id,omitempty"`
	TaskID    string            `json:"task_id,omitempty"`
	Type      string            `json:"type"`
	Actor     string            `json:"actor"`
	Timestamp time.Time         `json:"timestamp"`
	Details   map[string]string `json:"details,omitempty"`
}

// OrchestrationRequest asks the scheduler to execute a plan.
type OrchestrationRequest struct {
	ProjectID   string `json:"project_id"`
	PlanPath    string `json:"plan_path"`
	MaxParallel int    `json:"max_parallel,omitempty"`
	DryRun      bool   `json:"dry_run,omitempty"`
	Resume      bool   `json:"resume,omitempty"`
}

// OrchestrationReport summarizes an orchestration run.
type OrchestrationReport struct {
	ProjectID    string            `json:"project_id"`
	Status       RunStatus         `json:"status"`
	Runs         []AgentRunStatus  `json:"runs"`
	Approvals    []ApprovalRequest `json:"approvals,omitempty"`
	AuditLogPath string            `json:"audit_log_path"`
	Summary      string            `json:"summary,omitempty"`
}

// OrchestrationTask is one schedulable unit in an orchestration plan.
type OrchestrationTask struct {
	ID               string   `json:"id"`
	DependsOn        []string `json:"depends_on,omitempty"`
	AgentID          string   `json:"agent_id"`
	Command          []string `json:"command,omitempty"`
	Prompt           string   `json:"prompt,omitempty"`
	SystemPrompt     string   `json:"system_prompt,omitempty"`
	Model            string   `json:"model,omitempty"`
	OutputPath       string   `json:"output_path,omitempty"`
	ApprovalRequired bool     `json:"approval_required,omitempty"`
	MaxAttempts      int      `json:"max_attempts,omitempty"`
	TimeoutSeconds   int      `json:"timeout_seconds,omitempty"`
}

// OrchestrationPlan is a filesystem-backed task DAG.
type OrchestrationPlan struct {
	ProjectID string              `json:"project_id"`
	Tasks     []OrchestrationTask `json:"tasks"`
}
