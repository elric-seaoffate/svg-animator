package workflow

import (
	"context"
	"fmt"
	"reflect"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// VersionDiffReport compares two recorded versions of a single workflow task.
type VersionDiffReport struct {
	TaskKey         string            `json:"taskKey"`
	VersionA        int               `json:"versionA"`
	VersionB        int               `json:"versionB"`
	ScriptChanged   bool              `json:"scriptChanged"`
	SkillVerChanged bool              `json:"skillVerChanged"`
	OutputChanged   bool              `json:"outputChanged"`
	ParamChanges    map[string][2]any `json:"paramChanges,omitempty"`
	OutputHashA     string            `json:"outputHashA,omitempty"`
	OutputHashB     string            `json:"outputHashB,omitempty"`
	OutputBytesA    int64             `json:"outputBytesA,omitempty"`
	OutputBytesB    int64             `json:"outputBytesB,omitempty"`
}

// CompareTaskVersions produces a structured diff between two preserved historical versions of taskKey.
func CompareTaskVersions(ws *Workspace, projectID, taskKey string, vA, vB int) (*VersionDiffReport, error) {
	hist, err := ws.Store.GetTaskHistory(projectID, taskKey)
	if err != nil {
		return nil, err
	}
	var recA, recB *enginewf.TaskExecutionRecord
	for i := range hist {
		if hist[i].Version == vA {
			recA = &hist[i]
		}
		if hist[i].Version == vB {
			recB = &hist[i]
		}
	}
	if recA == nil || recB == nil {
		return nil, fmt.Errorf("requested versions (%d, %d) not found for task %q", vA, vB, taskKey)
	}

	diff := &VersionDiffReport{
		TaskKey:         taskKey,
		VersionA:        vA,
		VersionB:        vB,
		ScriptChanged:   recA.ScriptSHA256 != recB.ScriptSHA256,
		SkillVerChanged: recA.SkillVersion != recB.SkillVersion,
		ParamChanges:    make(map[string][2]any),
	}
	if len(recA.Outputs) > 0 {
		diff.OutputHashA = recA.Outputs[0].SHA256
		diff.OutputBytesA = recA.Outputs[0].SizeBytes
	}
	if len(recB.Outputs) > 0 {
		diff.OutputHashB = recB.Outputs[0].SHA256
		diff.OutputBytesB = recB.Outputs[0].SizeBytes
	}
	diff.OutputChanged = diff.OutputHashA != diff.OutputHashB

	allKeys := make(map[string]bool)
	for k := range recA.ResolvedParams {
		allKeys[k] = true
	}
	for k := range recB.ResolvedParams {
		allKeys[k] = true
	}
	for k := range allKeys {
		va := recA.ResolvedParams[k]
		vb := recB.ResolvedParams[k]
		if !reflect.DeepEqual(va, vb) {
			diff.ParamChanges[k] = [2]any{va, vb}
		}
	}
	return diff, nil
}

// RestoreTaskVersion switches the active pointer for taskKey back to targetVersion without deleting
// any newer versions, atomically marks downstream dependents stale, and refreshes outputs/output-manifest.json.
func RestoreTaskVersion(ws *Workspace, projectID, taskKey string, targetVersion int) (int, error) {
	if ws == nil || ws.Store == nil {
		return 0, fmt.Errorf("workspace store is nil")
	}
	unlock := lockCanonicalDir(ws.RootDir)
	defer unlock()

	loaded, err := ws.LoadAndValidate()
	if err != nil {
		return 0, fmt.Errorf("validating workspace before restore: %w", err)
	}
	var ds []string
	if loaded != nil && loaded.Graph != nil {
		ds = loaded.Graph.DownstreamTasks(taskKey)
	}
	staleMarked, err := ws.Store.SetActiveVersionAndMarkDownstreamStale(
		projectID,
		taskKey,
		targetVersion,
		ds,
		fmt.Sprintf("upstream %s restored to v%d", taskKey, targetVersion),
	)
	if err != nil {
		return 0, err
	}
	if _, err := ws.WriteOutputManifest(projectID); err != nil {
		return staleMarked, fmt.Errorf("refreshing output manifest after restore: %w", err)
	}
	return staleMarked, nil
}

// ReviseAndRerun selectively reruns a single task, stage, subproject, or all instances of a component
// while preserving historical versions and marking affected downstream tasks stale.
func ReviseAndRerun(ctx context.Context, ws *Workspace, opts ExecuteOptions) (*ExecuteResult, error) {
	if opts.Scope == "" || opts.Scope == "full" {
		return nil, fmt.Errorf("ReviseAndRerun requires a targeted scope (task:, stage:, subproject:, or component:)")
	}
	return ExecuteWorkspace(ctx, ws, opts)
}
