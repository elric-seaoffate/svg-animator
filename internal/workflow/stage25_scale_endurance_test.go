package workflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/geometry"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/scene"
	"gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/sva"
	enginewf "gitea.seaoffate.net/blackgrape/svg-animator/pkg/engine/workflow"
)

func memAllocMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1024 * 1024)
}

func TestStage25Scale_500SceneObjects(t *testing.T) {
	t0 := time.Now()
	s := scene.NewScene()
	s.SetCanvas(scene.CanvasConfig{Width: 1920, Height: 1080, BgColor: "#050914", Duration: 12})

	nodeIDs := make([]scene.StringID, 0, 260)
	kinds := []string{"chamfered-panel", "regular-polygon", "ring", "star"}
	for i := 0; i < 260; i++ {
		col := i % 20
		row := i / 20
		n := s.CreateNode(scene.Node{
			Name:        fmt.Sprintf("scale-node-%03d", i),
			X:           4 + float64(col)*4.8,
			Y:           5 + float64(row)*7.0,
			Width:       58,
			Height:      42,
			Fill:        "#0f172a",
			FillColor:   "#0f172a",
			Stroke:      "#22d3ee",
			StrokeColor: "#22d3ee",
			StrokeWidth: 1.5,
			Primitive: &geometry.PrimitiveSpec{
				Kind:       kinds[i%len(kinds)],
				Sides:      6,
				InnerRatio: 0.6,
				ChamferTL:  6,
				ChamferBR:  6,
			},
		}, nil, false)
		nodeIDs = append(nodeIDs, n.ID)
	}

	playTrue := true
	for i := 0; i < 130; i++ {
		val := float64((i * 7) % 100)
		minV, maxV := 0.0, 100.0
		kind := "gauge-lite"
		if i%3 == 1 {
			kind = "text-lite"
		} else if i%3 == 2 {
			kind = "radar-lite"
		}
		s.CreateLiteEffect(scene.LiteEffect{
			Name:      fmt.Sprintf("scale-lite-%03d", i),
			Kind:      kind,
			Variant:   "ring",
			X:         60 + float64(i%13)*140,
			Y:         60 + float64(i/13)*95,
			Width:     48,
			Height:    48,
			Color:     "#22d3ee",
			FontSize:  12,
			Speed:     2.0,
			Opacity:   1.0,
			Play:      &playTrue,
			Value:     &val,
			MinValue:  &minV,
			MaxValue:  &maxV,
			LabelText: fmt.Sprintf("N%03d", i),
			Unit:      "%",
		})
	}

	for i := 0; i < 130; i++ {
		s.CreateFlow(scene.Flow{
			Name:       fmt.Sprintf("scale-flow-%03d", i),
			FromNodeID: nodeIDs[i],
			ToNodeID:   nodeIDs[(i+1)%len(nodeIDs)],
			Color:      "#38bdf8",
			LineWidth:  2,
		})
	}
	tCreate := time.Since(t0)

	snap := s.GetSnapshot()
	totalObjs := len(snap.Nodes) + len(snap.LiteEffects) + len(snap.Flows)
	if totalObjs != 520 {
		t.Fatalf("expected 520 scene objects, got %d", totalObjs)
	}

	// Compile DT-safe SVG
	tComp0 := time.Now()
	svgStr, err := s.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG 520 objects failed: %v", err)
	}
	if err := scene.ValidateDTSafeSceneSVG([]byte(svgStr)); err != nil {
		t.Fatalf("DT-safe validation rejected 520-object SVG: %v", err)
	}
	tComp := time.Since(tComp0)

	// Encode and decode .sva package round-trip
	tSva0 := time.Now()
	rawSnap, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	proj, err := sva.BuildProjectFromStudioState("Stage25-520-Objects", "Stage 25 Scale Test", rawSnap)
	if err != nil {
		t.Fatalf("BuildProjectFromStudioState: %v", err)
	}
	svaBytes, err := sva.Encode(proj)
	if err != nil {
		t.Fatalf("sva.Encode 520 objects: %v", err)
	}
	decoded, err := sva.Decode(svaBytes)
	if err != nil {
		t.Fatalf("sva.Decode 520 objects: %v", err)
	}
	tSva := time.Since(tSva0)
	reSnap := decoded.Scene.ToSnapshot()
	reTotal := len(reSnap.Nodes) + len(reSnap.LiteEffects) + len(reSnap.Flows)
	if reTotal != 520 {
		t.Fatalf("expected 520 decoded objects, got %d", reTotal)
	}

	t.Logf("[SCALE-520] objects=%d create=%v compileSVG=%v svgBytes=%d svaRoundTrip=%v svaBytes=%d heapMB=%.2f",
		totalObjs, tCreate.Round(time.Millisecond), tComp.Round(time.Millisecond), len(svgStr), tSva.Round(time.Millisecond), len(svaBytes), memAllocMB())
}

func TestStage25Scale_100NestedComponentsConcurrencyAndRecoveryEndurance(t *testing.T) {
	tStart := time.Now()
	workflowsRoot := t.TempDir()
	libRoot := filepath.Join(workflowsRoot, "_libraries")
	libStore, err := NewSharedLibraryStore(libRoot)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Author and publish a nested shared component (parent rack card embedding child hex gauge)
	seedDir := filepath.Join(workflowsRoot, "seed-scale")
	wsSeed, err := InitWorkspace(seedDir)
	if err != nil {
		t.Fatal(err)
	}
	masterSeed := `schemaVersion: "1.0.0"
approvalRequired: false
project:
  id: "seed-scale"
  name: "Seed Scale Components"
  version: "1.0.0"
subprojects:
  - id: "lib"
    name: "Library"
    stages:
      - id: "build"
        name: "Build"
        scriptRef: "scripts/build.yaml"
`
	buildSeed := `schemaVersion: "1.0.0"
id: "seed-build"
name: "Seed Nested Library"
version: "1.0.0"
tasks:
  - id: "c1"
    name: "Canvas"
    skill: "canvas.configure"
    params: { width: 140, height: 140, bgColor: "#050914" }
  - id: "hex"
    name: "Hex"
    skill: "primitive.create"
    dependsOn: ["c1"]
    params: { slot: "hex", name: "hex", kind: "regular-polygon", sides: 6, x: 50, y: 50, width: 100, height: 100, fill: "#0b132b", stroke: "#22d3ee", strokeWidth: 2 }
  - id: "g"
    name: "Gauge"
    skill: "lite.create"
    dependsOn: ["hex"]
    params: { slot: "g", name: "g", kind: "gauge-lite", gaugeStyle: "ring", x: 50, y: 50, width: 72, height: 72, value: 50, color: "#22d3ee" }
  - id: "asm-g"
    name: "Assemble Gauge"
    skill: "assembly.create"
    dependsOn: ["g"]
    params: { name: "g-asm", slots: ["hex", "g"] }
  - id: "def-g"
    name: "Define Gauge"
    skill: "component.define"
    dependsOn: ["asm-g"]
    params:
      assembly: "g-asm"
      namespace: "scale"
      name: "hex-gauge"
      qualifiedName: "scale.hex-gauge"
      version: "1.0.0"
      baseWidthPx: 140
      baseHeightPx: 140
      parameters:
        - name: "load"
          type: "number"
          default: 50
          min: 0
          max: 100
          bindings: [{ slot: "g", property: "value" }]
  - id: "pub-g"
    name: "Publish Gauge"
    skill: "library.publish"
    dependsOn: ["def-g"]
    params: { library: "scale-lib", component: "scale.hex-gauge", version: "1.0.0" }
  - id: "c2"
    name: "Rack Canvas"
    skill: "canvas.configure"
    dependsOn: ["pub-g"]
    params: { width: 260, height: 140, bgColor: "#050914" }
  - id: "frame"
    name: "Rack Frame"
    skill: "primitive.create"
    dependsOn: ["c2"]
    params: { slot: "frame", name: "frame", kind: "chamfered-panel", x: 50, y: 50, width: 240, height: 120, fill: "#0b132b", stroke: "#22d3ee", strokeWidth: 2 }
  - id: "lbl"
    name: "Label"
    skill: "lite.create"
    dependsOn: ["frame"]
    params: { slot: "lbl", name: "lbl", kind: "text-lite", x: 30, y: 50, text: "NODE", color: "#f8fafc", fontSize: 13 }
  - id: "asm-r"
    name: "Assemble Rack"
    skill: "assembly.create"
    dependsOn: ["lbl"]
    params: { name: "r-asm", slots: ["frame", "lbl"] }
  - id: "def-r"
    name: "Define Rack"
    skill: "component.define"
    dependsOn: ["asm-r"]
    params:
      assembly: "r-asm"
      namespace: "scale"
      name: "rack-card"
      qualifiedName: "scale.rack-card"
      version: "1.0.0"
      baseWidthPx: 260
      baseHeightPx: 140
      parameters:
        - name: "title"
          type: "string"
          default: "NODE"
          bindings: [{ slot: "lbl", property: "text" }]
        - name: "cpu"
          type: "number"
          default: 50
          min: 0
          max: 100
  - id: "nest-g"
    name: "Nest Hex Gauge Inside Rack"
    skill: "component.nest_child"
    dependsOn: ["def-r"]
    params:
      parent: "scale.rack-card"
      slot: "gauge"
      childComponent: "scale.hex-gauge"
      x: 55
      y: 0
      width: 90
      height: 90
      paramBindings: { load: "cpu" }
  - id: "pub-r"
    name: "Publish Nested Rack Card"
    skill: "library.publish"
    dependsOn: ["nest-g"]
    params: { library: "scale-lib", component: "scale.rack-card", version: "1.0.0" }
`
	_ = os.WriteFile(filepath.Join(seedDir, "master.yaml"), []byte(masterSeed), 0o644)
	_ = os.WriteFile(filepath.Join(seedDir, "scripts", "build.yaml"), []byte(buildSeed), 0o644)
	if _, err := ExecuteWorkspace(context.Background(), wsSeed, ExecuteOptions{Approved: true}); err != nil {
		t.Fatalf("seed nested library failed: %v", err)
	}
	_ = wsSeed.Close()

	// 2. Repeated component revisions (10 compatible versions v1.0.0 .. v1.9.0) + 20 repeated imports
	tRev0 := time.Now()
	baseDef, _, err := libStore.ImportComponent("scale-lib", "scale.hex-gauge", "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	for rev := 1; rev <= 9; rev++ {
		d := baseDef
		d.Version = fmt.Sprintf("1.%d.0", rev)
		d.Description = fmt.Sprintf("Revision 1.%d.0", rev)
		if _, err := libStore.PublishComponent("scale-lib", "seed-scale", d, false); err != nil {
			t.Fatalf("publish rev 1.%d.0: %v", rev, err)
		}
	}
	tRev := time.Since(tRev0)

	// 3. Instantiate 104 nested rack-card components in a single authoritative Go scene + 20 shared library imports
	tInst0 := time.Now()
	consumerDir := filepath.Join(workflowsRoot, "scale-consumer")
	wsCons, err := InitWorkspace(consumerDir)
	if err != nil {
		t.Fatal(err)
	}
	defer wsCons.Close()

	for i := 0; i < 20; i++ {
		if _, err := libStore.ImportComponentWithDeps("scale-lib", "scale.rack-card", "1.0.0", wsCons, true); err != nil {
			t.Fatalf("repeated shared library import #%d failed: %v", i, err)
		}
	}

	sc := scene.NewScene()
	sc.SetCanvas(scene.CanvasConfig{Width: 3200, Height: 2400, BgColor: "#050914", Duration: 8})
	rackDef, ok := wsCons.LoadComponent("scale.rack-card", "1.0.0")
	if !ok {
		t.Fatal("failed to load imported scale.rack-card")
	}
	if err := importComponentWithDeps(wsCons, sc, rackDef, 0); err != nil {
		t.Fatalf("importComponentWithDeps: %v", err)
	}
	for i := 0; i < 104; i++ {
		cx := 6 + float64(i%8)*12.5
		cy := 5 + float64(i/8)*7.4
		if _, err := sc.InstantiateParametricComponent(rackDef.QualifiedName, fmt.Sprintf("rack-%03d", i+1), cx, cy, map[string]any{
			"title": fmt.Sprintf("RACK-%03d", i+1),
			"cpu":   float64((i * 11) % 100),
		}); err != nil {
			t.Fatalf("InstantiateParametricComponent #%d failed: %v", i+1, err)
		}
	}
	nestedSnap := sc.GetSnapshot()
	if len(nestedSnap.Groups) < 208 { // 104 parents + 104 nested children
		t.Fatalf("expected >=208 groups for 104 nested component instances, got %d", len(nestedSnap.Groups))
	}
	nestedSVG, err := sc.CompileSVG(scene.SVGCompileOptions{WidgetIsolated: true, DTSafeMode: true, IncludeBgRect: true})
	if err != nil {
		t.Fatalf("CompileSVG 104 nested components: %v", err)
	}
	if err := scene.ValidateDTSafeSceneSVG([]byte(nestedSVG)); err != nil {
		t.Fatalf("DT-safe validation rejected 104-nested SVG: %v", err)
	}
	tInst := time.Since(tInst0)

	// 4. Endurance: 5 sequential mid-run crash/restart/recover/resume rounds across a 16-task multi-subproject workspace
	tRec0 := time.Now()
	recDir := filepath.Join(workflowsRoot, "endurance-rec")
	wsRec, err := InitWorkspace(recDir)
	if err != nil {
		t.Fatal(err)
	}
	masterRec := `schemaVersion: "1.0.0"
approvalRequired: false
project:
  id: "endurance-rec"
  name: "Endurance Recovery"
  version: "1.0.0"
subprojects:
  - id: "s1"
    name: "S1"
    stages:
      - id: "st1"
        name: "ST1"
        scriptRef: "scripts/st1.yaml"
  - id: "s2"
    name: "S2"
    dependsOn: ["s1"]
    stages:
      - id: "st2"
        name: "ST2"
        dependsOn: ["s1/st1"]
        scriptRef: "scripts/st2.yaml"
`
	buildStageScript := func(id string, n int) string {
		var b strings.Builder
		b.WriteString(fmt.Sprintf("schemaVersion: \"1.0.0\"\nid: \"%s\"\nname: \"%s\"\nversion: \"1.0.0\"\ntasks:\n", id, id))
		b.WriteString("  - id: \"c\"\n    name: \"Canvas\"\n    skill: \"canvas.configure\"\n    params: { width: 320, height: 180, bgColor: \"#050914\" }\n")
		prev := "c"
		for i := 1; i <= n; i++ {
			tid := fmt.Sprintf("p%d", i)
			b.WriteString(fmt.Sprintf("  - id: \"%s\"\n    name: \"P%d\"\n    skill: \"primitive.create\"\n    dependsOn: [\"%s\"]\n    params: { slot: \"%s\", name: \"%s\", kind: \"regular-polygon\", sides: 6, x: %d, y: 50, width: 40, height: 40, fill: \"#0f172a\", stroke: \"#22d3ee\" }\n",
				tid, i, prev, tid, tid, 10+i*10))
			prev = tid
		}
		b.WriteString(fmt.Sprintf("  - id: \"exp\"\n    name: \"Export\"\n    skill: \"export.svg\"\n    dependsOn: [\"%s\"]\n    outputPath: \"outputs/%s.svg\"\n", prev, id))
		return b.String()
	}
	_ = os.WriteFile(filepath.Join(recDir, "master.yaml"), []byte(masterRec), 0o644)
	_ = os.WriteFile(filepath.Join(recDir, "scripts", "st1.yaml"), []byte(buildStageScript("st1", 6)), 0o644)
	_ = os.WriteFile(filepath.Join(recDir, "scripts", "st2.yaml"), []byte(buildStageScript("st2", 6)), 0o644)

	runID := "run-endurance-5cycles"
	// Cycle 1: start and interrupt after 3 tasks
	r1, err := ExecuteWorkspace(context.Background(), wsRec, ExecuteOptions{RunID: runID, Approved: true, InterruptAfterTasks: 3})
	if err != nil || r1.Run.Status != enginewf.StatusPaused {
		t.Fatalf("cycle 1 expected paused, got %+v err=%v", r1, err)
	}
	_ = wsRec.Close()

	// Cycles 2..5: reopen -> recover -> resume interrupting every 3 tasks until final completion!
	totalSkippedAcrossCycles := 0
	for cycle := 2; cycle <= 6; cycle++ {
		wOpen, err := InitWorkspace(recDir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := wOpen.RecoverAndReconcileRuns("endurance-rec"); err != nil {
			t.Fatalf("cycle %d recover: %v", cycle, err)
		}
		interruptAt := 3
		if cycle == 6 {
			interruptAt = 0
		}
		res, err := ResumeRun(context.Background(), wOpen, runID, ExecuteOptions{Approved: true, InterruptAfterTasks: interruptAt})
		if err != nil {
			_ = wOpen.Close()
			t.Fatalf("cycle %d resume failed: %v", cycle, err)
		}
		totalSkippedAcrossCycles += res.SkippedVerifiedTasks
		done := res.Run.Status == enginewf.StatusCompleted
		_ = wOpen.Close()
		if done {
			break
		}
	}
	tRec := time.Since(tRec0)

	// 5. Concurrent read stress (16 parallel goroutines reading SQLite + PlanImpact + SharedLibraryStore)
	wsConc, err := InitWorkspace(recDir)
	if err != nil {
		t.Fatal(err)
	}
	defer wsConc.Close()
	tConc0 := time.Now()
	var wg sync.WaitGroup
	errCh := make(chan error, 64)
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for iter := 0; iter < 5; iter++ {
				if _, err := wsConc.Store.ListAllActiveExecutions("endurance-rec"); err != nil {
					errCh <- err
					return
				}
				if _, err := wsConc.Store.ListRunCheckpoints(runID); err != nil {
					errCh <- err
					return
				}
				if _, _, err := libStore.ImportComponent("scale-lib", "scale.hex-gauge", "1.0.0"); err != nil {
					errCh <- err
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent reader error: %v", e)
	}
	tConc := time.Since(tConc0)

	t.Logf("[SCALE-104-NESTED+ENDURANCE] revisions10=%v nested104Groups=%d nested104Time=%v nestedSVGBytes=%d recovery5Cycles=%v totalSkipped=%d concurrent16x5=%v totalWall=%v heapMB=%.2f",
		tRev.Round(time.Millisecond), len(nestedSnap.Groups), tInst.Round(time.Millisecond), len(nestedSVG), tRec.Round(time.Millisecond), totalSkippedAcrossCycles, tConc.Round(time.Millisecond), time.Since(tStart).Round(time.Millisecond), memAllocMB())
}
