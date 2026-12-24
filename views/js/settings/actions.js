// 必須與 application/settings/dto 的 NoticeFirstRun 相同。
const SETTINGS_FIRST_RUN_NOTICE = '尚未建立設定，填好後按儲存即可';

async function load() {
  const seen = currentView();
  settingsBusy = '載入中…';
  form.inert = true;
  form.setAttribute('aria-busy', 'true');
  updateSettingsState();
  try {
    const res = await fetch('/settings/api/config').then(r => {
      if (!r.ok) throw new Error('無法讀取設定');
      return r.json();
    });
    if (res.ok === false) throw new Error(res.error || '無法讀取設定');
    // 首次設定畫面沒有「儲存」鈕，不顯示首次啟動的提示
    if (res.notice && !(res.source === 'template' && res.notice === SETTINGS_FIRST_RUN_NOTICE)) showBanner('info', res.notice);
    else clearBanner();
    settingsDefaults = res.defaults || null;
    settingsSource = res.source;
    const completion = new URLSearchParams(location.search);
    settingsSecretHints = res.secret_hints || {};
    applyAssistantName(res.config?.brain?.display_name);
    fillForm(res.config || {});
    applyTodoSyncFeature(!!res.config?.features?.todo_sync);
    applyInboxTabVisibility(res.config?.inbox?.show_tab);
    if (res.source === 'template') {
      setSimpleMode(true);
    } else if (res.source === 'store') {
      setSimpleMode(false);
    } else {
      setSimpleMode(false);
    }
    // collect 以 savedConfig 為底，必須先換成這次讀到的整份設定
    savedConfig = res.config || null;
    savedConfig = collect();
    savedBaseline = configSnapshot(savedConfig);
    closeSettingsEdits();
    el('settings-conflict').hidden = true;
    updateSettingsState();
    if (typeof clearToolError === 'function') clearToolError('settings');
    const now = currentView();
    // 讀設定期間 view 已變就不再 showTool；變了代表另一個呼叫已經打開該畫面。首次設定一律打開精靈。
    if (simpleMode || (now.tool === seen.tool && now.section === seen.section)) showTool(seen.tool, seen.section);
    if (res.source === 'store' && completion.get('setup') === 'done') {
      showTool('settings', 'chat');
      showCompletionView(completion.get('from_port'));
    }
    if (res.source === 'store' && completion.get('setup') === 'starting') {
      showTool('settings', 'chat');
      awaitStartup(completion.get('from_port'));
    }
    if (res.source === 'store' && completion.get('setup') === 'inbox') {
      showTool('settings', 'chat');
      openInboxSetup({ origin: 'wizard', fromPort: completion.get('from_port') });
    }
    renderPortConflict();
    if (typeof refreshTodoTypes === 'function') refreshTodoTypes().catch(() => {});
  } finally {
    settingsBusy = '';
    form.inert = false;
    form.removeAttribute('aria-busy');
    updateSettingsState();
  }
}

async function persistSettings() {
  if (!validateThreadInputs() || !validateProviderInputs()) return false;
  const changes = settingsChanges();
  const submitted = collect();
  const restartChanges = settingsRestartPaths(changes);
  const changedGroups = restartChanges.map(settingsGroupForPath);
  const onlyLive = changes.length > 0 && restartChanges.length === 0;
  const res = await fetch('/settings/api/config', {
    method: 'PUT', headers: {'content-type': 'application/json'},
    body: JSON.stringify(submitted),
  });
  const json = await res.json();
  if (!res.ok || !json.ok) {
    showFieldErrors(json.errors || [{field: 'general', message: json.error || '儲存失敗'}]);
    return false;
  }
  if (typeof updateSecretHintsAfterSave === 'function') updateSecretHintsAfterSave(changes);
  markProvidersSaved(submitted);
  await adoptSavedAgents(submitted);
  savedConfig = submitted;
  savedBaseline = configSnapshot(submitted);
  applyTodoSyncFeature(!!submitted.features?.todo_sync);
  applyInboxTabVisibility(submitted.inbox?.show_tab);
  applyAssistantName(submitted.brain?.display_name);
  showAgentCreatedNote('');
  if (!onlyLive) pendingApply = true;
  changedGroups.forEach(name => settingsPendingGroups.add(name));
  settingsChannel?.postMessage('saved');
  showBanner('info', onlyLive ? '已儲存，立即生效。' : '已儲存，尚未生效。按「套用」使用新設定。');
  return true;
}

function reconnectUrl(search) {
  const target = new URL(location.href);
  const port = Number(savedConfig?.mcp?.port);
  if (Number.isInteger(port) && port > 0 && port <= 65535) target.port = String(port);
  target.pathname = '/';
  target.search = search;
  target.hash = '';
  return target.href;
}

function showReconnect() {
  el('reconnect-link').href = reconnectUrl('?view=status');
  el('reconnect-notice').hidden = false;
}

// 套用送出後等服務恢復。notice 是那次套用的橫幅編號。
let applyWait = null;
const APPLY_POLL_MS = 1000;
const APPLIED_NOTICE_MS = 4000;

function stopApplyWait() {
  if (applyWait) clearTimeout(applyWait.timer);
  applyWait = null;
}

function waitForApply(notice) {
  stopApplyWait();
  applyWait = { notice, timer: null };
  pollApply(applyWait);
}

// 服務重啟期間讀不到狀態是正常的，這裡的失敗不計入頁首的連線狀態。
function pollApply(wait) {
  wait.timer = setTimeout(async () => {
    try {
      const status = await shellJson('/api/status');
      if (settleApplyNotice(wait, status)) refreshStatus();
    } catch (_) {}
    if (applyWait === wait) pollApply(wait);
  }, APPLY_POLL_MS);
}

// settleApplyNotice 依 /api/status 的回應收掉那次套用的提示，有結果時回 true。wait 是送出狀態請求當下的 applyWait。
function settleApplyNotice(wait, status) {
  if (!wait || wait !== applyWait) return false;
  const failed = status.mode === 'setup';
  const recovered = status.mode === 'running' && status.startup_complete === true && status.settings_pending_apply === false;
  if (!failed && !recovered) return false;
  stopApplyWait();
  if (recovered) el('reconnect-notice').hidden = true;
  if (!isShownBanner(wait.notice)) return true;
  if (failed) {
    showBanner('error', '套用失敗：' + (status.reason || '服務停在設定模式。'));
    return true;
  }
  const done = showBanner('info', '設定已套用');
  setTimeout(() => { if (isShownBanner(done)) clearBanner(); }, APPLIED_NOTICE_MS);
  return true;
}

async function runSettingsAction(apply) {
  if (settingsBusy || savedBaseline === null) return;
  if (!await confirmAccountFolderChange()) return;
  stopApplyWait();
  clearBanner();
  clearFieldErrors();
  el('reconnect-notice').hidden = true;
  settingsBusy = apply ? '套用中…' : '儲存中…';
  updateSettingsState();
  let applicationSent = false;
  let actionSuccess = false;
  // 首次啟動由一個請求完成儲存與套用
  const firstStart = apply && simpleMode;
  try {
    if (!firstStart && (!apply || settingsDirty())) {
      if (!await persistSettings()) return;
    }
    if (apply) {
      applicationSent = true;
      if (firstStart) {
        if (!await submitFirstStart()) return;
      } else {
        const response = await fetch('/settings/api/apply', {method: 'POST'});
        const json = await response.json();
        if (!response.ok || !json.ok) {
          showBanner('error', '套用失敗：' + (json.error || '請查看日誌後再試一次。'));
          return;
        }
      }
      pendingApply = false;
      settingsPendingGroups.clear();
      const notice = showBanner('info', '設定已交付套用，服務正在重新連線。請查看狀態確認結果。');
      showReconnect();
      // 首次啟動由啟動步驟接手
      if (!firstStart) waitForApply(notice);
    }
    actionSuccess = true;
  } catch (error) {
    const notice = showBanner('error', applicationSent ? '連線中斷，無法確認套用結果。請重新連線查看狀態。' : '儲存失敗，請檢查連線後重試。輸入內容仍保留。');
    if (applicationSent) {
      showReconnect();
      if (!firstStart) waitForApply(notice);
    }
  } finally {
    settingsBusy = '';
    updateSettingsState();
    if (actionSuccess && apply && simpleMode && typeof showSetupStarting === 'function') showSetupStarting();
    else if (actionSuccess && typeof focusSettingsAfterAction === 'function') focusSettingsAfterAction();
  }
}
// 「儲存」：只存檔，不套用。
for (const id of ['save-only', 'heartbeat-save-only']) {
  document.getElementById(id).onclick = () => runSettingsAction(false);
}
// 「儲存並套用」／「套用」：先確認，確定後儲存（有變更時）再套用並重啟。
for (const id of ['save', 'heartbeat-save']) {
  document.getElementById(id).onclick = () => {
    if (settingsBusy || savedBaseline === null) return;
    if (!validateThreadInputs() || !validateProviderInputs()) return;
    openSettingsApplyDialog();
  };
}

function showLoadFailure(err) {
  activeTool = 'settings';
  for (const panel of document.querySelectorAll('[data-tool-panel]')) {
    panel.hidden = panel.getAttribute('data-tool-panel') !== 'settings';
  }
  for (const btn of document.querySelectorAll('nav.tools [data-tool]')) {
    const selected = btn.getAttribute('data-tool') === 'settings';
    btn.classList.toggle('active', selected);
    if (selected) btn.setAttribute('aria-current', 'page');
    else btn.removeAttribute('aria-current');
  }
  toolLoadFailure('settings', err);
  updateSettingsState();
}
