package dependency

import (
	"context"
	"fmt"
	"sort"

	"harnfac/internal/domain"
)

// Analyzer implements domain.DependencyAnalyzer deterministically from contracts.
type Analyzer struct{}

// New creates a DependencyAnalyzer.
func New() *Analyzer { return &Analyzer{} }

// Analyze derives development dependency graph, runtime data flow, and execution plan.
func (a *Analyzer) Analyze(ctx context.Context, in domain.ContractSet) (domain.DependencyGraph, domain.DataFlowGraph, domain.ExecutionPlan, error) {
	if err := ctx.Err(); err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, domain.WrapError(domain.CodeInvalidInput, "analyze dependencies", err)
	}
	if err := in.Validate(); err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}

	modules := moduleIDs(in)
	edges, err := buildEdges(in)
	if err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}
	if cycle := findCycle(modules, edges); len(cycle) > 0 {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("dependency cycle: %v", cycle))
	}
	batches, levels := buildBatches(modules, edges)
	nodes := make([]domain.DependencyNode, 0, len(modules))
	for _, m := range modules {
		nodes = append(nodes, domain.DependencyNode{ID: m, Level: levels[m]})
	}
	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Level != nodes[j].Level {
			return nodes[i].Level < nodes[j].Level
		}
		return nodes[i].ID < nodes[j].ID
	})
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Module != edges[j].Module {
			return edges[i].Module < edges[j].Module
		}
		return edges[i].DependsOn < edges[j].DependsOn
	})

	dg := domain.DependencyGraph{Nodes: nodes, Edges: edges, Batches: batches}
	if err := dg.Validate(); err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}
	df, err := buildDataFlow(in)
	if err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}
	if err := df.Validate(); err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}
	ep := domain.ExecutionPlan{Batches: batches}
	if err := ep.Validate(); err != nil {
		return domain.DependencyGraph{}, domain.DataFlowGraph{}, domain.ExecutionPlan{}, err
	}
	return dg, df, ep, nil
}

func moduleIDs(in domain.ContractSet) []string {
	ids := make([]string, 0, len(in.Modules))
	for _, m := range in.Modules {
		ids = append(ids, m.Module)
	}
	sort.Strings(ids)
	return ids
}

type edgeKey struct{ module, dependsOn string }

func buildEdges(in domain.ContractSet) ([]domain.DependencyEdge, error) {
	producerByEvent := make(map[string]string, len(in.Events))
	for _, e := range in.Events {
		producerByEvent[e.ID] = e.Producer
	}
	seen := map[edgeKey]domain.DependencyEdge{}
	add := func(module, dependsOn string, typ domain.DependencyType, reason string) error {
		if module == "" || dependsOn == "" || module == dependsOn {
			return nil
		}
		k := edgeKey{module: module, dependsOn: dependsOn}
		if existing, ok := seen[k]; ok {
			if edgePriority(typ) < edgePriority(existing.Type) {
				existing.Type = typ
			}
			existing.Reason = existing.Reason + "; " + reason
			seen[k] = existing
			return nil
		}
		seen[k] = domain.DependencyEdge{Module: module, DependsOn: dependsOn, Type: typ, Reason: reason}
		return nil
	}

	for _, m := range in.Modules {
		for _, c := range m.Consumes {
			if err := add(m.Module, c.Module, c.Type, fmt.Sprintf("consumes %s", c.Interface)); err != nil {
				return nil, err
			}
		}
		for _, ev := range m.Accepts {
			producer, ok := producerByEvent[ev]
			if !ok {
				return nil, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("module %q accepts unknown event %q", m.Module, ev))
			}
			if err := add(m.Module, producer, domain.DependencyContract, fmt.Sprintf("accepts event %s", ev)); err != nil {
				return nil, err
			}
		}
	}
	for _, ev := range in.Events {
		for _, consumer := range ev.Consumers {
			if err := add(consumer, ev.Producer, domain.DependencyContract, fmt.Sprintf("consumes event %s", ev.ID)); err != nil {
				return nil, err
			}
		}
	}

	edges := make([]domain.DependencyEdge, 0, len(seen))
	for _, e := range seen {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].Module != edges[j].Module {
			return edges[i].Module < edges[j].Module
		}
		return edges[i].DependsOn < edges[j].DependsOn
	})
	return edges, nil
}

func edgePriority(t domain.DependencyType) int {
	switch t {
	case domain.DependencyCompile:
		return 0
	case domain.DependencyContract:
		return 1
	case domain.DependencyRuntime:
		return 2
	default:
		return 3
	}
}

func findCycle(modules []string, edges []domain.DependencyEdge) []string {
	adj := make(map[string][]string, len(modules))
	for _, e := range edges {
		adj[e.Module] = append(adj[e.Module], e.DependsOn)
	}
	for k := range adj {
		sort.Strings(adj[k])
	}
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int, len(modules))
	stack := make([]string, 0, len(modules))
	var cycle []string
	var dfs func(string) bool
	dfs = func(n string) bool {
		color[n] = gray
		stack = append(stack, n)
		for _, dep := range adj[n] {
			switch color[dep] {
			case white:
				if dfs(dep) {
					return true
				}
			case gray:
				idx := -1
				for i, s := range stack {
					if s == dep {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycle = append([]string{}, stack[idx:]...)
					cycle = append(cycle, dep)
				} else {
					cycle = []string{dep, n, dep}
				}
				return true
			}
		}
		stack = stack[:len(stack)-1]
		color[n] = black
		return false
	}
	for _, m := range modules {
		if color[m] == white {
			if dfs(m) {
				return cycle
			}
		}
	}
	return nil
}

func buildBatches(modules []string, edges []domain.DependencyEdge) ([]domain.ExecutionBatch, map[string]int) {
	deps := make(map[string][]string, len(modules))
	indeg := make(map[string]int, len(modules))
	for _, m := range modules {
		indeg[m] = 0
	}
	for _, e := range edges {
		deps[e.Module] = append(deps[e.Module], e.DependsOn)
		indeg[e.Module]++
		if _, ok := indeg[e.DependsOn]; !ok {
			indeg[e.DependsOn] = 0
		}
	}
	// longest-path level from sources
	level := make(map[string]int, len(modules))
	memo := make(map[string]int, len(modules))
	visiting := map[string]bool{}
	var depth func(string) int
	depth = func(m string) int {
		if v, ok := memo[m]; ok {
			return v
		}
		if visiting[m] {
			return 0
		}
		visiting[m] = true
		maxDep := -1
		for _, d := range deps[m] {
			lv := depth(d)
			if lv > maxDep {
				maxDep = lv
			}
		}
		visiting[m] = false
		memo[m] = maxDep + 1
		return memo[m]
	}
	maxLevel := 0
	for _, m := range modules {
		lv := depth(m)
		level[m] = lv
		if lv > maxLevel {
			maxLevel = lv
		}
	}
	byLevel := make([][]string, maxLevel+1)
	for _, m := range modules {
		lv := level[m]
		byLevel[lv] = append(byLevel[lv], m)
	}
	batches := make([]domain.ExecutionBatch, 0, len(byLevel))
	for i, ms := range byLevel {
		sort.Strings(ms)
		entry := []string{fmt.Sprintf("B%d entry: contracts approved", i)}
		exit := []string{fmt.Sprintf("B%d exit: tests pass", i)}
		batches = append(batches, domain.ExecutionBatch{
			ID:      fmt.Sprintf("B%d", i),
			Modules: ms,
			Entry:   entry,
			Exit:    exit,
		})
	}
	return batches, level
}

func buildDataFlow(in domain.ContractSet) (domain.DataFlowGraph, error) {
	modules := map[string]struct{}{}
	for _, m := range in.Modules {
		modules[m.Module] = struct{}{}
	}
	flows := make([]domain.DataFlow, 0)
	seen := map[string]struct{}{}

	add := func(from, to, artifact, protocol string, delivery domain.Delivery, schema string) {
		if from == "" || to == "" {
			return
		}
		key := fmt.Sprintf("%s|%s|%s|%s|%s|%s", from, to, artifact, protocol, delivery, schema)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		flows = append(flows, domain.DataFlow{
			ID:         fmt.Sprintf("df-%d", len(flows)+1),
			FromModule: from,
			ToModule:   to,
			Artifact:   artifact,
			Protocol:   protocol,
			Delivery:   delivery,
			Schema:     schema,
		})
	}

	for _, m := range in.Modules {
		for _, c := range m.Consumes {
			if _, ok := modules[c.Module]; !ok {
				return domain.DataFlowGraph{}, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("data flow consumer %q references unknown provider %q", m.Module, c.Module))
			}
			artifact := c.Interface
			schema := c.Interface
			protocol := "interface-call"
			delivery := domain.DeliverySync
			if c.Type == domain.DependencyRuntime {
				delivery = domain.DeliveryAsync
				protocol = "runtime-call"
			}
			add(c.Module, m.Module, artifact, protocol, delivery, schema)
		}
	}
	for _, ev := range in.Events {
		if _, ok := modules[ev.Producer]; !ok {
			return domain.DataFlowGraph{}, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("event %q has unknown producer %q", ev.ID, ev.Producer))
		}
		for _, c := range ev.Consumers {
			if _, ok := modules[c]; !ok {
				return domain.DataFlowGraph{}, domain.NewError(domain.CodeContractViolation, fmt.Sprintf("event %q has unknown consumer %q", ev.ID, c))
			}
			add(ev.Producer, c, ev.ID, "event", ev.Delivery, ev.Schema)
		}
	}

	sort.Slice(flows, func(i, j int) bool {
		if flows[i].FromModule != flows[j].FromModule {
			return flows[i].FromModule < flows[j].FromModule
		}
		if flows[i].ToModule != flows[j].ToModule {
			return flows[i].ToModule < flows[j].ToModule
		}
		if flows[i].Artifact != flows[j].Artifact {
			return flows[i].Artifact < flows[j].Artifact
		}
		return flows[i].Protocol < flows[j].Protocol
	})
	for i := range flows {
		flows[i].ID = fmt.Sprintf("df-%02d", i+1)
	}
	return domain.DataFlowGraph{Flows: flows}, nil
}
