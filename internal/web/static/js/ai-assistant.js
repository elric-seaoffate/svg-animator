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
      if (out.length === 0 && window.DiagramNodes && window.DiagramNodes.selectedNodeId) {
        const n = (window.DiagramNodes.nodes || []).find((x) => String(x.id) === String(window.DiagramNodes.selectedNodeId));
        if (n) out.push({ type: 'node', id: String(n.id), name: n.name || '', text: n.text || '' });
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
      const w = (el('canvasWidthInput') && el('canvasWidthInput').value) || '1280';
      const h = (el('canvasHeightInput') && el('canvasHeightInput').value) || '720';
      const nodes = (window.DiagramNodes && Array.isArray(window.DiagramNodes.nodes)) ? window.DiagramNodes.nodes.length : 0;
      const flows = (window.DataFlows && Array.isArray(window.DataFlows.flows)) ? window.DataFlows.flows.length : 0;
      const glows = (window.Glows && Array.isArray(window.Glows.glows)) ? window.Glows.glows.length : 0;
      const ripples = (window.Ripples && Array.isArray(window.Ripples.ripples)) ? window.Ripples.ripples.length : 0;
      const lites = (window.LiteEffects && Array.isArray(window.LiteEffects.effects)) ? window.LiteEffects.effects.length : 0;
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

    const htmlParts = [];
    sections.forEach((sec) => {
      const items = groups[sec.key];
      if (!items.length) return;
      htmlParts.push(`<div style="margin-bottom:6px;"><div style="color:${sec.color};font-weight:700;">${sec.label} (${items.length})</div>`);
      items.forEach((it) => {
        const tgt = it.target ? ` <code>${it.target}</code>` : '';
        htmlParts.push(`<div style="padding-left:10px;">• <code>${it.type}</code>${tgt} — ${it.summary}</div>`);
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
      if (statusEl) { statusEl.style.color = '#79c0ff'; statusEl.textContent = 'Proposal validated. Review the preview above and click Approve & Apply or Reject.'; }
    } catch (err) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Proposal failed: ' + err.message; }
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function rejectProposal() {
    pendingProposal = null;
    renderProposalPreview(null);
    const statusEl = el('aiAuthorStatusOutput');
    if (statusEl) {
      statusEl.style.color = '#8b949e';
      statusEl.textContent = 'Proposal rejected. Your project was not modified.';
    }
  }

  function approveAndApplyProposal() {
    const statusEl = el('aiAuthorStatusOutput');
    if (!pendingProposal || !pendingProposal.plan) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'No pending proposal to apply.'; }
      return;
    }
    if (!window.EngineBridge || typeof window.EngineBridge.applyAIPlan !== 'function') {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'Go/WASM EngineBridge is not available.'; }
      return;
    }
    const res = window.EngineBridge.applyAIPlan(pendingProposal.plan, pendingProposal.baseRevision, true);
    if (!res || res.error || res.success === false) {
      if (statusEl) {
        statusEl.style.color = '#f85149';
        statusEl.textContent = '❌ Apply rejected (scene unchanged): ' + ((res && res.error) || 'Unknown error');
      }
      return;
    }
    if (res.snapshot && window.AppCoordinator && typeof window.AppCoordinator.syncFromGoSnapshot === 'function') {
      window.AppCoordinator.syncFromGoSnapshot(res.snapshot);
    }
    if (typeof window.triggerRender === 'function') {
      window.triggerRender();
    }
    if (window.HistoryManager && typeof window.HistoryManager.updateUI === 'function') {
      window.HistoryManager.updateUI();
    }
    const count = (res.result && res.result.appliedActions) || 0;
    pendingProposal = null;
    renderProposalPreview(null);
    if (statusEl) {
      statusEl.style.color = '#3fb950';
      statusEl.textContent = `✅ Applied ${count} action(s) atomically (rev ${res.revision}). Use Undo (Ctrl+Z) to revert or Redo (Ctrl+Y) to reapply.`;
    }
    if (typeof window.showStudioToast === 'function') {
      window.showStudioToast(`AI plan applied (${count} actions) — Ctrl+Z to undo`, 'success');
    }
  }

  function openModal() {
    const modal = el('aiAssistantModal');
    if (!modal) return;
    modal.style.display = 'flex';
    updateSelectionSummaryBar();
    loadConfig();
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
    const parts = [];
    if (pp && Array.isArray(pp.slides) && pp.slides.length > 0) {
      parts.push('<div style="color:#79c0ff;font-weight:700;margin-bottom:4px;">📽️ Storyboard Slides (' + pp.slides.length + ')</div>');
      pp.slides.forEach((sl) => {
        parts.push(`<div style="padding-left:8px;margin-bottom:3px;"><strong>${sl.index}. ${sl.title}</strong> — ${sl.transitionType} (${sl.transitionDur}s) + hold ${sl.holdDur}s${sl.cameraSummary ? ' | Cam: ' + sl.cameraSummary : ''}${sl.opticalPreset ? ' | Optics: ' + sl.opticalPreset : ''}${sl.notes ? '<br><span style="color:#8b949e;padding-left:12px;">' + sl.notes + '</span>' : ''}</div>`);
      });
    }
    const diffs = (proposal.validation && proposal.validation.diffPreview) || [];
    const objDiffs = diffs.filter((d) => !String(d.type).startsWith('presentation.'));
    if (objDiffs.length > 0) {
      parts.push('<div style="color:#3fb950;font-weight:700;margin:6px 0 4px 0;">🧩 Editable Scene Objects &amp; Animations (' + objDiffs.length + ')</div>');
      objDiffs.forEach((d) => {
        parts.push(`<div style="padding-left:8px;">• <code>${d.type}</code> — ${d.summary}</div>`);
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
    pendingPresProposal = null;
    renderPresentationPreview(null);
    const statusEl = el('aiPresStatusOutput');
    if (statusEl) {
      statusEl.style.color = '#8b949e';
      statusEl.textContent = 'Presentation proposal rejected. Your project was not modified.';
    }
  }

  function approveAndApplyPresentation() {
    const statusEl = el('aiPresStatusOutput');
    if (!pendingPresProposal || !pendingPresProposal.plan) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = 'No pending presentation proposal.'; }
      return;
    }
    const res = window.EngineBridge && window.EngineBridge.applyAIPlan(pendingPresProposal.plan, pendingPresProposal.baseRevision, true);
    if (!res || res.error || res.success === false) {
      if (statusEl) { statusEl.style.color = '#f85149'; statusEl.textContent = '❌ Apply rejected (scene unchanged): ' + ((res && res.error) || 'Unknown error'); }
      return;
    }
    if (res.snapshot && window.AppCoordinator && typeof window.AppCoordinator.syncFromGoSnapshot === 'function') {
      window.AppCoordinator.syncFromGoSnapshot(res.snapshot);
    }
    if (window.PresentationManager && typeof window.PresentationManager.refreshFromEngine === 'function') {
      window.PresentationManager.refreshFromEngine();
    }
    if (typeof window.triggerRender === 'function') window.triggerRender();
    if (window.HistoryManager && typeof window.HistoryManager.updateUI === 'function') window.HistoryManager.updateUI();
    const count = (res.result && res.result.appliedActions) || 0;
    pendingPresProposal = null;
    renderPresentationPreview(null);
    if (statusEl) {
      statusEl.style.color = '#3fb950';
      statusEl.textContent = `✅ Editable presentation created (${count} atomic actions, rev ${res.revision}). Edit slides/objects freely, press F5 to Present, or Ctrl+Z to Undo.`;
    }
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

    const genPresBtn = el('btnAiGeneratePres');
    if (genPresBtn) genPresBtn.addEventListener('click', generatePresentationProposal);
    const rejPresBtn = el('btnAiRejectPres');
    if (rejPresBtn) rejPresBtn.addEventListener('click', rejectPresentationProposal);
    const appPresBtn = el('btnAiApprovePres');
    if (appPresBtn) appPresBtn.addEventListener('click', approveAndApplyPresentation);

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
    getPendingProposal: () => pendingProposal
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
