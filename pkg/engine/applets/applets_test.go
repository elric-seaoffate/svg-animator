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
	for _, needle := range []string{`class="lite-gauge-track"`, `class="lite-gauge-arc"`, `pathLength="100"`, `class="lite-gauge-value-text"`, `data-gauge-value="78"`, `lite-payload`, `data-lite-play="false"`} {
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
