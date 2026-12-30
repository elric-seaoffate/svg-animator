/**
 * stage23-authoring.js — Stage 23 Thin Browser Presentation Adapter
 *
 * Interactive Visual Design & Nested Component Authoring controls backed 100%
 * by the authoritative Go WebAssembly engine (AGENTS.md: Go Engine -> WASM Bridge
 * -> Thin JS Adapter -> Browser SVG Engine).
 *
 * Covers:
 *  - In-place editing of all 18 parametric primitive kinds (Primitive.Update)
 *  - Editable cubic Bézier anchors & smooth handles (Primitive.EditBezier)
 *  - Non-destructive 2D Boolean op switching (Primitive.UpdateBoolean)
 *  - SVG <clipPath> & <mask> pairing (Node.SetClipMask)
 *  - Active layout constraints & instance resizing (Component.SetLayoutAnchors / ResizeInstance)
 *  - True nested reusable component composition & overrides (Component.AttachChild / ApplyOverrides)
 *  - Component-local animation state controls (Component.DefineAnimationPreset / SetAnimationState)
 *  - Live Scene Theme Token Studio (Theme.Get / Set / UpdateTokens / BindObject / ApplyTokens)
 */
(function (global) {
  'use strict';

  const Stage23Authoring = {
    _initialized: false,

    init() {
      if (this._initialized) return;
      this._initialized = true;

      const bind = (id, fn) => {
        const el = typeof document !== 'undefined' ? document.getElementById(id) : null;
        if (el) el.addEventListener('click', fn);
      };

      bind('s23BtnUpdatePrimitive', () => this._updatePrimitiveFromForm());
      bind('s23BtnBezierAdd', () => this._bezierActionFromForm('add'));
      bind('s23BtnBezierUpdate', () => this._bezierActionFromForm('update'));
      bind('s23BtnBezierRemove', () => this._bezierActionFromForm('remove'));
      bind('s23BtnBezierToggleClosed', () => this._bezierActionFromForm('toggle_closed'));
      bind('s23BtnUpdateBoolean', () => this._updateBooleanFromForm());
      bind('s23BtnApplyClipMask', () => this._applyClipMaskFromForm());
      bind('s23BtnAttachChild', () => this._attachChildFromForm());
      bind('s23BtnSaveAnchors', () => this._saveAnchorsFromForm());
      bind('s23BtnResizeInstance', () => this._resizeInstanceFromForm());
      bind('s23BtnApplyOverrides', () => this._applyOverridesFromForm());
      bind('s23BtnSetAnimState', () => this._setAnimStateFromForm());
      bind('s23BtnApplyTheme', () => this._applyThemeFromForm());
      bind('s23BtnBindToken', () => this._bindTokenFromForm());
    },

    _dispatch(cmd, payload) {
      if (!global.EngineBridge || typeof global.EngineBridge.dispatch !== 'function') {
        return { error: 'EngineBridge unavailable' };
      }
      const res = global.EngineBridge.dispatch(cmd, payload || {});
      if (!res || !res.error) {
        this._sync();
      }
      return res;
    },

    _sync() {
      if (global.WorkflowStudio && typeof global.WorkflowStudio._syncFromEngineSnapshot === 'function') {
        global.WorkflowStudio._syncFromEngineSnapshot();
      }
    },

    _notify(msg, level) {
      if (global.WorkflowStudio && typeof global.WorkflowStudio._notify === 'function') {
        global.WorkflowStudio._notify(msg, level || 'info');
      }
    },

    // --- Authoritative Go/WASM Command Wrappers ---

    updatePrimitive(nodeId, patch) {
      return this._dispatch('Primitive.Update', Object.assign({ id: String(nodeId) }, patch || {}));
    },

    editBezier(nodeId, action, index, anchor, closed) {
      return this._dispatch('Primitive.EditBezier', {
        id: String(nodeId),
        action: String(action || 'update'),
        index: typeof index === 'number' ? index : -1,
        anchor: anchor || {},
        closed: !!closed
      });
    },

    updateBoolean(nodeId, op, nodeAId, nodeBId) {
      return this._dispatch('Primitive.UpdateBoolean', {
        id: String(nodeId),
        op: String(op || 'union'),
        nodeAId: nodeAId ? String(nodeAId) : '',
        nodeBId: nodeBId ? String(nodeBId) : ''
      });
    },

    setClipMask(nodeId, clipTargetId, maskTargetId, maskMode) {
      return this._dispatch('Node.SetClipMask', {
        id: String(nodeId),
        clipTargetId: clipTargetId ? String(clipTargetId) : '',
        maskTargetId: maskTargetId ? String(maskTargetId) : '',
        maskMode: maskMode || 'luminance'
      });
    },

    attachChildComponent(parentComp, childSlotSpec) {
      return this._dispatch('Component.AttachChild', {
        parent: String(parentComp),
        child: childSlotSpec
      });
    },

    setLayoutAnchors(componentKey, anchorsMap) {
      return this._dispatch('Component.SetLayoutAnchors', {
        component: String(componentKey),
        anchors: anchorsMap || {}
      });
    },

    resizeInstance(groupId, width, height) {
      return this._dispatch('Component.ResizeInstance', {
        groupId: String(groupId),
        width: Number(width),
        height: Number(height)
      });
    },

    applyInstanceOverrides(groupId, overrides) {
      return this._dispatch('Component.ApplyOverrides', {
        groupId: String(groupId),
        overrides: overrides || {}
      });
    },

    defineAnimationPreset(componentKey, preset) {
      return this._dispatch('Component.DefineAnimationPreset', {
        component: String(componentKey),
        preset: preset
      });
    },

    setAnimationState(groupId, stateName) {
      return this._dispatch('Component.SetAnimationState', {
        groupId: String(groupId),
        state: String(stateName)
      });
    },

    getTheme() {
      if (!global.EngineBridge || typeof global.EngineBridge.dispatch !== 'function') {
        return { error: 'EngineBridge unavailable' };
      }
      return global.EngineBridge.dispatch('Theme.Get', {});
    },

    setTheme(themeConfig, applyNow) {
      return this._dispatch('Theme.Set', { theme: themeConfig, applyNow: applyNow !== false });
    },

    updateThemeTokens(category, tokens, applyNow) {
      return this._dispatch('Theme.UpdateTokens', {
        category: category || 'palette',
        tokens: tokens || {},
        applyNow: applyNow !== false
      });
    },

    bindObjectThemeTokens(objType, objId, bindings) {
      return this._dispatch('Theme.BindObject', {
        type: String(objType || 'node'),
        id: String(objId),
        bindings: bindings || {}
      });
    },

    applyThemeTokens() {
      return this._dispatch('Theme.ApplyTokens', {});
    },

    // --- DOM Form Adapters ---

    _val(id, fallback) {
      const el = typeof document !== 'undefined' ? document.getElementById(id) : null;
      return el ? el.value : fallback;
    },

    _num(id, fallback) {
      const v = parseFloat(this._val(id, ''));
      return Number.isFinite(v) ? v : fallback;
    },

    _checked(id) {
      const el = typeof document !== 'undefined' ? document.getElementById(id) : null;
      return !!(el && el.checked);
    },

    _updatePrimitiveFromForm() {
      const id = this._val('s23PrimEditTarget', '').trim();
      if (!id) {
        this._notify('Enter target Primitive Node ID to edit', 'warning');
        return;
      }
      const kind = this._val('wfPrimKind', 'regular-polygon');
      const res = this.updatePrimitive(id, {
        width: this._num('wfPrimWidth', 160),
        height: this._num('wfPrimHeight', 160),
        fill: this._val('wfPrimFill', '#0f172a'),
        stroke: this._val('wfPrimStroke', '#38bdf8'),
        primitive: {
          kind,
          sides: Math.round(this._num('wfPrimSides', 6)),
          innerRatio: this._num('wfPrimInnerRatio', 0.55),
          cornerRadius: this._num('wfPrimCornerRadius', 6),
          chamferTL: this._num('wfPrimChamfer', 14),
          chamferTR: this._num('wfPrimChamfer', 14),
          chamferBR: this._num('wfPrimChamfer', 14),
          chamferBL: this._num('wfPrimChamfer', 14),
          projectionKind: this._val('wfPrimProjection', 'dodecahedron-2d')
        }
      });
      this._notify(res && res.node ? ('Updated primitive ' + res.node.id) : 'Primitive update failed', res && res.node ? 'success' : 'error');
    },

    _bezierActionFromForm(action) {
      const id = this._val('s23BezierTarget', '').trim();
      if (!id) {
        this._notify('Enter target Bézier Node ID', 'warning');
        return;
      }
      const idx = Math.round(this._num('s23BezierIndex', -1));
      const x = this._num('s23BezierX', 0);
      const y = this._num('s23BezierY', 0);
      const outX = this._num('s23BezierOutX', x + 20);
      const outY = this._num('s23BezierOutY', y);
      const smooth = this._checked('s23BezierSmooth');
      const closed = this._checked('s23BezierClosed');
      const res = this.editBezier(id, action, idx, { x, y, inX: x - (outX - x), inY: y - (outY - y), outX, outY, smooth }, closed);
      this._notify(res && res.node ? ('Bézier ' + action + ' applied to ' + res.node.id) : 'Bézier edit failed', res && res.node ? 'success' : 'error');
    },

    _updateBooleanFromForm() {
      const id = this._val('s23BoolEditTarget', '').trim();
      if (!id) {
        this._notify('Enter target Boolean Node ID', 'warning');
        return;
      }
      const op = this._val('wfBoolOp', 'difference');
      const a = this._val('wfBoolNodeA', '').trim();
      const b = this._val('wfBoolNodeB', '').trim();
      const res = this.updateBoolean(id, op, a, b);
      this._notify(res && res.node ? ('Updated Boolean ' + id + ' -> ' + op) : 'Boolean update failed', res && res.node ? 'success' : 'error');
    },

    _applyClipMaskFromForm() {
      const id = this._val('s23ClipMaskTarget', '').trim();
      if (!id) {
        this._notify('Enter target Node ID for Clip/Mask', 'warning');
        return;
      }
      const res = this.setClipMask(id, this._val('s23ClipSource', '').trim(), this._val('s23MaskSource', '').trim(), this._val('s23MaskMode', 'luminance'));
      this._notify(res && res.node ? ('Updated clip/mask on node ' + res.node.id) : 'Clip/Mask update failed', res && res.node ? 'success' : 'error');
    },

    _attachChildFromForm() {
      const parent = this._val('s23NestParent', '').trim();
      const slot = this._val('s23NestSlot', '').trim();
      const childRef = this._val('s23NestChild', '').trim();
      if (!parent || !slot || !childRef) {
        this._notify('Enter parent component, slot name, and child component', 'warning');
        return;
      }
      const res = this.attachChildComponent(parent, {
        slot,
        componentRef: childRef,
        x: this._num('s23NestX', 0),
        y: this._num('s23NestY', 0),
        width: this._num('s23NestW', 0),
        height: this._num('s23NestH', 0)
      });
      this._notify(res && res.component ? ('Attached child ' + childRef + ' into ' + parent) : 'Attach child failed', res && res.component ? 'success' : 'error');
    },

    _saveAnchorsFromForm() {
      const comp = this._val('s23AnchorComp', '').trim();
      const slot = this._val('s23AnchorSlot', '').trim();
      if (!comp || !slot) {
        this._notify('Enter component name and slot name', 'warning');
        return;
      }
      const margin = this._num('s23AnchorMargin', 16);
      const anchor = {
        slot,
        pinLeft: this._checked('s23AnchorPinLeft'),
        pinRight: this._checked('s23AnchorPinRight'),
        pinTop: this._checked('s23AnchorPinTop'),
        pinBottom: this._checked('s23AnchorPinBottom'),
        preserveSize: this._checked('s23AnchorPreserveSize'),
        marginLeft: margin,
        marginRight: margin,
        marginTop: margin,
        marginBottom: margin
      };
      const anchors = {};
      anchors[slot] = anchor;
      const res = this.setLayoutAnchors(comp, anchors);
      this._notify(res && res.component ? ('Saved layout anchor for ' + comp + '.' + slot) : 'Save anchors failed', res && res.component ? 'success' : 'error');
    },

    _resizeInstanceFromForm() {
      const gid = this._val('s23ResizeGroupId', '').trim();
      if (!gid) {
        this._notify('Enter Component Instance Group ID to resize', 'warning');
        return;
      }
      const res = this.resizeInstance(gid, this._num('s23ResizeW', 480), this._num('s23ResizeH', 200));
      this._notify(res && res.group ? ('Resized instance ' + gid) : 'Resize instance failed', res && res.group ? 'success' : 'error');
    },

    _applyOverridesFromForm() {
      const gid = this._val('s23OverrideGroupId', '').trim();
      const raw = this._val('s23OverrideJSON', '{}').trim();
      if (!gid) {
        this._notify('Enter Instance Group ID', 'warning');
        return;
      }
      let parsed = {};
      try {
        parsed = JSON.parse(raw || '{}');
      } catch (_e) {
        this._notify('Overrides must be valid JSON object', 'error');
        return;
      }
      const res = this.applyInstanceOverrides(gid, parsed);
      this._notify(res && res.group ? ('Applied overrides to ' + gid) : 'Apply overrides failed', res && res.group ? 'success' : 'error');
    },

    _setAnimStateFromForm() {
      const gid = this._val('s23AnimGroupId', '').trim();
      const state = this._val('s23AnimStateName', '').trim();
      if (!gid || !state) {
        this._notify('Enter Instance Group ID and animation state name', 'warning');
        return;
      }
      const res = this.setAnimationState(gid, state);
      this._notify(res && res.group ? ('Activated animation state "' + state + '" on ' + gid) : 'Set animation state failed', res && res.group ? 'success' : 'error');
    },

    _applyThemeFromForm() {
      const tokens = {
        bg: this._val('s23ThemeBg', '#050914'),
        panel: this._val('s23ThemePanel', '#0b132b'),
        accent: this._val('s23ThemeAccent', '#22d3ee'),
        warning: this._val('s23ThemeWarning', '#f59e0b'),
        critical: this._val('s23ThemeCritical', '#ef4444'),
        text: this._val('s23ThemeText', '#f8fafc')
      };
      const res = this.updateThemeTokens('palette', tokens, true);
      this._notify(res && res.theme ? ('Updated theme tokens (' + (res.updated || 0) + ' bound objects refreshed)') : 'Theme update failed', res && res.theme ? 'success' : 'error');
    },

    _bindTokenFromForm() {
      const typ = this._val('s23BindType', 'node');
      const id = this._val('s23BindObjId', '').trim();
      const prop = this._val('s23BindProp', 'stroke').trim();
      const tok = this._val('s23BindToken', '${theme.palette.accent}').trim();
      if (!id || !prop || !tok) {
        this._notify('Enter object ID, property, and ${theme.*} token', 'warning');
        return;
      }
      const bindings = {};
      bindings[prop] = tok;
      const res = this.bindObjectThemeTokens(typ, id, bindings);
      this._notify(res && !res.error ? ('Bound ' + typ + ' ' + id + '.' + prop + ' -> ' + tok) : 'Bind token failed', res && !res.error ? 'success' : 'error');
    },

    // --- Stage 25: Direct On-Canvas Bézier Anchor & Tangent Handle Overlay (Non-Invasive) ---

    clearBezierCanvasHandles() {
      if (typeof document === 'undefined') return;
      const existing = document.getElementById('s25BezierCanvasOverlay');
      if (existing && existing.parentNode) existing.parentNode.removeChild(existing);
    },

    renderBezierCanvasHandles(nodeId) {
      this.clearBezierCanvasHandles();
      if (typeof document === 'undefined' || !global.EngineBridge) return { rendered: 0 };
      const snapRes = global.EngineBridge.dispatch('Scene.GetState', {});
      const snap = (snapRes && (snapRes.snapshot || snapRes.state || snapRes)) || {};
      const nodes = snap.nodes || [];
      const node = nodes.find((n) => String(n.id) === String(nodeId));
      if (!node || !node.primitive || !Array.isArray(node.primitive.anchors) || node.primitive.anchors.length === 0) {
        return { rendered: 0 };
      }
      const cw = (snap.canvas && snap.canvas.width) || 1280;
      const ch = (snap.canvas && snap.canvas.height) || 720;
      const cx = ((node.x || 50) / 100) * cw;
      const cy = ((node.y || 50) / 100) * ch;
      const handles = node.primitive.anchors.map((a, idx) => ({
        index: idx,
        x: cx + (a.x || 0),
        y: cy + (a.y || 0),
        inX: cx + (a.inX || a.x || 0),
        inY: cy + (a.inY || a.y || 0),
        outX: cx + (a.outX || a.x || 0),
        outY: cy + (a.outY || a.y || 0),
        smooth: !!a.smooth
      }));

      const svg = document.querySelector('#previewBox svg') || document.getElementById('stageSvg');
      if (svg && typeof document.createElementNS === 'function') {
        const NS = 'http://www.w3.org/2000/svg';
        const g = document.createElementNS(NS, 'g');
        g.setAttribute('id', 's25BezierCanvasOverlay');
        g.setAttribute('data-bezier-node-id', String(node.id));
        handles.forEach((h) => {
          const line = document.createElementNS(NS, 'line');
          line.setAttribute('x1', String(h.x));
          line.setAttribute('y1', String(h.y));
          line.setAttribute('x2', String(h.outX));
          line.setAttribute('y2', String(h.outY));
          line.setAttribute('stroke', '#f59e0b');
          line.setAttribute('stroke-width', '1.5');
          line.setAttribute('stroke-dasharray', '3 2');
          g.appendChild(line);

          const anchorRect = document.createElementNS(NS, 'rect');
          anchorRect.setAttribute('x', String(h.x - 5));
          anchorRect.setAttribute('y', String(h.y - 5));
          anchorRect.setAttribute('width', '10');
          anchorRect.setAttribute('height', '10');
          anchorRect.setAttribute('fill', '#22d3ee');
          anchorRect.setAttribute('stroke', '#0f172a');
          anchorRect.setAttribute('stroke-width', '1.5');
          anchorRect.setAttribute('data-bezier-anchor', String(h.index));
          anchorRect.style.cursor = 'move';
          g.appendChild(anchorRect);

          const tanDot = document.createElementNS(NS, 'circle');
          tanDot.setAttribute('cx', String(h.outX));
          tanDot.setAttribute('cy', String(h.outY));
          tanDot.setAttribute('r', '4');
          tanDot.setAttribute('fill', '#f59e0b');
          tanDot.setAttribute('data-bezier-tangent', String(h.index));
          tanDot.style.cursor = 'pointer';
          g.appendChild(tanDot);
        });
        svg.appendChild(g);
      }
      return { rendered: handles.length, nodeId: String(node.id), handles };
    }
  };

  global.Stage23Authoring = Stage23Authoring;
  if (typeof document !== 'undefined' && document.readyState !== 'loading') {
    Stage23Authoring.init();
  } else if (typeof document !== 'undefined') {
    document.addEventListener('DOMContentLoaded', () => Stage23Authoring.init());
  }
})(typeof window !== 'undefined' ? window : globalThis);
