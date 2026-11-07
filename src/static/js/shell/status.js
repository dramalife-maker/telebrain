function stopPolls() {
  if (logsTimer) { clearInterval(logsTimer); logsTimer = null; }
}

async function shellJson(path) {
  const response = await fetch(path);
  if (!response.ok) throw new Error('無法連線');
  const body = await response.json();
  if (!body.ok) throw new Error('無法讀取');
  return body;
}

async function refreshBrain() {
  try {
    const body = await shellJson('/api/brain');
    const current = body.agent ? body.agent + ' / ' + (body.model || '預設模型') : '大腦未就緒';
    setText('brain-indicator', body.agent ? '大腦 ' + body.agent + ' · ' + (body.model || '預設模型') : current);
    setText('brain-current', current);
  } catch (_) {
    setText('brain-indicator', '大腦未就緒');
    setText('brain-current', '大腦未就緒');
  }
}

async function refreshShell() {
  await Promise.allSettled([refreshStatus(), refreshBrain()]);
}

async function refreshStatus() {
  let res;
  try { res = await shellJson('/api/status'); }
  catch (_) { setText('shell-runtime', '無法連線'); el('shell-runtime').dataset.mode = 'offline'; return; }
  setText('shell-runtime', res.mode === 'running' ? '運行中' : '設定模式');
  el('shell-runtime').dataset.mode = res.mode;
  if (typeof res.settings_pending_apply === 'boolean' && pendingApply !== res.settings_pending_apply) {
    pendingApply = res.settings_pending_apply;
    updateSettingsState();
  }
  setText('runtime-info', 'v' + res.version + ' · 已運行 ' + formatUptime(res.uptime_seconds));
  el('runtime-info').hidden = false;
  const modeEl = el('status-mode');
  const reasonEl = el('status-reason');
  const reasonRow = el('status-reason-row');
  if (res.mode === 'running') {
    modeEl.textContent = '服務運行中';
    reasonEl.textContent = '';
    reasonRow.hidden = true;
  } else {
    modeEl.textContent = '設定模式';
    const reason = res.reason || '';
    reasonEl.textContent = reason;
    reasonRow.hidden = !reason;
  }
  el('status-version').textContent = res.version || '';
  el('status-uptime').textContent = formatUptime(res.uptime_seconds);
}

function formatUptime(seconds) {
  const total = Math.max(0, Math.floor(Number(seconds) || 0));
  const days = Math.floor(total / 86400);
  const hours = Math.floor(total / 3600) % 24;
  const minutes = Math.floor(total / 60) % 60;
  if (days > 0) return days + ' 天 ' + hours + ' 小時';
  if (hours > 0) return hours + ' 小時 ' + minutes + ' 分';
  if (minutes > 0) return minutes + ' 分';
  return '不到 1 分鐘';
}

async function refreshLogs() {
  const pre = el('log-text');
  const nearBottom = pre.scrollHeight - pre.scrollTop - pre.clientHeight < 40;
  const res = await fetch('/api/logs').then(r => r.json());
  el('log-notice').textContent = res.notice || '';
  pre.textContent = res.text || '';
  if (nearBottom) pre.scrollTop = pre.scrollHeight;
}

function toolLoadFailure(name) {
  const notice = el(
    name === 'overview' ? 'overview-todos-error'
      : name === 'calendar' ? 'calendar-error'
      : name === 'logs' ? 'log-notice'
      : name + '-notice'
  );
  if (notice) { notice.hidden = false; notice.textContent = '無法載入，請確認服務仍在運行，再切換頁面重試。'; }
}
