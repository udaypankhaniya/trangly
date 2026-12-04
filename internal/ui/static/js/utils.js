/**
 * utils.js — Shared utility functions used across all pages.
 * Loaded globally via base layout before page-specific scripts.
 */

/**
 * timeAgo returns a human-readable relative time string.
 * @param {string} dateStr - ISO 8601 date string
 * @returns {string} e.g. "just now", "5s ago", "3m ago", "2h ago", "yesterday", "5d ago"
 */
function timeAgo(dateStr) {
  if (!dateStr) return '';
  const d = new Date(dateStr);
  const now = Date.now();
  const sec = Math.floor((now - d.getTime()) / 1000);
  if (sec < 5) return 'just now';
  if (sec < 60) return sec + 's ago';
  const min = Math.floor(sec / 60);
  if (min < 60) return min + 'm ago';
  const hr = Math.floor(min / 60);
  if (hr < 24) return hr + 'h ago';
  const days = Math.floor(hr / 24);
  if (days === 1) return 'yesterday';
  if (days < 30) return days + 'd ago';
  return d.toLocaleDateString();
}

/**
 * duration returns a human-readable duration between two timestamps.
 * @param {string} startStr - ISO 8601 start time
 * @param {string} endStr   - ISO 8601 end time
 * @returns {string} e.g. "12s", "3m 45s"
 */
function duration(startStr, endStr) {
  if (!startStr || !endStr) return '';
  const ms = new Date(endStr) - new Date(startStr);
  if (ms < 0) return '';
  const sec = Math.floor(ms / 1000);
  if (sec < 60) return sec + 's';
  const min = Math.floor(sec / 60);
  const rem = sec % 60;
  return min + 'm ' + rem + 's';
}

/**
 * pipelinePhases returns the pipeline steps shown for a project's deploy mode.
 * @param {string} deployMode - "rebuild" or "hot_swap"
 * @returns {string[]}
 */
function pipelinePhases(deployMode) {
  if (deployMode === 'hot_swap') {
    return ['fetch', 'hot_swap', 'cleanup'];
  }
  return ['fetch', 'build', 'health_check', 'swap', 'cleanup'];
}

/**
 * pipelinePhaseState returns 'done', 'active' or 'pending' for one phase of a
 * job's pipeline. A failed job's error names the stage that failed as
 * "pipeline[stage]"; that stage is shown as active.
 * @param {object} job        - deploy job with status and error
 * @param {string} deployMode - "rebuild" or "hot_swap"
 * @param {string} phase      - one of pipelinePhases(deployMode)
 * @returns {string}
 */
function pipelinePhaseState(job, deployMode, phase) {
  if (!job) return 'pending';
  if (job.status === 'success') return 'done';

  const isHotSwap = deployMode === 'hot_swap';
  // Job status values in pipeline order, and the status each phase runs in.
  const order = isHotSwap
    ? ['running', 'hot_swapping', 'success']
    : ['running', 'building', 'health_check', 'swapping', 'success'];
  const phaseStatus = isHotSwap
    ? { fetch: 'running', hot_swap: 'hot_swapping', cleanup: 'success' }
    : { fetch: 'running', build: 'building', health_check: 'health_check', swap: 'swapping', cleanup: 'success' };

  let current = job.status;
  if (job.status === 'failed') {
    current = 'running';
    const m = job.error?.match(/pipeline\[(\w+)]/);
    // Cleanup never fails a job, so only the earlier stages are matched.
    if (m && m[1] !== 'cleanup' && phaseStatus[m[1]]) {
      current = phaseStatus[m[1]];
    }
  }

  const cur = order.indexOf(current);
  const pidx = order.indexOf(phaseStatus[phase]);
  if (cur < 0) return 'pending';
  if (pidx < cur) return 'done';
  if (pidx === cur) return 'active';
  return 'pending';
}

/**
 * pipelineStepClasses returns the CSS classes for one pipeline step button.
 * @returns {object} Alpine :class object
 */
function pipelineStepClasses(job, deployMode, phase, selectedPhase) {
  const state = pipelinePhaseState(job, deployMode, phase);
  const isFailed = state === 'active' && job?.status === 'failed';
  return {
    'ps-step--active':   state === 'active' && !isFailed,
    'ps-step--done':     state === 'done',
    'ps-step--pending':  state === 'pending',
    'ps-step--failed':   isFailed,
    'ps-step--selected': selectedPhase === phase,
  };
}

/**
 * scrollLogToPhase scrolls #log-output to the first log line that mentions phase.
 * @param {string[]} logLines - the lines rendered as .log-line elements
 * @param {string}   phase    - pipeline phase name, e.g. "health_check"
 */
function scrollLogToPhase(logLines, phase) {
  const el = document.getElementById('log-output');
  if (!el || logLines.length === 0) return;
  const keyword = phase.replace(/_/g, ' ').toLowerCase();
  const idx = logLines.findIndex(l =>
    l.toLowerCase().includes(keyword) || l.toLowerCase().includes(phase.toLowerCase())
  );
  if (idx < 0) return;
  const lineEls = el.querySelectorAll('.log-line');
  if (lineEls[idx]) lineEls[idx].scrollIntoView({ behavior: 'smooth', block: 'start' });
}

window.timeAgo = timeAgo;
window.duration = duration;
window.pipelinePhases = pipelinePhases;
window.pipelinePhaseState = pipelinePhaseState;
window.pipelineStepClasses = pipelineStepClasses;
window.scrollLogToPhase = scrollLogToPhase;
