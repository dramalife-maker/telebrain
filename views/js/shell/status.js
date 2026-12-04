function stopPolls() {
  if (typeof stopAdviceThread === 'function') stopAdviceThread();
}

async function shellJson(path) {
  const response = await fetch(path);
  if (!response.ok) throw new Error('無法連線');
  const body = await response.json();
  if (!body.ok) throw new Error('無法讀取');
  return body;
}

// renderBrainStatus 在頁首寫「名稱 agent · 模型」、在設定的目前使用寫「agent / 模型」；沒有 agent 時兩處都是「名稱未就緒」。
function renderBrainStatus(agent, model) {
  const indicator = el('brain-indicator');
  const current = el('brain-current');
  if (!agent) {
    indicator.replaceChildren(assistantNameNode(), '未就緒');
    current.replaceChildren(assistantNameNode(), '未就緒');
    return;
  }
  indicator.replaceChildren(assistantNameNode(), ` ${agent} · ${model || '預設模型'}`);
  current.textContent = `${agent} / ${model || '預設模型'}`;
}

async function refreshBrain() {
  try {
    const body = await shellJson('/api/brain');
    renderBrainStatus(body.agent, body.model);
  } catch (_) {
    renderBrainStatus();
  }
}

function updateInboxBadge(pendingCount) {
  const badge = el('inbox-badge');
  if (!badge) return;
  const count = Number(pendingCount);
  if (count > 0) {
    badge.textContent = String(count);
    badge.hidden = false;
  } else {
    badge.textContent = '';
    badge.hidden = true;
  }
}

async function refreshInboxBadge() {
  try {
    const res = await fetch('/api/inbox');
    if (!res.ok) {
      if (typeof updateOverviewInboxEntry === 'function') {
        updateOverviewInboxEntry({ error: true });
      }
      return;
    }
    const body = await res.json();
    if (!body || !body.ok || body.enabled === false) {
      updateInboxBadge(0);
      if (typeof updateOverviewInboxEntry === 'function') {
        updateOverviewInboxEntry(body || { enabled: false });
      }
      return;
    }
    updateInboxBadge(body.pending_count || 0);
    if (typeof updateOverviewInboxEntry === 'function') {
      updateOverviewInboxEntry(body);
    }
  } catch (_) {
    if (typeof updateOverviewInboxEntry === 'function') {
      updateOverviewInboxEntry({ error: true });
    }
  }
}

async function refreshShell() {
  const tasks = [refreshStatus(), refreshBrain(), refreshInboxBadge()];
  if (typeof refreshAdviceThread === 'function') tasks.push(refreshAdviceThread());
  await Promise.allSettled(tasks);
}

let consecutiveStatusFailures = 0;
let lastSuccessfulStatusTime = null;
let lastStatusWasUnreachable = false;

function formatStatusTime(date) {
  if (!date) return '';
  try {
    const dtf = new Intl.DateTimeFormat('zh-Hant', {
      hour: '2-digit', minute: '2-digit', second: '2-digit',
      hour12: false,
      timeZone: TAIWAN_TIMEZONE
    });
    return dtf.format(date);
  } catch (_) {
    return date.toLocaleTimeString();
  }
}

async function refreshStatus() {
  let res;
  try {
    res = await shellJson('/api/status');
  } catch (_) {
    consecutiveStatusFailures++;
    setText('shell-runtime', '無法連線');
    el('shell-runtime').dataset.mode = 'offline';
    if (consecutiveStatusFailures >= 2) {
      lastStatusWasUnreachable = true;
      const banner = el('service-unreachable-banner');
      if (banner) {
        banner.hidden = false;
        const timeEl = el('service-unreachable-time');
        if (timeEl && lastSuccessfulStatusTime) {
          timeEl.textContent = '（上次成功：' + formatStatusTime(lastSuccessfulStatusTime) + '）';
        }
      }
    }
    return;
  }

  const wasUnreachable = lastStatusWasUnreachable || consecutiveStatusFailures >= 2;
  consecutiveStatusFailures = 0;
  lastSuccessfulStatusTime = new Date();

  if (wasUnreachable) {
    lastStatusWasUnreachable = false;
    const banner = el('service-unreachable-banner');
    if (banner) banner.hidden = true;
    const announce = el('service-reconnected-announce');
    if (announce) {
      announce.textContent = '已重新連線';
    }
    if (typeof activeTool !== 'undefined' && activeTool && typeof showTool === 'function') {
      showTool(activeTool);
    }
  }

  if (el('shell-runtime').dataset.liveDown === '1') {
    setText('shell-runtime', '連線中斷，重新連線中…');
    el('shell-runtime').dataset.mode = 'offline';
  } else {
    setText('shell-runtime', res.mode === 'running' ? '運行中' : '設定模式');
    el('shell-runtime').dataset.mode = res.mode;
  }
  if (typeof res.settings_pending_apply === 'boolean' && pendingApply !== res.settings_pending_apply) {
    pendingApply = res.settings_pending_apply;
    updateSettingsState();
  }
  updatePortConflict(res);
  setText('runtime-info', 'v' + res.version + ' · 已運行 ' + formatUptime(res.uptime_seconds) + (res.updateAvailable ? ' · 有新版' : ''));
  el('runtime-info').hidden = false;
  if (typeof syncChangelogIndicator === 'function') syncChangelogIndicator(res.version);
  const banner = el('status-reason-banner');
  const reasonEl = el('status-reason');
  if (banner && reasonEl) {
    if (res.mode === 'setup' && res.reason) {
      banner.hidden = false;
      reasonEl.textContent = res.reason;
    } else {
      banner.hidden = true;
      reasonEl.textContent = '';
    }
  }
}

const serviceRetryBtn = el('service-retry-btn');
if (serviceRetryBtn) {
  serviceRetryBtn.addEventListener('click', () => {
    refreshStatus();
  });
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

function toolLoadFailure(name, err) {
  const retryFn = () => {
    if (name === 'settings') {
      if (typeof load === 'function') {
        withToolLoading('settings', () => load()).catch(e => toolLoadFailure('settings', e));
      }
    } else if (typeof showTool === 'function') {
      showTool(name);
    }
  };
  if (typeof showToolError === 'function') {
    showToolError(name, err, retryFn);
  }
}
