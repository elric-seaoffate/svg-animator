/*
 * SVG Animator Studio — Stage 21-M1 Optional AI Assistant (Thin Presentation Adapter)
 *
 * Strictly Layer 1 UI presentation:
 * - Zero canvas mutations in M1 (read-only Studio guidance + Go-validated plan preview).
 * - Works 100% offline via built-in Studio knowledge base when AI is disabled.
 * - Enforces explicit user consent before transmitting project context to remote endpoints.
 * - API keys are stored out-of-project via OS credential storage and never echoed back.
 */
(function () {
  'use strict';

  let currentConfig = {
    enabled: false,
    providerType: 'disabled',
    endpointUrl: 'http://127.0.0.1:11434/v1',
    model: '',
    remoteConsentGranted: false,
    allowContextSharing: false,
    timeoutSeconds: 30,
    hasApiKey: false,
    isRemoteEndpoint: false,
    credentialBackend: 'unknown',
    offlineAvailable: true
  };

  let pendingProposal = null;
  let pendingPresProposal = null;
  let isApplyingProposal = false;
  let isApplyingPresentation = false;

  function setSceneApprovalButtonsDisabled(disabled) {
    ['btnAiApproveApply', 'btnAiApproveApplyAndRun', 'btnAiRejectProposal', 'btnAiGenerateProposal'].forEach((id) => {
      const b = el(id);
      if (b) b.disabled = !!disabled;
    });
  }

  function setPresApprovalButtonsDisabled(disabled) {
    ['btnAiApprovePres', 'btnAiApprovePresAndRun', 'btnAiRejectPres', 'btnAiGeneratePres'].forEach((id) => {
      const b = el(id);
      if (b) b.disabled = !!disabled;
    });
  }

  function isReducedMotionPreferred() {
    try {
      if (document.documentElement && document.documentElement.getAttribute('data-reduced-motion') === 'true') {
        return true;
      }
      if (typeof window.matchMedia === 'function') {
        const mq = window.matchMedia('(prefers-reduced-motion: reduce)');
        if (mq && mq.matches) return true;
      }
    } catch (_) {}
    return false;
  }

  function hasPlayableAnimation(plan, snapshot) {
    const snap = snapshot && typeof snapshot === 'object' ? snapshot : null;
    if (snap) {
      if (Array.isArray(snap.liteEffects) && snap.liteEffects.length > 0) return true;
      if (Array.isArray(snap.flows) && snap.flows.length > 0) return true;
      if (Array.isArray(snap.glows) && snap.glows.length > 0) return true;
      if (Array.isArray(snap.ripples) && snap.ripples.length > 0) return true;
      if (Array.isArray(snap.nodes) && snap.nodes.some((n) => n && ((n.anim && n.anim !== 'none') || (n.animation && n.animation !== 'none')))) return true;
      if (snap.camera && snap.camera.motion && snap.camera.motion !== 'static' && snap.camera.motion !== 'none') return true;
      if (snap.presentation && Array.isArray(snap.presentation.slides) && snap.presentation.slides.length > 0) return true;
    }
    const actions = (plan && Array.isArray(plan.actions)) ? plan.actions : [];
    return actions.some((a) => {
      if (!a || !a.type) return false;
      const t = String(a.type);
      if (t.startsWith('lite.') || t.startsWith('flow.') || t.startsWith('glow.') || t.startsWith('ripple.')) return true;
      if (t === 'camera.update' || t === 'optics.update' || t.startsWith('presentation.')) return true;
      if ((t === 'node.create' || t === 'node.update') && a.params && (a.params.animation || a.params.anim)) return true;
      return false;
    });
  }

  function startPlaybackIfApplicable(plan, snapshot) {
    if (isReducedMotionPreferred()) {
      return { started: false, reason: 'reduced_motion' };
    }
    if (!hasPlayableAnimation(plan, snapshot)) {
      return { started: false, reason: 'no_animation' };
    }
    if (window.TimelinePlayer) {
      if (typeof window.TimelinePlayer.syncFromScene === 'function') {
        try { window.TimelinePlayer.syncFromScene(); } catch (_) {}
      }
      if (typeof window.TimelinePlayer.restart === 'function') {
        window.TimelinePlayer.restart();
        return { started: true, reason: 'playing' };
      }
      if (typeof window.TimelinePlayer.play === 'function') {
        window.TimelinePlayer.play();
        return { started: true, reason: 'playing' };
      }
    }
    return { started: false, reason: 'no_player' };
  }

  function syncAuthoritativeSnapshot(snapshot) {
    if (snapshot && window.AppCoordinator && typeof window.AppCoordinator.syncFromGoSnapshot === 'function') {
      window.AppCoordinator.syncFromGoSnapshot(snapshot);
    } else {
      if (snapshot && window.EngineBridge && typeof window.EngineBridge.syncFromEngineSnapshot === 'function') {
        window.EngineBridge.syncFromEngineSnapshot(snapshot);
      }
      if (typeof window.triggerRender === 'function') {
        window.triggerRender();
      }
    }
    if (window.LiteEffects && typeof window.LiteEffects.renderList === 'function') {
      try { window.LiteEffects.renderList(); } catch (_) {}
    }
    if (typeof window.renderLayersList === 'function') {
      try { window.renderLayersList(); } catch (_) {}
    }
    if (window.HistoryManager) {
      if (typeof window.HistoryManager.updateUI === 'function') {
        window.HistoryManager.updateUI();
      } else if (typeof window.HistoryManager.updateButtonsUI === 'function') {
        const hs = (window.EngineBridge && typeof window.EngineBridge.getHistoryState === 'function')
          ? window.EngineBridge.getHistoryState()
          : null;
        if (hs && typeof window.HistoryManager.notifyStackChange === 'function') {
          window.HistoryManager.notifyStackChange(hs);
        } else {
          window.HistoryManager.updateButtonsUI(hs || undefined);
        }
      }
    }
  }

  function el(id) {
    return document.getElementById(id);
  }

  function collectSelectedObjects() {
    const out = [];
    try {
      if (window.AppCoordinator && typeof window.AppCoordinator.getSelectedItems === 'function') {
        const items = window.AppCoordinator.getSelectedItems() || [];
        items.forEach((it) => {
          if (it && it.id) {
            out.push({ type: it.type || 'node', id: String(it.id), name: it.name || '', text: it.text || '' });
          }
        });
      }
      if (out.length === 0 && window.DiagramNodes) {
        const activeId = window.DiagramNodes.activeId || window.DiagramNodes.selectedNodeId;
        const list = Array.isArray(window.DiagramNodes.list) ? window.DiagramNodes.list : (window.DiagramNodes.nodes || []);
        if (activeId) {
          const n = list.find((x) => String(x.id) === String(activeId));
          if (n) out.push({ type: 'node', id: String(n.id), name: n.name || '', text: n.text || '' });
        }
      }
    } catch (_) {}
    return out;
  }

  function updateSelectionSummaryBar() {
    const bar = el('aiSelectionSummaryBar');
    if (!bar) return;
    const sel = collectSelectedObjects();
    if (sel.length === 0) {
      bar.textContent = 'Selection: None (new objects will be created on the canvas)';
    } else {
      const desc = sel.map((s) => `${s.type}:${s.id}${s.text ? ' ("' + s.text + '")' : ''}`).join(', ');
      bar.textContent = `Selection (${sel.length}): ${desc}`;
    }
  }

  function buildReadOnlyContextSummary() {
    try {
      if (window.EngineBridge && typeof window.EngineBridge.isReady === 'function' && window.EngineBridge.isReady()) {
        const st = window.EngineBridge.dispatch('Scene.GetState', {});
        const snap = (st && st.snapshot) || st;
        if (snap && snap.canvas) {
          const w = snap.canvas.width || 1280;
          const h = snap.canvas.height || 720;
          const nodes = Array.isArray(snap.nodes) ? snap.nodes.length : 0;
          const flows = Array.isArray(snap.flows) ? snap.flows.length : 0;
          const glows = Array.isArray(snap.glows) ? snap.glows.length : 0;
          const ripples = Array.isArray(snap.ripples) ? snap.ripples.length : 0;
          const lites = Array.isArray(snap.liteEffects) ? snap.liteEffects.length : 0;
          return `Canvas: ${w}x${h}px | Objects: ${nodes} nodes, ${flows} flows, ${glows} glows, ${ripples} ripples, ${lites} low-load effects.`;
        }
      }
      const w = (el('canvasWidthInput') && el('canvasWidthInput').value) || '1280';
      const h = (el('canvasHeightInput') && el('canvasHeightInput').value) || '720';
      const nodes = (window.DiagramNodes && Array.isArray(window.DiagramNodes.list)) ? window.DiagramNodes.list.length : 0;
      const flows = (window.DataFlows && Array.isArray(window.DataFlows.list)) ? window.DataFlows.list.length : 0;
      const glows = (window.Glows && Array.isArray(window.Glows.list)) ? window.Glows.list.length : 0;
      const ripples = (window.Ripples && Array.isArray(window.Ripples.list)) ? window.Ripples.list.length : 0;
      const lites = (window.LiteEffects && Array.isArray(window.LiteEffects.list)) ? window.LiteEffects.list.length : 0;
      return `Canvas: ${w}x${h}px | Objects: ${nodes} nodes, ${flows} flows, ${glows} glows, ${ripples} ripples, ${lites} low-load effects.`;
    } catch (_) {
      return 'SVG Animator Studio project summary unavailable.';
    }
  }

  function switchTab(tabName) {
    ['author', 'presentation', 'guidance', 'settings', 'validator'].forEach((t) => {
      const pane = el('aiTabPane_' + t);
      const btn = el('aiTabBtn_' + t);
      if (pane) pane.style.display = (t === tabName) ? 'flex' : 'none';
      if (btn) {
        btn.style.background = (t === tabName) ? '#1f6feb' : '#21262d';
        btn.style.color = (t === tabName) ? '#ffffff' : '#c9d1d9';
      }
    });
    if (tabName === 'author') updateSelectionSummaryBar();
    if (tabName === 'settings') loadServerPolicyAndStorageSummary();
  }

  async function loadServerPolicyAndStorageSummary() {
    const modeBadge = el('aiServerPolicyModeBadge');
    const textEl = el('aiServerPolicySummaryText');
    if (!modeBadge || !textEl) return;
    try {
      const r = await fetch('/api/agent/v1/discovery', { cache: 'no-store' });
      if (!r.ok) {
        modeBadge.textContent = 'unavailable';
        textEl.textContent = 'Remote discovery summary is not available in this session.';
        return;
      }
      const d = await r.json();
      const ap = (d && d.authentication && d.authentication.accessPolicy) || {};
      const out = (d && d.outputDelivery) || {};
      const tmp = out.tempStorage || {};
      const modeStr = String(ap.mode || d.mode || 'loopback_desktop');
      modeBadge.textContent = modeStr;
      const parts = [
        `Runtime: ${d.mode || 'server'}`,
        `LAN CIDRs: ${ap.allowedCidrsConfigured ? 'configured' : 'none'}`,
        `Reverse proxy: ${ap.trustedProxiesConfigured ? 'trusted' : 'direct'}`,
        `Output delivery: ${out.defaultDelivery || 'stream'} (max ${out.maxConcurrentExports || 2} concurrent)`
      ];
      if (tmp.enabled) {
        const usedMB = ((Number(tmp.usedBytes) || 0) / (1024 * 1024)).toFixed(1);
        const maxMB = ((Number(tmp.maxBytes) || 0) / (1024 * 1024)).toFixed(0);
        parts.push(`Temp quota: ${usedMB}/${maxMB} MiB (TTL ${tmp.ttlSeconds || 900}s)`);
      } else {
        parts.push('Temp storage: disabled (stream-only)');
      }
      if (Array.isArray(out.namedDestinations) && out.namedDestinations.length > 0) {
        parts.push(`Named destinations: ${out.namedDestinations.join(', ')}`);
      }
      textEl.textContent = parts.join(' • ');
    } catch (_) {
      modeBadge.textContent = 'offline';
      textEl.textContent = 'Local/offline Studio mode — network discovery not queried.';
    }
  }

  function renderStatusBadge() {
    const badge = el('aiModeStatusBadge');
    const consentRow = el('aiRemoteConsentPromptRow');
    if (badge) {
      if (!currentConfig.enabled || currentConfig.providerType === 'disabled') {
        badge.textContent = 'Offline Built-In Guidance (AI Disabled)';
        badge.style.background = 'rgba(63,185,80,0.14)';
        badge.style.color = '#3fb950';
      } else if (currentConfig.isRemoteEndpoint) {
        badge.textContent = `Remote OpenAI-Compatible (${currentConfig.model || 'default'})`;
        badge.style.background = 'rgba(210,153,34,0.18)';
        badge.style.color = '#e3b341';
      } else {
        badge.textContent = `Local Provider (${currentConfig.model || 'local'})`;
        badge.style.background = 'rgba(56,189,248,0.16)';
        badge.style.color = '#79c0ff';
      }
    }
    if (consentRow) {
      const incChk = el('aiIncludeContextChk');
      const showRemoteConsent = !!(currentConfig.enabled && currentConfig.isRemoteEndpoint && incChk && incChk.checked);
      consentRow.style.display = showRemoteConsent ? 'block' : 'none';
    }
    const authorConsentRow = el('aiAuthorRemoteConsentRow');
    if (authorConsentRow) {
      authorConsentRow.style.display = !!(currentConfig.enabled && currentConfig.isRemoteEndpoint) ? 'block' : 'none';
    }
    const presConsentRow = el('aiPresRemoteConsentRow');
    if (presConsentRow) {
      presConsentRow.style.display = !!(currentConfig.enabled && currentConfig.isRemoteEndpoint) ? 'block' : 'none';
    }
  }

  function syncSettingsForm() {
    if (el('aiProviderTypeSelect')) el('aiProviderTypeSelect').value = currentConfig.enabled ? currentConfig.providerType : 'disabled';
    if (el('aiEndpointInput')) el('aiEndpointInput').value = currentConfig.endpointUrl || 'http://127.0.0.1:11434/v1';
    if (el('aiModelInput')) el('aiModelInput').value = currentConfig.model || '';
    if (el('aiTimeoutInput')) el('aiTimeoutInput').value = String(currentConfig.timeoutSeconds || 30);
    if (el('aiRemoteConsentChk')) el('aiRemoteConsentChk').checked = !!currentConfig.remoteConsentGranted;
    if (el('aiIncludeContextChk')) el('aiIncludeContextChk').checked = !!currentConfig.allowContextSharing;
    if (el('aiApiKeyInput')) el('aiApiKeyInput').value = '';
    if (el('aiKeyStatusLabel')) {
      el('aiKeyStatusLabel').textContent = currentConfig.hasApiKey
        ? `API key stored securely (${currentConfig.credentialBackend}). Never saved in .sva files.`
        : `No API key stored (backend: ${currentConfig.credentialBackend}). Optional for local Ollama/LM Studio.`;
    }
    renderStatusBadge();
  }

  async function loadConfig() {
    try {
      const r = await fetch('/api/ai/config', { cache: 'no-store' });
      if (r.ok) {
        currentConfig = await r.json();
        syncSettingsForm();
      }
    } catch (_) {
      renderStatusBadge();
    }
  }

  async function saveConfig(clearKey) {
    const statusEl = el('aiSettingsSaveStatus');
    const pType = (el('aiProviderTypeSelect') && el('aiProviderTypeSelect').value) || 'disabled';
    const payload = {
      enabled: pType !== 'disabled',
      providerType: pType,
      endpointUrl: (el('aiEndpointInput') && el('aiEndpointInput').value) || '',
      model: (el('aiModelInput') && el('aiModelInput').value) || '',
      timeoutSeconds: parseInt((el('aiTimeoutInput') && el('aiTimeoutInput').value) || '30', 10) || 30,
      remoteConsentGranted: !!(el('aiRemoteConsentChk') && el('aiRemoteConsentChk').checked),
      allowContextSharing: !!(el('aiIncludeContextChk') && el('aiIncludeContextChk').checked),
      apiKey: clearKey ? '' : ((el('aiApiKeyInput') && el('aiApiKeyInput').value) || ''),
      clearApiKey: !!clearKey
    };

    try {
      const r = await fetch('/api/ai/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await r.json();
      if (!r.ok) {
        if (statusEl) {
          statusEl.style.color = '#f85149';
          statusEl.textContent = data.error || 'Failed to save AI configuration.';
        }
        return;
      }
      currentConfig = Object.assign({}, currentConfig, data);
      syncSettingsForm();
      if (statusEl) {
        statusEl.style.color = '#3fb950';
        statusEl.textContent = clearKey ? 'Stored API key cleared and configuration saved.' : 'AI configuration saved securely outside project files.';
      }
    } catch (err) {
      if (statusEl) {
        statusEl.style.color = '#f85149';
        statusEl.textContent = 'Error saving configuration: ' + err.message;
      }
    }
  }

  async function askGuidance() {
    const qInput = el('aiQuestionInput');
    const outEl = el('aiGuidanceOutput');
    const btn = el('btnAiAskGuidance');
    if (!qInput || !outEl) return;
    const question = qInput.value.trim();
    if (!question) {
      outEl.textContent = 'Please enter a question about SVG Animator Studio.';
      return;
    }

    const includeCtx = !!(el('aiIncludeContextChk') && el('aiIncludeContextChk').checked);
    const explicitConsent = !!(el('aiExplicitRemoteConsentChk') && el('aiExplicitRemoteConsentChk').checked);

    if (btn) btn.disabled = true;
    outEl.textContent = 'Consulting read-only Studio Assistant...';

    try {
      const r = await fetch('/api/ai/guidance', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          question: question,
          includeSceneContext: includeCtx,
          sceneContextSummary: includeCtx ? buildReadOnlyContextSummary() : '',
          explicitRemoteConsent: explicitConsent
        })
      });
      const data = await r.json();
      if (r.status === 428) {
        outEl.textContent = '⚠️ Remote Privacy Consent Required:\n' + (data.error || 'Please grant remote context consent before sending project details to a remote AI provider.');
        return;
      }
      if (!r.ok) {
        let msg = '⚠️ Provider Error: ' + (data.error || ('HTTP ' + r.status));
        if (data.offlineFallback && data.offlineFallback.answer) {
          msg += '\n\n--- Offline Built-In Fallback ---\n' + data.offlineFallback.answer;
        }
        outEl.textContent = msg;
        return;
      }
      const meta = `[Source: ${data.source || 'offline_builtin'}${data.model ? ' | Model: ' + data.model : ''} | Read-Only: Yes | Context Sent: ${data.contextSent ? 'Yes' : 'No'}]\n\n`;
      outEl.textContent = meta + (data.answer || '');
    } catch (err) {
      outEl.textContent = 'Request failed: ' + err.message;
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  async function validatePlanPreview() {
    const input = el('aiPlanJsonInput');
    const out = el('aiPlanValidationOutput');
    if (!input || !out) return;
    out.textContent = 'Validating plan against Go authoritative schema...';
    try {
      const r = await fetch('/api/ai/validate-plan', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: input.value || ''
      });
      const data = await r.json();
      if (data.valid) {
        const lines = ['✅ Plan is VALID (Stage 21-M1 Read-Only Preview — canvas NOT modified):'];
        if (data.plan && data.plan.summary) lines.push('Summary: ' + data.plan.summary);
        const diffs = data.diffPreview || [];
        if (diffs.length === 0) {
          lines.push('No scene mutation actions (guidance-only plan).');
        } else {
          lines.push('\nScene Diff Preview (' + diffs.length + ' action(s)):');
          diffs.forEach((d) => {
            lines.push(`  [${d.index + 1}] ${d.type}${d.target ? ' (' + d.target + ')' : ''}${d.destructive ? ' [DESTRUCTIVE]' : ''} — ${d.summary}`);
          });
        }
        out.textContent = lines.join('\n');
      } else {
        const errs = (data.errors || []).map((e) => `  - ${e.field}: ${e.message}`);
        out.textContent = '❌ Plan REJECTED by Go schema validator:\n' + (errs.join('\n') || data.error || 'Unknown validation error');
      }
    } catch (err) {
      out.textContent = 'Validation request failed: ' + err.message;
    }
  }

  function renderProposalPreview(proposal) {
    const box = el('aiProposalPreviewBox');
    const title = el('aiProposalTitle');
    const meta = el('aiProposalMeta');
    const list = el('aiProposalDiffList');
    if (!box || !list) return;
    if (!proposal || !proposal.plan) {
      box.style.display = 'none';
      return;
    }
    if (title) title.textContent = proposal.plan.summary || 'Proposed Changes Preview';
    if (meta) meta.textContent = `${proposal.source || 'offline'} | rev ${proposal.baseRevision}`;

    const groups = { create: [], modify: [], delete: [], animation: [] };
    const diffs = (proposal.validation && proposal.validation.diffPreview) || [];
    diffs.forEach((d) => {
      const cat = groups[d.category] ? d.category : 'modify';
      groups[cat].push(d);
    });

    const sections = [
      { key: 'create', label: '➕ Objects to Create', color: '#3fb950' },
      { key: 'modify', label: '✏️ Existing Objects to Modify', color: '#58a6ff' },
      { key: 'animation', label: '🎬 Animation & Timing Changes', color: '#d2a8ff' },
      { key: 'delete', label: '🗑 Objects to Delete', color: '#f85149' }
    ];

    const esc = (v) => String(v == null ? '' : v)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');

    const htmlParts = [];
    sections.forEach((sec) => {
      const items = groups[sec.key];
      if (!items.length) return;
      htmlParts.push(`<div style="margin-bottom:6px;"><div style="color:${sec.color};font-weight:700;">${sec.label} (${items.length})</div>`);
      items.forEach((it) => {
        const tgt = it.target ? ` <code>${esc(it.target)}</code>` : '';
        htmlParts.push(`<div style="padding-left:10px;">• <code>${esc(it.type)}</code>${tgt} — ${esc(it.summary)}</div>`);
      });
      htmlParts.push('</div>');
    });
    list.innerHTML = htmlParts.join('') || '<div>No scene mutations in this proposal.</div>';
    box.style.display = 'flex';
  }

  async function generateProposal() {
    const promptEl = el('aiAuthorPromptInput');
    const statusEl = el('aiAuthorStatusOutput');
    const btn = el('btnAiGenerateProposal');
    if (!promptEl) return;
    const prompt = promptEl.value.trim();
    if (!prompt) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Please describe the scene change you want to propose.'; }
      return;
    }
    const baseRev = (window.EngineBridge && typeof window.EngineBridge.getSceneRevision === 'function')
      ? window.EngineBridge.getSceneRevision()
      : -1;
    const sel = collectSelectedObjects();
    const explicitConsent = !!(el('aiAuthorExplicitConsentChk') && el('aiAuthorExplicitConsentChk').checked);

    if (btn) btn.disabled = true;
    if (statusEl) { statusEl.style.color = '#8b949e'; statusEl.textContent = 'Generating and validating proposal against Go schema...'; }
    pendingProposal = null;
    renderProposalPreview(null);

    try {
      const r = await fetch('/api/ai/propose', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          prompt: prompt,
          includeSceneContext: true,
          sceneContextSummary: buildReadOnlyContextSummary(),
          selectedObjects: sel,
          baseRevision: baseRev,
          explicitRemoteConsent: explicitConsent
        })
      });
      const data = await r.json();
      if (r.status === 428) {
        if (statusEl) { statusEl.style.color = '#e3b341'; statusEl.textContent = '⚠️ ' + (data.error || 'Explicit remote consent is required.'); }
        return;
      }
      if (!r.ok || !data.validation || !data.validation.valid) {
        if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = '❌ Proposal rejected: ' + (data.error || 'Failed Go schema validation.'); }
        return;
      }
      pendingProposal = data;
      renderProposalPreview(pendingProposal);
      const planJsonBox = el('aiPlanJsonInput');
      if (planJsonBox && pendingProposal.plan) {
        planJsonBox.value = JSON.stringify(pendingProposal.plan, null, 2);
      }
      if (statusEl) { statusEl.style.color = '#79c0ff'; statusEl.textContent = 'Proposal validated. Review the preview above and choose Apply & Run, Apply, or Reject.'; }
    } catch (err) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Proposal failed: ' + err.message; }
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function rejectProposal() {
    if (isApplyingProposal) return;
    pendingProposal = null;
    renderProposalPreview(null);
    const statusEl = el('aiAuthorStatusOutput');
    if (statusEl) {
      statusEl.style.color = '#8b949e';
      statusEl.textContent = 'Proposal rejected. Your project was not modified.';
    }
  }

  function executeProposalApply(options) {
    const runAfterApply = !!(options && options.runAfterApply);
    const statusEl = el('aiAuthorStatusOutput');
    if (isApplyingProposal) {
      return { ok: false, duplicateBlocked: true, error: 'An AI proposal apply operation is already in progress.' };
    }
    if (!pendingProposal || !pendingProposal.plan) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'No pending proposal to apply.'; }
      return { ok: false, error: 'No pending proposal to apply.' };
    }
    if (!window.EngineBridge || typeof window.EngineBridge.applyAIPlan !== 'function') {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Go/WASM EngineBridge is not available.'; }
      return { ok: false, error: 'Go/WASM EngineBridge is not available.' };
    }

    isApplyingProposal = true;
    setSceneApprovalButtonsDisabled(true);
    try {
      const appliedPlan = pendingProposal.plan;
      const res = window.EngineBridge.applyAIPlan(appliedPlan, pendingProposal.baseRevision, true);
      const appliedOk = !!(res && !res.error && res.success !== false && res.snapshot && res.result && res.result.applied === true && Number(res.result.appliedActions) > 0);
      if (!appliedOk) {
        const errMsg = (res && res.error) || 'Go engine did not confirm any applied scene changes.';
        if (statusEl) {
          statusEl.style.color = '#f85149';
          statusEl.textContent = '❌ Apply rejected (scene unchanged): ' + errMsg;
        }
        if (typeof window.showStudioNotification === 'function') {
          window.showStudioNotification('AI plan apply failed: ' + errMsg, 'error');
        }
        return { ok: false, error: errMsg };
      }

      // Synchronise authoritative Go scene snapshot with browser BEFORE closing or playing
      syncAuthoritativeSnapshot(res.snapshot);

      const count = (res.result && res.result.appliedActions) || 0;
      pendingProposal = null;
      renderProposalPreview(null);

      if (runAfterApply) {
        closeModal();
        if (typeof window.triggerRender === 'function') {
          window.triggerRender();
        }
        if (window.Stage && typeof window.Stage.fitToScreen === 'function') {
          try { window.Stage.fitToScreen(); } catch (_) {}
        } else if (window.StageViewport && typeof window.StageViewport.fitToScreen === 'function') {
          try { window.StageViewport.fitToScreen(); } catch (_) {}
        }
        const playRes = startPlaybackIfApplicable(appliedPlan, res.snapshot);
        if (statusEl) {
          statusEl.style.color = '#3fb950';
          statusEl.textContent = playRes.started
            ? `✅ Applied ${count} action(s) and started playback (rev ${res.revision}). Use Undo (Ctrl+Z) to revert.`
            : `✅ Applied ${count} action(s) (rev ${res.revision}).${playRes.reason === 'reduced_motion' ? ' Auto-play paused for reduced motion.' : ''}`;
        }
        if (typeof window.showStudioNotification === 'function') {
          const msg = playRes.started
            ? `AI plan applied (${count} actions) & playing — Ctrl+Z to undo`
            : (playRes.reason === 'reduced_motion'
              ? `AI plan applied (${count} actions) — playback paused (reduced motion)`
              : `AI plan applied (${count} actions) — Ctrl+Z to undo`);
          window.showStudioNotification(msg, 'success');
        }
        return { ok: true, mode: 'apply_and_run', appliedActions: count, revision: res.revision, playback: playRes };
      }

      // Apply only: leave AI Assistant dialog open and do NOT start playback
      if (statusEl) {
        statusEl.style.color = '#3fb950';
        statusEl.textContent = `✅ Applied ${count} action(s) atomically (rev ${res.revision}). Dialog kept open; use Undo (Ctrl+Z) to revert or Redo (Ctrl+Y) to reapply.`;
      }
      if (typeof window.showStudioNotification === 'function') {
        window.showStudioNotification(`AI plan applied (${count} actions) — Ctrl+Z to undo`, 'success');
      }
      return { ok: true, mode: 'apply', appliedActions: count, revision: res.revision, playback: { started: false, reason: 'apply_only' } };
    } catch (err) {
      if (statusEl) {
        statusEl.style.color = '#f85149';
        statusEl.textContent = '❌ Apply failed (scene unchanged): ' + (err && err.message ? err.message : String(err));
      }
      return { ok: false, error: err && err.message ? err.message : String(err) };
    } finally {
      isApplyingProposal = false;
      setSceneApprovalButtonsDisabled(false);
    }
  }

  function approveAndApplyProposal() {
    return executeProposalApply({ runAfterApply: false });
  }

  function approveAndApplyAndRunProposal() {
    return executeProposalApply({ runAfterApply: true });
  }

  function openModal() {
    const modal = el('aiAssistantModal');
    if (!modal) return;
    modal.style.display = 'flex';
    updateSelectionSummaryBar();
    loadConfig();
    loadServerPolicyAndStorageSummary();
  }

  function closeModal() {
    const modal = el('aiAssistantModal');
    if (modal) modal.style.display = 'none';
  }

  function renderPresentationPreview(proposal) {
    const box = el('aiPresPreviewBox');
    const title = el('aiPresPreviewTitle');
    const meta = el('aiPresPreviewMeta');
    const body = el('aiPresPreviewBody');
    if (!box || !body) return;
    if (!proposal || !proposal.plan) {
      box.style.display = 'none';
      return;
    }
    const pp = (proposal.validation && proposal.validation.presentationPreview) || null;
    if (title) title.textContent = (pp && pp.title) || proposal.plan.summary || 'Presentation Storyboard Preview';
    if (meta) {
      const sc = pp ? pp.slideCount : 0;
      const dur = pp ? pp.estimatedDurationSec.toFixed(1) : '?';
      meta.textContent = `${sc} slide(s) | ~${dur}s | ${proposal.source || 'offline'} | rev ${proposal.baseRevision}`;
    }
    const esc = (v) => String(v == null ? '' : v)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;')
      .replace(/'/g, '&#39;');
    const parts = [];
    if (pp && Array.isArray(pp.slides) && pp.slides.length > 0) {
      parts.push('<div style="color:#79c0ff;font-weight:700;margin-bottom:4px;">📽️ Storyboard Slides (' + pp.slides.length + ')</div>');
      pp.slides.forEach((sl) => {
        parts.push(`<div style="padding-left:8px;margin-bottom:3px;"><strong>${esc(sl.index)}. ${esc(sl.title)}</strong> — ${esc(sl.transitionType)} (${esc(sl.transitionDur)}s) + hold ${esc(sl.holdDur)}s${sl.cameraSummary ? ' | Cam: ' + esc(sl.cameraSummary) : ''}${sl.opticalPreset ? ' | Optics: ' + esc(sl.opticalPreset) : ''}${sl.notes ? '<br><span style="color:#8b949e;padding-left:12px;">' + esc(sl.notes) + '</span>' : ''}</div>`);
      });
    }
    const diffs = (proposal.validation && proposal.validation.diffPreview) || [];
    const objDiffs = diffs.filter((d) => !String(d.type).startsWith('presentation.'));
    if (objDiffs.length > 0) {
      parts.push('<div style="color:#3fb950;font-weight:700;margin:6px 0 4px 0;">🧩 Editable Scene Objects &amp; Animations (' + objDiffs.length + ')</div>');
      objDiffs.forEach((d) => {
        parts.push(`<div style="padding-left:8px;">• <code>${esc(d.type)}</code> — ${esc(d.summary)}</div>`);
      });
    }
    body.innerHTML = parts.join('') || '<div>No slides proposed.</div>';
    box.style.display = 'flex';
  }

  async function generatePresentationProposal() {
    const statusEl = el('aiPresStatusOutput');
    const btn = el('btnAiGeneratePres');
    const topic = (el('aiPresTopicInput') && el('aiPresTopicInput').value.trim()) || '';
    const desc = (el('aiPresDescInput') && el('aiPresDescInput').value.trim()) || '';
    if (!topic && !desc) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Please enter a presentation topic or description.'; }
      return;
    }
    const baseRev = (window.EngineBridge && typeof window.EngineBridge.getSceneRevision === 'function')
      ? window.EngineBridge.getSceneRevision()
      : -1;

    if (btn) btn.disabled = true;
    if (statusEl) { statusEl.style.color = '#8b949e'; statusEl.textContent = 'Generating and validating multi-slide presentation proposal...'; }
    pendingPresProposal = null;
    renderPresentationPreview(null);

    try {
      const r = await fetch('/api/ai/propose-presentation', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          topic: topic,
          audience: (el('aiPresAudienceInput') && el('aiPresAudienceInput').value.trim()) || '',
          slideCount: parseInt((el('aiPresSlideCountInput') && el('aiPresSlideCountInput').value) || '4', 10) || 4,
          targetDurationSec: parseInt((el('aiPresDurationInput') && el('aiPresDurationInput').value) || '20', 10) || 20,
          description: desc,
          includeSceneContext: true,
          sceneContextSummary: buildReadOnlyContextSummary(),
          baseRevision: baseRev,
          explicitRemoteConsent: !!(el('aiPresExplicitConsentChk') && el('aiPresExplicitConsentChk').checked)
        })
      });
      const data = await r.json();
      if (r.status === 428) {
        if (statusEl) { statusEl.style.color = '#e3b341'; statusEl.textContent = '⚠️ ' + (data.error || 'Explicit remote consent is required.'); }
        return;
      }
      if (!r.ok || !data.validation || !data.validation.valid) {
        if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = '❌ Presentation proposal rejected: ' + (data.error || 'Failed Go validation.'); }
        return;
      }
      pendingPresProposal = data;
      renderPresentationPreview(pendingPresProposal);
      if (statusEl) { statusEl.style.color = '#79c0ff'; statusEl.textContent = 'Storyboard validated. Review slides & objects above, then Approve or Reject.'; }
    } catch (err) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Proposal failed: ' + err.message; }
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function rejectPresentationProposal() {
    if (isApplyingPresentation) return;
    pendingPresProposal = null;
    renderPresentationPreview(null);
    const statusEl = el('aiPresStatusOutput');
    if (statusEl) {
      statusEl.style.color = '#8b949e';
      statusEl.textContent = 'Presentation proposal rejected. Your project was not modified.';
    }
  }

  function executePresentationApply(options) {
    const runAfterApply = !!(options && options.runAfterApply);
    const statusEl = el('aiPresStatusOutput');
    if (isApplyingPresentation) {
      return { ok: false, duplicateBlocked: true, error: 'A presentation apply operation is already in progress.' };
    }
    if (!pendingPresProposal || !pendingPresProposal.plan) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'No pending presentation proposal.'; }
      return { ok: false, error: 'No pending presentation proposal.' };
    }
    if (!window.EngineBridge || typeof window.EngineBridge.applyAIPlan !== 'function') {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Go/WASM EngineBridge is not available.'; }
      return { ok: false, error: 'Go/WASM EngineBridge is not available.' };
    }

    isApplyingPresentation = true;
    setPresApprovalButtonsDisabled(true);
    try {
      const appliedPlan = pendingPresProposal.plan;
      const res = window.EngineBridge.applyAIPlan(appliedPlan, pendingPresProposal.baseRevision, true);
      const appliedOk = !!(res && !res.error && res.success !== false && res.snapshot && res.result && res.result.applied === true && Number(res.result.appliedActions) > 0);
      if (!appliedOk) {
        const errMsg = (res && res.error) || 'Go engine did not confirm any applied presentation changes.';
        if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = '❌ Apply rejected (scene unchanged): ' + errMsg; }
        if (typeof window.showStudioNotification === 'function') {
          window.showStudioNotification('AI presentation apply failed: ' + errMsg, 'error');
        }
        return { ok: false, error: errMsg };
      }

      syncAuthoritativeSnapshot(res.snapshot);
      if (window.PresentationManager) {
        if (typeof window.PresentationManager.syncFromEngine === 'function') {
          window.PresentationManager.syncFromEngine();
        } else if (typeof window.PresentationManager.refreshFromEngine === 'function') {
          window.PresentationManager.refreshFromEngine();
        }
      }
      const planJsonBox = el('aiPlanJsonInput');
      if (planJsonBox && appliedPlan) {
        planJsonBox.value = JSON.stringify(appliedPlan, null, 2);
      }

      const count = (res.result && res.result.appliedActions) || 0;
      pendingPresProposal = null;
      renderPresentationPreview(null);

      if (runAfterApply) {
        closeModal();
        if (typeof window.triggerRender === 'function') window.triggerRender();
        if (window.Stage && typeof window.Stage.fitToScreen === 'function') {
          try { window.Stage.fitToScreen(); } catch (_) {}
        } else if (window.StageViewport && typeof window.StageViewport.fitToScreen === 'function') {
          try { window.StageViewport.fitToScreen(); } catch (_) {}
        }
        const playRes = startPlaybackIfApplicable(appliedPlan, res.snapshot);
        if (statusEl) {
          statusEl.style.color = '#3fb950';
          statusEl.textContent = `✅ Editable presentation created (${count} atomic actions, rev ${res.revision}).`;
        }
        return { ok: true, mode: 'apply_and_run', appliedActions: count, revision: res.revision, playback: playRes };
      }

      if (statusEl) {
        statusEl.style.color = '#3fb950';
        statusEl.textContent = `✅ Editable presentation created (${count} atomic actions, rev ${res.revision}). Dialog kept open; press F5 to Present or Ctrl+Z to Undo.`;
      }
      return { ok: true, mode: 'apply', appliedActions: count, revision: res.revision, playback: { started: false, reason: 'apply_only' } };
    } catch (err) {
      if (statusEl) {
        statusEl.style.color = '#f85149';
        statusEl.textContent = '❌ Apply failed (scene unchanged): ' + (err && err.message ? err.message : String(err));
      }
      return { ok: false, error: err && err.message ? err.message : String(err) };
    } finally {
      isApplyingPresentation = false;
      setPresApprovalButtonsDisabled(false);
    }
  }

  function approveAndApplyPresentation() {
    return executePresentationApply({ runAfterApply: false });
  }

  function approveAndApplyAndRunPresentation() {
    return executePresentationApply({ runAfterApply: true });
  }

  function init() {
    const openBtn = el('btnHeaderAiAssistant');
    if (openBtn) openBtn.addEventListener('click', openModal);
    const closeBtn = el('btnAiModalClose');
    if (closeBtn) closeBtn.addEventListener('click', closeModal);

    ['author', 'presentation', 'guidance', 'settings', 'validator'].forEach((t) => {
      const btn = el('aiTabBtn_' + t);
      if (btn) btn.addEventListener('click', () => switchTab(t));
    });

    const incChk = el('aiIncludeContextChk');
    if (incChk) incChk.addEventListener('change', renderStatusBadge);

    const genBtn = el('btnAiGenerateProposal');
    if (genBtn) genBtn.addEventListener('click', generateProposal);
    const rejBtn = el('btnAiRejectProposal');
    if (rejBtn) rejBtn.addEventListener('click', rejectProposal);
    const appBtn = el('btnAiApproveApply');
    if (appBtn) appBtn.addEventListener('click', approveAndApplyProposal);
    const appRunBtn = el('btnAiApproveApplyAndRun');
    if (appRunBtn) appRunBtn.addEventListener('click', approveAndApplyAndRunProposal);

    const genPresBtn = el('btnAiGeneratePres');
    if (genPresBtn) genPresBtn.addEventListener('click', generatePresentationProposal);
    const rejPresBtn = el('btnAiRejectPres');
    if (rejPresBtn) rejPresBtn.addEventListener('click', rejectPresentationProposal);
    const appPresBtn = el('btnAiApprovePres');
    if (appPresBtn) appPresBtn.addEventListener('click', approveAndApplyPresentation);
    const appPresRunBtn = el('btnAiApprovePresAndRun');
    if (appPresRunBtn) appPresRunBtn.addEventListener('click', approveAndApplyAndRunPresentation);

    const askBtn = el('btnAiAskGuidance');
    if (askBtn) askBtn.addEventListener('click', askGuidance);

    const saveBtn = el('btnAiSaveConfig');
    if (saveBtn) saveBtn.addEventListener('click', () => saveConfig(false));

    const clearKeyBtn = el('btnAiClearKey');
    if (clearKeyBtn) clearKeyBtn.addEventListener('click', () => saveConfig(true));

    const valBtn = el('btnAiValidatePlan');
    if (valBtn) valBtn.addEventListener('click', validatePlanPreview);

    switchTab('author');
  }

  window.AIAssistant = {
    open: openModal,
    close: closeModal,
    refreshConfig: loadConfig,
    switchTab: switchTab,
    rejectProposal: rejectProposal,
    applyProposal: approveAndApplyProposal,
    applyAndRunProposal: approveAndApplyAndRunProposal,
    applyPresentationProposal: approveAndApplyPresentation,
    applyAndRunPresentationProposal: approveAndApplyAndRunPresentation,
    isApplying: () => isApplyingProposal || isApplyingPresentation,
    hasPlayableAnimation: hasPlayableAnimation,
    isReducedMotionPreferred: isReducedMotionPreferred,
    getPendingProposal: () => pendingProposal,
    _setPendingProposalForTest: (prop) => { pendingProposal = prop; renderProposalPreview(prop); }
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
