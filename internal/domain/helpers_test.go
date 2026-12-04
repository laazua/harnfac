package domain

import "time"

func validGoal() GoalInput {
	return GoalInput{
		Goal:        "Build an order management backend",
		ProjectType: ProjectTypeBackend,
		Locale:      "zh-CN",
	}
}

func validOptions() Options {
	return Options{OutDir: "/tmp/harnfac-out", MaxParallel: 3}
}

func validProject() ProjectProfile {
	return ProjectProfile{Name: "shop", Type: ProjectTypeBackend, Summary: "An order management backend"}
}

func validRequirement() RequirementSpec {
	return RequirementSpec{
		Project: validProject(),
		Capabilities: []Capability{
			{ID: "orders", Name: "Orders", Description: "Create and query orders", Confidence: ConfidenceConfirmed, Source: "goal"},
			{ID: "users", Name: "Users", Description: "Read user profiles", Confidence: ConfidenceInferred, Source: "goal"},
		},
		NonFunctional: []NonFunctionalRequirement{
			{ID: "security", Category: "security", Requirement: "Authenticate requests", Confidence: ConfidenceConfirmed},
		},
		Rules: []BusinessRule{
			{ID: "unique-order", Statement: "Order IDs are unique", Confidence: ConfidenceInferred},
		},
		Assumptions: []Assumption{
			{ID: "single-region", Statement: "Single region deployment", Impact: SeverityMedium},
		},
		Questions: []Question{
			{ID: "payment-provider", Text: "Which payment provider?", Blocking: false, Impact: SeverityHigh},
		},
	}
}

func validArchitecture() ArchitectureSpec {
	return ArchitectureSpec{
		Style:   "modular monolith",
		Summary: "A modular backend with explicit module contracts",
		Components: []Component{
			{ID: "api", Name: "API", Responsibility: "Expose HTTP endpoints"},
		},
		Stack: TechnologyStack{Language: "go", Datastore: []string{"postgresql"}},
		Boundaries: []Boundary{
			{ModuleHint: "order-module", Owns: []string{"Order"}, Rationale: "Order lifecycle changes together"},
		},
		Decisions: []ArchitectureDecision{
			{ID: "use-go", Decision: "Use Go", Rationale: "Small operational footprint"},
		},
	}
}

func validModuleMap() ModuleMap {
	return ModuleMap{Modules: []Module{
		{
			ID:             "order-module",
			Responsibility: "Own the order lifecycle",
			Scope:          []string{"orders"},
			Owns:           []string{"Order"},
			Provides: []InterfaceRef{
				{ID: "order.create", Kind: InterfaceAPI, Description: "Create an order"},
			},
			Deliverables: []string{"order service", "order tests"},
			Acceptance:   []string{"orders can be created"},
		},
		{
			ID:             "user-module",
			Responsibility: "Own user profiles",
			Scope:          []string{"users"},
			Owns:           []string{"User"},
			Provides: []InterfaceRef{
				{ID: "user.get", Kind: InterfaceAPI, Description: "Read a user"},
			},
			Deliverables: []string{"user service"},
			Acceptance:   []string{"users can be read"},
		},
	}}
}

func validContracts() ContractSet {
	return ContractSet{
		Version:      "1.0.0",
		GlobalSchema: "global-schema.yaml",
		Modules: []ModuleContract{
			{
				Module:  "order-module",
				Version: "1.0.0",
				Status:  ModuleStatusApproved,
				Provides: []InterfaceRef{
					{ID: "order.create", Kind: InterfaceAPI, Description: "Create an order"},
				},
				Owns:        []string{"Order"},
				Emits:       []string{"order.created"},
				Constraints: []string{"must not read user database"},
				Acceptance:  []string{"orders can be created"},
			},
			{
				Module:  "user-module",
				Version: "1.0.0",
				Status:  ModuleStatusApproved,
				Provides: []InterfaceRef{
					{ID: "user.get", Kind: InterfaceAPI, Description: "Read a user"},
				},
				Owns:        []string{"User"},
				Accepts:     []string{"order.created"},
				Constraints: []string{"must not write orders"},
				Acceptance:  []string{"users can be read"},
			},
		},
		APIs: []APIContract{
			{ID: "order.create", Module: "order-module", Method: MethodPost, Path: "/orders", ResponseSchema: "Order"},
			{ID: "user.get", Module: "user-module", Method: MethodGet, Path: "/users/{id}", ResponseSchema: "User"},
		},
		Events: []EventContract{
			{ID: "order.created", Producer: "order-module", Consumers: []string{"user-module"}, Version: "1.0.0", Schema: "OrderCreated", Delivery: DeliveryAsync, Idempotent: true},
		},
		Errors: []ErrorContract{
			{Code: "ORDER_NOT_FOUND", HTTPStatus: 404, Retryable: false, Description: "Order does not exist"},
		},
	}
}

func validBatches() []ExecutionBatch {
	return []ExecutionBatch{
		{ID: "B0", Modules: []string{"user-module"}, Entry: []string{"contracts approved"}, Exit: []string{"tests pass"}},
		{ID: "B1", Modules: []string{"order-module"}, Entry: []string{"B0 passed"}, Exit: []string{"tests pass"}},
	}
}

func validGraph() DependencyGraph {
	return DependencyGraph{
		Nodes: []DependencyNode{
			{ID: "user-module", Level: 0},
			{ID: "order-module", Level: 1},
		},
		Edges: []DependencyEdge{
			{Module: "order-module", DependsOn: "user-module", Type: DependencyContract, Reason: "consumes user.get"},
		},
		Batches: validBatches(),
	}
}

func validDataFlow() DataFlowGraph {
	return DataFlowGraph{Flows: []DataFlow{
		{ID: "DF-01", FromModule: "order-module", ToModule: "user-module", Artifact: "User", Protocol: "in-process call", Delivery: DeliverySync, Schema: "User"},
	}}
}

func validAgentPlan() AgentPlan {
	return AgentPlan{
		Teams: []AgentTeam{
			{
				ID:      "team-commerce",
				Modules: []string{"order-module", "user-module"},
				Roles:   []string{"generator", "evaluator"},
				Budget:  ResourceBudget{MaxContextTokens: 100000, MaxFixRounds: 3, MaxWallClockMinutes: 120},
			},
		},
		Profiles:    []string{"generator", "evaluator"},
		Permissions: "tool-permissions.yaml",
	}
}

func validDraft() HarnessDraft {
	return HarnessDraft{
		Project:         validProject(),
		Requirement:     validRequirement(),
		Architecture:    validArchitecture(),
		Modules:         validModuleMap(),
		Contracts:       validContracts(),
		DependencyGraph: validGraph(),
		ExecutionPlan:   ExecutionPlan{Batches: validBatches()},
		DataFlowGraph:   validDataFlow(),
		AgentPlan:       validAgentPlan(),
	}
}

func validScore() QualityScore {
	dimensions := make(map[string]float64, len(QualityDimensions))
	for _, dimension := range QualityDimensions {
		dimensions[dimension] = 90
	}
	return QualityScore{Total: 90, Dimensions: dimensions}
}

func validReport() ValidationReport {
	return ValidationReport{
		Passed:    true,
		Findings:  nil,
		Score:     validScore(),
		CheckedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
	}
}

func validPackage() HarnessPackage {
	return HarnessPackage{
		Manifest: PackageManifest{
			SchemaVersion: "harness/v1",
			ProjectID:     "shop",
			GeneratedAt:   time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC),
			SourceHash:    "sha256:abc",
			QualityScore:  90,
		},
		Files: []Artifact{
			{Path: "harness.yaml", MediaType: "application/yaml", Content: "schema_version: harness/v1\n"},
		},
	}
}
