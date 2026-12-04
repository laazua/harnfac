package agent

import (
	"context"
	"fmt"
	"sort"

	"harnfac/internal/domain"
)

const defaultMaxParallelTeams = 3

// Designer implements domain.AgentTeamDesigner deterministically.
type Designer struct {
	maxParallelTeams int
}

// New creates an AgentTeamDesigner. maxParallelTeams defaults to 3 when <= 0.
func New(maxParallelTeams int) *Designer {
	if maxParallelTeams <= 0 {
		maxParallelTeams = defaultMaxParallelTeams
	}
	return &Designer{maxParallelTeams: maxParallelTeams}
}

// Design assigns modules to agent teams with required roles and budgets.
func (d *Designer) Design(ctx context.Context, modules domain.ModuleMap, contracts domain.ContractSet) (domain.AgentPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.AgentPlan{}, domain.WrapError(domain.CodeInvalidInput, "design agent teams", err)
	}
	if err := modules.Validate(); err != nil {
		return domain.AgentPlan{}, err
	}
	if err := contracts.Validate(); err != nil {
		return domain.AgentPlan{}, err
	}
	contractModules := make(map[string]struct{}, len(contracts.Modules))
	for _, c := range contracts.Modules {
		contractModules[c.Module] = struct{}{}
	}
	ids := make([]string, 0, len(modules.Modules))
	for _, m := range modules.Modules {
		if _, ok := contractModules[m.ID]; !ok {
			return domain.AgentPlan{}, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q missing contract", m.ID))
		}
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return domain.AgentPlan{}, domain.NewError(domain.CodeContractViolation, "no modules to assign")
	}

	teamCount := d.maxParallelTeams
	if teamCount > len(ids) {
		teamCount = len(ids)
	}
	if teamCount < 1 {
		teamCount = 1
	}
	teams := make([]domain.AgentTeam, 0, teamCount)
	for i := 0; i < teamCount; i++ {
		teams = append(teams, domain.AgentTeam{
			ID:    fmt.Sprintf("team-%02d", i+1),
			Roles: []string{"evaluator", "generator"},
			Budget: domain.ResourceBudget{
				MaxContextTokens:    128000,
				MaxFixRounds:        3,
				MaxWallClockMinutes: 60,
			},
		})
	}
	for i, id := range ids {
		t := i % teamCount
		teams[t].Modules = append(teams[t].Modules, id)
	}
	for i := range teams {
		sort.Strings(teams[i].Modules)
		sort.Strings(teams[i].Roles)
	}

	plan := domain.AgentPlan{
		Teams:       teams,
		Profiles:    []string{"evaluator", "generator", "integrator", "planner"},
		Permissions: "docs/harness/agents/tool-permissions.yaml",
	}
	if err := plan.Validate(); err != nil {
		return domain.AgentPlan{}, err
	}
	return plan, nil
}
