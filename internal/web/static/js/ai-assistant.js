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

  function el(id) {
    return document.getElementById(id);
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
    ['guidance', 'settings', 'validator'].forEach((t) => {
      const pane = el('aiTabPane_' + t);
      const btn = el('aiTabBtn_' + t);
      if (pane) pane.style.display = (t === tabName) ? 'flex' : 'none';
      if (btn) {
        btn.style.background = (t === tabName) ? '#1f6feb' : '#21262d';
        btn.style.color = (t === tabName) ? '#ffffff' : '#c9d1d9';
      }
    });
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

  function openModal() {
    const modal = el('aiAssistantModal');
    if (!modal) return;
    modal.style.display = 'flex';
    loadConfig();
  }

  function closeModal() {
    const modal = el('aiAssistantModal');
    if (modal) modal.style.display = 'none';
  }

  function init() {
    const openBtn = el('btnHeaderAiAssistant');
    if (openBtn) openBtn.addEventListener('click', openModal);
    const closeBtn = el('btnAiModalClose');
    if (closeBtn) closeBtn.addEventListener('click', closeModal);

    ['guidance', 'settings', 'validator'].forEach((t) => {
      const btn = el('aiTabBtn_' + t);
      if (btn) btn.addEventListener('click', () => switchTab(t));
    });

    const incChk = el('aiIncludeContextChk');
    if (incChk) incChk.addEventListener('change', renderStatusBadge);

    const askBtn = el('btnAiAskGuidance');
    if (askBtn) askBtn.addEventListener('click', askGuidance);

    const saveBtn = el('btnAiSaveConfig');
    if (saveBtn) saveBtn.addEventListener('click', () => saveConfig(false));

    const clearKeyBtn = el('btnAiClearKey');
    if (clearKeyBtn) clearKeyBtn.addEventListener('click', () => saveConfig(true));

    const valBtn = el('btnAiValidatePlan');
    if (valBtn) valBtn.addEventListener('click', validatePlanPreview);

    switchTab('guidance');
  }

  window.AIAssistant = {
    open: openModal,
    close: closeModal,
    refreshConfig: loadConfig,
    switchTab: switchTab
  };

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else {
    init();
  }
})();
