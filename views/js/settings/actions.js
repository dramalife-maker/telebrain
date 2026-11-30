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
    fillForm(res.config || {});
    if (res.source === 'template') {
      setSimpleMode(true);
    } else if (res.source === 'store') {
      setSimpleMode(false);
    } else {
      setSimpleMode(false);
    }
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
    if (typeof refreshTodoSync === 'function') refreshTodoSync().catch(() => {});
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
  const changedGroups = changes.map(settingsGroupForPath);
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
  if (settingsSource === 'template') await adoptStoredPort(submitted);
  savedConfig = submitted;
  savedBaseline = configSnapshot(submitted);
  showAgentCreatedNote('');
  pendingApply = true;
  changedGroups.forEach(name => settingsPendingGroups.add(name));
  settingsChannel?.postMessage('saved');
  showBanner('info', '已儲存，尚未生效。按「套用並重啟」使用新設定。');
  return true;
}

// 首次啟動的儲存在 MCP port 綁不到時由伺服器另選 port；讀回存下的值寫進表單與 submitted。
async function adoptStoredPort(submitted) {
  try {
    const res = await fetch('/settings/api/config').then(response => response.json());
    const stored = Number(res.config?.mcp?.port);
    if (res.source !== 'store' || !stored) return;
    settingsSource = 'store';
    if (stored === submitted.mcp.port) return;
    setupRequestedPort = submitted.mcp.port;
    submitted.mcp.port = stored;
    setVal('f-mcp.port', stored);
  } catch (_) {}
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

async function runSettingsAction(apply) {
  if (settingsBusy || savedBaseline === null) return;
  clearBanner();
  clearFieldErrors();
  el('reconnect-notice').hidden = true;
  settingsBusy = apply ? '套用中…' : '儲存中…';
  updateSettingsState();
  let applicationSent = false;
  let actionSuccess = false;
  try {
    if (!apply || settingsDirty()) {
      if (!await persistSettings()) return;
    }
    if (apply) {
      applicationSent = true;
      const response = await fetch('/settings/api/apply', {method: 'POST'});
      const json = await response.json();
      if (!response.ok || !json.ok) {
        showBanner('error', (simpleMode ? '啟動失敗：' : '套用失敗：') + (json.error || '請查看日誌後再試一次。'));
        return;
      }
      pendingApply = false;
      settingsPendingGroups.clear();
      showBanner('info', '設定已交付套用，服務正在重新連線。請查看狀態確認結果。');
      showReconnect();
    }
    actionSuccess = true;
  } catch (error) {
    showBanner('error', applicationSent ? '連線中斷，無法確認套用結果。請重新連線查看狀態。' : '儲存失敗，請檢查連線後重試。輸入內容仍保留。');
    if (applicationSent) showReconnect();
  } finally {
    settingsBusy = '';
    updateSettingsState();
    if (actionSuccess && apply && simpleMode && typeof showSetupStarting === 'function') showSetupStarting();
    else if (actionSuccess && typeof focusSettingsAfterAction === 'function') focusSettingsAfterAction();
  }
}
document.getElementById('save').onclick = () => runSettingsAction(false);
document.getElementById('apply').onclick = () => {
  if (settingsBusy || savedBaseline === null) return;
  if (!validateThreadInputs() || !validateProviderInputs()) return;
  openSettingsApplyDialog();
};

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
