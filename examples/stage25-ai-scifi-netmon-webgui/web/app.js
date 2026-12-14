(() => {
  'use strict';

  const MANIFEST_URL = '../outputs/output-manifest.json';
  const BASE_URL = '..';

  const DEVICE_CATALOG = {
    'router-core-01': {
      title: 'CORE-RTR-01',
      role: 'Primary BGP Backbone Router',
      status: 'Nominal · 99.998% Uptime · 14.2 Gbps',
      file: 'router-core-01.svg',
      dtPack: 'router-core-01.dtpack',
      dtTelemetry: 'router-core-01-telemetry.json'
    },
    'router-edge-02': {
      title: 'EDGE-RTR-02',
      role: 'Uplink Peering Gateway',
      status: 'Warning · Elevated BGP Jitter (38 ms)',
      file: 'router-edge-02.svg'
    },
    'server-app-01': {
      title: 'APP-SRV-01',
      role: 'Kubernetes Control & Telemetry Host',
      status: 'Nominal · 58% Load · 64 Cores Online',
      file: 'server-app-01.svg'
    },
    'switch-tor-01': {
      title: 'TOR-SW-01',
      role: '48x10G Top-of-Rack Leaf Fabric',
      status: 'Nominal · 44/48 Ports Active · 0 CRC Errors',
      file: 'switch-tor-01.svg'
    },
    'firewall-dmz-01': {
      title: 'DMZ-FW-01',
      role: 'Zero-Trust Perimeter IDS/IPS Shield',
      status: 'Nominal · 1,420 Blocked Probes / hr',
      file: 'firewall-dmz-01.svg'
    }
  };

  const state = {
    manifest: null,
    entriesByFile: new Map(),
    mountedSvgs: new Map(),
    selectedDevice: 'router-core-01',
    alertMode: 0 // 0=Normal, 1=Warning, 2=Critical
  };

  function scopeSvgIds(svgEl, prefix) {
    const idMap = new Map();
    const withIds = svgEl.querySelectorAll('[id]');
    if (svgEl.id) {
      idMap.set(svgEl.id, `${prefix}__${svgEl.id}`);
      svgEl.id = `${prefix}__${svgEl.id}`;
    }
    withIds.forEach((el) => {
      const oldId = el.getAttribute('id');
      if (!oldId || oldId.startsWith(`${prefix}__`)) return;
      const newId = `${prefix}__${oldId}`;
      idMap.set(oldId, newId);
      el.setAttribute('id', newId);
    });
    if (idMap.size === 0) return;
    // Update internal url(#...) / href="#..." references if present
    svgEl.querySelectorAll('*').forEach((el) => {
      ['href', 'xlink:href', 'clip-path', 'mask', 'filter', 'fill', 'stroke'].forEach((attr) => {
        const val = el.getAttribute(attr);
        if (!val) return;
        let updated = val;
        idMap.forEach((newId, oldId) => {
          updated = updated.replace(`url(#${oldId})`, `url(#${newId})`);
          if (updated === `#${oldId}`) updated = `#${newId}`;
        });
        if (updated !== val) el.setAttribute(attr, updated);
      });
    });
  }

  async function mountWidget(containerEl, entry, fileKey) {
    const art = entry.outputs && entry.outputs[0];
    if (!art || !art.path) return null;
    const cacheTag = (art.sha256 || 'v1').slice(0, 12);
    const resp = await fetch(`${BASE_URL}/${art.path}?v=${cacheTag}`);
    if (!resp.ok) throw new Error(`Failed to fetch ${art.path}: HTTP ${resp.status}`);
    const svgMarkup = await resp.text();
    const parser = new DOMParser();
    const doc = parser.parseFromString(svgMarkup, 'image/svg+xml');
    const parserErr = doc.querySelector('parsererror');
    if (parserErr) throw new Error(`SVG parse error for ${fileKey}`);
    const svg = doc.documentElement;
    const prefix = fileKey.replace(/[^a-zA-Z0-9_-]/g, '_');
    scopeSvgIds(svg, prefix);
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    svg.style.width = '100%';
    svg.style.height = 'auto';
    svg.style.display = 'block';
    containerEl.replaceChildren(svg);
    state.mountedSvgs.set(fileKey, svg);
    return svg;
  }

  function gaugeColorForValue(pct) {
    if (pct >= 85) return '#ef4444';
    if (pct >= 70) return '#fbbf24';
    const theme = document.documentElement.getAttribute('data-theme');
    return theme === 'cyan' ? '#22d3ee' : '#10b981';
  }

  function updateGaugeWidget(svgEl, pct, colorHex) {
    if (!svgEl) return;
    const clamped = Math.max(0, Math.min(100, Number(pct) || 0));
    const valEl = svgEl.querySelector('[id$="-value"]');
    if (valEl) valEl.textContent = `${Math.round(clamped)}%`;
    const arcEl = svgEl.querySelector('[id$="-arc"]');
    if (arcEl) {
      const r = parseFloat(arcEl.getAttribute('r') || '36');
      const circ = 2 * Math.PI * r;
      arcEl.setAttribute('stroke-dasharray', `${((circ * clamped) / 100).toFixed(2)} ${circ.toFixed(2)}`);
      if (colorHex) arcEl.setAttribute('stroke', colorHex);
    }
  }

  function syncSlidersFromMountedGauges() {
    const cpuSvg = state.mountedSvgs.get('cpu-gauge-primary.svg');
    const memSvg = state.mountedSvgs.get('mem-gauge-primary.svg');
    const cpuSlider = document.getElementById('slider-cpu');
    const cpuOut = document.getElementById('readout-cpu');
    const memSlider = document.getElementById('slider-mem');
    const memOut = document.getElementById('readout-mem');

    if (cpuSvg && cpuSlider && cpuOut) {
      const valEl = cpuSvg.querySelector('[id$="-value"]');
      const parsed = valEl ? parseInt(valEl.textContent, 10) : NaN;
      if (!Number.isNaN(parsed)) {
        cpuSlider.value = String(parsed);
        cpuOut.textContent = `${parsed}%`;
      }
    }
    if (memSvg && memSlider && memOut) {
      const valEl = memSvg.querySelector('[id$="-value"]');
      const parsed = valEl ? parseInt(valEl.textContent, 10) : NaN;
      if (!Number.isNaN(parsed)) {
        memSlider.value = String(parsed);
        memOut.textContent = `${parsed}%`;
      }
    }
  }

  function renderInspector(deviceKey) {
    state.selectedDevice = deviceKey;
    const info = DEVICE_CATALOG[deviceKey];
    if (!info) return;
    const entry = state.entriesByFile.get(info.file);
    const art = entry && entry.outputs ? entry.outputs[0] : null;
    const widget = entry ? entry.widget : null;

    document.getElementById('inspector-title').textContent = `Device Inspector: ${info.title}`;
    document.getElementById('insp-role').textContent = info.role;
    document.getElementById('insp-status').textContent = info.status;
    document.getElementById('insp-component').textContent = widget
      ? `${widget.componentName}@${widget.componentVersion}`
      : 'Standalone SVG';
    document.getElementById('insp-version').textContent = entry ? `v${entry.version}` : '—';
    document.getElementById('insp-viewbox').textContent = widget && widget.viewBox ? widget.viewBox : '—';
    document.getElementById('insp-sha').textContent = art && art.sha256 ? art.sha256 : '—';

    const dtEl = document.getElementById('insp-dt');
    if (info.dtPack && info.dtTelemetry) {
      const packEntry = state.entriesByFile.get(info.dtPack);
      const telEntry = state.entriesByFile.get(info.dtTelemetry);
      const packInfo = packEntry && packEntry.outputs[0] ? `${info.dtPack} (${packEntry.outputs[0].sizeBytes} B)` : info.dtPack;
      const telInfo = telEntry && telEntry.outputs[0] ? `${info.dtTelemetry} (${telEntry.outputs[0].sizeBytes} B)` : info.dtTelemetry;
      dtEl.textContent = `${packInfo} · ${telInfo}`;
    } else {
      dtEl.textContent = 'Standard Isolated Widget SVG';
    }

    document.querySelectorAll('.device-card-btn').forEach((btn) => {
      const active = btn.dataset.device === deviceKey;
      btn.classList.toggle('is-selected', active);
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    });
  }

  function renderManifestTable() {
    const tbody = document.getElementById('manifest-tbody');
    if (!tbody) return;
    const rows = [];
    const sortedFiles = Array.from(state.entriesByFile.keys()).sort();
    for (const fname of sortedFiles) {
      const entry = state.entriesByFile.get(fname);
      const art = entry.outputs[0];
      const comp = entry.widget && entry.widget.componentName
        ? `${entry.widget.componentName}@${entry.widget.componentVersion || '1.0.0'}`
        : entry.skill;
      const tr = document.createElement('tr');
      const cells = [
        fname,
        comp,
        `v${entry.version}`,
        `${art.sizeBytes} B`,
        (art.sha256 || '').slice(0, 16),
        entry.status || 'completed'
      ];
      cells.forEach((text, idx) => {
        const td = document.createElement('td');
        td.textContent = text;
        if (idx === 4) td.className = 'mono';
        tr.appendChild(td);
      });
      rows.push(tr);
    }
    tbody.replaceChildren(...rows);

    const summary = document.getElementById('manifest-summary');
    if (summary && state.manifest) {
      const svgCount = sortedFiles.filter((f) => f.endsWith('.svg')).length;
      summary.textContent = `${svgCount} SVG widgets + ${sortedFiles.length - svgCount} DT artifacts mounted from output-manifest.json`;
    }
  }

  function applyAlertSimulation() {
    const btn = document.getElementById('btn-alert-sim');
    const lbl = document.getElementById('alert-sim-label');
    const noc = document.getElementById('noc-status-readout');
    const warnSlot = document.getElementById('alert-warn-slot');
    const critSlot = document.getElementById('alert-crit-slot');

    warnSlot.classList.remove('is-dimmed', 'is-elevated-warn');
    critSlot.classList.remove('is-dimmed', 'is-elevated-crit');
    noc.classList.remove('status-nominal', 'status-warning', 'status-critical');

    if (state.alertMode === 0) {
      lbl.textContent = 'Normal';
      btn.setAttribute('aria-pressed', 'false');
      noc.textContent = 'NOMINAL // ALL LINKS UP';
      noc.classList.add('status-nominal');
      warnSlot.classList.add('is-dimmed');
      critSlot.classList.add('is-dimmed');
    } else if (state.alertMode === 1) {
      lbl.textContent = 'Warning';
      btn.setAttribute('aria-pressed', 'true');
      noc.textContent = 'WARNING // EDGE-RTR-02 LATENCY SPIKE';
      noc.classList.add('status-warning');
      warnSlot.classList.add('is-elevated-warn');
      critSlot.classList.add('is-dimmed');
    } else {
      lbl.textContent = 'Critical';
      btn.setAttribute('aria-pressed', 'true');
      noc.textContent = 'CRITICAL // DMZ UPLINK PACKET LOSS';
      noc.classList.add('status-critical');
      warnSlot.classList.add('is-elevated-warn');
      critSlot.classList.add('is-elevated-crit');
    }
  }

  function wireControls() {
    const cpuSlider = document.getElementById('slider-cpu');
    const cpuOut = document.getElementById('readout-cpu');
    cpuSlider.addEventListener('input', () => {
      const val = Number(cpuSlider.value);
      cpuOut.textContent = `${val}%`;
      const color = gaugeColorForValue(val);
      updateGaugeWidget(state.mountedSvgs.get('cpu-gauge-primary.svg'), val, color);
      updateGaugeWidget(state.mountedSvgs.get('cpu-gauge-compact.svg'), val, color);
    });

    const memSlider = document.getElementById('slider-mem');
    const memOut = document.getElementById('readout-mem');
    memSlider.addEventListener('input', () => {
      const val = Number(memSlider.value);
      memOut.textContent = `${val}%`;
      const color = gaugeColorForValue(val);
      updateGaugeWidget(state.mountedSvgs.get('mem-gauge-primary.svg'), val, color);
    });

    const themeBtn = document.getElementById('btn-theme-toggle');
    const themeLbl = document.getElementById('theme-label');
    themeBtn.addEventListener('click', () => {
      const current = document.documentElement.getAttribute('data-theme');
      const next = current === 'cyan' ? 'emerald-gold' : 'cyan';
      document.documentElement.setAttribute('data-theme', next);
      themeLbl.textContent = next === 'cyan' ? 'Aether Cyan' : 'Emerald-Gold';
      themeBtn.setAttribute('aria-pressed', next === 'cyan' ? 'true' : 'false');
      // Refresh gauge ring colors for active values
      const cpuVal = Number(cpuSlider.value);
      const memVal = Number(memSlider.value);
      updateGaugeWidget(state.mountedSvgs.get('cpu-gauge-primary.svg'), cpuVal, gaugeColorForValue(cpuVal));
      updateGaugeWidget(state.mountedSvgs.get('cpu-gauge-compact.svg'), cpuVal, gaugeColorForValue(cpuVal));
      updateGaugeWidget(state.mountedSvgs.get('mem-gauge-primary.svg'), memVal, gaugeColorForValue(memVal));
    });

    const motionBtn = document.getElementById('btn-motion-toggle');
    const motionLbl = document.getElementById('motion-label');
    const prefersReduced = window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    if (prefersReduced) {
      document.documentElement.setAttribute('data-reduced-motion', 'true');
      motionLbl.textContent = 'On';
      motionBtn.setAttribute('aria-pressed', 'true');
    }
    motionBtn.addEventListener('click', () => {
      const isReduced = document.documentElement.getAttribute('data-reduced-motion') === 'true';
      const next = !isReduced;
      document.documentElement.setAttribute('data-reduced-motion', next ? 'true' : 'false');
      motionLbl.textContent = next ? 'On' : 'Off';
      motionBtn.setAttribute('aria-pressed', next ? 'true' : 'false');
    });

    const alertBtn = document.getElementById('btn-alert-sim');
    alertBtn.addEventListener('click', () => {
      state.alertMode = (state.alertMode + 1) % 3;
      applyAlertSimulation();
    });
    applyAlertSimulation();

    document.querySelectorAll('.nav-widget-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        const view = btn.dataset.view || 'dashboard';
        document.querySelectorAll('.nav-widget-btn').forEach((b) => {
          const active = b === btn;
          b.classList.toggle('is-active', active);
          b.setAttribute('aria-pressed', active ? 'true' : 'false');
        });
        document.getElementById('view-indicator').textContent = `Active View: ${view.toUpperCase()}`;
        const sectionMap = {
          dashboard: '.telemetry-section',
          topology: '.devices-section',
          alerts: '#alerts-strip',
          settings: '.manifest-section'
        };
        const target = document.querySelector(sectionMap[view]);
        if (target) target.scrollIntoView({ behavior: document.documentElement.getAttribute('data-reduced-motion') === 'true' ? 'auto' : 'smooth', block: 'nearest' });
      });
    });

    document.querySelectorAll('.device-card-btn').forEach((btn) => {
      btn.addEventListener('click', () => {
        renderInspector(btn.dataset.device);
      });
    });
  }

  async function init() {
    wireControls();
    try {
      const resp = await fetch(`${MANIFEST_URL}?t=${Date.now()}`);
      if (!resp.ok) throw new Error(`HTTP ${resp.status} loading manifest`);
      state.manifest = await resp.json();

      for (const entry of state.manifest.entries || []) {
        for (const out of entry.outputs || []) {
          if (!out.path || !out.path.startsWith('outputs/')) continue;
          const fname = out.path.split('/').pop();
          state.entriesByFile.set(fname, entry);
        }
      }

      const mountEls = Array.from(document.querySelectorAll('[data-widget-file]'));
      await Promise.all(
        mountEls.map(async (el) => {
          const fileKey = el.dataset.widgetFile;
          const entry = state.entriesByFile.get(fileKey);
          if (!entry) {
            el.textContent = `Missing manifest entry: ${fileKey}`;
            return;
          }
          await mountWidget(el, entry, fileKey);
        })
      );

      syncSlidersFromMountedGauges();
      renderInspector(state.selectedDevice);
      renderManifestTable();
    } catch (err) {
      console.error('Aether NetMon initialization error:', err);
      const summary = document.getElementById('manifest-summary');
      if (summary) summary.textContent = `Manifest load error: ${err.message}`;
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
