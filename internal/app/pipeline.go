package app

import (
	"context"
	"fmt"

	"harnfac/internal/domain"
)

// Pipeline wires the harnfac engines into a deterministic harness pipeline.
type Pipeline struct {
	Requirement  domain.RequirementAnalyzer
	Architecture domain.ArchitectureDesigner
	Module       domain.ModuleDecomposer
	Contract     domain.ContractDesigner
	Dependency   domain.DependencyAnalyzer
	Agent        domain.AgentTeamDesigner
	Validation   domain.HarnessValidator
	Generator    domain.HarnessGenerator
}

// NewPipeline creates a Pipeline with all required engines.
func NewPipeline(req domain.RequirementAnalyzer, arch domain.ArchitectureDesigner, mod domain.ModuleDecomposer, con domain.ContractDesigner, dep domain.DependencyAnalyzer, ag domain.AgentTeamDesigner, val domain.HarnessValidator, gen domain.HarnessGenerator) *Pipeline {
	return &Pipeline{Requirement: req, Architecture: arch, Module: mod, Contract: con, Dependency: dep, Agent: ag, Validation: val, Generator: gen}
}

// Run executes the harness generation pipeline.
func (p *Pipeline) Run(ctx context.Context, in domain.GoalInput, opts domain.Options) (domain.HarnessPackage, domain.ValidationReport, error) {
	opts = opts.Normalize()
	if p == nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, domain.NewError(domain.CodeInvalidInput, "pipeline is nil")
	}
	if err := p.checkDeps(); err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}

	reqSpec, err := p.Requirement.Analyze(ctx, in)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	if n := blockingCount(reqSpec.Questions); n > 0 && !opts.AssumeYes {
		return domain.HarnessPackage{}, domain.ValidationReport{}, domain.NewError(domain.CodeApprovalRequired, fmt.Sprintf("%d blocking questions require confirmation", n))
	}

	arch, err := p.Architecture.Design(ctx, reqSpec)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	modules, err := p.Module.Decompose(ctx, reqSpec, arch)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	contracts, err := p.Contract.Design(ctx, modules)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	depGraph, dataFlow, execPlan, err := p.Dependency.Analyze(ctx, contracts)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	agentPlan, err := p.Agent.Design(ctx, modules, contracts)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}

	draft := domain.HarnessDraft{
		Project:         reqSpec.Project,
		Requirement:     reqSpec,
		Architecture:    arch,
		Modules:         modules,
		Contracts:       contracts,
		DependencyGraph: depGraph,
		ExecutionPlan:   execPlan,
		DataFlowGraph:   dataFlow,
		AgentPlan:       agentPlan,
	}
	report, err := p.Validation.Validate(ctx, draft)
	if err != nil {
		return domain.HarnessPackage{}, domain.ValidationReport{}, err
	}
	if !report.Passed {
		return domain.HarnessPackage{}, report, domain.NewError(domain.CodeValidationFailed, "validation failed")
	}
	if opts.DryRun {
		return domain.HarnessPackage{}, report, nil
	}
	pkg, err := p.Generator.Generate(ctx, draft, report, opts.OutDir)
	if err != nil {
		return domain.HarnessPackage{}, report, err
	}
	return pkg, report, nil
}

func (p *Pipeline) checkDeps() error {
	if p.Requirement == nil || p.Architecture == nil || p.Module == nil || p.Contract == nil || p.Dependency == nil || p.Agent == nil || p.Validation == nil || p.Generator == nil {
		return domain.NewError(domain.CodeInvalidInput, "pipeline dependencies are required")
	}
	return nil
}

func blockingCount(qs []domain.Question) int {
	n := 0
	for _, q := range qs {
		if q.Blocking {
			n++
		}
	}
	return n
}
