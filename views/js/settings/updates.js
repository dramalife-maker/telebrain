// 設定的「更新」區：目前版本、最新版本、更新說明（排版同更新紀錄對話框）與四個動作（/settings/api/update…）。
const UPDATE_STATE_TEXT = {
  idle: '已是最新', available: '有新版可以下載', downloading: '下載中', ready: '下載完成，重新啟動後套用',
  error: '檢查失敗', disabled: '這個版本不支援自動更新'
};
// 每個按鈕在哪些狀態可以按
const UPDATE_BUTTON_STATES = {
  'update-check': ['idle', 'available', 'error'], 'update-download': ['available'],
  'update-restart': ['ready'], 'update-skip': ['available']
};
let updatePollTimer = null;
let updateShown = null;
let updateActionRunning = false;

async function updateRequest(path, method, payload) {
  const options = method ? { method } : undefined;
  if (payload) Object.assign(options, { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
  const response = await fetch('/settings/api/update' + path, options);
  const body = await response.json().catch(() => ({}));
  if (!response.ok) throw new Error(body.error || '更新動作失敗');
  return body;
}

function updateCheckedText(value) {
  if (!value) return '尚未檢查';
  return new Intl.DateTimeFormat('zh-Hant', { dateStyle: 'medium', timeStyle: 'short', hour12: false, timeZone: TAIWAN_TIMEZONE }).format(new Date(value));
}

function setUpdateButtons(state) {
  for (const [id, states] of Object.entries(UPDATE_BUTTON_STATES)) {
    el(id).disabled = updateActionRunning || !states.includes(state);
  }
  el('update-auto').disabled = updateActionRunning || !state || state === 'disabled';
}

function showUpdateMessage(text) {
  el('update-message').textContent = text || '';
  el('update-message').hidden = !text;
}

// updateNotesNodes 照更新紀錄對話框排版發布說明：「### 標題」開一個分類、「- 項目」成為條列、其他行是段落。
// 原文只能以文字節點放入。
function updateNotesNodes(notes) {
  const sections = [];
  let section = null;
  let list = null;
  const add = (parent, tag, text) => {
    const node = document.createElement(tag);
    appendChangelogItemText(node, text);
    parent.appendChild(node);
  };
  const open = () => {
    section = document.createElement('div');
    section.className = 'changelog-section';
    sections.push(section);
    list = null;
  };
  for (const line of String(notes).split(/\r?\n/)) {
    if (!line.trim()) continue;
    const heading = /^###\s+(.*)$/.exec(line);
    const item = /^\s*-\s+(.*)$/.exec(line);
    if (heading || !section) open();
    if (heading) {
      add(section, 'h3', heading[1]);
    } else if (item) {
      if (!list) list = section.appendChild(document.createElement('ul'));
      add(list, 'li', item[1]);
    } else {
      list = null;
      add(section, 'p', line);
    }
  }
  return sections;
}

function renderUpdate(status) {
  updateShown = status;
  renderUpdatePill(status);
  setText('update-current', status.current || '');
  setText('update-latest', status.latest || '—');
  setText('update-checked', updateCheckedText(status.checkedAt));
  setText('update-state', (UPDATE_STATE_TEXT[status.state] || status.state) + (status.state === 'downloading' ? ` ${status.progress}%` : ''));
  el('update-notes').replaceChildren(...updateNotesNodes(status.notes || ''));
  el('update-notes-row').hidden = !status.notes;
  setText('update-previous', status.previous || '');
  el('update-previous-row').hidden = !status.previous;
  el('update-auto').checked = !!status.autoCheck;
  el('update-section').dataset.state = status.state;
  showUpdateMessage(status.error ? status.error.message : '');
  setUpdateButtons(status.state);
  clearTimeout(updatePollTimer);
  if (status.state === 'downloading') updatePollTimer = setTimeout(refreshUpdate, 1000);
}

async function refreshUpdate() {
  clearTimeout(updatePollTimer);
  if (activeTool !== 'settings' || settingsSection !== 'updates') return;
  try {
    renderUpdate(await updateRequest(''));
  } catch (error) {
    showUpdateMessage(error.message);
    setUpdateButtons(null);
  }
}

async function runUpdateAction(path, method, payload) {
  updateActionRunning = true;
  setUpdateButtons(updateShown && updateShown.state);
  let failure = '';
  let status = null;
  try {
    status = await updateRequest(path, method, payload);
  } catch (error) {
    failure = error.message;
  }
  updateActionRunning = false;
  if (status) renderUpdate(status);
  else {
    setUpdateButtons(updateShown && updateShown.state);
    el('update-auto').checked = !!(updateShown && updateShown.autoCheck);
    showUpdateMessage(failure);
  }
  refreshStatus();
}

el('update-check').addEventListener('click', () => runUpdateAction('/check', 'POST'));
el('update-download').addEventListener('click', () => runUpdateAction('/download', 'POST'));
el('update-restart').addEventListener('click', () => runUpdateAction('/restart', 'POST'));
el('update-skip').addEventListener('click', () => runUpdateAction('/skip', 'POST', { version: updateShown.latest }));
el('update-auto').addEventListener('change', event => runUpdateAction('/auto-check', 'PUT', { enabled: event.target.checked }));
