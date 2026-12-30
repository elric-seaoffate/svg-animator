package workflow

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// ImpactOptions configures a dry-run impact analysis before execution approval (Stage 24).
type ImpactOptions struct {
	Scope          string         `json:"scope,omitempty"`
	ParamOverrides map[string]any `json:"paramOverrides,omitempty"`
}

// ImpactTaskItem describes the predicted action for a single task during dry-run impact planning.
type ImpactTaskItem struct {
	TaskKey             string   `json:"taskKey"`
	Skill               string   `json:"skill"`
	Action              string   `json:"action"` // "create", "update", "rerun", "unchanged"
	Reasons             []string `json:"reasons,omitempty"`
	OutputPath          string   `json:"outputPath,omitempty"`
	CurrentVersion      int      `json:"currentVersion,omitempty"`
	NextVersion         int      `json:"nextVersion,omitempty"`
	SupersedesApproved  bool     `json:"supersedesApproved,omitempty"`
	EstimatedDurationMs int64    `json:"estimatedDurationMs,omitempty"`
}

// ImpactReport provides a structured pre-execution dry-run analysis of changes, dependencies, and outputs (Stage 24).
type ImpactReport struct {
	ProjectID                   string           `json:"projectId"`
	Scope                       string           `json:"scope"`
	MasterSHA256                string           `json:"masterSha256"`
	TotalPlannedTasks           int              `json:"totalPlannedTasks"`
	TasksToCreate               []ImpactTaskItem `json:"tasksToCreate"`
	TasksToUpdate               []ImpactTaskItem `json:"tasksToUpdate"`
	TasksToRerun                []ImpactTaskItem `json:"tasksToRerun"`
	TasksUnchanged              []ImpactTaskItem `json:"tasksUnchanged"`
	ComponentsAffected          []string         `json:"componentsAffected"`
	DownstreamDependencies      []string         `json:"downstreamDependencies"`
	OutputsToRegenerate         []string         `json:"outputsToRegenerate"`
	ApprovedArtifactsSuperseded []string         `json:"approvedArtifactsSuperseded"`
	ApprovalRequired            bool             `json:"approvalRequired"`
	SupersedeApprovalRequired   bool             `json:"supersedeApprovalRequired"`
	EstimatedDurationMs         int64            `json:"estimatedDurationMs"`
	EstimationBasis             string           `json:"estimationBasis"`
}

// PlanImpact computes a deterministic dry-run impact analysis for a workspace without mutating any state or artifacts.
func PlanImpact(ws *Workspace, opts ImpactOptions) (*ImpactReport, error) {
	loaded, err := ws.LoadAndValidate()
	if err != nil {
		return nil, err
	}
	if !loaded.Validation.Valid || loaded.Graph == nil {
		msg := "workspace validation failed"
		if len(loaded.Validation.Errors) > 0 {
			msg = fmt.Sprintf("workspace validation failed with %d error(s): %s", len(loaded.Validation.Errors), loaded.Validation.Errors[0].Error())
		}
		return nil, fmt.Errorf("%s", msg)
	}
	scope := strings.TrimSpace(opts.Scope)
	if scope == "" {
		scope = "full"
	}
	targetSet, _, err := selectScopeTasks(ws, loaded.Graph, scope)
	if err != nil {
		return nil, err
	}

	report := &ImpactReport{
		ProjectID:                   loaded.Master.Project.ID,
		Scope:                       scope,
		MasterSHA256:                loaded.MasterSHA256,
		TotalPlannedTasks:           len(targetSet),
		TasksToCreate:               make([]ImpactTaskItem, 0),
		TasksToUpdate:               make([]ImpactTaskItem, 0),
		TasksToRerun:                make([]ImpactTaskItem, 0),
		TasksUnchanged:              make([]ImpactTaskItem, 0),
		ComponentsAffected:          make([]string, 0),
		DownstreamDependencies:      make([]string, 0),
		OutputsToRegenerate:         make([]string, 0),
		ApprovedArtifactsSuperseded: make([]string, 0),
		ApprovalRequired:            loaded.Master.ApprovalRequired,
	}

	compSet := make(map[string]bool)
	downSet := make(map[string]bool)
	measuredTasks := 0
	var totalEstMs int64

	// Map component definitions' current workspace SHA-256 hashes for change detection
	compHashes := make(map[string]string)
	for _, c := range ws.ListWorkspaceComponents() {
		compHashes[c.QualifiedName] = c.ContentHash
	}

	for _, taskKey := range loaded.Graph.Order {
		if !targetSet[taskKey] {
			continue
		}
		gn := loaded.Graph.Nodes[taskKey]
		if gn.StageApprovalRequired || (gn.Task.ApprovalRequired != nil && *gn.Task.ApprovalRequired) {
			report.ApprovalRequired = true
		}
		activeRec, _ := ws.Store.GetActiveTaskExecution(loaded.Master.Project.ID, taskKey)

		// Detect components referenced or defined by this task
		if gn.Task.Skill == "component.define" || gn.Task.Skill == "component.nest_child" || gn.Task.Skill == "component.set_layout_anchors" || gn.Task.Skill == "component.define_anim_preset" {
			if q := pStr(gn.ResolvedParams, "qualifiedName", ""); q != "" {
				compSet[q] = true
			} else if parent := pStr(gn.ResolvedParams, "parent", ""); parent != "" {
				compSet[parent] = true
			} else if comp := pStr(gn.ResolvedParams, "component", ""); comp != "" {
				compSet[comp] = true
			} else if ns, nm := pStr(gn.ResolvedParams, "namespace", ""), pStr(gn.ResolvedParams, "name", ""); nm != "" {
				if ns != "" {
					compSet[ns+"."+nm] = true
				} else {
					compSet[nm] = true
				}
			}
		} else if strings.HasPrefix(gn.Task.Skill, "component.use:") {
			compSet[strings.TrimPrefix(gn.Task.Skill, "component.use:")] = true
		} else if gn.Task.Skill == "component.instantiate" || gn.Task.Skill == "library.import" || gn.Task.Skill == "library.publish" {
			if c := pStr(gn.ResolvedParams, "component", ""); c != "" {
				compSet[c] = true
			}
		}

		// Collect downstream dependencies outside targetSet
		for _, ds := range loaded.Graph.DownstreamTasks(taskKey) {
			if !targetSet[ds] {
				downSet[ds] = true
			}
		}

		estMs, hasHist := ws.Store.AverageTaskDurationMs(loaded.Master.Project.ID, taskKey)
		if hasHist {
			measuredTasks++
		}

		item := ImpactTaskItem{
			TaskKey:             taskKey,
			Skill:               gn.Task.Skill,
			OutputPath:          gn.Task.OutputPath,
			EstimatedDurationMs: estMs,
		}

		if activeRec == nil {
			item.Action = "create"
			item.NextVersion = 1
			item.Reasons = []string{"no prior execution recorded"}
			report.TasksToCreate = append(report.TasksToCreate, item)
			if gn.Task.OutputPath != "" {
				report.OutputsToRegenerate = append(report.OutputsToRegenerate, fmt.Sprintf("%s -> %s (v1)", taskKey, gn.Task.OutputPath))
			}
			totalEstMs += estMs
			continue
		}

		item.CurrentVersion = activeRec.Version
		nextVer := activeRec.Version + 1
		if hist, hErr := ws.Store.GetTaskHistory(loaded.Master.Project.ID, taskKey); hErr == nil {
			for _, h := range hist {
				if h.Version >= nextVer {
					nextVer = h.Version + 1
				}
			}
		}
		item.NextVersion = nextVer

		// Check whether inputs, script, params, theme, or stale status changed
		var reasons []string
		if activeRec.Stale {
			reasons = append(reasons, fmt.Sprintf("marked stale (%s)", defaultStr(activeRec.StaleReason, "upstream changed")))
		}
		if activeRec.ScriptSHA256 != "" && activeRec.ScriptSHA256 != loaded.MasterSHA256 {
			reasons = append(reasons, "master/script hash changed")
		}
		if activeRec.ThemeVersion != gn.ResolvedTheme.Version {
			reasons = append(reasons, fmt.Sprintf("theme version changed (%s -> %s)", activeRec.ThemeVersion, gn.ResolvedTheme.Version))
		}
		// Compare resolved params deterministically using deep merge matching executor.go (C-08)
		mergedParams := make(map[string]any, len(gn.ResolvedParams))
		mergeParamMaps(mergedParams, gn.ResolvedParams)
		mergeParamMaps(mergedParams, opts.ParamOverrides)
		newParamB, _ := json.Marshal(mergedParams)
		oldParamB, _ := json.Marshal(activeRec.ResolvedParams)
		if string(newParamB) != string(oldParamB) {
			reasons = append(reasons, "resolved parameters changed")
		}
		if activeRec.Status == enginewf.StatusFailed {
			reasons = append(reasons, "prior execution failed")
		}

		isExplicitTargetedScope := scope != "full"
		if len(reasons) > 0 {
			item.Action = "update"
			item.Reasons = reasons
			if activeRec.Approved {
				item.SupersedesApproved = true
				report.SupersedeApprovalRequired = true
				report.ApprovedArtifactsSuperseded = append(report.ApprovedArtifactsSuperseded, fmt.Sprintf("%s (v%d)", taskKey, activeRec.Version))
			}
			report.TasksToUpdate = append(report.TasksToUpdate, item)
			if gn.Task.OutputPath != "" {
				report.OutputsToRegenerate = append(report.OutputsToRegenerate, fmt.Sprintf("%s -> %s (v%d -> v%d)", taskKey, gn.Task.OutputPath, activeRec.Version, item.NextVersion))
			}
			totalEstMs += estMs
		} else if isExplicitTargetedScope {
			item.Action = "rerun"
			item.Reasons = []string{fmt.Sprintf("explicitly selected by scope %q", scope)}
			if activeRec.Approved {
				item.SupersedesApproved = true
				report.SupersedeApprovalRequired = true
				report.ApprovedArtifactsSuperseded = append(report.ApprovedArtifactsSuperseded, fmt.Sprintf("%s (v%d)", taskKey, activeRec.Version))
			}
			report.TasksToRerun = append(report.TasksToRerun, item)
			if gn.Task.OutputPath != "" {
				report.OutputsToRegenerate = append(report.OutputsToRegenerate, fmt.Sprintf("%s -> %s (v%d -> v%d)", taskKey, gn.Task.OutputPath, activeRec.Version, item.NextVersion))
			}
			totalEstMs += estMs
		} else {
			item.Action = "unchanged"
			item.NextVersion = activeRec.Version
			item.Reasons = []string{"active version matches current scripts and parameters"}
			report.TasksUnchanged = append(report.TasksUnchanged, item)
		}
	}

	for c := range compSet {
		report.ComponentsAffected = append(report.ComponentsAffected, c)
	}
	sort.Strings(report.ComponentsAffected)
	for d := range downSet {
		report.DownstreamDependencies = append(report.DownstreamDependencies, d)
	}
	sort.Strings(report.DownstreamDependencies)

	report.EstimatedDurationMs = totalEstMs
	if measuredTasks > 0 {
		report.EstimationBasis = fmt.Sprintf("historical SQLite checkpoint timings (%d measured tasks)", measuredTasks)
	} else {
		report.EstimationBasis = "no prior run timing history available"
	}
	return report, nil
}
