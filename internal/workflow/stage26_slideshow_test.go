package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanSlideshowTiming_ExactCompleteAudioLoopsAndMinDurations(t *testing.T) {
	// Case 1: 17 slides, 163.26525s track, >=5s solo hold & >=5s transition => 2 complete loops
	p := PlanSlideshowTiming(17, 163.26525, true, 5.0, 5.0, 24)
	if p.AudioLoops != 2 {
		t.Fatalf("expected 2 complete audio loops, got %d", p.AudioLoops)
	}
	if p.TransSec < 5.0 {
		t.Fatalf("expected transition >= 5.0s, got %.4fs", p.TransSec)
	}
	for i, hf := range p.HoldFrames {
		hs := float64(hf) / 24.0
		if hs < 5.0 {
			t.Fatalf("slide %d solo hold %.4fs < 5.0s minimum", i+1, hs)
		}
	}
	if diff := p.TotalVideoSec - (2 * 163.26525); diff < -0.1 || diff > 0.1 {
		t.Fatalf("expected total video %.3fs to match 2 complete loops (326.531s), diff=%.4fs", p.TotalVideoSec, diff)
	}

	// Case 2: 3 slides, 4.0s WAV, >=2.0s hold & >=1.5s transition => minTotal = 3*2 + 2*1.5 = 9.0s => 3 complete loops = 12.0s
	p2 := PlanSlideshowTiming(3, 4.0, true, 2.0, 1.5, 24)
	if p2.AudioLoops != 3 {
		t.Fatalf("expected 3 complete loops for 4.0s audio covering 9.0s min slideshow, got %d", p2.AudioLoops)
	}
	if p2.TotalVideoSec != 12.0 {
		t.Fatalf("expected exact 12.0s total video, got %.4fs", p2.TotalVideoSec)
	}
	if p2.ClipFrames[0] != p2.HoldFrames[0]+p2.TransFrames || p2.ClipFrames[1] != p2.HoldFrames[1]+2*p2.TransFrames || p2.ClipFrames[2] != p2.HoldFrames[2]+p2.TransFrames {
		t.Fatalf("unexpected clip frame allocation: hold=%v trans=%d clips=%v", p2.HoldFrames, p2.TransFrames, p2.ClipFrames)
	}
}

func TestNaturalCompare_SpacesParenthesesUnicode(t *testing.T) {
	names := []string{
		"generated-image (11).png",
		"generated-image (2).png",
		"Vista Café (2).png",
		"Vista Alpha (1).png",
	}
	if !naturalCompare("generated-image (2).png", "generated-image (11).png") {
		t.Fatalf("expected natural numeric sort (2) < (11)")
	}
	if !naturalCompare("Vista Alpha (1).png", "Vista Café (2).png") {
		t.Fatalf("expected Vista Alpha (1) < Vista Café (2)")
	}
	_ = names
}

func copyDirRecursive(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, werr error) error {
		if werr != nil {
			return werr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o644)
	})
	if err != nil {
		t.Fatalf("copyDirRecursive(%s -> %s): %v", src, dst, err)
	}
}

func TestExecuteSlideshowBuild_SVGOnlyZeroExternalDepsAndRunLogs(t *testing.T) {
	// Force BOTH optional FFmpeg and Browser to be absent to prove zero-dependency SVG slideshow execution!
	origFF := resolveSlideshowFFmpeg
	origBr := resolveSlideshowBrowser
	resolveSlideshowFFmpeg = func() (string, string, bool) { return "", "missing", false }
	resolveSlideshowBrowser = func() (string, string) { return "", "missing" }
	defer func() {
		resolveSlideshowFFmpeg = origFF
		resolveSlideshowBrowser = origBr
	}()

	tmp := t.TempDir()
	copyDirRecursive(t, filepath.Join("..", "..", "examples", "stage26-portable-recipes", "kenburns-slideshow"), tmp)

	ws, err := InitWorkspace(tmp)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	res, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Scope:    "stage:slideshow/svg-slides",
		Approved: true,
	})
	if err != nil {
		t.Fatalf("SVG-only slideshow stage failed without FFmpeg/browser: %v", err)
	}
	if res.LogPath == "" {
		t.Fatalf("expected persisted run log path on ExecuteResult")
	}
	if _, err := os.Stat(filepath.Join(tmp, filepath.FromSlash(res.LogPath))); err != nil {
		t.Fatalf("persisted run log missing at %s: %v", res.LogPath, err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "outputs", "last-run.log")); err != nil {
		t.Fatalf("outputs/last-run.log missing: %v", err)
	}
	if len(res.TaskResults) != 1 || len(res.TaskResults[0].Outputs) != 4 {
		t.Fatalf("expected 1 plan JSON + 3 SVG slides (4 artifacts), got %d tasks / %d outputs", len(res.TaskResults), len(res.TaskResults[0].Outputs))
	}

	planPath := filepath.Join(tmp, filepath.FromSlash(res.TaskResults[0].Outputs[0].Path))
	rawPlan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatalf("reading slideshow plan: %v", err)
	}
	var pm SlideshowPlanManifest
	if err := json.Unmarshal(rawPlan, &pm); err != nil {
		t.Fatalf("unmarshalling slideshow plan: %v", err)
	}
	if pm.SlideCount != 3 || pm.ExportedSVGCount != 3 {
		t.Fatalf("expected 3 SVG slides, got slideCount=%d exportedSvgCount=%d", pm.SlideCount, pm.ExportedSVGCount)
	}
	if pm.AudioLoops != 3 || pm.AudioDurationSec != 4.0 {
		t.Fatalf("expected pure-Go WAV duration 4.0s and 3 complete loops, got dur=%.3f loops=%d", pm.AudioDurationSec, pm.AudioLoops)
	}
	// Verify Unicode filename preserved cleanly in plan
	foundCafe := false
	for _, sl := range pm.Slides {
		if strings.Contains(sl.Filename, "Café") {
			foundCafe = true
		}
		if !strings.HasPrefix(sl.SVGOutputPath, "outputs/") {
			t.Fatalf("expected normalized forward-slash SVG output path, got %q", sl.SVGOutputPath)
		}
	}
	if !foundCafe {
		t.Fatalf("expected Unicode filename 'Vista Café (2).png' in slideshow plan: %+v", pm.Slides)
	}
}

func TestExecuteSlideshowBuild_GracefulMissingDependencyErrors(t *testing.T) {
	origFF := resolveSlideshowFFmpeg
	origBr := resolveSlideshowBrowser
	defer func() {
		resolveSlideshowFFmpeg = origFF
		resolveSlideshowBrowser = origBr
	}()

	// 1. Missing FFmpeg
	resolveSlideshowFFmpeg = func() (string, string, bool) { return "", "missing", false }
	resolveSlideshowBrowser = func() (string, string) { return "/usr/bin/chrome", "path" }
	tmp1 := t.TempDir()
	copyDirRecursive(t, filepath.Join("..", "..", "examples", "stage26-portable-recipes", "kenburns-slideshow"), tmp1)
	ws1, err := InitWorkspace(tmp1)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws1.Close()
	_, err = ExecuteWorkspace(context.Background(), ws1, ExecuteOptions{
		Scope:    "stage:slideshow/mp4-compile",
		Approved: true,
	})
	if err == nil || !strings.Contains(err.Error(), "MISSING_DEPENDENCY (ffmpeg)") {
		t.Fatalf("expected actionable MISSING_DEPENDENCY (ffmpeg) error, got: %v", err)
	}

	// 2. Pure-Go mitered frame overlay renders opaque beveled borders + transparent photo aperture with zero browser
	for _, st := range []string{"walnut", "gold", "obsidian", "oak", "mahogany", "gallery", "dark-wood"} {
		pngBytes, perr := renderMiteredFramePNGPureGo(320, 200, st, 24, 0.65)
		if perr != nil {
			t.Fatalf("renderMiteredFramePNGPureGo(%s): %v", st, perr)
		}
		img, derr := png.Decode(bytes.NewReader(pngBytes))
		if derr != nil {
			t.Fatalf("png.Decode(%s): %v", st, derr)
		}
		_, _, _, cornerA := img.At(4, 4).RGBA()
		_, _, _, centerA := img.At(160, 100).RGBA()
		if cornerA == 0 {
			t.Fatalf("expected opaque frame border for %s, got alpha=0", st)
		}
		if centerA != 0 {
			t.Fatalf("expected transparent photo aperture for %s, got alpha=%d", st, centerA)
		}
	}
}

func TestExecutePortableFleetSanctumWidgetAndSelectiveRevision(t *testing.T) {
	tmp := t.TempDir()
	copyDirRecursive(t, filepath.Join("..", "..", "examples", "stage26-portable-recipes", "fleet-sanctum-widget"), tmp)

	ws, err := InitWorkspace(tmp)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	defer ws.Close()

	// 1. Initial full execution
	res1, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Scope:    "full",
		Approved: true,
	})
	if err != nil {
		t.Fatalf("initial Fleet Sanctum widget run failed: %v", err)
	}
	if res1.ManifestPath == "" || res1.LogPath == "" {
		t.Fatalf("expected manifest and log paths, got manifest=%q log=%q", res1.ManifestPath, res1.LogPath)
	}

	// Verify 120x25 SVG & .sva outputs
	svgPath := ""
	svaPath := ""
	for _, tr := range res1.TaskResults {
		for _, a := range tr.Outputs {
			if strings.HasSuffix(a.Path, ".svg") {
				svgPath = filepath.Join(tmp, filepath.FromSlash(a.Path))
			}
			if strings.HasSuffix(a.Path, ".sva") {
				svaPath = filepath.Join(tmp, filepath.FromSlash(a.Path))
			}
		}
	}
	if svgPath == "" || svaPath == "" {
		t.Fatalf("expected both .svg and .sva outputs, got svg=%q sva=%q", svgPath, svaPath)
	}
	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		t.Fatalf("reading svg: %v", err)
	}
	svgStr := string(svgBytes)
	if !strings.Contains(svgStr, `viewBox="0 0 120 25"`) || !strings.Contains(svgStr, "Fleet Sanctum") {
		t.Fatalf("expected 120x25 Fleet Sanctum SVG, got len=%d", len(svgStr))
	}

	// 2. Revise label in scripts/fleet-sanctum-button.yaml and selectively rerun menu-button stage
	scriptPath := filepath.Join(tmp, "scripts", "fleet-sanctum-button.yaml")
	mRaw, _ := os.ReadFile(scriptPath)
	updated := strings.Replace(string(mRaw), `text: "Fleet Sanctum"`, `text: "Fleet Sanctum v2"`, 1)
	if err := os.WriteFile(scriptPath, []byte(updated), 0o644); err != nil {
		t.Fatalf("updating fleet-sanctum-button.yaml: %v", err)
	}
	res2, err := ExecuteWorkspace(context.Background(), ws, ExecuteOptions{
		Scope:             "stage:widgets/menu-button",
		Approved:          true,
		SupersedeApproved: true,
	})
	if err != nil {
		t.Fatalf("selective revision failed: %v", err)
	}
	foundV2 := false
	for _, tr := range res2.TaskResults {
		if tr.TaskID == "export-button-svg" && tr.Version == 2 && len(tr.Outputs) > 0 {
			b, _ := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(tr.Outputs[0].Path)))
			if strings.Contains(string(b), "Fleet Sanctum v2") {
				foundV2 = true
			}
		}
	}
	if !foundV2 {
		t.Fatalf("expected revised v2 Fleet Sanctum SVG after selective rerun")
	}
}
