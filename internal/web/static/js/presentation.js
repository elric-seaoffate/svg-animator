/**
 * Stage 19-M2: Presentation Storyboard, Fullscreen Presenter Mode & Interactive HTML Export
 * (`window.PresentationManager`)
 *
 * Thin browser adapter over the authoritative Go/WASM Presentation engine (`pkg/engine/scene/presentation.go`).
 * Slide playback and preview are strictly non-destructive and never mutate authored scene properties.
 */
(function () {
  'use strict';

  function defaultState() {
    return {
      enabled: false,
      title: '',
      autoPlay: false,
      loopDeck: false,
      showCaptions: true,
      defaultHoldDur: 3.0,
      activeSlideId: '',
      slides: []
    };
  }

  function escapeHTML(str) {
    return String(str || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  function getCanvasDims() {
    if (window.AppCoordinator && typeof window.AppCoordinator.getCanvasDimensions === 'function') {
      return window.AppCoordinator.getCanvasDimensions();
    }
    return {
      width: (window.Stage && window.Stage.canvasWidth) || 1280,
      height: (window.Stage && window.Stage.canvasHeight) || 720
    };
  }

  const PresentationManager = {
    state: defaultState(),
    schedule: [],
    totalDuration: 0,
    isPreviewingSlide: false,
    isPresenting: false,
    _presenterPlaying: false,
    _presenterTime: 0,
    _presenterRaf: null,
    _presenterLastTs: 0,
    _savedBaseline: null,
    _initialized: false,

    getState() {
      if (window.EngineBridge && window.EngineBridge.isReady() && typeof window.EngineBridge.getPresentation === 'function') {
        const res = window.EngineBridge.getPresentation();
        if (res && res.presentation) {
          this.state = res.presentation;
          this.schedule = Array.isArray(res.schedule) ? res.schedule : [];
          this.totalDuration = Number(res.totalDuration) || 0;
        }
      }
      return JSON.parse(JSON.stringify(this.state));
    },

    getTotalDuration() {
      this.getState();
      return this.totalDuration || 0;
    },

    hasDeck() {
      const st = this.getState();
      return Array.isArray(st.slides) && st.slides.length >= 2;
    },

    syncFromEngine(pres) {
      if (pres && typeof pres === 'object') {
        this.state = Object.assign(defaultState(), JSON.parse(JSON.stringify(pres)));
        if (!Array.isArray(this.state.slides)) this.state.slides = [];
      } else {
        this.state = defaultState();
      }
      if (window.EngineBridge && window.EngineBridge.isReady() && typeof window.EngineBridge.getPresentation === 'function') {
        const res = window.EngineBridge.getPresentation();
        if (res && res.presentation) {
          this.state = res.presentation;
          this.schedule = Array.isArray(res.schedule) ? res.schedule : [];
          this.totalDuration = Number(res.totalDuration) || 0;
        }
      }
      this.renderUI();
    },

    reset() {
      if (this.isPresenting) this.exitPresenterMode();
      if (this.isPreviewingSlide) this.exitSlidePreview();
      this.state = defaultState();
      this.schedule = [];
      this.totalDuration = 0;
      this.renderUI();
    },

    _recordChange() {
      if (window.AppCoordinator && typeof window.AppCoordinator.recordHistoryImmediate === 'function') {
        window.AppCoordinator.recordHistoryImmediate();
      } else if (window.HistoryManager && typeof window.HistoryManager.recordImmediate === 'function') {
        window.HistoryManager.recordImmediate();
      }
      this._syncExportDeckControls();
    },

    _syncExportDeckControls() {
      const count = (this.state.slides || []).length;
      const hasMulti = count >= 2;
      const expRow = document.getElementById('expPresentationDeckRow');
      const expChk = document.getElementById('expRenderPresentationChk');
      const expHint = document.getElementById('expPresentationDeckInfo');
      if (expRow) expRow.style.display = hasMulti ? 'flex' : 'none';
      if (expChk && !hasMulti) expChk.checked = false;
      if (expHint && hasMulti) expHint.textContent = `${count} slides (${this.totalDuration.toFixed(1)}s)`;

      const draftRow = document.getElementById('draftPresentationDeckRow');
      const draftChk = document.getElementById('draftRenderPresentationChk');
      const draftHint = document.getElementById('draftPresentationDeckInfo');
      if (draftRow) draftRow.style.display = hasMulti ? 'flex' : 'none';
      if (draftChk && !hasMulti) draftChk.checked = false;
      if (draftHint && hasMulti) draftHint.textContent = `${count} slides (${this.totalDuration.toFixed(1)}s)`;
    },

    // =========================================================================
    // Slide Authoring CRUD (Authoritative Go/WASM)
    // =========================================================================

    captureSlideFromCurrentView(customTitle) {
      const slides = this.state.slides || [];
      const nextNum = slides.length + 1;
      let cam = { mode: 'overview', targetType: 'coords', targetId: '', x: 50, y: 50, zoom: 1.0, roll: 0 };
      let spotlightTarget = '';
      let opticalPreset = '';

      const sel = window.AppCoordinator && typeof window.AppCoordinator.getActiveSelection === 'function'
        ? window.AppCoordinator.getActiveSelection()
        : null;
      if (sel && sel.id && ['node', 'group', 'lite', 'image'].includes(sel.type)) {
        const canon = (sel.type === 'group' && String(sel.id).startsWith('group-')) || (sel.type === 'image' && String(sel.id).startsWith('image-'))
          ? String(sel.id)
          : `${sel.type}-${sel.id}`;
        cam = { mode: 'target', targetType: sel.type, targetId: String(sel.id), x: 50, y: 50, zoom: 1.65, roll: 0 };
        spotlightTarget = canon;
      } else if (window.SceneState && typeof window.SceneState.buildRenderState === 'function') {
        const st = window.SceneState.buildRenderState();
        if (st && st.camera && st.camera.motion !== 'static') {
          cam = {
            mode: 'custom',
            targetType: 'coords',
            targetId: '',
            x: Number(st.camera.startX) || 50,
            y: Number(st.camera.startY) || 50,
            zoom: Math.max(1.0, Number(st.camera.startZoom) || 1.0),
            roll: Number(st.camera.startRoll) || 0
          };
        }
      }

      const slide = {
        title: customTitle || `Slide ${nextNum}`,
        notes: '',
        transitionType: nextNum === 1 ? 'cut' : 'camera-fly',
        transitionDur: nextNum === 1 ? 0 : 1.2,
        transitionEasing: 'ease-in-out',
        holdDur: this.state.defaultHoldDur || 3.0,
        timelineMode: 'continuous',
        startTime: 0,
        endTime: 0,
        camera: cam,
        opticalPreset,
        spotlightTarget,
        hiddenTargets: [],
        revealedTargets: []
      };

      return this.addSlide(slide);
    },

    addSlide(slide) {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.addPresentationSlide(slide);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          return res.slide;
        }
      }
      return null;
    },

    updateSlide(id, patch) {
      const existing = (this.state.slides || []).find((s) => s.id === id);
      if (!existing) return null;
      const merged = Object.assign({}, existing, patch, {
        camera: Object.assign({}, existing.camera || {}, (patch && patch.camera) || {})
      });
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updatePresentationSlide(id, merged);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          if (this.isPreviewingSlide && this.state.activeSlideId === id) {
            this.previewSlide(id);
          }
          return res.slide;
        }
      }
      return null;
    },

    deleteSlide(id) {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.deletePresentationSlide(id);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          if (this.state.slides.length === 0 && this.isPreviewingSlide) {
            this.exitSlidePreview();
          }
          this.renderUI();
          this._recordChange();
          return true;
        }
      }
      return false;
    },

    duplicateSlide(id) {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.duplicatePresentationSlide(id);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          return res.slide;
        }
      }
      return null;
    },

    moveSlide(id, direction) {
      const slides = this.state.slides || [];
      const idx = slides.findIndex((s) => s.id === id);
      const targetIdx = idx + direction;
      if (idx < 0 || targetIdx < 0 || targetIdx >= slides.length) return false;
      const ordered = slides.map((s) => s.id);
      const [item] = ordered.splice(idx, 1);
      ordered.splice(targetIdx, 0, item);
      return this.reorderSlides(ordered);
    },

    reorderSlides(orderedIds) {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.reorderPresentationSlides(orderedIds);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          return true;
        }
      }
      return false;
    },

    updateDeckSettings(patch) {
      const next = Object.assign({}, this.state, patch);
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updatePresentation(next);
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          return res.presentation;
        }
      }
      return null;
    },

    generateFromCameraStops() {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        // Sync current DOM camera stops into Go first
        if (window.SceneState && typeof window.SceneState.buildRenderState === 'function') {
          const st = window.SceneState.buildRenderState();
          if (st && st.camera) window.EngineBridge.updateCamera(st.camera);
        }
        const res = window.EngineBridge.generatePresentationFromCameraStops();
        if (res && res.success && res.presentation) {
          this.state = res.presentation;
          this.schedule = res.schedule || [];
          this.totalDuration = Number(res.totalDuration) || 0;
          this.renderUI();
          this._recordChange();
          if (window.AppCoordinator) {
            window.AppCoordinator.showNotification(`Generated ${this.state.slides.length} presentation slides from Camera Rig.`, 'info', 2500);
          }
          return res.presentation;
        }
      }
      return null;
    },

    syncToCameraJourney() {
      if (window.EngineBridge && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.syncPresentationToCameraJourney();
        if (res && res.success && res.camera) {
          window._cameraJourneyStops = JSON.parse(JSON.stringify(res.camera.stops || []));
          const camSel = document.getElementById('cameraMotionSelect');
          if (camSel) camSel.value = 'multi-stop';
          if (typeof window.renderCameraStopsList === 'function') window.renderCameraStopsList();
          if (window.AppCoordinator) {
            window.AppCoordinator.requestRender();
            window.AppCoordinator.recordHistoryImmediate();
            window.AppCoordinator.showNotification(`Synced ${res.camera.stops.length} slides to Multi-Stop Camera Rig.`, 'info', 2500);
          }
          return res.camera;
        }
        if (window.AppCoordinator) {
          window.AppCoordinator.showNotification('Add at least 2 slides before syncing to Camera Rig.', 'warning', 2500);
        }
      }
      return null;
    },

    // =========================================================================
    // Non-Destructive Visual Evaluation & Studio Slide Preview
    // =========================================================================

    _captureSceneDOMBaseline() {
      if (this._savedBaseline) return;
      const svg = document.querySelector('#svgContainer svg');
      if (!svg) return;
      const rig = svg.querySelector('.camera-rig') || svg.querySelector('#scene-world');
      const optRoot = svg.querySelector('#opt-filter-root');
      const visMap = new Map();
      svg.querySelectorAll('[data-semantic-target],[data-group-id],[data-node-id],[data-lite-id],[data-image-id],[data-flow-id],[data-glow-id],[data-ripple-id]').forEach((el) => {
        visMap.set(el, el.style.display || '');
      });
      this._savedBaseline = {
        rigTransform: rig ? (rig.getAttribute('transform') || '') : '',
        rigOpacity: rig ? (rig.style.opacity || '') : '',
        optFilter: optRoot ? (optRoot.getAttribute('filter') || '') : '',
        visMap
      };
    },

    _restoreSceneDOMBaseline() {
      if (!this._savedBaseline) return;
      const svg = document.querySelector('#svgContainer svg');
      if (svg) {
        const rig = svg.querySelector('.camera-rig') || svg.querySelector('#scene-world');
        if (rig) {
          if (this._savedBaseline.rigTransform) rig.setAttribute('transform', this._savedBaseline.rigTransform);
          else rig.removeAttribute('transform');
          rig.style.opacity = this._savedBaseline.rigOpacity;
        }
        const optRoot = svg.querySelector('#opt-filter-root');
        if (optRoot) {
          if (this._savedBaseline.optFilter) optRoot.setAttribute('filter', this._savedBaseline.optFilter);
          else optRoot.removeAttribute('filter');
        }
        this._savedBaseline.visMap.forEach((disp, el) => {
          if (el && el.style) el.style.display = disp;
        });
      }
      this._savedBaseline = null;
    },

    applyEvaluatedStateToStage(ev) {
      if (!ev || !ev.hasSlides) return;
      const svg = document.querySelector('#svgContainer svg');
      if (!svg) return;
      this._captureSceneDOMBaseline();

      const dims = getCanvasDims();
      const cw = dims.width || 1280;
      const ch = dims.height || 720;

      // 1. Apply camera framing + transition transform (non-destructive DOM override)
      const rig = svg.querySelector('.camera-rig') || svg.querySelector('#scene-world');
      if (rig) {
        let transform = ev.camTransform || '';
        let opacity = 1.0;
        if (ev.inTransition) {
          const p = ev.transitionProgress;
          if (ev.transitionType === 'crossfade') {
            opacity = p < 0.5 ? (1 - p * 1.4) : (0.3 + (p - 0.5) * 1.4);
          } else if (ev.transitionType === 'slide-left') {
            const dx = (1 - p) * cw * 0.35;
            transform = `translate(${dx.toFixed(1)} 0) ${transform}`;
          } else if (ev.transitionType === 'slide-up') {
            const dy = (1 - p) * ch * 0.35;
            transform = `translate(0 ${dy.toFixed(1)}) ${transform}`;
          } else if (ev.transitionType === 'zoom-fade') {
            opacity = Math.max(0.25, p);
          }
        }
        rig.setAttribute('transform', transform);
        rig.style.opacity = String(Math.max(0, Math.min(1, opacity)));
      }

      // 2. Apply non-destructive per-slide visibility overrides
      if (this._savedBaseline && this._savedBaseline.visMap) {
        this._savedBaseline.visMap.forEach((disp, el) => {
          if (el && el.style) el.style.display = disp;
        });
      }
      const matchTargetEls = (canonId) => {
        if (!canonId) return [];
        const esc = String(canonId).replace(/"/g, '');
        return Array.from(svg.querySelectorAll(`[data-semantic-target="${esc}"], [data-group-id="${esc}"], [id="${esc}"]`));
      };
      (ev.hiddenTargets || []).forEach((tid) => {
        matchTargetEls(tid).forEach((el) => { el.style.display = 'none'; });
      });
      (ev.revealedTargets || []).forEach((tid) => {
        matchTargetEls(tid).forEach((el) => { el.style.display = ''; });
      });

      // 3. Apply timeline window if slide specifies range or timestamp
      if (window.TimelinePlayer && typeof window.TimelinePlayer.seek === 'function') {
        const sl = (this.state.slides || [])[ev.activeSlideIndex];
        if (sl && (sl.timelineMode === 'range' || sl.timelineMode === 'timestamp')) {
          try { window.TimelinePlayer.seek(ev.sceneAnimTime); } catch (_) {}
        }
      }

      // 4. Update caption overlay if presenting
      this._updatePresenterHUD(ev);
    },

    evaluateAtTime(timeSec) {
      const dims = getCanvasDims();
      if (window.EngineBridge && window.EngineBridge.isReady() && typeof window.EngineBridge.evaluatePresentationAtTime === 'function') {
        return window.EngineBridge.evaluatePresentationAtTime(timeSec, dims.width, dims.height);
      }
      return null;
    },

    previewSlide(slideId) {
      this.getState();
      const idx = (this.state.slides || []).findIndex((s) => s.id === slideId);
      if (idx < 0) return null;
      this.state.activeSlideId = slideId;
      this.isPreviewingSlide = true;
      const win = this.schedule[idx];
      const evalT = win ? win.holdStart : 0;
      const ev = this.evaluateAtTime(evalT);
      if (ev) this.applyEvaluatedStateToStage(ev);
      this.renderUI();
      return ev;
    },

    exitSlidePreview() {
      this.isPreviewingSlide = false;
      this._restoreSceneDOMBaseline();
      if (window.AppCoordinator) window.AppCoordinator.requestRender();
      this.renderUI();
    },

    // =========================================================================
    // Live Fullscreen Presenter Mode (Step Navigation, Auto-Play, Scrub, Esc)
    // =========================================================================

    enterPresenterMode(startSlideIdx = 0) {
      this.getState();
      if (!this.state.slides || this.state.slides.length === 0) {
        if (window.AppCoordinator) {
          window.AppCoordinator.showNotification('Add at least one presentation slide first.', 'warning', 2500);
        }
        return false;
      }

      if (window.AppCoordinator && typeof window.AppCoordinator.clearSelection === 'function') {
        window.AppCoordinator.clearSelection({ reason: 'enter_presenter_mode' });
      }

      this.isPresenting = true;
      this.isPreviewingSlide = false;
      document.body.classList.add('presentation-mode-active');

      const hud = document.getElementById('presentationStageHUD');
      if (hud) hud.style.display = 'flex';

      const idx = Math.max(0, Math.min(this.state.slides.length - 1, startSlideIdx));
      const win = this.schedule[idx];
      this._presenterTime = win ? win.holdStart : 0;
      this._presenterPlaying = !!this.state.autoPlay;

      const ev = this.evaluateAtTime(this._presenterTime);
      if (ev) this.applyEvaluatedStateToStage(ev);

      this._startPresenterLoop();
      return true;
    },

    exitPresenterMode() {
      if (!this.isPresenting) return;
      this.isPresenting = false;
      this._presenterPlaying = false;
      if (this._presenterRaf) {
        cancelAnimationFrame(this._presenterRaf);
        this._presenterRaf = null;
      }
      document.body.classList.remove('presentation-mode-active');
      const hud = document.getElementById('presentationStageHUD');
      if (hud) hud.style.display = 'none';
      const cap = document.getElementById('presentationCaptionOverlay');
      if (cap) cap.style.display = 'none';
      if (document.fullscreenElement && typeof document.exitFullscreen === 'function') {
        document.exitFullscreen().catch(() => {});
      }
      this._restoreSceneDOMBaseline();
      if (window.AppCoordinator) window.AppCoordinator.requestRender();
      this.renderUI();
    },

    _startPresenterLoop() {
      if (this._presenterRaf) cancelAnimationFrame(this._presenterRaf);
      this._presenterLastTs = performance.now();
      const tick = (now) => {
        if (!this.isPresenting) return;
        const dt = Math.min(0.1, Math.max(0, (now - this._presenterLastTs) / 1000));
        this._presenterLastTs = now;

        const evBefore = this.evaluateAtTime(this._presenterTime);
        const shouldAdvance = this._presenterPlaying || (evBefore && evBefore.inTransition);
        if (shouldAdvance) {
          const prevEnd = (evBefore && evBefore.inTransition && !this._presenterPlaying && this.schedule[evBefore.activeSlideIndex])
            ? this.schedule[evBefore.activeSlideIndex].transitionEnd
            : null;
          this._presenterTime += dt;
          if (prevEnd !== null && this._presenterTime >= prevEnd) {
            this._presenterTime = prevEnd;
          }
          if (this.totalDuration > 0 && this._presenterTime >= this.totalDuration) {
            if (this.state.loopDeck) {
              this._presenterTime = this._presenterTime % this.totalDuration;
            } else {
              this._presenterTime = this.totalDuration;
              this._presenterPlaying = false;
            }
          }
          const evNow = this.evaluateAtTime(this._presenterTime);
          if (evNow) this.applyEvaluatedStateToStage(evNow);
        }
        this._presenterRaf = requestAnimationFrame(tick);
      };
      this._presenterRaf = requestAnimationFrame(tick);
    },

    goToSlideIndex(idx, playTransition = true) {
      if (!this.state.slides || this.state.slides.length === 0) return null;
      const clamped = Math.max(0, Math.min(this.state.slides.length - 1, idx));
      const win = this.schedule[clamped];
      if (!win) return null;
      this._presenterTime = (playTransition && clamped > 0 && win.effectiveTrans > 0) ? win.transitionStart : win.holdStart;
      const ev = this.evaluateAtTime(this._presenterTime);
      if (ev) this.applyEvaluatedStateToStage(ev);
      return ev;
    },

    nextSlide() {
      const ev = this.evaluateAtTime(this._presenterTime);
      const curIdx = ev ? ev.activeSlideIndex : 0;
      if (curIdx + 1 < (this.state.slides || []).length) {
        return this.goToSlideIndex(curIdx + 1, true);
      } else if (this.state.loopDeck) {
        return this.goToSlideIndex(0, false);
      }
      return ev;
    },

    prevSlide() {
      const ev = this.evaluateAtTime(this._presenterTime);
      const curIdx = ev ? ev.activeSlideIndex : 0;
      const target = Math.max(0, curIdx - 1);
      return this.goToSlideIndex(target, false);
    },

    togglePresenterPlay() {
      this._presenterPlaying = !this._presenterPlaying;
      const ev = this.evaluateAtTime(this._presenterTime);
      if (ev) this._updatePresenterHUD(ev);
      return this._presenterPlaying;
    },

    seekPresentationTime(sec) {
      this._presenterTime = Math.max(0, Math.min(this.totalDuration || 0, Number(sec) || 0));
      const ev = this.evaluateAtTime(this._presenterTime);
      if (ev) this.applyEvaluatedStateToStage(ev);
      return ev;
    },

    _updatePresenterHUD(ev) {
      if (!this.isPresenting || !ev) return;
      const total = (this.state.slides || []).length;
      const counter = document.getElementById('presHudCounter');
      const titleEl = document.getElementById('presHudTitle');
      const playBtn = document.getElementById('btnPresHudPlay');
      const scrub = document.getElementById('presHudScrub');
      if (counter) counter.textContent = `Slide ${ev.activeSlideIndex + 1} / ${total} • ${ev.time.toFixed(1)}s / ${ev.totalDuration.toFixed(1)}s`;
      if (titleEl) titleEl.textContent = ev.activeSlideTitle || '';
      if (playBtn) playBtn.textContent = this._presenterPlaying ? '⏸ Pause' : '▶ Auto';
      if (scrub) {
        scrub.max = String(ev.totalDuration || 1);
        scrub.value = String(ev.time || 0);
      }
      const cap = document.getElementById('presentationCaptionOverlay');
      if (cap) {
        if (this.state.showCaptions && (ev.activeSlideTitle || ev.activeSlideNotes)) {
          cap.style.display = 'block';
          const capTitle = document.getElementById('presCaptionTitle');
          const capNotes = document.getElementById('presCaptionNotes');
          if (capTitle) capTitle.textContent = ev.activeSlideTitle || '';
          if (capNotes) capNotes.textContent = ev.activeSlideNotes || '';
        } else {
          cap.style.display = 'none';
        }
      }
    },

    // =========================================================================
    // Export Production: Deck SVG Injection & Standalone Interactive HTML
    // =========================================================================

    buildResolvedDeckPayload() {
      const st = this.getState();
      const dims = getCanvasDims();
      const slides = (st.slides || []).map((sl, idx) => {
        const win = this.schedule[idx];
        const ev = this.evaluateAtTime(win ? win.holdStart : 0);
        return Object.assign({}, sl, {
          resolvedCam: ev ? { x: ev.camX, y: ev.camY, zoom: ev.camZoom, roll: ev.camRoll } : sl.camera
        });
      });
      return Object.assign({}, st, {
        canvasWidth: dims.width || 1280,
        canvasHeight: dims.height || 720,
        totalDuration: this.totalDuration || 0,
        slides
      });
    },

    injectDeckIntoSVG(svgString) {
      if (!svgString || !this.hasDeck()) return svgString;
      const deckJSON = JSON.stringify(this.buildResolvedDeckPayload())
        .replace(/</g, '\\u003c')
        .replace(/>/g, '\\u003e')
        .replace(/&/g, '\\u0026')
        .replace(/\u2028/g, '\\u2028')
        .replace(/\u2029/g, '\\u2029');
      const scriptTag = `<script id="sva-presentation-deck" type="application/json">${deckJSON}</script>`;
      const closeIdx = svgString.lastIndexOf('</svg>');
      if (closeIdx === -1) return svgString + scriptTag;
      return svgString.slice(0, closeIdx) + scriptTag + svgString.slice(closeIdx);
    },

    buildInteractiveHTML() {
      const dims = getCanvasDims();
      const w = dims.width || 1280;
      const h = dims.height || 720;
      const renderState = window.currentRenderState || (window.SceneState ? window.SceneState.buildRenderState() : null);
      const rawSvg = (renderState && typeof window.buildFullSVG === 'function')
        ? window.buildFullSVG(renderState)
        : (document.getElementById('svgContainer')?.innerHTML || '');
      const cleanSvg = (typeof window.serializeSVGForExport === 'function' && typeof DOMParser !== 'undefined' && typeof XMLSerializer !== 'undefined')
        ? window.serializeSVGForExport(rawSvg)
        : rawSvg;
      const deckPayload = this.buildResolvedDeckPayload();
      const safeDeckJSON = JSON.stringify(deckPayload)
        .replace(/</g, '\\u003c')
        .replace(/>/g, '\\u003e')
        .replace(/&/g, '\\u0026')
        .replace(/\u2028/g, '\\u2028')
        .replace(/\u2029/g, '\\u2029');
      const title = escapeHTML(deckPayload.title || (window.ProjectManager ? window.ProjectManager.currentProjectName : 'SVG Presentation'));

      return `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>${title} — Interactive Presentation</title>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body { background: #070b12; color: #e6edf3; font-family: system-ui, -apple-system, Segoe UI, Roboto, sans-serif; height: 100vh; overflow: hidden; display: flex; flex-direction: column; }
    .stage { flex: 1; display: flex; align-items: center; justify-content: center; position: relative; overflow: hidden; padding: 12px; }
    .stage svg { max-width: 100%; max-height: 100%; width: auto; height: auto; box-shadow: 0 18px 48px rgba(0,0,0,0.55); border-radius: 6px; }
    .caption { position: fixed; left: 24px; bottom: 72px; max-width: 680px; background: rgba(13,17,23,0.86); border: 1px solid rgba(88,166,255,0.45); border-radius: 10px; padding: 12px 16px; backdrop-filter: blur(8px); }
    .caption-title { font-size: 1rem; font-weight: 700; color: #f0f6fc; }
    .caption-notes { font-size: 0.85rem; color: #c9d1d9; margin-top: 4px; }
    .hud { height: 54px; background: rgba(13,17,23,0.94); border-top: 1px solid #30363d; display: flex; align-items: center; justify-content: space-between; padding: 0 16px; gap: 12px; }
    .hud-group { display: flex; align-items: center; gap: 8px; }
    .hud button, .hud select { background: #161b22; color: #e6edf3; border: 1px solid #30363d; border-radius: 6px; padding: 6px 12px; font-size: 0.82rem; font-weight: 600; cursor: pointer; }
    .hud button:hover { border-color: #58a6ff; }
    .hud-meta { font-size: 0.82rem; color: #8b949e; }
  </style>
</head>
<body>
  <div class="stage" id="presStage">${cleanSvg}</div>
  <div class="caption" id="presCaption" style="display:none;">
    <div class="caption-title" id="presCapTitle"></div>
    <div class="caption-notes" id="presCapNotes"></div>
  </div>
  <div class="hud">
    <div class="hud-group">
      <button type="button" id="btnPrev">&#x25C0; Prev</button>
      <button type="button" id="btnNext">Next &#x25B6;</button>
      <button type="button" id="btnAuto">&#x25B6; Auto</button>
      <select id="selSlide" aria-label="Jump to slide"></select>
    </div>
    <div class="hud-meta" id="hudStatus"></div>
    <div class="hud-group">
      <button type="button" id="btnCaptions">Captions</button>
      <button type="button" id="btnFullscreen">Fullscreen</button>
    </div>
  </div>
  <script id="sva-presentation-deck" type="application/json">${safeDeckJSON}</script>
  <script>
  (function () {
    const deck = JSON.parse(document.getElementById('sva-presentation-deck').textContent || '{}');
    const slides = Array.isArray(deck.slides) ? deck.slides : [];
    const cw = deck.canvasWidth || ${w};
    const ch = deck.canvasHeight || ${h};
    const defHold = Number(deck.defaultHoldDur) > 0 ? Number(deck.defaultHoldDur) : 3.0;
    const svg = document.querySelector('#presStage svg');
    const rig = svg ? (svg.querySelector('.camera-rig') || svg.querySelector('#scene-world')) : null;

    const baseVis = new Map();
    if (svg) {
      svg.querySelectorAll('[data-semantic-target],[data-group-id],[data-node-id],[data-lite-id],[data-image-id],[data-flow-id],[data-glow-id],[data-ripple-id]').forEach(el => {
        baseVis.set(el, el.style.display || '');
      });
    }

    const sched = [];
    let totalDur = 0;
    slides.forEach((sl, i) => {
      const tr = (i === 0 || sl.transitionType === 'cut') ? 0 : Math.max(0.1, Number(sl.transitionDur) || 1.2);
      const hd = Number(sl.holdDur) > 0 ? Number(sl.holdDur) : defHold;
      sched.push({ t0: totalDur, t1: totalDur + tr, h0: totalDur + tr, h1: totalDur + tr + hd, tr, hd });
      totalDur += tr + hd;
    });

    let curTime = 0;
    let playing = !!deck.autoPlay;
    let showCap = deck.showCaptions !== false;
    let lastTs = performance.now();

    const sel = document.getElementById('selSlide');
    slides.forEach((sl, i) => {
      const opt = document.createElement('option');
      opt.value = String(i);
      opt.textContent = (i + 1) + '. ' + (sl.title || ('Slide ' + (i + 1)));
      sel.appendChild(opt);
    });

    function ease(name, p) {
      if (p <= 0) return 0;
      if (p >= 1) return 1;
      if (name === 'linear') return p;
      if (name === 'cinematic') return p < 0.5 ? 16*p*p*p*p*p : 1 - Math.pow(-2*p+2, 5)/2;
      if (name === 'whip') return p < 0.5 ? 4*p*p*p : 1 - Math.pow(-2*p+2, 3)/2;
      return p < 0.5 ? 2*p*p : 1 - Math.pow(-2*p+2, 2)/2;
    }

    function applyAt(sec) {
      if (!slides.length) return;
      let t = Math.max(0, sec);
      if (totalDur > 0) t = deck.loopDeck ? (t % totalDur) : Math.min(t, totalDur);
      let idx = sched.length - 1;
      for (let i = 0; i < sched.length; i++) {
        if (t < sched[i].h1 || i === sched.length - 1) { idx = i; break; }
      }
      const prevIdx = idx > 0 ? idx - 1 : 0;
      const win = sched[idx];
      const sl = slides[idx];
      const inTrans = idx > 0 && win.tr > 0 && t < win.t1;
      const rawP = inTrans ? Math.max(0, Math.min(1, (t - win.t0) / win.tr)) : 1.0;
      const ep = ease(sl.transitionEasing || 'ease-in-out', rawP);

      const getCam = (i) => {
        const c = (slides[i] && (slides[i].resolvedCam || slides[i].camera)) || {};
        return { x: Number(c.x !== undefined ? c.x : 50), y: Number(c.y !== undefined ? c.y : 50), zoom: Math.max(0.25, Number(c.zoom) || 1), roll: Number(c.roll) || 0 };
      };
      const a = getCam(prevIdx), b = getCam(idx);
      const cx = a.x + (b.x - a.x) * ep;
      const cy = a.y + (b.y - a.y) * ep;
      const cz = a.zoom + (b.zoom - a.zoom) * ep;
      const cr = a.roll + (b.roll - a.roll) * ep;

      if (rig) {
        let tx = (cw / 2) - ((cx / 100) * cw) * cz;
        let ty = (ch / 2) - ((cy / 100) * ch) * cz;
        let op = 1.0;
        if (inTrans) {
          if (sl.transitionType === 'crossfade') op = rawP < 0.5 ? (1 - rawP * 1.4) : (0.3 + (rawP - 0.5) * 1.4);
          else if (sl.transitionType === 'slide-left') tx += (1 - ep) * cw * 0.35;
          else if (sl.transitionType === 'slide-up') ty += (1 - ep) * ch * 0.35;
          else if (sl.transitionType === 'zoom-fade') op = Math.max(0.25, rawP);
        }
        const rot = Math.abs(cr) > 0.01 ? (' rotate(' + cr.toFixed(2) + ' ' + (cw/2).toFixed(1) + ' ' + (ch/2).toFixed(1) + ')') : '';
        rig.setAttribute('transform', 'translate(' + tx.toFixed(2) + ' ' + ty.toFixed(2) + ')' + rot + ' scale(' + cz.toFixed(4) + ')');
        rig.style.opacity = String(Math.max(0, Math.min(1, op)));
      }

      baseVis.forEach((d, el) => { el.style.display = d; });
      const findT = (id) => svg ? Array.from(svg.querySelectorAll('[data-semantic-target="' + id + '"], [data-group-id="' + id + '"], [id="' + id + '"]')) : [];
      (sl.hiddenTargets || []).forEach(id => findT(id).forEach(el => { el.style.display = 'none'; }));
      (sl.revealedTargets || []).forEach(id => findT(id).forEach(el => { el.style.display = ''; }));

      sel.value = String(idx);
      document.getElementById('hudStatus').textContent = 'Slide ' + (idx + 1) + ' / ' + slides.length + ' — ' + (sl.title || '');
      document.getElementById('btnAuto').textContent = playing ? '⏸ Pause' : '▶ Auto';

      const cap = document.getElementById('presCaption');
      if (showCap && (sl.title || sl.notes)) {
        cap.style.display = 'block';
        document.getElementById('presCapTitle').textContent = sl.title || '';
        document.getElementById('presCapNotes').textContent = sl.notes || '';
      } else {
        cap.style.display = 'none';
      }
      return { idx, inTrans, win };
    }

    function goSlide(i, animate) {
      if (!slides.length) return;
      const c = Math.max(0, Math.min(slides.length - 1, i));
      const w = sched[c];
      curTime = (animate && c > 0 && w.tr > 0) ? w.t0 : w.h0;
      applyAt(curTime);
    }

    document.getElementById('btnPrev').onclick = () => { const cur = parseInt(sel.value, 10) || 0; goSlide(cur - 1, false); };
    document.getElementById('btnNext').onclick = () => { const cur = parseInt(sel.value, 10) || 0; goSlide(cur + 1 < slides.length ? cur + 1 : (deck.loopDeck ? 0 : cur), true); };
    document.getElementById('btnAuto').onclick = () => { playing = !playing; applyAt(curTime); };
    sel.onchange = () => goSlide(parseInt(sel.value, 10) || 0, true);
    document.getElementById('btnCaptions').onclick = () => { showCap = !showCap; applyAt(curTime); };
    document.getElementById('btnFullscreen').onclick = () => {
      if (!document.fullscreenElement && document.documentElement.requestFullscreen) document.documentElement.requestFullscreen().catch(() => {});
      else if (document.exitFullscreen) document.exitFullscreen().catch(() => {});
    };

    window.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowRight' || e.key === ' ' || e.key === 'PageDown') { e.preventDefault(); document.getElementById('btnNext').click(); }
      else if (e.key === 'ArrowLeft' || e.key === 'PageUp') { e.preventDefault(); document.getElementById('btnPrev').click(); }
      else if (e.key === 'Home') { e.preventDefault(); goSlide(0, false); }
      else if (e.key === 'End') { e.preventDefault(); goSlide(slides.length - 1, false); }
      else if (e.key === 'c' || e.key === 'C') { showCap = !showCap; applyAt(curTime); }
      else if (e.key === 'f' || e.key === 'F') { document.getElementById('btnFullscreen').click(); }
      else if (e.key >= '1' && e.key <= '9') { const n = parseInt(e.key, 10) - 1; if (n < slides.length) goSlide(n, true); }
    });

    window.__svaPresentationPlayer = { goSlide, applyAt, getState: () => ({ curTime, slideIndex: parseInt(sel.value, 10) || 0, totalSlides: slides.length }) };

    function loop(now) {
      const dt = Math.min(0.1, Math.max(0, (now - lastTs) / 1000));
      lastTs = now;
      const st = applyAt(curTime);
      if (st && (playing || st.inTrans)) {
        curTime += dt;
        if (st.inTrans && !playing && curTime >= st.win.t1) curTime = st.win.t1;
        if (totalDur > 0 && curTime >= totalDur) {
          if (deck.loopDeck) curTime = curTime % totalDur;
          else { curTime = totalDur; playing = false; }
        }
      }
      requestAnimationFrame(loop);
    }
    applyAt(0);
    requestAnimationFrame(loop);
  })();
  </script>
</body>
</html>`;
    },

    exportInteractiveHTML() {
      const html = this.buildInteractiveHTML();
      const base = (typeof window.getCleanBaseName === 'function' ? window.getCleanBaseName() : 'presentation') || 'presentation';
      const blob = new Blob([html], { type: 'text/html;charset=utf-8' });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.style.display = 'none';
      a.href = url;
      a.download = `${base}_presentation.html`;
      document.body.appendChild(a);
      a.click();
      setTimeout(() => {
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
      }, 200);
      return html;
    },

    // =========================================================================
    // Storyboard Panel UI Rendering & Event Bindings
    // =========================================================================

    _collectSceneTargets() {
      const list = [];
      const groups = (window.ObjectGroups && Array.isArray(window.ObjectGroups.list)) ? window.ObjectGroups.list : [];
      groups.forEach((g) => list.push({ id: String(g.id), label: `Group: ${g.name || g.id}` }));
      const nodes = (window.DiagramNodes && Array.isArray(window.DiagramNodes.list)) ? window.DiagramNodes.list : [];
      nodes.forEach((n) => list.push({ id: `node-${n.id}`, label: `Shape: ${n.name || n.text || ('#' + n.id)}` }));
      const lites = (window.LiteEffects && Array.isArray(window.LiteEffects.list)) ? window.LiteEffects.list : [];
      lites.forEach((l) => list.push({ id: `lite-${l.id}`, label: `Lite: ${l.name || l.text || l.kind}` }));
      const imgs = (window.ImageObjects && Array.isArray(window.ImageObjects.list)) ? window.ImageObjects.list : [];
      imgs.forEach((i) => list.push({ id: String(i.id).startsWith('image-') ? String(i.id) : `image-${i.id}`, label: `Image: ${i.name || i.id}` }));
      return list;
    },

    renderUI() {
      const titleIn = document.getElementById('presDeckTitleInput');
      if (titleIn && document.activeElement !== titleIn) titleIn.value = this.state.title || '';
      const defHoldIn = document.getElementById('presDefaultHoldInput');
      if (defHoldIn && document.activeElement !== defHoldIn) defHoldIn.value = this.state.defaultHoldDur || 3.0;
      const autoChk = document.getElementById('presAutoPlayChk');
      if (autoChk) autoChk.checked = !!this.state.autoPlay;
      const loopChk = document.getElementById('presLoopDeckChk');
      if (loopChk) loopChk.checked = !!this.state.loopDeck;
      const capChk = document.getElementById('presShowCaptionsChk');
      if (capChk) capChk.checked = this.state.showCaptions !== false;

      const summary = document.getElementById('presDeckSummaryBadge');
      const slides = this.state.slides || [];
      if (summary) {
        summary.textContent = slides.length === 0
          ? 'No slides yet'
          : `${slides.length} slide${slides.length === 1 ? '' : 's'} • ${this.totalDuration.toFixed(1)}s total`;
      }

      const exitPrevBtn = document.getElementById('btnExitSlidePreview');
      if (exitPrevBtn) exitPrevBtn.style.display = this.isPreviewingSlide ? 'inline-flex' : 'none';

      const listEl = document.getElementById('presentationSlidesList');
      if (listEl) {
        if (slides.length === 0) {
          listEl.innerHTML = '<div class="stage-hint">No presentation slides yet. Click <strong>+ Capture Slide</strong> or <strong>⚡ From Camera Stops</strong>.</div>';
        } else {
          listEl.innerHTML = '';
          slides.forEach((sl, idx) => {
            const isActive = sl.id === this.state.activeSlideId;
            const card = document.createElement('div');
            card.className = 'pres-slide-card' + (isActive ? ' active' : '');
            card.setAttribute('data-slide-id', sl.id);

            const camSummary = sl.camera && sl.camera.mode === 'target'
              ? `Target ${sl.camera.targetType}:${sl.camera.targetId} (${(sl.camera.zoom || 1).toFixed(1)}×)`
              : (sl.camera && sl.camera.mode === 'overview'
                ? 'Full Canvas (1.0×)'
                : `X:${Math.round(sl.camera?.x ?? 50)}% Y:${Math.round(sl.camera?.y ?? 50)}% (${(sl.camera?.zoom || 1).toFixed(1)}×)`);
            const transLabel = sl.transitionType === 'cut' ? 'Cut' : `${sl.transitionDur || 1.2}s ${sl.transitionType || 'camera-fly'}`;

            card.innerHTML =
              `<div class="pres-slide-card-top">` +
                `<span class="pres-slide-num">#${idx + 1}</span>` +
                `<span class="pres-slide-title">${escapeHTML(sl.title || ('Slide ' + (idx + 1)))}</span>` +
              `</div>` +
              `<div class="pres-slide-meta">${escapeHTML(transLabel)} • Hold ${sl.holdDur > 0 ? sl.holdDur + 's' : 'Manual'} • ${escapeHTML(camSummary)}</div>` +
              `<div class="pres-slide-actions">` +
                `<button type="button" class="btn-pres-act" data-act="preview" title="Preview slide">👁</button>` +
                `<button type="button" class="btn-pres-act" data-act="up" ${idx === 0 ? 'disabled' : ''} title="Move Up">↑</button>` +
                `<button type="button" class="btn-pres-act" data-act="down" ${idx === slides.length - 1 ? 'disabled' : ''} title="Move Down">↓</button>` +
                `<button type="button" class="btn-pres-act" data-act="dup" title="Duplicate slide">⧉</button>` +
                `<button type="button" class="btn-pres-act" data-act="del" title="Delete slide">✕</button>` +
              `</div>`;

            card.addEventListener('click', (e) => {
              const btn = e.target.closest ? e.target.closest('[data-act]') : null;
              if (btn) {
                e.stopPropagation();
                const act = btn.getAttribute('data-act');
                if (act === 'preview') this.previewSlide(sl.id);
                else if (act === 'up') this.moveSlide(sl.id, -1);
                else if (act === 'down') this.moveSlide(sl.id, 1);
                else if (act === 'dup') this.duplicateSlide(sl.id);
                else if (act === 'del') this.deleteSlide(sl.id);
                return;
              }
              this.state.activeSlideId = sl.id;
              this.renderUI();
            });
            listEl.appendChild(card);
          });
        }
      }

      // Active Slide Inspector
      const inspector = document.getElementById('presActiveSlideInspector');
      const activeSlide = slides.find((s) => s.id === this.state.activeSlideId) || slides[0] || null;
      if (inspector) {
        if (!activeSlide) {
          inspector.style.display = 'none';
        } else {
          inspector.style.display = 'block';
          const setVal = (id, v) => {
            const el = document.getElementById(id);
            if (el && document.activeElement !== el) el.value = v;
          };
          setVal('presSlideTitleInput', activeSlide.title || '');
          setVal('presSlideNotesInput', activeSlide.notes || '');
          setVal('presSlideCamModeSelect', (activeSlide.camera && activeSlide.camera.mode) || 'custom');
          setVal('presSlideCamXInput', activeSlide.camera?.x ?? 50);
          setVal('presSlideCamYInput', activeSlide.camera?.y ?? 50);
          setVal('presSlideCamZoomInput', activeSlide.camera?.zoom ?? 1.0);
          setVal('presSlideCamRollInput', activeSlide.camera?.roll ?? 0);
          setVal('presSlideTransTypeSelect', activeSlide.transitionType || 'camera-fly');
          setVal('presSlideTransDurInput', activeSlide.transitionDur ?? 1.2);
          setVal('presSlideTransEasingSelect', activeSlide.transitionEasing || 'ease-in-out');
          setVal('presSlideHoldDurInput', activeSlide.holdDur ?? 3.0);
          setVal('presSlideTimelineModeSelect', activeSlide.timelineMode || 'continuous');
          setVal('presSlideStartTimeInput', activeSlide.startTime ?? 0);
          setVal('presSlideEndTimeInput', activeSlide.endTime ?? 0);
          setVal('presSlideOpticalPresetSelect', activeSlide.opticalPreset || '');

          // Missing-target non-destructive warning check
          const warnBox = document.getElementById('presMissingTargetWarn');
          const idx = slides.findIndex((s) => s.id === activeSlide.id);
          const evCheck = this.evaluateAtTime(this.schedule[idx] ? this.schedule[idx].holdStart : 0);
          if (warnBox) {
            if (evCheck && Array.isArray(evCheck.missingTargets) && evCheck.missingTargets.length > 0) {
              warnBox.style.display = 'block';
              warnBox.textContent = `⚠ Missing target reference: ${evCheck.missingTargets.join(', ')} (retaining last valid camera position).`;
            } else {
              warnBox.style.display = 'none';
            }
          }

          // Per-slide visibility overrides checklist
          const visBox = document.getElementById('presSlideHiddenTargetsList');
          if (visBox) {
            const targets = this._collectSceneTargets();
            const hiddenSet = new Set(activeSlide.hiddenTargets || []);
            if (targets.length === 0) {
              visBox.innerHTML = '<div class="stage-hint">Add shapes, groups, or images to configure per-slide visibility.</div>';
            } else {
              visBox.innerHTML = '';
              targets.forEach((t) => {
                const lbl = document.createElement('label');
                lbl.className = 'pres-vis-row';
                const chk = document.createElement('input');
                chk.type = 'checkbox';
                chk.checked = !hiddenSet.has(t.id);
                chk.addEventListener('change', () => {
                  const nextHidden = new Set(activeSlide.hiddenTargets || []);
                  if (chk.checked) nextHidden.delete(t.id);
                  else nextHidden.add(t.id);
                  this.updateSlide(activeSlide.id, { hiddenTargets: Array.from(nextHidden) });
                });
                const span = document.createElement('span');
                span.textContent = t.label;
                lbl.appendChild(chk);
                lbl.appendChild(span);
                visBox.appendChild(lbl);
              });
            }
          }
        }
      }

      this._syncExportDeckControls();
    },

    init() {
      if (this._initialized) return;
      this._initialized = true;

      document.getElementById('btnLaunchPresenter')?.addEventListener('click', () => this.enterPresenterMode(0));
      document.getElementById('btnPresLaunchInPanel')?.addEventListener('click', () => this.enterPresenterMode(0));
      document.getElementById('btnPresCaptureSlide')?.addEventListener('click', () => this.captureSlideFromCurrentView());
      document.getElementById('btnPresFromCamStops')?.addEventListener('click', () => this.generateFromCameraStops());
      document.getElementById('btnPresSyncToCam')?.addEventListener('click', () => this.syncToCameraJourney());
      document.getElementById('btnExitSlidePreview')?.addEventListener('click', () => this.exitSlidePreview());
      document.getElementById('btnExportPresentationHTML')?.addEventListener('click', () => this.exportInteractiveHTML());
      document.getElementById('btnExportDeckHTMLFromExport')?.addEventListener('click', () => this.exportInteractiveHTML());

      // Deck settings listeners
      document.getElementById('presDeckTitleInput')?.addEventListener('change', (e) => this.updateDeckSettings({ title: e.target.value }));
      document.getElementById('presDefaultHoldInput')?.addEventListener('change', (e) => this.updateDeckSettings({ defaultHoldDur: parseFloat(e.target.value) || 3.0 }));
      document.getElementById('presAutoPlayChk')?.addEventListener('change', (e) => this.updateDeckSettings({ autoPlay: !!e.target.checked }));
      document.getElementById('presLoopDeckChk')?.addEventListener('change', (e) => this.updateDeckSettings({ loopDeck: !!e.target.checked }));
      document.getElementById('presShowCaptionsChk')?.addEventListener('change', (e) => this.updateDeckSettings({ showCaptions: !!e.target.checked }));

      // Active slide inspector listeners
      const updateActiveFromInspector = () => {
        const id = this.state.activeSlideId || (this.state.slides[0] && this.state.slides[0].id);
        if (!id) return;
        this.updateSlide(id, {
          title: document.getElementById('presSlideTitleInput')?.value || '',
          notes: document.getElementById('presSlideNotesInput')?.value || '',
          transitionType: document.getElementById('presSlideTransTypeSelect')?.value || 'camera-fly',
          transitionDur: parseFloat(document.getElementById('presSlideTransDurInput')?.value) || 1.2,
          transitionEasing: document.getElementById('presSlideTransEasingSelect')?.value || 'ease-in-out',
          holdDur: parseFloat(document.getElementById('presSlideHoldDurInput')?.value) || 0,
          timelineMode: document.getElementById('presSlideTimelineModeSelect')?.value || 'continuous',
          startTime: parseFloat(document.getElementById('presSlideStartTimeInput')?.value) || 0,
          endTime: parseFloat(document.getElementById('presSlideEndTimeInput')?.value) || 0,
          opticalPreset: document.getElementById('presSlideOpticalPresetSelect')?.value || '',
          camera: {
            mode: document.getElementById('presSlideCamModeSelect')?.value || 'custom',
            x: parseFloat(document.getElementById('presSlideCamXInput')?.value) || 50,
            y: parseFloat(document.getElementById('presSlideCamYInput')?.value) || 50,
            zoom: parseFloat(document.getElementById('presSlideCamZoomInput')?.value) || 1.0,
            roll: parseFloat(document.getElementById('presSlideCamRollInput')?.value) || 0
          }
        });
      };

      [
        'presSlideTitleInput', 'presSlideNotesInput', 'presSlideCamModeSelect',
        'presSlideCamXInput', 'presSlideCamYInput', 'presSlideCamZoomInput', 'presSlideCamRollInput',
        'presSlideTransTypeSelect', 'presSlideTransDurInput', 'presSlideTransEasingSelect',
        'presSlideHoldDurInput', 'presSlideTimelineModeSelect', 'presSlideStartTimeInput',
        'presSlideEndTimeInput', 'presSlideOpticalPresetSelect'
      ].forEach((id) => {
        document.getElementById(id)?.addEventListener('change', updateActiveFromInspector);
      });

      // Presenter HUD controls
      document.getElementById('btnPresHudPrev')?.addEventListener('click', () => this.prevSlide());
      document.getElementById('btnPresHudNext')?.addEventListener('click', () => this.nextSlide());
      document.getElementById('btnPresHudPlay')?.addEventListener('click', () => this.togglePresenterPlay());
      document.getElementById('btnPresHudReset')?.addEventListener('click', () => this.goToSlideIndex(0, false));
      document.getElementById('btnPresHudExit')?.addEventListener('click', () => this.exitPresenterMode());
      document.getElementById('presHudScrub')?.addEventListener('input', (e) => this.seekPresentationTime(parseFloat(e.target.value) || 0));

      // Global Presenter Mode keyboard shortcuts
      window.addEventListener('keydown', (e) => {
        const tag = document.activeElement ? document.activeElement.tagName : '';
        const typing = ['INPUT', 'TEXTAREA', 'SELECT'].includes(tag);
        if (e.key === 'F5' && !typing && (this.state.slides || []).length > 0) {
          e.preventDefault();
          if (this.isPresenting) this.exitPresenterMode();
          else this.enterPresenterMode(0);
          return;
        }
        if (!this.isPresenting) return;
        if (e.key === 'Escape') {
          e.preventDefault();
          this.exitPresenterMode();
        } else if (e.key === 'ArrowRight' || e.key === ' ' || e.key === 'PageDown') {
          e.preventDefault();
          this.nextSlide();
        } else if (e.key === 'ArrowLeft' || e.key === 'PageUp') {
          e.preventDefault();
          this.prevSlide();
        } else if (e.key === 'Home') {
          e.preventDefault();
          this.goToSlideIndex(0, false);
        } else if (e.key === 'End') {
          e.preventDefault();
          this.goToSlideIndex((this.state.slides || []).length - 1, false);
        } else if (e.key >= '1' && e.key <= '9') {
          const n = parseInt(e.key, 10) - 1;
          if (n < (this.state.slides || []).length) {
            e.preventDefault();
            this.goToSlideIndex(n, true);
          }
        }
      });

      this.renderUI();
    }
  };

  window.PresentationManager = PresentationManager;
  if (typeof document !== 'undefined') {
    document.addEventListener('DOMContentLoaded', () => PresentationManager.init());
  }
})();
