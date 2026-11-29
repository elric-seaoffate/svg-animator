package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gitea.seaoffate.net/blackgrape/svg-animator/internal/rasterizer"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
)

type BrowserCheckResult struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Passed   bool   `json:"passed"`
	Detail   string `json:"detail"`
}

type FrameDeltaCheck struct {
	Format      string  `json:"format"`
	Description string  `json:"description"`
	FrameA      int     `json:"frameA"`
	FrameB      int     `json:"frameB"`
	DiffRatio   float64 `json:"diffRatio"`
	ExpectDiff  bool    `json:"expectDiff"`
	Passed      bool    `json:"passed"`
}

type MediaExportResult struct {
	Label            string            `json:"label"`
	Width            int               `json:"width"`
	Height           int               `json:"height"`
	FPS              int               `json:"fps"`
	DurationSec      float64           `json:"durationSec"`
	ExpectedFrames   int               `json:"expectedFrames"`
	WebPBytes        int64             `json:"webpBytes"`
	APNGBytes        int64             `json:"apngBytes"`
	MP4Bytes         int64             `json:"mp4Bytes"`
	WebPDecodedCount int               `json:"webpDecodedCount"`
	APNGDecodedCount int               `json:"apngDecodedCount"`
	MP4DecodedCount  int               `json:"mp4DecodedCount"`
	FrameChecks      []FrameDeltaCheck `json:"frameChecks"`
	ElapsedMs        int64             `json:"elapsedMs"`
	Passed           bool              `json:"passed"`
}

type Stage18M1Report struct {
	Timestamp             string               `json:"timestamp"`
	ZeroLeftoverProcesses bool                 `json:"zeroLeftoverProcesses"`
	Panels1440            map[string]any       `json:"panels1440"`
	Panels1280            map[string]any       `json:"panels1280"`
	BrowserChecks         []BrowserCheckResult `json:"browserChecks"`
	EffectExports         []MediaExportResult  `json:"effectExports"`
	Mixed1280Export       MediaExportResult    `json:"mixed1280Export"`
	AllPassed             bool                 `json:"allPassed"`
}

func countTargetProcs() int {
	out, err := exec.Command("pgrep", "-f", "svg-chrome-profile|ffmpeg.*image2pipe").Output()
	if err != nil {
		return 0
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	count := 0
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			count++
		}
	}
	return count
}

func decodeFrames(mediaPath, outDir string) ([]image.Image, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(mediaPath), ".webp") {
		pyScript := `
import sys, os
from PIL import Image, ImageSequence
im = Image.open(sys.argv[1])
out_dir = sys.argv[2]
for i, frame in enumerate(ImageSequence.Iterator(im)):
    frame.convert("RGBA").save(os.path.join(out_dir, f"frame_{i+1:03d}.png"))
`
		cmd := exec.Command("python3", "-c", pyScript, mediaPath, outDir)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("pillow decode %s failed: %v (%s)", filepath.Base(mediaPath), err, string(out))
		}
	} else {
		pattern := filepath.Join(outDir, "frame_%03d.png")
		cmd := exec.Command("ffmpeg", "-y", "-i", mediaPath, pattern)
		if out, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("ffmpeg decode %s failed: %v (%s)", filepath.Base(mediaPath), err, string(out))
		}
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, err
	}
	var imgs []image.Image
	for _, e := range entries {
		if !e.IsDir() && strings.HasPrefix(e.Name(), "frame_") && strings.HasSuffix(e.Name(), ".png") {
			f, err := os.Open(filepath.Join(outDir, e.Name()))
			if err != nil {
				return nil, err
			}
			img, _, err := image.Decode(f)
			f.Close()
			if err != nil {
				return nil, err
			}
			imgs = append(imgs, img)
		}
	}
	return imgs, nil
}

func imageDiffRatio(a, b image.Image) float64 {
	if a == nil || b == nil {
		return 0
	}
	ba := a.Bounds()
	bb := b.Bounds()
	w := ba.Dx()
	if bb.Dx() < w {
		w = bb.Dx()
	}
	h := ba.Dy()
	if bb.Dy() < h {
		h = bb.Dy()
	}
	if w <= 0 || h <= 0 {
		return 0
	}
	var diffPixels int
	total := w * h
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			r1, g1, b1, a1 := a.At(ba.Min.X+x, ba.Min.Y+y).RGBA()
			r2, g2, b2, a2 := b.At(bb.Min.X+x, bb.Min.Y+y).RGBA()
			dr := math.Abs(float64(int(r1>>8) - int(r2>>8)))
			dg := math.Abs(float64(int(g1>>8) - int(g2>>8)))
			db := math.Abs(float64(int(b1>>8) - int(b2>>8)))
			da := math.Abs(float64(int(a1>>8) - int(a2>>8)))
			if dr > 3 || dg > 3 || db > 3 || da > 3 {
				diffPixels++
			}
		}
	}
	return float64(diffPixels) / float64(total)
}

func runExportBundleAndVerify(ctx context.Context, tmpDir, label, svgMarkup string, width, height, fps int, dur float64, pairs [][2]int) (MediaExportResult, error) {
	res := MediaExportResult{
		Label:          label,
		Width:          width,
		Height:         height,
		FPS:            fps,
		DurationSec:    dur,
		ExpectedFrames: int(math.Round(dur * float64(fps))),
		Passed:         true,
	}
	subDir := filepath.Join(tmpDir, label)
	if err := os.MkdirAll(subDir, 0755); err != nil {
		return res, err
	}
	htmlDoc := fmt.Sprintf(`<!DOCTYPE html><html><head><meta charset="utf-8"></head><body data-bg-transparent="false" data-bg-color="#0d1117" style="margin:0;padding:0;overflow:hidden;"><div class="viewport">%s</div></body></html>`, svgMarkup)
	htmlPath := filepath.Join(subDir, "scene.html")
	if err := os.WriteFile(htmlPath, []byte(htmlDoc), 0644); err != nil {
		return res, err
	}
	webpPath := filepath.Join(subDir, "out.webp")
	apngPath := filepath.Join(subDir, "out.apng")
	mp4Path := filepath.Join(subDir, "out.mp4")

	t0 := time.Now()
	if err := rasterizer.ExportBundleContext(ctx, htmlPath, webpPath, apngPath, mp4Path, "", "loop", dur, fps, "once", nil, width, height); err != nil {
		res.Passed = false
		return res, err
	}
	res.ElapsedMs = time.Since(t0).Milliseconds()

	if st, err := os.Stat(webpPath); err == nil {
		res.WebPBytes = st.Size()
	}
	if st, err := os.Stat(apngPath); err == nil {
		res.APNGBytes = st.Size()
	}
	if st, err := os.Stat(mp4Path); err == nil {
		res.MP4Bytes = st.Size()
	}

	formats := []struct {
		name string
		path string
		cnt  *int
	}{
		{"webp", webpPath, &res.WebPDecodedCount},
		{"apng", apngPath, &res.APNGDecodedCount},
		{"mp4", mp4Path, &res.MP4DecodedCount},
	}

	for _, f := range formats {
		frames, err := decodeFrames(f.path, filepath.Join(subDir, "dec_"+f.name))
		if err != nil {
			res.Passed = false
			return res, err
		}
		*f.cnt = len(frames)
		if len(frames) != res.ExpectedFrames {
			res.Passed = false
		}
		for _, pr := range pairs {
			fa := pr[0]
			fb := pr[1]
			if fa < len(frames) && fb < len(frames) {
				dr := imageDiffRatio(frames[fa], frames[fb])
				ok := dr > 0.002
				if !ok {
					res.Passed = false
				}
				res.FrameChecks = append(res.FrameChecks, FrameDeltaCheck{
					Format:      f.name,
					Description: fmt.Sprintf("%s frame %d vs %d", label, fa+1, fb+1),
					FrameA:      fa + 1,
					FrameB:      fb + 1,
					DiffRatio:   math.Round(dr*10000) / 10000,
					ExpectDiff:  true,
					Passed:      ok,
				})
			}
		}
	}
	return res, nil
}

func main() {
	studioURL := "http://127.0.0.1:8088/"
	if envURL := os.Getenv("STUDIO_URL"); envURL != "" {
		studioURL = envURL
	}

	report := Stage18M1Report{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		AllPassed: true,
	}

	tmpDir, err := os.MkdirTemp("", "verify-stage18-m1-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.Flag("headless", true),
		chromedp.Flag("disable-gpu", true),
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("window-size", "1440,900"),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(allocCtx)
	defer cancel()

	if _, err := chromedp.Run(ctx, chromedp.Navigate(studioURL)); err != nil {
		panic(fmt.Errorf("failed navigating to %s: %w", studioURL, err))
	}
	if _, err := chromedp.Run(ctx, chromedp.WaitReady("#svgContainer")); err != nil {
		panic(fmt.Errorf("studio failed to load #svgContainer: %w", err))
	}

	wasmReady := false
	for i := 0; i < 60; i++ {
		ready, evalErr := chromedp.Run(ctx, chromedp.Evaluate[bool](`Boolean(window.EngineBridge && typeof window.EngineBridge.isReady === 'function' && window.EngineBridge.isReady())`))
		if evalErr == nil && ready {
			wasmReady = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !wasmReady {
		panic(fmt.Errorf("WASM engine did not become ready within 6s"))
	}

	// 1. Check #acc-optics panel overflow stability at 1440x900 and 1280x800 across all 7 effects in Animated mode
	checkPanelsJS := `(() => {
		const railOptics = document.getElementById('railBtn-optics');
		if (railOptics) railOptics.click();
		const acc = document.getElementById('acc-optics');
		if (acc && !acc.classList.contains('open')) acc.classList.add('open');
		const sub = document.getElementById('subpanelOptics');
		const effSel = document.getElementById('effectSelect');
		const modeSel = document.getElementById('optModeSelect');
		const effects = ['focus-pull', 'tilt-shift', 'motion-blur', 'vignette', 'color-grade', 'chromatic-aberration', 'bloom'];
		let maxOverflow = 0;
		const details = {};
		effects.forEach(ef => {
			effSel.value = ef;
			effSel.dispatchEvent(new Event('change'));
			modeSel.value = 'animated';
			modeSel.dispatchEvent(new Event('change'));
			['start', 'end'].forEach(tab => {
				const btn = document.getElementById(tab === 'start' ? 'btnOptStateStart' : 'btnOptStateEnd');
				if (btn) btn.click();
				const sw = sub ? sub.scrollWidth : 0;
				const cw = sub ? sub.clientWidth : 0;
				const ov = Math.max(0, sw - cw);
				if (ov > maxOverflow) maxOverflow = ov;
				details[ef + '_' + tab] = { scrollWidth: sw, clientWidth: cw, overflowPx: ov };
			});
		});
		return { maxOverflowPx: maxOverflow, passed: maxOverflow <= 1, details };
	})()`

	_, _ = chromedp.Call(ctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
		Width: 1440, Height: 900, DeviceScaleFactor: 1.0,
	})
	p1440, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]any](checkPanelsJS))
	if err != nil {
		panic(err)
	}
	report.Panels1440 = p1440

	_, _ = chromedp.Call(ctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
		Width: 1280, Height: 800, DeviceScaleFactor: 1.0,
	})
	p1280, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]any](checkPanelsJS))
	if err != nil {
		panic(err)
	}
	report.Panels1280 = p1280

	// 2. Comprehensive in-browser checkpoints (Checkpoints A, B, C) & SVG extraction for Checkpoint D media exports
	suiteJS := `(() => {
		const checks = [];
		function addCheck(category, name, passed, detail) {
			checks.push({ category, name, passed: !!passed, detail: String(detail || '') });
		}

		// Reset scene and create a rich mixed scene: 2 Nodes (with entrance), 1 DataFlow, 1 Perimeter Tracer, 1 Text Lite
		window.DiagramNodes.setState({
			nodes: [
				{ id: '1', name: 'IngressNode', shape: 'rounded', label: 'INGRESS', x: 25, y: 35, width: 170, height: 80, fill: '#1e293b', stroke: '#38bdf8', strokeWidth: 3, textColor: '#f8fafc', fontSize: 18, anim: 'scale-in', animDur: 1.0, animDelay: 0.0, play: true, visible: true },
				{ id: '2', name: 'CoreNode', shape: 'hexagon', label: 'CORE ENGINE', x: 75, y: 65, width: 180, height: 86, fill: '#1e293b', stroke: '#a855f7', strokeWidth: 3, textColor: '#f8fafc', fontSize: 18, anim: 'slide-up', animDur: 1.0, animDelay: 0.4, play: true, visible: true }
			],
			nodesCounter: 2
		});
		window.DataFlows.setState({
			flows: [
				{ id: '1', name: 'MainLink', fromNodeId: '1', toNodeId: '2', nodes: [{ x: 25, y: 35 }, { x: 75, y: 65 }], routeMode: 'curve', curvature: 20, lineWidth: 3.5, lineStyle: 'marching', color: '#38bdf8', opacity: 0.95, speed: 1.5, delay: 0.2, playbackMode: 'loop', type: 'orb', showLine: true, play: true, visible: true }
			],
			flowsCounter: 1
		});
		window.LiteEffects.setState({
			liteEffects: [
				{ id: '1', name: 'Node1Tracer', kind: 'perimeter-tracer', variant: 'rounded', x: 25, y: 35, width: 176, height: 86, cornerRadius: 14, color: '#22c55e', opacity: 1.0, strokeWidth: 3, segments: 2, speed: 1.6, delay: 0.0, playbackMode: 'loop', direction: 'cw', play: true, visible: true },
				{ id: '2', name: 'StatusCaption', kind: 'text-lite', variant: 'pill', x: 50, y: 16, width: 280, height: 48, color: '#38bdf8', bgColor: '#0f172a', borderColor: '#38bdf8', strokeWidth: 2, opacity: 1.0, fontSize: 18, fontWeight: '700', labelText: 'OPTICAL PIPELINE ACTIVE', textAnim: 'typewriter', typeSpeed: 18, typeMode: 'hold', holdDelay: 1.0, delay: 0.1, playbackMode: 'loop', play: true, visible: true }
			],
			liteEffectsCounter: 2
		});
		if (window.LayerManager && typeof window.LayerManager.rebuildFromScene === 'function') {
			window.LayerManager.rebuildFromScene();
		}

		// Set canvas 320x320, 3.0s duration for fast per-effect export checks
		const setVal = (id, v) => {
			const el = document.getElementById(id);
			if (el) {
				if (el.type === 'checkbox') el.checked = !!v;
				else el.value = String(v);
			}
			if (window.SceneState) window.SceneState.setControl(id, v);
			if (id.endsWith('Slider')) {
				const numId = id.replace(/Slider$/, 'Num');
				const numEl = document.getElementById(numId);
				if (numEl) numEl.value = String(v);
				if (window.SceneState) window.SceneState.setControl(numId, v);
			}
		};
		setVal('canvasWidthInput', 320);
		setVal('canvasHeightInput', 320);
		setVal('durationSlider', 3.0);
		setVal('durationNum', 3.0);
		setVal('loopSelect', 'once');
		setVal('chkModuleFrame', true);

		// CHECKPOINT A: Scene hierarchy (#scene-world, #opt-filter-root, #frameAssembly outside, zero <use> shadow clock)
		setVal('effectSelect', 'tilt-shift');
		setVal('optModeSelect', 'animated');
		setVal('tsShapeSelect', 'horizontal');
		setVal('tsPosXSlider', 50); setVal('tsPosSlider', 25); setVal('tsAngleSlider', -25); setVal('tsWidthSlider', 22); setVal('tsFeatherSlider', 14); setVal('tsBlurSlider', 14);
		setVal('tsEndPosXSlider', 50); setVal('tsEndPosSlider', 75); setVal('tsEndAngleSlider', 25); setVal('tsEndWidthSlider', 30); setVal('tsEndFeatherSlider', 18); setVal('tsEndBlurSlider', 6);
		setVal('optDelaySlider', 0.2); setVal('optDelayNum', 0.2);
		setVal('focusDurSlider', 2.0); setVal('focusDurNum', 2.0);
		setVal('optHoldStartSlider', 0.2); setVal('optHoldStartNum', 0.2);
		setVal('optHoldEndSlider', 0.2); setVal('optHoldEndNum', 0.2);
		setVal('optLoopSelect', 'once');
		setVal('optEasingSelect', 'ease-in-out');

		window.syncUIAfterHistoryRestore();

		const svgContainer = document.getElementById('svgContainer');
		const optRoot = svgContainer.querySelector('#opt-filter-root');
		const sceneWorld = svgContainer.querySelector('#scene-world');
		const sceneBg = svgContainer.querySelector('#scene-background');
		const sceneLayers = svgContainer.querySelector('#scene-layers');
		const frameAsm = svgContainer.querySelector('#frameAssembly');
		const hudLayer = svgContainer.querySelector('#scene-hud-layer');
		const useCount = svgContainer.querySelectorAll('use#opt-regional-overlay').length;

		const hierarchyOk = !!(optRoot && sceneWorld && sceneBg && sceneLayers && optRoot.contains(sceneWorld) && sceneWorld.contains(sceneBg) && sceneWorld.contains(sceneLayers) && frameAsm && !optRoot.contains(frameAsm) && hudLayer && !optRoot.contains(hudLayer) && useCount === 0);
		addCheck('Checkpoint-A', 'Full-Scene #scene-world hierarchy & single-pass regional filter (0 <use> shadow clocks)', hierarchyOk,
			'optRoot=' + !!optRoot + ', containsWorld=' + !!(optRoot && optRoot.contains(sceneWorld)) + ', containsLayers=' + !!(sceneWorld && sceneWorld.contains(sceneLayers)) + ', frameOutside=' + !!(frameAsm && !optRoot.contains(frameAsm)) + ', useCount=' + useCount);

		// Verify Playhead -> Start Delay button (#btnOptDelayPlayhead) & Undo/Redo
		window.TimelinePlayer.seek(0.75);
		document.getElementById('btnOptDelayPlayhead').click();
		const delayAfterClick = parseFloat(document.getElementById('optDelayNum').value);
		addCheck('Checkpoint-B', 'Set Start Delay from Playhead (#btnOptDelayPlayhead)', Math.abs(delayAfterClick - 0.75) < 0.02, 'delayAfterClick=' + delayAfterClick);
		// Restore delay to 0.2s
		setVal('optDelaySlider', 0.2); setVal('optDelayNum', 0.2);
		window.syncUIAfterHistoryRestore();

		// CHECKPOINT C: Evaluate all 7 effects, verify forward vs backward scrubbing & zero-strength filter bypass
		const exportSVGs = {};

		// 1. Tilt-Shift
		window.TimelinePlayer.seek(0.1); // pre-delay -> blur=14, angle=-25
		const tsMask0 = svgContainer.querySelector('#opt-ts-fe-mask')?.getAttribute('href') || '';
		window.TimelinePlayer.seek(1.4); // mid-transition -> blur~10, angle~0
		const tsMaskMid = svgContainer.querySelector('#opt-ts-fe-mask')?.getAttribute('href') || '';
		const tsBlurMid = parseFloat(svgContainer.querySelector('#opt-ts-fe-blur')?.getAttribute('stdDeviation') || '0');
		window.TimelinePlayer.seek(0.1); // backward scrub to 0.1
		const tsMaskRev0 = svgContainer.querySelector('#opt-ts-fe-mask')?.getAttribute('href') || '';
		addCheck('Checkpoint-C', '1. Animated Tilt-Shift forward/backward scrub & mask rotation',
			tsMask0.startsWith('data:image/svg+xml;base64,') && tsMask0 !== tsMaskMid && tsMask0 === tsMaskRev0 && tsBlurMid > 6 && tsBlurMid < 14,
			'blurMid=' + tsBlurMid + ', maskChanged=' + (tsMask0 !== tsMaskMid) + ', revMatch=' + (tsMask0 === tsMaskRev0));
		exportSVGs['01_tilt_shift'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 2. Directional Motion Blur (45 deg -> 135 deg, ramp-peak-ramp envelope)
		setVal('effectSelect', 'motion-blur');
		setVal('optModeSelect', 'animated');
		setVal('mbEnvelopeSelect', 'ramp-peak-ramp');
		setVal('mbRampRatioSlider', 0.35); setVal('mbRampRatioNum', 0.35);
		setVal('mbIntSlider', 22); setVal('mbIntNum', 22);
		setVal('mbAngSlider', 35); setVal('mbAngNum', 35);
		setVal('mbEndIntSlider', 22); setVal('mbEndIntNum', 22);
		setVal('mbEndAngSlider', 125); setVal('mbEndAngNum', 125);
		setVal('optDelaySlider', 0.0); setVal('optDelayNum', 0.0);
		setVal('optHoldStartSlider', 0.0); setVal('optHoldStartNum', 0.0);
		setVal('optHoldEndSlider', 0.0); setVal('optHoldEndNum', 0.0);
		setVal('focusDurSlider', 2.4); setVal('focusDurNum', 2.4);
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0); // ramp-peak-ramp at t=0 -> strength=0 -> filterBypass!
		const mbBypass0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(1.2); // midpoint -> peak strength=22, rotated outer/inner
		const mbStdMid = svgContainer.querySelector('#opt-mb-fe-blur')?.getAttribute('stdDeviation') || '';
		const mbOuterMid = svgContainer.querySelector('#opt-mb-outer')?.getAttribute('transform') || '';
		const mbInnerMid = svgContainer.querySelector('#opt-mb-inner')?.getAttribute('transform') || '';
		window.TimelinePlayer.seek(2.5); // after completion -> strength=0 -> filterBypass!
		const mbBypassEnd = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(1.2); // scrub backwards to 1.2s
		const mbOuterRev = svgContainer.querySelector('#opt-mb-outer')?.getAttribute('transform') || '';
		addCheck('Checkpoint-C', '2. Directional Motion Blur rotated sandwich, ramp-peak-ramp & zero-strength bypass',
			mbBypass0 && mbBypassEnd && mbStdMid === '22.00 0' && mbOuterMid.includes('rotate(80.00') && mbInnerMid.includes('rotate(-80.00') && mbOuterMid === mbOuterRev,
			'bypass0=' + mbBypass0 + ', stdMid=' + mbStdMid + ', outer=' + mbOuterMid + ', bypassEnd=' + mbBypassEnd);
		exportSVGs['02_motion_blur'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 3. Extended Focus Pull (Radial Spot + Multi-Stage Stops)
		setVal('effectSelect', 'focus-pull');
		setVal('optModeSelect', 'animated');
		setVal('focusRegionModeSelect', 'radial-spot');
		setVal('startBlurSlider', 20); setVal('startBlurNum', 20);
		setVal('endBlurSlider', 0); setVal('endBlurNum', 0);
		setVal('focusPosXSlider', 25); setVal('focusPosYSlider', 35); setVal('focusRadiusSlider', 22);
		setVal('focusEndPosXSlider', 75); setVal('focusEndPosYSlider', 65); setVal('focusEndRadiusSlider', 45);
		setVal('focusDurSlider', 2.4); setVal('focusDurNum', 2.4);
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0);
		const fpBlur0 = parseFloat(svgContainer.querySelector('#opt-focus-fe-blur')?.getAttribute('stdDeviation') || '0');
		window.TimelinePlayer.seek(1.2);
		const fpBlurMid = parseFloat(svgContainer.querySelector('#opt-focus-fe-blur')?.getAttribute('stdDeviation') || '0');
		window.TimelinePlayer.seek(2.5);
		const fpBypassEnd = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		addCheck('Checkpoint-C', '3. Extended Focus Pull radial spot transition & zero-blur bypass',
			Math.abs(fpBlur0 - 20) < 0.1 && fpBlurMid > 4 && fpBlurMid < 16 && fpBypassEnd,
			'fpBlur0=' + fpBlur0 + ', fpBlurMid=' + fpBlurMid + ', fpBypassEnd=' + fpBypassEnd);
		exportSVGs['03_focus_pull'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 4. Vignette
		setVal('effectSelect', 'vignette');
		setVal('optModeSelect', 'animated');
		setVal('vigIntensitySlider', 0.20); setVal('vigEndIntensitySlider', 0.85);
		setVal('vigRadiusSlider', 80); setVal('vigEndRadiusSlider', 42);
		setVal('vigSoftnessSlider', 30); setVal('vigEndSoftnessSlider', 35);
		setVal('vigRoundnessSlider', 1.0); setVal('vigEndRoundnessSlider', 1.6);
		setVal('vigXSlider', 30); setVal('vigYSlider', 35);
		setVal('vigEndXSlider', 70); setVal('vigEndYSlider', 65);
		setVal('vigColorPicker', '#000000'); setVal('vigEndColorPicker', '#1e1b4b');
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0);
		const vigOp0 = parseFloat(svgContainer.querySelector('#opt-vig-stop-outer')?.getAttribute('stop-opacity') || '0');
		window.TimelinePlayer.seek(2.4);
		const vigOpEnd = parseFloat(svgContainer.querySelector('#opt-vig-stop-outer')?.getAttribute('stop-opacity') || '0');
		const vigColEnd = svgContainer.querySelector('#opt-vig-stop-outer')?.getAttribute('stop-color') || '';
		addCheck('Checkpoint-C', '4. Animated Vignette intensity, radius, centre & linear-sRGB colour',
			Math.abs(vigOp0 - 0.20) < 0.02 && Math.abs(vigOpEnd - 0.85) < 0.02 && vigColEnd === '#1e1b4b',
			'vigOp0=' + vigOp0 + ', vigOpEnd=' + vigOpEnd + ', vigColEnd=' + vigColEnd);
		exportSVGs['04_vignette'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 5. Colour Grading (Neutral start -> Warm high-contrast end)
		setVal('effectSelect', 'color-grade');
		setVal('optModeSelect', 'animated');
		setVal('cgBrightnessSlider', 1.0); setVal('cgContrastSlider', 1.0); setVal('cgSaturationSlider', 1.0); setVal('cgTintTempSlider', 0);
		setVal('cgEndBrightnessSlider', 1.30); setVal('cgEndContrastSlider', 1.35); setVal('cgEndSaturationSlider', 1.60); setVal('cgEndTintTempSlider', 65);
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0); // neutral at t=0 -> filterBypass!
		const cgBypass0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(2.4);
		const cgSlopeR = parseFloat(svgContainer.querySelector('#opt-cg-r')?.getAttribute('slope') || '1');
		const cgSlopeB = parseFloat(svgContainer.querySelector('#opt-cg-b')?.getAttribute('slope') || '1');
		addCheck('Checkpoint-C', '5. Animated Colour Grading neutral bypass & warm slope evaluation',
			cgBypass0 && cgSlopeR > 1.8 && cgSlopeB < 1.5,
			'cgBypass0=' + cgBypass0 + ', slopeR=' + cgSlopeR + ', slopeB=' + cgSlopeB);
		exportSVGs['05_color_grade'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 6. Chromatic Aberration
		setVal('effectSelect', 'chromatic-aberration');
		setVal('optModeSelect', 'animated');
		setVal('caEnvelopeSelect', 'start-to-end');
		setVal('caOffsetSlider', 0); setVal('caEndOffsetSlider', 14);
		setVal('caAngleSlider', 0); setVal('caEndAngleSlider', 30);
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0);
		const caBypass0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(2.4);
		const caDxEnd = parseFloat(svgContainer.querySelector('#opt-ca-r-off')?.getAttribute('dx') || '0');
		const caDyEnd = parseFloat(svgContainer.querySelector('#opt-ca-r-off')?.getAttribute('dy') || '0');
		addCheck('Checkpoint-C', '6. Animated Chromatic Aberration zero bypass & RGB offset',
			caBypass0 && caDxEnd > 11.5 && caDyEnd > 6.5,
			'caBypass0=' + caBypass0 + ', dx=' + caDxEnd + ', dy=' + caDyEnd);
		exportSVGs['06_chromatic'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 7. Bounded Bloom
		setVal('effectSelect', 'bloom');
		setVal('optModeSelect', 'animated');
		setVal('bloomThresholdSlider', 0.65); setVal('bloomEndThresholdSlider', 0.50);
		setVal('bloomIntensitySlider', 0.0); setVal('bloomEndIntensitySlider', 1.50);
		setVal('bloomRadiusSlider', 4); setVal('bloomEndRadiusSlider', 18);
		window.syncUIAfterHistoryRestore();

		window.TimelinePlayer.seek(0.0);
		const blBypass0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(2.4);
		const blRadEnd = parseFloat(svgContainer.querySelector('#opt-bloom-blur')?.getAttribute('stdDeviation') || '0');
		addCheck('Checkpoint-C', '7. Bounded Animated Bloom zero-intensity bypass & highlight radius',
			blBypass0 && Math.abs(blRadEnd - 18) < 0.1,
			'blBypass0=' + blBypass0 + ', blRadEnd=' + blRadEnd);
		exportSVGs['07_bloom'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// Verify Still Export baking at t=1.5s and Project Save/Load round-trip
		const bakedStill = window.StillExportStudio.bakeStaticSVGAtTime(exportSVGs['07_bloom'], 1.5, 320, 320, false, true, true);
		const stillOk = bakedStill.includes('id="opt-bloom-blur"') && !bakedStill.includes('<animate');
		addCheck('Checkpoint-C', 'Still-image static SVG baking at mid-transition timestamp (t=1.5s)', stillOk, 'hasOptBloom=' + bakedStill.includes('id="opt-bloom-blur"'));

		const savedJson = window.ProjectManager.serializeStudioState();
		setVal('effectSelect', 'none');
		window.syncUIAfterHistoryRestore();
		window.ProjectManager.applyStudioState(savedJson);
		const restoredEff = document.getElementById('effectSelect').value;
		const restoredEndRad = parseFloat(document.getElementById('bloomEndRadiusNum').value);
		addCheck('Checkpoint-C', 'Project save and reload round-trip for animated optical settings',
			restoredEff === 'bloom' && Math.abs(restoredEndRad - 18) < 0.1,
			'restoredEff=' + restoredEff + ', restoredEndRad=' + restoredEndRad);

		// Build 1280x1280, 30 FPS mixed-animation SVG with Animated Tilt-Shift for Checkpoint D flagship test
		setVal('canvasWidthInput', 1280);
		setVal('canvasHeightInput', 1280);
		setVal('durationSlider', 2.0);
		setVal('durationNum', 2.0);
		setVal('effectSelect', 'tilt-shift');
		setVal('optModeSelect', 'animated');
		setVal('tsShapeSelect', 'horizontal');
		setVal('tsPosXSlider', 30); setVal('tsPosSlider', 30); setVal('tsAngleSlider', -20); setVal('tsWidthSlider', 22); setVal('tsFeatherSlider', 14); setVal('tsBlurSlider', 16);
		setVal('tsEndPosXSlider', 70); setVal('tsEndPosSlider', 70); setVal('tsEndAngleSlider', 25); setVal('tsEndWidthSlider', 28); setVal('tsEndFeatherSlider', 18); setVal('tsEndBlurSlider', 10);
		setVal('focusDurSlider', 1.8); setVal('focusDurNum', 1.8);
		window.syncUIAfterHistoryRestore();
		const mixed1280SVG = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		return { checks, exportSVGs, mixed1280SVG };
	})()`

	type SuiteReturn struct {
		Checks       []BrowserCheckResult `json:"checks"`
		ExportSVGs   map[string]string    `json:"exportSVGs"`
		Mixed1280SVG string               `json:"mixed1280SVG"`
	}
	suiteOut, err := chromedp.Run(ctx, chromedp.Evaluate[SuiteReturn](suiteJS))
	if err != nil {
		panic(fmt.Errorf("browser verification suite failed: %w", err))
	}
	report.BrowserChecks = suiteOut.Checks
	for _, c := range report.BrowserChecks {
		if !c.Passed {
			report.AllPassed = false
		}
	}

	// Close the browser session before running rasterizer exports so CPU isn't shared
	cancel()
	cancelAlloc()

	// CHECKPOINT D1: Export and decode all 7 optical effects (180x180 @ 10 FPS, 2.6s = 26 frames)
	keys := []string{"01_tilt_shift", "02_motion_blur", "03_focus_pull", "04_vignette", "05_color_grade", "06_chromatic", "07_bloom"}
	for _, k := range keys {
		svgStr := suiteOut.ExportSVGs[k]
		expRes, err := runExportBundleAndVerify(context.Background(), tmpDir, k, svgStr, 180, 180, 10, 2.6, [][2]int{{0, 12}, {5, 18}})
		if err != nil || !expRes.Passed {
			report.AllPassed = false
		}
		report.EffectExports = append(report.EffectExports, expRes)
	}

	// CHECKPOINT D2: Mixed-animation 1280x1280 @ 30 FPS export (2.0s = 60 frames across WebP, APNG, MP4)
	mixedRes, err := runExportBundleAndVerify(context.Background(), tmpDir, "mixed_1280x1280_30fps", suiteOut.Mixed1280SVG, 1280, 1280, 30, 2.0, [][2]int{{0, 25}, {15, 45}})
	if err != nil || !mixedRes.Passed {
		report.AllPassed = false
	}
	report.Mixed1280Export = mixedRes

	time.Sleep(300 * time.Millisecond)
	leftover := countTargetProcs()
	report.ZeroLeftoverProcesses = (leftover == 0)
	if !report.ZeroLeftoverProcesses {
		report.AllPassed = false
	}

	outJSON, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println(string(outJSON))
	if !report.AllPassed {
		os.Exit(1)
	}
}
