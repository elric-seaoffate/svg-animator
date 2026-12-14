package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func setupStage24TestWorkspace(t *testing.T) (*Workspace, string) {
	t.Helper()
	root := t.TempDir()
	wsDir := filepath.Join(root, "s24-proj")
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("OpenWorkspace: %v", err)
	}
	masterYAML := `schemaVersion: "1.0.0"
project:
  id: "s24-proj"
  name: "Stage 24 Crash Recovery Test"
  version: "1.0.0"
approvalRequired: true
theme:
  name: "dark-ops"
  version: "1.0.0"
  palette:
    primary: "#38bdf8"
    bg: "#070b14"
subprojects:
  - id: "panels"
    name: "Panels"
    stages:
      - id: "build"
        name: "Build Panel"
        scriptRef: "scripts/panels.yaml"
  - id: "indicators"
    name: "Indicators"
    stages:
      - id: "badge"
        name: "Build Badge"
        dependsOn: ["panels/build"]
        scriptRef: "scripts/badge.yaml"
`
	panelsYAML := `schemaVersion: "1.0.0"
id: "panels-script"
name: "Build Panel"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Canvas"
    skill: "canvas.configure"
    params:
      width: 320
      height: 180
      bgColor: "${theme.palette.bg}"
  - id: "frame"
    name: "Panel Frame"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params:
      slot: "panel_frame"
      name: "panel_frame"
      kind: "chamfered-panel"
      x: 50
      y: 50
      width: 280
      height: 140
      fill: "#0f172a"
      stroke: "${theme.palette.primary}"
      strokeWidth: 2
  - id: "export_panel"
    name: "Export Panel"
    skill: "export.svg"
    dependsOn: ["frame"]
    outputPath: "outputs/panel.svg"
`
	badgeYAML := `schemaVersion: "1.0.0"
id: "badge-script"
name: "Build Badge"
version: "1.0.0"
tasks:
  - id: "canvas"
    name: "Canvas"
    skill: "canvas.configure"
    params:
      width: 160
      height: 160
      bgColor: "${theme.palette.bg}"
  - id: "ring"
    name: "Status Ring"
    skill: "primitive.create"
    dependsOn: ["canvas"]
    params:
      slot: "status_ring"
      name: "status_ring"
      kind: "ring"
      x: 50
      y: 50
      width: 110
      height: 110
      innerRatio: 0.72
      fill: "${theme.palette.primary}"
  - id: "export_badge"
    name: "Export Badge"
    skill: "export.svg"
    dependsOn: ["ring"]
    outputPath: "outputs/badge.svg"
`
	if err := os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(masterYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "scripts", "panels.yaml"), []byte(panelsYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "scripts", "badge.yaml"), []byte(badgeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws, wsDir
}

func TestStage24DurableMidRunInterruptAndResume(t *testing.T) {
	ws, wsDir := setupStage24TestWorkspace(t)

	// Run 1: Interrupt halfway through stage 2 (after 4 of 6 tasks: all 3 of panels/build + badge/canvas)
	res1, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		RunID:               "run-crash-001",
		Scope:               "full",
		Approved:            true,
		InterruptAfterTasks: 4,
	})
	if err != nil {
		t.Fatalf("initial interrupted run failed unexpectedly: %v", err)
	}
	if res1.Run.Status != enginewf.StatusPaused {
		t.Fatalf("expected paused run after interrupt, got %s", res1.Run.Status)
	}
	if res1.CheckpointsSaved != 4 {
		t.Fatalf("expected 4 durable checkpoints saved, got %d", res1.CheckpointsSaved)
	}

	// Record hash of outputs/panel.svg produced before interruption
	panelRecBefore, err := ws.Store.GetActiveTaskExecution("s24-proj", "panels/build/export_panel")
	if err != nil || panelRecBefore == nil || len(panelRecBefore.Outputs) == 0 {
		t.Fatalf("expected panels/build/export_panel active record before crash, err=%v", err)
	}
	panelSHA1 := panelRecBefore.Outputs[0].SHA256
	panelVer1 := panelRecBefore.Version

	// Close workspace completely to simulate process termination / restart
	_ = ws.Close()

	// Reopen from disk
	ws2, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("reopen workspace: %v", err)
	}
	defer ws2.Close()

	// Recover & reconcile
	recReport, err := ws2.RecoverAndReconcileRuns("s24-proj")
	if err != nil {
		t.Fatalf("RecoverAndReconcileRuns: %v", err)
	}
	if recReport.VerifiedCheckpoints != 4 {
		t.Fatalf("expected 4 verified checkpoints after restart, got %d", recReport.VerifiedCheckpoints)
	}
	if len(recReport.ResumableRunIDs) != 1 || recReport.ResumableRunIDs[0] != "run-crash-001" {
		t.Fatalf("unexpected resumable runs: %+v", recReport.ResumableRunIDs)
	}

	// Resume from durable checkpoints
	res2, err := ResumeRun(context.Background(), ws2, "run-crash-001", ExecuteOptions{
		Approved: true,
	})
	if err != nil {
		t.Fatalf("ResumeRun failed: %v", err)
	}
	if res2.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("expected completed run after resume, got %s", res2.Run.Status)
	}
	if res2.SkippedVerifiedTasks != 4 {
		t.Fatalf("expected 4 verified tasks skipped on resume, got %d", res2.SkippedVerifiedTasks)
	}
	if len(res2.TaskResults) != 2 {
		t.Fatalf("expected only 2 remaining tasks executed on resume, got %d", len(res2.TaskResults))
	}

	// Verify previously completed panel artifact was NOT regenerated (version & hash identical)
	panelRecAfter, err := ws2.Store.GetActiveTaskExecution("s24-proj", "panels/build/export_panel")
	if err != nil || panelRecAfter == nil {
		t.Fatalf("missing panel record after resume: %v", err)
	}
	if panelRecAfter.Version != panelVer1 || panelRecAfter.Outputs[0].SHA256 != panelSHA1 {
		t.Fatalf("verified task was regenerated on resume! before v%d/%s after v%d/%s",
			panelVer1, panelSHA1, panelRecAfter.Version, panelRecAfter.Outputs[0].SHA256)
	}

	// Verify badge stage resumed seamlessly from restored canvas checkpoint (160x160!) and contains status_ring
	badgeRec, err := ws2.Store.GetActiveTaskExecution("s24-proj", "indicators/badge/export_badge")
	if err != nil || badgeRec == nil || len(badgeRec.Outputs) == 0 {
		t.Fatalf("missing badge output after resume: %v", err)
	}
	badgeBytes, err := os.ReadFile(filepath.Join(wsDir, filepath.FromSlash(badgeRec.Outputs[0].Path)))
	if err != nil {
		t.Fatalf("read badge svg: %v", err)
	}
	svgStr := string(badgeBytes)
	if !strings.Contains(svgStr, `viewBox="0 0 160 160"`) || !strings.Contains(svgStr, "status_ring") {
		t.Fatalf("resumed badge SVG did not preserve restored 160x160 canvas checkpoint or ring primitive: %s", svgStr[:min(300, len(svgStr))])
	}
}

func TestStage24ReconcileInFlightAndCorruptedArtifact(t *testing.T) {
	ws, wsDir := setupStage24TestWorkspace(t)
	defer ws.Close()

	// Complete first 3 tasks (panels/build)
	_, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		RunID:               "run-corrupt-002",
		Scope:               "full",
		Approved:            true,
		InterruptAfterTasks: 3,
	})
	if err != nil {
		t.Fatalf("initial run failed: %v", err)
	}

	// Simulate an in-flight task interrupted mid-execution and a corrupted artifact on disk
	if err := ws.Store.UpsertCheckpoint(TaskCheckpointRecord{
		RunID:     "run-corrupt-002",
		ProjectID: "s24-proj",
		TaskKey:   "indicators/badge/canvas",
		StageKey:  "indicators/badge",
		Status:    "running",
		Attempt:   1,
	}); err != nil {
		t.Fatal(err)
	}
	// Mark run itself as "running" to simulate hard SIGKILL
	_ = ws.Store.UpdateRunStatus("run-corrupt-002", enginewf.StatusRunning, 3, 0, "")

	// Tamper with panels/build/export_panel active artifact on disk
	panelRec, _ := ws.Store.GetActiveTaskExecution("s24-proj", "panels/build/export_panel")
	artAbs := filepath.Join(wsDir, filepath.FromSlash(panelRec.Outputs[0].Path))
	if err := os.WriteFile(artAbs, []byte("CORRUPTED_BY_POWER_LOSS"), 0o644); err != nil {
		t.Fatal(err)
	}

	recReport, err := ws.RecoverAndReconcileRuns("s24-proj")
	if err != nil {
		t.Fatalf("RecoverAndReconcileRuns: %v", err)
	}
	if recReport.RecoveredRuns != 1 {
		t.Fatalf("expected 1 recovered running run, got %d", recReport.RecoveredRuns)
	}
	if recReport.ReconciledForRetry != 2 {
		t.Fatalf("expected 2 reconciled tasks (1 hash mismatch + 1 in-flight), got %d (%v)", recReport.ReconciledForRetry, recReport.Details)
	}
	if recReport.VerifiedCheckpoints != 2 {
		t.Fatalf("expected 2 verified checkpoints (canvas + frame), got %d", recReport.VerifiedCheckpoints)
	}

	// Resume must re-run corrupted export_panel (reusing restored frame checkpoint!) + all 3 badge tasks
	res2, err := ResumeRun(context.Background(), ws, "run-corrupt-002", ExecuteOptions{
		Approved:          true,
		SupersedeApproved: true,
	})
	if err != nil {
		t.Fatalf("ResumeRun after corruption failed: %v", err)
	}
	if res2.SkippedVerifiedTasks != 2 {
		t.Fatalf("expected 2 intact prefix tasks skipped, got %d", res2.SkippedVerifiedTasks)
	}
	if res2.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("expected completed status, got %s", res2.Run.Status)
	}
	// Verify healed panel SVG is valid SVG again!
	healedRec, _ := ws.Store.GetActiveTaskExecution("s24-proj", "panels/build/export_panel")
	healedBytes, err := os.ReadFile(filepath.Join(wsDir, filepath.FromSlash(healedRec.Outputs[0].Path)))
	if err != nil || !strings.Contains(string(healedBytes), "<svg") || !strings.Contains(string(healedBytes), "panel_frame") {
		t.Fatalf("healed panel artifact invalid after recovery resume: err=%v", err)
	}
}

func TestStage24PlanImpactDryRunAndSupersedeDetection(t *testing.T) {
	ws, wsDir := setupStage24TestWorkspace(t)
	defer ws.Close()

	// 1. Before any execution: all 6 tasks should be "create", zero workspace mutation
	imp1, err := PlanImpact(ws, ImpactOptions{Scope: "full"})
	if err != nil {
		t.Fatalf("PlanImpact initial: %v", err)
	}
	if len(imp1.TasksToCreate) != 6 || len(imp1.TasksToUpdate) != 0 || len(imp1.TasksUnchanged) != 0 {
		t.Fatalf("expected 6 create / 0 update / 0 unchanged, got %d / %d / %d", len(imp1.TasksToCreate), len(imp1.TasksToUpdate), len(imp1.TasksUnchanged))
	}
	if !imp1.ApprovalRequired {
		t.Fatalf("expected ApprovalRequired=true")
	}
	if len(imp1.OutputsToRegenerate) != 2 {
		t.Fatalf("expected 2 outputs to create, got %v", imp1.OutputsToRegenerate)
	}

	// Execute full project
	if _, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Approved: true}); err != nil {
		t.Fatalf("ExecuteWorkspace: %v", err)
	}

	// 2. Immediately after full run: all 6 tasks should be "unchanged", with historical timing evidence!
	imp2, err := PlanImpact(ws, ImpactOptions{Scope: "full"})
	if err != nil {
		t.Fatalf("PlanImpact after run: %v", err)
	}
	if len(imp2.TasksUnchanged) != 6 {
		t.Fatalf("expected 6 unchanged tasks after clean run, got %d (updates=%d)", len(imp2.TasksUnchanged), len(imp2.TasksToUpdate))
	}
	if !strings.Contains(imp2.EstimationBasis, "historical SQLite checkpoint timings") {
		t.Fatalf("expected historical timing basis, got %q", imp2.EstimationBasis)
	}

	// 3. Revise badge script (change ring width) and plan impact for subproject:indicators
	badgePath := filepath.Join(wsDir, "scripts", "badge.yaml")
	rawBadge, _ := os.ReadFile(badgePath)
	updatedBadge := strings.Replace(string(rawBadge), "width: 110", "width: 126", 1)
	if err := os.WriteFile(badgePath, []byte(updatedBadge), 0o644); err != nil {
		t.Fatal(err)
	}

	imp3, err := PlanImpact(ws, ImpactOptions{Scope: "subproject:indicators"})
	if err != nil {
		t.Fatalf("PlanImpact after edit: %v", err)
	}
	if len(imp3.TasksToUpdate) < 1 {
		t.Fatalf("expected at least 1 task to update (ring), got 0")
	}
	if !imp3.SupersedeApprovalRequired || len(imp3.ApprovedArtifactsSuperseded) == 0 {
		t.Fatalf("expected SupersedeApprovalRequired=true when updating approved tasks, got %+v", imp3)
	}
	if imp3.EstimatedDurationMs <= 0 {
		t.Fatalf("expected positive historical duration estimate, got %d", imp3.EstimatedDurationMs)
	}
}
