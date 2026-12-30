package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage36A1_CSEC01_BackslashProtectedDBPathBlockedOnLinux(t *testing.T) {
	cases := []string{
		`.\workflow.db`,
		`.\workflow.db-wal`,
		`.\workflow.db-shm`,
		`a\..\workflow.db`,
		`sub\workflow.db.bak`,
		`workflow.db.`,
		`workflow.db `,
	}
	for _, p := range cases {
		if !IsProtectedWorkflowDBPath(p) {
			t.Fatalf("C-SEC-01 regression: IsProtectedWorkflowDBPath(%q) returned false", p)
		}
	}
	if IsProtectedWorkflowDBPath("outputs/sub/stage/task/v1/widget.svg") {
		t.Fatalf("legitimate artifact path falsely flagged as protected DB path")
	}
}

func TestStage36A1_DHIGH01_WindowsReservedDeviceNamesAndTrailingDotBypassRejected(t *testing.T) {
	base := t.TempDir()
	badPaths := []string{
		"outputs./pwn.svg",
		"outputs /pwn.svg",
		"components./evil.json",
		"checkpoints./run/x.json",
		"CON.svg",
		"sub/NUL.json",
		"sub/PRN.yaml",
		"COM1.txt",
		"LPT9.svg",
		"icon.svg:stream",
		"file.svg.",
		"file.svg ",
	}
	for _, p := range badPaths {
		if _, err := ResolveSandboxedSubpath(base, p); err == nil {
			t.Fatalf("D-HIGH-01 regression: ResolveSandboxedSubpath accepted unsafe path %q", p)
		}
		if enginewf.IsSafeRelativePath(p) {
			t.Fatalf("D-HIGH-01 regression: IsSafeRelativePath accepted unsafe path %q", p)
		}
	}
	for _, badSlug := range []string{"CON", "NUL", "COM1", "LPT1", "proj."} {
		if err := ValidateProjectSlug(badSlug); err == nil {
			t.Fatalf("D-HIGH-01 regression: ValidateProjectSlug accepted unsafe slug %q", badSlug)
		}
	}
	// Positive checks
	if _, err := ResolveSandboxedSubpath(base, "scripts/stage1.yaml"); err != nil {
		t.Fatalf("legitimate relative path rejected: %v", err)
	}
	if err := ValidateProjectSlug("demo-project_01"); err != nil {
		t.Fatalf("legitimate project slug rejected: %v", err)
	}
}

func TestStage36A1_CSEC03_CSEC04_FinalFailureRollbackAndMissingCheckpointRecovery(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	// Write a workflow with failurePolicy=continue where task2 mutates scene then fails post-validation (maxRetries=0),
	// and task3 exports SVG. Verify task2's dirty mutation is rolled back before task3 runs!
	masterYAML := `
schemaVersion: "1.0.0"
failurePolicy: "continue"
project:
  id: "rollback-test"
  name: "Rollback Test"
  version: "1.0.0"
subprojects:
  - id: "sub1"
    name: "Sub 1"
    stages:
      - id: "stg1"
        name: "Stage 1"
        scriptRef: "scripts/stg1.yaml"
`
	childYAML := `
schemaVersion: "1.0.0"
id: "stg1-script"
name: "Stage 1 Script"
version: "1.0.0"
tasks:
  - id: "t1-canvas"
    name: "Setup Canvas"
    skill: "canvas.configure"
    params:
      width: 240
      height: 120
      bgColor: "#0f172a"
  - id: "t2-fail-mutate"
    name: "Mutate Then Fail Validation"
    skill: "node.create"
    dependsOn: ["t1-canvas"]
    params:
      name: "DIRTY_SHOULD_ROLLBACK"
      shape: "rect"
      x: 50
      y: 50
      width: 80
      height: 40
      text: "DIRTY_MARKER"
    validations:
      - type: "object_count_min"
        params:
          min: 99
  - id: "t3-export"
    name: "Export Clean SVG"
    skill: "export.svg"
    dependsOn: ["t1-canvas"]
    outputPath: "clean.svg"
`
	if err := os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(masterYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsDir, "scripts", "stg1.yaml"), []byte(childYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		MaxRetries: 0,
	})
	if res == nil {
		t.Fatalf("expected non-nil ExecuteResult (err=%v)", err)
	}

	// Also verify C-04 / C-SEC-03 under retries (MaxRetries: 1): neither retry attempt nor final failure leaks DIRTY_MARKER.
	resRetry, errRetry := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		MaxRetries: 1,
	})
	if resRetry == nil {
		t.Fatalf("expected non-nil ExecuteResult with retries (err=%v)", errRetry)
	}
	for _, tr := range resRetry.TaskResults {
		if tr.TaskID == "t2-fail-mutate" && tr.Status != enginewf.StatusFailed {
			t.Fatalf("expected t2-fail-mutate to fail under MaxRetries=1, got %s", tr.Status)
		}
	}

	// Verify t3-export produced clean.svg WITHOUT DIRTY_MARKER from failed t2-fail-mutate!
	var exportedPath string
	for _, tr := range res.TaskResults {
		if tr.TaskID == "t2-fail-mutate" {
			if tr.Status != enginewf.StatusFailed {
				t.Fatalf("expected t2-fail-mutate to fail validation, got %s", tr.Status)
			}
			if len(tr.Outputs) != 0 {
				t.Fatalf("C-SEC-03 regression: failed task recorded unvalidated outputs: %+v", tr.Outputs)
			}
		}
		if tr.TaskID == "t3-export" && len(tr.Outputs) > 0 {
			exportedPath = tr.Outputs[0].Path
		}
	}
	if exportedPath == "" {
		t.Fatalf("expected t3-export to produce clean.svg under failurePolicy=continue")
	}
	svgBytes, readErr := ReadRegularFileSafe(wsDir, filepath.Join(wsDir, filepath.FromSlash(exportedPath)))
	if readErr != nil {
		t.Fatalf("reading clean.svg: %v", readErr)
	}
	if strings.Contains(string(svgBytes), "DIRTY_MARKER") || strings.Contains(string(svgBytes), "DIRTY_SHOULD_ROLLBACK") {
		t.Fatalf("C-SEC-03 regression: failed task mutated scene and leaked into downstream task SVG:\n%s", string(svgBytes))
	}

	// C-SEC-07: SaveStageCheckpoint must reject traversal runID BEFORE creating directories outside checkpoints/
	st := newStageRuntimeState()
	if _, cpErr := SaveStageCheckpoint(ws, "../../outside-escape", "sub1/stg1", "t1", st); cpErr == nil {
		t.Fatalf("C-SEC-07 regression: SaveStageCheckpoint allowed traversal runID")
	}
	if _, statErr := os.Stat(filepath.Join(wsDir, "..", "outside-escape")); !os.IsNotExist(statErr) {
		t.Fatalf("C-SEC-07 regression: traversal directory created outside workspace")
	}

	// C-SEC-04: A "completed" checkpoint with empty SceneCheckpointPath must be reconciled to needs_retry
	if err := ws.Store.UpsertCheckpoint(TaskCheckpointRecord{
		RunID:               res.Run.RunID,
		ProjectID:           "rollback-test",
		TaskKey:             "sub1/stg1/t1-canvas",
		StageKey:            "sub1/stg1",
		Status:              "completed",
		SceneCheckpointPath: "",
	}); err != nil {
		t.Fatal(err)
	}
	recRep, err := ws.RecoverAndReconcileRuns("rollback-test")
	if err != nil {
		t.Fatal(err)
	}
	if recRep.ReconciledForRetry == 0 {
		t.Fatalf("C-SEC-04 regression: completed checkpoint with empty SceneCheckpointPath was not reconciled to needs_retry")
	}
}

func TestStage36A1_CSEC05_OpenExistingWorkspaceDoesNotCreateDirectories(t *testing.T) {
	root := t.TempDir()
	ghostDir := filepath.Join(root, "does-not-exist")
	if ws, err := OpenExistingWorkspace(ghostDir); err == nil {
		ws.Close()
		t.Fatalf("C-SEC-05 regression: OpenExistingWorkspace succeeded on nonexistent project")
	}
	if _, statErr := os.Stat(ghostDir); !os.IsNotExist(statErr) {
		t.Fatalf("C-SEC-05 regression: OpenExistingWorkspace created directory on disk")
	}
}

func TestStage36A1_ADV_B04_LockCanonicalDirContextRespectsCancellation(t *testing.T) {
	dir := t.TempDir()
	unlock, err := LockCanonicalDirContext(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if _, err := LockCanonicalDirContext(ctx, dir); err == nil {
		t.Fatalf("expected LockCanonicalDirContext to abort when context times out")
	}

	// MED-B-01: ExecuteWorkspace must also abort promptly when workspace is locked and ctx is cancelled.
	ws, werr := InitWorkspace(dir)
	if werr != nil {
		t.Fatal(werr)
	}
	defer ws.Close()
	ctx2, cancel2 := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel2()
	if _, err := ExecuteWorkspace(ctx2, ws, ExecuteOptions{}); err == nil {
		t.Fatalf("MED-B-01 regression: ExecuteWorkspace did not abort when ctx cancelled while locked")
	}
}

func TestStage36A1_PostReview_DAssureHigh01_Med01_SlideshowAndWin32SpaceBeforeDot(t *testing.T) {
	// D-ASSURE-MED-01: Space-before-dot reserved Windows device names ("CON .svg"), interior leading space, and "."
	wsDir := t.TempDir()
	for _, bad := range []string{"CON .svg", "sub/NUL .json", "COM1 .txt", "outputs/ pwn.svg", "."} {
		if _, err := ResolveSandboxedSubpath(wsDir, bad); err == nil {
			t.Fatalf("D-ASSURE-MED-01 regression: ResolveSandboxedSubpath accepted %q", bad)
		}
		if enginewf.IsSafeRelativePath(bad) {
			t.Fatalf("D-ASSURE-MED-01 regression: IsSafeRelativePath accepted %q", bad)
		}
	}

	// D-ASSURE-HIGH-01: slideshow.build rejects HLS playlist disguised as assets/evil.ogg
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if err := os.WriteFile(filepath.Join(wsDir, "assets", "evil.ogg"), []byte("#EXTM3U\n#EXTINF:1,\nfile:///etc/passwd\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := probeMediaDurationSec(context.Background(), "ffmpeg", filepath.Join(wsDir, "assets", "evil.ogg")); err == nil {
		t.Fatalf("D-ASSURE-HIGH-01 regression: probeMediaDurationSec accepted disguised HLS playlist")
	}
}
