package workflow

import (
	"fmt"
	"sort"
	"strings"
)

// GraphNode represents a resolved task in the deterministic execution DAG.
type GraphNode struct {
	Key                   string         `json:"key"`
	SubprojectID          string         `json:"subprojectId"`
	StageID               string         `json:"stageId"`
	TaskID                string         `json:"taskId"`
	DeclIndex             int            `json:"declIndex"`
	Task                  TaskSpec       `json:"task"`
	StageApprovalRequired bool           `json:"stageApprovalRequired,omitempty"`
	StageWhen             *ConditionSpec `json:"stageWhen,omitempty"`
	ResolvedTheme         ThemeConfig    `json:"resolvedTheme"`
	ResolvedParams        map[string]any `json:"resolvedParams"`
	FailurePolicy         FailurePolicy  `json:"failurePolicy"`
	DependsOn             []string       `json:"dependsOn,omitempty"`  // canonical upstream keys
	Dependents            []string       `json:"dependents,omitempty"` // canonical downstream keys
}

// ExecutionGraph holds the validated DAG and deterministic topological order for a MasterScript.
type ExecutionGraph struct {
	Nodes map[string]*GraphNode `json:"nodes"`
	Order []string              `json:"order"` // deterministic topological execution order
}

// BuildGraph resolves all subprojects, stages, child scripts, theme overrides, parameters,
// and dependencies into a validated DAG, detecting missing references and dependency cycles.
func BuildGraph(ms *MasterScript, children map[string]*ChildScript) (*ExecutionGraph, []ValidationError) {
	var errs []ValidationError
	nodes := make(map[string]*GraphNode)
	subTasks := make(map[string][]string)   // subprojectID -> task keys
	stageTasks := make(map[string][]string) // subprojectID/stageID -> task keys
	subExists := make(map[string]bool)
	stageExists := make(map[string]bool)

	assetMap := make(map[string]AssetRef, len(ms.Assets))
	for _, a := range ms.Assets {
		assetMap[a.ID] = a
	}

	declIdx := 0
	for _, sub := range ms.Subprojects {
		subExists[sub.ID] = true
		subTheme := ResolveTheme(ms.Theme, sub.ThemeOverride)

		for _, stg := range sub.Stages {
			stgKey := sub.ID + "/" + stg.ID
			stageExists[stgKey] = true

			var childDefaults map[string]any
			var tasks []TaskSpec
			if stg.ScriptRef != "" && children != nil {
				if cs := children[stg.ScriptRef]; cs != nil {
					childDefaults = cs.Defaults
					tasks = append(tasks, cs.Tasks...)
				}
			}
			tasks = append(tasks, stg.Tasks...)

			for _, tsk := range tasks {
				key := TaskKey(sub.ID, stg.ID, tsk.ID)
				policy := ms.FailurePolicy
				if policy == "" {
					policy = FailurePolicyStop
				}
				if stg.FailurePolicy != "" {
					policy = stg.FailurePolicy
				}
				if tsk.FailurePolicy != "" {
					policy = tsk.FailurePolicy
				}
				resolvedParams := ResolveTaskParams(ms.Defaults, childDefaults, stg.ParamOverrides, tsk.Params, subTheme, assetMap)
				stageApproval := stg.ApprovalRequired != nil && *stg.ApprovalRequired
				nodes[key] = &GraphNode{
					Key:                   key,
					SubprojectID:          sub.ID,
					StageID:               stg.ID,
					TaskID:                tsk.ID,
					DeclIndex:             declIdx,
					Task:                  tsk,
					StageApprovalRequired: stageApproval,
					StageWhen:             stg.When,
					ResolvedTheme:         subTheme,
					ResolvedParams:        resolvedParams,
					FailurePolicy:         policy,
				}
				declIdx++
				subTasks[sub.ID] = append(subTasks[sub.ID], key)
				stageTasks[stgKey] = append(stageTasks[stgKey], key)
			}
		}
	}

	addEdge := func(fromKey, toKey string) {
		if fromKey == toKey {
			return
		}
		toNode := nodes[toKey]
		fromNode := nodes[fromKey]
		for _, existing := range toNode.DependsOn {
			if existing == fromKey {
				return
			}
		}
		toNode.DependsOn = append(toNode.DependsOn, fromKey)
		fromNode.Dependents = append(fromNode.Dependents, toKey)
	}

	// Resolve subproject, stage, and task dependencies
	for _, sub := range ms.Subprojects {
		// 1. Subproject-level dependencies: every task in sub depends on every task in depSub
		for _, depSub := range sub.DependsOn {
			if !subExists[depSub] {
				errs = append(errs, ValidationError{
					SubprojectID: sub.ID, Field: "dependsOn", Code: "UNKNOWN_DEPENDENCY",
					Message: fmt.Sprintf("subproject %q depends on unknown subproject %q", sub.ID, depSub),
				})
				continue
			}
			if depSub == sub.ID {
				errs = append(errs, ValidationError{
					SubprojectID: sub.ID, Field: "dependsOn", Code: "DEPENDENCY_CYCLE",
					Message: fmt.Sprintf("subproject %q cannot depend on itself", sub.ID),
				})
				continue
			}
			for _, dst := range subTasks[sub.ID] {
				for _, src := range subTasks[depSub] {
					addEdge(src, dst)
				}
			}
		}

		// 2. Stage-level and task-level dependencies
		for _, stg := range sub.Stages {
			stgKey := sub.ID + "/" + stg.ID
			for _, depStg := range stg.DependsOn {
				targetStgKey := depStg
				if !strings.Contains(depStg, "/") {
					targetStgKey = sub.ID + "/" + depStg
				}
				if !stageExists[targetStgKey] {
					errs = append(errs, ValidationError{
						SubprojectID: sub.ID, StageID: stg.ID, Field: "dependsOn", Code: "UNKNOWN_DEPENDENCY",
						Message: fmt.Sprintf("stage %q depends on unknown stage %q", stgKey, depStg),
					})
					continue
				}
				if targetStgKey == stgKey {
					errs = append(errs, ValidationError{
						SubprojectID: sub.ID, StageID: stg.ID, Field: "dependsOn", Code: "DEPENDENCY_CYCLE",
						Message: fmt.Sprintf("stage %q cannot depend on itself", stgKey),
					})
					continue
				}
				for _, dst := range stageTasks[stgKey] {
					for _, src := range stageTasks[targetStgKey] {
						addEdge(src, dst)
					}
				}
			}

			for _, tKey := range stageTasks[stgKey] {
				gn := nodes[tKey]
				for _, dep := range gn.Task.DependsOn {
					resolvedDep := dep
					if !strings.Contains(dep, "/") {
						resolvedDep = TaskKey(sub.ID, stg.ID, dep)
					}
					if _, ok := nodes[resolvedDep]; !ok {
						errs = append(errs, ValidationError{
							SubprojectID: sub.ID, StageID: stg.ID, TaskID: gn.TaskID,
							Field: "dependsOn", Code: "UNKNOWN_DEPENDENCY",
							Message: fmt.Sprintf("task %q depends on unknown task %q", tKey, dep),
						})
						continue
					}
					if resolvedDep == tKey {
						errs = append(errs, ValidationError{
							SubprojectID: sub.ID, StageID: stg.ID, TaskID: gn.TaskID,
							Field: "dependsOn", Code: "DEPENDENCY_CYCLE",
							Message: fmt.Sprintf("task %q cannot depend on itself", tKey),
						})
						continue
					}
					addEdge(resolvedDep, tKey)
				}
			}
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}

	// Deterministic topological sort (Kahn's algorithm with declaration-order priority)
	inDegree := make(map[string]int, len(nodes))
	ready := make([]string, 0, len(nodes))
	for k, n := range nodes {
		inDegree[k] = len(n.DependsOn)
		if inDegree[k] == 0 {
			ready = append(ready, k)
		}
	}
	sortByDecl := func(keys []string) {
		sort.Slice(keys, func(i, j int) bool {
			return nodes[keys[i]].DeclIndex < nodes[keys[j]].DeclIndex
		})
	}
	sortByDecl(ready)

	order := make([]string, 0, len(nodes))
	for len(ready) > 0 {
		curr := ready[0]
		ready = ready[1:]
		order = append(order, curr)

		deps := append([]string(nil), nodes[curr].Dependents...)
		sortByDecl(deps)
		for _, nxt := range deps {
			inDegree[nxt]--
			if inDegree[nxt] == 0 {
				ready = append(ready, nxt)
				sortByDecl(ready)
			}
		}
	}

	if len(order) != len(nodes) {
		cyclePath := findCyclePath(nodes)
		errs = append(errs, ValidationError{
			Field: "dependsOn", Code: "DEPENDENCY_CYCLE",
			Message: fmt.Sprintf("dependency cycle detected: %s", strings.Join(cyclePath, " -> ")),
		})
		return nil, errs
	}

	return &ExecutionGraph{Nodes: nodes, Order: order}, nil
}

// DownstreamTasks returns all transitive downstream task keys that depend on rootKey,
// sorted in deterministic topological execution order.
func (g *ExecutionGraph) DownstreamTasks(rootKey string) []string {
	if g == nil {
		return nil
	}
	root, ok := g.Nodes[rootKey]
	if !ok {
		return nil
	}
	visited := make(map[string]bool)
	queue := append([]string(nil), root.Dependents...)
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		if visited[curr] {
			continue
		}
		visited[curr] = true
		if n := g.Nodes[curr]; n != nil {
			queue = append(queue, n.Dependents...)
		}
	}
	out := make([]string, 0, len(visited))
	for _, k := range g.Order {
		if visited[k] {
			out = append(out, k)
		}
	}
	return out
}

func findCyclePath(nodes map[string]*GraphNode) []string {
	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(nodes))
	keys := make([]string, 0, len(nodes))
	for k := range nodes {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return nodes[keys[i]].DeclIndex < nodes[keys[j]].DeclIndex
	})

	var stack []string
	var cycle []string
	var dfs func(k string) bool
	dfs = func(k string) bool {
		state[k] = visiting
		stack = append(stack, k)
		for _, nxt := range nodes[k].Dependents {
			if state[nxt] == visiting {
				idx := 0
				for i, s := range stack {
					if s == nxt {
						idx = i
						break
					}
				}
				cycle = append(append([]string(nil), stack[idx:]...), nxt)
				return true
			}
			if state[nxt] == unvisited && dfs(nxt) {
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[k] = visited
		return false
	}

	for _, k := range keys {
		if state[k] == unvisited && dfs(k) {
			return cycle
		}
	}
	return []string{"cycle"}
}
