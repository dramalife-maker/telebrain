// 設定的「收件匣」：四個分頁（私訊、群組、摘要與保留、帳號連線）。私訊與群組共用同一個面板（工具列、搜尋文字、
// 用 Chat ID 加入），只顯示目前分頁類型的清單；主動建議在摘要與保留。
// 監聽的對話與主動建議是就地勾選、立即儲存（PUT /settings/api/setup/inbox）；畫面上的勾選狀態在 inboxWatch.checked，
// 表單裡的 #dm-whitelist-rows、#group-whitelist-rows 與 f-inbox.advice_enabled 是已儲存值的鏡像，collect 由此組回設定。
// 連接與重新登入的對話框在 inbox-setup.js。

let currentInboxTab = 'dm';

// 目前分頁是不是監聽對話的分頁（私訊或群組）。
function inboxOnWatchTab() {
  return currentInboxTab === 'dm' || currentInboxTab === 'group';
}

// accountKnown 為假表示還沒讀到狀態。
const inboxAccount = { known: false, connected: false, configured: false, credentialsStored: false };
// checked：畫面上勾選的對話（chat id → { kind, label }）；savedChecked、savedAdvice 是最後一次存成功的值；
// dialogs：最近對話；again 表示儲存進行中又有新的勾選。
// remote：帳號完整對話的搜尋結果（status 為 idle、loading、done、error，query 是搜過的文字）；manualOpen 是「用 Chat ID 加入」表單是否展開。
const inboxWatch = {
  dialogs: [], checked: new Map(), savedChecked: new Map(), savedAdvice: false, search: '', request: 0, saving: false, again: false,
  remote: { query: '', status: 'idle', dialogs: [], error: '' }, remoteSeq: 0, remoteTimer: null, manualOpen: false,
};

// byClick 為真表示操作者點了分頁。
function showInboxTab(name, { byClick = false } = {}) {
  const fromWatchTab = byClick && inboxOnWatchTab();
  currentInboxTab = ['dm', 'group', 'digest', 'account'].includes(name) ? name : 'dm';
  for (const tab of document.querySelectorAll('[data-inbox-tab]')) {
    const selected = tab.dataset.inboxTab === currentInboxTab;
    tab.classList.toggle('active', selected);
    tab.setAttribute('aria-selected', selected ? 'true' : 'false');
  }
  const panelName = inboxOnWatchTab() ? 'watch' : currentInboxTab;
  for (const panel of document.querySelectorAll('[data-inbox-tab-panel]')) panel.hidden = panel.dataset.inboxTabPanel !== panelName;
  for (const card of document.querySelectorAll('[data-inbox-kind]')) card.hidden = card.dataset.inboxKind !== currentInboxTab;
  if (inboxOnWatchTab() && inboxWatch.manualOpen) presetInboxManualKind();
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  // 點分頁在私訊與群組間互切只重畫；其他情況重取最近對話
  if (inboxOnWatchTab()) {
    if (fromWatchTab) renderInboxWatch();
    else refreshInboxWatch();
  }
  if (currentInboxTab === 'account') refreshUserClientStatus();
}

for (const tab of document.querySelectorAll('[data-inbox-tab]')) tab.addEventListener('click', () => showInboxTab(tab.dataset.inboxTab, { byClick: true }));
el('inbox-watch-to-account').addEventListener('click', () => showInboxTab('account'));

function whitelistRowsEl(kind) {
  return el(kind === 'group' ? 'group-whitelist-rows' : 'dm-whitelist-rows');
}

function collectWhitelist(kind) {
  const out = [];
  for (const row of whitelistRowsEl(kind).querySelectorAll('.item-row')) {
    const idRaw = row.querySelector('[data-f=chat-id]').value.trim();
    if (!idRaw) continue;
    const chat_id = Number(idRaw);
    if (!Number.isFinite(chat_id)) continue;
    const label = row.querySelector('[data-f=label]').value.trim();
    const entry = { chat_id };
    if (label) entry.label = label;
    if (row.dataset.autoAsk === '1') entry.allow_auto_ask = true;
    out.push(entry);
  }
  return out;
}

function fillWhitelist(kind, entries) {
  const box = whitelistRowsEl(kind);
  box.replaceChildren();
  for (const entry of entries || []) {
    const chatId = entry && entry.chat_id != null ? entry.chat_id : entry;
    const label = entry && typeof entry === 'object' ? (entry.label || '') : '';
    const row = document.createElement('div');
    row.className = 'item-row';
    row.dataset.autoAsk = entry && entry.allow_auto_ask ? '1' : '0';
    const idInput = document.createElement('input');
    idInput.dataset.f = 'chat-id';
    idInput.value = String(chatId);
    const labelInput = document.createElement('input');
    labelInput.dataset.f = 'label';
    labelInput.value = label;
    row.append(idInput, labelInput);
    box.appendChild(row);
  }
}

// 把表單鏡像的已存白名單讀進畫面勾選狀態。
function syncInboxCheckedFromForm() {
  const checked = new Map();
  for (const kind of ['dm', 'group']) {
    for (const entry of collectWhitelist(kind)) checked.set(String(entry.chat_id), { kind, label: entry.label || '', autoAsk: !!entry.allow_auto_ask });
  }
  inboxWatch.checked = checked;
  inboxWatch.savedChecked = new Map([...checked].map(([id, entry]) => [id, { ...entry }]));
  inboxWatch.savedAdvice = el('f-inbox.advice_enabled').checked;
}

function renderInboxAccount(status) {
  const { connected, credentialsStored } = inboxAccount;
  const lost = !connected && credentialsStored;
  let state;
  let detail;
  let button;
  if (connected) {
    const active = !!status.receive_active;
    const last = status.last_update_at ? String(status.last_update_at) : '尚無';
    const stalls = Number(status.stall_reconnect_count) || 0;
    state = '已連線';
    detail = active
      ? `狀態：已連線 · 收訊中 · 最近 update ${last} · stall 重連 ${stalls}`
      : `狀態：已連線 · 收訊未啟動 · stall 重連 ${stalls}`;
    button = '重新登入';
  } else if (lost) {
    state = '個人帳號已斷線，收件匣暫停收訊';
    detail = '狀態：需重新登入';
    button = '重新登入';
  } else {
    state = '尚未連接個人帳號';
    detail = '狀態：尚未連線';
    button = '連接帳號';
  }
  setText('user-client-account-value', state);
  // 收件匣標題旁的帳號狀態：connected／lost／none
  const heading = el('inbox-heading-account');
  heading.dataset.account = connected ? 'connected' : lost ? 'lost' : 'none';
  heading.textContent = connected ? '帳號已連線' : lost ? '帳號已斷線' : '尚未連接帳號';
  heading.hidden = settingsSection !== 'inbox';
  setText('user-client-status', detail);
  setText('user-client-account-btn', button);
  el('inbox-change-key').hidden = !credentialsStored;
  el('inbox-disconnected-note').hidden = !lost;
  el('inbox-watch-offline').hidden = connected;
  el('inbox-watch-online').hidden = !connected;
}

async function refreshUserClientStatus() {
  let status = null;
  try {
    status = await fetch('/settings/api/user-client/status').then(r => r.json());
  } catch (_) {}
  if (!status) {
    setText('user-client-status', '狀態：無法讀取');
    return;
  }
  window.__inboxUserClientConfigured = !!status.user_client_configured;
  inboxAccount.known = true;
  inboxAccount.connected = !!status.connected;
  inboxAccount.configured = !!status.user_client_configured;
  inboxAccount.credentialsStored = status.credentials_stored != null ? !!status.credentials_stored : !!status.user_client_configured;
  renderInboxAccount(status);
  if (inboxAccount.connected && typeof settingsSection !== 'undefined' && settingsSection === 'inbox' && inboxOnWatchTab()) refreshInboxWatch();
}

function inboxWatchCount(kind) {
  return [...inboxWatch.checked.values()].filter(entry => entry.kind === kind).length;
}

// 分頁名稱的已勾選數與工具列的「已勾選 N 個」（目前分頁的類型）。
function renderInboxCounts() {
  for (const node of document.querySelectorAll('[data-inbox-count]')) node.textContent = String(inboxWatchCount(node.dataset.inboxCount));
  setText('inbox-watch-count', '已勾選 ' + inboxWatchCount(currentInboxTab === 'group' ? 'group' : 'dm') + ' 個');
}

const INBOX_SEARCH_DEBOUNCE_MS = 350;

// 已監聽的對話排最前面，其次是最近對話，最後是帳號搜尋找到的（只在目前的搜尋文字有結果時）。
function inboxWatchItems(query) {
  const known = new Map();
  const remote = inboxWatch.remote.status === 'done' && inboxWatch.remote.query === query ? inboxWatch.remote.dialogs : [];
  for (const dialog of [...remote, ...inboxWatch.dialogs]) known.set(String(dialog.chat_id), dialog);
  const items = new Map();
  for (const [id, entry] of inboxWatch.checked) items.set(id, { id, kind: entry.kind, name: known.get(id)?.title || entry.label || id });
  for (const dialog of [...inboxWatch.dialogs, ...remote]) {
    const id = String(dialog.chat_id);
    if (!items.has(id)) items.set(id, { id, kind: dialog.is_group ? 'group' : 'dm', name: dialog.title || id });
  }
  return [...items.values()];
}

function inboxWatchMatches(item, query) {
  return !query || item.name.toLowerCase().includes(query) || item.id.includes(query);
}

// 自動詢問開著時才生效；關著時勾選呈灰色，但仍可以設定。
function inboxAutoAskOn() {
  return !!el('f-features.advice_auto_ask').checked;
}

// 已勾選監聽的對話下面的「允許自動詢問」：存在 inboxWatch.checked 的 autoAsk，隨監聽的勾選一起立即儲存。
function inboxAutoAskControl(id, watched) {
  const label = document.createElement('label');
  label.className = 'inbox-watch-auto' + (inboxAutoAskOn() ? '' : ' off');
  label.dataset.chatId = id;
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.checked = !!watched.autoAsk;
  box.addEventListener('change', () => {
    watched.autoAsk = box.checked;
    saveInboxWatch();
  });
  label.append(box, document.createTextNode('允許自動詢問'));
  return label;
}

function renderInboxWatch() {
  const query = inboxWatch.search.trim().toLowerCase();
  const items = inboxWatchItems(query);
  renderInboxCounts();
  renderInboxSearchState(query, items.some(item => inboxWatchMatches(item, query)));
  for (const [kind, slot] of [['dm', 'inbox-watch-dms'], ['group', 'inbox-watch-groups']]) {
    const rows = items.filter(item => item.kind === kind && inboxWatchMatches(item, query));
    const nodes = rows.map(item => {
      const row = document.createElement('label');
      row.className = 'inbox-watch-row';
      row.dataset.chatId = item.id;
      const name = document.createElement('span');
      name.className = 'inbox-watch-name';
      name.textContent = item.name;
      const id = document.createElement('small');
      id.className = 'inbox-watch-id';
      id.textContent = 'ID ' + item.id;
      const text = document.createElement('span');
      text.className = 'inbox-watch-text';
      text.append(name, id);
      const box = document.createElement('input');
      box.type = 'checkbox';
      box.checked = inboxWatch.checked.has(item.id);
      box.addEventListener('change', () => {
        if (box.checked) inboxWatch.checked.set(item.id, { kind: item.kind, label: item.name === item.id ? '' : item.name, autoAsk: false });
        else inboxWatch.checked.delete(item.id);
        renderInboxCounts();
        renderInboxWatch();
        saveInboxWatch();
      });
      row.append(text, box);
      const watched = inboxWatch.checked.get(item.id);
      return watched ? [row, inboxAutoAskControl(item.id, watched)] : [row];
    }).flat();
    if (!nodes.length) {
      const empty = document.createElement('p');
      empty.className = 'hint';
      empty.style.margin = '0';
      empty.textContent = query ? '沒有符合的對話。' : '沒有可選的對話。';
      nodes.push(empty);
    }
    el(slot).replaceChildren(...nodes);
  }
}

// 搜尋狀態列與「用 Chat ID 加入」：hasMatch 為假且帳號搜尋已結束（沒結果或失敗）時提供手動加入。
function renderInboxSearchState(query, hasMatch) {
  const remote = inboxWatch.remote;
  const current = remote.query === query;
  const searching = !!query && !hasMatch && (inboxWatch.remoteTimer != null || (current && remote.status === 'loading'));
  let text = '';
  if (searching) text = '正在搜尋帳號的所有對話…';
  else if (query && !hasMatch && current && remote.status === 'error') text = '搜尋帳號的對話失敗：' + remote.error;
  const status = el('inbox-watch-search-status');
  status.textContent = text;
  status.hidden = !text;
  const exhausted = !!query && !hasMatch && current && (remote.status === 'done' || remote.status === 'error');
  el('inbox-watch-manual').hidden = !(exhausted || inboxWatch.manualOpen);
  el('inbox-manual-form').hidden = !inboxWatch.manualOpen;
  el('inbox-manual-open').hidden = inboxWatch.manualOpen;
}

function inboxSearchQuery() {
  return inboxWatch.search.trim().toLowerCase();
}

// 本地清單沒有符合時，停止輸入一會兒後才向帳號的完整對話搜尋；連續輸入只送最後一次。
function scheduleInboxRemoteSearch() {
  clearTimeout(inboxWatch.remoteTimer);
  inboxWatch.remoteTimer = null;
  const query = inboxSearchQuery();
  if (!query || !inboxAccount.connected) return;
  if (inboxWatchItems(query).some(item => inboxWatchMatches(item, query))) return;
  const remote = inboxWatch.remote;
  if (remote.query === query && (remote.status === 'loading' || remote.status === 'done')) return;
  inboxWatch.remoteTimer = setTimeout(() => {
    inboxWatch.remoteTimer = null;
    if (inboxSearchQuery() === query && !inboxWatchItems(query).some(item => inboxWatchMatches(item, query))) runInboxRemoteSearch(query);
    else renderInboxWatch();
  }, INBOX_SEARCH_DEBOUNCE_MS);
}

async function runInboxRemoteSearch(query) {
  const seq = ++inboxWatch.remoteSeq;
  inboxWatch.remote = { query, status: 'loading', dialogs: [], error: '' };
  renderInboxWatch();
  let result;
  try {
    const res = await fetch('/settings/api/inbox/search-dialogs?q=' + encodeURIComponent(query));
    const json = await res.json().catch(() => ({}));
    result = res.ok && json.ok ? { status: 'done', json } : { status: 'error', error: json.error || '請稍後再試' };
  } catch (_) {
    result = { status: 'error', error: '連不上 telebrain，請確認它還在執行。' };
  }
  if (seq !== inboxWatch.remoteSeq) return;
  if (result.status === 'done' && !result.json.connected) {
    inboxAccount.connected = false;
    renderInboxAccount({});
    return;
  }
  inboxWatch.remote = result.status === 'done'
    ? { query, status: 'done', dialogs: result.json.dialogs || [], error: '' }
    : { query, status: 'error', dialogs: [], error: result.error };
  renderInboxWatch();
}

function showInboxManualError(text) {
  el('inbox-manual-error').hidden = !text;
  setText('inbox-manual-error', text || '');
}

// 「用 Chat ID 加入」的類型預設為目前分頁的類型。
function presetInboxManualKind() {
  document.querySelector('input[name="inbox-manual-kind"][value="' + (currentInboxTab === 'group' ? 'group' : 'dm') + '"]').checked = true;
}

function openInboxManual() {
  inboxWatch.manualOpen = true;
  presetInboxManualKind();
  const query = inboxWatch.search.trim();
  el('inbox-manual-id').value = /^-?\d+$/.test(query) ? query : '';
  showInboxManualError('');
  renderInboxWatch();
  el('inbox-manual-id').focus();
}

function closeInboxManual() {
  inboxWatch.manualOpen = false;
  el('inbox-manual-id').value = '';
  el('inbox-manual-label').value = '';
  showInboxManualError('');
  renderInboxWatch();
}

// 沿用即時儲存佇列：加入後立刻儲存，失敗由 saveInboxWatch 還原。
function addInboxManual() {
  const raw = el('inbox-manual-id').value.trim();
  const number = Number(raw);
  if (!/^-?\d+$/.test(raw) || !Number.isSafeInteger(number) || number === 0) {
    showInboxManualError('Chat ID 必須是整數，例如 -100123456789。');
    return;
  }
  const id = String(number);
  if (inboxWatch.checked.has(id)) {
    showInboxManualError('這個 Chat ID 已經在監聽清單裡。');
    return;
  }
  const kind = document.querySelector('input[name="inbox-manual-kind"]:checked').value;
  inboxWatch.checked.set(id, { kind, label: el('inbox-manual-label').value.trim(), autoAsk: false });
  inboxWatch.search = '';
  el('inbox-watch-search').value = '';
  closeInboxManual();
  saveInboxWatch();
}

// 儲存與載入的錯誤同時寫在監聽對話面板與主動建議卡片，兩邊只有一邊看得到。
function showInboxWatchError(text) {
  for (const id of ['inbox-watch-error', 'inbox-advice-error']) {
    el(id).hidden = !text;
    setText(id, text || '');
  }
}

async function refreshInboxWatch() {
  // 任何分頁都可能存 inboxWatch.checked（主動建議），讀完設定就要同步
  if (!inboxWatch.saving) syncInboxCheckedFromForm();
  renderInboxCounts();
  if (typeof settingsSection !== 'undefined' && settingsSection !== 'inbox') return;
  renderInboxWatch();
  if (!inboxAccount.connected) return;
  const request = ++inboxWatch.request;
  const status = el('inbox-watch-status');
  status.hidden = false;
  status.textContent = '正在取得最近對話…';
  const res = await fetch('/settings/api/inbox/recent-dialogs').then(r => r.json()).catch(() => null);
  if (request !== inboxWatch.request) return;
  status.hidden = true;
  if (!res || !res.ok) {
    showInboxWatchError('無法載入最近對話。');
    return;
  }
  showInboxWatchError('');
  if (!res.connected) {
    inboxAccount.connected = false;
    renderInboxAccount({});
    return;
  }
  inboxWatch.dialogs = res.dialogs || [];
  renderInboxWatch();
}

function inboxWatchBody() {
  // 允許自動詢問只在是（或要從是改成否）時帶；沒帶的伺服器保留原值
  const list = kind => [...inboxWatch.checked]
    .filter(([, entry]) => entry.kind === kind)
    .map(([id, entry]) => ({ chat_id: Number(id), ...(entry.label ? { label: entry.label } : {}), ...(entry.autoAsk || inboxWatch.savedChecked.get(id)?.autoAsk ? { allow_auto_ask: !!entry.autoAsk } : {}) }));
  return { dm_whitelist: list('dm'), group_whitelist: list('group'), advice_enabled: el('f-inbox.advice_enabled').checked };
}

// 存成功後，表單的鏡像、已存設定與基準都改成新值，其他欄位未儲存的修改不受影響。
// 設定的 JSON 只帶 allow_auto_ask: true；存檔本文裡的 false 要拿掉，才和表單收出來的內容一樣。
function plainWhitelist(entries) {
  return (entries || []).map(({ allow_auto_ask: allowed, ...rest }) => (allowed ? { ...rest, allow_auto_ask: true } : rest));
}

function adoptSavedInbox(body) {
  fillWhitelist('dm', plainWhitelist(body.dm_whitelist));
  fillWhitelist('group', plainWhitelist(body.group_whitelist));
  el('f-inbox.advice_enabled').checked = body.advice_enabled;
  if (savedConfig && savedConfig.inbox) {
    savedConfig.inbox.dm_whitelist = plainWhitelist(body.dm_whitelist);
    savedConfig.inbox.group_whitelist = plainWhitelist(body.group_whitelist);
    savedConfig.inbox.advice_enabled = body.advice_enabled;
  }
  if (savedBaseline !== null) {
    const baseline = JSON.parse(savedBaseline);
    baseline.inbox = { ...baseline.inbox, dm_whitelist: plainWhitelist(body.dm_whitelist), group_whitelist: plainWhitelist(body.group_whitelist), advice_enabled: body.advice_enabled };
    savedBaseline = JSON.stringify(baseline);
  }
  inboxWatch.savedChecked = new Map([...inboxWatch.checked].map(([id, entry]) => [id, { ...entry }]));
  inboxWatch.savedAdvice = body.advice_enabled;
  settingsChannel?.postMessage('saved');
  if (typeof updateSettingsState === 'function') updateSettingsState();
}

// 連續的勾選合併成接著的下一次儲存；失敗時還原到最後一次存成功的值。
async function saveInboxWatch() {
  if (inboxWatch.saving) {
    inboxWatch.again = true;
    return;
  }
  inboxWatch.saving = true;
  showInboxWatchError('');
  do {
    inboxWatch.again = false;
    const body = inboxWatchBody();
    let failure = '';
    try {
      const res = await fetch('/settings/api/setup/inbox', { method: 'PUT', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
      const json = await res.json().catch(() => ({}));
      if (!res.ok || !json.ok) failure = json.error || '儲存失敗，請稍後再試';
    } catch (_) {
      failure = '連不上 telebrain，請確認它還在執行。';
    }
    if (failure) {
      inboxWatch.checked = new Map([...inboxWatch.savedChecked].map(([id, entry]) => [id, { ...entry }]));
      el('f-inbox.advice_enabled').checked = inboxWatch.savedAdvice;
      inboxWatch.again = false;
      renderInboxWatch();
      showInboxWatchError('沒有儲存：' + failure + ' 已還原成原本的勾選。');
      break;
    }
    adoptSavedInbox(body);
  } while (inboxWatch.again);
  inboxWatch.saving = false;
}

// 主動建議的開關和勾選一樣立即儲存，不經過設定表單的「儲存並套用」。
for (const type of ['input', 'change']) {
  el('f-inbox.advice_enabled').addEventListener(type, event => {
    event.stopPropagation();
    if (type === 'change') saveInboxWatch();
  });
}
el('inbox-watch-search').addEventListener('input', event => {
  inboxWatch.search = event.target.value;
  scheduleInboxRemoteSearch();
  renderInboxWatch();
});
el('inbox-manual-open').addEventListener('click', openInboxManual);
el('inbox-manual-cancel').addEventListener('click', closeInboxManual);
el('inbox-manual-add').addEventListener('click', addInboxManual);
for (const id of ['inbox-manual-id', 'inbox-manual-label']) {
  el(id).addEventListener('keydown', event => {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    addInboxManual();
  });
}
el('inbox-watch-refresh').addEventListener('click', () => refreshInboxWatch());
el('user-client-account-btn').addEventListener('click', () => openInboxConnect(inboxAccount.credentialsStored ? 'relogin' : 'connect'));
el('inbox-change-key').addEventListener('click', () => openInboxConnect('relogin', { showKey: true }));
el('inbox-disconnected-relogin').addEventListener('click', () => openInboxConnect('relogin'));

// 自動詢問開關一變，監聽清單裡的「允許自動詢問」就跟著灰掉或恢復。
el('f-features.advice_auto_ask').addEventListener('change', () => { if (inboxOnWatchTab()) renderInboxWatch(); });
