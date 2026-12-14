/**
 * stage24-orchestration.js — Stage 24 Thin Browser Presentation Adapter
 *
 * Connects Studio GUI (#workflowStudioModal) to Go Workflow Engine HTTP endpoints:
 *  - POST /api/workflow/v1/projects/{id}/impact
 *  - GET  /api/workflow/v1/projects/{id}/checkpoints
 *  - POST /api/workflow/v1/projects/{id}/recover
 *  - POST /api/workflow/v1/projects/{id}/resume
 *  - GET  /api/workflow/v1/libraries
 *  - POST /api/workflow/v1/libraries/components
 *  - POST /api/workflow/v1/libraries/components/restore
 *
 * Zero shadow orchestration, validation, or library business logic in JavaScript —
 * Go remains the single authoritative engine per AGENTS.md.
 */
(function (global) {
  'use strict';

  function esc(str) {
    return String(str == null ? '' : str)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;');
  }

  const Stage24Orchestration = {
    _initialized: false,

    init() {
      if (this._initialized) return;
      this._initialized = true;

      const bind = (id, fn) => {
        const el = document.getElementById(id);
        if (el) el.addEventListener('click', fn);
      };

      bind('s24BtnPlanImpact', () => this.planImpact());
      bind('s24BtnRefreshCheckpoints', () => this.refreshCheckpoints());
      bind('s24BtnRecoverRuns', () => this.recoverRuns());
      bind('s24BtnResumeRun', () => this.resumeRun());
      bind('s24BtnRefreshLibraries', () => this.refreshLibraries());
      bind('s24BtnPublishComp', () => this.publishComponent());
      bind('s24BtnRestoreLibComp', () => this.restoreLibraryComponent());
    },

    _setStatus(msg, isError) {
      const el = document.getElementById('wfStudioStatus');
      if (el) {
        el.textContent = msg;
        el.style.color = isError ? '#f87171' : '#38bdf8';
      }
    },

    _activeProjectId() {
      const sel = document.getElementById('wfProjectSelect');
      if (sel && sel.value) return sel.value.trim();
      if (global.WorkflowStudio && global.WorkflowStudio._activeProjectId) {
        return global.WorkflowStudio._activeProjectId;
      }
      return '';
    },

    formatImpactReport(rep) {
      if (!rep || typeof rep !== 'object') return 'No impact report available.';
      const createN = (rep.tasksToCreate || []).length;
      const updateN = (rep.tasksToUpdate || []).length;
      const rerunN = (rep.tasksToRerun || []).length;
      const unchangedN = (rep.tasksUnchanged || []).length;
      const lines = [
        `Project: ${rep.projectId || '?'} | Scope: ${rep.scope || 'full'} | Planned: ${rep.totalPlannedTasks || 0}`,
        `Create: ${createN} | Update: ${updateN} | Rerun: ${rerunN} | Unchanged: ${unchangedN}`,
        `Approval Required: ${rep.approvalRequired ? 'YES' : 'no'} | Supersede Approved: ${rep.supersedeApprovalRequired ? 'YES' : 'no'}`,
        `Estimated Workload: ${rep.estimatedDurationMs || 0} ms (${rep.estimationBasis || 'n/a'})`,
      ];
      if ((rep.componentsAffected || []).length > 0) {
        lines.push(`Components Affected: ${rep.componentsAffected.join(', ')}`);
      }
      if ((rep.downstreamDependencies || []).length > 0) {
        lines.push(`Downstream Dependencies: ${rep.downstreamDependencies.join(', ')}`);
      }
      if ((rep.approvedArtifactsSuperseded || []).length > 0) {
        lines.push(`Approved Artifacts Superseded: ${rep.approvedArtifactsSuperseded.join(', ')}`);
      }
      if ((rep.outputsToRegenerate || []).length > 0) {
        lines.push('Outputs To Regenerate:');
        rep.outputsToRegenerate.forEach((o) => lines.push(`  • ${o}`));
      }
      return lines.join('\n');
    },

    formatCheckpointList(data) {
      if (!data || typeof data !== 'object') return 'No checkpoint records loaded.';
      const runs = data.runs || [];
      const cps = data.checkpoints || [];
      const lines = [`Project: ${data.projectId || '?'} | Runs: ${runs.length} | Active Run: ${data.runId || 'none'}`];
      runs.slice(0, 6).forEach((r) => {
        lines.push(`  [RUN] ${r.runId} | status=${r.status} | ${r.completedTasks || 0}/${r.totalTasks || 0} done | scope=${r.scope || 'full'}`);
      });
      if (cps.length > 0) {
        lines.push('Checkpoints:');
        cps.forEach((cp) => {
          const hashShort = cp.artifactSha256 ? cp.artifactSha256.slice(0, 12) : '-';
          lines.push(`  • ${cp.taskKey} [${cp.status}] v${cp.version || 0} (${cp.durationMs || 0}ms, sha=${hashShort})`);
        });
      }
      return lines.join('\n');
    },

    formatLibraryList(data) {
      const libs = (data && data.libraries) || [];
      if (libs.length === 0) return 'No shared component or theme libraries published yet.';
      const lines = [`Shared Libraries (${libs.length}):`];
      libs.forEach((lib) => {
        const comps = Object.values(lib.components || {});
        const themes = Object.values(lib.themes || {});
        lines.push(`[LIB] ${lib.libraryName} — ${comps.length} component(s), ${themes.length} theme(s)`);
        comps.forEach((c) => {
          const vers = (c.versions || []).map((v) => v.version).join(', ');
          lines.push(`  • component ${c.qualifiedName} (active: ${c.activeVersion}; versions: ${vers})`);
        });
        themes.forEach((t) => {
          const vers = (t.versions || []).map((v) => v.version).join(', ');
          lines.push(`  • theme ${t.name} (active: ${t.activeVersion}; versions: ${vers})`);
        });
      });
      return lines.join('\n');
    },

    async planImpact() {
      const pid = this._activeProjectId();
      if (!pid) {
        this._setStatus('Select a workflow project first to compute dry-run impact.', true);
        return null;
      }
      const scopeEl = document.getElementById('wfScopeInput');
      const scope = (scopeEl && scopeEl.value.trim()) || 'full';
      try {
        const resp = await fetch(`/api/workflow/v1/projects/${encodeURIComponent(pid)}/impact`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ scope }),
        });
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Impact error: ' + (data.message || data.error || resp.status), true);
          return null;
        }
        const out = document.getElementById('s24ImpactOutput');
        if (out) out.textContent = this.formatImpactReport(data);
        this._setStatus(`Dry-run impact ready for ${pid} (${scope}): ${data.totalPlannedTasks} task(s).`);
        return data;
      } catch (err) {
        this._setStatus('Impact request failed: ' + err.message, true);
        return null;
      }
    },

    async refreshCheckpoints() {
      const pid = this._activeProjectId();
      if (!pid) {
        this._setStatus('Select a workflow project first to inspect checkpoints.', true);
        return null;
      }
      const runInput = document.getElementById('s24ResumeRunId');
      const runQ = runInput && runInput.value.trim() ? `?runId=${encodeURIComponent(runInput.value.trim())}` : '';
      try {
        const resp = await fetch(`/api/workflow/v1/projects/${encodeURIComponent(pid)}/checkpoints${runQ}`);
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Checkpoints error: ' + (data.message || resp.status), true);
          return null;
        }
        if (runInput && !runInput.value.trim() && data.runId) {
          runInput.value = data.runId;
        }
        const box = document.getElementById('s24CheckpointsList');
        if (box) box.textContent = this.formatCheckpointList(data);
        this._setStatus(`Loaded ${(data.checkpoints || []).length} checkpoint(s) for ${pid}.`);
        return data;
      } catch (err) {
        this._setStatus('Checkpoint load failed: ' + err.message, true);
        return null;
      }
    },

    async recoverRuns() {
      const pid = this._activeProjectId();
      if (!pid) {
        this._setStatus('Select a workflow project first to reconcile interrupted runs.', true);
        return null;
      }
      try {
        const resp = await fetch(`/api/workflow/v1/projects/${encodeURIComponent(pid)}/recover`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: '{}',
        });
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Recovery failed: ' + (data.message || resp.status), true);
          return null;
        }
        const runInput = document.getElementById('s24ResumeRunId');
        if (runInput && data.resumableRunIds && data.resumableRunIds.length > 0) {
          runInput.value = data.resumableRunIds[0];
        }
        this._setStatus(
          `Recovered ${data.recoveredRuns || 0} run(s): ${data.verifiedCheckpoints || 0} verified, ${data.reconciledForRetry || 0} marked for retry.`
        );
        await this.refreshCheckpoints();
        return data;
      } catch (err) {
        this._setStatus('Recovery error: ' + err.message, true);
        return null;
      }
    },

    async resumeRun() {
      const pid = this._activeProjectId();
      const runInput = document.getElementById('s24ResumeRunId');
      const runId = (runInput && runInput.value.trim()) || '';
      const retryEl = document.getElementById('s24MaxRetries');
      const maxRetries = retryEl ? parseInt(retryEl.value, 10) || 0 : 0;
      if (!pid || !runId) {
        this._setStatus('Select a project and enter a Run ID to resume from checkpoints.', true);
        return null;
      }
      try {
        const resp = await fetch(`/api/workflow/v1/projects/${encodeURIComponent(pid)}/resume`, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ runId, approved: true, supersedeApproved: true, maxRetries }),
        });
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Resume failed: ' + (data.error || data.message || resp.status), true);
          return null;
        }
        this._setStatus(
          `Resumed ${runId}: status=${data.run && data.run.status}, skippedVerified=${data.skippedVerifiedTasks || 0}.`
        );
        await this.refreshCheckpoints();
        return data;
      } catch (err) {
        this._setStatus('Resume error: ' + err.message, true);
        return null;
      }
    },

    async refreshLibraries() {
      try {
        const resp = await fetch('/api/workflow/v1/libraries');
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Library list error: ' + (data.message || resp.status), true);
          return null;
        }
        const box = document.getElementById('s24LibraryList');
        if (box) box.textContent = this.formatLibraryList(data);
        this._setStatus(`Loaded ${data.count || 0} shared library(ies).`);
        return data;
      } catch (err) {
        this._setStatus('Library refresh failed: ' + err.message, true);
        return null;
      }
    },

    async publishComponent() {
      const library = (document.getElementById('s24LibName') || {}).value || '';
      const projectId = ((document.getElementById('s24LibProjectId') || {}).value || '').trim() || this._activeProjectId();
      const component = ((document.getElementById('s24LibCompName') || {}).value || '').trim();
      const version = ((document.getElementById('s24LibVersion') || {}).value || '').trim();
      if (!library.trim() || !projectId || !component) {
        this._setStatus('Provide Library name, Project ID, and Component qualifiedName to publish.', true);
        return null;
      }
      try {
        const resp = await fetch('/api/workflow/v1/libraries/components', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ library: library.trim(), projectId, component, version }),
        });
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Publish failed: ' + (data.message || data.error || resp.status), true);
          return null;
        }
        this._setStatus(`Published ${data.qualifiedName}@${data.version} to ${data.library}.`);
        await this.refreshLibraries();
        return data;
      } catch (err) {
        this._setStatus('Publish error: ' + err.message, true);
        return null;
      }
    },

    async restoreLibraryComponent() {
      const library = ((document.getElementById('s24LibName') || {}).value || '').trim();
      const component = ((document.getElementById('s24LibCompName') || {}).value || '').trim();
      const version = ((document.getElementById('s24LibRestoreVer') || {}).value || '').trim();
      if (!library || !component || !version) {
        this._setStatus('Provide Library, Component qualifiedName, and target Version to restore.', true);
        return null;
      }
      try {
        const resp = await fetch('/api/workflow/v1/libraries/components/restore', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ library, component, version }),
        });
        const data = await resp.json();
        if (!resp.ok) {
          this._setStatus('Library restore failed: ' + (data.message || resp.status), true);
          return null;
        }
        this._setStatus(`Restored ${component} in ${library} to active v${data.activeVersion}.`);
        await this.refreshLibraries();
        return data;
      } catch (err) {
        this._setStatus('Library restore error: ' + err.message, true);
        return null;
      }
    },
  };

  global.Stage24Orchestration = Stage24Orchestration;
  if (typeof document !== 'undefined') {
    if (document.readyState === 'loading') {
      document.addEventListener('DOMContentLoaded', () => Stage24Orchestration.init());
    } else {
      Stage24Orchestration.init();
    }
  }
})(typeof window !== 'undefined' ? window : globalThis);
