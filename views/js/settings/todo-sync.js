// 設定 › 外部同步：間隔、預設連接器、類型對應與連接器編輯都直接呼叫 API，不經儲存列。

let todoSyncConnectors = [];
let todoSyncTypes = [];
let todoSyncSettings = { interval_hours: 3, default_connector_id: null };
let todoSyncStatus = { running: false, connectors: [] };
let todoSyncPollTimer = null;
let todoSyncEditingId = null;
let todoSyncReplaceToken = false;
let todoSyncTools = [];
let todoSyncDrawerTrigger = null;
let todoSyncStep = 1;
let todoSyncVisited = new Set([1]);
let todoSyncJumpAny = false;
let todoSyncDirty = false;

function todoSyncSummary() {
  const count = todoSyncConnectors.length;
  return count ? count + ' 個連接器' : '尚未設定連接器';
}

async function todoSyncRead(url, options) {
  const res = await fetch(url, options);
  let body = {};
  try { body = await res.json(); } catch (_) {}
  return { res, body };
}

async function refreshTodoSync() {
  try {
    const [connectors, settings, types, status] = await Promise.all([
      todoSyncRead('/api/todo-connectors'),
      todoSyncRead('/api/todo-sync/settings'),
      todoSyncRead('/api/todo-types'),
      todoSyncRead('/api/todo-sync/status'),
    ]);
    todoSyncConnectors = Array.isArray(connectors.body.connectors) ? connectors.body.connectors : [];
    todoSyncTypes = Array.isArray(types.body.types) ? types.body.types : [];
    if (settings.body && settings.body.ok !== false) {
      todoSyncSettings = {
        interval_hours: Number(settings.body.interval_hours) || 3,
        default_connector_id: settings.body.default_connector_id == null ? null : settings.body.default_connector_id,
      };
    }
    if (status.body && status.body.ok !== false) {
      todoSyncStatus = {
        running: !!status.body.running,
        connectors: Array.isArray(status.body.connectors) ? status.body.connectors : [],
      };
    }
    renderTodoSync();
    if (todoSyncStatus.running) scheduleTodoSyncPoll();
  } catch (_) {}
}

function scheduleTodoSyncPoll() {
  if (todoSyncPollTimer) return;
  todoSyncPollTimer = setTimeout(() => {
    todoSyncPollTimer = null;
    refreshTodoSync();
  }, 300);
}

function connectorSyncStatus(id) {
  return (todoSyncStatus.connectors || []).find(item => item.id === id) || null;
}

function todoSyncStatusText(connector) {
  const stat = connectorSyncStatus(connector.id);
  if (!stat || !stat.ended_at) return '尚未同步';
  const parts = ['上次同步 ' + stat.ended_at, '成功 ' + (stat.successes || 0), '失敗 ' + (stat.failures || 0)];
  if (stat.last_error) parts.push(stat.last_error);
  parts.push('待重試 ' + (stat.pending || 0));
  return parts.join(' · ');
}

function connectorOptions(selected) {
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '不同步';
  const nodes = [none];
  for (const connector of todoSyncConnectors) {
    const option = document.createElement('option');
    option.value = String(connector.id);
    option.textContent = connector.name;
    nodes.push(option);
  }
  const select = document.createElement('select');
  for (const option of nodes) select.appendChild(option);
  select.value = selected == null ? '' : String(selected);
  if (select.value === '' && selected != null) select.value = '';
  return select;
}

function renderTodoSync() {
  const interval = el('todo-sync-interval');
  if (interval && document.activeElement !== interval) interval.value = String(todoSyncSettings.interval_hours || 3);
  const fallback = el('todo-sync-default');
  if (fallback) {
    const current = todoSyncSettings.default_connector_id;
    const select = connectorOptions(current);
    select.id = 'todo-sync-default';
    fallback.replaceWith(select);
    select.addEventListener('change', () => saveTodoSyncDefault(select.value));
  }
  const types = el('todo-sync-types');
  if (types) {
    types.replaceChildren();
    for (const type of todoSyncTypes) {
      const row = document.createElement('div');
      row.className = 'row';
      const label = document.createElement('label');
      const select = connectorOptions(type.connector_id);
      const selectId = 'todo-sync-type-' + type.id;
      select.id = selectId;
      label.htmlFor = selectId;
      label.textContent = type.name;
      select.setAttribute('aria-label', type.name + ' 的連接器');
      select.addEventListener('change', () => saveTodoTypeConnector(type.id, select.value));
      row.append(label, select);
      types.appendChild(row);
    }
  }
  const list = el('todo-sync-list');
  if (list) {
    list.replaceChildren();
    for (const connector of todoSyncConnectors) {
      const row = document.createElement('div');
      row.className = 'todo-sync-connector row';
      const name = document.createElement('span');
      name.className = 'todo-sync-name';
      name.textContent = connector.name;
      const edit = document.createElement('button');
      edit.type = 'button';
      edit.className = 'secondary small';
      edit.textContent = '編輯';
      edit.addEventListener('click', () => openTodoSyncEditor(connector));
      const remove = document.createElement('button');
      remove.type = 'button';
      remove.className = 'secondary small';
      remove.textContent = '刪除';
      remove.addEventListener('click', () => confirmDeleteConnector(connector));
      const status = document.createElement('p');
      status.className = 'todo-sync-status';
      status.textContent = todoSyncStatusText(connector);
      row.append(name, edit, remove, status);
      list.appendChild(row);
    }
  }
  const state = el('todo-sync-run-state');
  if (state) state.textContent = todoSyncStatus.running ? '同步中…' : '';
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
}

async function runTodoSyncNow() {
  const { res } = await todoSyncRead('/api/todo-sync/run', { method: 'POST' });
  if (res.status === 409) {
    setTodoSyncError('todo-sync-run-error', '正在同步，請稍候');
    return;
  }
  setTodoSyncError('todo-sync-run-error', '');
  todoSyncStatus.running = true;
  const state = el('todo-sync-run-state');
  if (state) state.textContent = '同步中…';
  await refreshTodoSync();
}

async function saveTodoSyncSettings(patch) {
  const error = el('todo-sync-settings-error');
  if (error) error.hidden = true;
  const { res, body } = await todoSyncRead('/api/todo-sync/settings', {
    method: 'PATCH',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(patch),
  });
  if (!res.ok || body.ok === false) {
    if (error) {
      error.hidden = false;
      error.textContent = body.error || '無法儲存同步設定';
    }
    await refreshTodoSync();
    return;
  }
  await refreshTodoSync();
}

function saveTodoSyncDefault(value) {
  saveTodoSyncSettings({ default_connector_id: value ? Number(value) : null });
}

async function saveTodoTypeConnector(id, value) {
  await todoSyncRead('/api/todo-types/' + id, {
    method: 'PATCH',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ connector_id: value ? Number(value) : null }),
  });
  await refreshTodoSync();
}

function setTodoSyncError(id, message) {
  const node = el(id);
  if (!node) return;
  node.hidden = !message;
  node.textContent = message || '';
}

function openTodoSyncEditor(connector) {
  const drawer = el('todo-sync-drawer');
  if (!drawer) return;
  todoSyncDrawerTrigger = document.activeElement;
  drawer.hidden = false;
  const title = el('todo-sync-drawer-title');
  if (title) title.textContent = connector ? '編輯連接器：' + connector.name : '新增連接器';
  todoSyncEditingId = connector ? connector.id : null;
  todoSyncReplaceToken = !connector;
  el('todo-sync-name').value = connector ? connector.name : '';
  el('todo-sync-enabled').checked = connector ? !!connector.enabled : true;
  el('todo-sync-url').value = connector ? connector.url : '';
  el('todo-sync-create-tool').value = connector ? connector.create_tool : '';
  el('todo-sync-create-args').value = connector ? JSON.stringify(connector.create_args, null, 2) : '';
  el('todo-sync-id-path').value = connector ? connector.id_path : '';
  el('todo-sync-update-tool').value = connector && connector.update_tool ? connector.update_tool : '';
  el('todo-sync-update-args').value = connector && connector.update_args ? JSON.stringify(connector.update_args, null, 2) : '';
  const map = connector && connector.status_map ? connector.status_map : {};
  el('todo-sync-status-open').value = map.open || '';
  el('todo-sync-status-doing').value = map.doing || '';
  el('todo-sync-status-done').value = map.done || '';
  el('todo-sync-status-cancelled').value = map.cancelled || '';
  renderTodoSyncParamRows(connector && Array.isArray(connector.params) ? connector.params : []);
  setTodoSyncParamHint(0);
  const token = el('todo-sync-token');
  token.value = '';
  token.hidden = !todoSyncReplaceToken;
  const note = el('todo-sync-token-note');
  if (connector && connector.token_set) note.textContent = '•••• ' + (connector.token_hint || '');
  else note.textContent = '未設定';
  el('todo-sync-token-replace').hidden = !connector;
  setTodoSyncError('todo-sync-create-error', '');
  setTodoSyncError('todo-sync-update-error', '');
  setTodoSyncError('todo-sync-editor-error', '');
  showTodoSyncNeeds('todo-sync-create-needs', []);
  showTodoSyncNeeds('todo-sync-update-needs', []);
  el('todo-sync-suggest-notes').textContent = '';
  el('todo-sync-suggest-notes').hidden = true;
  el('todo-sync-suggest-hint').textContent = '';
  el('todo-sync-suggest-hint').hidden = true;
  el('todo-sync-schema').hidden = true;
  el('todo-sync-preview-out').hidden = true;
  el('todo-sync-push-result').hidden = true;
  el('todo-sync-tool-list').replaceChildren();
  setTodoSyncError('todo-sync-name-error', '');
  setTodoSyncError('todo-sync-url-error', '');
  todoSyncJumpAny = !!connector;
  todoSyncVisited = connector ? new Set([1, 2, 3, 4, 5]) : new Set([1]);
  showTodoSyncStep(1, false);
  todoSyncDirty = false;
  el('todo-sync-name').focus();
}

function closeTodoSyncDrawer() {
  const drawer = el('todo-sync-drawer');
  if (drawer) drawer.hidden = true;
  const trigger = todoSyncDrawerTrigger;
  todoSyncDrawerTrigger = null;
  if (trigger && trigger.isConnected) trigger.focus();
}

function requestCloseTodoSyncDrawer() {
  const drawer = el('todo-sync-drawer');
  if (!drawer || drawer.hidden) return;
  if (!todoSyncDirty || typeof openConfirmDialog !== 'function') {
    closeTodoSyncDrawer();
    return;
  }
  openConfirmDialog({
    title: '放棄未儲存的變更？',
    body: '放棄未儲存的變更？',
    confirmLabel: '放棄',
    cancelLabel: '取消',
    onConfirm: () => {
      todoSyncDirty = false;
      closeTodoSyncDrawer();
    },
  });
}

function todoSyncStepForSaveError(message) {
  if (/佔位符|範本/.test(message)) return 2;
  if (/參數/.test(message)) return 4;
  if (/名稱|網址/.test(message)) return 1;
  return 5;
}

function todoSyncFocusable() {
  const root = el('todo-sync-editor');
  if (!root) return [];
  return [...root.querySelectorAll('a[href], button, input, select, textarea')].filter(node => {
    if (node.disabled || node.hidden) return false;
    if (node.closest('[hidden]')) return false;
    return node.getClientRects().length > 0;
  });
}

function onTodoSyncDrawerKeydown(event) {
  const drawer = el('todo-sync-drawer');
  if (!drawer || drawer.hidden) return;
  if (event.key === 'Escape') {
    event.preventDefault();
    requestCloseTodoSyncDrawer();
    return;
  }
  if (event.key !== 'Tab') return;
  const items = todoSyncFocusable();
  if (!items.length) return;
  const first = items[0];
  const last = items[items.length - 1];
  if (event.shiftKey && document.activeElement === first) {
    event.preventDefault();
    last.focus();
  } else if (!event.shiftKey && document.activeElement === last) {
    event.preventDefault();
    first.focus();
  }
}

function showTodoSyncStep(step, markVisited) {
  todoSyncStep = step;
  if (markVisited) todoSyncVisited.add(step);
  document.querySelectorAll('[data-todo-sync-step]').forEach(node => {
    node.hidden = Number(node.dataset.todoSyncStep) !== step;
  });
  document.querySelectorAll('#todo-sync-steps button').forEach(button => {
    const number = Number(button.dataset.step);
    if (number === step) button.setAttribute('aria-current', 'step');
    else button.removeAttribute('aria-current');
    button.disabled = !todoSyncJumpAny && !todoSyncVisited.has(number);
  });
  const back = el('todo-sync-back');
  const next = el('todo-sync-next');
  if (back) back.hidden = step === 1;
  if (next) next.hidden = step === 5;
  if (step === 5) renderTodoSyncSummary();
}

function todoSyncGoNext() {
  if (todoSyncStep === 1) {
    const name = el('todo-sync-name').value.trim();
    const url = el('todo-sync-url').value.trim();
    setTodoSyncError('todo-sync-name-error', name ? '' : '必填');
    setTodoSyncError('todo-sync-url-error', url ? '' : '必填');
    if (!name || !url) return;
  }
  showTodoSyncStep(Math.min(5, todoSyncStep + 1), true);
}

function todoSyncGoBack() {
  showTodoSyncStep(Math.max(1, todoSyncStep - 1), false);
}

function todoSyncGoTo(step) {
  if (!todoSyncJumpAny && !todoSyncVisited.has(step)) return;
  showTodoSyncStep(step, false);
}

function renderTodoSyncSummary() {
  const root = el('todo-sync-summary');
  if (!root) return;
  const params = readTodoSyncParams();
  const required = params.filter(param => param.required).length;
  const statusText = id => el(id).value.trim() || '不同步';
  const rows = [
    ['名稱', el('todo-sync-name').value.trim() + ' · ' + (el('todo-sync-enabled').checked ? '啟用' : '停用'), 1],
    ['MCP 網址', el('todo-sync-url').value.trim(), 1],
    ['新增工具', el('todo-sync-create-tool').value.trim() || '未填', 2],
    ['更新工具', el('todo-sync-update-tool').value.trim() || '不更新', 2],
    ['外部編號路徑', el('todo-sync-id-path').value.trim() || '未填', 2],
    ['未開始', statusText('todo-sync-status-open'), 3],
    ['進行中', statusText('todo-sync-status-doing'), 3],
    ['已完成', statusText('todo-sync-status-done'), 3],
    ['已取消', statusText('todo-sync-status-cancelled'), 3],
    ['參數', params.length + ' 個，必填 ' + required + ' 個', 4],
  ];
  root.replaceChildren();
  for (const [label, value, step] of rows) {
    const row = document.createElement('div');
    row.className = 'todo-sync-summary-row';
    const term = document.createElement('span');
    term.textContent = label;
    const detail = document.createElement('span');
    detail.textContent = value;
    const edit = document.createElement('button');
    edit.type = 'button';
    edit.className = 'secondary small';
    edit.textContent = '修改';
    edit.addEventListener('click', () => todoSyncGoTo(step));
    row.append(term, detail, edit);
    root.appendChild(row);
  }
}

function parseTodoSyncJson(id, errorId) {
  const text = el(id).value.trim();
  if (!text) return { ok: true, value: null };
  try {
    return { ok: true, value: JSON.parse(text) };
  } catch (_) {
    setTodoSyncError(errorId, '參數範本不是 JSON');
    return { ok: false };
  }
}

function statusValue(id) {
  const text = el(id).value.trim();
  return text ? text : null;
}

async function saveTodoSyncEditor() {
  setTodoSyncError('todo-sync-create-error', '');
  setTodoSyncError('todo-sync-update-error', '');
  setTodoSyncError('todo-sync-editor-error', '');
  const createArgs = parseTodoSyncJson('todo-sync-create-args', 'todo-sync-create-error');
  if (!createArgs.ok) {
    showTodoSyncStep(2, true);
    return;
  }
  const updateText = el('todo-sync-update-args').value.trim();
  const updateTool = el('todo-sync-update-tool').value.trim();
  let updateArgs = null;
  if (updateText) {
    const parsed = parseTodoSyncJson('todo-sync-update-args', 'todo-sync-update-error');
    if (!parsed.ok) {
      showTodoSyncStep(2, true);
      return;
    }
    updateArgs = parsed.value;
  }
  const payload = {
    name: el('todo-sync-name').value,
    enabled: el('todo-sync-enabled').checked,
    url: el('todo-sync-url').value,
    create_tool: el('todo-sync-create-tool').value,
    create_args: createArgs.value,
    id_path: el('todo-sync-id-path').value,
    update_tool: updateTool || null,
    update_args: updateTool ? updateArgs : null,
    status_map: {
      open: statusValue('todo-sync-status-open'),
      doing: statusValue('todo-sync-status-doing'),
      done: statusValue('todo-sync-status-done'),
      cancelled: statusValue('todo-sync-status-cancelled'),
    },
    params: readTodoSyncParams(),
  };
  if (todoSyncReplaceToken) payload.token = el('todo-sync-token').value;
  const creating = todoSyncEditingId == null;
  const { res, body } = await todoSyncRead(creating ? '/api/todo-connectors' : '/api/todo-connectors/' + todoSyncEditingId, {
    method: creating ? 'POST' : 'PATCH',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok || body.ok === false) {
    const message = body.error || '無法儲存連接器';
    const named = /佔位符\s+(\S+)/.exec(message);
    const token = named ? named[1] : '';
    let step = 5;
    if (token && el('todo-sync-create-args').value.includes(token)) {
      setTodoSyncError('todo-sync-create-error', message);
      step = 2;
    } else if (token && el('todo-sync-update-args').value.includes(token)) {
      setTodoSyncError('todo-sync-update-error', message);
      step = 2;
    } else {
      setTodoSyncError('todo-sync-editor-error', message);
      step = todoSyncStepForSaveError(message);
    }
    showTodoSyncStep(step, true);
    return;
  }
  if (creating) todoSyncEditingId = body.id;
  todoSyncReplaceToken = false;
  todoSyncDirty = false;
  await refreshTodoSync();
  closeTodoSyncDrawer();
}

function todoSyncSuggestFilled() {
  return [
    'todo-sync-create-tool',
    'todo-sync-create-args',
    'todo-sync-update-tool',
    'todo-sync-update-args',
    'todo-sync-id-path',
    'todo-sync-status-open',
    'todo-sync-status-doing',
    'todo-sync-status-done',
    'todo-sync-status-cancelled',
  ].some(id => el(id).value.trim() !== '') || readTodoSyncParams().length > 0;
}

function confirmTodoSyncOverwrite() {
  return new Promise(resolve => {
    if (typeof openConfirmDialog !== 'function') {
      resolve(false);
      return;
    }
    openConfirmDialog({
      title: '覆蓋已填的欄位？',
      body: 'AI 會覆蓋新增工具、參數範本、更新工具、外部編號路徑與狀態對應。',
      confirmLabel: '覆蓋',
      onConfirm: () => resolve(true),
      onCancel: () => resolve(false),
    });
  });
}

function showTodoSyncNeeds(id, names) {
  const node = el(id);
  node.replaceChildren();
  const labels = (Array.isArray(names) ? names : []).filter(name => typeof name === 'string' && name.trim());
  node.hidden = labels.length === 0;
  for (const name of labels) {
    const span = document.createElement('span');
    span.textContent = name.trim() + ' 需要你填寫';
    node.appendChild(span);
  }
}

function todoSyncStatusValue(value) {
  return typeof value === 'string' ? value : '';
}

function applyTodoSyncSuggestion(body) {
  el('todo-sync-create-tool').value = body.create_tool || '';
  el('todo-sync-create-args').value = body.create_args ? JSON.stringify(body.create_args, null, 2) : '';
  el('todo-sync-update-tool').value = body.update_tool || '';
  el('todo-sync-update-args').value = body.update_args ? JSON.stringify(body.update_args, null, 2) : '';
  el('todo-sync-id-path').value = body.id_path || '';
  const status = body.status_map || {};
  el('todo-sync-status-open').value = todoSyncStatusValue(status.open);
  el('todo-sync-status-doing').value = todoSyncStatusValue(status.doing);
  el('todo-sync-status-done').value = todoSyncStatusValue(status.done);
  el('todo-sync-status-cancelled').value = todoSyncStatusValue(status.cancelled);
  const params = Array.isArray(body.params) ? body.params : [];
  renderTodoSyncParamRows(params);
  const missingDefaults = params.filter(param => param && param.required && (param.default == null || String(param.default).trim() === '')).length;
  setTodoSyncParamHint(missingDefaults);
  showTodoSyncNeeds('todo-sync-create-needs', []);
  showTodoSyncNeeds('todo-sync-update-needs', []);
  const notes = el('todo-sync-suggest-notes');
  notes.textContent = typeof body.notes === 'string' ? body.notes : '';
  notes.hidden = notes.textContent === '';
  const hint = el('todo-sync-suggest-hint');
  hint.textContent = '儲存前請先用「試推一筆」確認外部編號路徑';
  hint.hidden = false;
  todoSyncDirty = true;
  showTodoSyncStep(2, true);
}

async function suggestTodoSync() {
  const url = el('todo-sync-url').value.trim();
  if (!url) {
    setTodoSyncError('todo-sync-editor-error', '請先填寫 MCP 網址');
    return;
  }
  if (todoSyncSuggestFilled()) {
    const overwrite = await confirmTodoSyncOverwrite();
    if (!overwrite) return;
  }
  const button = el('todo-sync-suggest');
  setSuggestBusy(button, true);
  try {
    const payload = { url };
    if (todoSyncReplaceToken) {
      const token = el('todo-sync-token').value;
      if (token) payload.token = token;
    }
    if (todoSyncEditingId != null) payload.id = todoSyncEditingId;
    const { res, body } = await todoSyncRead('/api/todo-connectors/suggest', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (!res.ok || body.ok === false) {
      setTodoSyncError('todo-sync-editor-error', body.error || '無法分析連接器');
      return;
    }
    setTodoSyncError('todo-sync-editor-error', '');
    applyTodoSyncSuggestion(body);
  } finally {
    setSuggestBusy(button, false);
  }
}

function setSuggestBusy(button, busy) {
  button.disabled = busy;
  button.textContent = busy ? 'AI 分析中…' : '讓 AI 幫我填';
}

async function loadTodoSyncTools() {
  const url = el('todo-sync-url').value.trim();
  if (!url) {
    setTodoSyncError('todo-sync-editor-error', '請先填寫 MCP 網址');
    return;
  }
  const payload = { url };
  if (todoSyncReplaceToken) {
    const token = el('todo-sync-token').value;
    if (token) payload.token = token;
  }
  if (todoSyncEditingId != null) payload.id = todoSyncEditingId;
  const { res, body } = await todoSyncRead('/api/todo-connectors/tools', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const list = el('todo-sync-tool-list');
  list.replaceChildren();
  if (!res.ok || body.ok === false) {
    setTodoSyncError('todo-sync-editor-error', body.error || '無法讀取工具清單');
    return;
  }
  setTodoSyncError('todo-sync-editor-error', '');
  todoSyncTools = Array.isArray(body.tools) ? body.tools : [];
  for (const tool of todoSyncTools) {
    const row = document.createElement('div');
    row.className = 'todo-sync-tool';
    const name = document.createElement('span');
    name.className = 'todo-sync-tool-name';
    name.textContent = tool.name;
    const useCreate = document.createElement('button');
    useCreate.type = 'button';
    useCreate.className = 'secondary small';
    useCreate.textContent = '用於新增';
    useCreate.addEventListener('click', () => selectTodoSyncTool(tool, 'create'));
    const useUpdate = document.createElement('button');
    useUpdate.type = 'button';
    useUpdate.className = 'secondary small';
    useUpdate.textContent = '用於更新';
    useUpdate.addEventListener('click', () => selectTodoSyncTool(tool, 'update'));
    row.append(name, useCreate, useUpdate);
    list.appendChild(row);
  }
}

function selectTodoSyncTool(tool, target) {
  el(target === 'create' ? 'todo-sync-create-tool' : 'todo-sync-update-tool').value = tool.name;
  const schema = el('todo-sync-schema');
  schema.hidden = false;
  schema.textContent = JSON.stringify(tool.input_schema || {}, null, 2);
}

async function previewTodoSync() {
  if (todoSyncEditingId == null) {
    setTodoSyncError('todo-sync-editor-error', '請先儲存連接器，再預覽參數');
    return;
  }
  const { res, body } = await todoSyncRead('/api/todo-connectors/' + todoSyncEditingId + '/preview', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: '{}',
  });
  const out = el('todo-sync-preview-out');
  if (!res.ok || body.ok === false) {
    setTodoSyncError('todo-sync-editor-error', body.error || '無法預覽參數');
    return;
  }
  setTodoSyncError('todo-sync-editor-error', '');
  out.hidden = false;
  out.textContent = JSON.stringify({ create_args: body.create_args, update_args: body.update_args }, null, 2);
}

function confirmTodoSyncPush() {
  if (typeof openConfirmDialog !== 'function') return;
  openConfirmDialog({
    title: '試推一筆',
    body: '這會在外部服務真的建立一筆待辦。',
    confirmLabel: '建立',
    onConfirm: () => { runTodoSyncPush(); },
  });
}

async function runTodoSyncPush() {
  if (todoSyncEditingId == null) return;
  const result = el('todo-sync-push-result');
  const { res, body } = await todoSyncRead('/api/todo-connectors/' + todoSyncEditingId + '/test-push', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: '{}',
  });
  result.hidden = false;
  if (body.external_id) result.textContent = '外部編號 ' + body.external_id;
  else result.textContent = body.error || (res.ok ? '試推失敗' : '無法試推');
}

function confirmDeleteConnector(connector) {
  if (typeof openConfirmDialog !== 'function') return;
  openConfirmDialog({
    title: '刪除連接器',
    body: '刪除連接器「' + connector.name + '」？',
    confirmLabel: '刪除',
    danger: true,
    onConfirm: () => { deleteTodoSyncConnector(connector.id); },
  });
}

async function deleteTodoSyncConnector(id) {
  await todoSyncRead('/api/todo-connectors/' + id, { method: 'DELETE' });
  if (todoSyncEditingId === id) closeTodoSyncDrawer();
  await refreshTodoSync();
}

if (el('todo-sync-interval')) {
  el('todo-sync-interval').addEventListener('change', () => {
    const hours = Number(el('todo-sync-interval').value);
    saveTodoSyncSettings({ interval_hours: hours });
  });
}
if (el('todo-sync-add')) el('todo-sync-add').addEventListener('click', () => openTodoSyncEditor(null));
if (el('todo-sync-close')) el('todo-sync-close').addEventListener('click', requestCloseTodoSyncDrawer);
if (el('todo-sync-next')) el('todo-sync-next').addEventListener('click', todoSyncGoNext);
if (el('todo-sync-back')) el('todo-sync-back').addEventListener('click', todoSyncGoBack);
if (el('todo-sync-steps')) el('todo-sync-steps').addEventListener('click', event => {
  const button = event.target.closest('button');
  if (!button || button.disabled) return;
  const step = Number(button.dataset.step);
  if (step) todoSyncGoTo(step);
});
if (el('todo-sync-backdrop')) el('todo-sync-backdrop').addEventListener('click', requestCloseTodoSyncDrawer);
if (el('todo-sync-editor') && !el('todo-sync-editor').dataset.dirtyBound) {
  el('todo-sync-editor').dataset.dirtyBound = '1';
  el('todo-sync-editor').addEventListener('input', () => { todoSyncDirty = true; });
  el('todo-sync-editor').addEventListener('change', () => { todoSyncDirty = true; });
}
if (el('todo-sync-editor')) el('todo-sync-editor').addEventListener('keydown', onTodoSyncDrawerKeydown);
if (el('todo-sync-run')) el('todo-sync-run').addEventListener('click', () => { runTodoSyncNow(); });
if (el('todo-sync-tools')) el('todo-sync-tools').addEventListener('click', () => { loadTodoSyncTools(); });
if (el('todo-sync-suggest')) el('todo-sync-suggest').addEventListener('click', () => { suggestTodoSync(); });
if (el('todo-sync-preview')) el('todo-sync-preview').addEventListener('click', () => { previewTodoSync(); });
if (el('todo-sync-push')) el('todo-sync-push').addEventListener('click', confirmTodoSyncPush);
if (el('todo-sync-save')) el('todo-sync-save').addEventListener('click', () => { saveTodoSyncEditor(); });
if (el('todo-sync-param-add')) el('todo-sync-param-add').addEventListener('click', () => addTodoSyncParamRow({}));

function renderTodoSyncParamRows(params) {
  const list = el('todo-sync-param-rows');
  if (!list) return;
  list.replaceChildren();
  for (const param of params) addTodoSyncParamRow(param || {});
}

function addTodoSyncParamRow(param) {
  const list = el('todo-sync-param-rows');
  if (!list) return;
  const row = document.createElement('div');
  row.className = 'todo-sync-param-row';
  row.append(
    todoSyncParamField('名稱', 'todo-sync-param-name', param.name || ''),
    todoSyncParamField('顯示名稱', 'todo-sync-param-label', param.label || ''),
    todoSyncParamField('說明', 'todo-sync-param-description', param.description || ''),
    todoSyncParamField('預設值', 'todo-sync-param-default', param.default || '')
  );
  const required = document.createElement('label');
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.className = 'todo-sync-param-required';
  box.checked = !!param.required;
  required.append(box, document.createTextNode('必填'));
  const remove = document.createElement('button');
  remove.type = 'button';
  remove.className = 'secondary small';
  remove.textContent = '移除';
  remove.addEventListener('click', () => row.remove());
  row.append(required, remove);
  list.appendChild(row);
}

function todoSyncParamField(labelText, className, value) {
  const label = document.createElement('label');
  label.textContent = labelText;
  const input = document.createElement('input');
  input.type = 'text';
  input.className = className;
  input.value = value;
  input.autocomplete = 'off';
  label.appendChild(input);
  return label;
}

function readTodoSyncParams() {
  const list = el('todo-sync-param-rows');
  if (!list) return [];
  return [...list.querySelectorAll('.todo-sync-param-row')].map(row => ({
    name: row.querySelector('.todo-sync-param-name').value.trim(),
    label: row.querySelector('.todo-sync-param-label').value.trim(),
    description: row.querySelector('.todo-sync-param-description').value,
    required: row.querySelector('.todo-sync-param-required').checked,
    default: row.querySelector('.todo-sync-param-default').value.trim() || null,
  })).filter(param => param.name !== '' || param.label !== '');
}

function setTodoSyncParamHint(missing) {
  const hint = el('todo-sync-param-hint');
  const dot = el('todo-sync-step-param-dot');
  if (dot) dot.hidden = !missing;
  if (!hint) return;
  if (!missing) {
    hint.hidden = true;
    hint.textContent = '';
    return;
  }
  hint.hidden = false;
  hint.textContent = '有 ' + missing + ' 個必填參數沒有預設值，請填預設值或在類型說明中告訴大腦怎麼處理';
}
if (el('todo-sync-token-replace')) {
  el('todo-sync-token-replace').addEventListener('click', () => {
    todoSyncReplaceToken = true;
    el('todo-sync-token').hidden = false;
    el('todo-sync-token').focus();
  });
}
