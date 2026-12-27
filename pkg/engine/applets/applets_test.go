package applets

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
)

func TestDefaultRegistryAndManifestContract(t *testing.T) {
	reg := DefaultRegistry()
	list := reg.List()
	if len(list) == 0 {
		t.Fatalf("expected at least 1 built-in compiled Go applet")
	}
	m, ok := reg.Manifest("cpu-server-status")
	if !ok {
		t.Fatalf("cpu-server-status not found in DefaultRegistry")
	}
	if m.SchemaVersion != SchemaVersion || m.Version != "1.0.0" {
		t.Fatalf("unexpected manifest versions: schema=%q version=%q", m.SchemaVersion, m.Version)
	}
	if !m.Capabilities.SupportsCreate || !m.Capabilities.SupportsUpdate || !m.Capabilities.SupportsDTSafe || !m.Capabilities.SupportsWorkflow {
		t.Fatalf("expected full lifecycle capabilities, got %+v", m.Capabilities)
	}
	if len(m.MetricBindings) == 0 || m.MetricBindings[0].Parameter != "cpuPercent" {
		t.Fatalf("expected future DT metric binding for cpuPercent, got %+v", m.MetricBindings)
	}
}

func TestRegistryRegistrationGuards(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(nil); err == nil {
		t.Fatalf("expected error registering nil applet")
	}
	if err := reg.Register(NewCPUServerStatusApplet()); err != nil {
		t.Fatalf("unexpected register error: %v", err)
	}
	if err := reg.Register(NewCPUServerStatusApplet()); err == nil {
		t.Fatalf("expected duplicate registration to fail")
	}
}

func TestCPUServerStatusValidationBoundaries(t *testing.T) {
	reg := DefaultRegistry()

	// Valid baseline with defaults
	norm, err := reg.Validate("cpu-server-status", map[string]any{
		"cpuPercent": 78.5,
		"serverName": "node-edge-01",
		"accentColor": "#F5C542",
	})
	if err != nil {
		t.Fatalf("valid params rejected: %v", err)
	}
	if norm["accentColor"] != "#f5c542" {
		t.Fatalf("expected normalized lowercase hex color, got %v", norm["accentColor"])
	}

	cases := []struct {
		name     string
		params   map[string]any
		wantCode string
	}{
		{"unknown param", map[string]any{"bogus": 1}, ErrCodeInvalidParam},
		{"cpu over 100", map[string]any{"cpuPercent": 105.0}, ErrCodeOutOfRange},
		{"cpu negative", map[string]any{"cpuPercent": -1.0}, ErrCodeOutOfRange},
		{"crit <= warn", map[string]any{"warnThreshold": 80.0, "critThreshold": 80.0}, ErrCodeConstraint},
		{"empty serverName", map[string]any{"serverName": "   "}, ErrCodeInvalidParam},
		{"unsafe color", map[string]any{"bgColor": "url(https://evil.test/x)"}, ErrCodeInvalidParam},
		{"invalid theme", map[string]any{"theme": "neon-rainbow"}, ErrCodeInvalidParam},
		{"xss metricTopic", map[string]any{"metricTopic": "<script>alert(1)</script>"}, ErrCodeInvalidParam},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, verr := reg.Validate("cpu-server-status", tc.params)
			if verr == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
			var ae *AppletError
			if !errors.As(verr, &ae) || ae.Code != tc.wantCode {
				t.Fatalf("expected AppletError %s, got %v", tc.wantCode, verr)
			}
		})
	}
}

func TestCPUServerStatusLifecycleEditSaveAndDTCompatibility(t *testing.T) {
	reg := DefaultRegistry()
	sc := scene.NewScene()

	// 1. Create mode
	res, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "rack-srv-01",
		ResizeCanvas: true,
		CompileSVG:   true,
		DTSafe:       true,
		Params: map[string]any{
			"cpuPercent":    35.0,
			"serverName":    "KIWI-CORE",
			"warnThreshold": 70.0,
			"critThreshold": 90.0,
			"width":         260.0,
			"height":        260.0,
			"theme":         "dark-blue-gold",
			"animated":      true,
			"metricTopic":   "dt/kiwi-core/cpu/pct",
		},
	})
	if err != nil {
		t.Fatalf("create invoke failed: %v", err)
	}
	if res.Operation != "created" || res.Outputs["statusLevel"] != "normal" || res.Outputs["statusLabel"] != "NOMINAL" {
		t.Fatalf("unexpected create output: %+v", res)
	}
	if !strings.Contains(res.SVG, "KIWI-CORE") || !strings.Contains(res.SVG, "NOMINAL") || !strings.Contains(res.SVG, "35%") {
		t.Fatalf("compiled SVG missing expected card content:\n%s", res.SVG)
	}
	if !strings.Contains(res.SVG, "animation:") {
		t.Fatalf("expected animated perimeter CSS when animated=true")
	}

	// Duplicate create with same instance must fail
	if _, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "rack-srv-01",
	}); err == nil {
		t.Fatalf("expected conflict error on duplicate ModeCreate")
	}

	// Ordinary Studio editing compatibility: move or inspect created node directly
	cardID := scene.StringID(res.ObjectIDs["card"])
	cardNode := sc.GetNode(cardID)
	if cardNode == nil || cardNode.Shape != "rounded" {
		t.Fatalf("expected editable card node %q in scene", cardID)
	}

	// 2. Partial ModeUpdate -> omitting serverName/width/height/theme/thresholds/animated must preserve prior values
	updRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpdate,
		InstanceName: "rack-srv-01",
		CompileSVG:   true,
		DTSafe:       true,
		Params: map[string]any{
			"cpuPercent": 78.0,
			"animated":   false,
		},
	})
	if err != nil {
		t.Fatalf("update invoke failed: %v", err)
	}
	if updRes.Operation != "updated" || updRes.GroupID != res.GroupID {
		t.Fatalf("expected in-place update preserving groupId %s, got %+v", res.GroupID, updRes)
	}
	if updRes.Outputs["statusLevel"] != "warning" || updRes.Outputs["statusLabel"] != "WARNING" {
		t.Fatalf("expected warning transition, got %+v", updRes.Outputs)
	}
	if updRes.Outputs["serverName"] != "KIWI-CORE" || updRes.Outputs["width"] != 260.0 || updRes.Outputs["height"] != 260.0 || updRes.Outputs["warnThreshold"] != 70.0 || updRes.Outputs["critThreshold"] != 90.0 {
		t.Fatalf("partial ModeUpdate overwrote omitted parameters: %+v", updRes.Outputs)
	}
	if !strings.Contains(updRes.SVG, "WARNING") || !strings.Contains(updRes.SVG, "78%") || !strings.Contains(updRes.SVG, "KIWI-CORE") {
		t.Fatalf("updated SVG missing warning state or preserved serverName:\n%s", updRes.SVG)
	}
	for _, needle := range []string{`class="lite-gauge-track"`, `class="lite-payload lite-gauge-arc"`, `pathLength="100"`, `class="lite-gauge-value-text"`, `data-gauge-value="78"`, `lite-payload`, `data-lite-play="false"`} {
		if !strings.Contains(updRes.SVG, needle) {
			t.Fatalf("compiled SVG missing svg-widget runtime hook %s:\n%s", needle, updRes.SVG)
		}
	}

	// Malicious MetricBinding struct rejected
	if _, mbErr := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpdate,
		InstanceName: "rack-srv-01",
		MetricBinding: &RuntimeMetricBinding{
			Topic: "dt/<script>/cpu",
		},
	}); mbErr == nil {
		t.Fatalf("expected unsafe metricBinding.topic to be rejected")
	}

	// Update unknown instance must return TARGET_NOT_FOUND
	_, missErr := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpdate,
		InstanceName: "nonexistent-srv",
	})
	var ae *AppletError
	if !errors.As(missErr, &ae) || ae.Code != ErrCodeTargetNotFound {
		t.Fatalf("expected TARGET_NOT_FOUND, got %v", missErr)
	}

	// 3. Upsert critical transition (96%) + save/reload via .sva & Snapshot JSON
	critRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpsert,
		InstanceName: "rack-srv-01",
		CompileSVG:   true,
		DTSafe:       true,
		Params: map[string]any{
			"cpuPercent": 96.0,
			"serverName": "KIWI-CORE",
			"width":      260.0,
			"height":     260.0,
			"animated":   true,
		},
	})
	if err != nil || critRes.Outputs["statusLevel"] != "critical" {
		t.Fatalf("expected critical upsert, err=%v res=%+v", err, critRes)
	}

	// Widget package export & DT compatibility check
	zipBytes, err := scene.BuildWidgetPackageZip(sc, "kiwi-cpu-widget", critRes.SVG, "// runtime")
	if err != nil {
		t.Fatalf("BuildWidgetPackageZip failed: %v", err)
	}
	dtRep := scene.ValidateWidgetPackageDTCompatibility(zipBytes)
	if !dtRep.Compatible {
		t.Fatalf("expected DT compatible widget package, errors=%v", dtRep.Errors)
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil || len(zr.File) < 2 {
		t.Fatalf("invalid widget zip: err=%v files=%d", err, len(zr.File))
	}

	// .sva round-trip save/reload + subsequent update works seamlessly
	snap := sc.GetSnapshot()
	rawSnap, _ := json.Marshal(snap)
	proj, err := sva.BuildProjectFromStudioState("CPU Applet Test", "Stage 33", rawSnap)
	if err != nil {
		t.Fatalf("BuildProjectFromStudioState failed: %v", err)
	}
	svaBytes, err := sva.Encode(proj)
	if err != nil {
		t.Fatalf("sva.Encode failed: %v", err)
	}
	decoded, err := sva.Decode(svaBytes)
	if err != nil {
		t.Fatalf("sva.Decode failed: %v", err)
	}
	reloadedSnap := decoded.Scene.ToSnapshot()
	sc2 := scene.NewScene()
	sc2.SetFromSnapshot(reloadedSnap)
	afterReloadRes, err := reg.Invoke(sc2, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpdate,
		InstanceName: "rack-srv-01",
		CompileSVG:   true,
		Params: map[string]any{
			"cpuPercent": 15.0,
			"serverName": "KIWI-CORE",
		},
	})
	if err != nil || afterReloadRes.Operation != "updated" || afterReloadRes.Outputs["statusLabel"] != "NOMINAL" {
		t.Fatalf("expected in-place update after .sva reload, err=%v res=%+v", err, afterReloadRes)
	}
}

func TestStage34_PreviewIsolationAndOffCanvasDetection(t *testing.T) {
	reg := DefaultRegistry()
	sc := scene.NewScene()
	sc.SetCanvas(scene.CanvasConfig{Width: 400, Height: 300})
	sc.RecordHistory()
	revBefore := sc.Revision()

	// 1. Preview creation leaves active scene untouched
	prev, err := reg.Preview(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "prev-cpu-1",
		Params: map[string]any{
			"cpuPercent": 78.0,
			"serverName": "PREVIEW-HOST",
		},
	})
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}
	if prev.SVG == "" || !strings.Contains(prev.SVG, "PREVIEW-HOST") || !strings.Contains(prev.SVG, "WARNING") {
		t.Fatalf("expected rendered preview SVG containing host/WARNING, got %q", prev.SVG)
	}
	if prev.OffCanvas {
		t.Fatalf("expected centered 280x280 card on 400x300 canvas to fit on-canvas")
	}
	if sc.Revision() != revBefore || len(sc.GetAllGroups()) != 0 || len(sc.GetAllNodes()) != 0 || len(sc.GetLiteEffects()) != 0 {
		t.Fatalf("Preview mutated active scene! rev=%d->%d groups=%d nodes=%d lites=%d",
			revBefore, sc.Revision(), len(sc.GetAllGroups()), len(sc.GetAllNodes()), len(sc.GetLiteEffects()))
	}

	// 2. Left-edge & right/bottom-edge overflow detection on 1280x720 canvas (percentage bounds [0..100])
	scBig := scene.NewScene()
	scBig.SetCanvas(scene.CanvasConfig{Width: 1280, Height: 720})
	offLeft, err := reg.Preview(scBig, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "off-left",
		Params:       map[string]any{"x": 2.0, "width": 280.0, "height": 280.0},
	})
	if err != nil || !offLeft.OffCanvas || len(offLeft.Warnings) == 0 {
		t.Fatalf("expected left-edge overflow OffCanvas=true, got err=%v off=%v warnings=%v", err, offLeft.OffCanvas, offLeft.Warnings)
	}
	offRight, err := reg.Preview(scBig, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "off-right",
		Params:       map[string]any{"x": 98.0, "y": 98.0, "width": 280.0, "height": 280.0},
	})
	if err != nil || !offRight.OffCanvas || len(offRight.Warnings) == 0 {
		t.Fatalf("expected right/bottom-edge overflow OffCanvas=true on 1280x720, got err=%v off=%v warnings=%v", err, offRight.OffCanvas, offRight.Warnings)
	}

	// Compact <100px canvas centered placement (resizeCanvas=true -> 120x120 or compact gauge inside 80x80) must NOT false-positive
	scCompact := scene.NewScene()
	scCompact.SetCanvas(scene.CanvasConfig{Width: 80, Height: 80})
	compactPrev, err := reg.Preview(scCompact, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "compact-resize",
		ResizeCanvas: true,
		Params:       map[string]any{"x": 50.0, "y": 50.0, "width": 120.0, "height": 120.0},
	})
	if err != nil || compactPrev.OffCanvas {
		t.Fatalf("expected centered 120x120 ResizeCanvas preview on-canvas, got err=%v off=%v warnings=%v", err, compactPrev.OffCanvas, compactPrev.Warnings)
	}

	// 3. Partial update preview preserves omitted parameters from baseScene without mutating baseScene
	if _, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeCreate,
		InstanceName: "live-srv",
		Params: map[string]any{
			"cpuPercent": 35.0,
			"serverName": "PRESERVED-SRV",
		},
	}); err != nil {
		t.Fatalf("Invoke create failed: %v", err)
	}
	revAfterCreate := sc.Revision()
	updPrev, err := reg.Preview(sc, InvokeRequest{
		AppletID:     "cpu-server-status",
		Mode:         ModeUpdate,
		InstanceName: "live-srv",
		Params: map[string]any{
			"cpuPercent": 96.0,
		},
	})
	if err != nil {
		t.Fatalf("Update Preview failed: %v", err)
	}
	if !strings.Contains(updPrev.SVG, "PRESERVED-SRV") || !strings.Contains(updPrev.SVG, "CRITICAL") || !strings.Contains(updPrev.SVG, "96%") {
		t.Fatalf("update preview failed to preserve serverName or apply 96%% CRITICAL:\n%s", updPrev.SVG)
	}
	if sc.Revision() != revAfterCreate {
		t.Fatalf("update Preview mutated baseScene revision: %d -> %d", revAfterCreate, sc.Revision())
	}
	if !strings.Contains(sc.GetAllGroups()[0].Metadata["statusLabel"].(string), "NOMINAL") {
		t.Fatalf("baseScene live instance was mutated during Preview")
	}
}

func TestStage34_NetworkLinkStatusAppletLifecycleAndValidation(t *testing.T) {
	reg := DefaultRegistry()
	m, ok := reg.Manifest("network-link-status")
	if !ok || m.Category != "network" {
		t.Fatalf("network-link-status missing or wrong category: ok=%v m=%+v", ok, m)
	}

	// Invalid constraint: critThreshold <= warnThreshold
	if _, err := reg.Validate("network-link-status", map[string]any{"warnThreshold": 85.0, "critThreshold": 80.0}); err == nil {
		t.Fatalf("expected critThreshold <= warnThreshold to fail validation")
	}
	// Invalid state enum
	if _, err := reg.Validate("network-link-status", map[string]any{"linkState": "exploded"}); err == nil {
		t.Fatalf("expected invalid linkState enum to fail validation")
	}

	sc := scene.NewScene()
	res, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "network-link-status",
		Mode:         ModeCreate,
		InstanceName: "wan-uplink",
		ResizeCanvas: true,
		DTSafe:       true,
		CompileSVG:   true,
		Params: map[string]any{
			"linkName":           "WAN-FIBER-01",
			"linkState":          "online",
			"utilizationPercent": 42.0,
			"bandwidthLabel":     "25 Gbps",
		},
	})
	if err != nil {
		t.Fatalf("network-link-status create failed: %v", err)
	}
	if res.Outputs["statusLabel"] != "ONLINE" || !strings.Contains(res.SVG, "WAN-FIBER-01") || !strings.Contains(res.SVG, "25 Gbps") {
		t.Fatalf("unexpected network-link-status output/svg: %+v", res.Outputs)
	}

	// Partial update preserving linkName & bandwidthLabel while transitioning offline
	upd, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "network-link-status",
		Mode:         ModeUpdate,
		InstanceName: "wan-uplink",
		DTSafe:       true,
		CompileSVG:   true,
		Params: map[string]any{
			"linkState": "offline",
		},
	})
	if err != nil {
		t.Fatalf("network-link-status update failed: %v", err)
	}
	if upd.GroupID != res.GroupID || upd.Outputs["statusLabel"] != "OFFLINE" || upd.Outputs["linkName"] != "WAN-FIBER-01" {
		t.Fatalf("unexpected partial update result: %+v", upd)
	}
}

func TestStage34_ServerRackStatusAppletLifecycleAndSlotResizing(t *testing.T) {
	reg := DefaultRegistry()
	if _, ok := reg.Manifest("server-rack-status"); !ok {
		t.Fatalf("server-rack-status missing from DefaultRegistry")
	}

	// Invalid slotCount bounds & invalid slotStates
	if _, err := reg.Validate("server-rack-status", map[string]any{"slotCount": 12}); err == nil {
		t.Fatalf("expected slotCount=12 to fail validation")
	}
	if _, err := reg.Validate("server-rack-status", map[string]any{"slotStates": "ok,banana"}); err == nil {
		t.Fatalf("expected invalid slotStates token to fail validation")
	}

	sc := scene.NewScene()
	createRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "server-rack-status",
		Mode:         ModeCreate,
		InstanceName: "rack-core",
		ResizeCanvas: true,
		DTSafe:       true,
		CompileSVG:   true,
		Params: map[string]any{
			"rackId":             "RACK-CORE-1",
			"slotCount":          4,
			"slotStates":         "ok,warn,ok,ok",
			"overallLoadPercent": 61.0,
		},
	})
	if err != nil {
		t.Fatalf("server-rack-status create failed: %v", err)
	}
	if createRes.Outputs["statusLabel"] != "WARNING" || createRes.Outputs["warnSlots"] != 1 {
		t.Fatalf("expected WARNING with 1 warnSlot, got %+v", createRes.Outputs)
	}
	initialNodes := len(sc.GetAllNodes())

	// Grow 4 -> 6 slots with a critical blade
	growRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "server-rack-status",
		Mode:         ModeUpdate,
		InstanceName: "rack-core",
		DTSafe:       true,
		CompileSVG:   true,
		Params: map[string]any{
			"slotCount":  6,
			"slotStates": "ok,ok,crit,warn,ok,offline",
		},
	})
	if err != nil {
		t.Fatalf("server-rack-status grow failed: %v", err)
	}
	if growRes.GroupID != createRes.GroupID || growRes.Outputs["statusLabel"] != "CRITICAL" || len(sc.GetAllNodes()) != initialNodes+2 {
		t.Fatalf("unexpected grow state: nodes %d->%d out=%+v", initialNodes, len(sc.GetAllNodes()), growRes.Outputs)
	}

	// Shrink 6 -> 2 slots (all ok) -> obsolete slots pruned cleanly without orphans
	shrinkRes, err := reg.Invoke(sc, InvokeRequest{
		AppletID:     "server-rack-status",
		Mode:         ModeUpdate,
		InstanceName: "rack-core",
		DTSafe:       true,
		CompileSVG:   true,
		Params: map[string]any{
			"slotCount":  2,
			"slotStates": "ok,ok",
		},
	})
	if err != nil {
		t.Fatalf("server-rack-status shrink failed: %v", err)
	}
	if shrinkRes.Outputs["statusLabel"] != "NOMINAL" || len(sc.GetAllNodes()) != initialNodes-2 {
		t.Fatalf("expected obsolete slot nodes pruned (nodes=%d vs %d), out=%+v", len(sc.GetAllNodes()), initialNodes-2, shrinkRes.Outputs)
	}
	grp, ok := sc.GetGroup(shrinkRes.GroupID)
	if !ok || len(grp.Members) != 6 { // chassis + title + 2 slots + badge + tracer
		t.Fatalf("expected 6 remaining group members after shrink, got %+v", grp.Members)
	}
}
