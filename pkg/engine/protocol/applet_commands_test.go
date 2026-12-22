package protocol

import (
	"encoding/json"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/applets"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
)

func TestAppletProtocolCommandsAndUndoRedo(t *testing.T) {
	_, _ = Dispatch("Scene.Reset", nil)

	rawList, err := Dispatch("Applet.List", nil)
	if err != nil {
		t.Fatalf("Applet.List failed: %v", err)
	}
	var listResp struct {
		SchemaVersion string                   `json:"schemaVersion"`
		Applets       []applets.AppletManifest `json:"applets"`
	}
	if err := json.Unmarshal(rawList, &listResp); err != nil || len(listResp.Applets) == 0 {
		t.Fatalf("unexpected Applet.List response: err=%v body=%s", err, rawList)
	}

	rawGet, err := Dispatch("Applet.Get", []byte(`{"id":"cpu-server-status"}`))
	if err != nil {
		t.Fatalf("Applet.Get failed: %v", err)
	}
	if !json.Valid(rawGet) {
		t.Fatalf("invalid JSON from Applet.Get")
	}

	rawVal, err := Dispatch("Applet.Validate", []byte(`{"id":"cpu-server-status","params":{"cpuPercent":55,"serverName":"EDGE-1"}}`))
	if err != nil {
		t.Fatalf("Applet.Validate failed: %v", err)
	}
	if !json.Valid(rawVal) {
		t.Fatalf("invalid JSON from Applet.Validate")
	}

	if _, badErr := Dispatch("Applet.Validate", []byte(`{"id":"cpu-server-status","params":{"cpuPercent":150}}`)); badErr == nil {
		t.Fatalf("expected validation failure for cpuPercent=150")
	}

	rawInvoke, err := Dispatch("Applet.Invoke", []byte(`{
		"appletId": "cpu-server-status",
		"mode": "create",
		"instanceName": "proto-cpu-1",
		"resizeCanvas": true,
		"compileSvg": true,
		"params": {"cpuPercent": 64, "serverName": "PROTO-SRV", "width": 260, "height": 260}
	}`))
	if err != nil {
		t.Fatalf("Applet.Invoke create failed: %v", err)
	}
	var invResp struct {
		Result   applets.InvokeResult `json:"result"`
		Snapshot scene.Snapshot       `json:"snapshot"`
		Revision int64                `json:"revision"`
	}
	if err := json.Unmarshal(rawInvoke, &invResp); err != nil {
		t.Fatalf("decoding Applet.Invoke response: %v", err)
	}
	if invResp.Result.Operation != "created" || len(invResp.Snapshot.Groups) != 1 || invResp.Result.SVG == "" {
		t.Fatalf("unexpected Applet.Invoke create result: %+v", invResp.Result)
	}

	// Undo removes the created applet group atomically
	rawUndo, err := Dispatch("History.Undo", nil)
	if err != nil {
		t.Fatalf("History.Undo failed: %v", err)
	}
	var undoSnap struct {
		Snapshot scene.Snapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(rawUndo, &undoSnap)
	if len(undoSnap.Snapshot.Groups) != 0 {
		t.Fatalf("expected 0 groups after History.Undo, got %d", len(undoSnap.Snapshot.Groups))
	}

	// Redo restores the created applet group atomically
	rawRedo, err := Dispatch("History.Redo", nil)
	if err != nil {
		t.Fatalf("History.Redo failed: %v", err)
	}
	var redoSnap struct {
		Snapshot scene.Snapshot `json:"snapshot"`
	}
	_ = json.Unmarshal(rawRedo, &redoSnap)
	if len(redoSnap.Snapshot.Groups) != 1 {
		t.Fatalf("expected 1 group after History.Redo, got %d", len(redoSnap.Snapshot.Groups))
	}

	// RunAtomic recovers safely from panic without leaving history suppressed and restores selection
	cardID := invResp.Result.ObjectIDs["card"]
	_, _ = activeScene.SetSelection(scene.SelectionNode, scene.StringID(cardID))
	func() {
		defer func() { _ = recover() }()
		_ = activeScene.RunAtomic(func() error {
			activeScene.CreateNode(scene.Node{Name: "transient", Shape: "rect", X: 10, Y: 10, Width: 20, Height: 20}, nil, false)
			panic("boom")
		})
	}()
	if sel := activeScene.GetSelection(); sel.Type != scene.SelectionNode || string(sel.ID) != cardID {
		t.Fatalf("expected RunAtomic panic rollback to restore selection %s, got %+v", cardID, sel)
	}
	if _, err := activeScene.SetGroupPropertyMapping(invResp.Result.GroupID, scene.GroupPropertyMapping{
		Alias:   "cpu",
		Label:   "CPU Updated",
		Type:    "number",
		Default: 50.0,
		Targets: []scene.GroupTargetBinding{{MemberType: scene.SelectionLite, MemberID: scene.StringID(invResp.Result.ObjectIDs["gauge"]), Property: "value"}},
	}); err != nil {
		t.Fatalf("expected SetGroupPropertyMapping to succeed after RunAtomic panic: %v", err)
	}
}
