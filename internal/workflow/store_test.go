package workflow

import (
	"os"
	"path/filepath"
	"testing"

	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func TestWorkspaceLoadAssetVerificationAndMissingAsset(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "SciFi Workspace (v1)")
	ws, err := InitWorkspace(dir)
	if err != nil {
		t.Fatalf("InitWorkspace failed: %v", err)
	}
	defer ws.Close()

	ex := enginewf.BuiltinDiscoveryExamples()[0]
	if err := os.WriteFile(filepath.Join(dir, "master.yaml"), []byte(ex.MasterYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	for rel, content := range ex.ChildYAMLs {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Before placing router.svg, validation must report MISSING_ASSET
	loadedMissing, err := ws.LoadAndValidate()
	if err != nil {
		t.Fatalf("LoadAndValidate returned unexpected fatal error: %v", err)
	}
	if loadedMissing.Validation.Valid {
		t.Fatal("expected Valid=false when assets/router.svg is missing")
	}

	// 2. Write valid SVG icon into assets/router.svg and re-validate
	routerSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="32" r="24" fill="#38bdf8"/></svg>`)
	if err := os.WriteFile(filepath.Join(dir, "assets", "router.svg"), routerSVG, 0o644); err != nil {
		t.Fatal(err)
	}

	loadedOK, err := ws.LoadAndValidate()
	if err != nil {
		t.Fatalf("LoadAndValidate failed: %v", err)
	}
	if !loadedOK.Validation.Valid {
		t.Fatalf("expected Valid=true after adding router.svg, got errors: %+v", loadedOK.Validation.Errors)
	}
	if loadedOK.AssetHashes["router"] != enginewf.ContentSHA256(routerSVG) {
		t.Fatalf("asset SHA-256 mismatch: got %q", loadedOK.AssetHashes["router"])
	}

	revs, err := ws.Store.ListScriptRevisions(loadedOK.Master.Project.ID)
	if err != nil || len(revs) != 3 { // 1 master + 2 child scripts
		t.Fatalf("expected 3 immutable script revision snapshots, got %d (err=%v)", len(revs), err)
	}
}

func TestVersionedHistoryApprovedProtectionAndRestartRecovery(t *testing.T) {
	dir := t.TempDir()
	ws, err := InitWorkspace(dir)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	const projID = "scifi-netmon"
	const routerKey = "component-widgets/status-cards/router-widget"
	const menuKey = "main-menu/buttons/dashboard-btn"
	const animKey = "animations/flows/router-flow"

	if err := ws.Store.UpsertProject(enginewf.ProjectRecord{
		ProjectID:          projID,
		Name:               "Sci-Fi Network Monitor",
		WorkspacePath:      dir,
		MacroSchemaVersion: enginewf.SchemaVersion,
		MasterVersion:      "1.0.0",
		MasterSHA256:       "sha-master-1",
		ThemeName:          "fantasy-sci-fi",
		ThemeVersion:       "1.0.0",
	}); err != nil {
		t.Fatal(err)
	}

	// Write v1 artifact and record approved v1 execution
	artV1, err := ws.WriteVersionedArtifact("component-widgets", "status-cards", "router-widget", 1, "router.svg", []byte("<svg id='v1'/>"), "image/svg+xml")
	if err != nil {
		t.Fatalf("WriteVersionedArtifact v1: %v", err)
	}
	// Attempting to overwrite v1 file must fail
	if _, err := ws.WriteVersionedArtifact("component-widgets", "status-cards", "router-widget", 1, "router.svg", []byte("<svg id='tamper'/>"), "image/svg+xml"); err == nil {
		t.Fatal("expected WriteVersionedArtifact to refuse overwriting existing v1 artifact")
	}

	recV1, err := ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
		RunID:          "run-1",
		ProjectID:      projID,
		SubprojectID:   "component-widgets",
		StageID:        "status-cards",
		TaskID:         "router-widget",
		TaskKey:        routerKey,
		Skill:          "export.svg",
		ScriptVersion:  "1.0.0",
		ScriptSHA256:   "sha-child-1",
		ResolvedParams: map[string]any{"width": 320.0},
		ThemeVersion:   "1.0.0",
		AssetVersions:  map[string]string{"router": "1.0.0@abc"},
		EngineVersion:  "1.3.0",
		Status:         enginewf.StatusCompleted,
		Outputs:        []enginewf.ArtifactRecord{artV1},
		Approved:       true,
	}, true)
	if err != nil || recV1.Version != 1 || !recV1.Active {
		t.Fatalf("RecordTaskExecution v1 failed: rec=%+v err=%v", recV1, err)
	}

	// Record unrelated menu button and downstream router-flow animation
	_, _ = ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
		RunID: "run-1", ProjectID: projID, SubprojectID: "main-menu", StageID: "buttons", TaskID: "dashboard-btn",
		TaskKey: menuKey, Skill: "export.svg", Status: enginewf.StatusCompleted, Approved: true,
	}, true)
	_, _ = ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
		RunID: "run-1", ProjectID: projID, SubprojectID: "animations", StageID: "flows", TaskID: "router-flow",
		TaskKey: animKey, Skill: "flow.create", Status: enginewf.StatusCompleted, Approved: true,
	}, true)

	// Silently replacing an approved active version without supersedeApproved=true must fail!
	artV2, err := ws.WriteVersionedArtifact("component-widgets", "status-cards", "router-widget", 2, "router.svg", []byte("<svg id='v2'/>"), "image/svg+xml")
	if err != nil {
		t.Fatalf("WriteVersionedArtifact v2: %v", err)
	}
	if _, err := ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
		RunID: "run-2", ProjectID: projID, SubprojectID: "component-widgets", StageID: "status-cards", TaskID: "router-widget",
		TaskKey: routerKey, Skill: "export.svg", Status: enginewf.StatusCompleted, Outputs: []enginewf.ArtifactRecord{artV2},
	}, true); err == nil {
		t.Fatal("expected refusal when attempting to silently replace an approved active artifact without explicit authorisation")
	}

	// With explicit supersedeApproved=true, v2 becomes active while v1 remains preserved!
	recV2, err := ws.Store.RecordTaskExecution(enginewf.TaskExecutionRecord{
		RunID: "run-2", ProjectID: projID, SubprojectID: "component-widgets", StageID: "status-cards", TaskID: "router-widget",
		TaskKey: routerKey, Skill: "export.svg", ScriptVersion: "1.1.0", ResolvedParams: map[string]any{"width": 400.0},
		Status: enginewf.StatusCompleted, Outputs: []enginewf.ArtifactRecord{artV2},
	}, true, true)
	if err != nil || recV2.Version != 2 || !recV2.Active {
		t.Fatalf("authorized supersede v2 failed: rec=%+v err=%v", recV2, err)
	}

	// Mark only downstream dependent task as stale
	marked, err := ws.Store.MarkDownstreamStale(projID, []string{animKey}, "upstream router-widget updated to v2")
	if err != nil || marked != 1 {
		t.Fatalf("MarkDownstreamStale: marked=%d err=%v", marked, err)
	}

	// Close workspace cleanly to simulate full process shutdown & restart recovery
	if err := ws.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	wsReopened, err := InitWorkspace(dir)
	if err != nil {
		t.Fatalf("reopen InitWorkspace: %v", err)
	}
	defer wsReopened.Close()

	proj, err := wsReopened.Store.GetProject(projID)
	if err != nil || proj == nil || proj.ThemeName != "fantasy-sci-fi" || proj.MacroSchemaVersion != "1.0.0" {
		t.Fatalf("reopened project mismatch: %+v (err=%v)", proj, err)
	}

	hist, err := wsReopened.Store.GetTaskHistory(projID, routerKey)
	if err != nil || len(hist) != 2 {
		t.Fatalf("expected 2 preserved versions after restart, got %d (err=%v)", len(hist), err)
	}
	// Verify v1 physical output file still exists untouched on disk
	if rawV1, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(artV1.Path))); err != nil || string(rawV1) != "<svg id='v1'/>" {
		t.Fatalf("historical v1 artifact missing or altered: %q (%v)", string(rawV1), err)
	}

	// Verify downstream animKey is flagged stale while unrelated menuKey is NOT stale
	animActive, _ := wsReopened.Store.GetActiveTaskExecution(projID, animKey)
	menuActive, _ := wsReopened.Store.GetActiveTaskExecution(projID, menuKey)
	if animActive == nil || !animActive.Stale {
		t.Fatalf("expected downstream animKey to be stale after restart: %+v", animActive)
	}
	if menuActive == nil || menuActive.Stale {
		t.Fatalf("expected unrelated menuKey to remain clean/non-stale: %+v", menuActive)
	}

	// Restore previous version v1 and verify active pointer switches cleanly back to v1
	if err := wsReopened.Store.SetActiveVersion(projID, routerKey, 1); err != nil {
		t.Fatalf("SetActiveVersion(1): %v", err)
	}
	restored, err := wsReopened.Store.GetActiveTaskExecution(projID, routerKey)
	if err != nil || restored == nil || restored.Version != 1 || restored.Outputs[0].SHA256 != artV1.SHA256 {
		t.Fatalf("expected restored active version 1, got: %+v (err=%v)", restored, err)
	}
}
