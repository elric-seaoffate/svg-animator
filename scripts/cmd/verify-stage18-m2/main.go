package main

import (
	"bytes"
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

type Stage18M2Report struct {
	Timestamp             string               `json:"timestamp"`
	StudioURL             string               `json:"studioUrl"`
	ZeroLeftoverProcesses bool                 `json:"zeroLeftoverProcesses"`
	Panels1440            map[string]any       `json:"panels1440"`
	Panels1280            map[string]any       `json:"panels1280"`
	NodeSpacing1440       map[string]any       `json:"nodeSpacing1440"`
	BrowserChecks         []BrowserCheckResult `json:"browserChecks"`
	CameraExports         []MediaExportResult  `json:"cameraExports"`
	DraftExports          []MediaExportResult  `json:"draftExports"`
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

	report := Stage18M2Report{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		StudioURL: studioURL,
		AllPassed: true,
	}

	tmpDir, err := os.MkdirTemp("", "verify-stage18-m2-*")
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

	// 1. Check #acc-camera & #acc-optics panel overflow stability at 1440x900 and 1280x800 across all 13 camera modes
	checkPanelsJS := `(() => {
		const railCam = document.getElementById('railBtn-camera');
		if (railCam) railCam.click();
		const accCam = document.getElementById('acc-camera');
		if (accCam && !accCam.classList.contains('open')) accCam.classList.add('open');
		const camBody = accCam ? accCam.querySelector('.accordion-body') : null;
		const camSel = document.getElementById('cameraMotionSelect');
		const modes = ['static', 'ken-burns', 'pan', 'push-in', 'pull-back', 'whip-pan', 'tracking', 'reveal', 'camera-roll', 'camera-shake', 'multi-stop', 'perspective-tilt', 'handheld-drift'];
		let maxOverflow = 0;
		const details = {};
		modes.forEach(m => {
			camSel.value = m;
			camSel.dispatchEvent(new Event('change'));
			if (m === 'perspective-tilt') {
				const pm = document.getElementById('perspModeSelect');
				if (pm) { pm.value = 'animated'; pm.dispatchEvent(new Event('change')); }
			}
			const sw = camBody ? camBody.scrollWidth : 0;
			const cw = camBody ? camBody.clientWidth : 0;
			const ov = Math.max(0, sw - cw);
			if (ov > maxOverflow) maxOverflow = ov;
			details[m] = { scrollWidth: sw, clientWidth: cw, overflowPx: ov };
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

	_, _ = chromedp.Call(ctx, emulation.SetDeviceMetricsOverride, emulation.SetDeviceMetricsOverrideParams{
		Width: 1440, Height: 900, DeviceScaleFactor: 1.0,
	})
	time.Sleep(120 * time.Millisecond)

	// 1B. Verify Node Panel & Floating Inspector spacing (Section 12 regression check)
	nodeSpacing, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]any](`(() => {
		window.confirm = () => true;
		window.ProjectManager.resetToNewProject();
		const n = window.DiagramNodes.createNode({ shape: 'rounded', text: 'Spacing Check', x: 50, y: 50 });
		window.AppCoordinator.selectObject('node', n.id, { openAccordionId: 'acc-nodes' });
		const nodeEd = document.getElementById('nodeEditor');
		const sw = nodeEd ? nodeEd.scrollWidth : 0;
		const cw = nodeEd ? nodeEd.clientWidth : 0;
		const ov = Math.max(0, sw - cw);
		const pinRow = document.getElementById('nodePinToViewportChk');
		const fctxPinRow = document.getElementById('fctx-nodePinToViewportChk');
		return {
			scrollWidth: sw,
			clientWidth: cw,
			overflowPx: ov,
			hasPinChk: !!pinRow,
			hasFctxPinChk: !!fctxPinRow,
			passed: ov <= 1 && !!pinRow && !!fctxPinRow
		};
	})()`))
	if err != nil {
		panic(err)
	}
	report.NodeSpacing1440 = nodeSpacing

	captureStageImage := func() (image.Image, image.Rectangle) {
		rectMap, err := chromedp.Run(ctx, chromedp.Evaluate[map[string]float64](`(() => {
			const fctx = document.getElementById('floatingContextEditor');
			if (fctx) fctx.style.display = 'none';
			const notif = document.getElementById('studioNotificationContainer');
			if (notif) notif.innerHTML = '';
			const bBadge = document.getElementById('canvasBorderBadge');
			if (bBadge) bBadge.style.display = 'none';
			['reticleStart', 'reticleEnd', 'reticleCenter', 'flightLine', 'cameraJourneyPath', 'cameraStopMarkersGroup', 'nodeSelectionBox', 'groupSelectionOverlay'].forEach(id => {
				const el = document.getElementById(id);
				if (el) el.style.display = 'none';
			});
			const svg = document.querySelector('#svgContainer svg');
			const r = svg.getBoundingClientRect();
			return { x: r.left, y: r.top, w: r.width, h: r.height };
		})()`))
		if err != nil {
			panic(err)
		}
		buf, err := chromedp.Run(ctx, chromedp.CaptureScreenshot())
		if err != nil {
			panic(err)
		}
		img, _, err := image.Decode(bytes.NewReader(buf))
		if err != nil {
			panic(err)
		}
		rx := int(math.Round(rectMap["x"])) + 12
		ry := int(math.Round(rectMap["y"])) + 12
		rw := int(math.Round(rectMap["w"])) - 24
		rh := int(math.Round(rectMap["h"])) - 24
		return img, image.Rect(rx, ry, rx+rw, ry+rh)
	}

	diffStageImages := func(a, b image.Image, box image.Rectangle) (diffPx int, maxChanDiff float64) {
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				r1, g1, b1, _ := a.At(x, y).RGBA()
				r2, g2, b2, _ := b.At(x, y).RGBA()
				dr := math.Abs(float64(int(r1>>8) - int(r2>>8)))
				dg := math.Abs(float64(int(g1>>8) - int(g2>>8)))
				db := math.Abs(float64(int(b1>>8) - int(b2>>8)))
				m := math.Max(dr, math.Max(dg, db))
				if m > maxChanDiff {
					maxChanDiff = m
				}
				if m > 3 {
					diffPx++
				}
			}
		}
		return
	}

	var pixelChecks []BrowserCheckResult
	addPixelCheck := func(cat, name string, passed bool, detail string) {
		pixelChecks = append(pixelChecks, BrowserCheckResult{
			Category: cat, Name: name, Passed: passed, Detail: detail,
		})
	}

	// Rendered-Pixel Audit: Pin to Viewport HUD stationary sharpness vs moving/blurred world content
	_, _ = chromedp.Run(ctx, chromedp.Evaluate[any](`(() => {
		window.ProjectManager.resetToNewProject();
		if (window.WorkspaceController && typeof window.WorkspaceController.showToolPanel === 'function') {
			window.WorkspaceController.showToolPanel('acc-background');
		}
		if (window.FloatingPropertiesEditor && typeof window.FloatingPropertiesEditor.close === 'function') {
			window.FloatingPropertiesEditor.close();
		}
		const setV = (id, v) => {
			const el = document.getElementById(id);
			if (el) {
				if (el.type === 'checkbox') el.checked = !!v;
				else el.value = String(v);
			}
			if (window.SceneState) window.SceneState.setControl(id, v);
		};
		setV('canvasWidthInput', 640);
		setV('canvasHeightInput', 640);
		setV('canvasPresetSelect', 'custom');
		setV('canvasPatternSelect', 'solid');
		setV('canvasBgColorPicker', '#0d1117');
		setV('cameraMotionSelect', 'pan');
		setV('chkCamClampOverscan', false);
		setV('startXZoomSlider', 1.35); setV('startXZoomNum', 1.35);
		setV('endXZoomSlider', 1.35); setV('endXZoomNum', 1.35);
		setV('startXSlider', 40); setV('startXNum', 40);
		setV('startYSlider', 50); setV('startYNum', 50);
		setV('endXSlider', 60); setV('endXNum', 60);
		setV('endYSlider', 50); setV('endYNum', 50);
		setV('camDurationSlider', 3.0); setV('camDurationNum', 3.0);
		setV('effectSelect', 'focus-pull');
		setV('optModeSelect', 'static');
		setV('focusRegionModeSelect', 'full-scene');
		setV('startBlurSlider', 14); setV('startBlurNum', 14);
		setV('endBlurSlider', 14); setV('endBlurNum', 14);
		window.ProjectManager.applyStudioState({
			controls: Object.assign({}, window.SceneState.controls),
			nodes: [
				{ id: '1', name: 'WorldCard', shape: 'rect', text: 'WORLD SCENE', x: 30, y: 74, width: 220, height: 110, fillColor: '#2563eb', fillOpacity: 1.0, strokeColor: '#38bdf8', strokeWidth: 5, textColor: '#ffffff', fontSize: 22, anim: 'none', play: false, visible: true, pinToViewport: false },
				{ id: '2', name: 'HudBadge', shape: 'rect', text: 'PINNED HUD', x: 50, y: 15, width: 240, height: 70, fillColor: '#16a34a', fillOpacity: 1.0, strokeColor: '#4ade80', strokeWidth: 4, textColor: '#ffffff', fontSize: 20, anim: 'none', play: false, visible: true, pinToViewport: true }
			],
			nodesCounter: 2
		});
		if (window.LayerManager) window.LayerManager.rebuildFromScene();
		window.syncUIAfterHistoryRestore();
		if (window.Stage && typeof window.Stage.fitToScreen === 'function') window.Stage.fitToScreen();
		window.TimelinePlayer.seek(0.0);
		return true;
	})()`))
	time.Sleep(180 * time.Millisecond)
	hudImg0, hudFullBox := captureStageImage()
	_, _ = chromedp.Run(ctx, chromedp.Evaluate[any](`window.TimelinePlayer.seek(3.0); true;`))
	time.Sleep(120 * time.Millisecond)
	hudImg3, _ := captureStageImage()

	// Top quarter (HUD region) must remain completely stationary (0 diff), while bottom half (World region) must move significantly
	topBand := image.Rect(hudFullBox.Min.X+20, hudFullBox.Min.Y+8, hudFullBox.Max.X-20, hudFullBox.Min.Y+hudFullBox.Dy()/3)
	botBand := image.Rect(hudFullBox.Min.X+20, hudFullBox.Min.Y+hudFullBox.Dy()/2, hudFullBox.Max.X-20, hudFullBox.Max.Y-15)
	hudTopDiff, _ := diffStageImages(hudImg0, hudImg3, topBand)
	worldBotDiff, _ := diffStageImages(hudImg0, hudImg3, botBand)
	addPixelCheck("Checkpoint-C-HUD", "Rendered-pixel audit: Pin to Viewport HUD remains stationary while world pan + blur moves underneath",
		hudTopDiff == 0 && worldBotDiff > 2000,
		fmt.Sprintf("hudTopDiffPx=%d (expected 0), worldBotDiffPx=%d (expected >2000)", hudTopDiff, worldBotDiff))

	// 2. Comprehensive in-browser checkpoints (Checkpoints A, B, C, D, E, F) & SVG extraction for media exports
	suiteJS := `(() => {
		const checks = [];
		function addCheck(category, name, passed, detail) {
			checks.push({ category, name, passed: !!passed, detail: String(detail || '') });
		}

		window.ProjectManager.resetToNewProject();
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

		// Populate rich mixed scene via applyStudioState so authoritative Go/WASM engine is fully synchronized
		setVal('canvasWidthInput', 320);
		setVal('canvasHeightInput', 320);
		setVal('canvasPresetSelect', 'custom');
		setVal('durationSlider', 3.0);
		setVal('durationNum', 3.0);
		setVal('loopSelect', 'once');
		setVal('chkModuleFrame', true);

		window.ProjectManager.applyStudioState({
			controls: Object.assign({}, window.SceneState.controls),
			nodes: [
				{ id: '1', name: 'IngressNode', shape: 'rounded', text: 'INGRESS', x: 25, y: 38, width: 160, height: 76, fillColor: '#1e293b', fillOpacity: 0.95, strokeColor: '#38bdf8', strokeWidth: 3, textColor: '#f8fafc', fontSize: 18, anim: 'scale-in', animDur: 0.9, animDelay: 0.0, play: true, visible: true, pinToViewport: false },
				{ id: '2', name: 'CoreNode', shape: 'hexagon', text: 'CORE ENGINE', x: 75, y: 65, width: 170, height: 82, fillColor: '#1e293b', fillOpacity: 0.95, strokeColor: '#a855f7', strokeWidth: 3, textColor: '#f8fafc', fontSize: 18, anim: 'slide-up', animDur: 0.9, animDelay: 0.2, play: true, visible: true, pinToViewport: false },
				{ id: '3', name: 'HudLegend', shape: 'pill', text: 'HUD TELEMETRY', x: 82, y: 12, width: 150, height: 38, fillColor: '#052e16', fillOpacity: 1.0, strokeColor: '#22c55e', strokeWidth: 2, textColor: '#4ade80', fontSize: 13, anim: 'none', play: false, visible: true, pinToViewport: true }
			],
			nodesCounter: 3,
			flows: [
				{ id: '1', name: 'MainLink', fromNodeId: '1', toNodeId: '2', nodes: [{ x: 25, y: 38 }, { x: 75, y: 65 }], routeMode: 'curve', curvature: 20, lineWidth: 3.5, lineStyle: 'marching', color: '#38bdf8', opacity: 0.95, speed: 1.5, delay: 0.1, playbackMode: 'loop', type: 'orb', showLine: true, play: true, visible: true }
			],
			flowsCounter: 1,
			liteEffects: [
				{ id: '1', name: 'Node1Tracer', kind: 'perimeter-tracer', variant: 'rounded', x: 80, y: 122, width: 168, height: 82, cornerRadius: 14, color: '#22c55e', opacity: 1.0, strokeWidth: 3, segments: 2, speed: 1.5, delay: 0.0, playbackMode: 'loop', direction: 'cw', play: true, visible: true, pinToViewport: false },
				{ id: '2', name: 'HudCaption', kind: 'text-lite', variant: 'pill', x: 96, y: 38, width: 170, height: 34, color: '#38bdf8', bgColor: '#0f172a', borderColor: '#38bdf8', strokeWidth: 1.5, opacity: 1.0, fontSize: 13, fontWeight: '700', labelText: 'STAGE 18-M2 RIG', textAnim: 'typewriter', typeSpeed: 18, typeMode: 'hold', holdDelay: 1.0, delay: 0.0, playbackMode: 'loop', play: true, visible: true, pinToViewport: true }
			],
			liteEffectsCounter: 2
		});

		const exportSVGs = {};

		// CHECKPOINT A: All 13 Camera Rig movements, timing, Prevent Overscan, Playhead Start Delay button, forward/backward scrub
		window.TimelinePlayer.seek(0.65);
		document.getElementById('btnCamDelayPlayhead').click();
		const camDelayVal = parseFloat(document.getElementById('camDelayNum').value);
		addCheck('Checkpoint-A', 'Camera Start Delay from Playhead (#btnCamDelayPlayhead)', Math.abs(camDelayVal - 0.65) < 0.02, 'camDelay=' + camDelayVal);
		setVal('camDelaySlider', 0.0); setVal('camDelayNum', 0.0);

		// 1. Guided Pan & Whip-Pan with Velocity-Linked Motion Blur
		window.applyCinematicCameraPreset('whip-pan-blur');
		setVal('camDurationSlider', 1.6); setVal('camDurationNum', 1.6);
		setVal('camHoldStartSlider', 0.4); setVal('camHoldStartNum', 0.4);
		setVal('camHoldEndSlider', 0.4); setVal('camHoldEndNum', 0.4);
		window.syncUIAfterHistoryRestore();

		const svgContainer = document.getElementById('svgContainer');
		window.TimelinePlayer.seek(0.1); // during start hold -> velocity=0 -> motion blur bypassed!
		const camRigHold0 = svgContainer.querySelector('.camera-rig')?.style.transform || '';
		const mbBypassHold0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		window.TimelinePlayer.seek(1.2); // mid whip-pan -> high velocity -> motion blur active!
		const camRigMid = svgContainer.querySelector('.camera-rig')?.style.transform || '';
		const mbActiveMid = svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		const mbStdMid = svgContainer.querySelector('#opt-mb-fe-blur')?.getAttribute('stdDeviation') || '';
		window.TimelinePlayer.seek(0.1); // reverse scrub back to hold
		const camRigRev0 = svgContainer.querySelector('.camera-rig')?.style.transform || '';
		const mbBypassRev0 = !svgContainer.querySelector('#opt-filter-root')?.hasAttribute('filter');
		addCheck('Checkpoint-A-D', 'Whip-Pan + Velocity-Linked Motion Blur (0px during holds, active mid-move, deterministic reverse scrub)',
			mbBypassHold0 && mbActiveMid && mbBypassRev0 && camRigHold0 !== camRigMid && camRigHold0 === camRigRev0,
			'mbStdMid=' + mbStdMid + ', holdBypass=' + mbBypassHold0 + ', revMatch=' + (camRigHold0 === camRigRev0));
		exportSVGs['01_whip_pan_velocity_blur'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 2. Push-In & Pull-Back with Focus Shift
		window.applyCinematicCameraPreset('slow-push-focus');
		setVal('camDurationSlider', 2.2); setVal('camDurationNum', 2.2);
		setVal('camHoldStartSlider', 0.2); setVal('camHoldStartNum', 0.2);
		setVal('camHoldEndSlider', 0.2); setVal('camHoldEndNum', 0.2);
		window.syncUIAfterHistoryRestore();
		exportSVGs['02_push_in_focus_shift'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		// 3. Camera Roll + Composable Camera Shake + Animated 2.5D Perspective Tilt
		setVal('cameraMotionSelect', 'camera-roll');
		setVal('camStartRollSlider', -14); setVal('camEndRollSlider', 14);
		setVal('camShakeIntensitySlider', 1.8); setVal('camShakeFreqSlider', 10);
		setVal('camShakeEnvelopeSelect', 'peak');
		setVal('effectSelect', 'chromatic-aberration');
		setVal('optModeSelect', 'animated');
		setVal('chkOptVelocityLink', true);
		window.syncUIAfterHistoryRestore();
		window.TimelinePlayer.seek(1.2);
		const rollTransformMid = svgContainer.querySelector('.camera-rig')?.style.transform || '';
		addCheck('Checkpoint-A', '2D Camera Roll + Stateless Camera Shake evaluation', rollTransformMid.includes('rotateZ('), 'transform=' + rollTransformMid);
		exportSVGs['03_camera_roll_shake'] = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));

		setVal('cameraMotionSelect', 'perspective-tilt');
		setVal('perspModeSelect', 'animated');
		setVal('perspTiltXSlider', 24); setVal('perspTiltYSlider', -12);
		setVal('perspEndTiltXSlider', -18); setVal('perspEndTiltYSlider', 15);
		setVal('camShakeIntensitySlider', 0);
		window.syncUIAfterHistoryRestore();
		window.TimelinePlayer.seek(0.2);
		const s3d0 = svgContainer.querySelector('#cameraStage3D')?.style.transform || '';
		window.TimelinePlayer.seek(1.3);
		const s3dMid = svgContainer.querySelector('#cameraStage3D')?.style.transform || '';
		addCheck('Checkpoint-A', 'Animated 2.5D Perspective Tilt stage transform evaluation', s3d0 !== s3dMid && s3dMid.includes('rotateX('), 's3dMid=' + s3dMid);

		// CHECKPOINT B: Multi-Stop Camera Journeys (3-stop Diagram Walkthrough), stage trajectory overlay & deleted target fallback
		window.applyCinematicCameraPreset('diagram-walkthrough');
		window.syncUIAfterHistoryRestore();
		const journeyPathD = document.getElementById('cameraJourneyPath')?.getAttribute('d') || '';
		const markerCount = document.querySelectorAll('#cameraStopMarkersGroup .camera-stop-marker').length;
		const exportedMultiStopSVG = window.serializeSVGForExport(window.buildFullSVG(window.SceneState.buildRenderState()));
		addCheck('Checkpoint-B', 'Multi-Stop Camera Journey stage trajectory & numbered stop markers (never emitted in exported SVG)',
			journeyPathD.startsWith('M ') && markerCount === 3 && !exportedMultiStopSVG.includes('cameraJourneyPath') && !exportedMultiStopSVG.includes('camera-stop-marker'),
			'markerCount=' + markerCount + ', pathLen=' + journeyPathD.length);
		exportSVGs['04_multistop_walkthrough'] = exportedMultiStopSVG;

		// Test deleting targeted Node #1 and verifying non-destructive fallback warning
		const savedNode1 = JSON.parse(JSON.stringify(window.DiagramNodes.getNode('1')));
		window.DiagramNodes.deleteNode('1');
		window.syncUIAfterHistoryRestore();
		const missingWarnEl = document.querySelector('#camStopsListContainer .cam-stop-missing-warning');
		const warnText = missingWarnEl ? missingWarnEl.textContent : '';
		addCheck('Checkpoint-B', 'Deleted camera stop target fallback warning ("Target missing — using saved position.")',
			warnText.includes('Target missing — using saved position.'), 'warnText=' + warnText);
		// Restore Node #1
		window.DiagramNodes.createNode(savedNode1);
		window.applyCinematicCameraPreset('diagram-walkthrough');
		window.syncUIAfterHistoryRestore();

		// CHECKPOINT C & E: Verify Pin to Viewport & Draft Preview Exporter modal controls
		const draftModal = document.getElementById('draftPreviewExportModal');
		const draftControls = ['draftExpFilename', 'draftExpScaleSelect', 'draftExpFpsSelect', 'draftExpFormatSelect', 'btnDraftExpCancel', 'btnDraftExpStart'];
		const allDraftControlsExist = draftControls.every(id => !!document.getElementById(id));
		const draftSelectCount = draftModal ? draftModal.querySelectorAll('select').length : 0;
		const draftInputCount = draftModal ? draftModal.querySelectorAll('input').length : 0;
		addCheck('Checkpoint-E', 'Compact Export Draft Preview dialog contains only Filename, Scale (25-100%), FPS (12-30), Format (MP4/WebP/APNG), Cancel & Export Preview',
			!!draftModal && allDraftControlsExist && draftSelectCount === 3 && draftInputCount === 1,
			'selects=' + draftSelectCount + ', inputs=' + draftInputCount);

		// Project Save/Load round-trip for Multi-Stop Camera, Optical Coordination, and Pin to Viewport
		const savedStateJson = window.ProjectManager.serializeStudioState();
		window.ProjectManager.resetToNewProject();
		window.ProjectManager.applyStudioState(savedStateJson);
		const restoredSt = window.SceneState.buildRenderState();
		const restoredNode3 = window.DiagramNodes.getNode('3');
		const restoredLite2 = window.LiteEffects.getLiteEffect('2');
		addCheck('Checkpoint-F', 'Project save/load round-trip preserves Multi-Stop Camera, Optical Coordination & Pin to Viewport',
			restoredSt.camera.motion === 'multi-stop' && restoredSt.camera.stops.length === 3 && restoredSt.optical.coord.syncTiming === 'camera-stops' && Boolean(restoredNode3 && restoredNode3.pinToViewport) && Boolean(restoredLite2 && restoredLite2.pinToViewport),
			'motion=' + restoredSt.camera.motion + ', stops=' + restoredSt.camera.stops.length + ', node3Pinned=' + !!(restoredNode3 && restoredNode3.pinToViewport));

		// Build 1280x1280 @ 30 FPS flagship mixed-animation SVG (Multi-Stop Camera + Coordinated Focus Pull + Pinned HUD + Nodes + Flow + Lite)
		setVal('canvasWidthInput', 1280);
		setVal('canvasHeightInput', 1280);
		setVal('canvasPresetSelect', 'custom');
		setVal('durationSlider', 2.0);
		setVal('durationNum', 2.0);
		window.applyCinematicCameraPreset('slow-push-focus');
		setVal('camDurationSlider', 1.6); setVal('camDurationNum', 1.6);
		setVal('camHoldStartSlider', 0.1); setVal('camHoldStartNum', 0.1);
		setVal('camHoldEndSlider', 0.1); setVal('camHoldEndNum', 0.1);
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
	report.BrowserChecks = append(pixelChecks, suiteOut.Checks...)
	for _, c := range report.BrowserChecks {
		if !c.Passed {
			report.AllPassed = false
		}
	}

	cancel()
	cancelAlloc()

	// Export & decode verification across WebP, APNG, MP4 for Camera Rig modes
	camKeys := []string{"01_whip_pan_velocity_blur", "02_push_in_focus_shift", "03_camera_roll_shake", "04_multistop_walkthrough"}
	for _, k := range camKeys {
		svgStr := suiteOut.ExportSVGs[k]
		expRes, err := runExportBundleAndVerify(context.Background(), tmpDir, k, svgStr, 180, 180, 10, 2.4, [][2]int{{0, 11}, {4, 16}})
		if err != nil || !expRes.Passed {
			report.AllPassed = false
		}
		report.CameraExports = append(report.CameraExports, expRes)
	}

	// Draft Preview Export verification: 25% scale (320x320 @ 12 FPS) and 50% scale (640x640 @ 15 FPS) of the 1280x1280 scene across WebP, APNG, MP4
	draft25, err := runExportBundleAndVerify(context.Background(), tmpDir, "draft_25pct_320x320_12fps", suiteOut.Mixed1280SVG, 320, 320, 12, 2.0, [][2]int{{0, 12}, {4, 18}})
	if err != nil || !draft25.Passed {
		report.AllPassed = false
	}
	report.DraftExports = append(report.DraftExports, draft25)

	draft50, err := runExportBundleAndVerify(context.Background(), tmpDir, "draft_50pct_640x640_15fps", suiteOut.Mixed1280SVG, 640, 640, 15, 2.0, [][2]int{{0, 15}, {5, 22}})
	if err != nil || !draft50.Passed {
		report.AllPassed = false
	}
	report.DraftExports = append(report.DraftExports, draft50)

	// Full 1280x1280 @ 30 FPS mixed-animation export (2.0s = 60 frames across WebP, APNG, MP4)
	mixedRes, err := runExportBundleAndVerify(context.Background(), tmpDir, "mixed_1280x1280_30fps", suiteOut.Mixed1280SVG, 1280, 1280, 30, 2.0, [][2]int{{0, 25}, {12, 45}})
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
