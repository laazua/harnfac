package domain

import (
	"context"
	"testing"
)

type fakeLLM struct{}

func (fakeLLM) Complete(context.Context, LLMRequest) (LLMResponse, error) {
	return LLMResponse{}, nil
}

type fakeRequirementAnalyzer struct{}

func (fakeRequirementAnalyzer) Analyze(context.Context, GoalInput) (RequirementSpec, error) {
	return RequirementSpec{}, nil
}

type fakeArchitectureDesigner struct{}

func (fakeArchitectureDesigner) Design(context.Context, RequirementSpec) (ArchitectureSpec, error) {
	return ArchitectureSpec{}, nil
}

type fakeModuleDecomposer struct{}

func (fakeModuleDecomposer) Decompose(context.Context, RequirementSpec, ArchitectureSpec) (ModuleMap, error) {
	return ModuleMap{}, nil
}

type fakeContractDesigner struct{}

func (fakeContractDesigner) Design(context.Context, ModuleMap) (ContractSet, error) {
	return ContractSet{}, nil
}

type fakeDependencyAnalyzer struct{}

func (fakeDependencyAnalyzer) Analyze(context.Context, ContractSet) (DependencyGraph, DataFlowGraph, ExecutionPlan, error) {
	return DependencyGraph{}, DataFlowGraph{}, ExecutionPlan{}, nil
}

type fakeAgentTeamDesigner struct{}

func (fakeAgentTeamDesigner) Design(context.Context, ModuleMap, ContractSet) (AgentPlan, error) {
	return AgentPlan{}, nil
}

type fakeHarnessValidator struct{}

func (fakeHarnessValidator) Validate(context.Context, HarnessDraft) (ValidationReport, error) {
	return ValidationReport{}, nil
}

type fakeHarnessGenerator struct{}

func (fakeHarnessGenerator) Generate(context.Context, HarnessDraft, ValidationReport, string) (HarnessPackage, error) {
	return HarnessPackage{}, nil
}

type fakePipeline struct{}

func (fakePipeline) Run(context.Context, GoalInput, Options) (HarnessPackage, ValidationReport, error) {
	return HarnessPackage{}, ValidationReport{}, nil
}

var (
	_ LLM                  = fakeLLM{}
	_ RequirementAnalyzer  = fakeRequirementAnalyzer{}
	_ ArchitectureDesigner = fakeArchitectureDesigner{}
	_ ModuleDecomposer     = fakeModuleDecomposer{}
	_ ContractDesigner     = fakeContractDesigner{}
	_ DependencyAnalyzer   = fakeDependencyAnalyzer{}
	_ AgentTeamDesigner    = fakeAgentTeamDesigner{}
	_ HarnessValidator     = fakeHarnessValidator{}
	_ HarnessGenerator     = fakeHarnessGenerator{}
	_ Pipeline             = fakePipeline{}
)

func TestPortsAreFakeableWithoutNetwork(t *testing.T) {
	ctx := context.Background()
	if _, err := (fakeLLM{}).Complete(ctx, LLMRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeRequirementAnalyzer{}).Analyze(ctx, validGoal()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeArchitectureDesigner{}).Design(ctx, validRequirement()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeModuleDecomposer{}).Decompose(ctx, validRequirement(), validArchitecture()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeContractDesigner{}).Design(ctx, validModuleMap()); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := (fakeDependencyAnalyzer{}).Analyze(ctx, validContracts()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeAgentTeamDesigner{}).Design(ctx, validModuleMap(), validContracts()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeHarnessValidator{}).Validate(ctx, validDraft()); err != nil {
		t.Fatal(err)
	}
	if _, err := (fakeHarnessGenerator{}).Generate(ctx, validDraft(), validReport(), "/tmp/out"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := (fakePipeline{}).Run(ctx, validGoal(), validOptions()); err != nil {
		t.Fatal(err)
	}
}
