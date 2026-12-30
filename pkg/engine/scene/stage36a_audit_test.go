package scene

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/png"
	"math"
	"sync"
	"testing"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/ai"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
)

func TestStage36A_A01_ConcurrentResizeOverrideDeleteNoRaceOrGhost(t *testing.T) {
	s := NewScene()
	n1 := s.CreateNode(Node{X: 40, Y: 40, Width: 100, Height: 60, Text: "A"}, nil, false)
	n2 := s.CreateNode(Node{X: 60, Y: 60, Width: 80, Height: 40, Text: "B"}, nil, false)
	grp, err := s.CreateGroup("card", []GroupMember{{Type: SelectionNode, ID: n1.ID}, {Type: SelectionNode, ID: n2.ID}})
	if err != nil {
		t.Fatal(err)
	}
	def, err := s.DefineParametricComponent(grp.ID, ParametricComponentOpts{
		Name:        "CardComp",
		BaseWidthPx: 200,
		BaseHeightPx: 120,
		ComponentParameters: []ComponentParamDef{
			{Name: "width", Type: "number", Default: 200.0, Bindings: []ComponentSlotBinding{{Slot: "component", Property: "width"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := s.InstantiateParametricComponent(string(def.ID), "card-1", 50, 50, map[string]any{"width": 200.0})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			_, _ = s.ResizeComponentInstance(inst.ID, 220+float64(i), 130)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 15; i++ {
			_, _ = s.ApplyInstanceOverrides(inst.ID, map[string]any{"width": 240.0})
		}
	}()
	go func() {
		defer wg.Done()
		_ = s.DeleteGroup(inst.ID, true)
	}()
	wg.Wait()

	// After deletion, inst.ID must NOT be resurrected as a ghost entry
	if _, exists := s.GetGroup(inst.ID); exists {
		t.Fatalf("ghost group %s resurrected after concurrent DeleteGroup", inst.ID)
	}
}

func TestStage36A_A02_SelectionDeepCopyIsolation(t *testing.T) {
	s := NewScene()
	n1 := s.CreateNode(Node{X: 20, Y: 20, Width: 50, Height: 50}, nil, false)
	n2 := s.CreateNode(Node{X: 60, Y: 60, Width: 50, Height: 50}, nil, false)
	sel, err := s.SetMultiSelection([]SelectionItem{{Type: SelectionNode, ID: n1.ID}, {Type: SelectionNode, ID: n2.ID}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sel.Items[0].ID = "tampered"
	actual := s.GetSelection()
	if actual.Items[0].ID == "tampered" {
		t.Fatalf("mutating returned SelectionState aliased internal scene selection slice")
	}
}

func TestStage36A_A03_ApplyAIPlanPanicRollsBackAtomically(t *testing.T) {
	s := NewScene()
	aiAppletInvokerMu.RLock()
	prev := aiAppletInvokerFn
	aiAppletInvokerMu.RUnlock()
	RegisterAIAppletInvoker(func(sc *Scene, rawParams map[string]any) (string, error) {
		panic("simulated applet panic")
	})
	defer RegisterAIAppletInvoker(prev)

	plan := &ai.Plan{
		SchemaVersion: ai.SchemaVersion,
		Mode:          ai.ModeProposal,
		Summary:       "panic rollback test",
		Actions: []ai.Action{
			{Type: ai.ActionNodeCreate, Description: "add node", Params: map[string]any{"x": 50.0, "y": 50.0, "text": "PrePanic"}},
			{Type: ai.ActionAppletInvoke, Description: "panic", Params: map[string]any{"appletId": "cpu-server-status"}},
		},
	}

	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_, _ = s.ApplyAIPlan(plan, -1, true)
	}()
	if !panicked {
		t.Fatalf("expected simulated panic")
	}
	if len(s.GetAllNodes()) != 0 {
		t.Fatalf("ApplyAIPlan failed to roll back pre-panic node creation: got %d nodes", len(s.GetAllNodes()))
	}
	// History suppression must be restored
	s.CreateNode(Node{X: 10, Y: 10, Width: 40, Height: 40}, nil, false)
	if !s.RecordHistory() {
		t.Fatalf("historySuppressed remained stuck true after ApplyAIPlan panic")
	}
}

func TestStage36A_A04_UpdateLiteEffectRejectedDoesNotCorruptThresholds(t *testing.T) {
	s := NewScene()
	minV, maxV, valV := 0.0, 100.0, 50.0
	le := s.CreateLiteEffect(LiteEffect{
		Kind:     "gauge-lite",
		Name:     "cpu",
		X:        100,
		Y:        100,
		Width:    120,
		Height:   120,
		MinValue: &minV,
		MaxValue: &maxV,
		Value:    &valV,
	})
	origColor := le.Thresholds[0].Color

	_, err := s.UpdateLiteEffect(le.ID, map[string]any{
		"threshold1Color": "#ff0000",
		"kind":            "not-a-valid-kind",
	})
	if err == nil {
		t.Fatalf("expected validation error for invalid kind")
	}
	after, ok := s.GetLiteEffect(le.ID)
	if !ok {
		t.Fatal("lite effect missing")
	}
	if after.Thresholds[0].Color != origColor {
		t.Fatalf("rejected UpdateLiteEffect corrupted live Thresholds[0].Color: got %q want %q", after.Thresholds[0].Color, origColor)
	}
}

func TestStage36A_A05_ApplyInstanceOverridesDoesNotScaleExponentially(t *testing.T) {
	s := NewScene()
	n1 := s.CreateNode(Node{X: 50, Y: 50, Width: 200, Height: 100, Text: "Box"}, nil, false)
	n2 := s.CreateNode(Node{X: 50, Y: 55, Width: 120, Height: 30, Text: "Sub"}, nil, false)
	grp, err := s.CreateGroup("box", []GroupMember{{Type: SelectionNode, ID: n1.ID}, {Type: SelectionNode, ID: n2.ID}})
	if err != nil {
		t.Fatal(err)
	}
	def, err := s.DefineParametricComponent(grp.ID, ParametricComponentOpts{
		Name:         "ScaledCard",
		BaseWidthPx:  200,
		BaseHeightPx: 100,
		ComponentParameters: []ComponentParamDef{
			{Name: "width", Type: "number", Default: 200.0, Bindings: []ComponentSlotBinding{{Slot: "component", Property: "width"}}},
			{Name: "label", Type: "string", Default: "Box", Bindings: []ComponentSlotBinding{{Slot: "slot_0", Property: "text"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	inst, err := s.InstantiateParametricComponent(string(def.ID), "scaled-1", 50, 50, map[string]any{"width": 400.0})
	if err != nil {
		t.Fatal(err)
	}
	memberID := inst.Members[0].ID
	nAfterInit := s.GetNode(memberID)
	if nAfterInit == nil {
		t.Fatal("member node missing")
	}

	// Re-applying unrelated overrides twice must NOT double the width again
	if _, err := s.ApplyInstanceOverrides(inst.ID, map[string]any{"label": "Updated1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ApplyInstanceOverrides(inst.ID, map[string]any{"label": "Updated2"}); err != nil {
		t.Fatal(err)
	}
	nAfterOverrides := s.GetNode(memberID)
	if math.Abs(nAfterOverrides.Width-nAfterInit.Width) > 1.0 {
		t.Fatalf("exponential scaling bug: width grew from %.1f to %.1f after unrelated overrides", nAfterInit.Width, nAfterOverrides.Width)
	}
}

func TestStage36A_A07_DownsampleDataURIRejectsImageDecompressionBomb(t *testing.T) {
	// Craft PNG signature + valid CRC32 IHDR declaring 20000x20000 pixels (exceeds 16384 dim & 64M pixel cap).
	// Verify png.DecodeConfig itself succeeds with 20000x20000 so the test genuinely exercises the pixel ceiling (REV-E-05).
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	var ihdr bytes.Buffer
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(20000))
	_ = binary.Write(&ihdr, binary.BigEndian, uint32(20000))
	ihdr.Write([]byte{8, 6, 0, 0, 0}) // 8-bit RGBA
	_ = binary.Write(&buf, binary.BigEndian, uint32(ihdr.Len()))
	chunkTypeAndData := append([]byte("IHDR"), ihdr.Bytes()...)
	buf.Write(chunkTypeAndData)
	_ = binary.Write(&buf, binary.BigEndian, crc32.ChecksumIEEE(chunkTypeAndData))

	cfg, err := png.DecodeConfig(bytes.NewReader(buf.Bytes()))
	if err != nil || cfg.Width != 20000 || cfg.Height != 20000 {
		t.Fatalf("expected valid 20000x20000 PNG IHDR for DecodeConfig test, got (%dx%d, err=%v)", cfg.Width, cfg.Height, err)
	}

	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	got, usedPx, changed := downsampleDataURIWithBudget(uri, 100, 100, 64_000_000)
	if changed || got != uri || usedPx != 0 {
		t.Fatalf("expected decompression bomb PNG to be rejected BEFORE decode (changed=%v, usedPx=%d)", changed, usedPx)
	}

	// POST-E-02: Verify cumulative multi-image pixel budget enforcement (1x1 image consumes budget, exhausted budget skips decode)
	smallImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	var smallBuf bytes.Buffer
	if err := png.Encode(&smallBuf, smallImg); err != nil {
		t.Fatalf("png.Encode small: %v", err)
	}
	smallURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(smallBuf.Bytes())
	// With remaining budget of 200 pixels (< 16*16=256), downsampleDataURIWithBudget must refuse decode
	gotExhausted, usedExhausted, changedExhausted := downsampleDataURIWithBudget(smallURI, 8, 8, 200)
	if changedExhausted || usedExhausted != 0 || gotExhausted != smallURI {
		t.Fatalf("expected exhausted cumulative pixel budget (200 < 256) to skip decode (changed=%v, usedPx=%d)", changedExhausted, usedExhausted)
	}
}

func TestStage36A_A08_A09_A11_A17_NaNAndCycleGuards(t *testing.T) {
	// A-08: NaN progress in SampleFlowPathAtProgress must not panic
	pt, _ := geometry.SampleFlowPathAtProgress([]geometry.Point{{X: 10, Y: 10}, {X: 50, Y: 50}, {X: 90, Y: 10}}, 25, 1280, 720, "curved", math.NaN())
	if math.IsNaN(pt.X) || math.IsNaN(pt.Y) {
		t.Fatalf("expected finite fallback point on NaN progress")
	}

	// A-09: Coincident degenerate polygon must return error
	sq := []geometry.Point{{X: 0, Y: 0}, {X: 10, Y: 0}, {X: 10, Y: 10}, {X: 0, Y: 10}}
	if _, _, err := geometry.ComposePolygons("union", []geometry.Point{{X: 0, Y: 0}, {X: 0, Y: 0}, {X: 0, Y: 0}}, sq); err == nil {
		t.Fatalf("expected error for degenerate coincident polygon")
	}

	// A-11: SetLayers must not partially mutate visibility when later entry is invalid
	s := NewScene()
	n1 := s.CreateNode(Node{X: 20, Y: 20, Width: 50, Height: 50}, nil, false)
	visFalse := false
	if err := s.SetLayers([]LayerEntry{{Type: SelectionNode, ID: n1.ID, Visible: &visFalse}, {Type: SelectionNode, ID: "missing"}}); err == nil {
		t.Fatalf("expected SetLayers error for missing node")
	}
	gotN1 := s.GetNode(n1.ID)
	if gotN1 == nil || !gotN1.IsVisible() {
		t.Fatalf("SetLayers mutated node visibility despite failing validation")
	}

	// A-17: Multi-node clip/mask cycle A -> B -> A must be rejected
	n2 := s.CreateNode(Node{X: 60, Y: 60, Width: 50, Height: 50}, nil, false)
	if _, err := s.SetNodeClipMask(n1.ID, string(n2.ID), "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetNodeClipMask(n2.ID, string(n1.ID), "", ""); err == nil {
		t.Fatalf("expected circular clip cycle A->B->A to be rejected")
	}

	// Verify snapshot still marshals cleanly
	if _, err := json.Marshal(s.GetSnapshot()); err != nil {
		t.Fatalf("snapshot json.Marshal failed: %v", err)
	}
}
