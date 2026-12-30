/**
 * Still & Print Export Studio (`window.StillExportStudio`)
 *
 * Layer 3 (Operational SMIL Evaluation & Static SVG Baking):
 *   - `solveCubicBezier(x1, y1, x2, y2, x)`
 *   - `evaluateSMILAnimate(anim, sec)`
 *   - `bakeStaticSVGAtTime(rawSvg, snapshotSec, renderW, renderH, forcePeakVis, includeLines, includePayloads)`
 *   - `buildStillRenderConfig(baseState, options)` (Zero DOM input queries)
 *
 * Layer 1 (Still Export Modal UI & Canvas Rasterization):
 *   - `init()`, `open()`, `close()`, `readExportOptionsFromDOM(forPreview)`,
 *     `buildStillBlob(mimeType, forPreview)`, `renderPreview()`, `download()`
 */
window.StillExportStudio = {
  baseWidth: 1280,
  baseHeight: 720,
  aspectRatio: 16 / 9,
  cachedBlob: null,
  cachedBlobUrl: null,
  previewTimer: null,
  isGeneratingFinal: false,
  _initialized: false,

  // =========================================================================
  // Layer 3: Operational SMIL Evaluation & Static SVG Baking
  // =========================================================================

  solveCubicBezier(x1, y1, x2, y2, x) {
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
      const deriv = (3 * ax * t + 2 * bx) * t + cx;
      if (Math.abs(deriv) < 1e-6) break;
      t -= currentX / deriv;
    }
    const cy = 3 * y1;
    const by = 3 * (y2 - y1) - cy;
    const ay = 1 - cy - by;
    return ((ay * t + by) * t + cy) * t;
  },

  evaluateSMILAnimate(anim, sec) {
    let dur = parseFloat(anim.getAttribute('dur'));
    if (isNaN(dur) || dur <= 0) dur = 1.0;
    const begin = parseFloat(anim.getAttribute('begin')) || 0.0;
    const localSec = sec - begin;
    if (localSec < 0) return null;

    const repeatCountAttr = anim.getAttribute('repeatCount');
    const isIndefinite = repeatCountAttr === 'indefinite';
    const rc = (!isIndefinite && repeatCountAttr) ? (parseFloat(repeatCountAttr) || 1.0) : 1.0;
    const totalDur = isIndefinite ? Infinity : dur * rc;
    const fill = anim.getAttribute('fill') || 'remove';

    let progress;
    if (isIndefinite) {
      progress = (localSec % dur) / dur;
    } else {
      if (localSec >= totalDur) {
        if (fill === 'freeze') {
          progress = 1.0;
        } else {
          return null;
        }
      } else {
        progress = (localSec % dur) / dur;
      }
    }
    if (progress < 0) progress = 0;

    let fromStr = anim.getAttribute('from');
    let toStr = anim.getAttribute('to');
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
        fromStr = vals[segIdx];
        toStr = vals[segIdx + 1];

        if (calcMode === 'spline' && splines[segIdx]) {
          const pts = splines[segIdx].split(/[\s,]+/).map(parseFloat);
          if (pts.length === 4 && !pts.some(isNaN)) {
            segProgress = this.solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
          }
        }
      }
    } else if (calcMode === 'spline' && splines[0]) {
      const pts = splines[0].split(/[\s,]+/).map(parseFloat);
      if (pts.length === 4 && !pts.some(isNaN)) {
        segProgress = this.solveCubicBezier(pts[0], pts[1], pts[2], pts[3], segProgress);
      }
    }

    if (fromStr == null || toStr == null) return null;
    if (calcMode === 'discrete') {
      return segProgress >= 1.0 ? toStr : fromStr;
    }

    const fromParts = fromStr.split(/[\s,]+/);
    const toParts = toStr.split(/[\s,]+/);
    const out = [];
    for (let i = 0; i < fromParts.length; i++) {
      const f = parseFloat(fromParts[i]);
      const t = parseFloat(toParts[i] !== undefined ? toParts[i] : toParts[0]);
      if (!isNaN(f) && !isNaN(t)) {
        out.push((f + (t - f) * segProgress).toFixed(3));
      }
    }
    return out.length > 0 ? out.join(' ') : (segProgress >= 0.5 ? toStr : fromStr);
  },

  evaluateSetTiming(setEl, snapshotSec, forcePeakVis) {
    const attr = setEl.getAttribute('attributeName');
    const toVal = setEl.getAttribute('to');
    const begin = parseFloat(setEl.getAttribute('begin')) || 0;
    const durAttr = setEl.getAttribute('dur');
    const hasDur = durAttr !== null && !isNaN(parseFloat(durAttr));
    const dur = hasDur ? parseFloat(durAttr) : 0;
    const fill = setEl.getAttribute('fill') || 'remove';

    if (!attr || toVal === null) return { apply: false, attr, toVal };

    // P2-005: If forcePeakVis is enabled, do not apply opacity-hiding overrides (e.g. toVal="0")
    if (forcePeakVis && (attr === 'opacity' || attr === 'stroke-opacity') && parseFloat(toVal) === 0) {
      return { apply: false, attr, toVal };
    }

    let apply = false;
    if (hasDur) {
      if (snapshotSec >= begin && snapshotSec < begin + dur) {
        apply = true;
      } else if (snapshotSec >= begin + dur && fill === 'freeze') {
        apply = true;
      }
    } else {
      if (snapshotSec >= begin) {
        apply = true;
      }
    }
    return { apply, attr, toVal };
  },

  evaluateAnimateTransform(animT, snapshotSec, forcePeakVis) {
    const tType = animT.getAttribute('type') || 'translate';
    const effectiveTime = (snapshotSec === 0 && forcePeakVis) ? ((parseFloat(animT.getAttribute('dur')) || 2.0) * 0.5) : snapshotSec;
    const val = this.evaluateSMILAnimate(animT, effectiveTime);

    if (val === null) return null;

    let transformPatch = '';
    if (tType === 'translate') {
      const parts = val.split(/[\s,]+/).map(parseFloat);
      const dx = !isNaN(parts[0]) ? parts[0] : 0;
      const dy = !isNaN(parts[1]) ? parts[1] : 0;
      transformPatch = 'translate(' + dx.toFixed(2) + ', ' + dy.toFixed(2) + ')';
    } else if (tType === 'scale') {
      const parts = val.split(/[\s,]+/).map(parseFloat);
      const sx = !isNaN(parts[0]) ? parts[0] : 1;
      const sy = !isNaN(parts[1]) ? parts[1] : sx;
      transformPatch = 'scale(' + sx.toFixed(4) + ', ' + sy.toFixed(4) + ')';
    } else if (tType === 'rotate') {
      const parts = val.split(/[\s,]+/).map(parseFloat);
      const deg = !isNaN(parts[0]) ? parts[0] : 0;
      if (parts.length >= 3 && !isNaN(parts[1]) && !isNaN(parts[2])) {
        transformPatch = 'rotate(' + deg.toFixed(2) + ', ' + parts[1].toFixed(2) + ', ' + parts[2].toFixed(2) + ')';
      } else {
        transformPatch = 'rotate(' + deg.toFixed(2) + ')';
      }
    }
    return { type: tType, transformPatch, value: val };
  },

  bakeStaticSVGAtTime(rawSvg, snapshotSec, renderW, renderH, forcePeakVis, includeLines, includePayloads) {
    const sandbox = document.createElement('div');
    sandbox.style.cssText =
      'position:fixed; left:-9999px; top:-9999px; width:' + this.baseWidth + 'px; height:' + this.baseHeight + 'px; visibility:hidden; pointer-events:none;';
    // ADV-A-10: Mount rawSvg into the offscreen bake sandbox through SVGWidget's XML sanitizer
    if (window.SVGWidget && typeof window.SVGWidget.parseAndSanitizeSVGDocument === 'function' && typeof document.importNode === 'function') {
      const safeRoot = window.SVGWidget.parseAndSanitizeSVGDocument(rawSvg);
      if (safeRoot) {
        sandbox.appendChild(document.importNode(safeRoot, true));
      }
    } else {
      sandbox.innerHTML = (window.SVGWidget && typeof window.SVGWidget.sanitizeMountedSVG === 'function')
        ? window.SVGWidget.sanitizeMountedSVG(rawSvg)
        : rawSvg;
    }
    document.body.appendChild(sandbox);

    try {
      const svgEl = sandbox.querySelector('svg');
      if (!svgEl) return rawSvg;

      const snapshotMs = snapshotSec * 1000.0;
      const segG = (str) => {
        const t = String(str || '');
        if (!t) return [];
        if (typeof Intl !== 'undefined' && typeof Intl.Segmenter === 'function') {
          try {
            return Array.from((new Intl.Segmenter(undefined, { granularity: 'grapheme' })).segment(t), (x) => x.segment);
          } catch (_) {}
        }
        return Array.from(t);
      };
      const isStopped = (el) => {
        if (!el) return false;
        if (el.getAttribute && (el.getAttribute('data-lite-play') === 'false' || el.getAttribute('data-play-animation') === 'false')) return true;
        if (el.closest && el.closest('[data-lite-play="false"], [data-play-animation="false"]')) return true;
        return false;
      };

      svgEl.querySelectorAll('[data-lite-play="false"], [data-play-animation="false"]').forEach((stEl) => {
        stEl.querySelectorAll('.lite-payload, .lite-osc-wave, .lite-text-element').forEach((node) => {
          if (node.style) {
            node.style.animationPlayState = 'paused';
            node.style.animationName = 'none';
          }
        });
        stEl.querySelectorAll('animate, animateTransform, animateMotion, set').forEach((smil) => {
          smil.setAttribute('begin', 'indefinite');
          if (smil.parentNode) smil.parentNode.removeChild(smil);
        });
        if (stEl.classList && stEl.classList.contains('diagram-flow-instance')) {
          stEl.querySelectorAll('.flow-payload-wrapper, .flow-payload-group').forEach((p) => {
            p.setAttribute('visibility', 'hidden');
            if (p.style) p.style.visibility = 'hidden';
          });
        }
      });

      // Calibrate ticker-h before evaluating CSS animations
      svgEl.querySelectorAll('[data-lite-kind="text-lite"]').forEach((g) => {
        if (isStopped(g)) return;
        let anim = g.getAttribute('data-text-anim') || 'none';
        if (anim === 'overtype') anim = 'typewriter';
        if (anim === 'ticker-h') {
          const txtEl = g.querySelector('.lite-text-element');
          if (!txtEl) return;
          const fullStr = g.getAttribute('data-text-content') || txtEl.textContent || '';
          const w = parseFloat(g.getAttribute('data-text-w')) || 220;
          const pad = parseFloat(g.getAttribute('data-text-padding')) || 12;
          const dir = g.getAttribute('data-text-direction') === 'reverse' ? 'reverse' : 'forward';
          const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
          const spd = Math.max(10, parseFloat(g.getAttribute('data-text-scroll-speed')) || 90);
          let tw = 0;
          try { tw = txtEl.getComputedTextLength(); } catch (_) {}
          if (!(tw > 0)) tw = Math.max(18, segG(fullStr).length * 10);
          const dist = Math.max(20, w + tw);
          const dur = Math.max(0.15, dist / spd);
          const startPx = dir === 'reverse' ? -tw : w;
          const endPx = pMode === 'once' ? pad : (dir === 'reverse' ? w : -tw);
          txtEl.style.setProperty('--sva-ticker-start', startPx.toFixed(2) + 'px');
          txtEl.style.setProperty('--sva-ticker-end', endPx.toFixed(2) + 'px');
          txtEl.style.animationDuration = dur.toFixed(4) + 's';
        }
      });

      if (svgEl.getAnimations) {
        svgEl.getAnimations({ subtree: true }).forEach((anim) => {
          const target = anim.effect && anim.effect.target;
          if (target && isStopped(target)) {
            anim.pause();
            return;
          }
          anim.pause();
          anim.currentTime = snapshotMs;
        });
      }

      // Deterministically evaluate burst-pause Low-Load Effects and Text Lite typewriter/scramble
      svgEl.querySelectorAll('[data-burst-cycles]').forEach((n) => {
        if (isStopped(n)) return;
        const cyc = parseInt(n.getAttribute('data-burst-cycles') || '0', 10);
        const pSec = parseFloat(n.getAttribute('data-pause-seconds') || '0');
        if (!(cyc > 0 && pSec > 0)) return;
        const anims = (typeof n.getAnimations === 'function') ? n.getAnimations() : [];
        let baseDurSec = parseFloat((n.style && n.style.getPropertyValue('--sva-base-dur')) || (n.style && n.style.animationDuration) || '0');
        if (!(baseDurSec > 0) && anims.length > 0 && anims[0].effect && typeof anims[0].effect.getTiming === 'function') {
          const d = anims[0].effect.getTiming().duration;
          if (typeof d === 'number' && d > 0) baseDurSec = d / 1000.0;
        }
        if (!(baseDurSec > 0) && typeof window.getComputedStyle === 'function') {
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

        if (snapshotMs < startDelayMs) {
          if (visMode === 'hide') {
            n.setAttribute('visibility', 'hidden');
            if (n.style) { n.style.visibility = 'hidden'; n.style.opacity = '0'; }
          }
          anims.forEach((a) => { try { a.pause(); a.currentTime = phaseDelayMs; } catch (_) {} });
          return;
        }
        const localMs = (snapshotMs - startDelayMs) % totalCycleMs;
        if (localMs < activeMs) {
          n.removeAttribute('visibility');
          if (n.style) { n.style.visibility = ''; n.style.opacity = ''; }
          anims.forEach((a) => { try { a.pause(); a.currentTime = localMs + phaseDelayMs; } catch (_) {} });
        } else {
          if (visMode === 'hide') {
            n.setAttribute('visibility', 'hidden');
            if (n.style) { n.style.visibility = 'hidden'; n.style.opacity = '0'; }
          } else {
            n.removeAttribute('visibility');
            if (n.style) { n.style.visibility = ''; n.style.opacity = ''; }
          }
          anims.forEach((a) => { try { a.pause(); a.currentTime = Math.max(0, activeMs - 0.1) + phaseDelayMs; } catch (_) {} });
        }
      });

      svgEl.querySelectorAll('[data-lite-kind="text-lite"]').forEach((g) => {
        let anim = g.getAttribute('data-text-anim') || 'none';
        if (anim === 'overtype') anim = 'typewriter';
        if (anim !== 'typewriter' && anim !== 'scramble') return;
        const txtEl = g.querySelector('.lite-text-element');
        const targetNode = g.querySelector('.lite-text-path') || txtEl;
        if (!txtEl || !targetNode) return;
        const fullStr = g.getAttribute('data-text-content') || '';
        if (isStopped(g)) {
          targetNode.textContent = fullStr;
          return;
        }
        const gs = segG(fullStr);
        const N = gs.length;
        if (N === 0) { targetNode.textContent = ''; return; }
        const rate = Math.max(1, parseFloat(g.getAttribute('data-text-type-speed')) || 14);
        const hold = Math.max(0, parseFloat(g.getAttribute('data-text-hold-delay')) || 1.5);
        const pMode = g.getAttribute('data-text-playback-mode') || 'loop';
        const stepMs = Math.max(12, Math.round(1000 / rate));

        if (anim === 'scramble') {
          const cipher = '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ#%&*';
          const activeDur = N * stepMs;
          const holdDur = Math.max(200, hold * 1000);
          const cycleDur = activeDur + holdDur;
          let localMs = (pMode !== 'once' && cycleDur > 0) ? (snapshotMs % cycleDur) : snapshotMs;
          let idx = Math.max(0, Math.min(N, Math.floor(localMs / stepMs)));
          let out = '';
          for (let k = 0; k < N; k++) {
            if (k < idx || gs[k] === ' ') out += gs[k];
            else out += cipher.charAt((k * 7 + (idx + 1) * 13) % cipher.length);
          }
          targetNode.textContent = out;
        } else {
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
            const localMs = (rep && cycleDur > 0) ? (snapshotMs % cycleDur) : snapshotMs;
            if (localMs < typeDur) {
              targetNode.textContent = gs.slice(0, Math.min(N, Math.floor(localMs / stepMs))).join('');
            } else if (localMs < typeDur + holdDur) {
              targetNode.textContent = fullStr;
            } else if (localMs < typeDur + holdDur + delDur) {
              const delSteps = Math.min(N, Math.floor((localMs - typeDur - holdDur) / delStepMs) + 1);
              const rem = Math.max(0, N - delSteps);
              targetNode.textContent = mode === 'delete' ? gs.slice(0, rem).join('') : gs.slice(N - rem).join('');
            } else {
              targetNode.textContent = '';
            }
          } else {
            const holdDur = Math.max(200, hold * 1000);
            const cycleDur = typeDur + holdDur;
            const localMs = (rep && cycleDur > 0) ? (snapshotMs % cycleDur) : snapshotMs;
            targetNode.textContent = localMs < typeDur
              ? gs.slice(0, Math.min(N, Math.floor(localMs / stepMs))).join('')
              : fullStr;
          }
        }
      });

      // Bake computed CSS properties on Low-Load Effects so standalone Image/Canvas rasterization preserves exact frame state
      svgEl.querySelectorAll('.lite-payload, .lite-osc-wave, .lite-text-element').forEach((node) => {
        if (isStopped(node)) {
          if (node.style) node.style.animation = 'none';
          return;
        }
        const cs = window.getComputedStyle(node);
        if (cs) {
          if (cs.strokeDashoffset && cs.strokeDashoffset !== '0px') {
            node.setAttribute('stroke-dashoffset', cs.strokeDashoffset);
            if (node.style) node.style.strokeDashoffset = cs.strokeDashoffset;
          }
          if (cs.opacity && cs.opacity !== '') {
            node.setAttribute('opacity', cs.opacity);
            if (node.style) node.style.opacity = cs.opacity;
          }
          if (cs.transform && cs.transform !== 'none') {
            if (node.style) node.style.transform = cs.transform;
          }
          if (node.style) node.style.animation = 'none';
        }
      });
      const camRig = svgEl.querySelector('.camera-rig');
      if (camRig) {
        const comp = window.getComputedStyle(camRig);
        if (comp && comp.transform && comp.transform !== 'none') {
          camRig.style.transform = comp.transform;
          camRig.style.animation = 'none';
        }
      }
      const camStage3d = svgEl.querySelector('.camera-stage-3d');
      if (camStage3d) {
        const comp3d = window.getComputedStyle(camStage3d);
        if (comp3d && comp3d.transform && comp3d.transform !== 'none') {
          camStage3d.style.transform = comp3d.transform;
          camStage3d.style.animation = 'none';
        }
      }

      svgEl.querySelectorAll('set').forEach((setEl) => {
        const parent = setEl.parentElement;
        if (isStopped(setEl)) {
          setEl.remove();
          return;
        }
        const res = this.evaluateSetTiming(setEl, snapshotSec, forcePeakVis);
        if (parent && res.apply) {
          parent.setAttribute(res.attr, res.toVal);
        }
        setEl.remove();
      });

      svgEl.querySelectorAll('animateMotion').forEach((motionEl) => {
        const payloadGroup = motionEl.parentElement;
        if (!payloadGroup) return;

        if (!includePayloads || isStopped(motionEl)) {
          const wrapper = payloadGroup.closest('.flow-payload-wrapper') || payloadGroup;
          wrapper.remove();
          return;
        }

        const mpath = motionEl.querySelector('mpath');
        const href = mpath ? (mpath.getAttribute('href') || mpath.getAttribute('xlink:href') || '') : '';
        const pathId = href.replace(/^#/, '');
        const pathEl = pathId ? svgEl.querySelector('#' + pathId) : null;

        if (pathEl && typeof pathEl.getTotalLength === 'function') {
          const totalLen = pathEl.getTotalLength();
          const dur = parseFloat(motionEl.getAttribute('dur')) || 2.0;
          const begin = parseFloat(motionEl.getAttribute('begin')) || 0.0;
          let localSec = snapshotSec - begin;
          if (localSec < 0) localSec = forcePeakVis ? (dur * 0.5) : 0;

          const repeatCountAttr = motionEl.getAttribute('repeatCount');
          const isIndefinite = repeatCountAttr === 'indefinite';
          const rc = (!isIndefinite && repeatCountAttr) ? (parseFloat(repeatCountAttr) || 1.0) : 1.0;
          const totalDur = isIndefinite ? Infinity : dur * rc;
          const fill = motionEl.getAttribute('fill') || 'remove';

          let prog;
          if (!isIndefinite && localSec >= totalDur) {
            if (fill === 'freeze') {
              prog = 1.0;
            } else {
              const wrapper = payloadGroup.closest('.flow-payload-wrapper') || payloadGroup;
              wrapper.remove();
              motionEl.remove();
              return;
            }
          } else {
            prog = (localSec % dur) / dur;
          }

          const ktAttr = motionEl.getAttribute('keyTimes');
          if (ktAttr) {
            const kts = ktAttr.split(';').map((s) => parseFloat(s.trim())).filter((n) => !isNaN(n));
            if (kts.length === 3 && kts[1] > 0) {
              prog = prog <= kts[1] ? (prog / kts[1]) : 1.0;
            }
          }
          if (snapshotSec === 0 && forcePeakVis && prog === 0) {
            prog = 0.5;
          }

          const dist = Math.min(totalLen, Math.max(0, prog * totalLen));
          const pt = pathEl.getPointAtLength(dist);
          let transformStr = 'translate(' + pt.x.toFixed(2) + ', ' + pt.y.toFixed(2) + ')';

          if (motionEl.getAttribute('rotate') === 'auto' && totalLen > 1) {
            const d1 = Math.max(0, dist - 1.5);
            const d2 = Math.min(totalLen, dist + 1.5);
            const p1 = pathEl.getPointAtLength(d1);
            const p2 = pathEl.getPointAtLength(d2);
            const angle = Math.atan2(p2.y - p1.y, p2.x - p1.x) * (180 / Math.PI);
            transformStr += ' rotate(' + angle.toFixed(2) + ')';
          }

          payloadGroup.setAttribute('transform', transformStr);
        }
        motionEl.remove();
      });

      // If user unchecked "Connectors & DataFlow Lines" but kept "Traveling Payloads", hide the track lines & midpoint badges
      if (!includeLines) {
        const flowsContainers = svgEl.querySelectorAll('#flows-layer, #scene-layers');
        flowsContainers.forEach((flowsLayer) => {
          flowsLayer.querySelectorAll('path.flow-track-path, [data-flow-id]').forEach((p) => {
            if (!p.closest('.flow-payload-wrapper')) {
              p.setAttribute('stroke', 'none');
              p.removeAttribute('marker-start');
              p.removeAttribute('marker-end');
            }
          });
          flowsLayer.querySelectorAll('.flow-label-badge').forEach((badge) => badge.remove());
        });
      }

      // Deterministically evaluate Stage 18-M1 analytical optical state at snapshotSec
      const optRootEl = svgEl.querySelector('#opt-filter-root[data-sva-optical-config]');
      if (optRootEl && window.Effects && typeof window.Effects.evaluateOpticalAtTime === 'function') {
        try {
          const cfg = JSON.parse(optRootEl.getAttribute('data-sva-optical-config') || '{}');
          if (cfg && cfg.type && cfg.type !== 'none') {
            const cDur = parseFloat(optRootEl.getAttribute('data-cam-duration')) || 7.0;
            const cLoop = optRootEl.getAttribute('data-cam-loop') || 'once';
            const cw = parseFloat(optRootEl.getAttribute('data-canvas-w')) || this.baseWidth || 1280;
            const ch = parseFloat(optRootEl.getAttribute('data-canvas-h')) || this.baseHeight || 720;
            const optSt = window.Effects.evaluateOpticalAtTime(cfg, snapshotSec, cDur, cLoop, cw, ch);
            if (window.TimelinePlayer && typeof window.TimelinePlayer.applyOpticalStateToContainer === 'function') {
              window.TimelinePlayer.applyOpticalStateToContainer(svgEl, optSt);
            }
          }
        } catch (_) {}
      }

      svgEl.querySelectorAll('animate').forEach((anim) => {
        const parent = anim.parentElement;
        const attr = anim.getAttribute('attributeName');
        if (!parent || !attr || isStopped(anim)) {
          anim.remove();
          return;
        }

        const effectiveTime = (snapshotSec === 0 && forcePeakVis) ? ((parseFloat(anim.getAttribute('dur')) || 2.0) * 0.5) : snapshotSec;
        let val = this.evaluateSMILAnimate(anim, effectiveTime);

        if (forcePeakVis && (attr === 'opacity' || attr === 'stroke-opacity')) {
          const inGlowOrFlow = parent.closest('#glows-layer') || parent.closest('#flows-layer') || parent.closest('[data-glow-id]') || parent.closest('[data-flow-id]');
          const numVal = parseFloat(val);
          if (inGlowOrFlow && (val === null || isNaN(numVal) || numVal < 0.15)) {
            const valsAttr = anim.getAttribute('values') || '';
            const nums = valsAttr.split(';').map((s) => parseFloat(s.trim())).filter((n) => !isNaN(n));
            const maxOp = nums.length > 0 ? Math.max(...nums) : 1.0;
            val = String(maxOp > 0 ? maxOp : 1.0);
          }
        }

        if (val !== null) {
          parent.setAttribute(attr, val);
        }
        anim.remove();
      });

      svgEl.querySelectorAll('animateTransform').forEach((animT) => {
        const parent = animT.parentElement;
        if (isStopped(animT)) {
          animT.remove();
          return;
        }
        const res = this.evaluateAnimateTransform(animT, snapshotSec, forcePeakVis);
        if (parent && res && res.transformPatch) {
          const baseTransform = parent.getAttribute('transform') || '';
          parent.setAttribute('transform', (baseTransform + ' ' + res.transformPatch).trim());
        }
        animT.remove();
      });

      svgEl.setAttribute('width', String(renderW));
      svgEl.setAttribute('height', String(renderH));

      return window.serializeSVGForExport(svgEl.outerHTML);
    } finally {
      document.body.removeChild(sandbox);
    }
  },

  /**
   * Pure operational builder that prepares the cloned render state and SVG overrides
   * from a plain options object without querying DOM elements directly.
   */
  buildStillRenderConfig(baseState, options = {}) {
    const payloadState = JSON.parse(JSON.stringify(baseState));
    const fullTargetW = Math.max(20, parseInt(options.width, 10) || this.baseWidth);
    const fullTargetH = Math.max(20, parseInt(options.height, 10) || this.baseHeight);
    const renderW = options.renderWidth || fullTargetW;
    const renderH = options.renderHeight || fullTargetH;

    const qual = Math.min(1, Math.max(0.1, (parseFloat(options.quality !== undefined ? options.quality : 95) / 100)));
    const snapSec = Math.max(0, parseFloat(options.snapSec || 0));
    const forcePeakVis = !!options.forcePeakVis;

    const enableNodes = options.enableNodes !== false;
    const enableFlows = options.enableFlows !== false;
    const enablePayloads = options.enablePayloads !== false;
    const enableGlows = options.enableGlows !== false;
    const enableRipples = options.enableRipples !== false;
    const enableCamera = options.enableCamera !== false;
    const enableOptical = options.enableOptical !== false;
    const enableFrame = options.enableFrame !== false;

    if (!enableCamera && payloadState.camera) payloadState.camera.motion = 'static';
    if (!enableOptical && payloadState.optical) payloadState.optical.type = 'none';
    if (!enableFrame && payloadState.overlays) payloadState.overlays.frame = false;

    const rawSvg = window.buildFullSVG(payloadState, {
      includeNodes: enableNodes,
      includeFlows: enableFlows || enablePayloads,
      includeGlows: enableGlows,
      includeRipples: enableRipples
    });

    return {
      payloadState,
      rawSvg,
      fullTargetW,
      fullTargetH,
      renderW,
      renderH,
      qual,
      snapSec,
      forcePeakVis,
      enableFlows,
      enablePayloads
    };
  },

  // =========================================================================
  // Layer 1: UI Presentation & Modal Bindings
  // =========================================================================

  init() {
    if (this._initialized) return;
    this._initialized = true;

    document.getElementById('btnOpenStillModal')?.addEventListener('click', (e) => {
      e.preventDefault();
      this.open();
    });
    document.getElementById('btnCloseStillTop')?.addEventListener('click', () => this.close());
    document.getElementById('btnCloseStillBottom')?.addEventListener('click', () => this.close());
    document.getElementById('btnStillRefreshPreview')?.addEventListener('click', () => this.renderPreview());
    document.getElementById('btnDownloadStillFinal')?.addEventListener('click', () => this.download());

    const dpiSel = document.getElementById('stillDpiSelect');
    const wInput = document.getElementById('stillWidthInput');
    const hInput = document.getElementById('stillHeightInput');
    const lockChk = document.getElementById('stillLockAspect');
    const fmtSel = document.getElementById('stillFormatSelect');
    const tSlider = document.getElementById('stillTimeSlider');
    const tNum = document.getElementById('stillTimeNum');
    const tReadout = document.getElementById('stillTimeReadout');

    dpiSel?.addEventListener('change', () => {
      const mult = parseFloat(dpiSel.value) || 1.0;
      if (wInput && hInput) {
        wInput.value = Math.max(20, Math.round(this.baseWidth * mult));
        hInput.value = Math.max(20, Math.round(this.baseHeight * mult));
      }
      this.updateButtonLabel();
      this.schedulePreview(60);
    });

    wInput?.addEventListener('input', () => {
      if (lockChk && lockChk.checked && this.aspectRatio > 0 && hInput) {
        const w = parseInt(wInput.value, 10);
        if (!isNaN(w) && w > 0) {
          hInput.value = Math.max(2, Math.round(w / this.aspectRatio));
        }
      }
      this.updateButtonLabel();
      this.schedulePreview(100);
    });

    hInput?.addEventListener('input', () => {
      if (lockChk && lockChk.checked && this.aspectRatio > 0 && wInput) {
        const h = parseInt(hInput.value, 10);
        if (!isNaN(h) && h > 0) {
          wInput.value = Math.max(2, Math.round(h * this.aspectRatio));
        }
      }
      this.updateButtonLabel();
      this.schedulePreview(100);
    });

    if (tSlider && tNum) {
      tSlider.addEventListener('input', () => {
        tNum.value = tSlider.value;
        if (tReadout) tReadout.textContent = 't = ' + parseFloat(tSlider.value).toFixed(2) + 's';
        this.schedulePreview(40);
      });
      tNum.addEventListener('input', () => {
        tSlider.value = tNum.value;
        if (tReadout) tReadout.textContent = 't = ' + parseFloat(tNum.value || 0).toFixed(2) + 's';
        this.schedulePreview(40);
      });
    }

    fmtSel?.addEventListener('change', () => {
      this.updateButtonLabel();
      this.schedulePreview(40);
    });

    [
      'stillForcePeakVis',
      'stillEnableNodes',
      'stillEnableFlows',
      'stillEnablePayloads',
      'stillEnableGlows',
      'stillEnableRipples',
      'stillEnableCamera',
      'stillEnableOptical',
      'stillEnableFrame',
      'stillQualityInput'
    ].forEach((id) => {
      document.getElementById(id)?.addEventListener('change', () => this.schedulePreview(40));
    });
  },

  schedulePreview(delayMs = 60) {
    if (this.isGeneratingFinal) return;
    if (this.previewTimer) clearTimeout(this.previewTimer);
    this.previewTimer = setTimeout(() => {
      this.renderPreview();
    }, delayMs);
  },

  updateButtonLabel() {
    if (this.isGeneratingFinal) return;
    const fmt = document.getElementById('stillFormatSelect')?.value || 'png';
    const btn = document.getElementById('btnDownloadStillFinal');
    const outW = parseInt(document.getElementById('stillWidthInput')?.value, 10) || this.baseWidth;
    const outH = parseInt(document.getElementById('stillHeightInput')?.value, 10) || this.baseHeight;
    if (!btn) return;
    if (fmt === 'all') {
      btn.textContent = 'Download All (' + outW + '×' + outH + ')';
    } else {
      btn.textContent = 'Download Still ' + fmt.toUpperCase() + ' (' + outW + '×' + outH + ')';
    }
  },

  getScreenPreviewDimensions(targetW, targetH) {
    const container = document.getElementById('stillPreviewContainer');
    let maxW = 720;
    let maxH = 460;

    if (container) {
      const rect = container.getBoundingClientRect();
      if (rect.width > 100 && rect.height > 100) {
        maxW = Math.max(320, Math.floor(rect.width - 20));
        maxH = Math.max(220, Math.floor(rect.height - 20));
      }
    }

    const scale = Math.min(1.0, maxW / targetW, maxH / targetH);
    const pw = Math.max(20, Math.round((targetW * scale) / 2) * 2);
    const ph = Math.max(20, Math.round((targetH * scale) / 2) * 2);
    return { width: pw, height: ph };
  },

  open() {
    if (!window.currentRenderState && typeof window.triggerAppRender === 'function') {
      window.triggerAppRender();
    }
    if (!window.currentRenderState || !window.currentRenderState.image) {
      if (window.AppCoordinator && typeof window.AppCoordinator.showNotification === 'function') {
        window.AppCoordinator.showNotification('Please initialize a canvas or load an image first.', 'warning');
      } else {
        alert('Please initialize a canvas or load an image first.');
      }
      return;
    }

    const st = window.currentRenderState;
    this.baseWidth = st.image.width || 1280;
    this.baseHeight = st.image.height || 720;
    this.aspectRatio = this.baseWidth / this.baseHeight;

    const dpiSel = document.getElementById('stillDpiSelect');
    const mult = parseFloat(dpiSel ? dpiSel.value : '1') || 1.0;

    const setVal = (id, v) => { const el = document.getElementById(id); if (el) el.value = v; };
    const setChk = (id, v) => { const el = document.getElementById(id); if (el) el.checked = !!v; };
    setVal('stillWidthInput', Math.round(this.baseWidth * mult));
    setVal('stillHeightInput', Math.round(this.baseHeight * mult));

    if (st.image.filename) {
      const cleanBase = st.image.filename.includes('.') ? st.image.filename.split('.')[0] : st.image.filename;
      setVal('stillFilename', cleanBase + '_still');
    }

    const dur = st.duration || 7;
    const tSlider = document.getElementById('stillTimeSlider');
    const tNum = document.getElementById('stillTimeNum');
    const tReadout = document.getElementById('stillTimeReadout');
    const playheadSec = (window.AppCoordinator && typeof window.AppCoordinator.getCurrentPlayheadSeconds === 'function')
      ? Math.min(dur, Math.max(0, Number(window.AppCoordinator.getCurrentPlayheadSeconds()) || 0))
      : null;
    if (tSlider) {
      tSlider.max = dur;
      if (playheadSec !== null) {
        tSlider.value = playheadSec.toFixed(2);
      } else if (parseFloat(tSlider.value) > dur) {
        tSlider.value = (dur / 2).toFixed(1);
      }
    }
    if (tNum && tSlider) {
      tNum.value = tSlider.value;
      if (tReadout) tReadout.textContent = 't = ' + parseFloat(tSlider.value).toFixed(2) + 's';
    }

    setChk('stillEnableNodes', window.DiagramNodes ? window.DiagramNodes.list.length > 0 : true);
    setChk('stillEnableFlows', window.DataFlows ? window.DataFlows.list.length > 0 : true);
    setChk('stillEnablePayloads', window.DataFlows ? window.DataFlows.list.length > 0 : true);
    setChk('stillEnableGlows', window.Glows ? window.Glows.list.length > 0 : true);
    setChk('stillEnableRipples', window.Ripples ? window.Ripples.list.length > 0 : true);
    setChk('stillEnableCamera', st.camera && st.camera.motion !== 'static');
    setChk('stillEnableOptical', st.optical && st.optical.type !== 'none');
    setChk('stillEnableFrame', !!(st.overlays && st.overlays.frame));

    this.updateButtonLabel();
    const stillModal = document.getElementById('stillExportModal');
    if (stillModal) stillModal.style.display = 'flex';

    requestAnimationFrame(() => {
      this.renderPreview();
    });
  },

  close() {
    if (this.isGeneratingFinal) return;
    if (this.cachedBlobUrl) {
      try { URL.revokeObjectURL(this.cachedBlobUrl); } catch (_) {}
      this.cachedBlobUrl = null;
    }
    this.cachedBlob = null;
    const previewImg = document.getElementById('stillPreviewImage');
    if (previewImg) previewImg.removeAttribute('src');
    document.getElementById('stillExportModal').style.display = 'none';
  },

  readExportOptionsFromDOM(forPreview = false) {
    const fullTargetW = Math.max(20, parseInt(document.getElementById('stillWidthInput')?.value, 10) || this.baseWidth);
    const fullTargetH = Math.max(20, parseInt(document.getElementById('stillHeightInput')?.value, 10) || this.baseHeight);
    let renderW = fullTargetW;
    let renderH = fullTargetH;
    if (forPreview) {
      const fitted = this.getScreenPreviewDimensions(fullTargetW, fullTargetH);
      renderW = fitted.width;
      renderH = fitted.height;
    }

    return {
      width: fullTargetW,
      height: fullTargetH,
      renderWidth: renderW,
      renderHeight: renderH,
      quality: parseFloat(document.getElementById('stillQualityInput')?.value || 95),
      snapSec: Math.max(0, parseFloat(document.getElementById('stillTimeNum')?.value || 0)),
      forcePeakVis: !!document.getElementById('stillForcePeakVis')?.checked,
      enableNodes: !!document.getElementById('stillEnableNodes')?.checked,
      enableFlows: !!document.getElementById('stillEnableFlows')?.checked,
      enablePayloads: !!document.getElementById('stillEnablePayloads')?.checked,
      enableGlows: !!document.getElementById('stillEnableGlows')?.checked,
      enableRipples: !!document.getElementById('stillEnableRipples')?.checked,
      enableCamera: !!document.getElementById('stillEnableCamera')?.checked,
      enableOptical: !!document.getElementById('stillEnableOptical')?.checked,
      enableFrame: !!document.getElementById('stillEnableFrame')?.checked
    };
  },

  async buildStillBlob(mimeType, forPreview = false) {
    const options = this.readExportOptionsFromDOM(forPreview);
    const cfg = this.buildStillRenderConfig(window.currentRenderState, options);

    const bakedSvg = this.bakeStaticSVGAtTime(
      cfg.rawSvg,
      cfg.snapSec,
      cfg.renderW,
      cfg.renderH,
      cfg.forcePeakVis,
      cfg.enableFlows,
      cfg.enablePayloads
    );
    const svgBlob = new Blob([bakedSvg], { type: 'image/svg+xml;charset=utf-8' });
    const blobUrl = URL.createObjectURL(svgBlob);

    try {
      const img = new Image();
      await new Promise((resolve, reject) => {
        img.onload = resolve;
        img.onerror = () => reject(new Error('Failed to rasterize baked SVG'));
        img.src = blobUrl;
      });

      const canvas = document.createElement('canvas');
      canvas.width = cfg.renderW;
      canvas.height = cfg.renderH;
      const ctx = canvas.getContext('2d');

      if (mimeType === 'image/jpeg' || !cfg.payloadState.camera.bgTransparent) {
        ctx.fillStyle = cfg.payloadState.camera.bgColor || '#0d1117';
        ctx.fillRect(0, 0, cfg.renderW, cfg.renderH);
      }

      ctx.drawImage(img, 0, 0, cfg.renderW, cfg.renderH);

      const outBlob = await new Promise((resolve, reject) => {
        canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('Canvas toBlob failed'))), mimeType, cfg.qual);
      });

      return {
        blob: outBlob,
        renderWidth: cfg.renderW,
        renderHeight: cfg.renderH,
        finalWidth: cfg.fullTargetW,
        finalHeight: cfg.fullTargetH,
        snapSec: cfg.snapSec
      };
    } finally {
      URL.revokeObjectURL(blobUrl);
    }
  },

  async renderPreview() {
    if (this.isGeneratingFinal) return;
    const placeholder = document.getElementById('stillPreviewPlaceholder');
    const previewImg = document.getElementById('stillPreviewImage');
    const previewMeta = document.getElementById('stillPreviewMeta');
    const fmt = document.getElementById('stillFormatSelect')?.value || 'png';
    const mime = fmt === 'jpeg' ? 'image/jpeg' : (fmt === 'webp' ? 'image/webp' : 'image/png');

    try {
      const startTime = performance.now();
      const res = await this.buildStillBlob(mime, true);

      if (this.cachedBlobUrl) URL.revokeObjectURL(this.cachedBlobUrl);
      this.cachedBlob = res.blob;
      this.cachedBlobUrl = URL.createObjectURL(res.blob);

      if (placeholder) placeholder.style.display = 'none';
      if (previewImg) {
        previewImg.src = this.cachedBlobUrl;
        previewImg.style.display = 'block';
      }

      const elapsed = (performance.now() - startTime).toFixed(0);
      const dpiMult = parseFloat(document.getElementById('stillDpiSelect')?.value || '1') || 1;
      const dpiEst = Math.round(96 * dpiMult);
      if (previewMeta) {
        previewMeta.textContent =
          'Screen Preview: ' + res.renderWidth + '×' + res.renderHeight + ' px (' + elapsed + ' ms) @ t=' + res.snapSec.toFixed(2) + 's' +
          '  •  Final Download Target: ' + res.finalWidth + '×' + res.finalHeight + ' px (~' + dpiEst + ' DPI)';
      }
    } catch (err) {
      if (placeholder) {
        placeholder.textContent = 'Still preview error: ' + err.message;
        placeholder.style.display = 'block';
      }
    }
  },

  setGeneratingState(active, titleText = '', subText = '') {
    this.isGeneratingFinal = active;
    const overlay = document.getElementById('stillGeneratingOverlay');
    const titleEl = document.getElementById('stillGeneratingTitle');
    const subEl = document.getElementById('stillGeneratingSub');
    const btnDown = document.getElementById('btnDownloadStillFinal');
    const btnRefresh = document.getElementById('btnStillRefreshPreview');
    const btnCloseBottom = document.getElementById('btnCloseStillBottom');

    if (overlay) overlay.style.display = active ? 'flex' : 'none';
    if (titleEl && titleText) titleEl.textContent = titleText;
    if (subEl && subText) subEl.textContent = subText;

    if (btnDown) {
      btnDown.disabled = active;
      if (active) {
        btnDown.textContent = '⏳ Generating your image...';
      } else {
        this.updateButtonLabel();
      }
    }
    if (btnRefresh) btnRefresh.disabled = active;
    if (btnCloseBottom) btnCloseBottom.disabled = active;
  },

  triggerDownload(url, filename) {
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
  },

  async download() {
    if (this.isGeneratingFinal) return;

    const fmt = document.getElementById('stillFormatSelect')?.value || 'png';
    const baseName = (document.getElementById('stillFilename')?.value || 'diagram_still').replace(/\.(png|webp|jpe?g)$/i, '');
    const outW = parseInt(document.getElementById('stillWidthInput')?.value, 10) || this.baseWidth;
    const outH = parseInt(document.getElementById('stillHeightInput')?.value, 10) || this.baseHeight;
    const previewMeta = document.getElementById('stillPreviewMeta');

    const list = fmt === 'all'
      ? [
          { ext: 'png', mime: 'image/png', label: 'PNG' },
          { ext: 'webp', mime: 'image/webp', label: 'WebP' },
          { ext: 'jpg', mime: 'image/jpeg', label: 'JPEG' }
        ]
      : [
          {
            ext: fmt === 'jpeg' ? 'jpg' : fmt,
            mime: fmt === 'jpeg' ? 'image/jpeg' : (fmt === 'webp' ? 'image/webp' : 'image/png'),
            label: fmt.toUpperCase()
          }
        ];

    try {
      this.setGeneratingState(
        true,
        '⏳ Generating your high-resolution image (' + outW + ' × ' + outH + ' px)...',
        'Rasterizing vector shapes, connectors, and effects at full print resolution.'
      );

      await new Promise((resolve) => requestAnimationFrame(() => setTimeout(resolve, 35)));

      const startTime = performance.now();

      for (let i = 0; i < list.length; i++) {
        const item = list[i];
        if (list.length > 1) {
          this.setGeneratingState(
            true,
            '⏳ Generating ' + item.label + ' (' + (i + 1) + ' of ' + list.length + ') at ' + outW + ' × ' + outH + ' px...',
            'Encoding high-resolution flat image...'
          );
          await new Promise((resolve) => requestAnimationFrame(() => setTimeout(resolve, 20)));
        }

        const res = await this.buildStillBlob(item.mime, false);
        const url = URL.createObjectURL(res.blob);
        const sizeKB = (res.blob.size / 1024).toFixed(1);
        const elapsed = ((performance.now() - startTime) / 1000).toFixed(2);

        if (previewMeta) {
          previewMeta.textContent =
            '✅ Generated Final ' + item.label + ': ' + res.finalWidth + '×' + res.finalHeight + ' px • ' + sizeKB + ' KB (' + elapsed + 's)';
        }

        this.triggerDownload(url, baseName + '.' + item.ext);
        setTimeout(() => URL.revokeObjectURL(url), 4000);
      }
    } catch (err) {
      if (window.AppCoordinator && typeof window.AppCoordinator.showNotification === 'function') {
        window.AppCoordinator.showNotification('Still image export failed: ' + err.message, 'error');
      } else {
        alert('Still image export failed: ' + err.message);
      }
    } finally {
      this.setGeneratingState(false);
    }
  }
};

document.addEventListener('DOMContentLoaded', () => {
  window.StillExportStudio.init();
});

window.openStillExportModal = () => window.StillExportStudio.open();
