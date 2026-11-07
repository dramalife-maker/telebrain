function setSimpleMode(on) {
  simpleMode = on;
  document.getElementById('view-settings').classList.toggle('simple-setup', on);
  el('simple-setup').hidden = !on;
  const actions = el('settings-page-actions');
  const saveActions = el('settings-save-bar').querySelector('.actions');
  (on ? actions : saveActions).appendChild(el('save'));
  (on ? actions : el('settings-pending-notice')).appendChild(el('apply'));
  if (typeof initializeReadfirstRows === 'function') initializeReadfirstRows();
  if (!on && typeof closeSettingsEdits === 'function') closeSettingsEdits();
}

function allowlistRowsEmpty() {
  for (const row of el('allowed-rows').querySelectorAll('.item-row')) {
    const chatId = row.querySelector('[data-f=chat-id]').value.trim();
    const userIdsText = row.querySelector('[data-f=user-ids]').value.trim();
    if (chatId || userIdsText) return false;
  }
  return true;
}

function openAdvanced() {
  if (allowlistRowsEmpty()) {
    el('allowed-rows').innerHTML = '';
    const groupId = val('f-chat.group_id').trim();
    const admin_id = num('f-chat.admin_id');
    addAllowedRow(groupId, { user_ids: [admin_id], require_mention: false });
  }
  setSimpleMode(false);
  showSection('chat');
}

function showSection(name) {
  name = resolveView('settings', name).section;
  if (simpleMode) name = 'chat';
  settingsSection = name;
  stopPolls();
  for (const panel of document.querySelectorAll('[data-section-panel]')) {
    panel.hidden = panel.getAttribute('data-section-panel') !== name;
  }
  for (const btn of document.querySelectorAll('nav.side [data-section]')) {
    const selected = btn.getAttribute('data-section') === name;
    btn.classList.toggle('active', selected);
    if (selected) btn.setAttribute('aria-current', 'page');
    else btn.removeAttribute('aria-current');
  }
  if (activeTool === 'settings' && name === 'logs' && !simpleMode) {
    refreshLogs().catch(() => toolLoadFailure('logs'));
    logsTimer = setInterval(() => refreshLogs().catch(() => toolLoadFailure('logs')), POLL_MS);
  }
  if (activeTool === 'settings') writeView();
  if (name === 'models') {
    for (const p of ['claude-code', 'cursor', 'kiro', 'codex', 'agy']) loadModelCatalogCard(p);
  }
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  if (typeof filterSettingsGroups === 'function') filterSettingsGroups();
}

for (const btn of document.querySelectorAll('nav.side [data-section]')) {
  btn.addEventListener('click', () => showSection(btn.getAttribute('data-section')));
}



function addAllowedRow(chatId, access) {
  access = access || {};
  const row = document.createElement('div');
  row.className = 'item-row';
  row.innerHTML =
    '<div class="item-head"><button type="button" class="secondary small danger remove-row">刪除</button></div>' +
    '<div class="row"><label>Chat ID</label><input data-f="chat-id" type="text"></div>' +
    '<div class="row"><label>名稱</label><input data-f="label" type="text"></div>' +
    '<div class="row"><label>使用者 ID</label><input data-f="user-ids" type="text"></div>' +
    '<div class="row"><label>需要 mention</label><input data-f="mention" type="checkbox"></div>' +
    '<div class="row"><label>話題 ID（可選）</label><input data-f="threads" type="text"></div>';
  row.querySelector('[data-f=chat-id]').value = chatId == null ? '' : String(chatId);
  row.querySelector('[data-f=label]').value = access.label || '';
  row.querySelector('[data-f=user-ids]').value = (access.user_ids || []).join(', ');
  row.querySelector('[data-f=mention]').checked = !!access.require_mention;
  row.querySelector('[data-f=threads]').value = formatThreadList(access.thread_ids);
  row.querySelector('.remove-row').onclick = () => row.remove();
  el('allowed-rows').appendChild(row);
}

function collectAllowed() {
  const allowed = {};
  for (const row of el('allowed-rows').querySelectorAll('.item-row')) {
    const chatId = row.querySelector('[data-f=chat-id]').value.trim();
    const userIdsText = row.querySelector('[data-f=user-ids]').value.trim();
    if (!chatId && !userIdsText) continue;
    if (!chatId) continue;
    const access = {
      user_ids: parseIdList(userIdsText),
      require_mention: row.querySelector('[data-f=mention]').checked,
    };
    const label = row.querySelector('[data-f=label]').value.trim();
    if (label) access.label = label;
    const threads = parseThreadList(row.querySelector('[data-f=threads]').value);
    if (threads) access.thread_ids = threads;
    allowed[chatId] = access;
  }
  return allowed;
}

function validateThreadInputs() {
  clearFieldErrors();
  let valid = true;
  let firstInvalid = null;
  const rows = el('allowed-rows').querySelectorAll('.item-row');
  rows.forEach((row, index) => {
    const input = row.querySelector('[data-f=threads]');
    if (!input) return;
    const raw = input.value;
    if (!raw.trim()) return;
    const parsed = parseThreadList(raw);
    const isInvalid = !parsed || parsed.length === 0 || parsed.some(v => typeof v === 'string');
    if (isInvalid) {
      valid = false;
      markFieldError(input, `error-threads-${index + 1}`, '話題 ID 只能是整數或 null，以逗號分隔');
      if (!firstInvalid) firstInvalid = input;
    }
  });
  if (!valid) {
    showSection('chat');
    if (firstInvalid) firstInvalid.focus();
  }
  return valid;
}


