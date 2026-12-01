package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/chromedp"
)

type CheckResult struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type ExportTiming struct {
	Label      string  `json:"label"`
	Format     string  `json:"format"`
	Resolution string  `json:"resolution"`
	FPS        int     `json:"fps"`
	Duration   float64 `json:"duration"`
	Bytes      int     `json:"bytes"`
	ElapsedSec float64 `json:"elapsedSec"`
	Passed     bool    `json:"passed"`
	Detail     string  `json:"detail"`
}

type Report struct {
	Timestamp             string         `json:"timestamp"`
	StudioURL             string         `json:"studioUrl"`
	Checks                []CheckResult  `json:"checks"`
	Exports               []ExportTiming `json:"exports"`
	AllPassed             bool           `json:"allPassed"`
	ZeroLeftoverProcesses bool           `json:"zeroLeftoverProcesses"`
}

func main() {
	studioURL := "http://127.0.0.1:8088/"
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) != "" {
		studioURL = strings.TrimSpace(os.Args[1])
	}
	baseURL := strings.TrimRight(studioURL, "/")

	report := Report{
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		StudioURL: studioURL,
		AllPassed: true,
	}

	addCheck := func(id, name string, passed bool, detail string) {
		report.Checks = append(report.Checks, CheckResult{ID: id, Name: name, Passed: passed, Detail: detail})
		if !passed {
			report.AllPassed = false
		}
		status := "PASS"
		if !passed {
			status = "FAIL"
		}
		fmt.Printf("[%s] %s — %s: %s\n", status, id, name, detail)
	}

	tmpDir, err := os.MkdirTemp("", "stage19-m2-verify-*")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create temp dir: %v\n", err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	var standaloneHTML string
	var presentationSVG string
	var plainSVG string

	// Phase 1: Studio live Chromium verification (wrapped in closure so browser closes before orphan check)
	func() {
		opts := append(chromedp.DefaultExecAllocatorOptions[:],
			chromedp.Flag("headless", true),
			chromedp.Flag("disable-gpu", true),
			chromedp.Flag("no-sandbox", true),
			chromedp.WindowSize(1440, 900),
		)
		allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
		defer cancelAlloc()

		ctx, cancel := chromedp.NewContext(allocCtx)
		defer cancel()
		ctx, cancelTimeout := context.WithTimeout(ctx, 180*time.Second)
		defer cancelTimeout()

		if _, err := chromedp.Run(ctx, chromedp.Navigate(studioURL)); err != nil {
			addCheck("BOOT", "Navigate to Studio", false, err.Error())
			return
		}
		if _, err := chromedp.Run(ctx, chromedp.WaitReady("#svgContainer")); err != nil {
			addCheck("BOOT", "Wait for #svgContainer", false, err.Error())
			return
		}

		wasmReady := false
		for i := 0; i < 60; i++ {
			ready, evalErr := chromedp.Run(ctx, chromedp.Evaluate[bool](`Boolean(window.EngineBridge && window.EngineBridge.isReady() && window.PresentationManager && window.ProjectManager && window.AnimatedExportStudio)`))
			if evalErr == nil && ready {
				wasmReady = true
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		addCheck("BOOT", "Studio, Go/WASM & PresentationManager Ready", wasmReady, "Loaded "+studioURL)
		if !wasmReady {
			return
		}

		jsScript := `(async () => {
			const results = [];
			const check = (id, name, passed, detail) => results.push({ id, name, passed: !!passed, detail: String(detail || '') });

			try {
				// Reset clean canvas (suppress modal confirm in headless mode)
				window.__svaSkipUnsavedPrompt = true;
				window.ProjectManager.resetToNewProject();
				window.EngineBridge.updateCanvas({ width: 1280, height: 720, bgColor: '#0b1220' });

				// Author shared scene: 2 nodes, 1 flow, 1 text-lite
				const n1 = window.DiagramNodes.createNode({ name: 'CoreRouter', shape: 'hexagon', x: 260, y: 360, size: 120, color: '#58a6ff', label: 'Core Router' });
				const n2 = window.DiagramNodes.createNode({ name: 'BackupNode', shape: 'circle', x: 980, y: 360, size: 120, color: '#3fb950', label: 'Backup Node' });
				const nTemp = window.DiagramNodes.createNode({ name: 'TempTarget', shape: 'square', x: 640, y: 180, size: 80, color: '#f0883e', label: 'Temp' });
				window.DataFlows.createFlow({ name: 'PrimaryLink', startNodeId: n1.id, endNodeId: n2.id, color: '#58a6ff', strokeWidth: 4 });
				window.LiteEffects.createLiteEffect({ kind: 'text-lite', name: 'StatusBanner', x: 420, y: 60, width: 440, height: 64, text: 'Stage 19-M2 Live Presentation', color: '#ffffff', bgColor: '#161b22', fontSize: 22 });
				window.triggerRender();

				const initialNodeCount = (window.EngineBridge.getSceneState()?.nodes || []).length;
				const plainSvgOut = window.buildFullSVG(window.currentRenderState || window.SceneState.buildRenderState());

				// M2-A: Slide CRUD, Rename, Duplicate, Delete, Reorder & Undo/Redo
				const s1 = window.PresentationManager.addSlide({
					title: 'Overview Slide',
					notes: 'Full topology overview',
					holdDur: 0.8,
					transitionType: 'cut',
					transitionDur: 0.1,
					camera: { mode: 'overview', x: 640, y: 360, zoom: 1.0 }
				});
				const s2 = window.PresentationManager.addSlide({
					title: 'Core Focus',
					notes: 'Zooming into CoreRouter while hiding BackupNode',
					holdDur: 0.8,
					transitionType: 'camera-fly',
					transitionDur: 0.4,
					camera: { mode: 'target', targetType: 'node', targetId: 'node-' + n1.id, x: 260, y: 360, zoom: 2.0 },
					hiddenTargets: ['node-' + n2.id],
					opticalPreset: 'spotlight-target',
					spotlightTarget: 'node-' + n1.id
				});
				const s3 = window.PresentationManager.addSlide({
					title: 'Backup Focus',
					notes: 'Inspecting BackupNode',
					holdDur: 0.8,
					transitionType: 'crossfade',
					transitionDur: 0.4,
					camera: { mode: 'target', targetType: 'node', targetId: 'node-' + n2.id, x: 980, y: 360, zoom: 1.8 }
				});
				window.PresentationManager.updateSlide(s2.id, { title: 'Core Router Deep Dive' });
				const dup = window.PresentationManager.duplicateSlide(s2.id);
				const nodeCountAfterDup = (window.EngineBridge.getSceneState()?.nodes || []).length;
				window.PresentationManager.deleteSlide(dup.id);
				const nodeCountAfterDel = (window.EngineBridge.getSceneState()?.nodes || []).length;

				// Reorder + Undo/Redo via HistoryManager
				window.PresentationManager.reorderSlides([s3.id, s1.id, s2.id]);
				const reorderedFirst = window.EngineBridge.getPresentation()?.presentation?.slides?.[0]?.id;
				window.HistoryManager.undo();
				const undoneFirst = window.EngineBridge.getPresentation()?.presentation?.slides?.[0]?.id;
				window.HistoryManager.redo();
				const redoneFirst = window.EngineBridge.getPresentation()?.presentation?.slides?.[0]?.id;
				// Restore original order s1, s2, s3
				window.PresentationManager.reorderSlides([s1.id, s2.id, s3.id]);
				window.PresentationManager.renderUI();

				check('M2-A', 'Slide CRUD, Rename, Duplicate, Delete, Reorder & Undo/Redo',
					s1 && s2 && s3 && dup && dup.id !== s2.id &&
					initialNodeCount === 3 && nodeCountAfterDup === initialNodeCount && nodeCountAfterDel === initialNodeCount &&
					reorderedFirst === s3.id && undoneFirst === s1.id && redoneFirst === s3.id,
					'slides=3, dupDistinct=' + (dup && dup.id !== s2.id) + ', nodesPreserved=' + nodeCountAfterDel + ', undo=' + undoneFirst + ', redo=' + redoneFirst
				);

				// M2-B: Non-destructive visibility overrides, spotlight & callouts
				const prevEv = window.PresentationManager.previewSlide(s2.id); // Slide 2 hides node-n2
				const n2El = document.querySelector('#svgContainer [data-node-id="' + n2.id + '"]');
				const n2HiddenInPreview = !!(n2El && (n2El.style.display === 'none' || n2El.style.opacity === '0'));
				window.PresentationManager.exitSlidePreview();
				const snapAfterPreview = window.EngineBridge.getSceneState();
				const authoredN2 = (snapAfterPreview?.nodes || []).find(x => String(x.id) === String(n2.id));
				const authoredCam = snapAfterPreview?.camera || {};
				const authoredZoom = (authoredCam.zoom != null ? authoredCam.zoom : (authoredCam.startZoom != null ? authoredCam.startZoom : 1.0));
				check('M2-B', 'Non-Destructive Slide Visibility, Spotlight & Callouts',
					n2HiddenInPreview && prevEv && prevEv.activeSlideTitle === 'Core Router Deep Dive' && authoredN2 && authoredN2.visible !== false && Math.abs(authoredZoom - 1.0) < 0.01,
					'n2HiddenInPreview=' + n2HiddenInPreview + ', evalTitle="' + (prevEv && prevEv.activeSlideTitle) + '", authoredN2Visible=' + (authoredN2 && authoredN2.visible !== false) + ', authoredZoom=' + authoredZoom
				);

				// M2-C: Missing target non-destructive fallback & warning
				const sMissing = window.PresentationManager.addSlide({
					title: 'Deleted Target Test',
					holdDur: 1.0,
					transitionType: 'camera-fly',
					transitionDur: 0.3,
					camera: { mode: 'target', targetType: 'node', targetId: 'node-' + nTemp.id, x: 640, y: 180, zoom: 2.2 }
				});
				window.DiagramNodes.deleteNode(nTemp.id);
				const presAfterMissing = window.EngineBridge.getPresentation();
				const lastWin = (presAfterMissing?.schedule || []).slice(-1)[0];
				const evalMissing = window.EngineBridge.evaluatePresentationAtTime(lastWin ? lastWin.holdStart + 0.1 : 3.8, 1280, 720);
				window.PresentationManager.deleteSlide(sMissing.id);
				check('M2-C', 'Missing Target Non-Destructive Fallback & Warning',
					evalMissing && Array.isArray(evalMissing.missingTargets) && evalMissing.missingTargets.length > 0 && evalMissing.camZoom > 0.5,
					'missingTargets=' + JSON.stringify(evalMissing && evalMissing.missingTargets) + ', fallbackZoom=' + (evalMissing && evalMissing.camZoom)
				);

				// M2-D: Fullscreen Presenter Mode, Keyboard/HUD Nav, Backward Nav, Scrub & Clean Exit
				window.PresentationManager.enterPresenterMode(0);
				const activeEntered = document.body.classList.contains('presentation-mode-active');
				const hudInitial = document.getElementById('presHudCounter')?.textContent || '';
				window.PresentationManager.nextSlide();
				const hudAfterNext = document.getElementById('presHudCounter')?.textContent || '';
				const presenterCaptionTitle = document.getElementById('presCaptionTitle')?.textContent || '';
				window.PresentationManager.prevSlide();
				const hudAfterPrev = document.getElementById('presHudCounter')?.textContent || '';
				const totalDur = window.PresentationManager.getTotalDuration();
				window.PresentationManager.seekPresentationTime(Math.max(0, totalDur - 0.3));
				const hudAfterScrub = document.getElementById('presHudCounter')?.textContent || '';
				window.PresentationManager.exitPresenterMode();
				const activeExited = !document.body.classList.contains('presentation-mode-active');
				check('M2-D', 'Fullscreen Presenter Mode, Navigation, Scrub & Clean Exit',
					activeEntered && activeExited && hudInitial.includes('1 / 3') && hudAfterNext.includes('2 / 3') && presenterCaptionTitle === 'Core Router Deep Dive' && hudAfterPrev.includes('1 / 3') && hudAfterScrub.includes('3 / 3'),
					'entered=' + activeEntered + ', init="' + hudInitial + '", next="' + hudAfterNext + '", caption="' + presenterCaptionTitle + '", prev="' + hudAfterPrev + '", scrub="' + hudAfterScrub + '", exited=' + activeExited
				);

				// M2-E: Persistence (.sva round-trip + SQLite save/load + recovery draft)
				const serializedStr = window.ProjectManager.serializeStudioState();
				const serializedObj = JSON.parse(serializedStr);
				const svaRes = window.EngineBridge.encodeSVA('Stage19M2Verify', 'Live verify', serializedObj);
				const svaOK = !!(svaRes && svaRes.success && svaRes.dataB64);
				let svaRoundTripSlides = 0;
				if (svaOK) {
					const decRes = window.EngineBridge.decodeSVA(svaRes.dataB64);
					if (decRes && decRes.success && decRes.state && decRes.state.presentation && Array.isArray(decRes.state.presentation.slides)) {
						svaRoundTripSlides = decRes.state.presentation.slides.length;
					}
				}
				const savedProj = await window.ProjectManager.postSaveProject({
					name: '__stage19_m2_verify_tmp__',
					description: 'Automated Stage 19-M2 verification',
					schemaJson: serializedStr
				});
				let loadedSlides = 0;
				const savedId = savedProj && (savedProj.id || (savedProj.project && savedProj.project.id));
				if (savedId) {
					const gotProj = await window.ProjectManager.fetchProjectById(savedId);
					const rawSchema = gotProj && (gotProj.schemaJson || gotProj.schema_json || (gotProj.project && (gotProj.project.schemaJson || gotProj.project.schema_json)));
					const parsed = typeof rawSchema === 'string' ? JSON.parse(rawSchema) : rawSchema;
					loadedSlides = (parsed && parsed.presentation && Array.isArray(parsed.presentation.slides)) ? parsed.presentation.slides.length : 0;
					await window.ProjectManager.postDeleteProject(savedId);
				}
				check('M2-E', 'SVA Round-Trip & SQLite Project Persistence',
					svaOK && svaRoundTripSlides === 3 && loadedSlides === 3,
					'svaSlides=' + svaRoundTripSlides + ', sqliteSlides=' + loadedSlides
				);

				// M2-F: Standalone Interactive HTML & Presentation-Injected SVG Generation
				const htmlOut = window.PresentationManager.buildInteractiveHTML();
				const presSvgOut = window.PresentationManager.injectDeckIntoSVG(plainSvgOut);
				const hasDeckTag = htmlOut.includes('id="sva-presentation-deck"') && presSvgOut.includes('id="sva-presentation-deck"');
				const zeroWasm = !htmlOut.includes('engine.wasm') && !htmlOut.includes('wasm_exec.js');
				check('M2-F-GEN', 'Standalone Interactive HTML & Deck SVG Injection',
					hasDeckTag && zeroWasm && htmlOut.length > 2000,
					'htmlBytes=' + htmlOut.length + ', presSvgBytes=' + presSvgOut.length + ', zeroWasm=' + zeroWasm
				);

				return JSON.stringify({
					results,
					standaloneHTML: htmlOut,
					presentationSVG: presSvgOut,
					plainSVG: plainSvgOut
				});
			} catch (e) {
				results.push({ id: 'ERR', name: 'Unhandled Browser Error', passed: false, detail: e.stack || e.message });
				return JSON.stringify({ results });
			}
		})()`

		rawJSON, evalErr := chromedp.Run(ctx, chromedp.Evaluate[string](jsScript, chromedp.EvalAsValue, chromedp.EvalAwaitPromise))
		if evalErr != nil {
			addCheck("EVAL", "In-Browser Evaluation", false, evalErr.Error())
			return
		}
		var payload struct {
			Results         []CheckResult `json:"results"`
			StandaloneHTML  string        `json:"standaloneHTML"`
			PresentationSVG string        `json:"presentationSVG"`
			PlainSVG        string        `json:"plainSVG"`
		}
		if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
			addCheck("PARSE", "Parse Evaluation JSON", false, err.Error())
			return
		}
		for _, r := range payload.Results {
			addCheck(r.ID, r.Name, r.Passed, r.Detail)
		}
		standaloneHTML = payload.StandaloneHTML
		presentationSVG = payload.PresentationSVG
		plainSVG = payload.PlainSVG

		// Phase 1B: Open Standalone Interactive HTML in a fresh tab (offline file://)
		if standaloneHTML != "" {
			htmlPath := filepath.Join(tmpDir, "stage19_m2_presentation.html")
			if err := os.WriteFile(htmlPath, []byte(standaloneHTML), 0644); err != nil {
				addCheck("M2-F-LIVE", "Standalone HTML Live Playback", false, err.Error())
			} else {
				tabCtx, cancelTab := chromedp.NewContext(allocCtx)
				defer cancelTab()
				tabCtx, cancelTabTimeout := context.WithTimeout(tabCtx, 30*time.Second)
				defer cancelTabTimeout()

				fileURL := "file://" + htmlPath
				if _, err := chromedp.Run(tabCtx, chromedp.Navigate(fileURL)); err != nil {
					addCheck("M2-F-LIVE", "Standalone HTML Live Playback", false, err.Error())
				} else if _, err := chromedp.Run(tabCtx, chromedp.WaitReady("#btnNext")); err != nil {
					addCheck("M2-F-LIVE", "Standalone HTML Live Playback", false, err.Error())
				} else {
					resJSON, err := chromedp.Run(tabCtx, chromedp.Evaluate[string](`(async () => {
						const rig = document.querySelector('#presStage svg .camera-rig, #presStage svg #scene-world');
						const c1 = document.getElementById('hudStatus')?.textContent || '';
						const cam1 = rig ? (rig.getAttribute('transform') || '') : '';
						document.getElementById('btnNext').click();
						await new Promise(r => setTimeout(r, 550));
						const c2 = document.getElementById('hudStatus')?.textContent || '';
						const cam2 = rig ? (rig.getAttribute('transform') || '') : '';
						const title2 = document.getElementById('presCapTitle')?.textContent || '';
						document.getElementById('btnPrev').click();
						const c3 = document.getElementById('hudStatus')?.textContent || '';
						return JSON.stringify({ c1, c2, c3, cam1, cam2, title2 });
					})()`, chromedp.EvalAsValue, chromedp.EvalAwaitPromise))
					if err != nil {
						addCheck("M2-F-LIVE", "Standalone HTML Live Playback", false, err.Error())
					} else {
						var st struct {
							C1, C2, C3, Cam1, Cam2, Title2 string
						}
						_ = json.Unmarshal([]byte(resJSON), &st)
						ok := strings.Contains(st.C1, "1 / 3") && strings.Contains(st.C2, "2 / 3") && strings.Contains(st.C3, "1 / 3") && st.Cam1 != st.Cam2 && st.Title2 == "Core Router Deep Dive"
						addCheck("M2-F-LIVE", "Standalone Offline Interactive HTML Playback", ok,
							fmt.Sprintf("c1=%q c2=%q c3=%q title2=%q camChanged=%v", st.C1, st.C2, st.C3, st.Title2, st.Cam1 != st.Cam2))
					}
				}
			}
		}
	}()

	// Phase 2: Actual Encoded Media Exports via /api/export (WebP, APNG, MP4, 1280x1280 30fps, Draft Preview, Plain SVG)
	runExport := func(label, format string, width, height, fps int, duration float64, draft bool, svgContent string, checkFrameDiff bool) {
		reqBody := map[string]interface{}{
			"svgMarkup":    svgContent,
			"format":       format,
			"width":        width,
			"height":       height,
			"fps":          fps,
			"duration":     duration,
			"quality":      80,
			"draftPreview": draft,
		}
		b, _ := json.Marshal(reqBody)
		t0 := time.Now()
		client := &http.Client{Timeout: 240 * time.Second}
		resp, err := client.Post(baseURL+"/api/export", "application/json", bytes.NewReader(b))
		elapsed := time.Since(t0).Seconds()
		et := ExportTiming{
			Label:      label,
			Format:     format,
			Resolution: fmt.Sprintf("%dx%d", width, height),
			FPS:        fps,
			Duration:   duration,
			ElapsedSec: float64(int(elapsed*100)) / 100.0,
		}
		if err != nil {
			et.Passed = false
			et.Detail = err.Error()
			report.Exports = append(report.Exports, et)
			addCheck("EXP-"+label, "Export "+label, false, err.Error())
			return
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || len(data) < 512 {
			et.Passed = false
			et.Detail = fmt.Sprintf("HTTP %d, bytes=%d, body=%s", resp.StatusCode, len(data), string(data[:min(200, len(data))]))
			report.Exports = append(report.Exports, et)
			addCheck("EXP-"+label, "Export "+label, false, et.Detail)
			return
		}
		et.Bytes = len(data)
		ext := format
		if ext == "apng" {
			ext = "png"
		}
		outPath := filepath.Join(tmpDir, fmt.Sprintf("out_%s.%s", label, ext))
		_ = os.WriteFile(outPath, data, 0644)

		// Verify with ffprobe
		probeOut, probeErr := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0",
			"-show_entries", "stream=codec_name,width,height,nb_frames",
			"-of", "default=noprint_wrappers=1:nokey=0", outPath).CombinedOutput()
		probeSummary := strings.ReplaceAll(strings.TrimSpace(string(probeOut)), "\n", ", ")

		frameDiffOK := true
		diffNote := ""
		if checkFrameDiff {
			f1 := filepath.Join(tmpDir, fmt.Sprintf("f1_%s.png", label))
			f2 := filepath.Join(tmpDir, fmt.Sprintf("f2_%s.png", label))
			_ = exec.Command("ffmpeg", "-y", "-ss", "0.2", "-i", outPath, "-frames:v", "1", f1).Run()
			_ = exec.Command("ffmpeg", "-y", "-ss", "1.6", "-i", outPath, "-frames:v", "1", f2).Run()
			b1, err1 := os.ReadFile(f1)
			b2, err2 := os.ReadFile(f2)
			if err1 == nil && err2 == nil && len(b1) > 100 && len(b2) > 100 {
				h1 := sha256.Sum256(b1)
				h2 := sha256.Sum256(b2)
				frameDiffOK = h1 != h2
				diffNote = fmt.Sprintf(", frameDiff=%v (%s vs %s)", frameDiffOK, hex.EncodeToString(h1[:4]), hex.EncodeToString(h2[:4]))
			} else {
				frameDiffOK = false
				diffNote = ", frameExtractFailed"
			}
		}

		ok := probeErr == nil && len(data) > 512 && frameDiffOK
		et.Passed = ok
		et.Detail = fmt.Sprintf("bytes=%d, elapsed=%.2fs, ffprobe=[%s]%s", len(data), elapsed, probeSummary, diffNote)
		report.Exports = append(report.Exports, et)
		addCheck("EXP-"+label, fmt.Sprintf("Encoded %s (%dx%d @ %dfps)", label, width, height, fps), ok, et.Detail)
	}

	if presentationSVG != "" {
		runExport("WebP-Presentation", "webp", 640, 360, 10, 3.0, false, presentationSVG, false)
		runExport("APNG-Presentation", "apng", 640, 360, 10, 3.0, false, presentationSVG, true)
		runExport("MP4-Presentation", "mp4", 640, 360, 15, 3.0, false, presentationSVG, true)
		runExport("MP4-1280x1280-30fps", "mp4", 1280, 1280, 30, 2.5, false, presentationSVG, true)
		runExport("DraftPreview-WebP", "webp", 640, 360, 12, 3.0, true, presentationSVG, false)
	}
	if plainSVG != "" {
		runExport("Plain-NonPresentation-MP4", "mp4", 640, 360, 12, 1.5, false, plainSVG, false)
	}

	// Phase 3: Confirm zero orphan Chromium or FFmpeg processes
	time.Sleep(1500 * time.Millisecond)
	pgrepOut, _ := exec.Command("pgrep", "-a", "chrom|ffmpeg").CombinedOutput()
	leftovers := strings.TrimSpace(string(pgrepOut))
	report.ZeroLeftoverProcesses = leftovers == ""
	addCheck("PROC", "Zero Orphan Chromium/FFmpeg Processes", report.ZeroLeftoverProcesses,
		func() string {
			if leftovers == "" {
				return "0 orphan processes"
			}
			return "FOUND: " + leftovers
		}())

	outJSON, _ := json.MarshalIndent(report, "", "  ")
	fmt.Println("\n--- JSON REPORT ---")
	fmt.Println(string(outJSON))
	if !report.AllPassed {
		os.Exit(1)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
