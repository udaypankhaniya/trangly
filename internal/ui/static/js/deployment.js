/**
 * deployment.js — DeploymentPage class for viewing a single deployment's details and logs.
 * Similar to the project detail page but focused on one deployment.
 */

class DeploymentPage {
  constructor() {
    this.mobileMenuOpen = false;
    this.deployment = null;
    this.loadError = '';
    this.logLines = [];
    this._logSource = null;
    this.selectedPhase = null;
  }

  // ── Lifecycle ─────────────────────────────────────────────────

  async init() {
    api.requireAuth();
    const id = new URLSearchParams(window.location.search).get('id');
    if (!id) {
      this.loadError = 'No deployment ID provided.';
      return;
    }
    await this._loadDeployment(id);
  }

  destroy() {
    this._closeLogStream();
  }

  // ── Data Loading ──────────────────────────────────────────────

  async _loadDeployment(id) {
    const { ok, data } = await api.get('/api/deployments/' + id);
    if (!ok) {
      this.loadError = data?.error || 'Failed to load deployment.';
      return;
    }
    this.deployment = data;
    this._startLogStream(id);
  }

  // ── Log Streaming ─────────────────────────────────────────────

  _startLogStream(jobId) {
    this._closeLogStream();
    this.logLines = [];
    const es = api.stream('/api/deployments/' + jobId + '/logs');
    this._logSource = es;

    es.onmessage = (e) => {
      this.logLines.push(e.data);
      this.$nextTick(() => {
        const el = document.getElementById('log-output');
        if (el) el.scrollTop = el.scrollHeight;
      });
    };
    es.addEventListener('done', () => es.close());
    es.onerror = () => es.close();
  }

  _closeLogStream() {
    if (this._logSource) {
      this._logSource.close();
      this._logSource = null;
    }
  }

  // ── Pipeline Phase Logic ──────────────────────────────────────

  get pipelinePhases() {
    return pipelinePhases(this.deployment?.deploy_mode);
  }

  phaseState(phase) {
    return pipelinePhaseState(this.deployment, this.deployment?.deploy_mode, phase);
  }

  pipelineStepClass(phase) {
    return pipelineStepClasses(this.deployment, this.deployment?.deploy_mode, phase, this.selectedPhase);
  }

  selectPhase(phase) {
    this.selectedPhase = phase;
    scrollLogToPhase(this.logLines, phase);
  }

  // ── Time Helpers ──────────────────────────────────────────────

  timeAgo(d) { return timeAgo(d); }
  duration(s, e) { return duration(s, e); }
}

document.addEventListener('alpine:init', () => {
  Alpine.data('deploymentPage', () => new DeploymentPage());
});
