function setSimpleMode(on) {
  simpleMode = on;
  document.getElementById('view-settings').classList.toggle('simple-setup', on);
  el('simple-setup').hidden = !on;
  lockShellNavigation(on);
  if (typeof initializeReadfirstRows === 'function') initializeReadfirstRows();
  if (!on && typeof closeSettingsEdits === 'function') closeSettingsEdits();
  if (typeof enterSetupMode === 'function') enterSetupMode(on);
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
  }
  if (activeTool === 'settings') writeView();
  if (name === 'models') {
    openProviderSection();
    loadModelCatalogCard(providerState.selected);
  }
  if (name === 'ai-overview') openAiOverview();
  if (name === 'updates') refreshUpdate();
  if (name === 'external-ai') openExternalAi();
  if (name === 'todo-types') {
    if (typeof refreshTodoTypes === 'function') refreshTodoTypes().catch(() => {});
  }
  if (name === 'inbox') {
    if (typeof showInboxTab === 'function') showInboxTab(currentInboxTab);
  }
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  if (typeof filterSettingsGroups === 'function') filterSettingsGroups();
}

for (const btn of document.querySelectorAll('nav.side [data-section]')) {
  btn.addEventListener('click', () => {
    showSection(btn.getAttribute('data-section'));
    if (typeof drilldownOpen === 'function') drilldownOpen('settings', btn);
  });
}



function setAllowedRowExpanded(row, expanded) {
  const summary = row.querySelector('.allowed-summary');
  const editor = row.querySelector('.allowed-editor');
  if (summary) summary.hidden = expanded;
  if (editor) editor.hidden = !expanded;
  row.dataset.expanded = expanded ? 'true' : 'false';
}

const ALLOWED_HABIT_TAG = '習慣';

function allowedRowTags(row) {
  return JSON.parse(row.dataset.tags || '[]');
}

// 同事群組的類型切換、固定的 mention 說明與可讀標籤。
function renderAllowedKind(row) {
  const coworker = row.dataset.kind === 'coworker';
  for (const button of row.querySelectorAll('.allowed-kind button')) {
    button.setAttribute('aria-checked', String(button.dataset.kind === row.dataset.kind));
  }
  for (const node of row.querySelectorAll('.allowed-coworker-only')) node.hidden = !coworker;
  row.querySelector('[data-f=mention]').hidden = coworker;
}

// 標籤清單是現有標籤加上已勾選的；「習慣」永遠列出且不能勾。
async function renderAllowedTags(row) {
  if (row.dataset.kind !== 'coworker') return;
  let known = [];
  try {
    const res = await fetch('/api/memories/tags');
    const body = await res.json();
    if (res.ok && body.ok) known = body.tags || [];
  } catch (_) {}
  const selected = allowedRowTags(row);
  const tags = [...new Set([...known, ...selected])].filter(tag => tag !== ALLOWED_HABIT_TAG);
  row.querySelector('.allowed-tags').replaceChildren(...[...tags, ALLOWED_HABIT_TAG].map(tag => {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'allowed-tag';
    button.textContent = tag;
    button.disabled = tag === ALLOWED_HABIT_TAG;
    button.setAttribute('aria-pressed', String(selected.includes(tag)));
    button.onclick = () => {
      const now = allowedRowTags(row);
      const next = now.includes(tag) ? now.filter(other => other !== tag) : [...now, tag];
      row.dataset.tags = JSON.stringify(next);
      button.setAttribute('aria-pressed', String(next.includes(tag)));
      updateAllowedRowSummary(row);
      if (typeof updateSettingsState === 'function') updateSettingsState();
    };
    return button;
  }));
}

function updateAllowedRowSummary(row) {
  const label = row.querySelector('[data-f=label]').value.trim();
  const chatId = row.querySelector('[data-f=chat-id]').value.trim();
  const userIds = parseIdList(row.querySelector('[data-f=user-ids]').value);
  const threads = parseThreadList(row.querySelector('[data-f=threads]').value);
  const threadText = formatThreadList(threads);

  const labelEl = row.querySelector('.allowed-summary-label');
  const chatEl = row.querySelector('.allowed-summary-chat-id');
  const userEl = row.querySelector('.allowed-summary-users');
  const topicEl = row.querySelector('.allowed-summary-topics');

  if (labelEl) labelEl.textContent = label;
  if (chatEl) chatEl.textContent = chatId;
  if (userEl) userEl.textContent = userIds.length + ' 位使用者';
  if (topicEl) topicEl.textContent = threadText ? '話題 ' + threadText : '';
  const coworker = row.dataset.kind === 'coworker';
  const kindEl = row.querySelector('.allowed-summary-kind');
  kindEl.textContent = coworker ? '同事群組' : '信任';
  kindEl.classList.toggle('coworker', coworker);
  row.querySelector('.allowed-summary-tags').replaceChildren(...(coworker ? allowedRowTags(row) : []).map(tag => {
    const chip = document.createElement('span');
    chip.textContent = tag;
    return chip;
  }));
}

function confirmDeleteAllowedRow(row) {
  const label = row.querySelector('[data-f=label]').value.trim();
  const chatId = row.querySelector('[data-f=chat-id]').value.trim();
  const displayName = label || chatId || '此聊天';
  openConfirmDialog({
    title: `刪除允許的聊天『${displayName}』？`,
    body: '儲存後才會真正刪除。',
    confirmLabel: '刪除',
    danger: true,
    onConfirm: () => {
      row.remove();
      if (el('allowed-rows').querySelectorAll('.item-row').length === 0) {
        addAllowedRow('', {}, true);
      }
      if (typeof updateSettingsState === 'function') updateSettingsState();
    },
  });
}

function addAllowedRow(chatId, access, expanded) {
  access = access || {};
  if (expanded === undefined) {
    expanded = !chatId && (!access.user_ids || access.user_ids.length === 0);
  }
  const row = document.createElement('div');
  row.className = 'item-row allowed-item';
  row.innerHTML =
    '<div class="allowed-summary"' + (expanded ? ' hidden' : '') + '>' +
      '<div class="allowed-summary-info">' +
        '<b class="allowed-summary-label"></b>' +
        '<span class="allowed-summary-chat-id"></span>' +
        '<span class="allowed-summary-users"></span>' +
        '<span class="allowed-summary-topics"></span>' +
        '<span class="allowed-summary-kind"></span>' +
        '<span class="allowed-summary-tags"></span>' +
      '</div>' +
      '<div class="allowed-summary-actions">' +
        '<button type="button" class="edit-row"></button>' +
        '<button type="button" class="remove-row"></button>' +
      '</div>' +
    '</div>' +
    '<div class="allowed-editor"' + (expanded ? '' : ' hidden') + '>' +
      '<div class="item-head">' +
        '<button type="button" class="edit-done"></button>' +
        '<button type="button" class="remove-row"></button>' +
      '</div>' +
      '<div class="row"><label>類型</label><span class="allowed-kind" role="radiogroup" aria-label="類型">' +
        '<button type="button" role="radio" data-kind="trusted">信任聊天</button><button type="button" role="radio" data-kind="coworker">同事群組</button></span></div>' +
      '<p class="hint allowed-coworker-only">同事群組：Bot 只能讀下面勾選的記憶標籤與這個群組的對話，工具全部唯讀。</p>' +
      '<div class="row"><label>Chat ID</label><input data-f="chat-id" type="text"></div>' +
      '<div class="row"><label>名稱</label><input data-f="label" type="text"></div>' +
      '<div class="row"><label>使用者 ID</label><input data-f="user-ids" type="text"></div>' +
      '<div class="row"><label>需要 mention</label><input data-f="mention" type="checkbox"><span class="allowed-coworker-only allowed-fixed">同事群組一律要 @Bot 才回答</span></div>' +
      '<div class="row allowed-coworker-only"><label>可讀的記憶標籤</label><div class="allowed-tags"></div></div>' +
      '<p class="hint allowed-coworker-only">沒勾任何標籤時，Bot 只看群組對話。「習慣」永遠不能勾。</p>' +
      '<div class="row"><label>話題 ID（可選）</label><input data-f="threads" type="text"></div>' +
    '</div>';

  row.querySelector('[data-f=chat-id]').value = chatId == null ? '' : String(chatId);
  row.querySelector('[data-f=label]').value = access.label || '';
  row.querySelector('[data-f=user-ids]').value = (access.user_ids || []).join(', ');
  row.querySelector('[data-f=mention]').checked = !!access.require_mention;
  row.querySelector('[data-f=threads]').value = formatThreadList(access.thread_ids);
  row.dataset.kind = access.kind === 'coworker' ? 'coworker' : 'trusted';
  row.dataset.tags = JSON.stringify(access.memory_tags || []);
  // 沒帶類型就存的設定由伺服器沿用原類型，所以讀進來沒有類型、也沒切換過的聊天不帶 kind
  row.dataset.sendKind = access.kind || !chatId ? '1' : '';
  for (const button of row.querySelectorAll('.allowed-kind button')) {
    button.onclick = () => {
      row.dataset.kind = button.dataset.kind;
      row.dataset.sendKind = '1';
      renderAllowedKind(row);
      renderAllowedTags(row);
      updateAllowedRowSummary(row);
      if (typeof updateSettingsState === 'function') updateSettingsState();
    };
  }
  renderAllowedKind(row);
  renderAllowedTags(row);

  decorateButton(row.querySelector('.edit-row'), { icon: 'pencil', label: '編輯' });
  decorateButton(row.querySelector('.edit-done'), { icon: 'chevron-up', label: '收合' });
  for (const button of row.querySelectorAll('.remove-row')) {
    decorateButton(button, { icon: 'trash', label: '刪除', tone: 'danger' });
    button.dataset.tipAlign = 'end';
  }
  updateAllowedRowSummary(row);

  row.querySelector('.edit-row').onclick = () => setAllowedRowExpanded(row, true);
  row.querySelector('.edit-done').onclick = () => {
    updateAllowedRowSummary(row);
    setAllowedRowExpanded(row, false);
  };
  row.querySelectorAll('.remove-row').forEach(btn => {
    btn.onclick = () => confirmDeleteAllowedRow(row);
  });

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
    if (row.dataset.kind === 'coworker') {
      access.kind = 'coworker';
      access.require_mention = true;
      const tags = allowedRowTags(row);
      if (tags.length) access.memory_tags = tags;
    } else if (row.dataset.sendKind) {
      access.kind = 'trusted';
    }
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
      setAllowedRowExpanded(row, true);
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


