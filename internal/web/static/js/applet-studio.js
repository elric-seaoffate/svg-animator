/**
 * applet-studio.js — Stage 34 Visual Applet Studio (Layer 1 UI Presentation Adapter)
 *
 * Dynamically discovers compiled Go applets from Go Engine (Applet.List / Applet.Get),
 * generates typed parameter forms purely from AppletManifest.Parameters, runs
 * non-mutating Go validation & isolated SVG previews (Applet.Validate / Applet.Preview),
 * and executes atomic scene creation / in-place updates (Applet.Invoke).
 *
 * Zero shadow geometry or execution logic in JavaScript — Go remains authoritative.
 */
(function (global) {
  'use strict';

  const HEX_COLOR_RE = /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$/;

  function toDisplayStr(v) {
    if (v === undefined || v === null) return '';
    return String(v);
  }

  function formatColorForPicker(hex) {
    const s = String(hex || '').trim();
    if (/^#[0-9a-fA-F]{6}$/.test(s)) return s;
    if (/^#[0-9a-fA-F]{3}$/.test(s)) {
      return '#' + s[1] + s[1] + s[2] + s[2] + s[3] + s[3];
    }
    if (/^#[0-9a-fA-F]{8}$/.test(s)) return s.slice(0, 7);
    return '#1e293b';
  }

  function extractErrorField(errMsg) {
    const s = String(errMsg || '');
    const m = s.match(/^[A-Z0-9_]+\s*\(([^)]+)\):/);
    if (m) return m[1].trim();
    return '';
  }

  const AppletStudio = {
    _initialized: false,
    _open: false,
    _catalog: [],
    _selectedAppletId: '',
    _selectedManifest: null,
    _mode: 'create', // 'create' | 'update'
    _editingGroupId: '',
    _editingInstanceName: '',
    _initialEditValues: {},
    _storedParamKeys: new Set(),
    _touchedFields: new Set(),
    _previewTimer: null,
    _lastPreview: null,
    _lastError: '',

    init() {
      if (this._initialized) return;
      this._initialized = true;

      const bindClick = (id, fn) => {
        const el = document.getElementById(id);
        if (el) el.addEventListener('click', fn);
      };

      bindClick('btnHeaderAppletStudio', () => this.open());
      bindClick('btnCloseAppletStudio', () => this.close());
      bindClick('btnAppletCancel', () => this.close());
      bindClick('btnRefreshApplets', () => this.refreshCatalog({ keepSelection: true }));
      bindClick('btnAppletNewMode', () => this.switchToCreateMode());
      bindClick('btnAppletValidate', () => this.runValidation({ showSuccess: true }));
      bindClick('btnAppletPreview', () => this.runPreview());
      bindClick('btnAppletApply', () => this.apply());
      bindClick('btnAppletCenterPlacement', () => {
        this._applyPlacementPreset(50, 50);
      });
      bindClick('btnAppletEnableResize', () => {
        const chk = document.getElementById('appletResizeCanvasChk');
        if (chk) chk.checked = true;
        this.runPreview();
      });

      const searchEl = document.getElementById('appletSearchInput');
      if (searchEl) {
        searchEl.addEventListener('input', () => this._renderCatalog());
      }
      const catEl = document.getElementById('appletCategoryFilter');
      if (catEl) {
        catEl.addEventListener('change', () => this._renderCatalog());
      }

      document.querySelectorAll('.applet-place-btn').forEach((btn) => {
        btn.addEventListener('click', () => {
          const px = Number(btn.getAttribute('data-place-x'));
          const py = Number(btn.getAttribute('data-place-y'));
          this._applyPlacementPreset(px, py);
        });
      });

      const modal = document.getElementById('appletStudioModal');
      if (modal) {
        modal.addEventListener('click', (e) => {
          if (e.target === modal) this.close();
        });
      }

      if (global.AppCoordinator && typeof global.AppCoordinator.on === 'function') {
        global.AppCoordinator.on('render:completed', () => {
          if (this._open) this._renderInstances();
        });
        global.AppCoordinator.on('selection:changed', () => {
          if (this._open) this._renderInstances();
        });
      }
    },

    open(options = {}) {
      this._open = true;
      const modal = document.getElementById('appletStudioModal');
      if (modal) modal.style.display = 'flex';
      this.refreshCatalog({ keepSelection: false, targetAppletId: options.appletId || '' });

      if (options.groupId) {
        this.openForGroup(options.groupId);
        return;
      }

      // If user already has an applet group selected on the canvas and didn't request a specific applet,
      // offer seamless editing of that existing instance right away.
      if (!options.forceCreate && !options.appletId && global.AppCoordinator && global.AppCoordinator.activeSelection) {
        const sel = global.AppCoordinator.activeSelection;
        if (sel.type === 'group' && sel.id) {
          const grp = typeof global.AppCoordinator.getGroup === 'function' ? global.AppCoordinator.getGroup(sel.id) : null;
          if (grp && grp.metadata && grp.metadata.appletId) {
            this.selectInstance(grp.id);
            return;
          }
        }
      }

      if ((this._mode === 'update' || !this._selectedAppletId) && this._catalog.length > 0) {
        this.selectApplet(this._selectedAppletId || this._catalog[0].id);
      } else if (this._catalog.length === 0) {
        this._mode = 'create';
        this._editingGroupId = '';
        this._editingInstanceName = '';
        this._storedParamsSnapshot = null;
        this._syncModeChrome();
      }
    },

    close() {
      this._open = false;
      if (this._previewTimer) {
        clearTimeout(this._previewTimer);
        this._previewTimer = null;
      }
      const modal = document.getElementById('appletStudioModal');
      if (modal) modal.style.display = 'none';
    },

    openForGroup(groupId) {
      this._open = true;
      const modal = document.getElementById('appletStudioModal');
      if (modal) modal.style.display = 'flex';
      this.refreshCatalog({ keepSelection: true });
      this.selectInstance(groupId);
    },

    _setStatus(msg, isError = false) {
      const el = document.getElementById('appletBrowserStatus');
      if (!el) return;
      el.textContent = msg;
      el.classList.toggle('is-error', Boolean(isError));
    },

    _showValidationError(msg, field = '') {
      const banner = document.getElementById('appletValidationBanner');
      document.querySelectorAll('#appletParamForm .applet-field').forEach((row) => {
        row.classList.remove('has-error');
        const errSlot = row.querySelector('.applet-field-error');
        if (errSlot) errSlot.textContent = '';
      });

      if (!msg) {
        if (banner) {
          banner.style.display = 'none';
          banner.textContent = '';
        }
        return;
      }

      const targetField = field || extractErrorField(msg);
      if (targetField) {
        const fieldRow = document.querySelector(`#appletParamForm .applet-field[data-applet-field="${targetField}"]`);
        if (fieldRow) {
          fieldRow.classList.add('has-error');
          const errSlot = fieldRow.querySelector('.applet-field-error');
          if (errSlot) errSlot.textContent = msg;
        }
      }
      if (banner) {
        banner.style.display = 'block';
        banner.textContent = msg;
      }
    },

    refreshCatalog(opts = {}) {
      this._showValidationError('');
      if (!global.EngineBridge || typeof global.EngineBridge.isReady !== 'function' || !global.EngineBridge.isReady()) {
        this._catalog = [];
        this._setStatus('Loading Go WASM Applet Engine... please wait a moment and click Refresh.', true);
        const listEl = document.getElementById('appletCatalogList');
        if (listEl) {
          listEl.innerHTML = '<div class="applet-empty-state">Go WASM engine is initialising...</div>';
        }
        this._renderInstances();
        return;
      }

      const res = global.EngineBridge.listApplets();
      if (!res || !Array.isArray(res.applets)) {
        const errMsg = (global.EngineBridge.getLastError && global.EngineBridge.getLastError()) || 'Failed to load registered Go applets.';
        this._catalog = [];
        this._setStatus('Error loading applets: ' + errMsg, true);
        const listEl = document.getElementById('appletCatalogList');
        if (listEl) {
          listEl.innerHTML = `<div class="applet-empty-state">${this._escapeHtml(errMsg)}</div>`;
        }
        this._renderInstances();
        return;
      }

      this._catalog = res.applets;
      this._populateCategories();
      this._renderCatalog();
      this._renderInstances();
      this._setStatus(`Loaded ${this._catalog.length} compiled Go applet(s). Active scene remains untouched during preview.`);

      if (opts.targetAppletId) {
        this.selectApplet(opts.targetAppletId);
      } else if (opts.keepSelection && this._selectedAppletId) {
        const stillExists = this._catalog.find((a) => a.id === this._selectedAppletId);
        if (stillExists) {
          this._selectedManifest = stillExists;
        }
      } else if (!this._selectedAppletId && this._catalog.length > 0) {
        this.selectApplet(this._catalog[0].id);
      }
    },

    _populateCategories() {
      const catEl = document.getElementById('appletCategoryFilter');
      if (!catEl) return;
      const prev = catEl.value;
      const cats = Array.from(new Set(this._catalog.map((a) => String(a.category || '').trim()).filter(Boolean))).sort();
      catEl.innerHTML = '<option value="">All Categories</option>';
      cats.forEach((c) => {
        const opt = document.createElement('option');
        opt.value = c;
        opt.textContent = c.charAt(0).toUpperCase() + c.slice(1);
        catEl.appendChild(opt);
      });
      if (prev && cats.includes(prev)) catEl.value = prev;
    },

    _escapeHtml(str) {
      return String(str || '')
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
    },

    _renderCatalog() {
      const listEl = document.getElementById('appletCatalogList');
      if (!listEl) return;
      if (!this._catalog.length) {
        listEl.innerHTML = '<div class="applet-empty-state">No compiled Go applets are registered in the engine.</div>';
        return;
      }

      const searchEl = document.getElementById('appletSearchInput');
      const catEl = document.getElementById('appletCategoryFilter');
      const q = searchEl ? String(searchEl.value || '').trim().toLowerCase() : '';
      const cat = catEl ? String(catEl.value || '').trim().toLowerCase() : '';

      const filtered = this._catalog.filter((a) => {
        if (cat && String(a.category || '').toLowerCase() !== cat) return false;
        if (!q) return true;
        const hay = `${a.id} ${a.name} ${a.category} ${a.description}`.toLowerCase();
        return hay.includes(q);
      });

      if (!filtered.length) {
        listEl.innerHTML = '<div class="applet-empty-state">No matching applets found for current filter.</div>';
        return;
      }

      listEl.innerHTML = '';
      filtered.forEach((a) => {
        const card = document.createElement('div');
        card.className = 'applet-card' + (this._selectedAppletId === a.id && this._mode === 'create' ? ' active' : '');
        card.setAttribute('data-applet-card', a.id);

        const caps = [];
        if (a.capabilities) {
          if (a.capabilities.supportsCreate) caps.push('Create');
          if (a.capabilities.supportsUpdate) caps.push('Update');
          if (a.capabilities.supportsAnimation) caps.push('Animated');
          if (a.capabilities.supportsDtSafe) caps.push('DT-Safe');
          if (a.capabilities.supportsWidgetExport) caps.push('Widget');
        }

        const capHtml = caps.map((c) => `<span class="applet-cap-pill">${this._escapeHtml(c)}</span>`).join('');
        card.innerHTML = `
          <div class="applet-card-title">
            <span>${this._escapeHtml(a.name || a.id)}</span>
            <span class="applet-status-mini">v${this._escapeHtml(a.version || '1.0.0')}</span>
          </div>
          <div class="applet-card-id">${this._escapeHtml(a.id)} · ${this._escapeHtml(a.category || 'general')}</div>
          <div class="applet-card-desc">${this._escapeHtml(a.description || '')}</div>
          <div class="applet-caps-row">${capHtml}</div>
        `;
        card.addEventListener('click', () => {
          this.selectApplet(a.id);
        });
        listEl.appendChild(card);
      });
    },

    _getSceneAppletGroups() {
      let groups = [];
      if (global.EngineBridge && typeof global.EngineBridge.listGroups === 'function' && global.EngineBridge.isReady()) {
        groups = global.EngineBridge.listGroups() || [];
      } else if (global.AppCoordinator && typeof global.AppCoordinator.getAllGroups === 'function') {
        groups = global.AppCoordinator.getAllGroups() || [];
      }
      return groups.filter((g) => g && g.metadata && typeof g.metadata === 'object' && g.metadata.appletId !== undefined && String(g.metadata.appletId || '').trim() !== '');
    },

    _renderInstances() {
      const listEl = document.getElementById('appletInstancesList');
      if (!listEl) return;
      const instances = this._getSceneAppletGroups();
      if (!instances.length) {
        listEl.innerHTML = '<div class="applet-empty-state">No applet instances in current scene yet. Create one using the catalog above.</div>';
        return;
      }

      listEl.innerHTML = '';
      instances.forEach((g) => {
        const meta = g.metadata || {};
        const aid = String(meta.appletId || '').trim();
        const instName = String(meta.appletInstance || g.name || g.id);
        const statusLabel = String(meta.statusLabel || 'READY');
        const registered = this._catalog.some((a) => a.id === aid);

        const row = document.createElement('div');
        row.className = 'applet-instance-row' +
          (this._mode === 'update' && this._editingGroupId === g.id ? ' active' : '') +
          (!registered ? ' is-stale' : '');
        row.setAttribute('data-applet-instance-group', g.id);
        row.innerHTML = `
          <div style="min-width: 0;">
            <div style="font-size: 0.8rem; font-weight: 600; color: #f0f6fc; white-space: nowrap; overflow: hidden; text-overflow: ellipsis;">${this._escapeHtml(instName)}</div>
            <div style="font-size: 0.7rem; color: ${registered ? '#79c0ff' : '#ff7b72'}; font-family: monospace;">${this._escapeHtml(aid)}${registered ? '' : ' (missing)'}</div>
          </div>
          <span class="applet-status-mini">${this._escapeHtml(registered ? statusLabel : 'STALE')}</span>
        `;
        row.addEventListener('click', () => {
          if (global.AppCoordinator) {
            if (typeof global.AppCoordinator.selectGroup === 'function') {
              global.AppCoordinator.selectGroup(g.id);
            } else if (typeof global.AppCoordinator.selectObject === 'function') {
              global.AppCoordinator.selectObject('group', g.id);
            }
          }
          this.selectInstance(g.id);
        });
        listEl.appendChild(row);
      });
    },

    switchToCreateMode() {
      const aid = this._selectedAppletId || (this._catalog[0] && this._catalog[0].id) || '';
      if (aid) {
        this.selectApplet(aid);
      }
    },

    selectApplet(appletId, options = {}) {
      const manifestRes = (global.EngineBridge && typeof global.EngineBridge.getApplet === 'function')
        ? global.EngineBridge.getApplet(appletId)
        : null;
      const manifest = (manifestRes && manifestRes.applet) || this._catalog.find((a) => a.id === appletId) || null;
      if (!manifest) {
        this._setStatus(`Compiled Go applet "${appletId}" is not registered.`, true);
        this._showValidationError(`Unknown applet "${appletId}". Select a registered applet from the left browser.`);
        return;
      }

      this._mode = options.mode === 'update' ? 'update' : 'create';
      this._editingGroupId = options.groupId || '';
      this._editingInstanceName = options.instanceName || '';
      this._storedParamsSnapshot = (options.storedParams && typeof options.storedParams === 'object') ? Object.assign({}, options.storedParams) : null;
      this._selectedAppletId = manifest.id;
      this._selectedManifest = manifest;
      this._touchedFields = new Set();
      this._initialEditValues = {};
      this._storedParamKeys = new Set();

      const instInput = document.getElementById('appletInstanceNameInput');
      if (instInput) {
        if (this._mode === 'update') {
          instInput.value = this._editingInstanceName;
          instInput.disabled = true;
        } else {
          instInput.disabled = false;
          instInput.value = '';
        }
      }

      this._syncModeChrome();
      this._renderSelectedHeader(manifest);
      this._renderForm(manifest, options.storedParams || null);
      this._renderCatalog();
      this._renderInstances();
      this._showValidationError('');

      if (!options.skipPreview) {
        this.runPreview();
      }
    },

    selectInstance(groupId) {
      let grp = null;
      if (global.EngineBridge && typeof global.EngineBridge.getGroup === 'function' && global.EngineBridge.isReady()) {
        grp = global.EngineBridge.getGroup(groupId);
      } else if (global.AppCoordinator && typeof global.AppCoordinator.getGroup === 'function') {
        grp = global.AppCoordinator.getGroup(groupId);
      }

      if (!grp || !grp.metadata || typeof grp.metadata !== 'object' || !grp.metadata.appletId) {
        this._setStatus(`Group "${groupId}" does not contain valid applet metadata.`, true);
        this._showValidationError(`Selected group "${groupId}" has no valid applet metadata.`);
        return;
      }

      const meta = grp.metadata;
      const aid = String(meta.appletId || '').trim();
      const instName = String(meta.appletInstance || grp.name || grp.id).trim();
      let storedParams = null;
      let metadataWarning = '';
      if (meta.appletParams && typeof meta.appletParams === 'object' && !Array.isArray(meta.appletParams)) {
        storedParams = Object.assign({}, meta.appletParams);
      } else {
        metadataWarning = 'Warning: stored appletParams metadata on this group was missing or invalid; showing manifest defaults.';
      }

      const regManifest = this._catalog.find((a) => a.id === aid);
      if (!regManifest) {
        this._mode = 'update';
        this._editingGroupId = grp.id;
        this._editingInstanceName = instName;
        this._selectedAppletId = aid;
        this._selectedManifest = null;
        this._syncModeChrome();
        this._renderInstances();
        const formEl = document.getElementById('appletParamForm');
        if (formEl) {
          formEl.innerHTML = `<div class="applet-empty-state">Compiled applet <code>${this._escapeHtml(aid)}</code> is unavailable or unregistered. Existing group objects remain safe and editable through standard Studio controls.</div>`;
        }
        this._renderPreviewEmpty(`Unavailable applet "${aid}"`);
        this._setStatus(`Stale applet metadata on group "${grp.name || grp.id}": unknown applet "${aid}".`, true);
        this._showValidationError(`Cannot regenerate group "${grp.name || grp.id}": applet "${aid}" is not registered in this Go engine build.`);
        return;
      }

      this.selectApplet(aid, {
        mode: 'update',
        groupId: grp.id,
        instanceName: instName,
        storedParams: storedParams,
      });

      if (metadataWarning) {
        this._setStatus(metadataWarning, true);
      } else {
        this._setStatus(`Editing existing "${instName}" (${aid}, group ${grp.id}). Omitted parameters are preserved.`);
      }
    },

    _syncModeChrome() {
      const isEdit = this._mode === 'update';
      const badge = document.getElementById('appletModeBadge');
      if (badge) {
        badge.textContent = isEdit ? `Editing Existing: ${this._editingInstanceName}` : 'Create New Instance';
        badge.className = 'applet-mode-pill ' + (isEdit ? 'mode-edit' : 'mode-create');
      }
      const notice = document.getElementById('appletUpdateNotice');
      if (notice) notice.style.display = isEdit ? 'block' : 'none';

      const applyBtn = document.getElementById('btnAppletApply');
      if (applyBtn) {
        applyBtn.textContent = isEdit ? '🔄 Update Applet' : '✨ Create Applet';
        applyBtn.disabled = !this._selectedManifest;
      }
    },

    _renderSelectedHeader(manifest) {
      const tEl = document.getElementById('appletSelectedTitle');
      const mEl = document.getElementById('appletSelectedMeta');
      const dEl = document.getElementById('appletSelectedDesc');
      if (tEl) tEl.textContent = manifest ? `${manifest.name || manifest.id}` : 'Select an applet';
      if (mEl) {
        mEl.textContent = manifest
          ? `ID: ${manifest.id} · Version: ${manifest.version || '1.0.0'} · Category: ${manifest.category || 'general'} · Schema ${manifest.schemaVersion || '1.0.0'}`
          : '';
      }
      if (dEl) dEl.textContent = manifest ? (manifest.description || '') : '';
    },

    _renderForm(manifest, storedParams) {
      const formEl = document.getElementById('appletParamForm');
      if (!formEl) return;
      const specs = Array.isArray(manifest && manifest.parameters) ? manifest.parameters : [];
      if (!specs.length) {
        formEl.innerHTML = '<div class="applet-empty-state">This applet declares no configurable input parameters.</div>';
        return;
      }

      formEl.innerHTML = '';
      this._initialEditValues = {};
      this._storedParamKeys = new Set(storedParams ? Object.keys(storedParams) : []);

      specs.forEach((ps) => {
        const hasStored = storedParams && Object.prototype.hasOwnProperty.call(storedParams, ps.name) && storedParams[ps.name] !== null && storedParams[ps.name] !== undefined;
        let initialVal = hasStored ? storedParams[ps.name] : (ps.default !== undefined && ps.default !== null ? ps.default : '');
        if (ps.type === 'boolean') {
          initialVal = hasStored ? Boolean(storedParams[ps.name]) : Boolean(ps.default);
        }

        const row = document.createElement('div');
        row.className = 'applet-field';
        row.setAttribute('data-applet-field', ps.name);

        const head = document.createElement('div');
        head.className = 'applet-field-head';
        const label = document.createElement('label');
        label.className = 'applet-field-label';
        label.setAttribute('for', 'appletParam-' + ps.name);
        label.textContent = (ps.label || ps.name) + (ps.required ? ' *' : '');
        head.appendChild(label);

        const metaBadge = document.createElement('span');
        metaBadge.className = 'applet-field-unit';
        const boundsParts = [];
        if (ps.unit) boundsParts.push(ps.unit);
        if (ps.min !== undefined && ps.max !== undefined) boundsParts.push(`${ps.min}..${ps.max}`);
        metaBadge.textContent = boundsParts.join(' · ') || ps.type;
        head.appendChild(metaBadge);
        row.appendChild(head);

        const inputRow = document.createElement('div');
        inputRow.className = 'applet-field-input-row';

        const scheduleAutoPreview = () => {
          this._touchedFields.add(ps.name);
          const autoChk = document.getElementById('appletAutoPreviewChk');
          if (autoChk && autoChk.checked) {
            if (this._previewTimer) clearTimeout(this._previewTimer);
            this._previewTimer = setTimeout(() => this.runPreview(), 220);
          }
        };

        if (ps.type === 'boolean') {
          const chk = document.createElement('input');
          chk.type = 'checkbox';
          chk.id = 'appletParam-' + ps.name;
          chk.setAttribute('data-applet-param', ps.name);
          chk.checked = Boolean(initialVal);
          this._initialEditValues[ps.name] = Boolean(initialVal);
          chk.addEventListener('change', scheduleAutoPreview);

          const chkTxt = document.createElement('span');
          chkTxt.style.fontSize = '0.78rem';
          chkTxt.style.color = '#c9d1d9';
          chkTxt.textContent = chk.checked ? 'Enabled' : 'Disabled';
          chk.addEventListener('change', () => {
            chkTxt.textContent = chk.checked ? 'Enabled' : 'Disabled';
          });
          inputRow.appendChild(chk);
          inputRow.appendChild(chkTxt);
        } else if (ps.type === 'enum') {
          const sel = document.createElement('select');
          sel.id = 'appletParam-' + ps.name;
          sel.className = 'applet-select';
          sel.style.maxWidth = 'none';
          sel.setAttribute('data-applet-param', ps.name);
          const opts = Array.isArray(ps.enum) ? ps.enum : [];
          opts.forEach((o) => {
            const opt = document.createElement('option');
            opt.value = o;
            opt.textContent = o;
            sel.appendChild(opt);
          });
          const strInit = toDisplayStr(initialVal);
          if (strInit && opts.includes(strInit)) sel.value = strInit;
          this._initialEditValues[ps.name] = sel.value;
          sel.addEventListener('change', scheduleAutoPreview);
          inputRow.appendChild(sel);
        } else if (ps.type === 'color') {
          const hexInit = toDisplayStr(initialVal).trim();
          const swatch = document.createElement('input');
          swatch.type = 'color';
          swatch.className = 'applet-color-swatch';
          swatch.value = formatColorForPicker(hexInit);
          swatch.title = 'Pick hex colour override';

          const txt = document.createElement('input');
          txt.type = 'text';
          txt.id = 'appletParam-' + ps.name;
          txt.className = 'applet-input';
          txt.placeholder = 'Theme default (empty) or #RRGGBB';
          txt.setAttribute('data-applet-param', ps.name);
          txt.value = hexInit;
          this._initialEditValues[ps.name] = hexInit;

          const clearBtn = document.createElement('button');
          clearBtn.type = 'button';
          clearBtn.className = 'mini-panel-btn';
          clearBtn.textContent = 'Clear';
          clearBtn.title = 'Clear colour override and use theme default';

          swatch.addEventListener('input', () => {
            txt.value = swatch.value.toLowerCase();
            scheduleAutoPreview();
          });
          txt.addEventListener('input', () => {
            const v = String(txt.value || '').trim();
            if (HEX_COLOR_RE.test(v)) swatch.value = formatColorForPicker(v);
            scheduleAutoPreview();
          });
          clearBtn.addEventListener('click', () => {
            txt.value = '';
            swatch.value = '#1e293b';
            scheduleAutoPreview();
          });

          inputRow.appendChild(swatch);
          inputRow.appendChild(txt);
          inputRow.appendChild(clearBtn);
        } else if (ps.type === 'number' || ps.type === 'integer') {
          const numStr = toDisplayStr(initialVal);
          this._initialEditValues[ps.name] = numStr;
          const stepVal = ps.step !== undefined ? ps.step : (ps.type === 'integer' ? 1 : 0.5);

          const numInput = document.createElement('input');
          numInput.type = 'number';
          numInput.id = 'appletParam-' + ps.name;
          numInput.className = 'applet-input';
          numInput.setAttribute('data-applet-param', ps.name);
          if (ps.min !== undefined) numInput.min = String(ps.min);
          if (ps.max !== undefined) numInput.max = String(ps.max);
          numInput.step = String(stepVal);
          numInput.value = numStr;

          if (ps.min !== undefined && ps.max !== undefined) {
            const range = document.createElement('input');
            range.type = 'range';
            range.min = String(ps.min);
            range.max = String(ps.max);
            range.step = String(stepVal);
            if (numStr !== '') range.value = numStr;

            range.addEventListener('input', () => {
              numInput.value = range.value;
              scheduleAutoPreview();
            });
            numInput.addEventListener('input', () => {
              if (numInput.value !== '' && !isNaN(Number(numInput.value))) {
                range.value = numInput.value;
              }
              scheduleAutoPreview();
            });
            inputRow.appendChild(range);
          } else {
            numInput.addEventListener('input', scheduleAutoPreview);
          }
          inputRow.appendChild(numInput);
        } else {
          const strInit = toDisplayStr(initialVal);
          this._initialEditValues[ps.name] = strInit;
          const txt = document.createElement('input');
          txt.type = 'text';
          txt.id = 'appletParam-' + ps.name;
          txt.className = 'applet-input';
          txt.setAttribute('data-applet-param', ps.name);
          txt.value = strInit;
          if (ps.default !== undefined && ps.default !== null && String(ps.default) !== '') {
            txt.placeholder = String(ps.default);
          }
          txt.addEventListener('input', scheduleAutoPreview);
          inputRow.appendChild(txt);
        }

        row.appendChild(inputRow);
        if (ps.description) {
          const desc = document.createElement('div');
          desc.className = 'applet-field-desc';
          desc.textContent = ps.description;
          row.appendChild(desc);
        }
        const errSlot = document.createElement('div');
        errSlot.className = 'applet-field-error';
        errSlot.setAttribute('data-applet-error-for', ps.name);
        row.appendChild(errSlot);

        formEl.appendChild(row);
      });
    },

    _applyPlacementPreset(xPct, yPct) {
      const setNumField = (name, val) => {
        const el = document.querySelector(`#appletParamForm [data-applet-param="${name}"]`);
        if (!el) return;
        el.value = String(val);
        this._touchedFields.add(name);
        el.dispatchEvent(new Event('input', { bubbles: true }));
      };
      setNumField('x', xPct);
      setNumField('y', yPct);
    },

    _collectParamsForGo() {
      const manifest = this._selectedManifest;
      if (!manifest || !Array.isArray(manifest.parameters)) return {};
      const out = {};

      manifest.parameters.forEach((ps) => {
        const el = document.querySelector(`#appletParamForm [data-applet-param="${ps.name}"]`);
        if (!el) return;

        let curVal;
        if (ps.type === 'boolean') {
          curVal = Boolean(el.checked);
        } else {
          curVal = String(el.value || '');
        }

        const initVal = this._initialEditValues[ps.name];
        const modified = this._touchedFields.has(ps.name) || curVal !== initVal;

        if (this._mode === 'update' && !modified) {
          // Omit untouched parameters during Update so Go SceneParamPreparer preserves prior scene metadata cleanly.
          return;
        }

        if (ps.type === 'boolean') {
          out[ps.name] = curVal;
        } else if (ps.type === 'number' || ps.type === 'integer') {
          const trimmed = curVal.trim();
          if (trimmed === '') {
            if (ps.required || modified) {
              out[ps.name] = '';
            }
            return;
          }
          const num = Number(trimmed);
          out[ps.name] = Number.isFinite(num) ? (ps.type === 'integer' ? Math.trunc(num) : num) : trimmed;
        } else if (ps.type === 'color') {
          const trimmed = curVal.trim();
          if (trimmed === '' && this._mode === 'create' && !ps.required) {
            return;
          }
          out[ps.name] = trimmed;
        } else {
          const trimmed = curVal.trim();
          if (trimmed === '' && this._mode === 'create' && !ps.required && (ps.default === undefined || ps.default === '')) {
            return;
          }
          out[ps.name] = trimmed;
        }
      });

      return out;
    },

    _renderPreviewEmpty(msg) {
      const stage = document.getElementById('appletPreviewSvgStage');
      if (stage) {
        stage.innerHTML = `<div class="applet-empty-state">${this._escapeHtml(msg || 'No preview available')}</div>`;
      }
      const metaEl = document.getElementById('appletPreviewMeta');
      if (metaEl) metaEl.textContent = '';
      const pill = document.getElementById('appletPreviewStatusPill');
      if (pill) pill.textContent = 'NONE';
      const warnBox = document.getElementById('appletPreviewPlacementWarning');
      if (warnBox) warnBox.style.display = 'none';
    },

    _renderPreviewResult(prev) {
      this._lastPreview = prev;
      const stage = document.getElementById('appletPreviewSvgStage');
      if (stage) {
        stage.innerHTML = '';
        if (prev && prev.svg) {
          try {
            const parser = new DOMParser();
            const doc = parser.parseFromString(prev.svg, 'image/svg+xml');
            const svgEl = doc && doc.documentElement;
            if (svgEl && svgEl.nodeName.toLowerCase() === 'svg' && !svgEl.querySelector('parsererror')) {
              svgEl.querySelectorAll('script, foreignObject, iframe, object, embed').forEach((bad) => bad.remove());
              [svgEl].concat(Array.from(svgEl.querySelectorAll('*'))).forEach((el) => {
                if (!el.attributes) return;
                Array.from(el.attributes).forEach((attr) => {
                  const n = String(attr.name || '').toLowerCase();
                  const v = String(attr.value || '').trim();
                  if (n.startsWith('on') || ((n === 'href' || n === 'xlink:href' || n === 'src') && /^\s*(?:javascript|vbscript|data\s*:\s*text\/html)/i.test(v))) {
                    el.removeAttribute(attr.name);
                  }
                });
              });
              stage.appendChild(document.importNode(svgEl, true));
            } else {
              stage.innerHTML = '<div class="applet-empty-state">Preview SVG could not be parsed.</div>';
            }
          } catch (_) {
            stage.innerHTML = '<div class="applet-empty-state">Preview SVG parse error.</div>';
          }
        } else {
          stage.innerHTML = '<div class="applet-empty-state">No SVG returned by Go preview.</div>';
        }
      }

      const outputs = (prev && prev.result && prev.result.outputs) || {};
      const statusLabel = outputs.statusLabel || 'READY';
      const activeColor = outputs.activeColor || '#38bdf8';

      const pill = document.getElementById('appletPreviewStatusPill');
      if (pill) {
        pill.textContent = String(statusLabel);
        pill.style.color = activeColor;
        pill.style.border = `1px solid ${activeColor}`;
      }

      const metaEl = document.getElementById('appletPreviewMeta');
      if (metaEl && prev) {
        metaEl.innerHTML = `
          <span>Canvas: <strong>${Math.round(prev.canvasWidth || 0)} × ${Math.round(prev.canvasHeight || 0)}</strong></span>
          <span>Status: <strong style="color:${this._escapeHtml(activeColor)};">${this._escapeHtml(statusLabel)}</strong></span>
          <span>SHA: <code>${this._escapeHtml(String(prev.svgSha256 || '').slice(0, 10))}</code></span>
        `;
      }

      const warnBox = document.getElementById('appletPreviewPlacementWarning');
      const warnTxt = document.getElementById('appletPreviewWarningText');
      if (warnBox) {
        if (prev && prev.offCanvas) {
          warnBox.style.display = 'block';
          if (warnTxt) {
            warnTxt.textContent = (Array.isArray(prev.warnings) && prev.warnings.join(' ')) ||
              'Placement extends outside canvas boundaries.';
          }
        } else {
          warnBox.style.display = 'none';
        }
      }
    },

    runValidation(opts = {}) {
      if (!this._selectedManifest || !global.EngineBridge || !global.EngineBridge.isReady()) {
        return { valid: false, error: 'Engine not ready or no applet selected.' };
      }

      const partialParams = this._collectParamsForGo();
      const params = (this._mode === 'update' && this._storedParamsSnapshot)
        ? Object.assign({}, this._storedParamsSnapshot, partialParams)
        : partialParams;
      const res = global.EngineBridge.validateApplet(this._selectedAppletId, params);
      if (!res || !res.valid) {
        const errMsg = (global.EngineBridge.getLastError && global.EngineBridge.getLastError()) || 'Parameter validation failed.';
        this._showValidationError(errMsg);
        this._setStatus('Validation error: ' + errMsg, true);
        return { valid: false, error: errMsg };
      }
      this._showValidationError('');
      if (opts.showSuccess) {
        this._setStatus(`Parameters validated cleanly by Go engine for ${this._selectedAppletId}.`);
      }
      return { valid: true, normalizedParams: res.normalizedParams };
    },

    runPreview() {
      if (!this._selectedManifest) return null;
      if (!global.EngineBridge || !global.EngineBridge.isReady()) {
        this._setStatus('Go WASM engine not ready yet for preview.', true);
        return null;
      }

      const instInput = document.getElementById('appletInstanceNameInput');
      const resizeChk = document.getElementById('appletResizeCanvasChk');
      const dtChk = document.getElementById('appletDtSafeChk');
      const params = this._collectParamsForGo();

      const req = {
        appletId: this._selectedAppletId,
        mode: this._mode,
        instanceName: this._mode === 'update'
          ? this._editingInstanceName
          : (instInput ? String(instInput.value || '').trim() : ''),
        params: params,
        resizeCanvas: resizeChk ? Boolean(resizeChk.checked) : false,
        dtSafe: dtChk ? Boolean(dtChk.checked) : false,
      };

      const prev = global.EngineBridge.previewApplet(req);
      if (!prev || !prev.svg) {
        const errMsg = (global.EngineBridge.getLastError && global.EngineBridge.getLastError()) || 'Go preview failed.';
        this._showValidationError(errMsg);
        this._setStatus('Preview error: ' + errMsg, true);
        return null;
      }

      this._showValidationError('');
      this._renderPreviewResult(prev);
      this._setStatus(`Preview rendered by Go in isolated temporary scene (active scene untouched).`);
      return prev;
    },

    apply() {
      if (!this._selectedManifest) return null;
      if (!global.EngineBridge || !global.EngineBridge.isReady()) {
        this._setStatus('Cannot apply applet: Go WASM engine not ready.', true);
        return null;
      }

      const instInput = document.getElementById('appletInstanceNameInput');
      const resizeChk = document.getElementById('appletResizeCanvasChk');
      const dtChk = document.getElementById('appletDtSafeChk');
      const params = this._collectParamsForGo();

      // Authoritative Go validation gate first
      const valRes = this.runValidation({ showSuccess: false });
      if (!valRes.valid) return null;

      const req = {
        appletId: this._selectedAppletId,
        mode: this._mode,
        instanceName: this._mode === 'update'
          ? this._editingInstanceName
          : (instInput ? String(instInput.value || '').trim() : ''),
        params: params,
        resizeCanvas: resizeChk ? Boolean(resizeChk.checked) : false,
        dtSafe: dtChk ? Boolean(dtChk.checked) : false,
        compileSvg: false,
      };

      const res = global.EngineBridge.invokeApplet(req);
      if (!res || !res.result || !res.snapshot) {
        const errMsg = (global.EngineBridge.getLastError && global.EngineBridge.getLastError()) || 'Go applet invocation failed.';
        this._showValidationError(errMsg);
        this._setStatus('Apply failed: ' + errMsg, true);
        return null;
      }

      this._showValidationError('');
      if (global.AppCoordinator && typeof global.AppCoordinator.syncFromGoSnapshot === 'function') {
        global.AppCoordinator.syncFromGoSnapshot(res.snapshot);
      }

      const grpId = res.result.groupId;
      if (grpId && global.AppCoordinator) {
        if (typeof global.AppCoordinator.selectGroup === 'function') {
          global.AppCoordinator.selectGroup(grpId);
        } else if (typeof global.AppCoordinator.selectObject === 'function') {
          global.AppCoordinator.selectObject('group', grpId);
        }
      }
      if (grpId && global.FloatingContextEditor && typeof global.FloatingContextEditor.openFor === 'function') {
        global.FloatingContextEditor.openFor('group', grpId, { resetPosition: true });
      }

      const opWord = res.result.operation === 'updated' ? 'Updated' : 'Created';
      const labelTxt = (res.result.outputs && res.result.outputs.statusLabel) ? ` (${res.result.outputs.statusLabel})` : '';
      const toastMsg = `${opWord} ${this._selectedAppletId} "${res.result.instanceName}"${labelTxt}.`;
      if (global.AppCoordinator && typeof global.AppCoordinator.showNotification === 'function') {
        global.AppCoordinator.showNotification(toastMsg, 'success');
      } else if (global.StudioNotification && typeof global.StudioNotification.show === 'function') {
        global.StudioNotification.show(toastMsg, 'success');
      } else if (global.Notifications && typeof global.Notifications.show === 'function') {
        global.Notifications.show(toastMsg, 'success');
      }
      this._setStatus(toastMsg);
      this.close();
      return res;
    },

    getState() {
      return {
        open: this._open,
        mode: this._mode,
        selectedAppletId: this._selectedAppletId,
        editingGroupId: this._editingGroupId,
        editingInstanceName: this._editingInstanceName,
        catalogCount: this._catalog.length,
        lastPreview: this._lastPreview,
      };
    },
  };

  global.AppletStudio = AppletStudio;
  if (typeof document !== 'undefined' && document.readyState !== 'loading') {
    AppletStudio.init();
  } else if (typeof document !== 'undefined') {
    document.addEventListener('DOMContentLoaded', () => AppletStudio.init());
  }
})(typeof window !== 'undefined' ? window : globalThis);
