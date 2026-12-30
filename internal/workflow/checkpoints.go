package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

type stageCheckpointFile struct {
	RunID        string                        `json:"runId"`
	StageKey     string                        `json:"stageKey"`
	LastTaskKey  string                        `json:"lastTaskKey"`
	SavedAt      string                        `json:"savedAt"`
	Snapshot     scene.Snapshot                `json:"snapshot"`
	Slots        map[string]scene.GroupMember  `json:"slots,omitempty"`
	GroupsByName map[string]scene.StringID     `json:"groupsByName,omitempty"`
}

func safeCheckpointFilename(key string) string {
	r := strings.NewReplacer("/", "__", "\\", "__", ":", "_", "..", "_")
	return r.Replace(strings.TrimSpace(key)) + ".scene.json"
}

var reSafeCheckpointRunID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// SaveStageCheckpoint atomically persists the authoritative Go Scene Snapshot and stage slot/group maps
// for durable mid-run crash recovery (write temp -> rename).
func SaveStageCheckpoint(ws *Workspace, runID, stageKey, lastTaskKey string, st *stageRuntimeState) (string, error) {
	if ws == nil || st == nil || st.scene == nil {
		return "", nil
	}
	cleanRunID := strings.TrimSpace(runID)
	// C-SEC-07: Validate runID slug and workspace containment BEFORE creating any directories on disk.
	if !reSafeCheckpointRunID.MatchString(cleanRunID) || strings.Contains(cleanRunID, "..") {
		return "", fmt.Errorf("invalid checkpoint runID %q", runID)
	}
	if err := ValidateSafePathSegment(cleanRunID); err != nil {
		return "", fmt.Errorf("unsafe checkpoint runID %q: %w", runID, err)
	}
	cpRoot := filepath.Join(ws.RootDir, "checkpoints")
	cpDir := filepath.Join(cpRoot, cleanRunID)
	if !isWithinDir(cpRoot, cpDir) {
		return "", fmt.Errorf("checkpoint directory escapes workspace sandbox")
	}
	if err := os.MkdirAll(cpDir, 0o755); err != nil {
		return "", err
	}
	payload := stageCheckpointFile{
		RunID:        cleanRunID,
		StageKey:     stageKey,
		LastTaskKey:  lastTaskKey,
		SavedAt:      time.Now().UTC().Format(time.RFC3339),
		Snapshot:     st.scene.GetSnapshot(),
		Slots:        st.slots,
		GroupsByName: st.groupsByName,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	// Key checkpoint file per (stage, task) so reconciling/retrying task T2 never reloads T2's own mutated scene (C-03)
	cpKey := stageKey
	if strings.TrimSpace(lastTaskKey) != "" {
		cpKey = stageKey + "__" + lastTaskKey
	}
	relPath := filepath.ToSlash(filepath.Join("checkpoints", cleanRunID, safeCheckpointFilename(cpKey)))
	absPath := filepath.Join(ws.RootDir, filepath.FromSlash(relPath))
	if !isWithinDir(ws.RootDir, absPath) {
		return "", fmt.Errorf("checkpoint path escapes workspace sandbox")
	}
	if err := atomicWriteFileSafe(absPath, raw, 0o644); err != nil {
		return "", err
	}
	return relPath, nil
}

// LoadStageCheckpoint restores a persisted stageRuntimeState from an atomic scene checkpoint file.
func LoadStageCheckpoint(ws *Workspace, relPath string) (*stageRuntimeState, error) {
	if ws == nil || strings.TrimSpace(relPath) == "" {
		return nil, fmt.Errorf("empty checkpoint path")
	}
	absPath := filepath.Join(ws.RootDir, filepath.FromSlash(relPath))
	raw, err := ReadRegularFileSafe(ws.RootDir, absPath)
	if err != nil {
		return nil, err
	}
	var payload stageCheckpointFile
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("decoding stage checkpoint %s: %w", relPath, err)
	}
	st := newStageRuntimeState()
	st.scene.SetFromSnapshot(payload.Snapshot)
	if payload.Slots != nil {
		st.slots = payload.Slots
	}
	if payload.GroupsByName != nil {
		st.groupsByName = payload.GroupsByName
	}
	return st, nil
}

// RecoverAndReconcileRuns reconciles interrupted runs and in-flight task checkpoints against actual
// on-disk artifact SHA-256 hashes after a crash, kill, or process restart (Stage 24).
func (ws *Workspace) RecoverAndReconcileRuns(projectID string) (*RecoveryReport, error) {
	if ws == nil {
		return nil, fmt.Errorf("workspace is nil")
	}
	unlock := lockCanonicalDir(ws.RootDir)
	defer unlock()
	return ws.recoverAndReconcileRunsLocked(projectID)
}

func (ws *Workspace) recoverAndReconcileRunsLocked(projectID string) (*RecoveryReport, error) {
	report := &RecoveryReport{
		ResumableRunIDs: make([]string, 0),
	}
	nRecovered, err := ws.Store.RecoverInterruptedRuns()
	if err != nil {
		return nil, err
	}
	report.RecoveredRuns = nRecovered

	runs, err := ws.Store.ListLatestRuns(projectID, 50)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if r.Status != enginewf.StatusPaused && r.Status != enginewf.StatusFailed && r.Status != enginewf.StatusRunning {
			continue
		}
		report.ResumableRunIDs = append(report.ResumableRunIDs, r.RunID)
		cps, err := ws.Store.ListRunCheckpoints(r.RunID)
		if err != nil {
			continue
		}
		for _, cp := range cps {
			switch cp.Status {
			case "completed":
				// Verify on-disk artifact hash if this task produced an artifact
				if cp.ArtifactPath != "" && cp.ArtifactSHA256 != "" {
					absArt := filepath.Join(ws.RootDir, filepath.FromSlash(cp.ArtifactPath))
					raw, readErr := ReadRegularFileSafe(ws.RootDir, absArt)
					if readErr != nil || enginewf.ContentSHA256(raw) != cp.ArtifactSHA256 {
						cp.Status = "needs_retry"
						cp.ErrorDetails = "artifact missing or hash mismatch during crash recovery; marked for retry"
						if uErr := ws.Store.UpsertCheckpoint(cp); uErr != nil {
							return report, fmt.Errorf("persisting reconciled checkpoint %s: %w", cp.TaskKey, uErr)
						}
						report.ReconciledForRetry++
						report.Details = append(report.Details, fmt.Sprintf("%s/%s: artifact integrity mismatch -> needs_retry", r.RunID, cp.TaskKey))
						continue
					}
				}
				// C-SEC-04: A completed checkpoint with a missing/empty scene checkpoint path cannot
				// safely restore stage state on resume and must be reconciled to needs_retry.
				if strings.TrimSpace(cp.SceneCheckpointPath) == "" {
					cp.Status = "needs_retry"
					cp.ErrorDetails = "scene checkpoint path missing during recovery; marked for retry"
					if uErr := ws.Store.UpsertCheckpoint(cp); uErr != nil {
						return report, fmt.Errorf("persisting reconciled checkpoint %s: %w", cp.TaskKey, uErr)
					}
					report.ReconciledForRetry++
					continue
				}
				absScene := filepath.Join(ws.RootDir, filepath.FromSlash(cp.SceneCheckpointPath))
				if _, statErr := ReadRegularFileSafe(ws.RootDir, absScene); statErr != nil {
					cp.Status = "needs_retry"
					cp.ErrorDetails = "scene checkpoint missing during recovery; marked for retry"
					if uErr := ws.Store.UpsertCheckpoint(cp); uErr != nil {
						return report, fmt.Errorf("persisting reconciled checkpoint %s: %w", cp.TaskKey, uErr)
					}
					report.ReconciledForRetry++
					continue
				}
				report.VerifiedCheckpoints++

			case "running":
				// Task was interrupted mid-flight with unknown completion status -> reconcile safely for retry
				cp.Status = "needs_retry"
				cp.ErrorDetails = "interrupted mid-task before checkpoint commit; reconciled for safe retry"
				if uErr := ws.Store.UpsertCheckpoint(cp); uErr != nil {
					return report, fmt.Errorf("persisting reconciled checkpoint %s: %w", cp.TaskKey, uErr)
				}
				report.ReconciledForRetry++
				report.Details = append(report.Details, fmt.Sprintf("%s/%s: interrupted in-flight -> needs_retry", r.RunID, cp.TaskKey))

			case "failed", "needs_retry":
				report.ReconciledForRetry++
			}
		}
	}
	return report, nil
}

// ResumeRun reconciles interrupted checkpoints and resumes an interrupted/paused/failed run from
// its durable checkpoints without unnecessarily regenerating already-verified tasks.
func ResumeRun(ctx context.Context, ws *Workspace, runID string, opts ExecuteOptions) (*ExecuteResult, error) {
	if ws == nil {
		return nil, fmt.Errorf("workspace is nil")
	}
	if strings.TrimSpace(runID) == "" {
		return nil, fmt.Errorf("resume requires a non-empty runId")
	}
	unlock, err := LockCanonicalDirContext(ctx, ws.RootDir)
	if err != nil {
		return nil, err
	}
	defer unlock()

	origRun, err := ws.Store.GetRun(runID)
	if err != nil {
		return nil, err
	}
	if origRun == nil {
		return nil, fmt.Errorf("run %q not found in workflow store", runID)
	}
	if _, err := ws.recoverAndReconcileRunsLocked(origRun.ProjectID); err != nil {
		return nil, err
	}
	opts.ResumeRunID = runID
	if opts.Scope == "" {
		opts.Scope = origRun.Scope
	}
	if opts.Scope == "" {
		opts.Scope = "full"
	}
	return executeWorkspaceLocked(ctx, ws, opts)
}
