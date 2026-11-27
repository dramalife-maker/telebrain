// 因 MCP port 被占用而停在設定模式時，設定頁改顯示這個說明，並可一鍵改用空的 port。
const PORT_CONFLICT_FAILED = '換 port 失敗，請稍後再試';

// port：狀態 API 的 occupied_port，沒有衝突為 0；dismissed：操作者已改看進階設定。
const portConflict = { port: 0, dismissed: false, busy: false };

function renderPortConflict() {
  const view = document.getElementById('view-settings');
  const shown = view.classList.contains('port-conflict');
  const show = portConflict.port > 0 && !portConflict.dismissed && !simpleMode && savedBaseline !== null && settingsSource === 'store';
  if (show) setText('port-conflict-title', 'Port ' + portConflict.port + ' 被其他程式占用');
  el('port-conflict').hidden = !show;
  if (show === shown) return;
  view.classList.toggle('port-conflict', show);
  view.classList.toggle('simple-setup', show || simpleMode || view.classList.contains('setup-done'));
}

function updatePortConflict(status) {
  portConflict.port = status.mode === 'setup' ? Number(status.occupied_port) || 0 : 0;
  renderPortConflict();
}

function showPortConflictMessage(text) {
  el('port-conflict-message').hidden = !text;
  setText('port-conflict-message', text);
}

async function useFreePort() {
  if (portConflict.busy) return;
  portConflict.busy = true;
  // 進行中的套用讓即時事件不重讀設定
  settingsBusy = '套用中…';
  const button = el('use-free-port');
  button.disabled = true;
  button.textContent = '啟動中…';
  showPortConflictMessage('');
  let switched = null;
  let failure = '';
  try {
    const res = await fetch('/settings/api/setup/use-free-port', { method: 'POST' });
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) switched = json.port;
    else failure = json.error || PORT_CONFLICT_FAILED;
  } catch (_) {
    failure = SETUP_OFFLINE;
  }
  if (switched !== null) {
    savedConfig.mcp.port = switched;
    const target = reconnectUrl('?view=overview');
    if (await waitForConsole(target)) {
      location.replace(target);
      return;
    }
    failure = '已改用 ' + switched + '，但還連不到。請開啟 ' + new URL(target).origin + '，或查看 telebrain 的日誌。';
  }
  portConflict.busy = false;
  settingsBusy = '';
  button.disabled = false;
  button.textContent = '改用空的 port 並啟動';
  showPortConflictMessage(failure);
}

el('use-free-port').addEventListener('click', useFreePort);
el('port-conflict-advanced').addEventListener('click', () => {
  portConflict.dismissed = true;
  renderPortConflict();
  showSection('system');
});
