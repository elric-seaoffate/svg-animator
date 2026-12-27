package scene

import (
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
)

func TestStage35_DeepCopyNestedMetadataAndConcurrentExtensionMetadata(t *testing.T) {
	sc := NewScene()
	n1 := sc.CreateNode(Node{Name: "card-a", Shape: "rounded", X: 50, Y: 50, Width: 200, Height: 120}, nil, false)
	n2 := sc.CreateNode(Node{Name: "card-b", Shape: "rounded", X: 50, Y: 50, Width: 100, Height: 40}, nil, false)
	grp, err := sc.CreateGroup("applet-grp", []GroupMember{
		{Type: SelectionNode, ID: n1.ID},
		{Type: SelectionNode, ID: n2.ID},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}

	nested := map[string]any{"cpuPercent": 35.0, "tags": []any{"edge", "prod"}}
	if _, err := sc.SetGroupExtensionMetadata(grp.ID, map[string]GroupMember{
		"card": {Type: SelectionNode, ID: n1.ID},
	}, map[string]any{"appletId": "cpu-server-status", "appletParams": nested}, nil); err != nil {
		t.Fatalf("SetGroupExtensionMetadata: %v", err)
	}

	// Mutating caller's nested map after SetGroupExtensionMetadata must not leak into Scene.
	nested["cpuPercent"] = 999.0
	sc.RecordHistory()

	// Mutating nested map via subsequent SetGroupExtensionMetadata must not corrupt earlier history snapshot (ENG-01).
	if _, err := sc.SetGroupExtensionMetadata(grp.ID, nil, map[string]any{
		"appletParams": map[string]any{"cpuPercent": 88.0},
	}, nil); err != nil {
		t.Fatalf("SetGroupExtensionMetadata second: %v", err)
	}
	sc.RecordHistory()

	if _, err := sc.UndoHistory(); err != nil {
		t.Fatalf("UndoHistory: %v", err)
	}
	restored, ok := sc.GetGroup(grp.ID)
	if !ok {
		t.Fatalf("group missing after undo")
	}
	ap := restored.Metadata["appletParams"].(map[string]any)
	if ap["cpuPercent"] != 35.0 {
		t.Fatalf("expected Undo snapshot nested appletParams.cpuPercent=35.0, got %v", ap["cpuPercent"])
	}

	// Mutating returned GetGroup map must not mutate internal Scene state (ENG-02).
	ap["cpuPercent"] = -1.0
	again, _ := sc.GetGroup(grp.ID)
	if again.Metadata["appletParams"].(map[string]any)["cpuPercent"] != 35.0 {
		t.Fatalf("GetGroup leaked mutable internal metadata reference")
	}

	// Concurrent SetGroupExtensionMetadata + GetAllGroups + ValidateWidgetExport + EnsureUniqueObjectName under -race (ENG-02, ENG-09).
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func(iter int) {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				_, _ = sc.SetGroupExtensionMetadata(grp.ID, nil, map[string]any{
					"appletParams": map[string]any{"cpuPercent": float64(iter*10 + j)},
				}, nil)
			}
		}(i)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				_ = sc.GetAllGroups()
				_ = sc.GetSelection()
				_ = sc.EnsureUniqueObjectName(SelectionNode, "card-a", "")
				_ = ValidateWidgetExport(&WidgetManifest{SchemaVersion: 1}, `<svg></svg>`, sc)
			}
		}()
	}
	wg.Wait()
}

func TestStage35_RunAtomicSuppressesIntermediateHistoryOnRollback(t *testing.T) {
	sc := NewScene()
	n1 := sc.CreateNode(Node{Name: "base-1", Shape: "rect", X: 30, Y: 50, Width: 100, Height: 60}, nil, false)
	n2 := sc.CreateNode(Node{Name: "base-2", Shape: "rect", X: 70, Y: 50, Width: 100, Height: 60}, nil, false)
	grp, err := sc.CreateGroup("comp-src", []GroupMember{
		{Type: SelectionNode, ID: n1.ID},
		{Type: SelectionNode, ID: n2.ID},
	})
	if err != nil {
		t.Fatalf("CreateGroup: %v", err)
	}
	sc.RecordHistory()
	beforeUndo, _, _, _ := sc.History().GetState()

	err = sc.RunAtomic(func() error {
		if err := sc.AddParameter(WidgetParameter{
			Name:     "base1Fill",
			Label:    "Base Fill",
			Type:     "color",
			Target:   "node-" + string(n1.ID),
			Property: "fill",
			Default:  "#38bdf8",
		}); err != nil {
			return err
		}
		if _, err := sc.CreateCompositeFromGroup(grp.ID, "TempComp", "desc"); err != nil {
			return err
		}
		sc.RecordHistory() // must be suppressed inside RunAtomic (ENG-04)
		return errors.New("intentional atomic failure")
	})
	if err == nil {
		t.Fatalf("expected RunAtomic error")
	}

	afterUndo, _, _, _ := sc.History().GetState()
	if afterUndo != beforeUndo {
		t.Fatalf("RunAtomic rollback leaked intermediate history entries: before=%d after=%d", beforeUndo, afterUndo)
	}
	if len(sc.GetParameters()) != 0 || len(sc.GetSnapshot().Composites) != 0 {
		t.Fatalf("RunAtomic rollback left partial parameters or composites")
	}
}

func TestStage35_CompileSVG_GaugeLiteParityAndSortedThresholds(t *testing.T) {
	sc := NewScene()
	sc.SetCanvas(CanvasConfig{Width: 320, Height: 180, BgColor: "#0f172a", Duration: 4, PlaybackMode: "loop"})

	val := 82.0
	minV, maxV := 0.0, 100.0
	// Unsorted threshold bands: 90 placed before 75 to verify ascending sort parity with lite-effects.js (UI-001 / ENG-07).
	thresholds := []GaugeThresholdBand{
		{Enabled: true, Value: 90, Color: "#ef4444"},
		{Enabled: true, Value: 75, Color: "#f59e0b"},
		{Enabled: false, Value: 50, Color: "#22c55e"},
		{Enabled: false, Value: 0, Color: "#38bdf8"},
	}

	// 1. hbar: must use full authored height 44 (NOT squashed min(44*0.42,24)=18.48) and single centered "TRAFFIC: 82%" label.
	sc.CreateLiteEffect(LiteEffect{
		Name:          "net-hbar",
		Kind:          "gauge-lite",
		Variant:       "hbar",
		X:             160,
		Y:             90,
		Width:         240,
		Height:        44,
		Color:         "#22c55e",
		BgColor:       "#1e293b",
		Value:         &val,
		MinValue:      &minV,
		MaxValue:      &maxV,
		UseThresholds: true,
		Thresholds:    thresholds,
		Unit:          "%",
		LabelText:     "TRAFFIC",
	})

	// 2. vbar, segmented, level variants + left-aligned text-lite.
	sc.CreateLiteEffect(LiteEffect{
		Name: "g-vbar", Kind: "gauge-lite", Variant: "vbar",
		X: 40, Y: 90, Width: 36, Height: 110, Color: "#38bdf8",
		Value: &val, MinValue: &minV, MaxValue: &maxV, Unit: "%", LabelText: "LOAD",
	})
	sc.CreateLiteEffect(LiteEffect{
		Name: "g-seg", Kind: "gauge-lite", Variant: "segmented", Segments: 8,
		X: 160, Y: 145, Width: 200, Height: 28, Color: "#22c55e",
		Value: &val, MinValue: &minV, MaxValue: &maxV, Unit: "%",
	})
	sc.CreateLiteEffect(LiteEffect{
		Name: "g-lvl", Kind: "gauge-lite", Variant: "level",
		X: 280, Y: 90, Width: 56, Height: 110, Color: "#38bdf8",
		Value: &val, MinValue: &minV, MaxValue: &maxV, Unit: "%", LabelText: "TANK",
	})
	zeroOp := 0.0
	sc.CreateLiteEffect(LiteEffect{
		Name: "hdr-left", Kind: "text-lite", Variant: "none",
		X: 100, Y: 24, Width: 160, Height: 24, Color: "#f8fafc", BgOpacity: &zeroOp,
		FontSize: 14, TextAlign: "left", Padding: 4, LabelText: "UPLINK-CORE",
	})

	svgStr, err := sc.CompileSVG(SVGCompileOptions{DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG: %v", err)
	}
	if err := ValidateDTSafeSceneSVG([]byte(svgStr)); err != nil {
		t.Fatalf("ValidateDTSafeSceneSVG failed on compiled 5-variant scene: %v\n%s", err, svgStr)
	}

	for _, want := range []string{
		`data-gauge-h="44"`,
		`height="44"`,
		`fill="#f59e0b"`, // 82 >= 75 (amber), < 90 (red) after ascending threshold sort
		`>TRAFFIC: 82%</text>`,
		`class="lite-payload lite-gauge-vbar"`,
		`class="lite-payload lite-gauge-cell"`,
		`class="lite-gauge-vessel"`,
		`class="lite-payload lite-gauge-level"`,
		`text-anchor="start"`,
	} {
		if !strings.Contains(svgStr, want) {
			t.Fatalf("CompileSVG missing expected parity markup %s:\n%s", want, svgStr)
		}
	}
	if strings.Count(svgStr, "TRAFFIC") != 2 { // once in data-gauge-label="TRAFFIC", once in >TRAFFIC: 82%</text> (no duplicate bottom label!)
		t.Fatalf("expected no duplicate external bottom label for hbar TRAFFIC, count=%d\n%s", strings.Count(svgStr, "TRAFFIC"), svgStr)
	}
}

func TestStage35_NonFiniteFloatRejectionAndSetCanvasClamp(t *testing.T) {
	sc := NewScene()
	sc.SetCanvas(CanvasConfig{Width: 5, Height: math.NaN(), Duration: -2})
	cv := sc.Canvas()
	if cv.Width < MinCanvasDimension || math.IsNaN(cv.Height) || cv.Height < MinCanvasDimension || cv.Duration <= 0 {
		t.Fatalf("SetCanvas allowed invalid/non-finite dimensions: %+v", cv)
	}
	if _, ok := toFloat("Inf"); ok {
		t.Fatalf("toFloat(\"Inf\") must return false")
	}
	inf := math.Inf(1)
	if err := ValidateWidgetParameter(WidgetParameter{
		Name: "badMin", Type: "number", Target: "node-1", Property: "opacity", Min: &inf,
	}); err == nil {
		t.Fatalf("expected ValidateWidgetParameter to reject +Inf min")
	}
}
