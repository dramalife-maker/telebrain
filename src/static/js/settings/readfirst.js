const settingsGroupNames = { chat: '聊天', inbox: '收件匣規則', whitelist: '收件匣白名單', brain: '大腦', agents: 'Agent', models: '模型', system: '系統', 'todo-types': '待辦類型', 'todo-sync': '外部同步', logs: '日誌' };
let settingsSecretHints = {};
const settingsReadfirstRows = new Map();
const settingsSecretPaths = { 'f-chat.token': 'chat.token', 'f-uc.api_hash': 'inbox.user_client_api_hash', 'f-inbox.todo_mcp_token': 'inbox.todo_mcp_token' };

const settingsReadfirstInputIds = [
  'f-chat.token', 'f-chat.admin_id', 'f-chat.group_id', 'f-chat.home_thread_id',
  'f-uc.api_hash',
  'f-inbox.digest_times', 'f-inbox.raw_retention_days', 'f-inbox.summary_retention_days', 'f-inbox.processed_retention_days',
  'f-inbox.todo_destination',
  'f-inbox.todo_mcp_name', 'f-inbox.todo_mcp_url', 'f-inbox.todo_mcp_token', 'f-inbox.todo_instruction',
  'f-inbox.advice_enabled',
  'f-brain.agent', 'f-brain.model', 'f-brain.effort', 'f-brain.session_reset_after_hours',
  'f-brain.operator_salutation', 'f-brain.briefing',
  'f-heartbeat.enabled', 'f-heartbeat.interval_minutes', 'f-heartbeat.active_hours',
  'f-mcp.host', 'f-mcp.port',
  'f-scheduler.poll_interval_seconds', 'f-scheduler.max_lateness_minutes', 'f-scheduler.timezone',
];

function initializeReadfirstRows() {
  if (simpleMode) return;
  for (const id of settingsReadfirstInputIds) {
    const input = document.getElementById(id);
    if (!input || settingsReadfirstRows.has(input)) continue;
    const row = input.closest('.row');
    if (!row) continue;
    const label = row.querySelector('label');
    const editor = document.createElement('div');
    editor.className = 'readfirst-editor';
    editor.hidden = true;
    for (const node of [...row.childNodes]) if (node !== label) editor.appendChild(node);
    const summary = document.createElement('div');
    summary.className = 'readfirst-summary';
    const value = document.createElement('span');
    value.className = 'readfirst-value';
    const badge = document.createElement('span');
    badge.className = 'settings-badge';
    badge.textContent = '未儲存';
    badge.hidden = true;
    let expand = null;
    if (input.id === 'f-brain.briefing' || input.tagName === 'TEXTAREA') {
      expand = document.createElement('button');
      expand.type = 'button';
      expand.className = 'secondary small readfirst-expand';
      expand.textContent = '展開';
      expand.hidden = true;
    }
    const edit = document.createElement('button');
    edit.type = 'button';
    edit.className = 'secondary readfirst-edit';
    edit.textContent = settingsSecretPaths[input.id] ? '更換' : '修改';
    const cancel = document.createElement('button');
    cancel.type = 'button'; cancel.className = 'secondary readfirst-cancel'; cancel.textContent = '取消';
    const confirm = document.createElement('button');
    confirm.type = 'button'; confirm.className = 'readfirst-confirm'; confirm.textContent = '確定';
    editor.append(cancel, confirm);
    if (expand) {
      summary.append(label, value, badge, expand, edit);
    } else {
      summary.append(label, value, badge, edit);
    }
    row.classList.add('readfirst-row');
    row.append(summary, editor);
    const meta = { row, input, value, badge, edit, expand, editor, cancel, confirm, before: null, expanded: false };
    settingsReadfirstRows.set(input, meta);
    if (expand) {
      expand.onclick = () => {
        meta.expanded = !meta.expanded;
        expand.textContent = meta.expanded ? '收起' : '展開';
        refreshReadfirstRows();
      };
    }
    edit.onclick = () => openSettingsRow(input);
    cancel.onclick = () => {
      if (meta.before !== null) {
        if (input.type === 'checkbox') input.checked = meta.before;
        else input.value = meta.before;
      }
      meta.before = null;
      editor.hidden = true; edit.hidden = false; edit.focus();
      input.dispatchEvent(new Event('change', { bubbles: true }));
      input.dispatchEvent(new Event('input', { bubbles: true }));
      updateSettingsState();
    };
    confirm.onclick = () => {
      meta.before = null;
      editor.hidden = true; edit.hidden = false; edit.focus();
      input.dispatchEvent(new Event('change', { bubbles: true }));
      input.dispatchEvent(new Event('input', { bubbles: true }));
      updateSettingsState();
    };
  }
  refreshReadfirstRows();
}

function openSettingsRow(input) {
  const meta = settingsReadfirstRows.get(input);
  if (!meta || simpleMode) return;
  if (meta.before === null) {
    meta.before = input.type === 'checkbox' ? input.checked : input.value;
  }
  meta.editor.hidden = false;
  meta.edit.hidden = true;
  input.focus();
  if (input.type !== 'checkbox' && typeof input.select === 'function') input.select();
}

function closeSettingsEdits() {
  for (const meta of settingsReadfirstRows.values()) {
    meta.editor.hidden = !simpleMode;
    meta.edit.hidden = false;
    meta.before = null;
  }
  refreshReadfirstRows();
}

function updateSecretHintsAfterSave(changes) {
  for (const [inputId, path] of Object.entries(settingsSecretPaths)) {
    if (changes.includes(path)) {
      const input = document.getElementById(inputId);
      const val = input ? input.value.trim() : '';
      if (val.length >= 8) {
        settingsSecretHints[path] = val.slice(-4);
      } else if (val.length > 0) {
        settingsSecretHints[path] = '已設定';
      } else {
        settingsSecretHints[path] = null;
      }
    }
  }
}

function refreshReadfirstRows(changes = settingsChanges()) {
  for (const meta of settingsReadfirstRows.values()) {
    const input = meta.input;
    const path = settingsSecretPaths[input.id] || input.id.slice(2);
    const changed = changes.includes(path);
    let text;
    if (settingsSecretPaths[input.id]) {
      const hint = settingsSecretHints[path];
      text = changed ? '新值（待儲存）' : hint ? (hint === '已設定' ? '已設定' : '••••' + hint + ' · 已鎖定') : '未設定';
    } else if (input.type === 'checkbox') {
      text = input.checked ? '開啟' : '關閉';
    } else if (input.tagName === 'SELECT') {
      text = input.selectedOptions[0]?.textContent || '未設定';
    } else if (input.id === 'f-brain.briefing' || input.tagName === 'TEXTAREA') {
      const val = input.value || '';
      if (!val) {
        text = '未設定';
        if (meta.expand) meta.expand.hidden = true;
      } else {
        const lines = val.split('\n');
        if (lines.length > 3) {
          if (meta.expand) {
            meta.expand.hidden = false;
            const targetText = meta.expanded ? '收起' : '展開';
            if (meta.expand.textContent !== targetText) meta.expand.textContent = targetText;
          }
          text = meta.expanded ? val : lines.slice(0, 3).join('\n');
        } else {
          if (meta.expand) meta.expand.hidden = true;
          text = val;
        }
      }
    } else {
      text = input.value || '未設定';
    }
    if (meta.value.textContent !== text) meta.value.textContent = text;
    meta.badge.hidden = !changed;
  }
}

function settingsGroupForPath(path) {
  if (path.startsWith('heartbeat.') || path.startsWith('brain.')) return 'brain';
  if (path.startsWith('mcp.') || path.startsWith('scheduler.')) return 'system';
  if (path.startsWith('inbox.dm_whitelist') || path.startsWith('inbox.group_whitelist')) return 'whitelist';
  if (path.startsWith('inbox.')) return 'inbox';
  if (path.startsWith('chat.')) return 'chat';
  if (path.startsWith('agents')) return 'agents';
  return path.split('.')[0];
}

function renderSettingsGroups() {
  const loaded = savedBaseline !== null;
  const config = loaded ? (savedConfig || collect()) : null;
  const summaries = config ? {
    chat: `主場 ${config.chat?.group_id} · ${Object.keys(config.chat?.allowed || {}).length} 個聊天`,
    inbox: `每天 ${config.inbox?.digest_times?.join('、') || '未設定'} · 保留 ${config.inbox?.raw_retention_days ?? 0} 天`,
    whitelist: `${(config.inbox?.dm_whitelist || []).length} 個私訊 · ${(config.inbox?.group_whitelist || []).length} 個群組`,
    brain: `${config.brain?.agent || '未設定'} · ${config.brain?.model || '預設模型'}`,
    agents: `${Object.keys(config.agents || {}).length} 個 Agent`,
    models: '各 Agent 的模型清單',
    system: `MCP ${config.mcp?.host}:${config.mcp?.port} · ${config.scheduler?.timezone}`,
    'todo-types': typeof todoTypeSummary === 'function' ? todoTypeSummary() : '',
    'todo-sync': typeof todoSyncSummary === 'function' ? todoSyncSummary() : '',
    logs: '每 3 秒更新',
  } : {};
  for (const name of Object.keys(settingsGroupNames)) setText('settings-summary-' + name, summaries[name] || '');
  setText('settings-detail-title', settingsGroupNames[settingsSection]);
  setText('settings-effect', settingsSection === 'models' ? '● 勾選即時生效，不用儲存' : (settingsSection === 'todo-types' || settingsSection === 'todo-sync') ? '● 變更立即生效，不用儲存' : settingsSection === 'agents' ? '◇ 儲存後，下次開啟工作階段生效' : settingsSection === 'logs' ? '每 3 秒更新' : '◇ 儲存並重啟後生效');
}

function filterSettingsGroups() {
  const query = el('settings-search').value.trim().toLowerCase();
  for (const button of document.querySelectorAll('#view-settings nav.side [data-section]')) {
    const name = button.dataset.section;
    const panel = document.querySelector(`[data-section-panel="${name}"]`);
    const nameMatch = settingsGroupNames[name].toLowerCase().includes(query);
    let fieldMatch = false;
    for (const row of panel.querySelectorAll('.row')) {
      const match = !!query && [...row.querySelectorAll('label')].some(label => label.textContent.toLowerCase().includes(query));
      row.classList.toggle('search-match', match);
      fieldMatch = fieldMatch || match;
    }

    let collectionMatch = false;
    if (name === 'chat') {
      for (const row of panel.querySelectorAll('.allowed-item')) {
        const label = (row.querySelector('[data-f="label"]')?.value || row.querySelector('.allowed-summary-label')?.textContent || '').toLowerCase();
        const id = (row.querySelector('[data-f="chat-id"]')?.value || row.querySelector('.allowed-summary-chat-id')?.textContent || '').toLowerCase();
        const match = !!query && (label.includes(query) || id.includes(query));
        row.classList.toggle('search-match', match);
        collectionMatch = collectionMatch || match;
      }
    } else if (name === 'agents') {
      for (const row of panel.querySelectorAll('.agent-item-row')) {
        const agentName = (row.querySelector('[data-f="name"]')?.value || row.querySelector('.agent-name')?.textContent || '').toLowerCase();
        const goodAt = (row.querySelector('[data-f="good_at"]')?.value || row.querySelector('.agent-skill')?.textContent || '').toLowerCase();
        const match = !!query && (agentName.includes(query) || goodAt.includes(query));
        row.classList.toggle('search-match', match);
        collectionMatch = collectionMatch || match;
      }
    } else if (name === 'models') {
      for (const p of ['claude-code', 'cursor', 'kiro', 'codex', 'agy']) {
        const models = (typeof modelCache !== 'undefined' && modelCache[p]) || [];
        for (const m of models) {
          if (m.id.toLowerCase().includes(query) || (m.label || '').toLowerCase().includes(query)) {
            collectionMatch = true;
          }
        }
      }
      for (const row of panel.querySelectorAll('.model-item-row')) {
        const modelId = (row.querySelector('.model-id')?.textContent || '').toLowerCase();
        const match = !!query && modelId.includes(query);
        row.classList.toggle('search-match', match);
        if (match) collectionMatch = true;
      }
    } else if (name === 'todo-sync') {
      const names = typeof todoSyncConnectors !== 'undefined' ? todoSyncConnectors : [];
      for (const connector of names) {
        const match = !!query && String(connector.name || '').toLowerCase().includes(query);
        collectionMatch = collectionMatch || match;
      }
      for (const row of panel.querySelectorAll('.todo-sync-connector')) {
        const connectorName = (row.querySelector('.todo-sync-name')?.textContent || '').toLowerCase();
        const match = !!query && connectorName.includes(query);
        row.classList.toggle('search-match', match);
        collectionMatch = collectionMatch || match;
      }
    } else if (name === 'todo-types') {
      for (const row of panel.querySelectorAll('.todo-type-row')) {
        const typeName = (row.querySelector('.todo-type-name')?.textContent || row.querySelector('.todo-type-rename-input')?.value || '').toLowerCase();
        const match = !!query && typeName.includes(query);
        row.classList.toggle('search-match', match);
        collectionMatch = collectionMatch || match;
      }
    } else if (name === 'whitelist') {
      for (const item of panel.querySelectorAll('.whitelist-item')) {
        const title = (item.querySelector('.whitelist-name')?.textContent || '').toLowerCase();
        const id = (item.querySelector('.whitelist-id')?.textContent || '').toLowerCase();
        const match = !!query && (title.includes(query) || id.includes(query));
        item.classList.toggle('search-match', match);
        collectionMatch = collectionMatch || match;
      }
    }

    button.hidden = !!query && !nameMatch && !fieldMatch && !collectionMatch;
  }
  for (const heading of document.querySelectorAll('.settings-group-heading')) {
    const names = heading.dataset.groups.split(' ');
    heading.hidden = names.every(name => document.querySelector(`#view-settings [data-section="${name}"]`).hidden);
  }
}

for (const button of document.querySelectorAll('#view-settings nav.side [data-section]')) {
  const name = button.dataset.section;
  const title = document.createElement('span');
  title.className = 'settings-group-label';
  title.textContent = settingsGroupNames[name];
  const badge = document.createElement('span');
  badge.className = 'settings-badge';
  badge.id = 'settings-badge-' + name;
  badge.hidden = true;
  title.appendChild(badge);
  const summary = document.createElement('span');
  summary.className = 'settings-summary';
  summary.id = 'settings-summary-' + name;
  button.replaceChildren(title, summary);
}
el('settings-search').addEventListener('input', filterSettingsGroups);

let confirmDialogTrigger = null;
let confirmDialogCallbacks = {};

function openConfirmDialog({
  title,
  body,
  confirmLabel = '確定',
  cancelLabel = '先不要',
  danger = false,
  alternative = null,
  onConfirm,
  onAlternative,
  onCancel,
}) {
  confirmDialogTrigger = document.activeElement;
  confirmDialogCallbacks = {
    onConfirm,
    onAlternative: alternative?.onClick || alternative?.action || onAlternative,
    onCancel,
  };

  setText('settings-apply-title', title);
  setText('settings-apply-description', body);
  el('settings-apply-groups').hidden = true;

  const confirmBtn = el('confirm-settings-apply');
  confirmBtn.textContent = confirmLabel;
  if (danger) {
    confirmBtn.classList.add('danger');
  } else {
    confirmBtn.classList.remove('danger');
  }

  const cancelBtn = el('cancel-settings-apply');
  cancelBtn.textContent = cancelLabel;

  const altBtn = el('alternative-settings-apply');
  if (altBtn) {
    const altText = typeof alternative === 'string' ? alternative : alternative?.label;
    if (altText) {
      altBtn.textContent = altText;
      altBtn.hidden = false;
    } else {
      altBtn.hidden = true;
    }
  }

  el('settings-apply-overlay').hidden = false;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = true;
  cancelBtn.focus();
}

function closeConfirmDialog() {
  el('settings-apply-overlay').hidden = true;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = false;
  if (confirmDialogTrigger && confirmDialogTrigger.isConnected && !confirmDialogTrigger.hidden && confirmDialogTrigger.offsetParent !== null) {
    confirmDialogTrigger.focus();
  } else {
    focusSettingsAfterAction();
  }
}

function openSettingsApplyDialog() {
  const groups = [...new Set([...settingsPendingGroups, ...settingsChanges().map(settingsGroupForPath)])];
  openConfirmDialog({
    title: '套用並重啟 bot？',
    body: '套用後 bot 會重新啟動，約需數秒；期間 Telegram 的新訊息會在啟動後處理，進行中的工作最多等待 60 秒後中斷。',
    confirmLabel: '套用並重啟',
    cancelLabel: '先不要',
    onConfirm: () => runSettingsAction(true),
  });
  if (groups.length > 0) {
    setText('settings-apply-groups', '會套用：' + groups.map(name => settingsGroupNames[name]).join('、'));
    el('settings-apply-groups').hidden = false;
  }
}

function focusSettingsAfterAction() {
  const navBtn = document.querySelector(`#view-settings nav.side [data-section="${settingsSection}"]`);
  if (!simpleMode && navBtn && navBtn.offsetParent !== null) {
    navBtn.focus();
    return;
  }
  const heading = el('settings-detail-title') || el('settings-page-heading')?.querySelector('h1');
  if (heading) {
    if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1');
    heading.focus();
  }
}

el('cancel-settings-apply').onclick = () => {
  const cb = confirmDialogCallbacks.onCancel;
  if (cb) cb();
  closeConfirmDialog();
};
if (el('alternative-settings-apply')) {
  el('alternative-settings-apply').onclick = () => {
    const cb = confirmDialogCallbacks.onAlternative;
    if (cb) cb();
    closeConfirmDialog();
  };
}
el('confirm-settings-apply').onclick = () => {
  const cb = confirmDialogCallbacks.onConfirm;
  if (cb) cb();
  closeConfirmDialog();
};
el('settings-apply-overlay').addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    event.preventDefault();
    const cb = confirmDialogCallbacks.onCancel;
    if (cb) cb();
    closeConfirmDialog();
  }
  if (event.key === 'Tab') {
    const focusable = [
      el('cancel-settings-apply'),
      el('alternative-settings-apply'),
      el('confirm-settings-apply'),
    ].filter(btn => btn && !btn.hidden);
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
    else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
  }
});
initializeReadfirstRows();
filterSettingsGroups();
