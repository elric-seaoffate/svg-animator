/**
 * SVG Animator Studio — Timeline Player (`timeline.js`)
 *
 * Responsibilities:
 *   - Browser playback transport state machine (stopped | playing | paused | ended)
 *   - requestAnimationFrame scheduling loop and deterministic time advancement
 *   - Loop mode handling ('once' | 'loop' | 'pingpong')
 *   - UI playhead scrubber, MM:SS.mmm time display, frame-index stepping (-1f / +1f),
 *     preview FPS selector, play/pause toggle, and engine status badge
 *   - Deterministic forward & backward evaluation of the entire authored scene at any timestamp t:
 *       1. Go/WASM camera rig transforms and optical filter parameters via EngineBridge.evaluateSceneAtTime
 *       2. CSS keyframe animations (Web Animations API `getAnimations` pause & currentTime seek)
 *       3. Declarative SVG SMIL animations (`svg.pauseAnimations()` & `svg.setCurrentTime(sec)`)
 *       4. SMIL inside `<filter>` and `<mask>` (`<feGaussianBlur><animate>`, ripple mask rings)
 *       5. Low-Load Effects burst-pause cycles (`perimeter-tracer`, repeating `flash`, multi-segment `flow-lite`)
 *       6. Text Lite horizontal ticker DOM calibration (`ticker-h`) and grapheme-safe deterministic
 *          `typewriter` (`once`, `hold`, `delete`, `delete-forward`, `typeRepeat`) & `scramble`
 *   - Never mutates authored scene models or dirties HistoryManager.
 *
 * Layer 1 (UI Presentation & Playback Transport) — Authoritative evaluation in Go/WASM.
 */

(function() {
  'use strict';

  function solveCubicBezier(x1, y1, x2, y2, x) {
    if (x <= 0) return 0;
    if (x >= 1) return 1;
    if (x1 === y1 && x2 === y2) return x;
    let t = x;
    for (let i = 0; i < 8; i++) {
      const cx = 3 * x1;
      const bx = 3 * (x2 - x1) - cx;
      const ax = 1 - cx - bx;
      const currentX = ((ax * t + bx) * t + cx) * t - x;
      if (Math.abs(currentX) < 1e-6) break;
      const dx = (3 * ax * t + 2 * bx) * t + cx;
      if (Math.abs(dx) < 1e-6) break;
      t -= currentX / dx;
    }
    t = Math.max(0, Math.min(1, t));
    const cy = 3 * y1;
    const by = 3 * (y2 - y1) - cy;
    const ay = 1 - cy - by;
    return ((ay * t + by) * t + cy) * t;
  }

  function segmentGraphemes(str) {
    const t = String(str || '');
    if (!t) return [];
    if (typeof window !== 'undefined' && window.LiteEffects && typeof window.LiteEffects.segmentGraphemes === 'function') {
      return window.LiteEffects.segmentGraphemes(t);
    }
    if (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function') {
      try {
        return Array.from(new Intl.Segmenter(undefined, { granularity: 'grapheme' }).segment(t), (x) => x.segment);
      } catch (_) {}
    }
    return Array.from(t);
  }

  function isStoppedByPlayFalse(el) {
    if (!el) return false;
    if (typeof el.getAttribute === 'function') {
      if (el.getAttribute('data-lite-play') === 'false' || el.getAttribute('data-play-animation') === 'false') {
        return true;
      }
    }
    if (typeof el.closest === 'function') {
      const ancestor = el.closest('[data-lite-play="false"], [data-play-animation="false"]');
      if (ancestor) return true;
    }
    return false;
  }

  window.TimelinePlayer = {
    status: 'stopped', // 'stopped' | 'playing' | 'paused' | 'ended'
    isPlaying: false,  // legacy boolean matching status === 'playing'
    currentTime: 0.0,
    duration: 7.0,
    previewFps: 30,
    loopMode: 'once',  // 'once' | 'loop' | 'pingpong'
    _isScrubbing: false,
    _lastTimestamp: null,
    _rafId: null,
    _initialized: false,

    init() {
      if (this._initialized) {
        this.syncFromScene();
        return;
      }
      this._initialized = true;
      this._bindUI();
      this.syncFromScene();
      this.evaluateAndApply(this.currentTime);
    },

    formatTime(timeSec) {
      const safe = Math.max(0, Number.isFinite(Number(timeSec)) ? Number(timeSec) : 0);
      const totalMs = Math.round(safe * 1000);
      const mins = Math.floor(totalMs / 60000);
      const secs = Math.floor((totalMs % 60000) / 1000);
      const ms = totalMs % 1000;
      const mmStr = String(mins).padStart(2, '0');
      const ssStr = String(secs).padStart(2, '0');
      const mmmStr = String(ms).padStart(3, '0');
      return `${mmStr}:${ssStr}.${mmmStr}`;
    },

    getDisplayTime(rawTimeSec = this.currentTime) {
      let displayTime = Math.max(0, Number(rawTimeSec) || 0);
      if (this.loopMode === 'pingpong' && this.duration > 0 && displayTime > this.duration) {
        const cycle = displayTime % (2 * this.duration);
        displayTime = cycle > this.duration ? Math.max(0, 2 * this.duration - cycle) : cycle;
      } else if (this.loopMode === 'loop' && this.duration > 0 && displayTime > this.duration) {
        displayTime = displayTime % this.duration;
      } else if (displayTime > this.duration) {
        displayTime = this.duration;
      }
      return displayTime;
    },

    getTotalFrames() {
      const fps = Math.max(1, Number(this.previewFps) || 30);
      return Math.max(1, Math.round(this.duration * fps));
    },

    getCurrentFrameIndex() {
      const fps = Math.max(1, Number(this.previewFps) || 30);
      const disp = this.getDisplayTime(this.currentTime);
      return Math.max(0, Math.min(this.getTotalFrames(), Math.round(disp * fps)));
    },

    setPreviewFps(fps) {
      const parsed = parseInt(fps, 10);
      if (Number.isFinite(parsed) && parsed >= 1 && parsed <= 120) {
        this.previewFps = parsed;
      }
      const sel = typeof document !== 'undefined' ? document.getElementById('timelinePreviewFpsSelect') : null;
      if (sel && String(sel.value) !== String(this.previewFps)) {
        sel.value = String(this.previewFps);
      }
      this.updateUI();
    },

    syncFromScene() {
      if (window.SceneState && typeof window.SceneState.getNumControl === 'function') {
        this.duration = window.SceneState.getNumControl('durationSlider', 7.0) || 7.0;
        this.loopMode = window.SceneState.getControl('loopSelect', 'once') || 'once';
      }
      if (this.currentTime > this.duration && this.loopMode !== 'pingpong') {
        this.currentTime = this.duration;
        if (this.status === 'playing' && this.loopMode === 'once') {
          this.pause();
          this.status = 'ended';
        }
      }
      const scrubber = typeof document !== 'undefined' ? document.getElementById('timelineScrubber') : null;
      if (scrubber) {
        scrubber.max = String(this.duration);
      }
      this.updateUI();
    },

    // Called whenever the SVG document in #svgContainer is re-rendered (by user edits, presets, project load, etc.)
    onSceneRedrawn() {
      if (window.LiteEffects && typeof window.LiteEffects.stopBurstSchedulers === 'function') {
        window.LiteEffects.stopBurstSchedulers();
      }
      this.syncFromScene();
      this.evaluateAndApply(this.currentTime);
      this.updateUI();
    },

    play() {
      if (this.status === 'playing') return;
      if (this.status === 'ended' || (this.loopMode === 'once' && this.currentTime >= this.duration - 1e-4)) {
        this.currentTime = 0.0;
      }
      this.status = 'playing';
      this.isPlaying = true;
      this._lastTimestamp = null;
      this.updatePlayButton();

      if (this._rafId) {
        if (typeof cancelAnimationFrame === 'function') {
          cancelAnimationFrame(this._rafId);
        }
        this._rafId = null;
      }
      this._loop();
    },

    pause() {
      if (this.status !== 'playing' && !this.isPlaying) return;
      this.status = 'paused';
      this.isPlaying = false;
      if (this._rafId) {
        if (typeof cancelAnimationFrame === 'function') {
          cancelAnimationFrame(this._rafId);
        }
        this._rafId = null;
      }
      this._lastTimestamp = null;
      this.evaluateAndApply(this.currentTime);
      this.updatePlayButton();
      this.updateUI();
    },

    stop() {
      this.status = 'stopped';
      this.isPlaying = false;
      if (this._rafId) {
        if (typeof cancelAnimationFrame === 'function') {
          cancelAnimationFrame(this._rafId);
        }
        this._rafId = null;
      }
      this._lastTimestamp = null;
      this.currentTime = 0.0;
      this.updatePlayButton();
      this.evaluateAndApply(0.0);
      this.updateUI();
    },

    reset() {
      this.stop();
    },

    restart() {
      this.seek(0.0);
      this.play();
    },

    toggle() {
      if (this.status === 'playing') this.pause();
      else this.play();
    },

    seek(timeSec) {
      const clamped = Math.max(0, Math.min(this.duration, Number(timeSec) || 0));
      this.currentTime = Math.round(clamped * 10000) / 10000;
      if (this.status === 'ended' && this.currentTime < this.duration) {
        this.status = 'paused';
        this.updatePlayButton();
      }
      this.evaluateAndApply(this.currentTime);
      this.updateUI();
      return this.currentTime;
    },

    stepFrame(deltaFrames) {
      if (this.status === 'playing') {
        this.pause();
      }
      const fps = Math.max(1, Number(this.previewFps) || 30);
      const totalFrames = this.getTotalFrames();
      const dispTime = this.getDisplayTime(this.currentTime);
      const currentFrameIdx = Math.round(dispTime * fps);
      let nextFrameIdx = currentFrameIdx + (Number(deltaFrames) || 0);
      if (nextFrameIdx < 0) nextFrameIdx = 0;
      if (nextFrameIdx > totalFrames) nextFrameIdx = totalFrames;
      const targetTimeSec = nextFrameIdx / fps;
      return this.seek(targetTimeSec);
    },

    nextFrame() {
      return this.stepFrame(1);
    },

    prevFrame() {
      return this.stepFrame(-1);
    },

    _loop(timestamp) {
      if (this.status !== 'playing') return;
      if (this._isScrubbing) {
        this._lastTimestamp = timestamp || null;
        if (typeof requestAnimationFrame === 'function') {
          this._rafId = requestAnimationFrame((ts) => this._loop(ts));
        }
        return;
      }
      if (this._lastTimestamp !== null && timestamp) {
        const dt = (timestamp - this._lastTimestamp) / 1000.0;
        const cappedDt = Math.min(dt, 0.1);
        this.currentTime += cappedDt;

        if (this.currentTime >= this.duration) {
          if (this.loopMode === 'loop') {
            this.currentTime = this.duration > 0 ? (this.currentTime % this.duration) : 0;
          } else if (this.loopMode === 'pingpong') {
            if (this.currentTime >= 2 * this.duration && this.duration > 0) {
              this.currentTime = this.currentTime % (2 * this.duration);
            }
          } else {
            // 'once' mode: Stop at end, freeze presentation, do not loop
            this.currentTime = this.duration;
            this.status = 'ended';
            this.isPlaying = false;
            if (this._rafId) {
              if (typeof cancelAnimationFrame === 'function') {
                cancelAnimationFrame(this._rafId);
              }
              this._rafId = null;
            }
            this._lastTimestamp = null;
            this.updatePlayButton();
            this.evaluateAndApply(this.currentTime);
            this.updateUI();
            return;
          }
        }
      }
      this._lastTimestamp = timestamp || null;
      this.evaluateAndApply(this.currentTime);
      this.updateUI();

      if (this.status === 'playing' && typeof requestAnimationFrame === 'function') {
        this._rafId = requestAnimationFrame((ts) => this._loop(ts));
      }
    },

    evaluateAndApply(rawTimeSec) {
      const evalSec = this.getDisplayTime(rawTimeSec);
      if (window.EngineBridge && typeof window.EngineBridge.evaluateSceneAtTime === 'function') {
        const frame = window.EngineBridge.evaluateSceneAtTime(evalSec);
        if (frame) {
          this.applyFrameToDOM(frame);
        }
      }
      this.evaluateSceneDOMAtTime(evalSec);
    },

    applyFrameToDOM(frame) {
      const container = typeof document !== 'undefined' ? document.getElementById('svgContainer') : null;
      if (!container || !frame) return;

      // 1. Camera (All Stage 18-M2 Camera Rig modes & 3D Perspective Tilt)
      if (frame.camera && frame.camera.transform) {
        const camRig = container.querySelector('.camera-rig');
        if (camRig) {
          camRig.style.animation = 'none';
          camRig.style.transform = frame.camera.transform;
        }
        const camStage = container.querySelector('#cameraStage3D') || container.querySelector('.camera-stage-3d');
        if (camStage) {
          camStage.style.animation = 'none';
          camStage.style.transform = frame.camera.stage3d || '';
        }
      }

      // 2. Optics (All 7 Stage 18-M1 Optical Effects: Focus Pull, Tilt-Shift, Directional Motion Blur, Vignette, Colour Grading, Chromatic Aberration, Bloom)
      if (frame.optical && (frame.optical.isActive || frame.optical.active)) {
        this.applyOpticalStateToContainer(container, frame.optical);
      }
    },

    applyOpticalStateToContainer(container, optState) {
      if (!container || !optState) return;
      // Neutralize declarative SMIL animations inside optics filters/gradients in live editor preview
      // so Go/WASM evaluation directly controls all optical attributes without SMIL overriding them.
      container.querySelectorAll(
        '#opt-focus animate, #opt-ts-blur animate, #opt-mb-blur animate, #opt-mb-outer > animateTransform, #opt-mb-inner > animateTransform, #opt-vignette-grad animate, #opt-grade animate, #opt-chroma animate, #opt-bloom animate'
      ).forEach((el) => el.remove());

      const optRoot = container.querySelector('#opt-filter-root');
      if (optRoot) {
        if (optState.filterBypass || !optState.filterAttr) {
          optRoot.removeAttribute('filter');
        } else {
          const m = String(optState.filterAttr).match(/url\(#[^)]+\)/);
          optRoot.setAttribute('filter', m ? m[0] : optState.filterAttr);
        }
      }

      if (optState.type === 'focus-pull') {
        const fe = container.querySelector('#opt-focus feGaussianBlur') || container.querySelector('#opt-focus-fe-blur');
        if (fe && typeof fe.setAttribute === 'function') fe.setAttribute('stdDeviation', String(Number(optState.blur || 0).toFixed(2)));
        if (optState.maskDataUri) {
          const fm = container.querySelector('#opt-focus-fe-mask');
          if (fm && typeof fm.setAttribute === 'function') fm.setAttribute('href', optState.maskDataUri);
        }
      } else if (optState.type === 'tilt-shift') {
        const fe = container.querySelector('#opt-ts-blur feGaussianBlur') || container.querySelector('#opt-ts-fe-blur');
        if (fe && typeof fe.setAttribute === 'function') fe.setAttribute('stdDeviation', String(Number(optState.blur || 0).toFixed(2)));
        if (optState.maskDataUri) {
          const fm = container.querySelector('#opt-ts-fe-mask');
          if (fm && typeof fm.setAttribute === 'function') fm.setAttribute('href', optState.maskDataUri);
        }
      } else if (optState.type === 'motion-blur') {
        const fe = container.querySelector('#opt-mb-blur feGaussianBlur') || container.querySelector('#opt-mb-fe-blur');
        if (fe && typeof fe.setAttribute === 'function') fe.setAttribute('stdDeviation', String(Number(optState.blur || 0).toFixed(2)) + ' 0');
        const outerG = container.querySelector('#opt-mb-outer');
        const innerG = container.querySelector('#opt-mb-inner');
        if (outerG && optState.mbOuterRotate) outerG.setAttribute('transform', optState.mbOuterRotate);
        if (innerG && optState.mbInnerRotate) innerG.setAttribute('transform', optState.mbInnerRotate);
      } else if (optState.type === 'vignette') {
        const vigRect = container.querySelector('#opt-vignette-overlay');
        if (vigRect) {
          vigRect.style.display = optState.filterBypass ? 'none' : '';
        }
        const vigGrad = container.querySelector('#opt-vignette-grad');
        if (vigGrad) {
          const w = parseFloat(optRoot && optRoot.getAttribute('data-canvas-w')) || 1280;
          const h = parseFloat(optRoot && optRoot.getAttribute('data-canvas-h')) || 720;
          vigGrad.setAttribute('cx', (((Number(optState.vigX) || 50) / 100.0) * w).toFixed(2));
          vigGrad.setAttribute('cy', (((Number(optState.vigY) || 50) / 100.0) * h).toFixed(2));
          if (optState.vigGradTransform) vigGrad.setAttribute('gradientTransform', optState.vigGradTransform);
        }
        const inner = Number(optState.vigInnerOffset || 0);
        const outer = Number(optState.vigOuterOffset || 100);
        const vInt = Number(optState.vigIntensity || 0);
        const vCol = optState.vigColor || '#000000';
        const vigStops = container.querySelectorAll('#opt-vignette-grad stop[data-vig-stop]');
        if (vigStops && vigStops.length >= 16) {
          const N = 15;
          vigStops.forEach((stEl) => {
            const k = parseInt(stEl.getAttribute('data-vig-stop') || '0', 10);
            const isEdge = k === N;
            const t = isEdge ? 1.0 : (k / (N - 1));
            const curve = isEdge ? 1.0 : (t * t * t * (t * (t * 6.0 - 15.0) + 10.0));
            const pct = isEdge ? 100.0 : (inner + (outer - inner) * t);
            const op = vInt * curve;
            stEl.setAttribute('offset', pct.toFixed(2) + '%');
            stEl.setAttribute('stop-color', vCol);
            stEl.setAttribute('stop-opacity', op.toFixed(4));
          });
        } else {
          const sInner = container.querySelector('#opt-vig-stop-inner');
          const sOuter = container.querySelector('#opt-vig-stop-outer');
          const sEdge = container.querySelector('#opt-vig-stop-edge');
          if (sInner) {
            sInner.setAttribute('offset', inner.toFixed(2) + '%');
            sInner.setAttribute('stop-color', vCol);
          }
          if (sOuter) {
            sOuter.setAttribute('offset', outer.toFixed(2) + '%');
            sOuter.setAttribute('stop-color', vCol);
            sOuter.setAttribute('stop-opacity', vInt.toFixed(4));
          }
          if (sEdge) {
            sEdge.setAttribute('stop-color', vCol);
            sEdge.setAttribute('stop-opacity', vInt.toFixed(4));
          }
        }
      } else if (optState.type === 'color-grade') {
        const satEl = container.querySelector('#opt-cg-sat');
        if (satEl && optState.cgSaturation !== undefined) satEl.setAttribute('values', Number(optState.cgSaturation).toFixed(3));
        const rEl = container.querySelector('#opt-cg-r');
        const gEl = container.querySelector('#opt-cg-g');
        const bEl = container.querySelector('#opt-cg-b');
        const icpt = Number(optState.cgIntercept || 0).toFixed(3);
        if (rEl && optState.cgSlopeR !== undefined) { rEl.setAttribute('slope', Number(optState.cgSlopeR).toFixed(3)); rEl.setAttribute('intercept', icpt); }
        if (gEl && optState.cgSlopeG !== undefined) { gEl.setAttribute('slope', Number(optState.cgSlopeG).toFixed(3)); gEl.setAttribute('intercept', icpt); }
        if (bEl && optState.cgSlopeB !== undefined) { bEl.setAttribute('slope', Number(optState.cgSlopeB).toFixed(3)); bEl.setAttribute('intercept', icpt); }
      } else if (optState.type === 'chromatic-aberration') {
        const rOff = container.querySelector('#opt-ca-r-off');
        const bOff = container.querySelector('#opt-ca-b-off');
        const dx = Number(optState.caDx || 0);
        const dy = Number(optState.caDy || 0);
        if (rOff) { rOff.setAttribute('dx', dx.toFixed(2)); rOff.setAttribute('dy', dy.toFixed(2)); }
        if (bOff) { bOff.setAttribute('dx', (-dx).toFixed(2)); bOff.setAttribute('dy', (-dy).toFixed(2)); }
      } else if (optState.type === 'bloom') {
        const thrEl = container.querySelector('#opt-bloom-thresh');
        const blrEl = container.querySelector('#opt-bloom-blur');
        if (thrEl && optState.bloomMatrix) thrEl.setAttribute('values', optState.bloomMatrix);
        if (blrEl && optState.bloomRadius !== undefined) blrEl.setAttribute('stdDeviation', Number(optState.bloomRadius).toFixed(2));
      }
    },

    _prepareDeterministicLiveDOM(container) {
      if (!container || typeof container.querySelectorAll !== 'function') return;

      // 1. Enforce play:false stopped state on any element or group
      container.querySelectorAll('[data-lite-play="false"], [data-play-animation="false"]').forEach((stEl) => {
        stEl.querySelectorAll('.lite-payload, .lite-osc-wave, .lite-text-element').forEach((ak) => {
          if (ak.style) {
            ak.style.animationPlayState = 'paused';
            ak.style.animationName = 'none';
          }
        });
        stEl.querySelectorAll('animate, animateTransform, animateMotion, set').forEach((sk) => {
          sk.setAttribute('begin', 'indefinite');
          if (typeof sk.endElement === 'function') {
            try { sk.endElement(); } catch (_) {}
          }
        });
      });

      // 2. Calibrate Text Lite ticker-h once per rendered element using real DOM text width
      container.querySelectorAll('[data-lite-kind="text-lite"][data-text-anim="ticker-h"]').forEach((g) => {
        if (isStoppedByPlayFalse(g) || g.getAttribute('data-sva-ticker-calibrated') === 'true') return;
        const txtEl = g.querySelector('.lite-text-element');
        const targetNode = g.querySelector('.lite-text-path') || txtEl;
        if (!txtEl || !targetNode) return;
        const fullStr = g.getAttribute('data-text-content') || targetNode.textContent || '';
        const w = parseFloat(g.getAttribute('data-text-w')) || 220;
        const pad = parseFloat(g.getAttribute('data-text-padding')) || 12;
        const dir = g.getAttribute('data-text-direction') === 'reverse' ? 'reverse' : 'forward';
        const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
        const spd = Math.max(10, parseFloat(g.getAttribute('data-text-scroll-speed')) || 90);
        let tw = 0;
        try { tw = txtEl.getComputedTextLength(); } catch (_) {}
        if (!(tw > 0)) tw = Math.max(18, segmentGraphemes(fullStr).length * 10);
        const dist = w + tw;
        const dur = Math.max(0.15, dist / spd);
        const endPx = pMode === 'once' ? pad : (dir === 'reverse' ? w : -tw);
        txtEl.style.setProperty('--sva-ticker-start', (dir === 'reverse' ? -tw : w).toFixed(2) + 'px');
        txtEl.style.setProperty('--sva-ticker-end', endPx.toFixed(2) + 'px');
        txtEl.style.animationDuration = dur.toFixed(4) + 's';
        g.setAttribute('data-sva-ticker-calibrated', 'true');
      });
    },

    _evaluateTextLiteAtTime(g, ms) {
      if (isStoppedByPlayFalse(g)) return;
      let anim = g.getAttribute('data-text-anim') || 'none';
      if (anim === 'overtype') anim = 'typewriter';
      if (anim !== 'typewriter' && anim !== 'scramble') return;

      const txtEl = g.querySelector('.lite-text-element');
      const targetNode = g.querySelector('.lite-text-path') || txtEl;
      if (!txtEl || !targetNode) return;
      const fullStr = g.getAttribute('data-text-content') || '';
      const gs = segmentGraphemes(fullStr);
      const N = gs.length;
      if (N === 0) {
        targetNode.textContent = '';
        return;
      }

      const rate = Math.max(1, parseFloat(g.getAttribute('data-text-type-speed')) || 14);
      const hold = Math.max(0, parseFloat(g.getAttribute('data-text-hold-delay')) || 1.5);
      const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
      const stepMs = Math.max(12, Math.round(1000 / rate));
      const startDelaySec = Math.max(0, parseFloat(g.getAttribute('data-lite-delay') || g.getAttribute('data-text-delay') || '0') || 0);
      const startDelayMs = startDelaySec * 1000.0;
      if (startDelayMs > 0 && ms < startDelayMs) {
        targetNode.textContent = '';
        return;
      }
      const activeElapsedMs = Math.max(0, ms - startDelayMs);

      if (anim === 'scramble') {
        const cipher = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ#%&*';
        const activeDur = N * stepMs;
        const holdDur = Math.max(200, hold * 1000);
        const cycleDur = activeDur + holdDur;
        let localMs = activeElapsedMs;
        if (pMode !== 'once' && cycleDur > 0) {
          localMs = activeElapsedMs % cycleDur;
        }
        let idx = Math.floor(localMs / stepMs);
        if (idx > N) idx = N;
        if (idx < 0) idx = 0;
        let out = '';
        for (let k = 0; k < N; k++) {
          if (k < idx || gs[k] === ' ') {
            out += gs[k];
          } else {
            out += cipher.charAt((k * 7 + (idx + 1) * 13) % cipher.length);
          }
        }
        targetNode.textContent = out;
        return;
      }

      // Typewriter ('once', 'hold', 'delete', 'delete-forward')
      let mode = g.getAttribute('data-text-type-mode') || 'hold';
      if (mode === 'loop') mode = 'delete';
      const rep = g.getAttribute('data-text-type-repeat') === 'true' || pMode === 'loop';
      const delStepMs = Math.max(10, Math.round(stepMs * 0.75));
      const typeDur = N * stepMs;

      if (mode === 'delete' || mode === 'delete-forward') {
        const holdDur = Math.max(60, hold * 1000);
        const delDur = N * delStepMs;
        const pauseDur = rep ? 250 : 0;
        const cycleDur = typeDur + holdDur + delDur + pauseDur;
        let localMs = activeElapsedMs;
        if (rep && cycleDur > 0) {
          localMs = activeElapsedMs % cycleDur;
        }
        if (localMs < typeDur) {
          const idx = Math.min(N, Math.floor(localMs / stepMs));
          targetNode.textContent = gs.slice(0, idx).join('');
        } else if (localMs < typeDur + holdDur) {
          targetNode.textContent = fullStr;
        } else if (localMs < typeDur + holdDur + delDur) {
          const delElapsed = localMs - (typeDur + holdDur);
          const delSteps = Math.min(N, Math.floor(delElapsed / delStepMs) + 1);
          const rem = Math.max(0, N - delSteps);
          if (mode === 'delete') {
            targetNode.textContent = gs.slice(0, rem).join('');
          } else {
            targetNode.textContent = gs.slice(N - rem).join('');
          }
        } else {
          targetNode.textContent = '';
        }
      } else {
        const holdDur = Math.max(200, hold * 1000);
        const cycleDur = typeDur + holdDur;
        let localMs = activeElapsedMs;
        if (rep && cycleDur > 0) {
          localMs = activeElapsedMs % cycleDur;
        }
        if (localMs < typeDur) {
          const idx = Math.min(N, Math.floor(localMs / stepMs));
          targetNode.textContent = gs.slice(0, idx).join('');
        } else {
          targetNode.textContent = fullStr;
        }
      }
    },

    _evaluateBurstCyclesAtTime(n, ms) {
      if (isStoppedByPlayFalse(n)) return;
      const cyc = parseInt(n.getAttribute('data-burst-cycles') || '0', 10);
      const pSec = parseFloat(n.getAttribute('data-pause-seconds') || '0');
      if (!(cyc > 0 && pSec > 0)) return;
      const anims = (typeof n.getAnimations === 'function') ? n.getAnimations() : [];
      let baseDurSec = parseFloat((n.style && n.style.getPropertyValue('--sva-base-dur')) || (n.style && n.style.animationDuration) || '0');
      if (!(baseDurSec > 0) && anims.length > 0 && anims[0].effect && typeof anims[0].effect.getTiming === 'function') {
        const d = anims[0].effect.getTiming().duration;
        if (typeof d === 'number' && d > 0) baseDurSec = d / 1000.0;
      }
      if (!(baseDurSec > 0) && typeof window !== 'undefined' && typeof window.getComputedStyle === 'function') {
        const cd = parseFloat(window.getComputedStyle(n).animationDuration || '0');
        if (cd > 0) baseDurSec = cd;
      }
      if (!(baseDurSec > 0)) baseDurSec = 1;
      const activeMs = cyc * baseDurSec * 1000.0;
      const pauseMs = pSec * 1000.0;
      const startDelaySec = parseFloat(n.getAttribute('data-flow-start-delay') || '0') || 0;
      const startDelayMs = startDelaySec * 1000.0;
      const totalCycleMs = activeMs + pauseMs;
      if (totalCycleMs <= 0) return;

      const visMode = n.getAttribute('data-pause-visibility') || 'hide';
      const phaseRatio = parseFloat((n.style && n.style.getPropertyValue('--sva-phase-ratio')) || '0') || 0;
      const phaseDelayMs = Math.abs(phaseRatio) * baseDurSec * 1000.0;

      if (ms < startDelayMs) {
        if (visMode === 'hide') {
          n.setAttribute('visibility', 'hidden');
          if (n.style) {
            n.style.visibility = 'hidden';
            n.style.opacity = '0';
          }
        }
        anims.forEach((a) => {
          try { a.pause(); a.currentTime = phaseDelayMs; } catch (_) {}
        });
        return;
      }

      const localMs = (ms - startDelayMs) % totalCycleMs;
      if (localMs < activeMs) {
        n.removeAttribute('visibility');
        if (n.style) {
          n.style.visibility = '';
          n.style.opacity = '';
        }
        anims.forEach((a) => {
          try { a.pause(); a.currentTime = localMs + phaseDelayMs; } catch (_) {}
        });
      } else {
        if (visMode === 'hide') {
          n.setAttribute('visibility', 'hidden');
          if (n.style) {
            n.style.visibility = 'hidden';
            n.style.opacity = '0';
          }
        } else {
          n.removeAttribute('visibility');
          if (n.style) {
            n.style.visibility = '';
            n.style.opacity = '';
          }
        }
        anims.forEach((a) => {
          try { a.pause(); a.currentTime = Math.max(0, activeMs - 0.1) + phaseDelayMs; } catch (_) {}
        });
      }
    },

    _evaluateFilterAndMaskSMILAtTime(container, sec) {
      if (!container || typeof container.querySelectorAll !== 'function') return;

      let camCfg = null;
      let camState = null;
      const camRig = container.querySelector('.camera-rig[data-sva-camera-config]');
      if (camRig && typeof window !== 'undefined' && window.Effects && typeof window.Effects.evaluateCameraStateAtTime === 'function') {
        try {
          camCfg = JSON.parse(camRig.getAttribute('data-sva-camera-config') || '{}');
          const cw = parseFloat(camRig.getAttribute('data-canvas-w')) || 1280;
          const ch = parseFloat(camRig.getAttribute('data-canvas-h')) || 720;
          camState = window.Effects.evaluateCameraStateAtTime(camCfg, sec, cw, ch);
          if (camState && camState.transform) {
            camRig.style.animation = 'none';
            camRig.style.transform = camState.transform;
          }
          const camStage = container.querySelector('#cameraStage3D') || container.querySelector('.camera-stage-3d');
          if (camStage) {
            camStage.style.animation = 'none';
            camStage.style.transform = (camState && camState.stage3d) || '';
          }
        } catch (_) {}
      }

      // If container has an embedded data-sva-optical-config and Effects evaluator is available, evaluate analytical optical state
      const optRoot = container.querySelector('#opt-filter-root[data-sva-optical-config]');
      if (optRoot && typeof window !== 'undefined' && window.Effects && typeof window.Effects.evaluateOpticalAtTime === 'function') {
        try {
          const cfg = JSON.parse(optRoot.getAttribute('data-sva-optical-config') || '{}');
          if (cfg && cfg.type && cfg.type !== 'none') {
            const cDur = parseFloat(optRoot.getAttribute('data-cam-duration')) || 7.0;
            const cLoop = optRoot.getAttribute('data-cam-loop') || 'once';
            const cw = parseFloat(optRoot.getAttribute('data-canvas-w')) || 1280;
            const ch = parseFloat(optRoot.getAttribute('data-canvas-h')) || 720;
            const st = (typeof window.Effects.evaluateCoordinatedOpticalAtTime === 'function' && camCfg)
              ? window.Effects.evaluateCoordinatedOpticalAtTime(cfg, camCfg, camState, sec, cw, ch)
              : window.Effects.evaluateOpticalAtTime(cfg, sec, cDur, cLoop, cw, ch);
            this.applyOpticalStateToContainer(container, st);
          }
        } catch (_) {}
      }

      container.querySelectorAll(
        'filter animate, filter animateTransform, mask animate, mask animateTransform, linearGradient animate, linearGradient animateTransform, radialGradient animate, radialGradient animateTransform'
      ).forEach((anim) => {
        const parent = anim.parentElement;
        if (!parent) return;
        const attr = anim.getAttribute('attributeName');
        if (!attr) return;
        if (!parent.hasAttribute('data-sva-orig-' + attr)) {
          parent.setAttribute('data-sva-orig-' + attr, parent.getAttribute(attr) || '0');
        }
        if (anim.getAttribute('begin') === 'indefinite' || isStoppedByPlayFalse(anim)) return;

        let durAttr = anim.getAttribute('dur') || '';
        let dur = parseFloat(durAttr);
        if (durAttr.endsWith('ms')) dur = dur / 1000.0;
        if (isNaN(dur) || dur <= 0) dur = 1.0;

        let beginAttr = anim.getAttribute('begin') || '';
        let begin = parseFloat(beginAttr) || 0.0;
        if (beginAttr.endsWith('ms')) begin = begin / 1000.0;

        const localSec = sec - begin;
        if (localSec < 0) {
          parent.setAttribute(attr, parent.getAttribute('data-sva-orig-' + attr) || '0');
          return;
        }

        let progress;
        const fill = anim.getAttribute('fill') || 'remove';
        if (anim.getAttribute('repeatCount') === 'indefinite') {
          progress = (localSec % dur) / dur;
        } else {
          if (localSec > dur && fill !== 'freeze') {
            parent.setAttribute(attr, parent.getAttribute('data-sva-orig-' + attr) || '0');
            return;
          }
          progress = localSec / dur;
          if (progress > 1.0) progress = 1.0;
        }
        if (progress < 0.0) progress = 0.0;

        let fromAttr = anim.getAttribute('from');
        let toAttr = anim.getAttribute('to');
        let segProgress = progress;

        const calcMode = anim.getAttribute('calcMode') || 'linear';
        const splinesAttr = anim.getAttribute('keySplines');
        const splines = splinesAttr ? splinesAttr.split(';').map((s) => s.trim()).filter(Boolean) : [];
        const keyTimesAttr = anim.getAttribute('keyTimes');
        const keyTimes = keyTimesAttr ? keyTimesAttr.split(';').map((k) => parseFloat(k.trim())).filter((k) => !isNaN(k)) : [];

        if (anim.hasAttribute('values')) {
          const vals = anim.getAttribute('values').split(';').map((v) => v.trim()).filter((v) => v !== '');
          const numSegments = vals.length - 1;
          if (numSegments > 0) {
            let segIdx = 0;
            if (keyTimes.length === vals.length) {
              for (let i = 0; i < numSegments; i++) {
                if (progress >= keyTimes[i] && progress <= keyTimes[i + 1]) {
                  segIdx = i;
                  const span = keyTimes[i + 1] - keyTimes[i];
                  segProgress = span > 0 ? (progress - keyTimes[i]) / span : 1.0;
                  break;
                } else if (progress > keyTimes[numSegments]) {
                  segIdx = numSegments - 1;
                  segProgress = 1.0;
                }
              }
            } else {
              const scaled = progress * numSegments;
              if (scaled >= numSegments) {
                segIdx = numSegments - 1;
                segProgress = 1.0;
              } else {
                segIdx = Math.floor(scaled);
                segProgress = scaled - segIdx;
              }
            }

            fromAttr = vals[segIdx];
            toAttr = vals[segIdx + 1];

            if (calcMode === 'spline' && splines[segIdx]) {
              const pts = splines[segIdx].split(/[\s,]+/).map(parseFloat);
              if (pts.length === 4 && !pts.some(isNaN)) {
                segProgress = solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
              }
            }
          }
        } else if (calcMode === 'spline' && splines[0]) {
          const pts = splines[0].split(/[\s,]+/).map(parseFloat);
          if (pts.length === 4 && !pts.some(isNaN)) {
            segProgress = solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
          }
        }

        if (fromAttr != null && toAttr != null) {
          if (calcMode === 'discrete') {
            parent.setAttribute(attr, segProgress >= 1.0 ? toAttr : fromAttr);
            return;
          }
          const fromParts = fromAttr.split(/[\s,]+/);
          const toParts = toAttr.split(/[\s,]+/);
          const resultVals = [];
          for (let i = 0; i < fromParts.length; i++) {
            const f = parseFloat(fromParts[i]);
            const t = parseFloat(toParts[i] !== undefined ? toParts[i] : toParts[0]);
            if (!isNaN(f) && !isNaN(t)) {
              const val = f + (t - f) * segProgress;
              resultVals.push(val.toFixed(4));
            }
          }
          if (resultVals.length > 0) {
            if (anim.tagName && anim.tagName.toLowerCase() === 'animatetransform') {
              const tType = anim.getAttribute('type') || 'translate';
              parent.setAttribute(attr, `${tType}(${resultVals.join(', ')})`);
            } else {
              parent.setAttribute(attr, resultVals.join(' '));
            }
          } else {
            parent.setAttribute(attr, segProgress >= 0.5 ? toAttr : fromAttr);
          }
        }
      });
    },

    evaluateSceneDOMAtTime(timeSec) {
      const container = typeof document !== 'undefined' ? document.getElementById('svgContainer') : null;
      if (!container) return;

      const sec = Math.max(0, Number(timeSec) || 0);
      const ms = sec * 1000.0;

      this._prepareDeterministicLiveDOM(container);

      // 1. Seek all CSS / Web Animations inside #svgContainer
      if (typeof container.getAnimations === 'function') {
        container.getAnimations({ subtree: true }).forEach((anim) => {
          try {
            const target = anim.effect && anim.effect.target;
            if (target && isStoppedByPlayFalse(target)) {
              anim.pause();
              return;
            }
            anim.pause();
            anim.currentTime = ms;
          } catch (_) {}
        });
      }

      // 2. Seek all declarative SVG SMIL clocks inside #svgContainer
      if (typeof container.querySelectorAll === 'function') {
        container.querySelectorAll('svg').forEach((svg) => {
          if (typeof svg.setCurrentTime === 'function') {
            try {
              if (typeof svg.pauseAnimations === 'function') {
                svg.pauseAnimations();
              }
              svg.setCurrentTime(sec);
            } catch (_) {}
          }
        });

        // 3. Deterministically evaluate burst-pause Low-Load Effects (perimeter-tracer, flash, flow-lite)
        container.querySelectorAll('[data-burst-cycles]').forEach((n) => {
          this._evaluateBurstCyclesAtTime(n, ms);
        });

        // 4. Deterministically evaluate Text Lite typewriter & scramble forwards and backwards
        container.querySelectorAll('[data-lite-kind="text-lite"]').forEach((g) => {
          this._evaluateTextLiteAtTime(g, ms);
        });

        // 5. Deterministically evaluate SMIL animations inside <filter> and <mask>
        this._evaluateFilterAndMaskSMILAtTime(container, sec);
      }
    },

    updateUI() {
      if (typeof document === 'undefined') return;
      const displayTime = this.getDisplayTime(this.currentTime);
      const timeDisplay = document.getElementById('timelineTimeDisplay');
      if (timeDisplay) {
        timeDisplay.textContent = `${this.formatTime(displayTime)} / ${this.formatTime(this.duration)}`;
      }
      const optTimeBadge = document.getElementById('optQuickTimeBadge');
      if (optTimeBadge) {
        optTimeBadge.textContent = `${this.formatTime(displayTime)} / ${this.formatTime(this.duration)}`;
      }
      const camTimeBadge = document.getElementById('camQuickTimeBadge');
      if (camTimeBadge) {
        camTimeBadge.textContent = `${this.formatTime(displayTime)} / ${this.formatTime(this.duration)}`;
      }
      const frameDisplay = document.getElementById('timelineFrameDisplay');
      if (frameDisplay) {
        frameDisplay.textContent = `Frame ${this.getCurrentFrameIndex()} / ${this.getTotalFrames()}`;
      }
      const scrubber = document.getElementById('timelineScrubber');
      if (scrubber && !this._isScrubbing && document.activeElement !== scrubber) {
        scrubber.value = String(displayTime);
      } else if (scrubber && !this._isScrubbing) {
        scrubber.value = String(displayTime);
      }
      const badge = document.getElementById('timelineEngineBadge');
      if (badge && window.EngineBridge && typeof window.EngineBridge.getActiveEngineName === 'function') {
        const engineName = window.EngineBridge.getActiveEngineName();
        badge.textContent = 'Engine: ' + engineName;
        if (engineName.startsWith('WASM')) {
          badge.style.background = 'rgba(34, 197, 94, 0.15)';
          badge.style.color = '#4ade80';
          badge.style.borderColor = 'rgba(34, 197, 94, 0.3)';
        } else {
          badge.style.background = 'rgba(234, 179, 8, 0.15)';
          badge.style.color = '#facc15';
          badge.style.borderColor = 'rgba(234, 179, 8, 0.3)';
        }
      }
      const frameCount = document.getElementById('timelineFrameCount');
      if (frameCount && window.EngineBridge && window.EngineBridge._stats) {
        frameCount.textContent = window.EngineBridge._stats.framesEvaluated + ' frames';
      }
    },

    updatePlayButton() {
      if (typeof document === 'undefined') return;
      const btn = document.getElementById('btnTimelinePlay');
      if (btn) {
        if (this.status === 'playing') {
          btn.textContent = '⏸ Pause Scene';
        } else if (this.status === 'paused') {
          btn.textContent = '▶ Resume Scene';
        } else {
          btn.textContent = '▶ Play Scene';
        }
      }
      const optBtn = document.getElementById('btnOptQuickPlay');
      if (optBtn) {
        if (this.status === 'playing') {
          optBtn.textContent = '⏸ Pause';
        } else if (this.status === 'paused') {
          optBtn.textContent = '▶ Resume';
        } else {
          optBtn.textContent = '▶ Preview';
        }
      }
      const camBtn = document.getElementById('btnCamQuickPlay');
      if (camBtn) {
        if (this.status === 'playing') {
          camBtn.textContent = '⏸ Pause';
        } else if (this.status === 'paused') {
          camBtn.textContent = '▶ Resume';
        } else {
          camBtn.textContent = '▶ Preview';
        }
      }
    },

    _bindUI() {
      if (typeof document === 'undefined') return;
      const btnPlay = document.getElementById('btnTimelinePlay');
      if (btnPlay) {
        btnPlay.addEventListener('click', () => this.toggle());
      }
      const btnReset = document.getElementById('btnTimelineReset');
      if (btnReset) {
        btnReset.addEventListener('click', () => this.stop());
      }
      const btnPrevFrame = document.getElementById('btnTimelinePrevFrame');
      if (btnPrevFrame) {
        btnPrevFrame.addEventListener('click', () => this.prevFrame());
      }
      const btnNextFrame = document.getElementById('btnTimelineNextFrame');
      if (btnNextFrame) {
        btnNextFrame.addEventListener('click', () => this.nextFrame());
      }
      const fpsSelect = document.getElementById('timelinePreviewFpsSelect');
      if (fpsSelect) {
        fpsSelect.addEventListener('change', (e) => {
          this.setPreviewFps(parseInt(e.target.value, 10) || 30);
        });
      }
      const scrubber = document.getElementById('timelineScrubber');
      if (scrubber) {
        scrubber.addEventListener('pointerdown', () => {
          this._isScrubbing = true;
          if (this.status === 'playing') {
            this.pause();
          }
        });
        const endScrub = () => {
          this._isScrubbing = false;
        };
        scrubber.addEventListener('pointerup', endScrub);
        scrubber.addEventListener('pointercancel', endScrub);
        scrubber.addEventListener('change', endScrub);
        scrubber.addEventListener('input', (e) => {
          this.seek(parseFloat(e.target.value) || 0);
        });
      }
    }
  };
})();
