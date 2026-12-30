/**
 * workflow-studio.js — Stage 22 Thin Browser Presentation Adapter
 *
 * Connects Studio GUI to:
 *  - Go WASM Engine (Primitive.*, Assembly.*, Component.*Parametric*, Scene.CompileSVG)
 *  - Go HTTP Workflow Engine (/api/workflow/v1/*)
 *
 * Zero shadow geometry or execution logic in JavaScript — Go remains the single
 * authoritative engine per AGENTS.md.
 */
(function (global) {
  'use strict';

  const WorkflowStudio = {
    _initialized: false,
    _open: false,
    _activeTab: 'workflows',
    _activeProjectId: '',
    _activeRunId: '',
    _projects: [],
    _skills: [],

    init() {
      if (this._initialized) return;
      this._initialized = true;

      const btnOpen = document.getElementById('btnHeaderWorkflowStudio');
      if (btnOpen) {
        btnOpen.addEventListener('click', () => this.open());
      }
      const btnClose = document.getElementById('btnCloseWorkflowStudio');
      if (btnClose) {
        btnClose.addEventListener('click', () => this.close());
      }

      const tabs = document.querySelectorAll('#workflowStudioModal [data-wf-tab]');
      tabs.forEach((btn) => {
        btn.addEventListener('click', () => this.switchTab(btn.getAttribute('data-wf-tab')));
      });

      const bind = (id, fn) => {
        const el = document.getElementById(id);
        if (el) el.addEventListener('click', fn);
      };

      bind('wfBtnRefreshProjects', () => this.refreshProjects());
      bind('wfBtnRunProject', () => this.runActiveProject(false));
      bind('wfBtnRerunScope', () => this.runActiveProject(true));
      bind('wfBtnPauseRun', () => this.controlRun('pause'));
      bind('wfBtnResumeRun', () => this.controlRun('resume'));
      bind('wfBtnCancelRun', () => this.controlRun('cancel'));
      bind('wfBtnCreatePrimitive', () => this.createPrimitiveFromForm());
      bind('wfBtnComposeBoolean', () => this.composeBooleanFromForm());
      bind('wfBtnCompileDTSVG', () => this.previewDTSafeSVG());
      bind('wfBtnCreateToken', () => this.createScopedToken());
    },

    open(tab) {
      this._open = true;
      const modal = document.getElementById('workflowStudioModal');
      if (modal) modal.style.display = 'flex';
      this.switchTab(tab || this._activeTab || 'workflows');
      this.refreshProjects();
    },

    close() {
      this._open = false;
      const modal = document.getElementById('workflowStudioModal');
      if (modal) modal.style.display = 'none';
    },

    switchTab(tabId) {
      const allowed = ['workflows', 'orchestration', 'libraries', 'primitives', 'authoring', 'theme', 'components', 'tokens'];
      if (!allowed.includes(tabId)) return;
      this._activeTab = tabId;
      const buttons = document.querySelectorAll('#workflowStudioModal [data-wf-tab]');
      buttons.forEach((btn) => {
        const active = btn.getAttribute('data-wf-tab') === tabId;
        btn.classList.toggle('active', active);
      });
      allowed.forEach((id) => {
        const pane = document.getElementById('wfTabPane-' + id);
        if (pane) pane.style.display = id === tabId ? 'block' : 'none';
      });
      if (tabId === 'orchestration' && global.Stage24Orchestration) {
        global.Stage24Orchestration.refreshCheckpoints();
      } else if (tabId === 'libraries' && global.Stage24Orchestration) {
        global.Stage24Orchestration.refreshLibraries();
      }
    },

    _notify(msg, level) {
      if (global.AppCoordinator && typeof global.AppCoordinator.showNotification === 'function') {
        global.AppCoordinator.showNotification(msg, level || 'info');
      } else if (global.StudioNotification && typeof global.StudioNotification.show === 'function') {
        global.StudioNotification.show(msg, level || 'info');
      } else if (global.Notifications && typeof global.Notifications.show === 'function') {
        global.Notifications.show(msg, level || 'info');
      }
      const statusEl = document.getElementById('wfStudioStatus');
      if (statusEl) statusEl.textContent = msg;
    },

    _syncFromEngineSnapshot() {
      if (global.EngineBridge && typeof global.EngineBridge.dispatch === 'function') {
        const snapRes = global.EngineBridge.dispatch('Scene.GetState', {});
        if (snapRes && global.AppCoordinator && typeof global.AppCoordinator.applySnapshot === 'function') {
          global.AppCoordinator.applySnapshot(snapRes.snapshot || snapRes);
        }
      }
      if (typeof global.triggerRender === 'function') {
        global.triggerRender();
      }
    },

    // --- Go/WASM Parametric Primitive & 2D Boolean Dispatchers ---
    createPrimitive(spec, nodeOpts) {
      if (!global.EngineBridge || typeof global.EngineBridge.dispatch !== 'function') {
        return { error: 'EngineBridge unavailable' };
      }
      const opts = nodeOpts || {};
      const payload = {
        node: {
          name: opts.name || ('Primitive ' + (spec.kind || 'shape')),
          x: typeof opts.x === 'number' ? opts.x : 50,
          y: typeof opts.y === 'number' ? opts.y : 50,
          width: typeof opts.width === 'number' ? opts.width : 160,
          height: typeof opts.height === 'number' ? opts.height : 160,
          fill: opts.fill || '#0f172a',
          stroke: opts.stroke || '#38bdf8',
          strokeWidth: typeof opts.strokeWidth === 'number' ? opts.strokeWidth : 2.5,
          opacity: typeof opts.opacity === 'number' ? opts.opacity : 1.0,
          primitive: spec
        }
      };
      const res = global.EngineBridge.dispatch('Primitive.Create', payload);
      this._syncFromEngineSnapshot();
      return res;
    },

    composeBoolean(op, nodeAId, nodeBId, resultName) {
      if (!global.EngineBridge || typeof global.EngineBridge.dispatch !== 'function') {
        return { error: 'EngineBridge unavailable' };
      }
      const res = global.EngineBridge.dispatch('Primitive.ComposeBoolean', {
        op: op || 'union',
        nodeAId: String(nodeAId),
        nodeBId: String(nodeBId),
        resultName: resultName || ('Boolean ' + (op || 'union'))
      });
      this._syncFromEngineSnapshot();
      return res;
    },

    compileDTSafeSVG(options) {
      if (!global.EngineBridge || typeof global.EngineBridge.dispatch !== 'function') {
        return { error: 'EngineBridge unavailable' };
      }
      return global.EngineBridge.dispatch('Scene.CompileSVG', Object.assign({
        dtSafeMode: true,
        widgetIsolated: true,
        includeBgRect: true
      }, options || {}));
    },

    createPrimitiveFromForm() {
      const val = (id, fallback) => {
        const el = document.getElementById(id);
        return el ? el.value : fallback;
      };
      const num = (id, fallback) => {
        const v = parseFloat(val(id, ''));
        return Number.isFinite(v) ? v : fallback;
      };
      const kind = val('wfPrimKind', 'regular-polygon');
      const spec = {
        kind,
        sides: Math.round(num('wfPrimSides', 6)),
        innerRatio: num('wfPrimInnerRatio', 0.55),
        cornerRadius: num('wfPrimCornerRadius', 6),
        chamferTL: num('wfPrimChamfer', 14),
        chamferTR: num('wfPrimChamfer', 14),
        chamferBR: num('wfPrimChamfer', 14),
        chamferBL: num('wfPrimChamfer', 14),
        projectionKind: val('wfPrimProjection', 'dodecahedron-2d')
      };
      const res = this.createPrimitive(spec, {
        name: val('wfPrimName', '') || ('Prim-' + kind),
        width: num('wfPrimWidth', 160),
        height: num('wfPrimHeight', 160),
        fill: val('wfPrimFill', '#0f172a'),
        stroke: val('wfPrimStroke', '#38bdf8')
      });
      this._notify(res && res.node ? ('Created parametric primitive ' + res.node.id) : 'Primitive creation returned error', res && res.node ? 'success' : 'error');
    },

    composeBooleanFromForm() {
      const op = (document.getElementById('wfBoolOp') || {}).value || 'union';
      const a = (document.getElementById('wfBoolNodeA') || {}).value || '';
      const b = (document.getElementById('wfBoolNodeB') || {}).value || '';
      if (!a || !b) {
        this._notify('Enter both Operand A and Operand B Node IDs', 'warning');
        return;
      }
      const res = this.composeBoolean(op, a, b, 'Compound-' + op);
      this._notify(res && res.node ? ('Composed Boolean ' + op + ' -> ' + res.node.id) : 'Boolean composition failed', res && res.node ? 'success' : 'error');
    },

    previewDTSafeSVG() {
      const res = this.compileDTSafeSVG({});
      const out = document.getElementById('wfDTSVGPreviewOut');
      if (out) {
        out.value = (res && res.svg) ? res.svg : JSON.stringify(res || { error: 'no output' }, null, 2);
      }
      this._notify(res && res.svg ? ('Compiled DT-Safe SVG (' + res.svg.length + ' bytes)') : 'DT-Safe SVG compile failed', res && res.svg ? 'success' : 'error');
    },

    // --- Backend /api/workflow/v1/* Thin Presentation Callers ---
    async refreshProjects() {
      if (typeof fetch !== 'function') return;
      try {
        const resp = await fetch('/api/workflow/v1/projects');
        if (!resp.ok) return;
        const data = await resp.json();
        this._projects = Array.isArray(data.projects) ? data.projects : [];
        const sel = document.getElementById('wfProjectSelect');
        if (sel) {
          sel.innerHTML = '';
          this._projects.forEach((p) => {
            const opt = document.createElement('option');
            opt.value = p.projectId;
            opt.textContent = p.projectId + (p.hasMaster ? ' (master.yaml)' : '');
            sel.appendChild(opt);
          });
          if (!this._activeProjectId && this._projects.length > 0) {
            this._activeProjectId = this._projects[0].projectId;
          }
          if (this._activeProjectId) {
            sel.value = this._activeProjectId;
            await this.loadProjectDetails(this._activeProjectId);
          }
        }
      } catch (_err) {
        // Offline / harness mode
      }
    },

    async loadProjectDetails(projectId) {
      if (typeof fetch !== 'function' || !projectId) return;
      this._activeProjectId = projectId;
      try {
        const resp = await fetch('/api/workflow/v1/projects/' + encodeURIComponent(projectId));
        if (!resp.ok) return;
        const data = await resp.json();
        this.renderTaskTree(data.activeTasks || []);
        this.renderComponentList(data.components || []);
      } catch (_err) {
        // Offline safe
      }
    },

    renderTaskTree(activeTasks) {
      const container = document.getElementById('wfTaskTree');
      if (!container) return;
      container.innerHTML = '';
      if (!activeTasks.length) {
        container.textContent = 'No executed tasks recorded yet. Click Run Workflow to execute.';
        return;
      }
      activeTasks.forEach((t) => {
        const row = document.createElement('div');
        row.className = 'wf-tree-row';
        const safeStatus = String(t.status || 'pending').replace(/[^a-z0-9_-]/gi, '');
        const statusCls = t.stale ? 'wf-badge-stale' : ('wf-badge-' + (safeStatus || 'pending'));
        const keySpan = document.createElement('span');
        keySpan.className = 'wf-task-key';
        keySpan.textContent = String(t.taskKey || '');
        const badgeSpan = document.createElement('span');
        badgeSpan.className = 'wf-badge ' + statusCls;
        badgeSpan.textContent = (t.stale ? 'STALE' : (t.status || 'pending')) + ' v' + (t.version || 1);
        row.appendChild(keySpan);
        row.appendChild(badgeSpan);
        container.appendChild(row);
      });
    },

    renderComponentList(components) {
      const list = document.getElementById('wfComponentList');
      if (!list) return;
      list.innerHTML = '';
      if (!components.length) {
        list.textContent = 'No saved workspace parametric components yet.';
        return;
      }
      components.forEach((c) => {
        const row = document.createElement('div');
        row.className = 'wf-tree-row';
        row.textContent = (c.qualifiedName || c.name) + ' @ v' + (c.version || '1.0.0') + ' (' + ((c.componentParameters || []).length) + ' params)';
        list.appendChild(row);
      });
    },

    async runActiveProject(isRerun) {
      if (typeof fetch !== 'function') return;
      const sel = document.getElementById('wfProjectSelect');
      const pid = (sel && sel.value) || this._activeProjectId;
      if (!pid) {
        this._notify('Select a workflow project first', 'warning');
        return;
      }
      const scopeEl = document.getElementById('wfScopeInput');
      const scope = (scopeEl && scopeEl.value.trim()) || 'full';
      const endpoint = isRerun ? '/rerun' : '/execute';
      try {
        const resp = await fetch('/api/workflow/v1/projects/' + encodeURIComponent(pid) + endpoint, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ scope, approved: true, supersedeApproved: !!isRerun })
        });
        const data = await resp.json();
        this._activeRunId = (data && data.run && data.run.runId) || (data && data.runId) || '';
        this._notify(resp.ok ? ('Workflow ' + (isRerun ? 'rerun' : 'run') + ' completed (' + this._activeRunId + ')') : ('Workflow error: ' + (data.error || resp.status)), resp.ok ? 'success' : 'error');
        await this.loadProjectDetails(pid);
      } catch (err) {
        this._notify('Workflow request failed: ' + err.message, 'error');
      }
    },

    async controlRun(action) {
      if (typeof fetch !== 'function' || !this._activeRunId) return;
      await fetch('/api/workflow/v1/runs/' + encodeURIComponent(this._activeRunId) + '/' + action, { method: 'POST' });
      this._notify('Run ' + this._activeRunId + ': ' + action, 'info');
    },

    async createScopedToken() {
      if (typeof fetch !== 'function') return;
      const lbl = (document.getElementById('wfTokenLabel') || {}).value || 'external-ai-agent';
      try {
        const resp = await fetch('/api/workflow/v1/tokens', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ label: lbl })
        });
        const data = await resp.json();
        const out = document.getElementById('wfTokenOutput');
        if (out && data.token) {
          out.value = data.token;
        }
        this._notify(resp.ok ? 'Created scoped Bearer token (copy now — shown once)' : 'Token creation failed', resp.ok ? 'success' : 'error');
      } catch (err) {
        this._notify('Token creation error: ' + err.message, 'error');
      }
    }
  };

  global.WorkflowStudio = WorkflowStudio;
  if (typeof document !== 'undefined' && document.readyState !== 'loading') {
    WorkflowStudio.init();
  } else if (typeof document !== 'undefined') {
    document.addEventListener('DOMContentLoaded', () => WorkflowStudio.init());
  }
})(typeof window !== 'undefined' ? window : globalThis);
