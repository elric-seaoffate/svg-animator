package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	appruntime "gitea.seaoffate.net/blackgrape/svg-animator/internal/runtime"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

// ExecuteOptions controls deterministic macro execution behavior and approval gates.
type ExecuteOptions struct {
	Scope               string          // "full", "subproject:<id>", "stage:<sub/stg>", "task:<sub/stg/tsk>", "component:<qualifiedName>"
	Approved            bool            // Must be true when master/stage/task declares approvalRequired: true
	SupersedeApproved   bool            // Must be true to replace an already Approved active artifact
	EngineVersion       string          // Recorded on every TaskExecutionRecord
	RunID               string          // Optional caller-supplied durable RunID
	ResumeRunID         string          // Stage 24: resume an interrupted/paused/failed run from durable checkpoints
	MaxRetries          int             // Stage 24: optional retry attempts on transient task failures (0..5)
	RetryBackoffMs      int             // Stage 24: optional backoff between retries in ms (0..2000)
	InterruptAfterTasks int             // Stage 24: optional deterministic pause after N executed target tasks (for testing)
	TaskDelayMs         int             // Stage 24: optional per-task pacing delay in ms (0..2000, for live crash-recovery testing)
	LibraryRoot         string          // Stage 24: optional shared library root override (defaults to <WorkflowsRoot>/_libraries)
	ParamOverrides      map[string]any  // Optional task-level overrides applied to targeted scope
	Capabilities        map[string]bool // Optional override map for allowlisted capability.* conditions
	Controller          *RunController  // Optional pause/resume/cancel controller
}

// RunController enables thread-safe Pause, Resume, and Cancel on a running macro job.
type RunController struct {
	mu        sync.Mutex
	paused    bool
	cancelled bool
	cond      *sync.Cond
}

// NewRunController returns an initialized RunController.
func NewRunController() *RunController {
	rc := &RunController{}
	rc.cond = sync.NewCond(&rc.mu)
	return rc
}

func (rc *RunController) Pause() {
	if rc == nil {
		return
	}
	rc.mu.Lock()
	rc.paused = true
	rc.mu.Unlock()
}

func (rc *RunController) Resume() {
	if rc == nil {
		return
	}
	rc.mu.Lock()
	rc.paused = false
	rc.cond.Broadcast()
	rc.mu.Unlock()
}

func (rc *RunController) Cancel() {
	if rc == nil {
		return
	}
	rc.mu.Lock()
	rc.cancelled = true
	rc.paused = false
	rc.cond.Broadcast()
	rc.mu.Unlock()
}

func (rc *RunController) waitOrCancel(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if rc == nil {
		return nil
	}
	stop := context.AfterFunc(ctx, func() {
		rc.mu.Lock()
		rc.cond.Broadcast()
		rc.mu.Unlock()
	})
	defer stop()

	rc.mu.Lock()
	defer rc.mu.Unlock()
	for rc.paused && !rc.cancelled {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		rc.cond.Wait()
	}
	if rc.cancelled {
		return context.Canceled
	}
	return ctx.Err()
}

// ExecuteResult summarizes a completed, paused, cancelled, or failed macro execution run.
type ExecuteResult struct {
	Run                  enginewf.ExecutionRunRecord    `json:"run"`
	TaskResults          []enginewf.TaskExecutionRecord `json:"taskResults"`
	ManifestPath         string                         `json:"manifestPath,omitempty"`
	LogPath              string                         `json:"logPath,omitempty"`
	StaleMarked          int                            `json:"staleMarked,omitempty"`
	ResumedFromRunID     string                         `json:"resumedFromRunId,omitempty"`
	SkippedVerifiedTasks int                            `json:"skippedVerifiedTasks,omitempty"`
	SkippedTaskKeys      []string                       `json:"skippedTaskKeys,omitempty"`
	CheckpointsSaved     int                            `json:"checkpointsSaved,omitempty"`
	Logs                 []string                       `json:"logs,omitempty"`
}

// stageRuntimeState holds the authoritative Go Scene and named slot bindings for a stage during execution.
type stageRuntimeState struct {
	scene        *scene.Scene
	slots        map[string]scene.GroupMember
	groupsByName map[string]scene.StringID
}

func newStageRuntimeState() *stageRuntimeState {
	s := scene.NewScene()
	s.SetCanvas(scene.CanvasConfig{Width: 1280, Height: 720, BgColor: "#070b14", Duration: 6})
	return &stageRuntimeState{
		scene:        s,
		slots:        make(map[string]scene.GroupMember),
		groupsByName: make(map[string]scene.StringID),
	}
}

// ExecuteWorkspace validates and executes a Stage 22 workspace deterministically in topological order.
func ExecuteWorkspace(ctx context.Context, ws *Workspace, opts ExecuteOptions) (*ExecuteResult, error) {
	if ws == nil {
		return nil, fmt.Errorf("workspace is nil")
	}
	unlock, err := LockCanonicalDirContext(ctx, ws.RootDir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return executeWorkspaceLocked(ctx, ws, opts)
}

func executeWorkspaceLocked(ctx context.Context, ws *Workspace, opts ExecuteOptions) (*ExecuteResult, error) {
	loaded, err := ws.LoadAndValidate()
	if err != nil {
		return nil, err
	}
	if !loaded.Validation.Valid {
		return nil, fmt.Errorf("workspace validation failed with %d error(s): %s", len(loaded.Validation.Errors), loaded.Validation.Errors[0].Error())
	}

	if loaded.Master.ApprovalRequired && !opts.Approved {
		return nil, fmt.Errorf("APPROVAL_REQUIRED: master script %q requires explicit user approval before execution", loaded.Master.Project.ID)
	}

	scope := strings.TrimSpace(opts.Scope)
	if scope == "" {
		scope = "full"
	}
	engVer := strings.TrimSpace(opts.EngineVersion)
	if engVer == "" {
		engVer = "1.3.0"
	}
	runID := strings.TrimSpace(opts.RunID)
	isResume := strings.TrimSpace(opts.ResumeRunID) != ""
	if isResume {
		runID = strings.TrimSpace(opts.ResumeRunID)
	}
	if runID == "" {
		runID = fmt.Sprintf("run-%d", time.Now().UTC().UnixNano())
	}

	// Determine target task set based on scope
	targetSet, setupOnlySet, err := selectScopeTasks(ws, loaded.Graph, scope)
	if err != nil {
		return nil, err
	}

	// Build capability map for allowlisted `when` condition evaluation
	caps := map[string]bool{"svg": true, "sva": true, "html": true, "dt_svg": true, "dtpack": true}
	if opts.Capabilities != nil {
		for k, v := range opts.Capabilities {
			caps[k] = v
		}
	} else {
		diagCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		diag := appruntime.DiscoverDependencies(diagCtx)
		cancel()
		caps["ffmpeg"] = diag.FFmpeg.Found
		caps["headless_browser"] = diag.Browser.Found
		caps["media"] = diag.MediaReady
	}

	runRec := enginewf.ExecutionRunRecord{
		RunID:              runID,
		ProjectID:          loaded.Master.Project.ID,
		MacroSchemaVersion: loaded.Master.SchemaVersion,
		MasterSHA256:       loaded.MasterSHA256,
		EngineVersion:      engVer,
		Scope:              scope,
		Status:             enginewf.StatusRunning,
		TotalTasks:         len(targetSet),
		StartedAt:          time.Now().UTC().Format(time.RFC3339),
	}

	// Stage 24: Load verified checkpoints when resuming an interrupted/paused/failed run.
	// Only tasks forming a contiguous verified prefix within each stage (where every preceding
	// task in that stage also has a verified completed checkpoint) are skipped, and the stage's
	// authoritative Go scene snapshot is restored from the last verified checkpoint in that prefix.
	verifiedSkipSet := make(map[string]TaskCheckpointRecord)
	stageStates := make(map[string]*stageRuntimeState)
	if isResume {
		if existingRun, gErr := ws.Store.GetRun(runID); gErr == nil && existingRun != nil {
			runRec = *existingRun
			runRec.Status = enginewf.StatusRunning
			runRec.TotalTasks = len(targetSet)
			runRec.ErrorSummary = ""
		}
		if err := ws.Store.UpdateRunStatus(runID, enginewf.StatusRunning, 0, 0, ""); err != nil {
			return nil, err
		}
		cps, cpErr := ws.Store.ListRunCheckpoints(runID)
		if cpErr != nil {
			return nil, cpErr
		}
		cpByTask := make(map[string]TaskCheckpointRecord, len(cps))
		for _, cp := range cps {
			cpByTask[cp.TaskKey] = cp
		}
		stagePrefixBroken := make(map[string]bool)
		stageLastCP := make(map[string]string)
		for _, taskKey := range loaded.Graph.Order {
			if !targetSet[taskKey] && !setupOnlySet[taskKey] {
				continue
			}
			gn := loaded.Graph.Nodes[taskKey]
			stageKey := gn.SubprojectID + "/" + gn.StageID
			if stagePrefixBroken[stageKey] {
				continue
			}
			if !targetSet[taskKey] {
				continue
			}
			cp, ok := cpByTask[taskKey]
			// C-SEC-04: Never skip a task on resume unless its scene checkpoint file was actually saved.
			if !ok || cp.Status != "completed" || strings.TrimSpace(cp.SceneCheckpointPath) == "" {
				stagePrefixBroken[stageKey] = true
				continue
			}
			verifiedSkipSet[taskKey] = cp
			stageLastCP[stageKey] = cp.SceneCheckpointPath
		}
		for stageKey, cpPath := range stageLastCP {
			if restored, rErr := LoadStageCheckpoint(ws, cpPath); rErr == nil && restored != nil {
				stageStates[stageKey] = restored
			} else {
				// Checkpoint scene file could not be loaded: do not skip any task in this stage
				for tk, cp := range verifiedSkipSet {
					if cp.StageKey == stageKey {
						delete(verifiedSkipSet, tk)
					}
				}
			}
		}
	} else {
		if err := ws.Store.CreateRun(runRec); err != nil {
			return nil, err
		}
	}

	getStageState := func(subID, stgID string) *stageRuntimeState {
		key := subID + "/" + stgID
		st, ok := stageStates[key]
		if !ok {
			st = newStageRuntimeState()
			stageStates[key] = st
		}
		return st
	}

	maxRetries := opts.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	} else if maxRetries > 5 {
		maxRetries = 5
	}
	retryBackoffMs := opts.RetryBackoffMs
	if retryBackoffMs < 0 {
		retryBackoffMs = 0
	} else if retryBackoffMs > 2000 {
		retryBackoffMs = 2000
	}
	taskDelayMs := opts.TaskDelayMs
	if taskDelayMs < 0 {
		taskDelayMs = 0
	} else if taskDelayMs > 2000 {
		taskDelayMs = 2000
	}

	res := &ExecuteResult{Run: runRec}
	if isResume {
		res.ResumedFromRunID = runID
	}
	completedCount := 0
	failedCount := 0
	executedNow := 0
	skippedByDep := make(map[string]bool)
	staleDownstream := make(map[string]bool)

	for idx, taskKey := range loaded.Graph.Order {
		isTarget := targetSet[taskKey]
		isSetup := setupOnlySet[taskKey]
		if !isTarget && !isSetup {
			continue
		}
		if err := opts.Controller.waitOrCancel(ctx); err != nil {
			_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusCancelled, completedCount, failedCount, "execution cancelled")
			res.Run.Status = enginewf.StatusCancelled
			res.Run.CompletedTasks = completedCount
			res.Run.FailedTasks = failedCount
			res.Logs = append(res.Logs, fmt.Sprintf("[CANCELLED] run %s cancelled before task %s", runID, taskKey))
			return res, err
		}

		gn := loaded.Graph.Nodes[taskKey]
		stageKey := gn.SubprojectID + "/" + gn.StageID
		if skippedByDep[taskKey] {
			continue
		}

		// Stage 24: Skip tasks already verified in a durable checkpoint during resume.
		if isTarget && isResume {
			if cp, ok := verifiedSkipSet[taskKey]; ok {
				completedCount++
				res.SkippedVerifiedTasks++
				res.SkippedTaskKeys = append(res.SkippedTaskKeys, taskKey)
				res.Logs = append(res.Logs, fmt.Sprintf("[RESUME-SKIP] %s v%d verified checkpoint (sha256=%s)", taskKey, cp.Version, cp.ArtifactSHA256))
				continue
			}
		}

		// Merge optional single-run ParamOverrides onto target task
		params := make(map[string]any, len(gn.ResolvedParams)+len(opts.ParamOverrides))
		for k, v := range gn.ResolvedParams {
			params[k] = v
		}
		if isTarget && len(opts.ParamOverrides) > 0 {
			mergeParamMaps(params, opts.ParamOverrides)
			assetMap := make(map[string]enginewf.AssetRef, len(loaded.Master.Assets))
			for _, a := range loaded.Master.Assets {
				assetMap[a.ID] = a
			}
			if vErrs := enginewf.ValidateSkillParams(gn.Task.Skill, params, assetMap, ws.extraComponentSkillsMap()); len(vErrs) > 0 {
				msg := fmt.Sprintf("INVALID_PARAM_OVERRIDE: task %s override failed schema validation: %s", taskKey, vErrs[0].Message)
				res.Run.Status = enginewf.StatusFailed
				failedCount++
				res.Logs = append(res.Logs, "[ERROR] "+msg)
				_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusFailed, completedCount, failedCount, msg)
				return res, fmt.Errorf("%s", msg)
			}
		}

		// Evaluate allowlisted declarative stage `when` and task `when` conditions BEFORE approval checks
		// so conditionally skipped tasks do not fail with APPROVAL_REQUIRED (DBWF-014).
		stageCondFalse := gn.StageWhen != nil && !evaluateCondition(*gn.StageWhen, gn.ResolvedTheme, params, caps)
		taskCondFalse := gn.Task.When != nil && !evaluateCondition(*gn.Task.When, gn.ResolvedTheme, params, caps)
		if stageCondFalse || taskCondFalse {
			if isTarget {
				rec, _ := ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
					RunID:              runID,
					ProjectID:          loaded.Master.Project.ID,
					SubprojectID:       gn.SubprojectID,
					StageID:            gn.StageID,
					TaskID:             gn.TaskID,
					TaskKey:            gn.Key,
					MacroSchemaVersion: loaded.Master.SchemaVersion,
					Skill:              gn.Task.Skill,
					ScriptVersion:      loaded.Master.Project.Version,
					ScriptSHA256:       loaded.MasterSHA256,
					ResolvedParams:     params,
					ThemeVersion:       gn.ResolvedTheme.Version,
					EngineVersion:      engVer,
					Status:             enginewf.StatusSkipped,
					CompletedAt:        time.Now().UTC().Format(time.RFC3339),
				}, false)
				res.TaskResults = append(res.TaskResults, rec)
				res.Logs = append(res.Logs, fmt.Sprintf("[SKIP] %s (condition false)", taskKey))
			}
			continue
		}

		// Enforce stage-level and task-level approval requirements on active targeted tasks
		taskApprovalReq := gn.Task.ApprovalRequired != nil && *gn.Task.ApprovalRequired
		if isTarget && !opts.Approved && (gn.StageApprovalRequired || taskApprovalReq) {
			msg := fmt.Sprintf("APPROVAL_REQUIRED: task %q requires explicit user approval before execution", taskKey)
			res.Run.Status = enginewf.StatusFailed
			failedCount++
			res.Logs = append(res.Logs, "[ERROR] "+msg)
			_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusFailed, completedCount, failedCount, msg)
			return res, fmt.Errorf("%s", msg)
		}

		st := getStageState(gn.SubprojectID, gn.StageID)
		taskStartTime := time.Now()
		startedAt := taskStartTime.UTC().Format(time.RFC3339)

		// Determine next version number for artifact path if this is a target task
		nextVer := 1
		if isTarget {
			if activeRec, aErr := ws.Store.GetActiveTaskExecution(loaded.Master.Project.ID, gn.Key); aErr == nil && activeRec != nil && activeRec.Approved && !opts.SupersedeApproved {
				err := fmt.Errorf("active version of task %q is approved; explicit supersede authorisation is required before replacing active version", gn.Key)
				failedCount++
				_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusFailed, completedCount, failedCount, err.Error())
				res.Run.Status = enginewf.StatusFailed
				res.Run.FailedTasks = failedCount
				res.Run.ErrorSummary = err.Error()
				return res, err
			}
			if hist, hErr := ws.Store.GetTaskHistory(loaded.Master.Project.ID, gn.Key); hErr == nil && len(hist) > 0 {
				nextVer = hist[0].Version + 1
			}
		}

		// Collect input artifact hashes from upstream dependencies
		inputHashes := make(map[string]string)
		for _, depKey := range gn.DependsOn {
			if activeDep, _ := ws.Store.GetActiveTaskExecution(loaded.Master.Project.ID, depKey); activeDep != nil && len(activeDep.Outputs) > 0 {
				inputHashes[depKey] = activeDep.Outputs[0].SHA256
			}
		}

		// Stage 24: Execute with optional retry loop and durable pre-execution checkpoint
		var execOut skillExecOutput
		var execErr error
		var valOutcomes []enginewf.TaskValidationOutcome
		attempts := 1
		if isTarget {
			attempts = 1 + maxRetries
		}
		// C-SEC-03 / C-04: Snapshot stage runtime state before EVERY target task execution
		// (regardless of maxRetries) so failed attempts—including final failures under continue/skip_dependents—
		// never leak partial scene/slot/group mutations or unvalidated artifacts.
		var preTaskSnap scene.Snapshot
		var preTaskSlots map[string]scene.GroupMember
		var preTaskGroups map[string]scene.StringID
		if isTarget {
			preTaskSnap = st.scene.GetSnapshot()
			preTaskSlots = make(map[string]scene.GroupMember, len(st.slots))
			for k, v := range st.slots {
				preTaskSlots[k] = v
			}
			preTaskGroups = make(map[string]scene.StringID, len(st.groupsByName))
			for k, v := range st.groupsByName {
				preTaskGroups[k] = v
			}
		}
		restorePreTaskState := func() {
			st.scene.SetFromSnapshot(preTaskSnap)
			st.slots = make(map[string]scene.GroupMember, len(preTaskSlots))
			for k, v := range preTaskSlots {
				st.slots[k] = v
			}
			st.groupsByName = make(map[string]scene.StringID, len(preTaskGroups))
			for k, v := range preTaskGroups {
				st.groupsByName[k] = v
			}
		}
		lastAttempt := 1
	retryLoop:
		for attempt := 1; attempt <= attempts; attempt++ {
			if attempt > 1 {
				restorePreTaskState()
			}
			lastAttempt = attempt
			if isTarget {
				_ = ws.Store.UpsertCheckpoint(TaskCheckpointRecord{
					RunID:     runID,
					ProjectID: loaded.Master.Project.ID,
					TaskKey:   gn.Key,
					StageKey:  stageKey,
					Status:    "running",
					Attempt:   attempt,
					Version:   nextVer,
				})
			}
			if taskDelayMs > 0 && isTarget {
				select {
				case <-ctx.Done():
					execErr = ctx.Err()
				case <-time.After(time.Duration(taskDelayMs) * time.Millisecond):
				}
			}
			if execErr == nil {
				execOut, execErr = executeSkill(ctx, ws, loaded, st, gn, params, nextVer, isTarget, opts.LibraryRoot)
			}
			if !isTarget {
				break
			}
			if execErr == nil {
				valOutcomes, execErr = runPostTaskValidations(gn.Task.Validations, st.scene, execOut.primaryBytes, execOut.artifacts)
			}
			if execErr == nil {
				break
			}
			// Always clean uncommitted partial outputs on failure (retries AND final failure, C-SEC-03)
			partialVerDir := filepath.Join(ws.RootDir, "outputs", gn.SubprojectID, gn.StageID, gn.TaskID, fmt.Sprintf("v%d", nextVer))
			_ = os.RemoveAll(partialVerDir)
			if attempt < attempts {
				res.Logs = append(res.Logs, fmt.Sprintf("[RETRY] %s attempt %d/%d failed: %s", gn.Key, attempt, attempts, execErr.Error()))
				if ctx.Err() != nil {
					execErr = ctx.Err()
					break retryLoop
				}
				if retryBackoffMs > 0 {
					select {
					case <-ctx.Done():
						execErr = ctx.Err()
						break retryLoop
					case <-time.After(time.Duration(retryBackoffMs) * time.Millisecond):
					}
				}
				execErr = nil
			}
		}
		// C-SEC-03: On final task failure, restore stage scene/slots/groups cleanly and clear failed artifacts
		// so downstream continue/skip_dependents tasks never observe dirty partial state.
		if isTarget && execErr != nil {
			restorePreTaskState()
			execOut.artifacts = nil
		}

		// If setup-only replay for an upstream task inside the same stage, don't write new DB version records
		if !isTarget {
			if execErr != nil {
				return res, fmt.Errorf("stage setup replay failed at %s: %w", gn.Key, execErr)
			}
			continue
		}

		durationMs := time.Since(taskStartTime).Milliseconds()
		if durationMs <= 0 {
			durationMs = 1
		}

		// Record exact asset versions used
		assetVers := make(map[string]string)
		for _, aid := range gn.Task.AssetRefs {
			if h, ok := loaded.AssetHashes[aid]; ok {
				ver := "1.0.0"
				for _, a := range loaded.Master.Assets {
					if a.ID == aid && a.Version != "" {
						ver = a.Version
					}
				}
				assetVers[aid] = ver + "@" + h
			}
		}

		skillVer := "1.0.0"
		if sk, ok := enginewf.GetSkill(gn.Task.Skill); ok {
			skillVer = sk.Version
		} else if strings.HasPrefix(gn.Task.Skill, "component.use:") {
			cName := strings.TrimPrefix(gn.Task.Skill, "component.use:")
			if def, ok := ws.LoadComponent(cName, ""); ok {
				skillVer = def.Version
			}
		}

		status := enginewf.StatusCompleted
		errDetails := ""
		if execErr != nil {
			status = enginewf.StatusFailed
			errDetails = execErr.Error()
		}

		rec, recErr := ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
			RunID:               runID,
			ProjectID:           loaded.Master.Project.ID,
			SubprojectID:        gn.SubprojectID,
			StageID:             gn.StageID,
			TaskID:              gn.TaskID,
			TaskKey:             gn.Key,
			Version:             nextVer,
			MacroSchemaVersion:  loaded.Master.SchemaVersion,
			Skill:               gn.Task.Skill,
			SkillVersion:        skillVer,
			ScriptVersion:       loaded.Master.Project.Version,
			ScriptSHA256:        loaded.MasterSHA256,
			ResolvedParams:      params,
			ThemeVersion:        gn.ResolvedTheme.Version,
			AssetVersions:       assetVers,
			InputArtifactHashes: inputHashes,
			EngineVersion:       engVer,
			StartedAt:           startedAt,
			CompletedAt:         time.Now().UTC().Format(time.RFC3339),
			Status:              status,
			Outputs:             execOut.artifacts,
			ValidationOutcomes:  valOutcomes,
			ErrorDetails:        errDetails,
			Approved:            opts.Approved && status == enginewf.StatusCompleted,
		}, status == enginewf.StatusCompleted, opts.SupersedeApproved)

		if recErr != nil {
			failedCount++
			_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusFailed, completedCount, failedCount, recErr.Error())
			res.Run.Status = enginewf.StatusFailed
			return res, recErr
		}
		res.TaskResults = append(res.TaskResults, rec)
		executedNow++

		if status == enginewf.StatusCompleted {
			completedCount++
			artPath := ""
			artSHA := ""
			if len(execOut.artifacts) > 0 {
				artPath = execOut.artifacts[0].Path
				artSHA = execOut.artifacts[0].SHA256
			}
			sceneCPPath, cpSaveErr := SaveStageCheckpoint(ws, runID, stageKey, gn.Key, st)
			cpStatus := "completed"
			cpErrDetails := ""
			if cpSaveErr != nil {
				// C-SEC-04 / REV-E-02: Never record a task checkpoint as "completed" with an empty scene path;
				// mark it "needs_retry" so ResumeRun replays the task instead of restoring stale scene state.
				cpStatus = "needs_retry"
				cpErrDetails = "checkpoint save failed: " + cpSaveErr.Error()
				sceneCPPath = ""
				res.Logs = append(res.Logs, fmt.Sprintf("[WARN] %s checkpoint save failed (marked needs_retry): %v", gn.Key, cpSaveErr))
			}
			if cpDBErr := ws.Store.UpsertCheckpoint(TaskCheckpointRecord{
				RunID:               runID,
				ProjectID:           loaded.Master.Project.ID,
				TaskKey:             gn.Key,
				StageKey:            stageKey,
				Status:              cpStatus,
				Attempt:             lastAttempt,
				Version:             rec.Version,
				ArtifactPath:        artPath,
				ArtifactSHA256:      artSHA,
				SceneCheckpointPath: sceneCPPath,
				ErrorDetails:        cpErrDetails,
				DurationMs:          durationMs,
			}); cpDBErr != nil {
				res.Logs = append(res.Logs, fmt.Sprintf("[WARN] %s checkpoint DB upsert failed: %v", gn.Key, cpDBErr))
			} else if cpSaveErr == nil {
				res.CheckpointsSaved++
			}
			_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusRunning, completedCount, failedCount, "")
			res.Logs = append(res.Logs, fmt.Sprintf("[PASS] %s v%d (%s)", gn.Key, rec.Version, gn.Task.Skill))
			// For selective reruns (scope != "full"), collect downstream dependents outside targetSet to mark stale!
			if scope != "full" {
				for _, ds := range loaded.Graph.DownstreamTasks(gn.Key) {
					if !targetSet[ds] {
						staleDownstream[ds] = true
					}
				}
			}

			// Stage 24: Optional deterministic interruption hook for crash/pause recovery testing
			if opts.InterruptAfterTasks > 0 && executedNow >= opts.InterruptAfterTasks {
				hasRemainingTargets := false
				for _, remKey := range loaded.Graph.Order[idx+1:] {
					if targetSet[remKey] {
						hasRemainingTargets = true
						break
					}
				}
				if hasRemainingTargets {
					_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusPaused, completedCount, failedCount, fmt.Sprintf("interrupted after %d executed tasks; resumable", executedNow))
					res.Run.Status = enginewf.StatusPaused
					res.Run.CompletedTasks = completedCount
					res.Run.FailedTasks = failedCount
					res.Run.ErrorSummary = fmt.Sprintf("interrupted after %d executed tasks; resumable", executedNow)
					res.Logs = append(res.Logs, fmt.Sprintf("[INTERRUPTED] run %s paused cleanly after %d tasks (checkpointsSaved=%d)", runID, executedNow, res.CheckpointsSaved))
					return res, nil
				}
			}
		} else {
			failedCount++
			_ = ws.Store.UpsertCheckpoint(TaskCheckpointRecord{
				RunID:        runID,
				ProjectID:    loaded.Master.Project.ID,
				TaskKey:      gn.Key,
				StageKey:     stageKey,
				Status:       "failed",
				Attempt:      lastAttempt,
				Version:      nextVer,
				DurationMs:   durationMs,
				ErrorDetails: errDetails,
			})
			res.Logs = append(res.Logs, fmt.Sprintf("[FAIL] %s: %s", gn.Key, errDetails))
			switch gn.FailurePolicy {
			case enginewf.FailurePolicyContinue:
				continue
			case enginewf.FailurePolicySkipDependents:
				for _, ds := range loaded.Graph.DownstreamTasks(gn.Key) {
					skippedByDep[ds] = true
				}
			default: // FailurePolicyStop
				_ = ws.Store.UpdateRunStatus(runID, enginewf.StatusFailed, completedCount, failedCount, errDetails)
				res.Run.Status = enginewf.StatusFailed
				res.Run.CompletedTasks = completedCount
				res.Run.FailedTasks = failedCount
				res.Run.ErrorSummary = errDetails
				if lp, lerr := ws.WriteRunLog(runID, res.Logs); lerr == nil {
					res.LogPath = lp
				}
				return res, fmt.Errorf("task %s failed: %s", gn.Key, errDetails)
			}
		}
	}

	// Mark affected downstream tasks stale without overwriting their approved outputs
	if len(staleDownstream) > 0 {
		keys := make([]string, 0, len(staleDownstream))
		for k := range staleDownstream {
			keys = append(keys, k)
		}
		marked, _ := ws.Store.MarkDownstreamStale(loaded.Master.Project.ID, keys, fmt.Sprintf("upstream scope %q updated in run %s", scope, runID))
		res.StaleMarked = marked
	}

	finalStatus := enginewf.StatusCompleted
	errSummary := ""
	if failedCount > 0 {
		finalStatus = enginewf.StatusFailed
		errSummary = fmt.Sprintf("%d task(s) failed", failedCount)
	}
	_ = ws.Store.UpdateRunStatus(runID, finalStatus, completedCount, failedCount, errSummary)
	res.Run.Status = finalStatus
	res.Run.CompletedTasks = completedCount
	res.Run.FailedTasks = failedCount
	res.Run.ErrorSummary = errSummary
	res.Run.CompletedAt = time.Now().UTC().Format(time.RFC3339)

	if mfPath, mfErr := ws.WriteOutputManifest(loaded.Master.Project.ID); mfErr == nil {
		res.ManifestPath = mfPath
	}
	if lp, lerr := ws.WriteRunLog(runID, res.Logs); lerr == nil {
		res.LogPath = lp
	}
	return res, nil
}

func selectScopeTasks(ws *Workspace, g *enginewf.ExecutionGraph, scope string) (targets map[string]bool, setupOnly map[string]bool, err error) {
	targets = make(map[string]bool)
	setupOnly = make(map[string]bool)

	switch {
	case scope == "full":
		for _, k := range g.Order {
			targets[k] = true
		}
	case strings.HasPrefix(scope, "subproject:"):
		subID := strings.TrimPrefix(scope, "subproject:")
		for _, k := range g.Order {
			if g.Nodes[k].SubprojectID == subID {
				targets[k] = true
			}
		}
	case strings.HasPrefix(scope, "stage:"):
		stgPrefix := strings.TrimPrefix(scope, "stage:") + "/"
		for _, k := range g.Order {
			if strings.HasPrefix(k, stgPrefix) {
				targets[k] = true
			}
		}
	case strings.HasPrefix(scope, "task:"):
		tKey := strings.TrimPrefix(scope, "task:")
		gn, ok := g.Nodes[tKey]
		if !ok {
			return nil, nil, fmt.Errorf("scope task %q not found in execution graph", tKey)
		}
		targets[tKey] = true
		// Replay upstream intra-stage tasks in-memory so the stage's Scene has required nodes/slots
		// without creating new DB versions or rewriting outputs for those upstream tasks!
		for _, k := range g.Order {
			n := g.Nodes[k]
			if n.SubprojectID == gn.SubprojectID && n.StageID == gn.StageID && n.DeclIndex < gn.DeclIndex {
				setupOnly[k] = true
			}
		}
	case strings.HasPrefix(scope, "component:"):
		compName := strings.TrimPrefix(scope, "component:")
		affectedComps := map[string]bool{compName: true}
		// Include any parent components that transitively nest compName (Stage 23 cascading rerun)
		if ws != nil {
			comps := ws.ListWorkspaceComponents()
			changed := true
			for changed {
				changed = false
				for _, c := range comps {
					if affectedComps[c.QualifiedName] {
						continue
					}
					for _, child := range c.ChildComponents {
						if affectedComps[child.ComponentRef] {
							affectedComps[c.QualifiedName] = true
							changed = true
							break
						}
					}
				}
			}
		}
		for _, k := range g.Order {
			n := g.Nodes[k]
			usesComp := false
			if strings.HasPrefix(n.Task.Skill, "component.use:") {
				used := strings.TrimPrefix(n.Task.Skill, "component.use:")
				usesComp = affectedComps[used]
			} else if n.Task.Skill == "component.instantiate" {
				if c, _ := n.ResolvedParams["component"].(string); affectedComps[c] {
					usesComp = true
				}
			}
			if usesComp {
				targets[k] = true
				for _, k2 := range g.Order {
					n2 := g.Nodes[k2]
					if n2.SubprojectID == n.SubprojectID && n2.StageID == n.StageID && n2.DeclIndex < n.DeclIndex && !targets[k2] {
						setupOnly[k2] = true
					}
				}
				// Also include intra-stage downstream tasks within the same scene (stopping at any
				// canvas.configure scene-reset boundary) so a single component:<name> rerun refreshes
				// component.resize -> component.set_anim_state -> export.* automatically without
				// touching unrelated widgets in the same stage (DEF-S23-003).
				downstream := make(map[string]bool)
				for _, dsKey := range g.DownstreamTasks(k) {
					downstream[dsKey] = true
				}
				for _, k2 := range g.Order {
					n2 := g.Nodes[k2]
					if n2.SubprojectID != n.SubprojectID || n2.StageID != n.StageID || n2.DeclIndex <= n.DeclIndex {
						continue
					}
					if n2.Task.Skill == "canvas.configure" {
						break
					}
					if downstream[k2] {
						targets[k2] = true
					}
				}
			}
		}
	default:
		return nil, nil, fmt.Errorf("unsupported execution scope %q", scope)
	}

	if len(targets) == 0 {
		return nil, nil, fmt.Errorf("scope %q matched zero tasks", scope)
	}
	return targets, setupOnly, nil
}

type skillExecOutput struct {
	artifacts    []enginewf.ArtifactRecord
	primaryBytes []byte
}

func executeSkill(ctx context.Context, ws *Workspace, loaded *LoadedWorkspace, st *stageRuntimeState, gn *enginewf.GraphNode, p map[string]any, version int, writeOutputs bool, libraryRoot string) (skillExecOutput, error) {
	var out skillExecOutput
	s := st.scene
	skill := strings.TrimSpace(gn.Task.Skill)

	// Handle dynamic project-scoped component skill: component.use:<qualifiedName>
	if strings.HasPrefix(skill, "component.use:") {
		compName := strings.TrimPrefix(skill, "component.use:")
		return executeComponentInstantiate(ws, st, gn, compName, p, version, writeOutputs)
	}

	switch skill {
	case "canvas.configure":
		// Starting a fresh canvas.configure resets the stage scene so independent widget tasks stay cleanly isolated
		st.scene = scene.NewScene()
		st.slots = make(map[string]scene.GroupMember)
		st.groupsByName = make(map[string]scene.StringID)
		s = st.scene
		s.SetCanvas(scene.CanvasConfig{
			Width:         pFloat(p, "width", 1280),
			Height:        pFloat(p, "height", 720),
			BgColor:       pStr(p, "bgColor", "#070b14"),
			BgTransparent: pBool(p, "bgTransparent", false),
			Duration:      pFloat(p, "duration", 6.0),
			PlaybackMode:  "loop",
		})

	case "node.create":
		fill := pStr(p, "fill", "#0f172a")
		stroke := pStr(p, "stroke", "#38bdf8")
		anim := pStr(p, "animation", "none")
		txt := pStr(p, "text", "")
		n := s.CreateNode(scene.Node{
			Name:        pStr(p, "name", gn.TaskID),
			Shape:       pStr(p, "shape", "rounded"),
			Text:        txt,
			Label:       txt,
			X:           pFloat(p, "x", 50),
			Y:           pFloat(p, "y", 50),
			Width:       pFloat(p, "width", 170),
			Height:      pFloat(p, "height", 76),
			Fill:        fill,
			FillColor:   fill,
			Stroke:      stroke,
			StrokeColor: stroke,
			TextColor:   pStr(p, "textColor", "#f8fafc"),
			Anim:        anim,
			Animation:   anim,
			AnimDur:     pFloat(p, "animDur", 2.4),
			Opacity:     pFloat(p, "opacity", 1.0),
			Rotation:    pFloat(p, "rotation", 0),
		}, nil, false)
		st.slots[pStr(p, "name", gn.TaskID)] = scene.GroupMember{Type: scene.SelectionNode, ID: n.ID}

	case "node.update":
		target := pStr(p, "target", "")
		var nodeID scene.StringID
		if m, ok := st.slots[target]; ok && m.Type == scene.SelectionNode {
			nodeID = m.ID
		} else {
			nodeID = scene.StringID(target)
		}
		existing := s.GetNode(nodeID)
		if existing == nil {
			return out, fmt.Errorf("node.update target %q not found", target)
		}
		u := *existing
		if v, ok := p["text"].(string); ok {
			u.Text, u.Label = v, v
		}
		if v, ok := asFloat(p["x"]); ok {
			u.X = v
		}
		if v, ok := asFloat(p["y"]); ok {
			u.Y = v
		}
		if v, ok := asFloat(p["width"]); ok {
			u.Width = v
		}
		if v, ok := asFloat(p["height"]); ok {
			u.Height = v
		}
		if v, ok := p["fill"].(string); ok {
			u.Fill, u.FillColor = v, v
		}
		if v, ok := p["stroke"].(string); ok {
			u.Stroke, u.StrokeColor = v, v
		}
		if v, ok := p["animation"].(string); ok {
			u.Animation, u.Anim = v, v
		}
		s.UpdateNode(u)

	case "primitive.create":
		spec := geometry.PrimitiveSpec{
			Kind:              pStr(p, "kind", "regular-polygon"),
			Sides:             int(pFloat(p, "sides", 6)),
			InnerRatio:        pFloat(p, "innerRatio", 0.5),
			CornerRadius:      pFloat(p, "cornerRadius", 0),
			RX:                pFloat(p, "cornerRadius", 0),
			ChamferTL:         pFloat(p, "chamferTL", 0),
			ChamferTR:         pFloat(p, "chamferTR", 0),
			ChamferBR:         pFloat(p, "chamferBR", 0),
			ChamferBL:         pFloat(p, "chamferBL", 0),
			NotchDepth:        pFloat(p, "notchDepth", 0),
			NotchWidth:        pFloat(p, "notchWidth", 0),
			StartAngleDeg:     pFloat(p, "startAngleDeg", -90),
			EndAngleDeg:       pFloat(p, "endAngleDeg", 180),
			PathD:             pStr(p, "pathD", ""),
			ProjectionKind:    pStr(p, "projectionKind", "dodecahedron-2d"),
		}
		if rawPts, ok := p["points"].([]any); ok {
			for _, item := range rawPts {
				if mp, ok := item.(map[string]any); ok {
					spec.Points = append(spec.Points, geometry.Point{X: pFloat(mp, "x", 0), Y: pFloat(mp, "y", 0)})
				}
			}
		}
		if rawAnchors, ok := p["anchors"].([]any); ok {
			if b, err := json.Marshal(rawAnchors); err == nil {
				_ = json.Unmarshal(b, &spec.Anchors)
			}
		}
		if v, ok := p["closed"].(bool); ok {
			spec.Closed = v
		}
		if err := geometry.ValidatePrimitiveSpec(spec); err != nil {
			return out, err
		}
		fill := pStr(p, "fill", "#0f172a")
		stroke := pStr(p, "stroke", "#38bdf8")
		anim := pStr(p, "animation", "none")
		txt := pStr(p, "text", "")
		n := s.CreateNode(scene.Node{
			Name:        pStr(p, "name", gn.TaskID),
			Shape:       "primitive:" + spec.Kind,
			Text:        txt,
			Label:       txt,
			X:           pFloat(p, "x", 50),
			Y:           pFloat(p, "y", 50),
			Width:       pFloat(p, "width", 180),
			Height:      pFloat(p, "height", 120),
			Rotation:    pFloat(p, "rotation", 0),
			Fill:        fill,
			FillColor:   fill,
			FillOpacity: pFloat(p, "fillOpacity", 0.95),
			Stroke:      stroke,
			StrokeColor: stroke,
			StrokeWidth: pFloat(p, "strokeWidth", 2),
			TextColor:   pStr(p, "textColor", "#f8fafc"),
			Opacity:     pFloat(p, "opacity", 1.0),
			Anim:        anim,
			Animation:   anim,
			Primitive:   &spec,
		}, nil, false)
		slotKey := pStr(p, "slot", pStr(p, "name", gn.TaskID))
		st.slots[slotKey] = scene.GroupMember{Type: scene.SelectionNode, ID: n.ID}

	case "primitive.boolean":
		op := pStr(p, "op", "union")
		aKey, bKey := pStr(p, "targetA", ""), pStr(p, "targetB", "")
		mA, okA := st.slots[aKey]
		mB, okB := st.slots[bKey]
		if !okA || !okB {
			return out, fmt.Errorf("primitive.boolean targets (%q, %q) not found in stage slots", aKey, bKey)
		}
		resNode, err := s.ComposeNodesBoolean(op, mA.ID, mB.ID, pStr(p, "name", gn.TaskID))
		if err != nil {
			return out, err
		}
		if pBool(p, "removeInputs", false) {
			_ = s.RemoveNode(mA.ID)
			_ = s.RemoveNode(mB.ID)
		}
		slotKey := pStr(p, "slot", pStr(p, "name", gn.TaskID))
		st.slots[slotKey] = scene.GroupMember{Type: scene.SelectionNode, ID: resNode.ID}

	case "asset.place_svg":
		aid := pStr(p, "assetId", "")
		var relPath string
		for _, a := range loaded.Master.Assets {
			if a.ID == aid {
				relPath = a.Path
				break
			}
		}
		if relPath == "" {
			return out, fmt.Errorf("asset.place_svg: asset %q not declared", aid)
		}
		fullAsset := filepath.Join(ws.RootDir, "assets", filepath.FromSlash(relPath))
		rawSVG, err := ReadRegularFileSafe(filepath.Join(ws.RootDir, "assets"), fullAsset)
		if err != nil {
			return out, fmt.Errorf("reading asset %q: %w", aid, err)
		}
		if _, _, err := scene.SanitizeInlineSVGFragment(rawSVG, aid); err != nil {
			return out, fmt.Errorf("sanitizing SVG asset %q: %w", aid, err)
		}
		im, err := s.CreateImage(scene.Image{
			Name:     pStr(p, "name", aid),
			AssetRef: "assets/" + relPath,
			Mime:     "image/svg+xml",
			X:        pFloat(p, "x", 50),
			Y:        pFloat(p, "y", 50),
			Width:    pFloat(p, "width", 64),
			Height:   pFloat(p, "height", 64),
			Opacity:  pFloat(p, "opacity", 1.0),
			Metadata: map[string]any{"inlineSvg": string(rawSVG), "assetId": aid},
		})
		if err != nil {
			return out, fmt.Errorf("asset.place_svg %q: %w", aid, err)
		}
		st.slots[pStr(p, "name", aid)] = scene.GroupMember{Type: scene.SelectionImage, ID: im.ID}

	case "flow.create":
		startX, startY := pFloat(p, "startX", 15), pFloat(p, "startY", 50)
		endX, endY := pFloat(p, "endX", 85), pFloat(p, "endY", 50)
		var fromNodeID, toNodeID scene.StringID
		resolveNodeRef := func(ref string) (*scene.Node, bool) {
			ref = strings.TrimSpace(ref)
			if ref == "" {
				return nil, false
			}
			if m, ok := st.slots[ref]; ok && m.Type == scene.SelectionNode {
				for _, n := range s.GetAllNodes() {
					if n.ID == m.ID {
						nc := n
						return &nc, true
					}
				}
			}
			for _, n := range s.GetAllNodes() {
				if string(n.ID) == ref || strings.EqualFold(n.Name, ref) || strings.EqualFold(n.Text, ref) {
					nc := n
					return &nc, true
				}
			}
			return nil, false
		}
		if fromRef := pStr(p, "from", ""); fromRef != "" {
			if n, ok := resolveNodeRef(fromRef); ok {
				fromNodeID = n.ID
				if _, hasSX := p["startX"]; !hasSX {
					startX = n.X
				}
				if _, hasSY := p["startY"]; !hasSY {
					startY = n.Y
				}
			} else {
				return out, fmt.Errorf("TARGET_NOT_FOUND: flow.create 'from' node %q not found", fromRef)
			}
		}
		if toRef := pStr(p, "to", ""); toRef != "" {
			if n, ok := resolveNodeRef(toRef); ok {
				toNodeID = n.ID
				if _, hasEX := p["endX"]; !hasEX {
					endX = n.X
				}
				if _, hasEY := p["endY"]; !hasEY {
					endY = n.Y
				}
			} else {
				return out, fmt.Errorf("TARGET_NOT_FOUND: flow.create 'to' node %q not found", toRef)
			}
		}
		f := s.CreateFlow(scene.Flow{
			Name:       pStr(p, "name", gn.TaskID),
			FromNodeID: fromNodeID,
			ToNodeID:   toNodeID,
			Color:      pStr(p, "color", "#38bdf8"),
			Speed:      pFloat(p, "speed", 2.0),
			LineWidth:  pFloat(p, "lineWidth", 3.0),
			Opacity:    1.0,
			ShowLine:   true,
			Nodes: []geometry.Point{
				{X: startX, Y: startY},
				{X: endX, Y: endY},
			},
		})
		st.slots[pStr(p, "name", gn.TaskID)] = scene.GroupMember{Type: scene.SelectionFlow, ID: f.ID}

	case "glow.create":
		g := s.CreateGlow(scene.Glow{
			Name:     pStr(p, "name", gn.TaskID),
			X:        pFloat(p, "x", 50),
			Y:        pFloat(p, "y", 50),
			Size:     pFloat(p, "radius", 48),
			Color:    pStr(p, "color", "#38bdf8"),
			Opacity:  pFloat(p, "intensity", 0.65),
			Duration: pFloat(p, "speed", 2.2),
		})
		slotKey := pStr(p, "slot", pStr(p, "name", gn.TaskID))
		st.slots[slotKey] = scene.GroupMember{Type: scene.SelectionGlow, ID: g.ID}

	case "ripple.create":
		r := s.CreateRipple(scene.Ripple{
			Name:     pStr(p, "name", gn.TaskID),
			X:        pFloat(p, "x", 50),
			Y:        pFloat(p, "y", 50),
			OuterR:   pFloat(p, "radius", 70),
			Duration: pFloat(p, "speed", 2.5),
			Opacity:  0.8,
		})
		st.slots[pStr(p, "name", gn.TaskID)] = scene.GroupMember{Type: scene.SelectionRipple, ID: r.ID}

	case "lite.create":
		cw, ch := s.Canvas().Width, s.Canvas().Height
		if cw <= 0 {
			cw = 1280
		}
		if ch <= 0 {
			ch = 720
		}
		xp := pFloat(p, "x", 50)
		yp := pFloat(p, "y", 50)
		val := pFloat(p, "value", 65)
		minV := pFloat(p, "minValue", 0)
		maxV := pFloat(p, "maxValue", 100)
		play := pBool(p, "play", true)
		variant := pStr(p, "variant", pStr(p, "gaugeStyle", pStr(p, "waveform", "")))
		leInput := scene.LiteEffect{
			Name:        pStr(p, "name", gn.TaskID),
			Kind:        pStr(p, "kind", "pulse"),
			Variant:     variant,
			Sides:       int(pFloat(p, "sides", 0)),
			X:           (xp / 100.0) * cw,
			Y:           (yp / 100.0) * ch,
			Width:       pFloat(p, "width", 160),
			Height:      pFloat(p, "height", 120),
			Radius:      pFloat(p, "radius", 0),
			StrokeWidth: pFloat(p, "strokeWidth", 3),
			Color:       pStr(p, "color", "#38bdf8"),
			FontSize:    pFloat(p, "fontSize", 15),
			Speed:       pFloat(p, "speed", 2.0),
			Period:      pFloat(p, "speed", 2.0),
			Opacity:     1.0,
			Play:        &play,
			Value:       &val,
			MinValue:    &minV,
			MaxValue:    &maxV,
			LabelText:   pStr(p, "text", ""),
			Unit:        pStr(p, "unit", ""),
		}
		if leInput.Kind == "text-lite" {
			zeroOp := 0.0
			leInput.BgOpacity = &zeroOp
			leInput.BgColor = ""
		}
		le := s.CreateLiteEffect(leInput)
		slotKey := pStr(p, "slot", pStr(p, "name", gn.TaskID))
		st.slots[slotKey] = scene.GroupMember{Type: scene.SelectionLite, ID: le.ID}

	case "assembly.create":
		asmName := pStr(p, "name", gn.TaskID)
		rawSlots, _ := p["slots"].([]any)
		slotMap := make(map[string]scene.GroupMember, len(rawSlots))
		for _, item := range rawSlots {
			sName, _ := item.(string)
			m, ok := st.slots[sName]
			if !ok {
				return out, fmt.Errorf("assembly.create %q references unknown slot %q", asmName, sName)
			}
			slotMap[sName] = m
		}
		var anchorsMap map[string]scene.AssemblyAnchor
		if rawAnchors, ok := p["anchors"].(map[string]any); ok && len(rawAnchors) > 0 {
			if b, err := json.Marshal(rawAnchors); err == nil {
				_ = json.Unmarshal(b, &anchorsMap)
			}
		}
		grp, err := s.CreateAssembly(asmName, slotMap, anchorsMap)
		if err != nil {
			return out, err
		}
		st.groupsByName[asmName] = grp.ID

	case "component.define":
		asmName := pStr(p, "assembly", "")
		gid, ok := st.groupsByName[asmName]
		if !ok {
			return out, fmt.Errorf("component.define: assembly %q not found in stage", asmName)
		}
		var paramDefs []scene.ComponentParamDef
		if rawParams, ok := p["parameters"].([]any); ok {
			b, err := json.Marshal(rawParams)
			if err != nil {
				return out, fmt.Errorf("INVALID_PARAM_DEF: marshaling parameters: %w", err)
			}
			dec := json.NewDecoder(strings.NewReader(string(b)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&paramDefs); err != nil {
				return out, fmt.Errorf("INVALID_PARAM_DEF: %w (expected ComponentParamDef keys: name, type, default, min, max, options, description, bindings:[{slot,property}])", err)
			}
		}
		def, err := s.DefineParametricComponent(gid, scene.ParametricComponentOpts{
			Namespace:           pStr(p, "namespace", "project"),
			Name:                pStr(p, "name", gn.TaskID),
			QualifiedName:       pStr(p, "qualifiedName", ""),
			Version:             pStr(p, "version", "1.0.0"),
			Description:         pStr(p, "description", ""),
			Category:            pStr(p, "category", "components"),
			BaseWidthPx:         pFloat(p, "baseWidthPx", 186),
			BaseHeightPx:        pFloat(p, "baseHeightPx", 186),
			ComponentParameters: paramDefs,
		})
		if err != nil {
			return out, err
		}
		if writeOutputs {
			compRelPath, err := ws.SaveComponent(def)
			if err != nil {
				return out, err
			}
			rawDef, _ := json.MarshalIndent(def, "", "  ")
			out.primaryBytes = rawDef
			out.artifacts = append(out.artifacts, enginewf.ArtifactRecord{
				Path:      compRelPath,
				SHA256:    enginewf.ContentSHA256(rawDef),
				SizeBytes: int64(len(rawDef)),
				MimeType:  "application/json",
			})
		}

	case "component.instantiate":
		compName := pStr(p, "component", "")
		return executeComponentInstantiate(ws, st, gn, compName, p, version, writeOutputs)

	case "camera.configure":
		cam := s.GetCamera()
		cam.Motion = pStr(p, "motion", "static")
		cam.StartX = pFloat(p, "startX", 50)
		cam.StartY = pFloat(p, "startY", 50)
		cam.EndX = pFloat(p, "endX", 50)
		cam.EndY = pFloat(p, "endY", 50)
		cam.StartZoom = pFloat(p, "startZoom", 1.0)
		cam.EndZoom = pFloat(p, "endZoom", 1.15)
		s.SetCamera(cam)

	case "optics.configure":
		opt := s.GetOptical()
		explicitType := pStr(p, "type", "")
		if explicitType != "" {
			opt.Type = explicitType
		}
		if mode := pStr(p, "mode", ""); mode != "" {
			opt.Mode = mode
		}
		if _, ok := p["focusDur"]; ok {
			opt.FocusDur = pFloat(p, "focusDur", opt.FocusDur)
		}
		if _, ok := p["vignette"]; ok {
			opt.VigIntensity = pFloat(p, "vignette", opt.VigIntensity)
			if explicitType == "" && (opt.Type == "" || opt.Type == "none") && opt.VigIntensity > 0 {
				opt.Type = "vignette"
			}
		}
		if _, ok := p["chromaticAberration"]; ok {
			opt.CAOffset = pFloat(p, "chromaticAberration", opt.CAOffset)
			if explicitType == "" && (opt.Type == "" || opt.Type == "none") && opt.CAOffset > 0 {
				opt.Type = "chromatic-aberration"
			}
		}
		if _, ok := p["bloom"]; ok {
			opt.BloomIntensity = pFloat(p, "bloom", opt.BloomIntensity)
			if explicitType == "" && (opt.Type == "" || opt.Type == "none") && opt.BloomIntensity > 0 {
				opt.Type = "bloom"
			}
		}
		if _, ok := p["startBlur"]; ok {
			opt.StartBlur = pFloat(p, "startBlur", opt.StartBlur)
			if explicitType == "" && (opt.Type == "" || opt.Type == "none") && opt.StartBlur > 0 {
				opt.Type = "focus-pull"
			}
		}
		if _, ok := p["endBlur"]; ok {
			opt.EndBlur = pFloat(p, "endBlur", opt.EndBlur)
			if explicitType == "" && (opt.Type == "" || opt.Type == "none") && opt.EndBlur > 0 {
				opt.Type = "focus-pull"
			}
		}
		s.UpdateOptical(opt)

	case "timeline.configure":
		cv := s.Canvas()
		cv.Duration = pFloat(p, "duration", 6.0)
		cv.PlaybackMode = pStr(p, "playbackMode", "loop")
		s.SetCanvas(cv)

	case "presentation.configure":
		pres := s.GetPresentation()
		pres.Enabled = pBool(p, "enabled", true)
		pres.Title = pStr(p, "title", "Presentation")
		pres.AutoPlay = pBool(p, "autoPlay", true)
		pres.LoopDeck = pBool(p, "loopDeck", false)
		pres.ShowCaptions = pBool(p, "showCaptions", true)
		pres.DefaultHoldDur = pFloat(p, "defaultHoldDur", 3.5)
		if _, err := s.UpdatePresentation(pres); err != nil {
			return out, fmt.Errorf("presentation.configure: %w", err)
		}

	case "presentation.slide.add":
		slide := scene.PresentationSlide{
			Title:          pStr(p, "title", "Slide"),
			Notes:          pStr(p, "notes", ""),
			TransitionType: pStr(p, "transitionType", "camera-fly"),
			TransitionDur:  pFloat(p, "transitionDur", 1.0),
			HoldDuration:   pFloat(p, "holdDur", 3.5),
		}
		if rawCam, ok := p["camera"].(map[string]any); ok && len(rawCam) > 0 {
			if b, err := json.Marshal(rawCam); err == nil {
				_ = json.Unmarshal(b, &slide.Camera)
			}
		}
		if _, err := s.AddPresentationSlide(slide); err != nil {
			return out, fmt.Errorf("presentation.slide.add: %w", err)
		}

	case "project.save_sva":
		snap := s.GetSnapshot()
		rawSnap, err := json.Marshal(snap)
		if err != nil {
			return out, err
		}
		proj, err := sva.BuildProjectFromStudioState(pStr(p, "projectName", gn.TaskID), "Stage 22 Macro Export", rawSnap)
		if err != nil {
			return out, err
		}
		if proj.Assets == nil {
			proj.Assets = make(map[string][]byte)
		}
		for _, im := range s.GetAllImages() {
			if im.AssetRef == "" {
				continue
			}
			if _, exists := proj.Assets[im.AssetRef]; exists {
				continue
			}
			if rawInline, ok := im.Metadata["inlineSvg"].(string); ok && len(rawInline) > 0 {
				proj.Assets[im.AssetRef] = []byte(rawInline)
			} else if strings.HasPrefix(im.AssetRef, "assets/") {
				rel := strings.TrimPrefix(im.AssetRef, "assets/")
				if b, rerr := ReadRegularFileSafe(filepath.Join(ws.RootDir, "assets"), filepath.Join(ws.RootDir, "assets", filepath.FromSlash(rel))); rerr == nil {
					proj.Assets[im.AssetRef] = b
				}
			}
		}
		svaBytes, err := sva.Encode(proj)
		if err != nil {
			return out, err
		}
		if _, err := sva.Decode(svaBytes); err != nil {
			return out, fmt.Errorf("SVA round-trip validation failed: %w", err)
		}
		out.primaryBytes = svaBytes
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, gn.TaskID+".sva")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, svaBytes, "application/vnd.sva+zip")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "export.svg", "export.dt_svg":
		dtSafe := skill == "export.dt_svg"
		svgStr, err := s.CompileSVG(scene.SVGCompileOptions{
			WidgetIsolated: pBool(p, "widgetIsolated", true),
			InstancePrefix: pStr(p, "instancePrefix", ""),
			DTSafeMode:     dtSafe,
			IncludeBgRect:  pBool(p, "includeBgRect", true),
		})
		if err != nil {
			return out, err
		}
		out.primaryBytes = []byte(svgStr)
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, gn.TaskID+".svg")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, out.primaryBytes, "image/svg+xml")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "export.html":
		svgStr, err := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, IncludeBgRect: true})
		if err != nil {
			return out, err
		}
		htmlDoc := fmt.Sprintf("<!DOCTYPE html><html lang=\"en\"><head><meta charset=\"UTF-8\"><title>%s</title><style>body{margin:0;background:#070b14;display:flex;align-items:center;justify-content:center;min-height:100vh;}</style></head><body>%s</body></html>\n", gn.TaskID, svgStr)
		out.primaryBytes = []byte(htmlDoc)
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, gn.TaskID+".html")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, out.primaryBytes, "text/html")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "export.widget_package":
		svgStr, err := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, IncludeBgRect: true})
		if err != nil {
			return out, err
		}
		zipBytes, err := scene.BuildWidgetPackageZip(s, pStr(p, "widgetName", gn.TaskID), svgStr, "// svg-widget runtime placeholder")
		if err != nil {
			return out, err
		}
		rep := scene.ValidateWidgetPackageDTCompatibility(zipBytes)
		if !rep.Compatible {
			return out, fmt.Errorf("widget package DT compatibility failed: %v", rep.Errors)
		}
		out.primaryBytes = zipBytes
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, gn.TaskID+"-package.zip")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, zipBytes, "application/zip")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "export.dtpack":
		svgStr, err := s.CompileSVG(scene.SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
		if err != nil {
			return out, err
		}
		packBytes, err := BuildDTPack(
			pStr(p, "sceneKey", gn.TaskID),
			pStr(p, "sceneTitle", gn.Task.Name),
			pStr(p, "svgFilename", gn.TaskID+".svg"),
			[]byte(svgStr),
		)
		if err != nil {
			return out, err
		}
		out.primaryBytes = packBytes
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, gn.TaskID+".dtpack")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, packBytes, "application/vnd.dt-pack+zip")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "slideshow.build":
		return executeSlideshowBuild(ctx, ws, gn, p, version, writeOutputs)

	case "applet.invoke":
		appletID := pStr(p, "applet", "")
		instName := pStr(p, "instance", gn.TaskID)
		mode := applets.InvokeMode(strings.ToLower(pStr(p, "mode", "upsert")))
		resizeCanvas := pBool(p, "resizeCanvas", false)
		dtSafe := pBool(p, "dtSafe", false)
		appletParams, _ := p["params"].(map[string]any)

		var mb *applets.RuntimeMetricBinding
		topic := pStr(p, "metricTopic", "")
		source := pStr(p, "metricSource", "")
		if topic != "" || source != "" {
			mb = &applets.RuntimeMetricBinding{
				Topic:  topic,
				Source: source,
			}
		}

		var res *applets.InvokeResult
		if err := s.RunAtomic(func() error {
			var invErr error
			res, invErr = applets.DefaultRegistry().Invoke(s, applets.InvokeRequest{
				AppletID:      appletID,
				Mode:          mode,
				InstanceName:  instName,
				Params:        appletParams,
				ResizeCanvas:  resizeCanvas,
				DTSafe:        dtSafe,
				CompileSVG:    true,
				MetricBinding: mb,
			})
			return invErr
		}); err != nil {
			return out, err
		}
		if res.InstanceName != "" && res.GroupID != "" {
			st.groupsByName[res.InstanceName] = res.GroupID
		}
		if grp, ok := s.GetGroup(res.GroupID); ok {
			for slotName, gm := range grp.Slots {
				st.slots[res.InstanceName+"."+slotName] = gm
			}
		}
		out.primaryBytes = []byte(res.SVG)
		if writeOutputs {
			relName := defaultStr(gn.Task.OutputPath, res.InstanceName+".svg")
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, relName, out.primaryBytes, "image/svg+xml")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "primitive.update":
		target := pStr(p, "target", "")
		nodeID := resolveNodeTarget(st, target)
		existing := s.GetNode(nodeID)
		if existing == nil {
			return out, fmt.Errorf("primitive.update target %q not found", target)
		}
		u := *existing
		if u.Primitive == nil {
			u.Primitive = &geometry.PrimitiveSpec{Kind: pStr(p, "kind", "regular-polygon")}
		}
		pr := *u.Primitive
		if v, ok := p["kind"].(string); ok && strings.TrimSpace(v) != "" {
			pr.Kind = strings.TrimSpace(v)
			u.Shape = "primitive:" + pr.Kind
		}
		if v, ok := asFloat(p["sides"]); ok {
			pr.Sides = int(math.Round(v))
		}
		if v, ok := asFloat(p["innerRatio"]); ok {
			pr.InnerRatio = v
		}
		if v, ok := asFloat(p["cornerRadius"]); ok {
			pr.CornerRadius, pr.RX = v, v
		}
		if v, ok := asFloat(p["chamferTL"]); ok {
			pr.ChamferTL = v
		}
		if v, ok := asFloat(p["chamferTR"]); ok {
			pr.ChamferTR = v
		}
		if v, ok := asFloat(p["chamferBR"]); ok {
			pr.ChamferBR = v
		}
		if v, ok := asFloat(p["chamferBL"]); ok {
			pr.ChamferBL = v
		}
		if err := geometry.ValidatePrimitiveSpec(pr); err != nil {
			return out, fmt.Errorf("INVALID_PRIMITIVE: %w", err)
		}
		u.Primitive = &pr
		if v, ok := asFloat(p["width"]); ok && v >= 8 {
			u.Width = v
		}
		if v, ok := asFloat(p["height"]); ok && v >= 8 {
			u.Height = v
		}
		if v, ok := p["fill"].(string); ok {
			u.Fill, u.FillColor = v, v
		}
		if v, ok := p["stroke"].(string); ok {
			u.Stroke, u.StrokeColor = v, v
		}
		if v, ok := asFloat(p["strokeWidth"]); ok && v >= 0 {
			u.StrokeWidth = v
		}
		if v, ok := asFloat(p["rotation"]); ok {
			u.Rotation = v
		}
		s.UpdateNode(u)

	case "primitive.bezier_edit":
		target := pStr(p, "target", "")
		nodeID := resolveNodeTarget(st, target)
		var anchor geometry.BezierAnchor
		if rawA, ok := p["anchor"].(map[string]any); ok {
			if b, err := json.Marshal(rawA); err == nil {
				_ = json.Unmarshal(b, &anchor)
			}
		}
		if _, err := s.EditNodeBezier(nodeID, pStr(p, "action", ""), int(pFloat(p, "index", -1)), anchor, pBool(p, "closed", false)); err != nil {
			return out, err
		}

	case "primitive.boolean_update":
		target := pStr(p, "target", "")
		nodeID := resolveNodeTarget(st, target)
		var nAID, nBID scene.StringID
		if a := pStr(p, "nodeA", ""); a != "" {
			nAID = resolveNodeTarget(st, a)
		}
		if b := pStr(p, "nodeB", ""); b != "" {
			nBID = resolveNodeTarget(st, b)
		}
		if _, err := s.UpdateBooleanNode(nodeID, pStr(p, "op", ""), nAID, nBID); err != nil {
			return out, err
		}

	case "node.set_clip_mask":
		target := pStr(p, "target", "")
		nodeID := resolveNodeTarget(st, target)
		clipRef := pStr(p, "clipTarget", "")
		if clipRef != "" {
			clipRef = string(resolveNodeTarget(st, clipRef))
		}
		maskRef := pStr(p, "maskTarget", "")
		if maskRef != "" {
			maskRef = string(resolveNodeTarget(st, maskRef))
		}
		if _, err := s.SetNodeClipMask(nodeID, clipRef, maskRef, pStr(p, "maskMode", "luminance")); err != nil {
			return out, err
		}

	case "component.nest_child":
		parentName := pStr(p, "parent", "")
		childName := pStr(p, "childComponent", "")
		parentDef, ok := ws.LoadComponent(parentName, "")
		if !ok {
			parentDef, ok = s.FindComponentByNameOrID(parentName)
		}
		if !ok {
			return out, fmt.Errorf("COMPONENT_NOT_FOUND: parent component %q not found", parentName)
		}
		childDef, ok := ws.LoadComponent(childName, "")
		if !ok {
			childDef, ok = s.FindComponentByNameOrID(childName)
		}
		if !ok {
			return out, fmt.Errorf("COMPONENT_NOT_FOUND: child component %q not found", childName)
		}
		tmpScene := scene.NewScene()
		if err := importComponentWithDeps(ws, tmpScene, parentDef, 0); err != nil {
			return out, err
		}
		if err := importComponentWithDeps(ws, tmpScene, childDef, 0); err != nil {
			return out, err
		}
		slot := scene.NestedComponentSlot{
			Slot:         pStr(p, "slot", ""),
			ComponentRef: childDef.QualifiedName,
			X:            pFloat(p, "x", 0),
			Y:            pFloat(p, "y", 0),
			Width:        pFloat(p, "width", 0),
			Height:       pFloat(p, "height", 0),
		}
		if rawA, ok := p["anchor"].(map[string]any); ok {
			var a scene.AssemblyAnchor
			if b, err := json.Marshal(rawA); err == nil && json.Unmarshal(b, &a) == nil {
				if a.Slot == "" {
					a.Slot = slot.Slot
				}
				slot.Anchor = &a
			}
		}
		if rawPB, ok := p["paramBindings"].(map[string]any); ok {
			slot.ParamBindings = make(map[string]string, len(rawPB))
			for k, v := range rawPB {
				if sv, ok := v.(string); ok {
					slot.ParamBindings[k] = sv
				}
			}
		}
		if rawDO, ok := p["defaultOverrides"].(map[string]any); ok {
			slot.DefaultOverrides = rawDO
		}
		updatedDef, err := tmpScene.AttachNestedChildComponent(parentDef.QualifiedName, slot)
		if err != nil {
			return out, err
		}
		_, _ = s.ImportLibraryComponent(updatedDef)
		if writeOutputs {
			compRelPath, err := ws.SaveComponent(updatedDef)
			if err != nil {
				return out, err
			}
			rawDef, _ := json.MarshalIndent(updatedDef, "", "  ")
			out.primaryBytes = rawDef
			out.artifacts = append(out.artifacts, enginewf.ArtifactRecord{
				Path:      compRelPath,
				SHA256:    enginewf.ContentSHA256(rawDef),
				SizeBytes: int64(len(rawDef)),
				MimeType:  "application/json",
			})
		}

	case "component.set_layout_anchors":
		compName := pStr(p, "component", "")
		def, ok := ws.LoadComponent(compName, "")
		if !ok {
			def, ok = s.FindComponentByNameOrID(compName)
		}
		if !ok {
			return out, fmt.Errorf("COMPONENT_NOT_FOUND: component %q not found", compName)
		}
		var anchors map[string]scene.AssemblyAnchor
		if rawA, ok := p["anchors"].(map[string]any); ok {
			b, err := json.Marshal(rawA)
			if err != nil {
				return out, err
			}
			if err := json.Unmarshal(b, &anchors); err != nil {
				return out, err
			}
		}
		tmpScene := scene.NewScene()
		_, _ = tmpScene.ImportLibraryComponent(def)
		updatedDef, err := tmpScene.SetComponentLayoutAnchors(def.QualifiedName, anchors)
		if err != nil {
			return out, err
		}
		_, _ = s.ImportLibraryComponent(updatedDef)
		if writeOutputs {
			compRelPath, err := ws.SaveComponent(updatedDef)
			if err != nil {
				return out, err
			}
			rawDef, _ := json.MarshalIndent(updatedDef, "", "  ")
			out.primaryBytes = rawDef
			out.artifacts = append(out.artifacts, enginewf.ArtifactRecord{
				Path:      compRelPath,
				SHA256:    enginewf.ContentSHA256(rawDef),
				SizeBytes: int64(len(rawDef)),
				MimeType:  "application/json",
			})
		}

	case "component.resize":
		instRef := pStr(p, "instance", "")
		gid, ok := st.groupsByName[instRef]
		if !ok {
			gid = scene.StringID(instRef)
		}
		if _, err := s.ResizeComponentInstance(gid, pFloat(p, "width", 200), pFloat(p, "height", 120)); err != nil {
			return out, err
		}
		if strings.TrimSpace(gn.Task.OutputPath) != "" && writeOutputs {
			svgStr, err := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, DTSafeMode: true, IncludeBgRect: true})
			if err != nil {
				return out, err
			}
			out.primaryBytes = []byte(svgStr)
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, gn.Task.OutputPath, out.primaryBytes, "image/svg+xml")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "component.define_anim_preset":
		compName := pStr(p, "component", "")
		def, ok := ws.LoadComponent(compName, "")
		if !ok {
			def, ok = s.FindComponentByNameOrID(compName)
		}
		if !ok {
			return out, fmt.Errorf("COMPONENT_NOT_FOUND: component %q not found", compName)
		}
		var actions []scene.ComponentSlotAnimAction
		if rawAct, ok := p["actions"].([]any); ok {
			b, err := json.Marshal(rawAct)
			if err != nil {
				return out, err
			}
			if err := json.Unmarshal(b, &actions); err != nil {
				return out, fmt.Errorf("INVALID_PRESET: %w", err)
			}
		}
		tmpScene := scene.NewScene()
		_, _ = tmpScene.ImportLibraryComponent(def)
		updatedDef, err := tmpScene.DefineComponentAnimationPreset(def.QualifiedName, scene.ComponentAnimationPreset{
			Name:        pStr(p, "name", ""),
			Description: pStr(p, "description", ""),
			Actions:     actions,
		})
		if err != nil {
			return out, err
		}
		_, _ = s.ImportLibraryComponent(updatedDef)
		if writeOutputs {
			compRelPath, err := ws.SaveComponent(updatedDef)
			if err != nil {
				return out, err
			}
			rawDef, _ := json.MarshalIndent(updatedDef, "", "  ")
			out.primaryBytes = rawDef
			out.artifacts = append(out.artifacts, enginewf.ArtifactRecord{
				Path:      compRelPath,
				SHA256:    enginewf.ContentSHA256(rawDef),
				SizeBytes: int64(len(rawDef)),
				MimeType:  "application/json",
			})
		}

	case "component.set_anim_state":
		instRef := pStr(p, "instance", "")
		gid, ok := st.groupsByName[instRef]
		if !ok {
			gid = scene.StringID(instRef)
		}
		if _, err := s.SetComponentInstanceAnimationState(gid, pStr(p, "state", "")); err != nil {
			return out, err
		}
		if strings.TrimSpace(gn.Task.OutputPath) != "" && writeOutputs {
			svgStr, err := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, DTSafeMode: true, IncludeBgRect: true})
			if err != nil {
				return out, err
			}
			out.primaryBytes = []byte(svgStr)
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, gn.Task.OutputPath, out.primaryBytes, "image/svg+xml")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "theme.update_tokens":
		rawToks, _ := p["tokens"].(map[string]any)
		toks := make(map[string]string, len(rawToks))
		for k, v := range rawToks {
			toks[k] = fmt.Sprintf("%v", v)
		}
		if _, _, err := s.UpdateThemeTokens(pStr(p, "category", "palette"), toks, pBool(p, "applyNow", true)); err != nil {
			return out, err
		}

	case "library.publish":
		libRoot := strings.TrimSpace(libraryRoot)
		if libRoot == "" {
			libRoot = DefaultLibraryRootForWorkspace(ws)
		}
		libStore, err := NewSharedLibraryStore(libRoot)
		if err != nil {
			return out, err
		}
		compName := pStr(p, "component", "")
		def, ok := ws.LoadComponent(compName, "")
		if !ok {
			def, ok = s.FindComponentByNameOrID(compName)
		}
		if !ok {
			return out, fmt.Errorf("COMPONENT_NOT_FOUND: component %q not found in workspace or stage scene", compName)
		}
		if explicitVer := pStr(p, "version", ""); explicitVer != "" {
			def.Version = explicitVer
		}
		pubRes, err := libStore.PublishComponent(pStr(p, "library", ""), loaded.Master.Project.ID, def, pBool(p, "force", false))
		if err != nil {
			return out, err
		}
		rawRes, _ := json.MarshalIndent(pubRes, "", "  ")
		out.primaryBytes = rawRes

	case "library.import":
		libRoot := strings.TrimSpace(libraryRoot)
		if libRoot == "" {
			libRoot = DefaultLibraryRootForWorkspace(ws)
		}
		libStore, err := NewSharedLibraryStore(libRoot)
		if err != nil {
			return out, err
		}
		libName := pStr(p, "library", "")
		compName := pStr(p, "component", "")
		ver := pStr(p, "version", "")
		includeDeps := pBool(p, "includeDependencies", true)
		importedList, err := libStore.ImportComponentWithDeps(libName, compName, ver, ws, includeDeps)
		if err != nil {
			return out, err
		}
		// Load imported component (and dependencies) into current stage scene immediately
		if def, ok := ws.LoadComponent(compName, ver); ok {
			_ = importComponentWithDeps(ws, s, def, 0)
		}
		rawSummary, _ := json.MarshalIndent(map[string]any{
			"library":  libName,
			"imported": importedList,
		}, "", "  ")
		out.primaryBytes = rawSummary

	case "library.publish_theme":
		libRoot := strings.TrimSpace(libraryRoot)
		if libRoot == "" {
			libRoot = DefaultLibraryRootForWorkspace(ws)
		}
		libStore, err := NewSharedLibraryStore(libRoot)
		if err != nil {
			return out, err
		}
		th := gn.ResolvedTheme
		if nm := pStr(p, "name", ""); nm != "" {
			th.Name = nm
		}
		if ver := pStr(p, "version", ""); ver != "" {
			th.Version = ver
		}
		if th.Name == "" {
			th.Name = "default-theme"
		}
		pubVer, err := libStore.PublishTheme(pStr(p, "library", ""), loaded.Master.Project.ID, th)
		if err != nil {
			return out, err
		}
		rawRes, _ := json.MarshalIndent(pubVer, "", "  ")
		out.primaryBytes = rawRes

	case "library.import_theme":
		libRoot := strings.TrimSpace(libraryRoot)
		if libRoot == "" {
			libRoot = DefaultLibraryRootForWorkspace(ws)
		}
		libStore, err := NewSharedLibraryStore(libRoot)
		if err != nil {
			return out, err
		}
		th, metaVer, err := libStore.ImportTheme(pStr(p, "library", ""), pStr(p, "theme", ""), pStr(p, "version", ""))
		if err != nil {
			return out, err
		}
		applyNow := pBool(p, "applyNow", true)
		if len(th.Palette) > 0 {
			_, _, _ = s.UpdateThemeTokens("palette", th.Palette, applyNow)
		}
		if len(th.Typography) > 0 {
			typo := make(map[string]string, len(th.Typography))
			for k, v := range th.Typography {
				typo[k] = fmt.Sprintf("%v", v)
			}
			_, _, _ = s.UpdateThemeTokens("typography", typo, applyNow)
		}
		if len(th.Spacing) > 0 {
			sp := make(map[string]string, len(th.Spacing))
			for k, v := range th.Spacing {
				sp[k] = fmt.Sprintf("%v", v)
			}
			_, _, _ = s.UpdateThemeTokens("spacing", sp, applyNow)
		}
		rawRes, _ := json.MarshalIndent(map[string]any{
			"library": pStr(p, "library", ""),
			"theme":   th.Name,
			"version": metaVer.Version,
			"sha256":  metaVer.FileSHA256,
		}, "", "  ")
		out.primaryBytes = rawRes

	case "export.dt_telemetry_manifest":
		sceneKey := pStr(p, "sceneKey", loaded.Master.Project.ID)
		sceneTitle := pStr(p, "sceneTitle", loaded.Master.Project.Name)
		_, rawJSON, err := BuildDTTelemetryManifest(s, sceneKey, sceneTitle)
		if err != nil {
			return out, err
		}
		out.primaryBytes = rawJSON
		if writeOutputs {
			outPath := strings.TrimSpace(gn.Task.OutputPath)
			if outPath == "" {
				outPath = sceneKey + ".telemetry.json"
			}
			art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, outPath, rawJSON, "application/json")
			if err != nil {
				return out, err
			}
			out.artifacts = append(out.artifacts, art)
		}

	case "group.create":
		gName := pStr(p, "name", gn.TaskID)
		var members []scene.GroupMember
		resolveMemberString := func(raw string) (scene.GroupMember, bool) {
			ref := strings.TrimSpace(raw)
			if ref == "" {
				return scene.GroupMember{}, false
			}
			// 1. Check stage slot name first
			if m, found := st.slots[ref]; found {
				return m, true
			}
			// 2. Parse catalogue-documented "<type>:<id>" format (e.g. "node:1", "lite:2")
			if idx := strings.IndexByte(ref, ':'); idx > 0 && idx < len(ref)-1 {
				tStr := strings.ToLower(strings.TrimSpace(ref[:idx]))
				idStr := strings.TrimSpace(ref[idx+1:])
				switch scene.SelectionType(tStr) {
				case scene.SelectionNode:
					for _, n := range s.GetAllNodes() {
						if string(n.ID) == idStr || strings.EqualFold(n.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionNode, ID: n.ID}, true
						}
					}
				case scene.SelectionFlow:
					for _, f := range s.GetAllFlows() {
						if string(f.ID) == idStr || strings.EqualFold(f.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionFlow, ID: f.ID}, true
						}
					}
				case scene.SelectionGlow:
					for _, g := range s.GetAllGlows() {
						if string(g.ID) == idStr || strings.EqualFold(g.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionGlow, ID: g.ID}, true
						}
					}
				case scene.SelectionRipple:
					for _, r := range s.GetAllRipples() {
						if string(r.ID) == idStr || strings.EqualFold(r.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionRipple, ID: r.ID}, true
						}
					}
				case scene.SelectionImage:
					for _, im := range s.GetAllImages() {
						if string(im.ID) == idStr || strings.EqualFold(im.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionImage, ID: im.ID}, true
						}
					}
				case scene.SelectionLite:
					for _, le := range s.GetLiteEffects() {
						if string(le.ID) == idStr || strings.EqualFold(le.Name, idStr) {
							return scene.GroupMember{Type: scene.SelectionLite, ID: le.ID}, true
						}
					}
				}
			}
			return scene.GroupMember{}, false
		}
		if rawList, ok := p["members"].([]any); ok && len(rawList) > 0 {
			for _, item := range rawList {
				if mMap, ok := item.(map[string]any); ok {
					mType := scene.SelectionType(strings.ToLower(strings.TrimSpace(pStr(mMap, "type", "node"))))
					mID := scene.StringID(strings.TrimSpace(pStr(mMap, "id", "")))
					if mID == "" {
						return out, fmt.Errorf("TARGET_NOT_FOUND: group.create %q received member object with empty id", gName)
					}
					members = append(members, scene.GroupMember{Type: mType, ID: mID})
				} else if refStr, ok := item.(string); ok {
					m, found := resolveMemberString(refStr)
					if !found {
						return out, fmt.Errorf("TARGET_NOT_FOUND: group.create %q member %q not found in scene or stage slots", gName, refStr)
					}
					members = append(members, m)
				} else {
					return out, fmt.Errorf("TARGET_NOT_FOUND: group.create %q invalid member reference %v", gName, item)
				}
			}
		}
		if len(members) == 0 {
			return out, fmt.Errorf("TARGET_NOT_FOUND: group.create %q requires at least 2 valid members in params.members", gName)
		}
		grp, gErr := s.CreateGroup(gName, members)
		if gErr != nil {
			return out, fmt.Errorf("group.create: %w", gErr)
		}
		// Apply optional opacity / speed declared in catalogue.go via group extension metadata
		_, hasOp := p["opacity"]
		_, hasSp := p["speed"]
		if hasOp || hasSp {
			meta := map[string]any{}
			if hasOp {
				meta["opacity"] = pFloat(p, "opacity", 1.0)
			}
			if hasSp {
				meta["speed"] = pFloat(p, "speed", 1.0)
			}
			if _, uErr := s.SetGroupExtensionMetadata(grp.ID, nil, meta, nil); uErr != nil {
				return out, fmt.Errorf("group.create update metadata: %w", uErr)
			}
		}
		st.groupsByName[gName] = grp.ID

	default:
		return out, fmt.Errorf("skill %q is not executable in headless macro executor", skill)
	}

	return out, nil
}

func executeComponentInstantiate(ws *Workspace, st *stageRuntimeState, gn *enginewf.GraphNode, compName string, p map[string]any, version int, writeOutputs bool) (skillExecOutput, error) {
	var out skillExecOutput
	wantVer := pStr(p, "version", "")
	def, ok := ws.LoadComponent(compName, wantVer)
	if !ok {
		def, ok = st.scene.FindComponentByNameOrID(compName)
	}
	if !ok {
		return out, fmt.Errorf("component %q (version %q) not found in workspace components/ or scene", compName, wantVer)
	}

	// Build overrides map (either explicit `overrides` object or top-level params for `component.use:<name>`)
	overrides := make(map[string]any)
	if rawOv, ok := p["overrides"].(map[string]any); ok {
		for k, v := range rawOv {
			overrides[k] = v
		}
	}
	paramNames := make(map[string]bool, len(def.ComponentParameters))
	for _, cp := range def.ComponentParameters {
		paramNames[cp.Name] = true
	}
	for k, v := range p {
		if paramNames[k] {
			overrides[k] = v
		}
	}

	standaloneMode := pBool(p, "standalone", false)
	targetScene := st.scene
	if standaloneMode {
		targetScene = scene.NewScene()
		w := math.Max(220, def.BaseWidthPx*1.35)
		h := math.Max(220, def.BaseHeightPx*1.35)
		if ow, ok := asFloat(overrides["width"]); ok && ow > 0 {
			w = math.Max(w, ow*1.35)
		}
		if ow, ok := asFloat(p["width"]); ok && ow > 0 {
			w = math.Max(w, ow*1.25)
		}
		if oh, ok := asFloat(overrides["height"]); ok && oh > 0 {
			h = math.Max(h, oh*1.35)
		}
		if oh, ok := asFloat(p["height"]); ok && oh > 0 {
			h = math.Max(h, oh*1.25)
		}
		targetScene.SetCanvas(scene.CanvasConfig{
			Width:   math.Round(w),
			Height:  math.Round(h),
			BgColor: pStr(p, "bgColor", "#070b14"),
		})
	}

	if err := importComponentWithDeps(ws, targetScene, def, 0); err != nil {
		return out, err
	}
	if animState := pStr(p, "animationState", ""); animState != "" {
		overrides["animationState"] = animState
	}
	instName := pStr(p, "instanceName", gn.TaskID)
	grp, err := targetScene.InstantiateParametricComponent(def.QualifiedName, instName, pFloat(p, "x", 50), pFloat(p, "y", 50), overrides)
	if err != nil {
		return out, err
	}
	// Apply optional active layout-constrained resize if explicit width & height provided (Stage 23)
	if rw, okW := asFloat(p["width"]); okW && rw >= 16 {
		if rh, okH := asFloat(p["height"]); okH && rh >= 16 {
			resized, rErr := targetScene.ResizeComponentInstance(grp.ID, rw, rh)
			if rErr != nil {
				return out, fmt.Errorf("component.instantiate resize %q: %w", instName, rErr)
			}
			grp = resized
		}
	}
	if !standaloneMode {
		st.groupsByName[instName] = grp.ID
	}

	if strings.TrimSpace(gn.Task.OutputPath) != "" && writeOutputs {
		dtSafe := pBool(p, "dtSafe", true)
		svgStr, err := targetScene.CompileSVG(scene.SVGCompileOptions{
			WidgetIsolated: true,
			DTSafeMode:     dtSafe,
			IncludeBgRect:  true,
		})
		if err != nil {
			return out, err
		}
		out.primaryBytes = []byte(svgStr)
		art, err := ws.WriteVersionedArtifact(gn.SubprojectID, gn.StageID, gn.TaskID, version, gn.Task.OutputPath, out.primaryBytes, "image/svg+xml")
		if err != nil {
			return out, err
		}
		out.artifacts = append(out.artifacts, art)
	}
	return out, nil
}

func resolveNodeTarget(st *stageRuntimeState, target string) scene.StringID {
	if m, ok := st.slots[target]; ok && m.Type == scene.SelectionNode {
		return m.ID
	}
	return scene.StringID(target)
}

func importComponentWithDeps(ws *Workspace, targetScene *scene.Scene, def scene.CompositeDef, depth int) error {
	if depth > scene.MaxComponentNestingDepth {
		return fmt.Errorf("DEPTH_EXCEEDED: nested component dependency depth exceeded %d", scene.MaxComponentNestingDepth)
	}
	for _, cc := range def.ChildComponents {
		childDef, ok := ws.LoadComponent(cc.ComponentRef, "")
		if !ok {
			childDef, ok = targetScene.FindComponentByNameOrID(cc.ComponentRef)
		}
		if !ok {
			return fmt.Errorf("COMPONENT_NOT_FOUND: nested child component %q referenced by %q not found", cc.ComponentRef, def.QualifiedName)
		}
		if err := importComponentWithDeps(ws, targetScene, childDef, depth+1); err != nil {
			return err
		}
	}
	_, err := targetScene.ImportLibraryComponent(def)
	return err
}

func evaluateCondition(cond enginewf.ConditionSpec, theme enginewf.ThemeConfig, params map[string]any, caps map[string]bool) bool {
	var actual any
	var exists bool
	field := strings.TrimSpace(cond.Field)
	switch {
	case strings.HasPrefix(field, "theme.palette."):
		k := strings.TrimPrefix(field, "theme.palette.")
		actual, exists = theme.Palette[k]
	case field == "theme.name":
		actual, exists = theme.Name, theme.Name != ""
	case strings.HasPrefix(field, "params."):
		k := strings.TrimPrefix(field, "params.")
		actual, exists = params[k]
	case strings.HasPrefix(field, "capability."):
		k := strings.TrimPrefix(field, "capability.")
		actual, exists = caps[k]
	}

	switch cond.Operator {
	case enginewf.CondExists:
		return exists
	case enginewf.CondTruthy:
		if !exists || actual == nil {
			return false
		}
		switch v := actual.(type) {
		case bool:
			return v
		case string:
			return strings.TrimSpace(v) != "" && strings.ToLower(v) != "false" && v != "0"
		default:
			if n, ok := asFloat(v); ok {
				return n != 0
			}
			return true
		}
	case enginewf.CondEquals:
		return exists && fmt.Sprintf("%v", actual) == fmt.Sprintf("%v", cond.Value)
	case enginewf.CondNotEquals:
		return !exists || fmt.Sprintf("%v", actual) != fmt.Sprintf("%v", cond.Value)
	case enginewf.CondIn, enginewf.CondNotIn:
		inSet := false
		if exists {
			actualStr := fmt.Sprintf("%v", actual)
			switch list := cond.Value.(type) {
			case []any:
				for _, item := range list {
					if fmt.Sprintf("%v", item) == actualStr {
						inSet = true
						break
					}
				}
			case []string:
				for _, item := range list {
					if item == actualStr {
						inSet = true
						break
					}
				}
			}
		}
		if cond.Operator == enginewf.CondIn {
			return inSet
		}
		return !inSet
	case enginewf.CondGT, enginewf.CondGTE, enginewf.CondLT, enginewf.CondLTE:
		a, ok1 := asFloat(actual)
		b, ok2 := asFloat(cond.Value)
		if !ok1 || !ok2 {
			return false
		}
		switch cond.Operator {
		case enginewf.CondGT:
			return a > b
		case enginewf.CondGTE:
			return a >= b
		case enginewf.CondLT:
			return a < b
		case enginewf.CondLTE:
			return a <= b
		}
	}
	return false
}

func runPostTaskValidations(checks []enginewf.ValidationCheck, s *scene.Scene, primary []byte, arts []enginewf.ArtifactRecord) ([]enginewf.TaskValidationOutcome, error) {
	outcomes := make([]enginewf.TaskValidationOutcome, 0, len(checks))
	for _, chk := range checks {
		o := enginewf.TaskValidationOutcome{CheckType: chk.Type, Passed: true}
		switch chk.Type {
		case "non_empty":
			if len(primary) == 0 && len(arts) == 0 {
				o.Passed, o.Message = false, "task produced empty output"
			}
		case "valid_svg":
			str := string(primary)
			if !strings.Contains(str, "<svg") || !strings.Contains(str, "</svg>") {
				o.Passed, o.Message = false, "output is not a valid <svg> document"
			}
		case "dt_safe_svg":
			if err := scene.ValidateDTSafeSceneSVG(primary); err != nil {
				o.Passed, o.Message = false, err.Error()
			}
		case "file_exists", "sha256_recorded":
			if len(arts) == 0 || arts[0].SHA256 == "" {
				o.Passed, o.Message = false, "no hashed artifact recorded"
			}
		case "object_count_min":
			minObj := int(pFloat(chk.Params, "min", 1))
			snap := s.GetSnapshot()
			cnt := len(snap.Nodes) + len(snap.Flows) + len(snap.Glows) + len(snap.Ripples) + len(snap.Images) + len(snap.LiteEffects)
			if cnt < minObj {
				o.Passed, o.Message = false, fmt.Sprintf("scene object count %d < required minimum %d", cnt, minObj)
			}
		case "bounds_check":
			snap := s.GetSnapshot()
			cw, ch := snap.Canvas.Width, snap.Canvas.Height
			if cw <= 0 || ch <= 0 {
				o.Passed, o.Message = false, fmt.Sprintf("invalid canvas bounds %.1fx%.1f", cw, ch)
				break
			}
			margin := pFloat(chk.Params, "margin", 0)
			for _, n := range snap.Nodes {
				// Nodes store percentage canvas coordinates (0..100), matching svg_compile.go
				nx := (n.X / 100.0) * cw
				ny := (n.Y / 100.0) * ch
				if nx < -margin || ny < -margin || nx > cw+margin || ny > ch+margin {
					o.Passed, o.Message = false, fmt.Sprintf("node %q center (%.1f, %.1f) exceeds canvas bounds %.1fx%.1f", n.Name, nx, ny, cw, ch)
					break
				}
			}
		case "contrast_min":
			minRatio := pFloat(chk.Params, "minRatio", 3.0)
			snap := s.GetSnapshot()
			bg := snap.Canvas.BgColor
			if bg == "" {
				bg = "#070b14"
			}
			for _, n := range snap.Nodes {
				fg := n.TextColor
				if fg == "" {
					fg = n.StrokeColor
				}
				surface := n.FillColor
				if surface == "" || strings.EqualFold(surface, "none") || strings.EqualFold(surface, "transparent") {
					surface = bg
				}
				if fg != "" && surface != "" {
					if ratio, ok := hexContrastRatio(fg, surface); ok && ratio < minRatio {
						o.Passed, o.Message = false, fmt.Sprintf("node %q contrast ratio %.2f < required %.2f (%s on %s)", n.Name, ratio, minRatio, fg, surface)
						break
					}
				}
			}
		default:
			o.Passed = false
			o.Message = fmt.Sprintf("unsupported validation check type %q", chk.Type)
		}
		outcomes = append(outcomes, o)
		if !o.Passed {
			return outcomes, fmt.Errorf("validation check %q failed: %s", chk.Type, o.Message)
		}
	}
	return outcomes, nil
}

func parseHexRGB(hexStr string) (r, g, b float64, ok bool) {
	h := strings.TrimPrefix(strings.TrimSpace(hexStr), "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) < 6 {
		return 0, 0, 0, false
	}
	rv, err1 := strconv.ParseUint(h[0:2], 16, 8)
	gv, err2 := strconv.ParseUint(h[2:4], 16, 8)
	bv, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, 0, 0, false
	}
	return float64(rv) / 255.0, float64(gv) / 255.0, float64(bv) / 255.0, true
}

func hexContrastRatio(fgHex, bgHex string) (float64, bool) {
	r1, g1, b1, ok1 := parseHexRGB(fgHex)
	r2, g2, b2, ok2 := parseHexRGB(bgHex)
	if !ok1 || !ok2 {
		return 0, false
	}
	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	l1 := 0.2126*lin(r1) + 0.7152*lin(g1) + 0.0722*lin(b1)
	l2 := 0.2126*lin(r2) + 0.7152*lin(g2) + 0.0722*lin(b2)
	if l1 < l2 {
		l1, l2 = l2, l1
	}
	return (l1 + 0.05) / (l2 + 0.05), true
}

func pStr(m map[string]any, key, def string) string {
	if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func pBool(m map[string]any, key string, def bool) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return def
}

func pFloat(m map[string]any, key string, def float64) float64 {
	if v, ok := asFloat(m[key]); ok {
		return v
	}
	return def
}

func asFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case int32:
		return float64(n), true
	default:
		return 0, false
	}
}

func defaultStr(v, def string) string {
	if strings.TrimSpace(v) != "" {
		return v
	}
	return def
}

func mergeParamMaps(dst, overrides map[string]any) {
	for k, v := range overrides {
		if overMap, ok := v.(map[string]any); ok {
			if dstMap, exists := dst[k].(map[string]any); exists && dstMap != nil {
				cp := make(map[string]any, len(dstMap)+len(overMap))
				for dk, dv := range dstMap {
					cp[dk] = dv
				}
				mergeParamMaps(cp, overMap)
				dst[k] = cp
				continue
			}
		}
		dst[k] = v
	}
}
