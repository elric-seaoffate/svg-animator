package workflow

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestSelectiveRerun_PreserveHistoryCompareAndRestore(t *testing.T) {
	ws := buildTestWorkflowWorkspace(t, false)

	// Initial full run (v1)
	res1, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Approved:      true,
		EngineVersion: "1.3.0-stage22",
	})
	if err != nil || res1.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("initial run failed: err=%v status=%+v", err, res1)
	}

	v1Inst, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1")
	if err != nil || v1Inst == nil {
		t.Fatalf("GetActiveTask inst-hex-1 v1: %v", err)
	}
	v1Bool, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/bool-union")
	if err != nil || v1Bool == nil {
		t.Fatalf("GetActiveTask bool-union v1: %v", err)
	}
	if len(v1Inst.Outputs) == 0 {
		t.Fatalf("expected v1 inst-hex-1 to write versioned output artifact")
	}
	v1ArtifactDiskPath := filepath.Join(ws.RootDir, filepath.FromSlash(v1Inst.Outputs[0].Path))
	if _, err := os.Stat(v1ArtifactDiskPath); err != nil {
		t.Fatalf("v1 artifact missing on disk: %v", err)
	}

	// Approved-artifact guard: rerun without SupersedeApproved must be rejected
	if _, err := ReviseAndRerun(context.Background(), ws, ExecuteOptions{
		Scope:             "task:widgets/instantiate-and-export/inst-hex-1",
		Approved:          true,
		SupersedeApproved: false,
		EngineVersion:     "1.3.0-stage22",
	}); err == nil {
		t.Fatalf("expected ReviseAndRerun without SupersedeApproved to reject replacing approved artifact")
	}

	// Selective rerun of ONLY inst-hex-1 with updated override & explicit supersede authorisation
	res2, err := ReviseAndRerun(context.Background(), ws, ExecuteOptions{
		Scope:             "task:widgets/instantiate-and-export/inst-hex-1",
		Approved:          true,
		SupersedeApproved: true,
		EngineVersion:     "1.3.0-stage22",
		ParamOverrides: map[string]any{
			"overrides": map[string]any{
				"label":     "CORE-99",
				"ringColor": "#ef4444",
			},
		},
	})
	if err != nil || res2.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("ReviseAndRerun failed: err=%v res=%+v", err, res2)
	}
	if res2.StaleMarked == 0 {
		t.Fatalf("expected downstream tasks (save-sva, export-dt-svg, etc.) to be marked stale")
	}

	// Verify v2 active, v1 still preserved on disk, and uninvolved task bool-union untouched at v1
	v2Inst, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1")
	if err != nil || v2Inst == nil || v2Inst.Version != 2 {
		t.Fatalf("expected inst-hex-1 active version 2, got %+v err=%v", v2Inst, err)
	}
	if _, err := os.Stat(v1ArtifactDiskPath); err != nil {
		t.Fatalf("v1 artifact was unexpectedly deleted on rerun: %v", err)
	}
	vAfterBool, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/bool-union")
	if err != nil || vAfterBool.Version != 1 || vAfterBool.ExecutionID != v1Bool.ExecutionID {
		t.Fatalf("uninvolved task bool-union should remain untouched at v1, got %+v", vAfterBool)
	}

	// Verify downstream export-dt-svg was marked stale
	dtSvgRec, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/export-dt-svg")
	if err != nil || dtSvgRec == nil || !dtSvgRec.Stale {
		t.Fatalf("expected downstream export-dt-svg to be marked stale, got %+v", dtSvgRec)
	}

	// Compare v1 vs v2
	diff, err := CompareTaskVersions(ws, "ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1", 1, 2)
	if err != nil {
		t.Fatalf("CompareTaskVersions: %v", err)
	}
	if !diff.OutputChanged || len(diff.ParamChanges) == 0 {
		t.Fatalf("expected output and param changes between v1 and v2, got %+v", diff)
	}

	// Restore v1 without deleting v2
	if _, err := RestoreTaskVersion(ws, "ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1", 1); err != nil {
		t.Fatalf("RestoreTaskVersion(v1): %v", err)
	}
	restored, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1")
	if err != nil || restored.Version != 1 {
		t.Fatalf("expected active version 1 after restore, got %+v", restored)
	}
	hist, err := ws.Store.GetTaskHistory("ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1")
	if err != nil || len(hist) != 2 {
		t.Fatalf("expected both v1 and v2 preserved in history, got len=%d err=%v", len(hist), err)
	}

	// Component-scoped rerun (component:network.hex-status-gauge) must execute inst-hex-1 -> v3
	res3, err := ReviseAndRerun(context.Background(), ws, ExecuteOptions{
		Scope:             "component:network.hex-status-gauge",
		Approved:          true,
		SupersedeApproved: true,
		EngineVersion:     "1.3.0-stage22",
	})
	if err != nil || res3.Run.Status != enginewf.StatusCompleted {
		t.Fatalf("component-scoped rerun failed: err=%v res=%+v", err, res3)
	}
	v3Inst, err := ws.Store.GetActiveTaskExecution("ws4-test-proj", "widgets/instantiate-and-export/inst-hex-1")
	if err != nil || v3Inst.Version != 3 {
		t.Fatalf("expected version 3 after component rerun, got %+v", v3Inst)
	}
}
