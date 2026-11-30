/**
 * Layer 3: Operational Scene State & DOM Control State Adaptor
 *
 * Owns the canonical operational state for canvas dimensions, background photo,
 * optical filters, camera rig, 3D mitered frame, and grid snapping settings,
 * plus the master SVG compilation pipeline (`buildFullSVG`, `serializeSVGForExport`).
 *
 * `ControlStateAdaptor` keeps the 95 tracked DOM controls and `SceneState.controls`
 * synchronized so operational modules never need to query DOM inputs directly.
 */
(function() {
  const TRACKED_CONTROL_IDS = [
    'canvasPatternSelect',
    'canvasPresetSelect',
    'canvasWidthInput',
    'canvasHeightInput',
    'photoFitSelect',
    'photoCropZoomSlider',
    'photoCropZoomNum',
    'photoCropXSlider',
    'photoCropXNum',
    'photoCropYSlider',
    'photoCropYNum',
    'canvasBgColorPicker',
    'canvasBgTransparent',
    'canvasGridColorPicker',
    'canvasGridSizeSlider',
    'canvasGridSizeNum',
    'chkSnapToGrid',
    'snapGridSizeSlider',
    'snapGridSizeNum',
    'loopSelect',
    'durationSlider',
    'durationNum',
    'cameraMotionSelect',
    'camPresetSelect',
    'chkCamClampOverscan',
    'camDelaySlider',
    'camDelayNum',
    'camHoldStartSlider',
    'camHoldStartNum',
    'camHoldEndSlider',
    'camHoldEndNum',
    'camEasingSelect',
    'camLoopSelect',
    'camDurationSlider',
    'camDurationNum',
    'camStartRollSlider',
    'camStartRollNum',
    'camEndRollSlider',
    'camEndRollNum',
    'camShakeIntensitySlider',
    'camShakeIntensityNum',
    'camShakeFreqSlider',
    'camShakeFreqNum',
    'camShakeEnvelopeSelect',
    'camTrackTargetSelect',
    'camStopsJsonInput',
    'staticZoomSlider',
    'staticZoomNum',
    'staticXSlider',
    'staticXNum',
    'staticYSlider',
    'staticYNum',
    'startXZoomSlider',
    'startXZoomNum',
    'startXSlider',
    'startXNum',
    'startYSlider',
    'startYNum',
    'endXZoomSlider',
    'endXZoomNum',
    'endXSlider',
    'endXNum',
    'endYSlider',
    'endYNum',
    'handZoomSlider',
    'handZoomNum',
    'handXSlider',
    'handXNum',
    'handYSlider',
    'handYNum',
    'driftSwaySlider',
    'driftSwayNum',
    'driftBreatheSlider',
    'driftBreatheNum',
    'perspModeSelect',
    'perspZoomSlider',
    'perspZoomNum',
    'perspXSlider',
    'perspXNum',
    'perspYSlider',
    'perspYNum',
    'perspTiltXSlider',
    'perspTiltXNum',
    'perspTiltYSlider',
    'perspTiltYNum',
    'perspEndTiltXSlider',
    'perspEndTiltXNum',
    'perspEndTiltYSlider',
    'perspEndTiltYNum',
    'effectSelect',
    'optModeSelect',
    'optLoopSelect',
    'optDelaySlider',
    'optDelayNum',
    'focusDurSlider',
    'focusDurNum',
    'optHoldStartSlider',
    'optHoldStartNum',
    'optHoldEndSlider',
    'optHoldEndNum',
    'optEasingSelect',
    'optStopsJsonInput',
    'optCoordSyncSelect',
    'optCoordFocalSpaceSelect',
    'optCoordTargetSelect',
    'chkOptVelocityLink',
    'optVelocityGainSlider',
    'optVelocityGainNum',
    'chkOptAutoDirection',
    'focusRegionModeSelect',
    'startBlurSlider',
    'startBlurNum',
    'endBlurSlider',
    'endBlurNum',
    'focusPosXSlider',
    'focusPosXNum',
    'focusPosYSlider',
    'focusPosYNum',
    'focusRadiusSlider',
    'focusRadiusNum',
    'focusFeatherSlider',
    'focusFeatherNum',
    'focusAngleSlider',
    'focusAngleNum',
    'focusEndPosXSlider',
    'focusEndPosXNum',
    'focusEndPosYSlider',
    'focusEndPosYNum',
    'focusEndRadiusSlider',
    'focusEndRadiusNum',
    'focusEndFeatherSlider',
    'focusEndFeatherNum',
    'focusEndAngleSlider',
    'focusEndAngleNum',
    'tsShapeSelect',
    'tsPosXSlider',
    'tsPosXNum',
    'tsPosSlider',
    'tsPosNum',
    'tsAngleSlider',
    'tsAngleNum',
    'tsWidthSlider',
    'tsWidthNum',
    'tsFeatherSlider',
    'tsFeatherNum',
    'tsBlurSlider',
    'tsBlurNum',
    'tsEndPosXSlider',
    'tsEndPosXNum',
    'tsEndPosSlider',
    'tsEndPosNum',
    'tsEndAngleSlider',
    'tsEndAngleNum',
    'tsEndWidthSlider',
    'tsEndWidthNum',
    'tsEndFeatherSlider',
    'tsEndFeatherNum',
    'tsEndBlurSlider',
    'tsEndBlurNum',
    'mbEnvelopeSelect',
    'mbRampRatioSlider',
    'mbRampRatioNum',
    'mbIntSlider',
    'mbIntNum',
    'mbAngSlider',
    'mbAngNum',
    'mbEndIntSlider',
    'mbEndIntNum',
    'mbEndAngSlider',
    'mbEndAngNum',
    'vigIntensitySlider',
    'vigIntensityNum',
    'vigRadiusSlider',
    'vigRadiusNum',
    'vigSoftnessSlider',
    'vigSoftnessNum',
    'vigRoundnessSlider',
    'vigRoundnessNum',
    'vigXSlider',
    'vigXNum',
    'vigYSlider',
    'vigYNum',
    'vigColorPicker',
    'vigEndIntensitySlider',
    'vigEndIntensityNum',
    'vigEndRadiusSlider',
    'vigEndRadiusNum',
    'vigEndSoftnessSlider',
    'vigEndSoftnessNum',
    'vigEndRoundnessSlider',
    'vigEndRoundnessNum',
    'vigEndXSlider',
    'vigEndXNum',
    'vigEndYSlider',
    'vigEndYNum',
    'vigEndColorPicker',
    'cgBrightnessSlider',
    'cgBrightnessNum',
    'cgContrastSlider',
    'cgContrastNum',
    'cgSaturationSlider',
    'cgSaturationNum',
    'cgTintTempSlider',
    'cgTintTempNum',
    'cgEndBrightnessSlider',
    'cgEndBrightnessNum',
    'cgEndContrastSlider',
    'cgEndContrastNum',
    'cgEndSaturationSlider',
    'cgEndSaturationNum',
    'cgEndTintTempSlider',
    'cgEndTintTempNum',
    'caEnvelopeSelect',
    'caRampRatioSlider',
    'caRampRatioNum',
    'caOffsetSlider',
    'caOffsetNum',
    'caAngleSlider',
    'caAngleNum',
    'caEndOffsetSlider',
    'caEndOffsetNum',
    'caEndAngleSlider',
    'caEndAngleNum',
    'bloomThresholdSlider',
    'bloomThresholdNum',
    'bloomIntensitySlider',
    'bloomIntensityNum',
    'bloomRadiusSlider',
    'bloomRadiusNum',
    'bloomEndThresholdSlider',
    'bloomEndThresholdNum',
    'bloomEndIntensitySlider',
    'bloomEndIntensityNum',
    'bloomEndRadiusSlider',
    'bloomEndRadiusNum',
    'chkModuleFrame',
    'frameStyleSelect',
    'frameDepthSlider',
    'frameDepthNum',
    'chkFrameLighting',
    'frameLightDirSelect',
    'frameLightIntSlider',
    'frameLightIntNum',
    'frameShadowSlider',
    'frameShadowNum',
    'chkFrameFillet'
  ];

  const PAPER_SPECS = {
    '1123x794':  { name: 'A4 Landscape',        dpi300: '3508 × 2480 px' },
    '794x1123':  { name: 'A4 Portrait',         dpi300: '2480 × 3508 px' },
    '1587x1123': { name: 'A3 Landscape',        dpi300: '4960 × 3508 px' },
    '1123x1587': { name: 'A3 Portrait',         dpi300: '3508 × 4960 px' },
    '794x559':   { name: 'A5 Landscape',        dpi300: '2480 × 1748 px' },
    '559x794':   { name: 'A5 Portrait',         dpi300: '1748 × 2480 px' },
    '1056x816':  { name: 'US Letter Landscape', dpi300: '3300 × 2550 px' },
    '816x1056':  { name: 'US Letter Portrait',  dpi300: '2550 × 3300 px' },
    '1344x816':  { name: 'US Legal Landscape',  dpi300: '4200 × 2550 px' },
    '816x1344':  { name: 'US Legal Portrait',   dpi300: '2550 × 4200 px' },
    '1632x1056': { name: 'Tabloid Landscape',   dpi300: '5100 × 3300 px' },
    '1056x1632': { name: 'Tabloid Portrait',    dpi300: '3300 × 5100 px' }
  };

  window.SceneState = {
    trackedControlIds: TRACKED_CONTROL_IDS.slice(),
    paperSpecs: PAPER_SPECS,
    loadedPhoto: null,
    currentImage: null,
    currentRenderState: null,
    controls: {},

    getLoadedPhoto() {
      return this.loadedPhoto;
    },

    hydrateLoadedPhoto(photoObj) {
      this.loadedPhoto = photoObj || null;
      return this.loadedPhoto;
    },

    setLoadedPhoto(photoObj, options = {}) {
      if (options && (options.hydrateOnly || options.skipBridge)) {
        return this.hydrateLoadedPhoto(photoObj);
      }
      this.loadedPhoto = photoObj || null;
      if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.setBackground === 'function') {
        const p = this.loadedPhoto;
        window.EngineBridge.setBackground(p ? {
          filename: p.filename || '',
          mime: p.mime || '',
          src: p.src || p.dataUrl || '',
          b64: p.b64 || '',
          naturalWidth: p.naturalWidth || 0,
          naturalHeight: p.naturalHeight || 0,
          sourceWidth: p.sourceWidth || p.naturalWidth || 0,
          sourceHeight: p.sourceHeight || p.naturalHeight || 0,
          crop: p.crop || null,
          cropVersions: p.cropVersions || null,
          activeCropVersionId: p.activeCropVersionId || 'original'
        } : null);
      }
      return this.loadedPhoto;
    },

    setControl(id, value) {
      if (!id) return;
      this.controls[id] = value;
    },

    setControls(controlsMap) {
      if (!controlsMap || typeof controlsMap !== 'object') return;
      Object.keys(controlsMap).forEach((id) => {
        this.controls[id] = controlsMap[id];
      });
    },

    getControl(id, fallback) {
      if (Object.prototype.hasOwnProperty.call(this.controls, id) && this.controls[id] !== undefined) {
        return this.controls[id];
      }
      return fallback;
    },

    getNumControl(id, fallback) {
      const raw = this.getControl(id, undefined);
      if (raw === undefined || raw === null || raw === '') return fallback;
      const num = parseFloat(raw);
      return isNaN(num) ? fallback : num;
    },

    getBoolControl(id, fallback) {
      const raw = this.getControl(id, undefined);
      if (raw === undefined || raw === null) return !!fallback;
      if (typeof raw === 'boolean') return raw;
      if (raw === 'true') return true;
      if (raw === 'false') return false;
      return !!raw;
    },

    getControlsSnapshot(controlIds) {
      const ids = Array.isArray(controlIds) && controlIds.length > 0 ? controlIds : this.trackedControlIds;
      const out = {};
      ids.forEach((id) => {
        if (Object.prototype.hasOwnProperty.call(this.controls, id)) {
          out[id] = this.controls[id];
        }
      });
      return out;
    },

    getSnapConfig() {
      const cw = (this.currentImage && this.currentImage.width) || this.getNumControl('canvasWidthInput', 1280) || 1280;
      const ch = (this.currentImage && this.currentImage.height) || this.getNumControl('canvasHeightInput', 720) || 720;
      return {
        enabled: this.getBoolControl('chkSnapToGrid', false),
        gridSizePx: this.getNumControl('snapGridSizeNum', 20) || 20,
        canvasWidth: cw,
        canvasHeight: ch
      };
    },

    buildCurrentCanvasState() {
      let pattern = this.getControl('canvasPatternSelect', 'blueprint') || 'blueprint';
      if (pattern === 'photo' && !this.loadedPhoto) {
        pattern = 'blueprint';
        this.controls.canvasPatternSelect = 'blueprint';
      }

      const fitMode = this.getControl('photoFitSelect', 'match') || 'match';

      if (pattern === 'photo' && this.loadedPhoto) {
        const crop = this.loadedPhoto.crop;
        const hasCrop = crop && crop.enabled !== false && (
          (crop.sourceWidth || crop.width) > 0 &&
          (crop.sourceHeight || crop.height) > 0
        );
        const intrinsicW = hasCrop ? (crop.sourceWidth || crop.width) : (this.loadedPhoto.naturalWidth || 1280);
        const intrinsicH = hasCrop ? (crop.sourceHeight || crop.height) : (this.loadedPhoto.naturalHeight || 720);

        if (fitMode === 'match') {
          this.controls.canvasWidthInput = String(Math.round(intrinsicW));
          this.controls.canvasHeightInput = String(Math.round(intrinsicH));
        }
        const w = Math.max(20, parseInt(this.getControl('canvasWidthInput', intrinsicW), 10) || intrinsicW);
        const h = Math.max(20, parseInt(this.getControl('canvasHeightInput', intrinsicH), 10) || intrinsicH);

        this.currentImage = {
          filename: this.loadedPhoto.filename || 'photo_export',
          isBlankCanvas: false,
          pattern: 'photo',
          photoFit: fitMode,
          cropZoom: this.getNumControl('photoCropZoomSlider', 100),
          cropX: this.getNumControl('photoCropXSlider', 50),
          cropY: this.getNumControl('photoCropYSlider', 50),
          crop: this.loadedPhoto.crop || null,
          cropVersions: this.loadedPhoto.cropVersions || null,
          activeCropVersionId: this.loadedPhoto.activeCropVersionId || null,
          width: w,
          height: h,
          naturalWidth: this.loadedPhoto.naturalWidth,
          naturalHeight: this.loadedPhoto.naturalHeight,
          mime: this.loadedPhoto.mime,
          b64: this.loadedPhoto.b64
        };
        return this.currentImage;
      }

      const w = Math.max(20, parseInt(this.getControl('canvasWidthInput', 1280), 10) || 1280);
      const h = Math.max(20, parseInt(this.getControl('canvasHeightInput', 720), 10) || 720);

      this.currentImage = {
        filename: 'diagram_canvas',
        isBlankCanvas: true,
        pattern: pattern,
        gridColor: this.getControl('canvasGridColorPicker', '#1e293b') || '#1e293b',
        gridSize: this.getNumControl('canvasGridSizeSlider', 40),
        width: w,
        height: h,
        mime: 'image/svg+xml',
        b64: ''
      };
      return this.currentImage;
    },

    buildRenderState() {
      const currentImage = this.buildCurrentCanvasState();
      if (!currentImage) return null;

      const camMode = this.getControl('cameraMotionSelect', 'static') || 'static';
      let sx = 50;
      let sy = 50;
      let sz = 1.0;
      let ex = 60;
      let ey = 40;
      let ez = 1.3;
      let pSway = 1.4;
      let pBreathe = 1.8;
      let pTiltX = 0;
      let pTiltY = 0;
      let pEndTiltX = 0;
      let pEndTiltY = 0;
      let pMode = 'static';

      if (camMode === 'static') {
        sx = ex = this.getNumControl('staticXSlider', 50);
        sy = ey = this.getNumControl('staticYSlider', 50);
        sz = ez = this.getNumControl('staticZoomSlider', 1.0);
      } else if (['ken-burns', 'pan', 'whip-pan', 'push-in', 'pull-back', 'tracking', 'reveal', 'camera-roll', 'camera-shake', 'multi-stop'].includes(camMode)) {
        sx = this.getNumControl('startXSlider', 50);
        sy = this.getNumControl('startYSlider', 50);
        sz = this.getNumControl('startXZoomSlider', 1.0);
        ex = this.getNumControl('endXSlider', 60);
        ey = this.getNumControl('endYSlider', 40);
        ez = this.getNumControl('endXZoomSlider', 1.3);
        if (camMode === 'pan' || camMode === 'whip-pan') {
          ez = sz;
        }
      } else if (camMode === 'handheld-drift') {
        sx = ex = this.getNumControl('handXSlider', 50);
        sy = ey = this.getNumControl('handYSlider', 50);
        sz = ez = this.getNumControl('handZoomSlider', 1.1);
        pSway = this.getNumControl('driftSwaySlider', 1.4);
        pBreathe = this.getNumControl('driftBreatheSlider', 1.8);
      } else if (camMode === 'perspective-tilt') {
        sx = ex = this.getNumControl('perspXSlider', 50);
        sy = ey = this.getNumControl('perspYSlider', 50);
        sz = ez = this.getNumControl('perspZoomSlider', 1.0);
        pTiltX = this.getNumControl('perspTiltXSlider', 25);
        pTiltY = this.getNumControl('perspTiltYSlider', 0);
        pEndTiltX = this.getNumControl('perspEndTiltXSlider', 0);
        pEndTiltY = this.getNumControl('perspEndTiltYSlider', 0);
        pMode = this.getControl('perspModeSelect', 'static') || 'static';
      }

      let parsedCamStops = [];
      try {
        const rawCamStops = this.getControl('camStopsJsonInput', '[]');
        if (Array.isArray(rawCamStops)) {
          parsedCamStops = rawCamStops;
        } else if (typeof rawCamStops === 'string' && rawCamStops.trim().startsWith('[')) {
          parsedCamStops = JSON.parse(rawCamStops);
        }
      } catch (_) {
        parsedCamStops = [];
      }

      const rawTrackTarget = String(this.getControl('camTrackTargetSelect', 'coords') || 'coords').trim();
      let trackTargetType = 'coords';
      let trackTargetId = '';
      if (rawTrackTarget && rawTrackTarget !== 'coords' && rawTrackTarget.includes(':')) {
        const parts = rawTrackTarget.split(':');
        trackTargetType = parts[0];
        trackTargetId = parts.slice(1).join(':');
      }

      const rawOptTarget = String(this.getControl('optCoordTargetSelect', 'active-camera-stop') || 'active-camera-stop').trim();
      let optTrackTargetType = 'active-camera-stop';
      let optTrackTargetId = '';
      if (rawOptTarget && rawOptTarget !== 'active-camera-stop' && rawOptTarget !== 'none' && rawOptTarget.includes(':')) {
        const parts = rawOptTarget.split(':');
        optTrackTargetType = parts[0];
        optTrackTargetId = parts.slice(1).join(':');
      }

      const state = {
        image: currentImage,
        duration: this.getNumControl('durationSlider', 7),
        loop: this.getControl('loopSelect', 'once') || 'once',
        camera: {
          bgColor: this.getControl('canvasBgColorPicker', '#0d1117') || '#0d1117',
          bgTransparent: this.getBoolControl('canvasBgTransparent', false),
          motion: camMode,
          mode: pMode,
          startDelay: this.getNumControl('camDelaySlider', 0),
          camDuration: this.getNumControl('camDurationSlider', 7),
          holdStart: this.getNumControl('camHoldStartSlider', 0),
          holdEnd: this.getNumControl('camHoldEndSlider', 0),
          camLoop: this.getControl('camLoopSelect', 'once') || 'once',
          easing: this.getControl('camEasingSelect', 'ease-in-out') || 'ease-in-out',
          clampToCanvas: this.getBoolControl('chkCamClampOverscan', true),
          startX: sx,
          startY: sy,
          startZoom: sz,
          endX: ex,
          endY: ey,
          endZoom: ez,
          startRoll: this.getNumControl('camStartRollSlider', 0),
          endRoll: this.getNumControl('camEndRollSlider', 0),
          sway: pSway,
          breathe: pBreathe,
          tiltX: pTiltX,
          tiltY: pTiltY,
          endTiltX: pEndTiltX,
          endTiltY: pEndTiltY,
          shakeIntensity: this.getNumControl('camShakeIntensitySlider', 0),
          shakeFreq: this.getNumControl('camShakeFreqSlider', 8),
          shakeEnvelope: this.getControl('camShakeEnvelopeSelect', 'continuous') || 'continuous',
          trackTargetType: trackTargetType,
          trackTargetId: trackTargetId,
          stops: Array.isArray(parsedCamStops) ? parsedCamStops : []
        },
        optical: (() => {
          const effType = this.getControl('effectSelect', 'none') || 'none';
          const defaultMode = effType === 'focus-pull' ? 'animated' : 'static';
          const rawOptMode = this.getControl('optModeSelect', defaultMode) || defaultMode;
          const effMode = (effType === 'focus-pull' && !Object.prototype.hasOwnProperty.call(this.controls, '_optModeExplicit'))
            ? 'animated'
            : rawOptMode;
          let parsedStops = [];
          try {
            const rawStops = this.getControl('optStopsJsonInput', '[]');
            if (Array.isArray(rawStops)) {
              parsedStops = rawStops;
            } else if (typeof rawStops === 'string' && rawStops.trim().startsWith('[')) {
              parsedStops = JSON.parse(rawStops);
            }
          } catch (_) {
            parsedStops = [];
          }
          return {
            type: effType,
            mode: effMode,
            startDelay: this.getNumControl('optDelaySlider', 0),
            focusDur: this.getNumControl('focusDurSlider', 4),
            holdStart: this.getNumControl('optHoldStartSlider', 0),
            holdEnd: this.getNumControl('optHoldEndSlider', 0),
            optLoop: this.getControl('optLoopSelect', 'inherit-camera') || 'inherit-camera',
            easing: this.getControl('optEasingSelect', 'ease-in-out') || 'ease-in-out',
            stops: Array.isArray(parsedStops) ? parsedStops : [],
            coord: {
              syncTiming: this.getControl('optCoordSyncSelect', 'none') || 'none',
              focalSpace: this.getControl('optCoordFocalSpaceSelect', 'viewport') || 'viewport',
              trackTargetType: optTrackTargetType,
              trackTargetId: optTrackTargetId,
              velocityLink: this.getBoolControl('chkOptVelocityLink', false),
              velocityGain: this.getNumControl('optVelocityGainSlider', 1.0),
              autoDirection: this.getBoolControl('chkOptAutoDirection', true)
            },
            focusRegionMode: this.getControl('focusRegionModeSelect', 'full-scene') || 'full-scene',
            startBlur: this.getNumControl('startBlurSlider', 18),
            endBlur: this.getNumControl('endBlurSlider', 0),
            focusPosX: this.getNumControl('focusPosXSlider', 30),
            focusPosY: this.getNumControl('focusPosYSlider', 35),
            focusRadius: this.getNumControl('focusRadiusSlider', 25),
            focusFeather: this.getNumControl('focusFeatherSlider', 18),
            focusAngle: this.getNumControl('focusAngleSlider', -20),
            focusEndPosX: this.getNumControl('focusEndPosXSlider', 70),
            focusEndPosY: this.getNumControl('focusEndPosYSlider', 65),
            focusEndRadius: this.getNumControl('focusEndRadiusSlider', 45),
            focusEndFeather: this.getNumControl('focusEndFeatherSlider', 22),
            focusEndAngle: this.getNumControl('focusEndAngleSlider', 20),
            tsShape: this.getControl('tsShapeSelect', 'horizontal') || 'horizontal',
            tsPosX: this.getNumControl('tsPosXSlider', 50),
            tsPos: this.getNumControl('tsPosSlider', 28),
            tsAngle: this.getNumControl('tsAngleSlider', -18),
            tsWidth: this.getNumControl('tsWidthSlider', 22),
            tsFeather: this.getNumControl('tsFeatherSlider', 15),
            tsBlur: this.getNumControl('tsBlurSlider', 16),
            tsEndPosX: this.getNumControl('tsEndPosXSlider', 50),
            tsEndPos: this.getNumControl('tsEndPosSlider', 72),
            tsEndAngle: this.getNumControl('tsEndAngleSlider', 18),
            tsEndWidth: this.getNumControl('tsEndWidthSlider', 28),
            tsEndFeather: this.getNumControl('tsEndFeatherSlider', 18),
            tsEndBlur: this.getNumControl('tsEndBlurSlider', 8),
            mbEnvelope: this.getControl('mbEnvelopeSelect', 'start-to-end') || 'start-to-end',
            mbRampRatio: this.getNumControl('mbRampRatioSlider', 0.35),
            mbInt: this.getNumControl('mbIntSlider', 22),
            mbAng: this.getNumControl('mbAngSlider', 0),
            mbEndInt: this.getNumControl('mbEndIntSlider', 0),
            mbEndAng: this.getNumControl('mbEndAngSlider', 90),
            vigIntensity: this.getNumControl('vigIntensitySlider', 0.75),
            vigRadius: this.getNumControl('vigRadiusSlider', 55),
            vigSoftness: this.getNumControl('vigSoftnessSlider', 38),
            vigRoundness: this.getNumControl('vigRoundnessSlider', 1.0),
            vigX: this.getNumControl('vigXSlider', 50),
            vigY: this.getNumControl('vigYSlider', 50),
            vigColor: this.getControl('vigColorPicker', '#000000') || '#000000',
            vigEndIntensity: this.getNumControl('vigEndIntensitySlider', 0.25),
            vigEndRadius: this.getNumControl('vigEndRadiusSlider', 82),
            vigEndSoftness: this.getNumControl('vigEndSoftnessSlider', 45),
            vigEndRoundness: this.getNumControl('vigEndRoundnessSlider', 1.0),
            vigEndX: this.getNumControl('vigEndXSlider', 50),
            vigEndY: this.getNumControl('vigEndYSlider', 50),
            vigEndColor: this.getControl('vigEndColorPicker', '#000000') || '#000000',
            cgBrightness: this.getNumControl('cgBrightnessSlider', 1.12),
            cgContrast: this.getNumControl('cgContrastSlider', 1.18),
            cgSaturation: this.getNumControl('cgSaturationSlider', 1.35),
            cgTintTemp: this.getNumControl('cgTintTempSlider', 45),
            cgEndBrightness: this.getNumControl('cgEndBrightnessSlider', 0.92),
            cgEndContrast: this.getNumControl('cgEndContrastSlider', 1.08),
            cgEndSaturation: this.getNumControl('cgEndSaturationSlider', 0.65),
            cgEndTintTemp: this.getNumControl('cgEndTintTempSlider', -55),
            caEnvelope: this.getControl('caEnvelopeSelect', 'start-to-end') || 'start-to-end',
            caRampRatio: this.getNumControl('caRampRatioSlider', 0.35),
            caOffset: this.getNumControl('caOffsetSlider', 14),
            caAngle: this.getNumControl('caAngleSlider', -35),
            caEndOffset: this.getNumControl('caEndOffsetSlider', 2),
            caEndAngle: this.getNumControl('caEndAngleSlider', 145),
            bloomThreshold: this.getNumControl('bloomThresholdSlider', 0.72),
            bloomIntensity: this.getNumControl('bloomIntensitySlider', 0.35),
            bloomRadius: this.getNumControl('bloomRadiusSlider', 6),
            bloomEndThreshold: this.getNumControl('bloomEndThresholdSlider', 0.48),
            bloomEndIntensity: this.getNumControl('bloomEndIntensitySlider', 1.45),
            bloomEndRadius: this.getNumControl('bloomEndRadiusSlider', 20)
          };
        })(),
        overlays: {
          frame: this.getBoolControl('chkModuleFrame', false),
          frameStyle: this.getControl('frameStyleSelect', 'walnut') || 'walnut',
          frameDepth: this.getNumControl('frameDepthSlider', 44),
          frameLighting: this.getBoolControl('chkFrameLighting', true),
          frameLightDir: this.getControl('frameLightDirSelect', 'tl') || 'tl',
          frameLightInt: this.getNumControl('frameLightIntSlider', 70),
          frameShadow: this.getNumControl('frameShadowSlider', 0.55),
          frameFillet: this.getBoolControl('chkFrameFillet', true)
        }
      };

      this.currentRenderState = state;
      window.currentRenderState = state;
      return state;
    },

    buildFullSVG(state, overrides = {}) {
      if (!state) {
        state = this.currentRenderState || window.currentRenderState || this.buildCurrentRenderState();
      }
      if (!state || !window.Effects) return '';
      const omitEmbeddedBurstScript = Boolean(overrides && overrides.omitEmbeddedBurstScript);
      const includeFlows = overrides.includeFlows !== false;
      const includeGlows = overrides.includeGlows !== false;
      const includeRipples = overrides.includeRipples !== false;
      const includeImages = overrides.includeImages !== false;
      const includeNodes = overrides.includeNodes !== false;

      // If LayerManager has authoritative unified layers (or active groups exist), render in strict layer order with <g class="scene-group"> containers
      const activeGroups = (window.EngineBridge && typeof window.EngineBridge.isReady === 'function' && window.EngineBridge.isReady() && typeof window.EngineBridge.listGroups === 'function')
        ? (window.EngineBridge.listGroups() || [])
        : ((window.ObjectGroups && Array.isArray(window.ObjectGroups.list)) ? window.ObjectGroups.list : []);
      const widgetParams = (window.EngineBridge && typeof window.EngineBridge.getWidgetParameters === 'function')
        ? (window.EngineBridge.getWidgetParameters() || [])
        : [];
      const widgetBoundTargets = new Set();
      widgetParams.forEach((p) => {
        if (!p) return;
        const t = String(p.target || p.Target || '').trim();
        if (t) widgetBoundTargets.add(t);
        const tList = Array.isArray(p.targets) ? p.targets : (Array.isArray(p.Targets) ? p.Targets : []);
        tList.forEach((tb) => {
          if (!tb) return;
          const mt = String(tb.target || tb.Target || '').trim();
          if (mt) widgetBoundTargets.add(mt);
          const mType = String(tb.memberType || tb.MemberType || '').trim();
          const mId = String(tb.memberId || tb.MemberID || '').trim();
          if (mType && mId) {
            widgetBoundTargets.add(`${mType}-${mId}`);
            widgetBoundTargets.add(`${mType}:${mId}`);
          }
        });
      });

      const hasAnyPinnedObject = Boolean(
        activeGroups.some((g) => Boolean(g && g.pinToViewport)) ||
        (window.DiagramNodes && Array.isArray(window.DiagramNodes.list) && window.DiagramNodes.list.some((n) => Boolean(n && n.pinToViewport))) ||
        (window.LiteEffects && Array.isArray(window.LiteEffects.list) && window.LiteEffects.list.some((l) => Boolean(l && l.pinToViewport))) ||
        (window.ImageObjects && Array.isArray(window.ImageObjects.list) && window.ImageObjects.list.some((i) => Boolean(i && i.pinToViewport)))
      );

      if ((window.LayerManager && typeof window.LayerManager.getLayers === 'function') || activeGroups.length > 0 || widgetBoundTargets.size > 0 || hasAnyPinnedObject) {
        const layers = (window.LayerManager && typeof window.LayerManager.getLayers === 'function')
          ? (window.LayerManager.getLayers() || [])
          : [];
        if ((Array.isArray(layers) && layers.length > 0) || activeGroups.length > 0 || widgetBoundTargets.size > 0 || hasAnyPinnedObject) {
          const canvasW = (state && state.image && state.image.width) || 1280;
          const canvasH = (state && state.image && state.image.height) || 720;

          let defs = '';
          if (includeNodes && window.DiagramNodes && typeof window.DiagramNodes.getNodeDefs === 'function') {
            defs += window.DiagramNodes.getNodeDefs() + '\n';
          }
          if (includeFlows && window.DataFlows && typeof window.DataFlows.getFlowDefs === 'function') {
            defs += window.DataFlows.getFlowDefs() + '\n';
          }
          if (includeGlows && window.Glows && typeof window.Glows.getGlowDefs === 'function') {
            defs += window.Glows.getGlowDefs() + '\n';
          }
          if (includeRipples && window.Ripples && typeof window.Ripples.getRippleDefs === 'function') {
            defs += window.Ripples.getRippleDefs(state) + '\n';
          }
          if (window.LiteEffects && typeof window.LiteEffects.getLiteDefs === 'function') {
            defs += window.LiteEffects.getLiteDefs() + '\n';
          }

          let worldElements = '';
          let hudElements = '';
          const rendered = new Set();
          let openWorldGroupStack = [];
          let openHudGroupStack = [];

          const escAttr = (val) => String(val === undefined || val === null ? '' : val)
            .replace(/&/g, '&amp;')
            .replace(/"/g, '&quot;')
            .replace(/</g, '&lt;')
            .replace(/>/g, '&gt;');

          const resolveMemberGroup = (type, id) => {
            if (window.AppCoordinator && typeof window.AppCoordinator.findGroupByMember === 'function') {
              const g = window.AppCoordinator.findGroupByMember(type, id);
              if (g && g.id) return g;
            }
            if (window.EngineBridge && typeof window.EngineBridge.findGroupByMember === 'function') {
              const g = window.EngineBridge.findGroupByMember(type, id);
              if (g && g.id) return g;
            }
            if (window.ObjectGroups && typeof window.ObjectGroups.findGroupByMember === 'function') {
              const g = window.ObjectGroups.findGroupByMember(type, id);
              if (g && g.id) return g;
            }
            return null;
          };

          const shouldEmitHiddenTarget = (type, id) => {
            if (overrides && overrides.includeHiddenWidgetTargets) return true;
            const grp = resolveMemberGroup(type, id);
            if (grp && grp.id) return true;
            const strId = String(id);
            const canonical = strId.startsWith(`${type}-`) ? strId : `${type}-${strId}`;
            return widgetBoundTargets.has(canonical) || widgetBoundTargets.has(strId) || widgetBoundTargets.has(`${type}:${strId}`);
          };

          const markMarkupHidden = (markup) => {
            if (!markup || typeof markup !== 'string') return markup;
            if (/\bvisibility="hidden"/.test(markup)) return markup;
            return markup.replace(/^(\s*<[a-zA-Z0-9:-]+)(\s|>)/, (match, tagStart, sep) => {
              return `${tagStart} visibility="hidden" data-widget-hidden="true" style="visibility:hidden;"${sep}`;
            });
          };

          const groupById = new Map();
          activeGroups.forEach((g) => {
            if (g && g.id) groupById.set(String(g.id), g);
          });

          const buildGroupOpenTag = (g) => {
            const gidAttr = escAttr(String(g.id));
            const gNameAttr = escAttr(g.name || g.id);
            let grpHiddenAttr = '';
            if (g.visible === false || (window.LayerManager && typeof window.LayerManager.getEffective === 'function' && window.LayerManager.getEffective('group', String(g.id))?.visible === false)) {
              grpHiddenAttr = ' visibility="hidden" style="visibility:hidden;"';
            }
            const compAttr = g.componentId ? ` data-component-id="${escAttr(g.componentId)}"` : '';
            const instAttr = g.instanceId ? ` data-component-instance="${escAttr(g.instanceId)}"` : '';
            const pinAttr = g.pinToViewport ? ' data-pin-to-viewport="true"' : '';
            return `<g id="${gidAttr}" class="scene-group" data-group-id="${gidAttr}" data-semantic-target="${gidAttr}" data-semantic-name="${gNameAttr}"${compAttr}${instAttr}${pinAttr}${grpHiddenAttr}>\n`;
          };

          const resolveGroupChain = (grp) => {
            if (!grp || !grp.id) return [];
            const chain = [];
            const seen = new Set();
            let cur = grp;
            while (cur && cur.id && !seen.has(String(cur.id))) {
              seen.add(String(cur.id));
              chain.unshift(cur);
              const pid = cur.parentGroupId ? String(cur.parentGroupId) : '';
              cur = pid ? groupById.get(pid) : null;
            }
            return chain;
          };

          const isObjectPinnedToViewport = (type, id, obj, targetChain) => {
            if (Array.isArray(targetChain) && targetChain.length > 0) {
              if (targetChain.some((g) => Boolean(g && g.pinToViewport))) {
                return true;
              }
              return false;
            }
            return Boolean(obj && obj.pinToViewport);
          };

          const appendObjectMarkup = (type, id, markup, isHiddenObj = false, obj = null) => {
            if (!markup) return;
            const finalMarkup = isHiddenObj ? markMarkupHidden(markup) : markup;
            const grp = resolveMemberGroup(type, id);
            const targetChain = resolveGroupChain(grp);
            const targetIds = targetChain.map((g) => String(g.id));
            const isPinned = isObjectPinnedToViewport(type, id, obj, targetChain);

            if (isPinned) {
              let common = 0;
              while (common < openHudGroupStack.length && common < targetIds.length && openHudGroupStack[common] === targetIds[common]) {
                common++;
              }
              while (openHudGroupStack.length > common) {
                hudElements += '</g>\n';
                openHudGroupStack.pop();
              }
              for (let i = common; i < targetChain.length; i++) {
                hudElements += buildGroupOpenTag(targetChain[i]);
                openHudGroupStack.push(String(targetChain[i].id));
              }
              hudElements += finalMarkup + '\n';
            } else {
              let common = 0;
              while (common < openWorldGroupStack.length && common < targetIds.length && openWorldGroupStack[common] === targetIds[common]) {
                common++;
              }
              while (openWorldGroupStack.length > common) {
                worldElements += '</g>\n';
                openWorldGroupStack.pop();
              }
              for (let i = common; i < targetChain.length; i++) {
                worldElements += buildGroupOpenTag(targetChain[i]);
                openWorldGroupStack.push(String(targetChain[i].id));
              }
              worldElements += finalMarkup + '\n';
            }
          };

          layers.forEach((l) => {
            if (!l || !l.type || l.id == null) return;
            const key = `${l.type}:${l.id}`;
            rendered.add(key);

            let isHidden = false;
            if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
              const eff = window.LayerManager.getEffective(l.type, l.id);
              if (eff && !eff.visible) {
                if (!shouldEmitHiddenTarget(l.type, l.id)) return;
                isHidden = true;
              }
            }
            if (l.type === 'lite' && window.LiteEffects) {
              const leCheck = window.LiteEffects.getLiteEffect(l.id);
              if (leCheck && leCheck.visible === false) {
                if (!shouldEmitHiddenTarget('lite', l.id)) return;
                isHidden = true;
              }
            }

            if (l.type === 'node' && includeNodes && window.DiagramNodes) {
              const n = window.DiagramNodes.getNode(l.id);
              if (n) appendObjectMarkup('node', l.id, window.DiagramNodes.renderNodeElement(n, canvasW, canvasH), isHidden, n);
            } else if (l.type === 'flow' && includeFlows && window.DataFlows) {
              const f = window.DataFlows.getFlow(l.id);
              if (f) appendObjectMarkup('flow', l.id, window.DataFlows.renderFlowElement(f, canvasW, canvasH), isHidden, f);
            } else if (l.type === 'glow' && includeGlows && window.Glows) {
              const g = window.Glows.getGlow(l.id);
              if (g) appendObjectMarkup('glow', l.id, window.Glows.renderGlowElement(g, canvasW, canvasH), isHidden, g);
            } else if (l.type === 'ripple' && includeRipples && window.Ripples) {
              const r = window.Ripples.getRipple(l.id);
              if (r) appendObjectMarkup('ripple', l.id, window.Ripples.renderRippleElement(r, state), isHidden, r);
            } else if (l.type === 'lite' && window.LiteEffects) {
              const le = window.LiteEffects.getLiteEffect(l.id);
              if (le) appendObjectMarkup('lite', l.id, window.LiteEffects.renderLiteElement(le, { includeHidden: isHidden }), isHidden, le);
            } else if (l.type === 'image' && includeImages) {
              const img = (window.ImageObjects && typeof window.ImageObjects.getImage === 'function')
                ? window.ImageObjects.getImage(l.id)
                : (window.ImageManager && typeof window.ImageManager.getImage === 'function')
                  ? window.ImageManager.getImage(l.id)
                  : null;
              if (img) {
                const renderer = (window.ImageObjects && typeof window.ImageObjects.renderImageElement === 'function')
                  ? window.ImageObjects.renderImageElement.bind(window.ImageObjects)
                  : (window.ImageManager && typeof window.ImageManager.renderImageElement === 'function')
                    ? window.ImageManager.renderImageElement.bind(window.ImageManager)
                    : null;
                if (renderer) appendObjectMarkup('image', l.id, renderer(img, canvasW, canvasH), isHidden, img);
              }
            }
          });

          // Render any unlayered objects if present
          if (includeRipples && window.Ripples && Array.isArray(window.Ripples.list)) {
            window.Ripples.list.forEach((r) => {
              if (!rendered.has(`ripple:${r.id}`)) {
                let isHidden = false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('ripple', r.id);
                  if (eff && !eff.visible) {
                    if (!shouldEmitHiddenTarget('ripple', r.id)) return;
                    isHidden = true;
                  }
                }
                appendObjectMarkup('ripple', r.id, window.Ripples.renderRippleElement(r, state), isHidden, r);
              }
            });
          }
          if (includeGlows && window.Glows && Array.isArray(window.Glows.list)) {
            window.Glows.list.forEach((g) => {
              if (!rendered.has(`glow:${g.id}`)) {
                let isHidden = false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('glow', g.id);
                  if (eff && !eff.visible) {
                    if (!shouldEmitHiddenTarget('glow', g.id)) return;
                    isHidden = true;
                  }
                }
                appendObjectMarkup('glow', g.id, window.Glows.renderGlowElement(g, canvasW, canvasH), isHidden, g);
              }
            });
          }
          if (includeFlows && window.DataFlows && Array.isArray(window.DataFlows.list)) {
            window.DataFlows.list.forEach((f) => {
              if (!rendered.has(`flow:${f.id}`)) {
                let isHidden = false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('flow', f.id);
                  if (eff && !eff.visible) {
                    if (!shouldEmitHiddenTarget('flow', f.id)) return;
                    isHidden = true;
                  }
                }
                appendObjectMarkup('flow', f.id, window.DataFlows.renderFlowElement(f, canvasW, canvasH), isHidden, f);
              }
            });
          }
          if (includeImages && window.ImageObjects && Array.isArray(window.ImageObjects.list)) {
            window.ImageObjects.list.forEach((img) => {
              if (!rendered.has(`image:${img.id}`)) {
                let isHidden = false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('image', img.id);
                  if (eff && !eff.visible) {
                    if (!shouldEmitHiddenTarget('image', img.id)) return;
                    isHidden = true;
                  }
                }
                appendObjectMarkup('image', img.id, window.ImageObjects.renderImageElement(img, canvasW, canvasH), isHidden, img);
              }
            });
          }
          if (includeNodes && window.DiagramNodes && Array.isArray(window.DiagramNodes.list)) {
            window.DiagramNodes.list.forEach((n) => {
              if (!rendered.has(`node:${n.id}`)) {
                let isHidden = false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('node', n.id);
                  if (eff && !eff.visible) {
                    if (!shouldEmitHiddenTarget('node', n.id)) return;
                    isHidden = true;
                  }
                }
                appendObjectMarkup('node', n.id, window.DiagramNodes.renderNodeElement(n, canvasW, canvasH), isHidden, n);
              }
            });
          }
          if (window.LiteEffects && Array.isArray(window.LiteEffects.list)) {
            window.LiteEffects.list.forEach((le) => {
              if (!rendered.has(`lite:${le.id}`)) {
                let isHidden = le.visible === false;
                if (window.LayerManager && typeof window.LayerManager.getEffective === 'function') {
                  const eff = window.LayerManager.getEffective('lite', le.id);
                  if (eff && !eff.visible) isHidden = true;
                }
                if (isHidden && !shouldEmitHiddenTarget('lite', le.id)) return;
                appendObjectMarkup('lite', le.id, window.LiteEffects.renderLiteElement(le, { includeHidden: isHidden }), isHidden, le);
              }
            });
          }

          while (openWorldGroupStack.length > 0) {
            worldElements += '</g>\n';
            openWorldGroupStack.pop();
          }
          while (openHudGroupStack.length > 0) {
            hudElements += '</g>\n';
            openHudGroupStack.pop();
          }

          let svgString = window.Effects.build(state);
          const liteBurstScript = (!omitEmbeddedBurstScript && window.LiteEffects && typeof window.LiteEffects.getLiteBurstScript === 'function')
            ? window.LiteEffects.getLiteBurstScript()
            : '';
          const layerMarkup = '\n<defs>\n' + defs + '</defs>\n<g id="scene-layers" class="scene-layers ripples-layer glows-layer flows-layer images-layer nodes-layer">\n' + worldElements + '</g>' + liteBurstScript + '\n';
          svgString = svgString.replace('<!-- INJECT_CAMERA_RIG_ELEMENTS -->', layerMarkup + '<!-- INJECT_CAMERA_RIG_ELEMENTS -->');
          if (hudElements) {
            svgString = svgString.replace('<!-- INJECT_HUD_ELEMENTS -->', '\n' + hudElements + '<!-- INJECT_HUD_ELEMENTS -->');
          }
          return svgString;
        }
      }

      let svgString = window.Effects.build(state);
      svgString = svgString.replace('<!-- INJECT_CAMERA_RIG_ELEMENTS -->', '<g id="scene-layers" class="scene-layers"><!-- INJECT_CAMERA_RIG_ELEMENTS --></g>');
      if (includeRipples && window.Ripples) svgString = window.Ripples.injectIntoSVG(svgString, state);
      if (includeGlows && window.Glows) svgString = window.Glows.injectIntoSVG(svgString, state.image.width, state.image.height);
      if (includeFlows && window.DataFlows) svgString = window.DataFlows.injectIntoSVG(svgString, state);
      if (includeImages && window.ImageObjects) svgString = window.ImageObjects.injectIntoSVG(svgString, state);
      if (includeNodes && window.DiagramNodes) svgString = window.DiagramNodes.injectIntoSVG(svgString, state);
      if (window.LiteEffects) svgString = window.LiteEffects.injectIntoSVG(svgString, { omitEmbeddedBurstScript });
      return svgString;
    },

    commitCanvasStateToGo(canvasPatch = {}) {
      if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.updateCanvas === 'function' && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updateCanvas(canvasPatch);
        return res;
      }
      return null;
    },

    commitCameraStateToGo(cameraPatch = {}) {
      if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.updateCamera === 'function' && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updateCamera(cameraPatch);
        return res;
      }
      return null;
    },

    commitOpticsStateToGo(opticsPatch = {}) {
      if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.updateOptics === 'function' && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updateOptics(opticsPatch);
        return res;
      }
      return null;
    },

    commitFrameStateToGo(framePatch = {}) {
      if (typeof window !== 'undefined' && window.EngineBridge && typeof window.EngineBridge.updateFrame === 'function' && window.EngineBridge.isReady()) {
        const res = window.EngineBridge.updateFrame(framePatch);
        return res;
      }
      return null;
    },

    getDefaultControls() {
      return {
        canvasPatternSelect: 'blueprint',
        canvasPresetSelect: '1280x720',
        canvasWidthInput: 1280,
        canvasHeightInput: 720,
        photoFitSelect: 'match',
        photoCropZoomSlider: 100,
        photoCropZoomNum: 100,
        photoCropXSlider: 50,
        photoCropXNum: 50,
        photoCropYSlider: 50,
        photoCropYNum: 50,
        canvasBgColorPicker: '#0d1117',
        canvasBgTransparent: false,
        canvasGridColorPicker: '#1e293b',
        canvasGridSizeSlider: 40,
        canvasGridSizeNum: 40,
        chkSnapToGrid: false,
        snapGridSizeSlider: 20,
        snapGridSizeNum: 20,
        loopSelect: 'once',
        durationSlider: 7,
        durationNum: 7,
        cameraMotionSelect: 'static',
        camPresetSelect: '',
        camLoopSelect: 'once',
        camDelaySlider: 0,
        camDelayNum: 0,
        camDurationSlider: 7,
        camDurationNum: 7,
        camHoldStartSlider: 0,
        camHoldStartNum: 0,
        camHoldEndSlider: 0,
        camHoldEndNum: 0,
        camEasingSelect: 'ease-in-out',
        chkCamClampOverscan: true,
        staticZoomSlider: 1,
        staticZoomNum: 1,
        staticXSlider: 50,
        staticXNum: 50,
        staticYSlider: 50,
        staticYNum: 50,
        startXZoomSlider: 1,
        startXZoomNum: 1,
        startXSlider: 50,
        startXNum: 50,
        startYSlider: 50,
        startYNum: 50,
        endXZoomSlider: 1.3,
        endXZoomNum: 1.3,
        endXSlider: 60,
        endXNum: 60,
        endYSlider: 40,
        endYNum: 40,
        camStartRollSlider: 0,
        camStartRollNum: 0,
        camEndRollSlider: 0,
        camEndRollNum: 0,
        camShakeIntensitySlider: 0,
        camShakeIntensityNum: 0,
        camShakeFreqSlider: 8,
        camShakeFreqNum: 8,
        camShakeEnvelopeSelect: 'continuous',
        camTrackTargetSelect: 'coords:',
        camStopsJsonInput: '[]',
        handZoomSlider: 1.1,
        handZoomNum: 1.1,
        handXSlider: 50,
        handXNum: 50,
        handYSlider: 50,
        handYNum: 50,
        driftSwaySlider: 1.4,
        driftSwayNum: 1.4,
        driftBreatheSlider: 1.8,
        driftBreatheNum: 1.8,
        perspModeSelect: 'static',
        perspZoomSlider: 1,
        perspZoomNum: 1,
        perspXSlider: 0,
        perspXNum: 0,
        perspYSlider: 0,
        perspYNum: 0,
        perspTiltXSlider: 0,
        perspTiltXNum: 0,
        perspTiltYSlider: 0,
        perspTiltYNum: 0,
        perspEndTiltXSlider: 0,
        perspEndTiltXNum: 0,
        perspEndTiltYSlider: 0,
        perspEndTiltYNum: 0,
        optCoordSyncSelect: 'none',
        optCoordFocalSpaceSelect: 'viewport',
        optCoordTargetSelect: 'camera-target:',
        chkOptVelocityLink: false,
        optVelocityGainSlider: 1.0,
        optVelocityGainNum: 1.0,
        chkOptAutoDirection: true,
        effectSelect: 'none',
        optModeSelect: 'static',
        optLoopSelect: 'inherit-camera',
        optDelaySlider: 0,
        optDelayNum: 0,
        focusDurSlider: 4,
        focusDurNum: 4,
        optHoldStartSlider: 0,
        optHoldStartNum: 0,
        optHoldEndSlider: 0,
        optHoldEndNum: 0,
        optEasingSelect: 'ease-in-out',
        optStopsJsonInput: '[]',
        focusRegionModeSelect: 'full-scene',
        startBlurSlider: 0,
        startBlurNum: 0,
        endBlurSlider: 8,
        endBlurNum: 8,
        focusPosXSlider: 50,
        focusPosXNum: 50,
        focusPosYSlider: 50,
        focusPosYNum: 50,
        focusRadiusSlider: 30,
        focusRadiusNum: 30,
        focusFeatherSlider: 18,
        focusFeatherNum: 18,
        focusAngleSlider: 0,
        focusAngleNum: 0,
        focusEndPosXSlider: 50,
        focusEndPosXNum: 50,
        focusEndPosYSlider: 50,
        focusEndPosYNum: 50,
        focusEndRadiusSlider: 30,
        focusEndRadiusNum: 30,
        focusEndFeatherSlider: 18,
        focusEndFeatherNum: 18,
        focusEndAngleSlider: 0,
        focusEndAngleNum: 0,
        tsShapeSelect: 'horizontal',
        tsPosXSlider: 50,
        tsPosXNum: 50,
        tsPosSlider: 50,
        tsPosNum: 50,
        tsAngleSlider: 0,
        tsAngleNum: 0,
        tsWidthSlider: 20,
        tsWidthNum: 20,
        tsFeatherSlider: 15,
        tsFeatherNum: 15,
        tsBlurSlider: 12,
        tsBlurNum: 12,
        tsEndPosXSlider: 50,
        tsEndPosXNum: 50,
        tsEndPosSlider: 50,
        tsEndPosNum: 50,
        tsEndAngleSlider: 0,
        tsEndAngleNum: 0,
        tsEndWidthSlider: 20,
        tsEndWidthNum: 20,
        tsEndFeatherSlider: 15,
        tsEndFeatherNum: 15,
        tsEndBlurSlider: 12,
        tsEndBlurNum: 12,
        mbEnvelopeSelect: 'start-to-end',
        mbRampRatioSlider: 0.35,
        mbRampRatioNum: 0.35,
        mbIntSlider: 15,
        mbIntNum: 15,
        mbAngSlider: 0,
        mbAngNum: 0,
        mbEndIntSlider: 0,
        mbEndIntNum: 0,
        mbEndAngSlider: 0,
        mbEndAngNum: 0,
        vigIntensitySlider: 0.65,
        vigIntensityNum: 0.65,
        vigRadiusSlider: 65,
        vigRadiusNum: 65,
        vigSoftnessSlider: 35,
        vigSoftnessNum: 35,
        vigRoundnessSlider: 1.0,
        vigRoundnessNum: 1.0,
        vigXSlider: 50,
        vigXNum: 50,
        vigYSlider: 50,
        vigYNum: 50,
        vigColorPicker: '#000000',
        vigEndIntensitySlider: 0.35,
        vigEndIntensityNum: 0.35,
        vigEndRadiusSlider: 75,
        vigEndRadiusNum: 75,
        vigEndSoftnessSlider: 40,
        vigEndSoftnessNum: 40,
        vigEndRoundnessSlider: 1.0,
        vigEndRoundnessNum: 1.0,
        vigEndXSlider: 50,
        vigEndXNum: 50,
        vigEndYSlider: 50,
        vigEndYNum: 50,
        vigEndColorPicker: '#000000',
        cgBrightnessSlider: 1.0,
        cgBrightnessNum: 1.0,
        cgContrastSlider: 1.0,
        cgContrastNum: 1.0,
        cgSaturationSlider: 1.0,
        cgSaturationNum: 1.0,
        cgTintTempSlider: 0,
        cgTintTempNum: 0,
        cgEndBrightnessSlider: 1.0,
        cgEndBrightnessNum: 1.0,
        cgEndContrastSlider: 1.0,
        cgEndContrastNum: 1.0,
        cgEndSaturationSlider: 1.0,
        cgEndSaturationNum: 1.0,
        cgEndTintTempSlider: 0,
        cgEndTintTempNum: 0,
        caEnvelopeSelect: 'start-to-end',
        caRampRatioSlider: 0.35,
        caRampRatioNum: 0.35,
        caOffsetSlider: 6,
        caOffsetNum: 6,
        caAngleSlider: 0,
        caAngleNum: 0,
        caEndOffsetSlider: 0,
        caEndOffsetNum: 0,
        caEndAngleSlider: 0,
        caEndAngleNum: 0,
        bloomThresholdSlider: 0.65,
        bloomThresholdNum: 0.65,
        bloomIntensitySlider: 0.85,
        bloomIntensityNum: 0.85,
        bloomRadiusSlider: 10,
        bloomRadiusNum: 10,
        bloomEndThresholdSlider: 0.65,
        bloomEndThresholdNum: 0.65,
        bloomEndIntensitySlider: 1.2,
        bloomEndIntensityNum: 1.2,
        bloomEndRadiusSlider: 14,
        bloomEndRadiusNum: 14,
        chkModuleFrame: false,
        frameStyleSelect: 'walnut',
        frameDepthSlider: 44,
        frameDepthNum: 44,
        chkFrameLighting: true,
        frameLightDirSelect: 'tl',
        frameLightIntSlider: 70,
        frameLightIntNum: 70,
        frameShadowSlider: 0.55,
        frameShadowNum: 0.55,
        chkFrameFillet: true,
        chkAutoApplyPreset: true
      };
    },

    serializeSVGForExport(rawSvg) {
      if (!rawSvg) throw new Error('SVG generation returned empty.');
      if (typeof window !== 'undefined' && window.SVGExportAdapter && typeof window.SVGExportAdapter.serialize === 'function') {
        return window.SVGExportAdapter.serialize(rawSvg);
      }
      throw new Error('SVG export serialization requires SVGExportAdapter in browser environments.');
    }
  };

  window.ControlStateAdaptor = {
    syncFromDOM(controlIds) {
      const ids = Array.isArray(controlIds) && controlIds.length > 0
        ? controlIds
        : window.SceneState.trackedControlIds;

      const snapshot = {};
      ids.forEach((id) => {
        const el = document.getElementById(id);
        if (el) {
          const val = el.type === 'checkbox' ? el.checked : el.value;
          window.SceneState.setControl(id, val);
          snapshot[id] = val;
        }
      });

      const autoChk = document.getElementById('chkAutoApplyPreset');
      if (autoChk) {
        window.SceneState.setControl('chkAutoApplyPreset', autoChk.checked);
      }

      return snapshot;
    },

    syncToDOM(controlsMap) {
      const map = controlsMap || window.SceneState.controls;
      if (!map || typeof map !== 'object') return;

      Object.keys(map).forEach((id) => {
        window.SceneState.setControl(id, map[id]);
        const el = document.getElementById(id);
        if (el) {
          if (el.type === 'checkbox') el.checked = !!map[id];
          else el.value = map[id];
        }
      });
    },

    setPairValue(baseId, val) {
      const sliderId = baseId + 'Slider';
      const numId = baseId + 'Num';
      window.SceneState.setControl(sliderId, val);
      window.SceneState.setControl(numId, val);
      const sEl = document.getElementById(sliderId);
      const nEl = document.getElementById(numId);
      if (sEl) sEl.value = val;
      if (nEl) nEl.value = val;
    }
  };
})();
