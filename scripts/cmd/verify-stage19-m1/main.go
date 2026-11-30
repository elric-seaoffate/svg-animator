package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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

type Report struct {
	Timestamp             string        `json:"timestamp"`
	StudioURL             string        `json:"studioUrl"`
	Checks                []CheckResult `json:"checks"`
	AllPassed             bool          `json:"allPassed"`
	ZeroLeftoverProcesses bool          `json:"zeroLeftoverProcesses"`
}

func main() {
	studioURL := "http://192.168.100.40:8088/"
	if len(os.Args) > 1 && strings.TrimSpace(os.Args[1]) != "" {
		studioURL = strings.TrimSpace(os.Args[1])
	}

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
	ctx, cancelTimeout := context.WithTimeout(ctx, 120*time.Second)
	defer cancelTimeout()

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

	// Navigate and wait for WASM engine ready
	if _, err := chromedp.Run(ctx, chromedp.Navigate(studioURL)); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to navigate to %s: %v\n", studioURL, err)
		os.Exit(1)
	}
	if _, err := chromedp.Run(ctx, chromedp.WaitReady("#svgContainer")); err != nil {
		fmt.Fprintf(os.Stderr, "Failed waiting for #svgContainer: %v\n", err)
		os.Exit(1)
	}
	wasmReady := false
	for i := 0; i < 60; i++ {
		ready, evalErr := chromedp.Run(ctx, chromedp.Evaluate[bool](`Boolean(window.EngineBridge && typeof window.EngineBridge.isReady === 'function' && window.EngineBridge.isReady() && window.ProjectManager && window.Stage)`))
		if evalErr == nil && ready {
			wasmReady = true
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	addCheck("BOOT", "Studio & Go/WASM Ready", wasmReady, "Loaded "+studioURL+" with active Go/WASM engine")

	// Run M1-1, M1-2, M1-4, M1-5, M1-6 in-browser checks
	evalJSON, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(async () => {
		const results = [];
		const push = (id, name, passed, detail) => results.push({ id, name, passed: !!passed, detail: String(detail || '') });

		window.__svaSkipUnsavedPrompt = true;
		window.ProjectManager.resetToNewProject();

		// --- M1-1: .sva Round-Trip with Stage 18 Camera/Optics + Rotated Node/Image ---
		try {
			const n1 = window.DiagramNodes.createNode({ shape: 'rounded', x: 25, y: 35, text: 'S19 Node', width: 160, height: 80, rotation: 35, anim: 'slide-up', animDelay: 1.5 });
			const img1 = window.ImageObjects.createImage({
				name: 'S19 Card',
				src: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
				mime: 'image/png',
				x: 55, y: 55, width: 140, height: 90, rotation: -60, opacity: 1.0
			});
			const camSel = document.getElementById('cameraMotionSelect');
			if (camSel) { camSel.value = 'multi-stop'; camSel.dispatchEvent(new Event('change')); }
			window._cameraJourneyStops = [
				{ id: 'stop-1', label: 'Start', x: 25, y: 30, zoom: 1.2, holdDur: 1.0, travelDur: 1.5 },
				{ id: 'stop-2', label: 'End', x: 75, y: 70, zoom: 2.0, roll: 10, holdDur: 1.0, travelDur: 1.5 }
			];
			const effSel = document.getElementById('effectSelect');
			if (effSel) { effSel.value = 'focus-pull'; effSel.dispatchEvent(new Event('change')); }
			const blurSl = document.getElementById('startBlurSlider');
			if (blurSl) { blurSl.value = '12'; blurSl.dispatchEvent(new Event('input')); }
			if (typeof window.triggerRender === 'function') window.triggerRender();

			const raw = JSON.parse(window.ProjectManager.serializeStudioState());
			const enc = window.EngineBridge.encodeSVA('S19M1', 'Live Check', raw);
			const dec = enc && enc.success ? window.EngineBridge.decodeSVA(enc.dataB64) : null;
			const decObj = dec && dec.success ? (typeof dec.state === 'string' ? JSON.parse(dec.state) : dec.state) : null;
			const decN = decObj && (decObj.nodes || []).find((n) => String(n.id) === String(n1.id));
			const decI = decObj && (decObj.images || []).find((i) => String(i.id) === String(img1.id));
			const ok = !!(decObj && decObj.camera && decObj.camera.motion === 'multi-stop' && Array.isArray(decObj.camera.stops) && decObj.camera.stops.length === 2 && decObj.optical && decObj.optical.type === 'focus-pull' && decN && Number(decN.rotation) === 35 && decI && Number(decI.rotation) === -60);
			push('M1-1', '.sva Round-Trip (Stage 18 Camera/Optics + Rotation)', ok, ok ? 'multi-stop(2), focus-pull, nodeRot=35, imgRot=-60 preserved' : JSON.stringify({ cam: decObj && decObj.camera, opt: decObj && decObj.optical, nRot: decN && decN.rotation, iRot: decI && decI.rotation }));
		} catch (e) {
			push('M1-1', '.sva Round-Trip', false, e.message);
		}

		// --- M1-2: Go/WASM Undo/Redo DOM & Control Synchronization ---
		try {
			window.ProjectManager.resetToNewProject();
			const nU = window.DiagramNodes.createNode({ shape: 'rounded', x: 40, y: 40, text: 'Undo Node', width: 150, height: 70, rotation: 0 });
			// Step 1: initial baseline state
			document.getElementById('cameraMotionSelect').value = 'static';
			document.getElementById('cameraMotionSelect').dispatchEvent(new Event('change'));
			document.getElementById('effectSelect').value = 'none';
			document.getElementById('effectSelect').dispatchEvent(new Event('change'));
			if (typeof window.triggerRender === 'function') window.triggerRender();
			window.HistoryManager.recordImmediate();
			const step1Cam = (window.EngineBridge.getCamera() || {}).motion;

			// Step 2: change camera, optical, and node rotation
			document.getElementById('cameraMotionSelect').value = 'ken-burns';
			document.getElementById('cameraMotionSelect').dispatchEvent(new Event('change'));
			document.getElementById('effectSelect').value = 'vignette';
			document.getElementById('effectSelect').dispatchEvent(new Event('change'));
			window.DiagramNodes.updateNode(nU.id, { rotation: 45 });
			if (typeof window.triggerRender === 'function') window.triggerRender();
			window.HistoryManager.recordImmediate();
			const step2Cam = (window.EngineBridge.getCamera() || {}).motion;

			// Undo back until we reach the baseline (up to 6 steps)
			let stepsUndone = 0;
			const trace = [];
			for (let i = 0; i < 6; i++) {
				const c = document.getElementById('cameraMotionSelect').value;
				const o = document.getElementById('effectSelect').value;
				const r = Number((window.DiagramNodes.getNode(nU.id) || {}).rotation || 0);
				trace.push(c + '/' + o + '/' + r);
				if (c === 'static' && o === 'none' && r === 0) break;
				window.HistoryManager.undo();
				stepsUndone++;
			}
			const camAfterUndo = document.getElementById('cameraMotionSelect').value;
			const optAfterUndo = document.getElementById('effectSelect').value;
			const rotAfterUndo = Number((window.DiagramNodes.getNode(nU.id) || {}).rotation || 0);

			// Redo the exact same number of steps
			for (let i = 0; i < stepsUndone; i++) {
				window.HistoryManager.redo();
			}
			const camAfterRedo = document.getElementById('cameraMotionSelect').value;
			const optAfterRedo = document.getElementById('effectSelect').value;
			const rotAfterRedo = Number((window.DiagramNodes.getNode(nU.id) || {}).rotation || 0);

			const ok = (stepsUndone >= 1 && camAfterUndo === 'static' && optAfterUndo === 'none' && rotAfterUndo === 0 && camAfterRedo === 'ken-burns' && optAfterRedo === 'vignette' && rotAfterRedo === 45);
			push('M1-2', 'Go/WASM Undo/Redo DOM & Control Sync', ok, 'step1Cam=' + step1Cam + ' step2Cam=' + step2Cam + ' trace=' + trace.join('->') + ' undo=(' + camAfterUndo + ',' + optAfterUndo + ',' + rotAfterUndo + ') redo=(' + camAfterRedo + ',' + optAfterRedo + ',' + rotAfterRedo + ')');
		} catch (e) {
			push('M1-2', 'Go/WASM Undo/Redo DOM & Control Sync', false, e.message);
		}

		// --- M1-4a: Complex-Scene Hit-Testing Precedence ---
		try {
			window.ProjectManager.resetToNewProject();
			const bgNode = window.DiagramNodes.createNode({ shape: 'rect', x: 50, y: 50, text: 'Big Behind', width: 420, height: 240 });
			const topLite = window.LiteEffects.createLiteEffect({ kind: 'text-lite', text: 'Top Label', x: 640, y: 360, width: 160, height: 50 });
			if (typeof window.triggerRender === 'function') window.triggerRender();
			await new Promise((r) => setTimeout(r, 150));

			const liteEl = document.querySelector('#svgContainer [data-lite-id="' + topLite.id + '"]');
			let selectedType = '';
			let selectedId = '';
			if (liteEl) {
				const rect = liteEl.getBoundingClientRect();
				const cx = rect.left + rect.width / 2;
				const cy = rect.top + rect.height / 2;
				liteEl.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: cx, clientY: cy, button: 0, pointerId: 1 }));
				liteEl.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, cancelable: true, clientX: cx, clientY: cy, button: 0, pointerId: 1 }));
				const sel = window.AppCoordinator.getActiveSelection();
				selectedType = sel.type;
				selectedId = String(sel.id);
			}
			const ok = (selectedType === 'lite' && selectedId === String(topLite.id));
			push('M1-4a', 'Complex-Scene Hit-Testing Precedence (Lite over Large Node)', ok, 'selected=' + selectedType + ':' + selectedId + ' expected=lite:' + topLite.id + ' (bgNode=' + bgNode.id + ')');
		} catch (e) {
			push('M1-4a', 'Complex-Scene Hit-Testing Precedence', false, e.message);
		}

		// --- M1-4b: Playhead-Safe Save/Export on Mixed Stage 17/18 Animation Scene at Nonzero Playhead ---
		try {
			window.ProjectManager.resetToNewProject();
			const animNode = window.DiagramNodes.createNode({ shape: 'rounded', x: 30, y: 40, text: 'Anim Node', width: 180, height: 80, anim: 'slide-up', animDur: 2.0, animDelay: 1.5 });
			window.LiteEffects.createLiteEffect({ kind: 'pulse', x: 500, y: 300, width: 80, height: 80, delay: 1.0 });
			document.getElementById('cameraMotionSelect').value = 'multi-stop';
			document.getElementById('cameraMotionSelect').dispatchEvent(new Event('change'));
			window._cameraJourneyStops = [
				{ id: 'stop-1', label: 'A', x: 25, y: 30, zoom: 1.2, holdDur: 1.0, travelDur: 2.0 },
				{ id: 'stop-2', label: 'B', x: 75, y: 70, zoom: 2.1, roll: 12, holdDur: 1.0, travelDur: 2.0 }
			];
			document.getElementById('effectSelect').value = 'focus-pull';
			document.getElementById('effectSelect').dispatchEvent(new Event('change'));
			document.getElementById('startBlurSlider').value = '10';
			document.getElementById('startBlurSlider').dispatchEvent(new Event('input'));
			if (typeof window.triggerRender === 'function') window.triggerRender();
			await new Promise((r) => setTimeout(r, 100));

			const stateAtZero = window.ProjectManager.serializeStudioState();
			const svgAtZero = window.buildFullSVG(window.currentRenderState);

			// Scrub & pause at nonzero playhead t = 3.20s
			if (window.TimelinePlayer && typeof window.TimelinePlayer.seek === 'function') {
				window.TimelinePlayer.seek(3.2);
			}
			await new Promise((r) => setTimeout(r, 150));

			const stateAtScrub = window.ProjectManager.serializeStudioState();
			const svgAtScrub = window.buildFullSVG(window.currentRenderState);

			// Also verify Still Export initializes to current playhead (3.20s)
			let stillInitTime = -1;
			if (window.StillExportStudio && typeof window.StillExportStudio.open === 'function') {
				window.StillExportStudio.open();
				stillInitTime = parseFloat(document.getElementById('stillTimeSlider')?.value || '-1');
				if (typeof window.StillExportStudio.close === 'function') window.StillExportStudio.close();
			}

			const canon = (v) => {
				if (Array.isArray(v)) return v.map(canon);
				if (v && typeof v === 'object') {
					const out = {};
					Object.keys(v).sort().forEach((k) => { out[k] = canon(v[k]); });
					return out;
				}
				return v;
			};
			const parsedZero = JSON.parse(stateAtZero);
			const parsedScrub = JSON.parse(stateAtScrub);
			const sameNodes = JSON.stringify(canon(parsedZero.nodes)) === JSON.stringify(canon(parsedScrub.nodes));
			const sameCamera = JSON.stringify(canon(parsedZero.camera)) === JSON.stringify(canon(parsedScrub.camera));
			const sameOptical = JSON.stringify(canon(parsedZero.optical)) === JSON.stringify(canon(parsedScrub.optical));
			const sameSVG = (svgAtZero === svgAtScrub);
			const stillOk = Math.abs(stillInitTime - 3.2) < 0.05;
			const ok = sameNodes && sameCamera && sameOptical && sameSVG && stillOk;
			push('M1-4b', 'Playhead-Safe Save/Export (Mixed Stage 17/18 at t=3.2s) & Still Export Sync', ok, 'sameNodes=' + sameNodes + ' sameCamera=' + sameCamera + ' sameOptical=' + sameOptical + ' sameSVG=' + sameSVG + ' stillTime=' + stillInitTime);
		} catch (e) {
			push('M1-4b', 'Playhead-Safe Save/Export at Nonzero Playhead', false, e.message);
		}

		// --- M1-5: Mixed-Object Alignment, Distribution & Arrow Nudging ---
		try {
			window.ProjectManager.resetToNewProject();
			const nA = window.DiagramNodes.createNode({ shape: 'rounded', x: 20, y: 25, text: 'A', width: 100, height: 60 });
			const imgA = window.ImageObjects.createImage({
				name: 'ImgA',
				src: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
				mime: 'image/png',
				x: 50, y: 55, width: 100, height: 60, opacity: 1.0
			});
			const leA = window.LiteEffects.createLiteEffect({ kind: 'text-lite', text: 'C', x: 960, y: 500, width: 100, height: 60 });
			window.AppCoordinator.setMultiSelection([
				{ type: 'node', id: nA.id },
				{ type: 'image', id: imgA.id },
				{ type: 'lite', id: leA.id }
			], nA.id);

			const x0 = nA.x, lx0 = leA.x;
			window.AppCoordinator.moveSelectedNodes(4, 0);
			const movedOk = Math.abs(nA.x - (x0 + 4)) < 0.05 && leA.x > lx0 + 30;
			const alignOk = window.AppCoordinator.alignSelectedNodes('top');
			const distOk = window.AppCoordinator.distributeSelectedNodes('horizontal');
			const ok = movedOk && alignOk && distOk;
			push('M1-5', 'Universal Mixed-Object Move, Align & Distribute', ok, 'moved=' + movedOk + ' align=' + alignOk + ' dist=' + distOk);
		} catch (e) {
			push('M1-5', 'Universal Mixed-Object Move, Align & Distribute', false, e.message);
		}

		// --- M1-6: On-Canvas Resize & Rotation Handles + Preservation of Glow/Ripple ---
		try {
			window.ProjectManager.resetToNewProject();
			const nH = window.DiagramNodes.createNode({ shape: 'rounded', x: 50, y: 50, text: 'Handle Node', width: 160, height: 80, rotation: 0 });
			window.AppCoordinator.selectObject('node', nH.id);
			if (typeof window.triggerRender === 'function') window.triggerRender();
			await new Promise((r) => setTimeout(r, 100));

			const grp = document.getElementById('transformHandlesGroup');
			const handleCountNode = grp ? grp.querySelectorAll('[data-transform-handle]').length : 0;
			const hasRotateNode = !!(grp && grp.querySelector('[data-transform-handle="rotate"]'));

			// Test live handle drag (resize 'e' handle) + pointerup + blank-canvas click deselect
			const eHandle = grp ? grp.querySelector('[data-transform-handle="e"]') : null;
			let dragCleared = false;
			let widthChanged = false;
			let deselectedOnBlank = false;
			if (eHandle) {
				const initW = nH.width;
				const hRect = eHandle.getBoundingClientRect();
				const hx = hRect.left + hRect.width / 2;
				const hy = hRect.top + hRect.height / 2;
				eHandle.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: hx, clientY: hy, button: 0, pointerId: 2 }));
				window.Stage.previewBox.dispatchEvent(new PointerEvent('pointermove', { bubbles: true, cancelable: true, clientX: hx + 40, clientY: hy, button: 0, pointerId: 2 }));
				window.Stage.previewBox.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, cancelable: true, clientX: hx + 40, clientY: hy, button: 0, pointerId: 2 }));
				dragCleared = !window.Stage.isTransformDragging;
				widthChanged = (window.DiagramNodes.getNode(nH.id).width > initW);

				// Click blank canvas (top-left corner far from centered node) to deselect
				const pRect = window.Stage.previewBox.getBoundingClientRect();
				const bx = pRect.left + 15;
				const by = pRect.top + 15;
				window.Stage.previewBox.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, clientX: bx, clientY: by, button: 0, pointerId: 3 }));
				window.Stage.previewBox.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, cancelable: true, clientX: bx, clientY: by, button: 0, pointerId: 3 }));
				const selAfterBlank = window.AppCoordinator.getActiveSelection();
				deselectedOnBlank = (!selAfterBlank || selAfterBlank.id === null) && (!grp || grp.style.display === 'none');
			}

			// Verify Image shows handles
			const imgH = window.ImageObjects.createImage({
				name: 'Handle Img',
				src: 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
				mime: 'image/png',
				x: 30, y: 30, width: 120, height: 80, opacity: 1.0
			});
			window.AppCoordinator.selectObject('image', imgH.id);
			const handleCountImg = grp ? grp.querySelectorAll('[data-transform-handle]').length : 0;

			// Verify Glow hides transform handles (preserving specialised manipulation)
			const gl = window.Glows.addGlow(70, 70);
			window.AppCoordinator.selectObject('glow', gl.id);
			const glowHidden = !grp || grp.style.display === 'none';

			const ok = (handleCountNode === 9 && hasRotateNode && dragCleared && widthChanged && deselectedOnBlank && handleCountImg === 9 && glowHidden);
			push('M1-6', 'On-Canvas Resize/Rotate Handles (Node & Image) + Deselect + Glow Preservation', ok, 'nodeHandles=' + handleCountNode + ' dragCleared=' + dragCleared + ' widthChanged=' + widthChanged + ' deselectedOnBlank=' + deselectedOnBlank + ' imgHandles=' + handleCountImg + ' glowHidden=' + glowHidden);
		} catch (e) {
			push('M1-6', 'On-Canvas Resize/Rotate Handles', false, e.message);
		}

		return JSON.stringify(results);
	})()`, chromedp.EvalAsValue, chromedp.EvalAwaitPromise))
	if err != nil {
		fmt.Fprintf(os.Stderr, "In-browser checks failed: %v\n", err)
		os.Exit(1)
	}

	var jsResults []CheckResult
	if err := json.Unmarshal([]byte(evalJSON), &jsResults); err != nil {
		fmt.Fprintf(os.Stderr, "Parsing JS check results failed: %v (raw=%s)\n", err, evalJSON)
		os.Exit(1)
	}
	for _, r := range jsResults {
		addCheck(r.ID, r.Name, r.Passed, r.Detail)
	}

	// --- M1-3: Full Live Dirty State, SQLite Recovery Draft Isolation & Explicit Restore Banner Across Reload ---
	m13SetupJSON, err := chromedp.Run(ctx, chromedp.Evaluate[string](`(async () => {
		window.__svaSkipUnsavedPrompt = true;
		window.ProjectManager.resetToNewProject();
		const baseNode = window.DiagramNodes.createNode({ shape: 'rounded', x: 50, y: 50, text: 'Saved Version', width: 160, height: 70 });
		const dims = window.AppCoordinator.getCanvasDimensions();
		const saved = await window.ProjectManager.postSaveProject({
			id: 0,
			name: 'S19M1 Recovery Source',
			description: 'Temp verification project',
			canvasWidth: dims.width,
			canvasHeight: dims.height,
			schemaJson: window.ProjectManager.serializeStudioState()
		});
		window.ProjectManager.currentProjectId = saved.id;
		window.ProjectManager.currentProjectName = saved.name;
		window.ProjectManager.currentProjectUpdatedAt = saved.updatedAt;
		window.ProjectManager.clearDirty();

		// Make an unsaved edit
		window.DiagramNodes.updateNode(baseNode.id, { text: 'Unsaved Recovery Edit' });
		window.HistoryManager.recordImmediate();
		const badgeText = document.getElementById('activeProjectHeaderName')?.textContent || '';
		const isDirty = window.ProjectManager.isDirty;

		// Write directly to SQLite recovery store to verify SQLite fallback isolation
		const draftPayload = {
			sourceProjectId: saved.id,
			sourceProjectName: saved.name,
			sourceSavedAt: saved.updatedAt,
			draftSavedAt: new Date().toISOString(),
			schemaJson: window.ProjectManager.serializeStudioState()
		};
		const putRes = await fetch('/api/recovery-draft', {
			method: 'PUT',
			headers: { 'Content-Type': 'application/json' },
			body: JSON.stringify(draftPayload)
		});
		localStorage.removeItem(window.ProjectManager.AUTO_RECOVERY_KEY);

		// Confirm ordinary projects list does NOT contain any recovery draft entry
		const listRes = await fetch('/api/projects');
		const listData = await listRes.json();
		const projList = Array.isArray(listData) ? listData : (listData.projects || []);
		const hasRecoveryInProjects = projList.some((p) => String(p.name || '').includes('_autosave_draft') || String(p.name || '').includes('recovery'));

		return JSON.stringify({
			savedId: saved.id,
			isDirty,
			badgeHasUnsaved: badgeText.includes('Unsaved'),
			putOk: putRes.ok,
			hasRecoveryInProjects
		});
	})()`, chromedp.EvalAsValue, chromedp.EvalAwaitPromise))
	if err != nil {
		addCheck("M1-3a", "Dirty State & Isolated SQLite Recovery Store", false, err.Error())
	} else {
		var s struct {
			SavedID               int64 `json:"savedId"`
			IsDirty               bool  `json:"isDirty"`
			BadgeHasUnsaved       bool  `json:"badgeHasUnsaved"`
			PutOk                 bool  `json:"putOk"`
			HasRecoveryInProjects bool  `json:"hasRecoveryInProjects"`
		}
		_ = json.Unmarshal([]byte(m13SetupJSON), &s)
		ok := s.SavedID > 0 && s.IsDirty && s.BadgeHasUnsaved && s.PutOk && !s.HasRecoveryInProjects
		addCheck("M1-3a", "Dirty State & Isolated SQLite Recovery Store", ok, fmt.Sprintf("savedId=%d isDirty=%v badge=%v putOk=%v separateFromProjects=%v", s.SavedID, s.IsDirty, s.BadgeHasUnsaved, s.PutOk, !s.HasRecoveryInProjects))

		// Reload page and verify explicit recovery banner appears, does NOT silently overwrite saved project, and restores on click
		_, errReload := chromedp.Run(ctx, chromedp.Navigate(studioURL))
		if errReload == nil {
			_, errReload = chromedp.Run(ctx, chromedp.WaitReady("#svgContainer"))
		}
		if errReload == nil {
			for i := 0; i < 60; i++ {
				vis, _ := chromedp.Run(ctx, chromedp.Evaluate[bool](`Boolean(window.EngineBridge && window.EngineBridge.isReady() && document.getElementById('autoRecoveryBanner') && document.getElementById('autoRecoveryBanner').style.display !== 'none')`))
				if vis {
					break
				}
				time.Sleep(250 * time.Millisecond)
			}
		}
		var m13ReloadJSON string
		if errReload == nil {
			m13ReloadJSON, errReload = chromedp.Run(ctx, chromedp.Evaluate[string](fmt.Sprintf(`(async () => {
				const bannerMsg = document.getElementById('autoRecoveryBannerMessage')?.textContent || '';
				// Confirm saved project in SQLite was NEVER silently modified
				const origProj = await window.ProjectManager.fetchProjectById(%d);
				const origStillSavedVersion = String(origProj.schemaJson || '').includes('Saved Version') && !String(origProj.schemaJson || '').includes('Unsaved Recovery Edit');

				// Click explicit Restore Draft button
				document.getElementById('btnRestoreRecoveryDraft')?.click();
				const restoredNodes = window.DiagramNodes ? window.DiagramNodes.list : [];
				const restoredHasEdit = restoredNodes.some((n) => n.text === 'Unsaved Recovery Edit');
				const restoredId = window.ProjectManager.currentProjectId;
				const stillDirtyAfterRestore = window.ProjectManager.isDirty;

				// Clean up test project and recovery draft
				await window.ProjectManager.clearAutoRecoveryDraft();
				await window.ProjectManager.postDeleteProject(%d);
				return JSON.stringify({
					bannerMentionsSource: bannerMsg.includes('S19M1 Recovery Source') && bannerMsg.includes('#%d'),
					origStillSavedVersion,
					restoredHasEdit,
					restoredIdMatches: restoredId === %d,
					stillDirtyAfterRestore
				});
			})()`, s.SavedID, s.SavedID, s.SavedID, s.SavedID), chromedp.EvalAsValue, chromedp.EvalAwaitPromise))
		}
		if errReload != nil {
			addCheck("M1-3b", "Explicit Recovery Banner & Safe Restore Across Reload", false, errReload.Error())
		} else {
			var r struct {
				BannerMentionsSource   bool `json:"bannerMentionsSource"`
				OrigStillSavedVersion  bool `json:"origStillSavedVersion"`
				RestoredHasEdit        bool `json:"restoredHasEdit"`
				RestoredIDMatches      bool `json:"restoredIdMatches"`
				StillDirtyAfterRestore bool `json:"stillDirtyAfterRestore"`
			}
			_ = json.Unmarshal([]byte(m13ReloadJSON), &r)
			okR := r.BannerMentionsSource && r.OrigStillSavedVersion && r.RestoredHasEdit && r.RestoredIDMatches && r.StillDirtyAfterRestore
			addCheck("M1-3b", "Explicit Recovery Banner & Safe Restore Across Reload", okR, fmt.Sprintf("banner=%v origUntouched=%v restoredEdit=%v srcIdMatch=%v dirtyAfterRestore=%v", r.BannerMentionsSource, r.OrigStillSavedVersion, r.RestoredHasEdit, r.RestoredIDMatches, r.StillDirtyAfterRestore))
		}
	}

	// Close our own headless Chrome cleanly before verifying zero orphan processes
	cancelTimeout()
	cancel()
	cancelAlloc()
	time.Sleep(500 * time.Millisecond)

	// Verify zero orphan Chromium/FFmpeg processes on Kiwiberry
	out, _ := exec.Command("sh", "-c", "pgrep -a 'chrom|ffmpeg' || true").CombinedOutput()
	orphanStr := strings.TrimSpace(string(out))
	report.ZeroLeftoverProcesses = (orphanStr == "")
	addCheck("HYGIENE", "Zero Orphan Chromium/FFmpeg Processes on Kiwiberry", report.ZeroLeftoverProcesses, func() string {
		if report.ZeroLeftoverProcesses {
			return "clean (0 orphan processes)"
		}
		return orphanStr
	}())

	if !report.AllPassed {
		os.Exit(1)
	}
	fmt.Println("\nALL STAGE 19-M1 LIVE CHROMIUM CHECKS PASSED!")
}
