package workflow

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestStage29Robustness_DBWF003_ClosedStoreNeverPanics(t *testing.T) {
	store, err := OpenStore(filepath.Join(t.TempDir(), "workflow.db"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if err := store.UpsertProject(enginewf.ProjectRecord{ProjectID: "p"}); err == nil {
		t.Error("expected error from UpsertProject on closed store")
	}
	if _, err := store.GetProject("p"); err == nil {
		t.Error("expected error from GetProject on closed store")
	}
	if _, err := store.ListScriptRevisions("p"); err == nil {
		t.Error("expected error from ListScriptRevisions on closed store")
	}
	if err := store.CreateRun(enginewf.ExecutionRunRecord{RunID: "r"}); err == nil {
		t.Error("expected error from CreateRun on closed store")
	}
	if _, err := store.GetRun("r"); err == nil {
		t.Error("expected error from GetRun on closed store")
	}
	if _, err := store.RecordTaskExecution(enginewf.TaskExecutionRecord{ProjectID: "p", TaskKey: "k"}, true); err == nil {
		t.Error("expected error from RecordTaskExecution on closed store")
	}
	if err := store.SetActiveVersion("p", "k", 1); err == nil {
		t.Error("expected error from SetActiveVersion on closed store")
	}
	if _, err := store.MarkDownstreamStale("p", []string{"k"}, "r"); err == nil {
		t.Error("expected error from MarkDownstreamStale on closed store")
	}
	if _, err := store.GetTaskHistory("p", "k"); err == nil {
		t.Error("expected error from GetTaskHistory on closed store")
	}
	if _, err := store.GetActiveTaskExecution("p", "k"); err == nil {
		t.Error("expected error from GetActiveTaskExecution on closed store")
	}
	if _, err := store.RecoverInterruptedRuns(); err == nil {
		t.Error("expected error from RecoverInterruptedRuns on closed store")
	}
	if err := store.UpsertCheckpoint(TaskCheckpointRecord{RunID: "r", TaskKey: "k"}); err == nil {
		t.Error("expected error from UpsertCheckpoint on closed store")
	}
	if _, err := store.ListRunCheckpoints("r"); err == nil {
		t.Error("expected error from ListRunCheckpoints on closed store")
	}
	if _, err := store.ListLatestRuns("p", 5); err == nil {
		t.Error("expected error from ListLatestRuns on closed store")
	}
	if _, ok := store.AverageTaskDurationMs("p", "k"); ok {
		t.Error("expected ok=false from AverageTaskDurationMs on closed store")
	}
	if _, err := store.ListAllActiveExecutions("p"); err == nil {
		t.Error("expected error from ListAllActiveExecutions on closed store")
	}
}

func TestStage29Robustness_DBWF005_DBWF018_ConcurrentWorkspaceAndLibrary(t *testing.T) {
	// 1. Concurrent ExecuteWorkspace on same workspace serialized cleanly without version collision
	wsDir := t.TempDir()
	ws1, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace 1: %v", err)
	}
	defer ws1.Close()
	ws2, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace 2: %v", err)
	}
	defer ws2.Close()

	master := `schemaVersion: "1.0.0"
project:
  id: "s29-conc"
  name: "Concurrency"
  version: "1.0.0"
subprojects:
  - id: "sub"
    name: "Sub"
    stages:
      - id: "stg"
        name: "Stg"
        scriptRef: "scripts/stg.yaml"
`
	child := `schemaVersion: "1.0.0"
id: "stg"
name: "Stg"
version: "1.0.0"
tasks:
  - id: "box"
    name: "Box"
    skill: "node.create"
    params:
      name: "r1"
      shape: "rounded"
      text: "Box"
      x: 50
      y: 50
      width: 80
      height: 40
  - id: "out"
    name: "Export"
    skill: "export.svg"
    dependsOn: ["box"]
    outputPath: "out.svg"
`
	_ = os.MkdirAll(filepath.Join(wsDir, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(master), 0o644)
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "stg.yaml"), []byte(child), 0o644)

	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, w := range []*Workspace{ws1, ws2} {
		wg.Add(1)
		go func(target *Workspace) {
			defer wg.Done()
			_, err := ExecuteWorkspace(context.Background(), target, ExecuteOptions{Approved: true, SupersedeApproved: true})
			errs <- err
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("DBWF-005 REGRESSION: concurrent ExecuteWorkspace failed: %v", err)
		}
	}
	hist, err := ws1.Store.GetTaskHistory("s29-conc", "sub/stg/out")
	if err != nil || len(hist) != 2 {
		t.Fatalf("expected 2 monotonic versions after 2 concurrent runs, got len=%d err=%v", len(hist), err)
	}

	// 2. DBWF-018 / SEC-014: Concurrent SharedLibraryStore.PublishComponent never clobbers index.json
	libRoot := t.TempDir()
	lib1, err := NewSharedLibraryStore(libRoot)
	if err != nil {
		t.Fatalf("NewSharedLibraryStore: %v", err)
	}
	lib2, _ := NewSharedLibraryStore(libRoot)
	var lwg sync.WaitGroup
	lerrs := make(chan error, 4)
	names := []string{"net.a", "net.b", "net.c", "net.d"}
	for i, qn := range names {
		lwg.Add(1)
		store := lib1
		if i%2 == 1 {
			store = lib2
		}
		go func(s *SharedLibraryStore, name string) {
			defer lwg.Done()
			_, perr := s.PublishComponent("core", "s29", scene.CompositeDef{
				QualifiedName: name,
				Name:          name,
				Version:       "1.0.0",
			}, true)
			lerrs <- perr
		}(store, qn)
	}
	lwg.Wait()
	close(lerrs)
	for err := range lerrs {
		if err != nil {
			t.Fatalf("DBWF-018 REGRESSION: concurrent PublishComponent failed: %v", err)
		}
	}
	meta, err := lib1.GetLibrary("core")
	if err != nil || len(meta.Components) != 4 {
		t.Fatalf("DBWF-018 REGRESSION: expected 4 published components in index.json, got %d (err=%v)", len(meta.Components), err)
	}
}

func TestStage29Robustness_DBWF008_DBWF014_DBWF015_DBWF019_DBWF020(t *testing.T) {
	// 1. DBWF-015: RunController.waitOrCancel returns promptly when ctx cancels while paused
	rc := NewRunController()
	rc.Pause()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- rc.waitOrCancel(ctx)
	}()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("DBWF-015 expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("DBWF-015 REGRESSION: RunController.waitOrCancel hung after ctx.Cancel while paused")
	}

	// 2. DBWF-008: Unknown validation check fails, bounds_check fails out-of-bounds percentage (X=150 on 1280x720!), contrast_min fails low-contrast
	sc := scene.NewScene()
	sc.SetCanvas(scene.CanvasConfig{Width: 1280, Height: 720, BgColor: "#000000"})
	sc.CreateNode(scene.Node{Name: "oob", X: 150, Y: 50, TextColor: "#050505", FillColor: "#000000"}, nil, false)
	if _, err := runPostTaskValidations([]enginewf.ValidationCheck{{Type: "unknown_check"}}, sc, nil, nil); err == nil {
		t.Fatal("DBWF-008 REGRESSION: unknown validation check silently passed")
	}
	if _, err := runPostTaskValidations([]enginewf.ValidationCheck{{Type: "bounds_check"}}, sc, nil, nil); err == nil {
		t.Fatal("DBWF-008 REGRESSION: bounds_check passed an out-of-bounds node")
	}
	if _, err := runPostTaskValidations([]enginewf.ValidationCheck{{Type: "contrast_min", Params: map[string]any{"minRatio": 4.5}}}, sc, nil, nil); err == nil {
		t.Fatal("DBWF-008 REGRESSION: contrast_min passed a near-black-on-black node")
	}

	// 3. DBWF-014: evaluateCondition supports CondIn / CondNotIn
	theme := enginewf.ThemeConfig{Name: "dark-ops"}
	if !evaluateCondition(enginewf.ConditionSpec{Field: "theme.name", Operator: enginewf.CondIn, Value: []any{"light", "dark-ops"}}, theme, nil, nil) {
		t.Fatal("DBWF-014 REGRESSION: CondIn returned false for matching member")
	}
	if evaluateCondition(enginewf.ConditionSpec{Field: "theme.name", Operator: enginewf.CondNotIn, Value: []any{"dark-ops"}}, theme, nil, nil) {
		t.Fatal("DBWF-014 REGRESSION: CondNotIn returned true for matching member")
	}

	// 4. DBWF-019: ListWorkspaceComponents sorts SemVer numerically (1.10.0 > 1.9.0)
	ws, err := InitWorkspace(t.TempDir())
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()
	if _, err := ws.SaveComponent(scene.CompositeDef{QualifiedName: "net.badge", Name: "badge", Version: "1.9.0"}); err != nil {
		t.Fatalf("SaveComponent 1.9.0: %v", err)
	}
	if _, err := ws.SaveComponent(scene.CompositeDef{QualifiedName: "net.badge", Name: "badge", Version: "1.10.0"}); err != nil {
		t.Fatalf("SaveComponent 1.10.0: %v", err)
	}
	latest, ok := ws.LoadComponent("net.badge", "")
	if !ok || latest.Version != "1.10.0" {
		t.Fatalf("DBWF-019 REGRESSION: expected latest version 1.10.0, got %q (ok=%v)", latest.Version, ok)
	}

	// 5. DBWF-020: matte frame renders distinct pixels from walnut
	mattePNG, err := renderMiteredFramePNGPureGo(120, 80, "matte", 16, 0.5)
	if err != nil {
		t.Fatalf("renderMiteredFramePNGPureGo(matte): %v", err)
	}
	walnutPNG, err := renderMiteredFramePNGPureGo(120, 80, "walnut", 16, 0.5)
	if err != nil {
		t.Fatalf("renderMiteredFramePNGPureGo(walnut): %v", err)
	}
	if bytes.Equal(mattePNG, walnutPNG) {
		t.Fatal("DBWF-020 REGRESSION: matte frame fell back identically to walnut palette")
	}
}

func TestStage29Robustness_DBWF011_SEC012_SymlinkRejection(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	// Create an outside PNG file and symlink it inside assets/slides/
	outsideDir := t.TempDir()
	pngBytes := []byte{
		0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4,
		0x89, 0x00, 0x00, 0x00, 0x0a, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0d, 0x0a, 0x2d, 0xb4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae,
		0x42, 0x60, 0x82,
	}
	outsidePNG := filepath.Join(outsideDir, "secret.png")
	_ = os.WriteFile(outsidePNG, pngBytes, 0o600)

	slideDir := filepath.Join(wsDir, "assets", "slides")
	_ = os.MkdirAll(slideDir, 0o755)
	if err := os.Symlink(outsidePNG, filepath.Join(slideDir, "leak.png")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	// ReadRegularFileSafe must also reject intermediate directory symlinks
	linkDir := filepath.Join(wsDir, "linked_sub")
	_ = os.Symlink(outsideDir, linkDir)
	if _, err := ReadRegularFileSafe(wsDir, filepath.Join(linkDir, "secret.png")); err == nil {
		t.Fatal("SEC-012 REGRESSION: ReadRegularFileSafe followed intermediate directory symlink")
	}

	// slideshow.build must skip/reject symlinked slide image -> NO_IMAGES error
	master := `schemaVersion: "1.0.0"
project:
  id: "s29-sym"
  name: "Symlink"
  version: "1.0.0"
subprojects:
  - id: "sub"
    name: "Sub"
    stages:
      - id: "stg"
        name: "Stg"
        scriptRef: "scripts/stg.yaml"
`
	child := `schemaVersion: "1.0.0"
id: "stg"
name: "Stg"
version: "1.0.0"
tasks:
  - id: "mk"
    name: "Make"
    skill: "slideshow.build"
    params:
      imageDir: "assets/slides"
      exportSvgSlides: true
      exportMp4: false
`
	_ = os.MkdirAll(filepath.Join(wsDir, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(master), 0o644)
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "stg.yaml"), []byte(child), 0o644)

	_, err = ExecuteWorkspace(context.Background(), ws, ExecuteOptions{Approved: true})
	if err == nil || !strings.Contains(err.Error(), "NO_IMAGES") {
		t.Fatalf("DBWF-011 REGRESSION: expected NO_IMAGES when only symlink exists in imageDir, got err=%v", err)
	}
}

func TestStage29Robustness_DBWF006_BatchUpdateRollbackOnSwapError(t *testing.T) {
	wsDir := t.TempDir()
	ws, err := InitWorkspace(wsDir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	origMaster := `schemaVersion: "1.0.0"
project:
  id: "s29-rb"
  name: "Rollback Original"
  version: "1.0.0"
subprojects:
  - id: "sub"
    name: "Sub"
    stages:
      - id: "stg"
        name: "Stg"
        scriptRef: "scripts/stg.yaml"
`
	origChild := `schemaVersion: "1.0.0"
id: "stg"
name: "Stg"
version: "1.0.0"
tasks:
  - id: "box"
    name: "Box"
    skill: "node.create"
    params:
      name: "r1"
      shape: "rounded"
      text: "Box"
      x: 50
      y: 50
      width: 40
      height: 20
`
	_ = os.MkdirAll(filepath.Join(wsDir, "scripts"), 0o755)
	_ = os.WriteFile(filepath.Join(wsDir, "master.yaml"), []byte(origMaster), 0o644)
	_ = os.WriteFile(filepath.Join(wsDir, "scripts", "stg.yaml"), []byte(origChild), 0o644)

	// Place a directory at live workspace path "scripts/z-conflict.yaml" so staging succeeds
	// (copyDirIfExists skips dirs vs staged file) or live swap fails after master.yaml is swapped!
	conflictDir := filepath.Join(wsDir, "scripts", "z-conflict.yaml")
	_ = os.MkdirAll(conflictDir, 0o755)

	newMaster := strings.Replace(origMaster, "Rollback Original", "Rollback Updated", 1)
	_, err = ApplyAtomicScriptBatch(ws, BatchScriptUpdateRequest{
		MasterScript: &newMaster,
		ChildScripts: map[string]string{
			"scripts/z-conflict.yaml": origChild,
		},
	})
	if err == nil {
		t.Fatal("expected ApplyAtomicScriptBatch to fail when target path is an existing directory")
	}

	gotMaster, _ := os.ReadFile(filepath.Join(wsDir, "master.yaml"))
	if string(gotMaster) != origMaster {
		t.Fatalf("DBWF-006 REGRESSION: master.yaml was not rolled back after mid-batch swap error!\nGot:\n%s", string(gotMaster))
	}
}
