// 自動化 › 外部同步：間隔、預設連接器、連接器卡片與連接器編輯對話框都直接呼叫 API，不經設定儲存列。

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
let todoSyncToolsKey = '';
let todoSyncSetupDone = false;
let todoSyncSuggested = null;
let todoSyncApplyState = new Map();

async function todoSyncRead(url, options) {
  const res = await fetch(url, options);
  let body = {};
  try { body = await res.json(); } catch (_) {}
  return { res, body };
}

async function refreshTodoSync() {
  if (todoSyncFeature !== true) return;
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

function todoSyncLastRunText(stat) {
  if (!stat || !stat.ended_at) return '尚未同步';
  const parts = [stat.ended_at, '成功 ' + (stat.successes || 0) + ' 筆'];
  if (stat.failures) parts.push('失敗 ' + stat.failures + ' 筆');
  const text = parts.join('・');
  return stat.last_error ? text + '：' + stat.last_error : text;
}

function todoSyncAppliedTypes(connector) {
  const names = todoSyncTypes.filter(type => type.connector_id === connector.id).map(type => type.name);
  if (todoSyncSettings.default_connector_id === connector.id) names.push('（沒有類型的待辦）');
  return names.length ? names.join('、') : '尚未套用到任何類型';
}

function todoSyncOptionsText(connector) {
  const lines = [];
  for (const param of connector.params || []) {
    if (!param.options_source) continue;
    const label = param.label || param.name;
    if (param.options_error) lines.push(label + '：抓取失敗（' + param.options_error + '）');
    else if (!param.options_fetched_at) lines.push(label + '：尚未抓取');
    else lines.push(label + '：' + (param.options || []).length + ' 個（' + param.options_fetched_at + ' 更新）');
  }
  return lines;
}

function todoSyncPendingLines(stat) {
  if (!stat) return [];
  const lines = (stat.missing_params || []).map(item => item.todos + ' 筆待辦缺少參數「' + item.label + '」');
  const retries = (stat.pending || 0) - (stat.missing_todos || 0);
  if (retries > 0) lines.push(retries + ' 筆待重試');
  return lines;
}

function todoSyncCardRow(term, lines) {
  const row = document.createElement('div');
  row.className = 'todo-sync-card-row';
  const label = document.createElement('dt');
  label.textContent = term;
  const value = document.createElement('dd');
  for (const line of lines) {
    const part = document.createElement('div');
    part.textContent = line;
    value.appendChild(part);
  }
  row.append(label, value);
  return row;
}

function todoSyncBadge(text, kind) {
  const badge = document.createElement('span');
  badge.className = 'schedule-status-badge todo-sync-badge todo-sync-badge-' + kind;
  badge.textContent = text;
  return badge;
}

function renderTodoSyncCard(connector) {
  const stat = connectorSyncStatus(connector.id);
  const card = document.createElement('div');
  card.className = 'todo-sync-connector';
  card.dataset.id = String(connector.id);
  const head = document.createElement('div');
  head.className = 'todo-sync-card-head';
  const name = document.createElement('h3');
  name.className = 'todo-sync-name';
  name.textContent = connector.name;
  head.append(name, todoSyncBadge(connector.enabled ? '啟用' : '停用', connector.enabled ? 'on' : 'off'));
  if (stat && (stat.last_error || stat.failures)) head.appendChild(todoSyncBadge('上次失敗', 'failed'));
  const facts = document.createElement('dl');
  facts.className = 'todo-sync-card-facts';
  facts.appendChild(todoSyncCardRow('套用的類型', [todoSyncAppliedTypes(connector)]));
  facts.appendChild(todoSyncCardRow('上次同步', [todoSyncLastRunText(stat)]));
  const options = todoSyncOptionsText(connector);
  if (options.length) facts.appendChild(todoSyncCardRow('選項', options));
  const pending = todoSyncPendingLines(stat);
  if (pending.length) facts.appendChild(todoSyncCardRow('待處理', pending));
  const actions = document.createElement('div');
  actions.className = 'todo-sync-card-actions';
  const edit = document.createElement('button');
  edit.type = 'button';
  decorateButton(edit, { icon: 'pencil', label: '編輯' });
  edit.addEventListener('click', () => openTodoSyncEditor(connector));
  const remove = document.createElement('button');
  remove.type = 'button';
  decorateButton(remove, { icon: 'trash', label: '刪除', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  remove.addEventListener('click', () => confirmDeleteConnector(connector));
  actions.append(edit, remove);
  card.append(head, facts, actions);
  return card;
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
  const list = el('todo-sync-list');
  if (list) {
    list.replaceChildren();
    if (!todoSyncConnectors.length) {
      const empty = document.createElement('p');
      empty.className = 'schedule-empty-msg';
      empty.textContent = '尚未設定外部同步。';
      list.appendChild(empty);
    }
    for (const connector of todoSyncConnectors) list.appendChild(renderTodoSyncCard(connector));
  }
  const state = el('todo-sync-run-state');
  if (state) state.textContent = todoSyncStatus.running ? '同步中…' : '';
  if (typeof renderAutomationSummary === 'function') renderAutomationSummary();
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

function setTodoSyncError(id, message) {
  const node = el(id);
  if (!node) return;
  node.hidden = !message;
  node.textContent = message || '';
}

const TODO_SYNC_FIELD_OPTIONS = [
  ['', '不填'],
  ['title', '待辦標題'],
  ['content', '待辦內文'],
  ['due_at', '待辦期限（日期時間）'],
  ['due_date', '待辦期限（日期）'],
  ['start_at', '待辦開始（日期時間）'],
  ['start_date', '待辦開始（日期）'],
  ['status', '待辦狀態（依下方狀態對應）'],
  ['fixed', '固定值'],
  ['param', '每筆待辦自行填寫'],
];
const TODO_SYNC_FIELD_LABELS = Object.fromEntries(TODO_SYNC_FIELD_OPTIONS.filter(item => item[0] && item[0] !== 'fixed' && item[0] !== 'param'));
const TODO_SYNC_STATUS_SLOTS = ['open', 'doing', 'done', 'cancelled'];
const TODO_SYNC_INSTRUCTION_MAX = 1000;

function openTodoSyncEditor(connector) {
  const overlay = el('todo-sync-overlay');
  if (!overlay) return;
  todoSyncDrawerTrigger = document.activeElement;
  overlay.hidden = false;
  const title = el('todo-sync-drawer-title');
  if (title) title.textContent = connector ? '編輯外部同步：' + connector.name : '新增外部同步';
  todoSyncEditingId = connector ? connector.id : null;
  todoSyncReplaceToken = !connector;
  todoSyncTools = [];
  todoSyncToolsKey = '';
  todoSyncSetupDone = false;
  todoSyncSuggested = null;
  todoSyncApplyState = new Map();
  el('todo-sync-name').value = connector ? connector.name : '';
  el('todo-sync-enabled').checked = connector ? !!connector.enabled : true;
  el('todo-sync-url').value = connector ? connector.url : '';
  el('todo-sync-create-args').value = connector ? JSON.stringify(connector.create_args, null, 2) : '';
  el('todo-sync-id-path').value = connector ? connector.id_path : '';
  el('todo-sync-update-args').value = connector && connector.update_args ? JSON.stringify(connector.update_args, null, 2) : '';
  const map = connector && connector.status_map ? connector.status_map : {};
  for (const slot of TODO_SYNC_STATUS_SLOTS) el('todo-sync-status-' + slot).value = map[slot] || '';
  renderTodoSyncParamRows(connector && Array.isArray(connector.params) ? connector.params : [], true);
  refreshTodoSyncToolControls(connector ? connector.create_tool : '', connector && connector.update_tool ? connector.update_tool : '');
  const token = el('todo-sync-token');
  token.value = '';
  token.hidden = !todoSyncReplaceToken;
  const note = el('todo-sync-token-note');
  note.hidden = !connector;
  if (connector && connector.token_set) note.textContent = '•••• ' + (connector.token_hint || '');
  else note.textContent = '未設定';
  el('todo-sync-token-replace').hidden = !connector;
  for (const id of ['todo-sync-create-error', 'todo-sync-update-error', 'todo-sync-editor-error', 'todo-sync-name-error', 'todo-sync-url-error']) setTodoSyncError(id, '');
  showTodoSyncNeeds('todo-sync-create-needs', []);
  showTodoSyncNeeds('todo-sync-update-needs', []);
  for (const id of ['todo-sync-suggest-notes', 'todo-sync-suggest-hint', 'todo-sync-tools-ok']) {
    el(id).textContent = '';
    el(id).hidden = true;
  }
  el('todo-sync-preview-out').hidden = true;
  el('todo-sync-push-result').hidden = true;
  el('todo-sync-advanced').open = false;
  todoSyncJumpAny = !!connector;
  todoSyncVisited = connector ? new Set([1, 2, 3]) : new Set([1]);
  showTodoSyncStep(1, false);
  todoSyncDirty = false;
  el('todo-sync-name').focus();
}

function closeTodoSyncDrawer() {
  const overlay = el('todo-sync-overlay');
  if (overlay) overlay.hidden = true;
  const trigger = todoSyncDrawerTrigger;
  todoSyncDrawerTrigger = null;
  if (trigger && trigger.isConnected) trigger.focus();
}

function requestCloseTodoSyncDrawer() {
  const overlay = el('todo-sync-overlay');
  if (!overlay || overlay.hidden) return;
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
  if (/佔位符|範本|參數|選項/.test(message)) return 2;
  if (/名稱|網址/.test(message)) return 1;
  return 3;
}

function todoSyncFocusable() {
  const root = el('todo-sync-editor');
  if (!root) return [];
  return [...root.querySelectorAll('a[href], button, input, select, textarea, summary')].filter(node => {
    if (node.disabled || node.hidden) return false;
    if (node.closest('[hidden]')) return false;
    return node.getClientRects().length > 0;
  });
}

function onTodoSyncDrawerKeydown(event) {
  const overlay = el('todo-sync-overlay');
  if (!overlay || overlay.hidden) return;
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
    button.classList.toggle('done', number < step && todoSyncVisited.has(number));
    button.disabled = !todoSyncJumpAny && !todoSyncVisited.has(number);
  });
  el('todo-sync-back').hidden = step === 1;
  el('todo-sync-next').hidden = step === 3;
  el('todo-sync-save').hidden = step !== 3;
  refreshTodoSyncFooter();
  if (step === 2) enterTodoSyncMapping();
  if (step === 3) enterTodoSyncFinish();
}

function refreshTodoSyncFooter() {
  const connected = todoSyncEditingId != null || todoSyncSetupDone;
  setButtonLabel(el('todo-sync-next'), todoSyncStep === 1 && !connected ? '連線並自動設定' : '下一步');
  el('todo-sync-suggest').hidden = !(todoSyncStep === 1 && connected);
}

function validateTodoSyncConnection() {
  const name = el('todo-sync-name').value.trim();
  const url = el('todo-sync-url').value.trim();
  setTodoSyncError('todo-sync-name-error', name ? '' : '必填');
  setTodoSyncError('todo-sync-url-error', url ? '' : '必填');
  return !!(name && url);
}

function todoSyncGoNext() {
  if (todoSyncStep === 1) {
    if (!validateTodoSyncConnection()) return;
    if (todoSyncEditingId == null && !todoSyncSetupDone) {
      connectAndSuggestTodoSync(el('todo-sync-next'));
      return;
    }
  }
  showTodoSyncStep(Math.min(3, todoSyncStep + 1), true);
}

function todoSyncGoBack() {
  showTodoSyncStep(Math.max(1, todoSyncStep - 1), false);
}

function todoSyncGoTo(step) {
  if (!todoSyncJumpAny && !todoSyncVisited.has(step)) return;
  showTodoSyncStep(step, false);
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

// 原始範本文字框是對照表的唯一資料來源；回傳物件、或 false（不是 JSON 物件）。
function todoSyncTemplate(id) {
  const text = el(id).value.trim();
  if (!text) return {};
  try {
    const value = JSON.parse(text);
    return value && typeof value === 'object' && !Array.isArray(value) ? value : false;
  } catch (_) {
    return false;
  }
}

function writeTodoSyncTemplate(template) {
  el('todo-sync-create-args').value = JSON.stringify(template, null, 2);
  todoSyncDirty = true;
}

function todoSyncClassify(value) {
  if (value === undefined) return { kind: '' };
  if (typeof value === 'string') {
    const exact = /^\{\{\s*([A-Za-z0-9_.]+)\s*\}\}$/.exec(value);
    if (exact) {
      const token = exact[1];
      if (TODO_SYNC_FIELD_LABELS[token]) return { kind: token };
      if (token.startsWith('param.')) return { kind: 'param', param: token.slice(6) };
      return { kind: 'custom' };
    }
    if (!value.includes('{{')) return { kind: 'fixed', text: value };
  }
  return { kind: 'custom' };
}

function todoSyncToolNamed(name) {
  return todoSyncTools.find(tool => tool.name === name) || null;
}

function todoSyncSchemaProps(tool) {
  const schema = tool && tool.input_schema && typeof tool.input_schema === 'object' ? tool.input_schema : {};
  const props = schema.properties && typeof schema.properties === 'object' ? schema.properties : {};
  const required = Array.isArray(schema.required) ? schema.required : [];
  return { props, required };
}

function todoSyncToolLabel(tool) {
  const first = typeof tool.description === 'string' ? tool.description.trim().split('\n')[0] : '';
  if (!first) return tool.name;
  return tool.name + '（' + (first.length > 24 ? first.slice(0, 24) + '…' : first) + '）';
}

function fillTodoSyncToolSelect(select, value, emptyLabel) {
  select.replaceChildren();
  const blank = document.createElement('option');
  blank.value = '';
  blank.textContent = emptyLabel;
  select.appendChild(blank);
  for (const tool of todoSyncTools) {
    const option = document.createElement('option');
    option.value = tool.name;
    option.textContent = todoSyncToolLabel(tool);
    select.appendChild(option);
  }
  if (value && !todoSyncToolNamed(value)) {
    const option = document.createElement('option');
    option.value = value;
    option.textContent = value;
    select.appendChild(option);
  }
  select.value = value || '';
}

function refreshTodoSyncToolControls(createTool, updateTool) {
  const create = el('todo-sync-create-tool');
  const update = el('todo-sync-update-tool');
  fillTodoSyncToolSelect(create, createTool == null ? create.value : createTool, '請選擇工具');
  fillTodoSyncToolSelect(update, updateTool == null ? update.value : updateTool, '不更新');
  const ok = el('todo-sync-tools-ok');
  ok.hidden = todoSyncTools.length === 0;
  ok.textContent = todoSyncTools.length ? '已連上，找到 ' + todoSyncTools.length + ' 個工具。' : '';
}

function todoSyncConnectionKey() {
  const token = todoSyncReplaceToken ? el('todo-sync-token').value : '';
  return [el('todo-sync-url').value.trim(), token, todoSyncEditingId == null ? '' : todoSyncEditingId].join('|');
}

async function loadTodoSyncTools() {
  const url = el('todo-sync-url').value.trim();
  if (!url) return { ok: false, error: '請先填寫 MCP 網址' };
  const payload = { url };
  if (todoSyncReplaceToken) {
    const token = el('todo-sync-token').value;
    if (token) payload.token = token;
  }
  if (todoSyncEditingId != null) payload.id = todoSyncEditingId;
  const key = todoSyncConnectionKey();
  const { res, body } = await todoSyncRead('/api/todo-connectors/tools', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  if (!res.ok || body.ok === false) return { ok: false, error: body.error || '無法讀取工具清單' };
  todoSyncTools = Array.isArray(body.tools) ? body.tools : [];
  todoSyncToolsKey = key;
  refreshTodoSyncToolControls();
  return { ok: true };
}

function enterTodoSyncMapping() {
  renderTodoSyncAll();
  if (todoSyncToolsKey === todoSyncConnectionKey()) return;
  const key = todoSyncConnectionKey();
  loadTodoSyncTools().then(result => {
    if (!result.ok) {
      todoSyncToolsKey = key;
      setTodoSyncError('todo-sync-editor-error', result.error);
      return;
    }
    renderTodoSyncAll();
  });
}

function renderTodoSyncAll() {
  renderTodoSyncMap();
  renderTodoSyncStatusControls();
  updateTodoSyncParamHint();
}

function renderTodoSyncMap() {
  const box = el('todo-sync-map');
  box.replaceChildren();
  const template = todoSyncTemplate('todo-sync-create-args');
  if (template === false) {
    const note = document.createElement('p');
    note.className = 'todo-sync-note todo-sync-map-extra';
    note.textContent = '進階裡的新增參數範本不是正確的 JSON，修正後對照表才會更新。';
    box.appendChild(note);
    return;
  }
  const { props, required } = todoSyncSchemaProps(todoSyncToolNamed(el('todo-sync-create-tool').value));
  const keys = Object.keys(props);
  for (const key of Object.keys(template)) if (!keys.includes(key)) keys.push(key);
  if (!keys.length) {
    const note = document.createElement('p');
    note.className = 'todo-sync-help todo-sync-map-extra';
    note.textContent = '選好工具後，這裡會列出工具的欄位。';
    box.appendChild(note);
    return;
  }
  for (const key of keys) {
    const prop = props[key] && typeof props[key] === 'object' ? props[key] : {};
    const label = document.createElement('div');
    label.className = 'todo-sync-map-key';
    const title = typeof prop.title === 'string' && prop.title ? prop.title : '';
    label.textContent = (title || key) + ' ';
    const small = document.createElement('small');
    small.textContent = [title ? key : '', required.includes(key) ? '必填' : ''].filter(Boolean).join('・');
    if (small.textContent) label.appendChild(small);
    const arrow = document.createElement('div');
    arrow.className = 'todo-sync-map-arrow';
    arrow.textContent = '←';
    box.append(label, arrow, todoSyncMapControl(key, template[key], prop));
  }
}

function todoSyncMapControl(key, value, prop) {
  const cell = document.createElement('div');
  const current = todoSyncClassify(value);
  const select = document.createElement('select');
  select.className = 'todo-sync-map-select';
  select.dataset.key = key;
  select.setAttribute('aria-label', key + ' 對應的待辦欄位');
  const options = TODO_SYNC_FIELD_OPTIONS.slice();
  if (current.kind === 'custom') options.push(['custom', '自訂內容（在進階修改）']);
  for (const [optionValue, text] of options) {
    const option = document.createElement('option');
    option.value = optionValue;
    option.textContent = text;
    select.appendChild(option);
  }
  select.value = current.kind;
  select.addEventListener('change', () => setTodoSyncMapping(key, select.value, prop));
  cell.appendChild(select);
  if (current.kind === 'fixed') {
    const input = document.createElement('input');
    input.type = 'text';
    input.className = 'todo-sync-map-fixed';
    input.value = current.text;
    input.setAttribute('aria-label', key + ' 的固定值');
    input.addEventListener('input', () => {
      const template = todoSyncTemplate('todo-sync-create-args');
      if (template === false) return;
      template[key] = input.value;
      writeTodoSyncTemplate(template);
    });
    cell.appendChild(input);
  }
  if (current.kind === 'param') {
    const note = document.createElement('p');
    note.className = 'todo-sync-help';
    const defined = todoSyncParamRow(current.param);
    note.textContent = defined ? '參數「' + current.param + '」設定在下方「額外參數」' : '參數「' + current.param + '」尚未定義，儲存前請先到下方「額外參數」新增';
    cell.appendChild(note);
  }
  return cell;
}

function todoSyncNewParamName(key) {
  let base = key.toLowerCase().replace(/[^a-z0-9_]/g, '_').replace(/^[^a-z]+/, '');
  if (!base) base = 'param';
  base = base.slice(0, 28);
  let name = base;
  for (let index = 2; todoSyncParamRow(name); index++) name = base + '_' + index;
  return name;
}

function todoSyncParamRow(name) {
  const list = el('todo-sync-param-rows');
  if (!list) return null;
  return [...list.querySelectorAll('.todo-sync-param-row')].find(row => row.querySelector('.todo-sync-param-name').value.trim() === name) || null;
}

function dropUnusedTodoSyncParam(name) {
  const used = el('todo-sync-create-args').value.includes('{{param.' + name + '}}') || el('todo-sync-update-args').value.includes('{{param.' + name + '}}');
  const row = todoSyncParamRow(name);
  if (!used && row) row.remove();
}

function setTodoSyncMapping(key, kind, prop) {
  const template = todoSyncTemplate('todo-sync-create-args');
  if (template === false || kind === 'custom') return;
  const previous = todoSyncClassify(template[key]);
  let name = '';
  if (kind === '') delete template[key];
  else if (kind === 'fixed') template[key] = '';
  else if (kind === 'param') {
    name = previous.kind === 'param' ? previous.param : todoSyncNewParamName(key);
    template[key] = '{{param.' + name + '}}';
  } else template[key] = '{{' + kind + '}}';
  writeTodoSyncTemplate(template);
  if (kind === 'param' && !todoSyncParamRow(name)) {
    const { required } = todoSyncSchemaProps(todoSyncToolNamed(el('todo-sync-create-tool').value));
    addTodoSyncParamRow({
      name,
      label: typeof prop.title === 'string' && prop.title ? prop.title : key,
      description: typeof prop.description === 'string' ? prop.description : '',
      required: required.includes(key),
    });
  }
  if (previous.kind === 'param' && previous.param !== name) dropUnusedTodoSyncParam(previous.param);
  renderTodoSyncAll();
}

function todoSyncStatusEnum() {
  const template = todoSyncTemplate('todo-sync-create-args');
  if (!template) return null;
  const key = Object.keys(template).find(item => todoSyncClassify(template[item]).kind === 'status');
  if (!key) return null;
  const { props } = todoSyncSchemaProps(todoSyncToolNamed(el('todo-sync-create-tool').value));
  const values = props[key] && Array.isArray(props[key].enum) ? props[key].enum.filter(item => typeof item === 'string') : [];
  return values.length ? values : null;
}

function renderTodoSyncStatusControls() {
  const values = todoSyncStatusEnum();
  for (const slot of TODO_SYNC_STATUS_SLOTS) {
    const id = 'todo-sync-status-' + slot;
    const current = el(id);
    const isSelect = current.tagName === 'SELECT';
    if (!values && !isSelect) continue;
    const value = current.value;
    let control;
    if (values) {
      control = document.createElement('select');
      const list = [['', '不同步'], ...values.map(item => [item, item])];
      if (value && !values.includes(value)) list.push([value, value]);
      for (const [optionValue, text] of list) {
        const option = document.createElement('option');
        option.value = optionValue;
        option.textContent = text;
        control.appendChild(option);
      }
      control.value = value;
    } else {
      control = document.createElement('input');
      control.type = 'text';
      control.autocomplete = 'off';
      control.value = value;
      if (slot === 'cancelled') control.placeholder = '空白表示不同步';
    }
    control.id = id;
    current.replaceWith(control);
  }
}

function todoSyncParamSignature(params) {
  return JSON.stringify(params.map(param => [param.name, !!param.required, !!param.options_source]));
}

function todoSyncInstructionDraft(typeName) {
  const params = readTodoSyncParams();
  if (!params.length) return '';
  let text;
  if (todoSyncSuggested && todoSyncSuggested.instruction && todoSyncSuggested.signature === todoSyncParamSignature(params)) {
    text = todoSyncSuggested.instruction;
  } else {
    const lines = ['建立待辦時，請依下列規則填 params：'];
    for (const param of params) {
      const name = '「' + param.label + '」（' + param.name + '）';
      if (param.options_source) lines.push(name + '只能從 mytodo_type_list 回傳的這個類型的 ' + param.name + ' 選項中挑一個，填選項的 value（不是 label）；不要用其他工具或 MCP 伺服器自己查詢選項。');
      else lines.push(name + (param.required ? '必填。' : '可以省略。'));
    }
    lines.push('使用者沒提到、也判斷不出來時，先問使用者並列出幾個選項；仍沒有答案才用預設值。');
    text = lines.join('\n');
  }
  return Array.from(text.replace(/^建立待辦時/, '建立「' + typeName + '」待辦時')).slice(0, TODO_SYNC_INSTRUCTION_MAX).join('');
}

function enterTodoSyncFinish() {
  renderTodoSyncSummary();
  renderTodoSyncWarnings();
  renderTodoSyncApplyList();
}

function todoSyncMappingText() {
  const template = todoSyncTemplate('todo-sync-create-args');
  if (!template) return '';
  const parts = [];
  for (const key of Object.keys(template)) {
    const kind = todoSyncClassify(template[key]);
    if (TODO_SYNC_FIELD_LABELS[kind.kind]) parts.push(TODO_SYNC_FIELD_LABELS[kind.kind] + ' → ' + key);
    else if (kind.kind === 'param') {
      const row = todoSyncParamRow(kind.param);
      const label = row ? row.querySelector('.todo-sync-param-label').value.trim() || kind.param : kind.param;
      parts.push('「' + label + '」每筆待辦自行填寫 → ' + key);
    } else if (kind.kind === 'fixed') parts.push('固定值 → ' + key);
  }
  return parts.join('、');
}

function renderTodoSyncSummary() {
  const root = el('todo-sync-summary');
  const params = readTodoSyncParams();
  const required = params.filter(param => param.required).length;
  const statuses = [['open', '未開始'], ['doing', '進行中'], ['done', '已完成'], ['cancelled', '已取消']]
    .map(([slot, label]) => label + ' → ' + (el('todo-sync-status-' + slot).value.trim() || '不同步')).join('・');
  const createTool = el('todo-sync-create-tool').value.trim();
  const mapping = todoSyncMappingText();
  const rows = [
    ['名稱', el('todo-sync-name').value.trim()],
    ['MCP 網址', el('todo-sync-url').value.trim()],
    ['建立待辦時', (createTool || '尚未選工具') + (mapping ? '：' + mapping : '')],
    ['更新待辦時', el('todo-sync-update-tool').value.trim() || '不更新'],
    ['外部編號路徑', el('todo-sync-id-path').value.trim() || '未填'],
    ['狀態', statuses],
    ['額外參數', params.length + ' 個，必填 ' + required + ' 個'],
  ];
  root.replaceChildren();
  for (const [label, value] of rows) {
    const row = document.createElement('div');
    row.className = 'todo-sync-summary-row';
    const term = document.createElement('span');
    term.textContent = label;
    const detail = document.createElement('span');
    detail.textContent = value;
    row.append(term, detail);
    root.appendChild(row);
  }
}

function renderTodoSyncWarnings() {
  const root = el('todo-sync-warnings');
  root.replaceChildren();
  for (const param of readTodoSyncParams()) {
    if (!param.required && param.default == null) continue;
    const note = document.createElement('p');
    note.className = 'todo-sync-note';
    const label = param.label || param.name;
    if (param.default == null) note.textContent = '「' + label + '」是必填、又沒有預設值：待辦沒填這個參數時推送會失敗。請設預設值，或在下面的說明告訴' + assistantName + '怎麼處理。';
    else note.textContent = '「' + label + '」設為每筆待辦自行填寫，沒填時會用預設值「' + param.default + '」。';
    root.appendChild(note);
  }
}

function renderTodoSyncApplyList() {
  const box = el('todo-sync-apply-list');
  box.replaceChildren();
  if (!todoSyncTypes.length) {
    const empty = document.createElement('p');
    empty.className = 'todo-sync-help';
    empty.textContent = '還沒有待辦類型，可以先儲存連接器，之後到「待辦類型」設定。';
    box.appendChild(empty);
    return;
  }
  for (const type of todoSyncTypes) {
    let state = todoSyncApplyState.get(type.id);
    if (!state) {
      state = {
        checked: todoSyncEditingId != null && type.connector_id === todoSyncEditingId,
        text: type.ai_instruction || '',
        hasExisting: !!type.ai_instruction,
        touched: false,
      };
      todoSyncApplyState.set(type.id, state);
    }
    if (!state.touched && !state.hasExisting) state.text = todoSyncInstructionDraft(type.name);
    const row = document.createElement('div');
    row.className = 'todo-sync-apply-row';
    row.dataset.checked = String(state.checked);
    const label = document.createElement('label');
    label.className = 'todo-sync-check';
    const box1 = document.createElement('input');
    box1.type = 'checkbox';
    box1.id = 'todo-sync-apply-' + type.id;
    box1.checked = state.checked;
    const other = type.connector_id != null && type.connector_id !== todoSyncEditingId;
    label.append(box1, document.createTextNode(' ' + type.name + (other ? '（目前使用其他連接器，勾選會改用這個）' : '')));
    const help = document.createElement('p');
    help.className = 'todo-sync-help';
    setNamedText(help, state.hasExisting ? '給{assistant}的說明（這個類型已有說明，可修改）' : '給{assistant}的說明（AI 擬稿，可修改）');
    const area = document.createElement('textarea');
    area.id = 'todo-sync-apply-instruction-' + type.id;
    area.rows = 4;
    area.maxLength = TODO_SYNC_INSTRUCTION_MAX;
    area.value = state.text;
    setNamedAttribute(area, 'aria-label', type.name + ' 給{assistant}的說明');
    box1.addEventListener('change', () => {
      state.checked = box1.checked;
      row.dataset.checked = String(state.checked);
    });
    area.addEventListener('input', () => {
      state.text = area.value;
      state.touched = true;
    });
    row.append(label, help, area);
    box.appendChild(row);
  }
}

async function patchTodoSyncTypes(connectorId) {
  for (const type of todoSyncTypes) {
    const state = todoSyncApplyState.get(type.id);
    if (!state) continue;
    const was = type.connector_id === connectorId;
    const patch = {};
    if (state.checked) {
      if (!was) patch.connector_id = connectorId;
      const text = state.text.trim();
      if (text !== (type.ai_instruction || '')) patch.ai_instruction = text;
    } else if (was) patch.connector_id = null;
    if (!Object.keys(patch).length) continue;
    const { res, body } = await todoSyncRead('/api/todo-types/' + type.id, {
      method: 'PATCH',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(patch),
    });
    if (!res.ok || body.ok === false) return '連接器已儲存，但類型「' + type.name + '」更新失敗：' + (body.error || '無法儲存');
    if (Object.prototype.hasOwnProperty.call(patch, 'connector_id')) type.connector_id = patch.connector_id;
    if (Object.prototype.hasOwnProperty.call(patch, 'ai_instruction')) type.ai_instruction = patch.ai_instruction;
  }
  return '';
}

function todoSyncPayload() {
  const createArgs = parseTodoSyncJson('todo-sync-create-args', 'todo-sync-create-error');
  if (!createArgs.ok) return { ok: false, step: 2 };
  const updateText = el('todo-sync-update-args').value.trim();
  const updateTool = el('todo-sync-update-tool').value.trim();
  let updateArgs = null;
  if (updateText) {
    const parsed = parseTodoSyncJson('todo-sync-update-args', 'todo-sync-update-error');
    if (!parsed.ok) return { ok: false, step: 2 };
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
  return { ok: true, payload };
}

// 儲存連接器本身；成功回傳 true，失敗時顯示錯誤並跳到對應步驟。
async function saveTodoSyncConnector(overrides) {
  for (const id of ['todo-sync-create-error', 'todo-sync-update-error', 'todo-sync-editor-error']) setTodoSyncError(id, '');
  const built = todoSyncPayload();
  if (!built.ok) {
    el('todo-sync-advanced').open = true;
    showTodoSyncStep(built.step, true);
    return false;
  }
  const payload = Object.assign(built.payload, overrides || {});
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
    let step;
    if (token && el('todo-sync-create-args').value.includes(token)) {
      setTodoSyncError('todo-sync-create-error', message);
      step = 2;
    } else if (token && el('todo-sync-update-args').value.includes(token)) {
      setTodoSyncError('todo-sync-update-error', message);
      el('todo-sync-advanced').open = true;
      step = 2;
    } else {
      setTodoSyncError('todo-sync-editor-error', message);
      step = todoSyncStepForSaveError(message);
    }
    showTodoSyncStep(step, true);
    return false;
  }
  if (creating) todoSyncEditingId = body.id;
  todoSyncReplaceToken = false;
  for (const row of el('todo-sync-param-rows').querySelectorAll('.todo-sync-param-row')) {
    const state = row.todoSyncParam;
    state.savedName = row.querySelector('.todo-sync-param-name').value.trim();
    state.savedSource = state.source ? JSON.stringify(state.source) : null;
    renderTodoSyncParamOptions(row);
  }
  return true;
}

async function saveTodoSyncEditor() {
  if (!await saveTodoSyncConnector()) return;
  const failure = await patchTodoSyncTypes(todoSyncEditingId);
  todoSyncDirty = false;
  await refreshTodoSync();
  if (failure) {
    todoSyncDirty = true;
    setTodoSyncError('todo-sync-editor-error', failure);
    return;
  }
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
      body: 'AI 會覆蓋新增工具、參數範本、更新工具、外部編號路徑、狀態對應與額外參數。',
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
  el('todo-sync-create-args').value = body.create_args ? JSON.stringify(body.create_args, null, 2) : '';
  el('todo-sync-update-args').value = body.update_args ? JSON.stringify(body.update_args, null, 2) : '';
  el('todo-sync-id-path').value = body.id_path || '';
  refreshTodoSyncToolControls(body.create_tool || '', body.update_tool || '');
  const status = body.status_map || {};
  for (const slot of TODO_SYNC_STATUS_SLOTS) el('todo-sync-status-' + slot).value = todoSyncStatusValue(status[slot]);
  const params = Array.isArray(body.params) ? body.params : [];
  renderTodoSyncParamRows(params, false);
  for (const row of el('todo-sync-param-rows').querySelectorAll('.todo-sync-param-row')) {
    const state = row.todoSyncParam;
    if (state.source && !state.options.length && !state.note) fetchTodoSyncPreviewOptions(row);
  }
  todoSyncSuggested = { instruction: typeof body.instruction === 'string' ? body.instruction : '', signature: todoSyncParamSignature(readTodoSyncParams()) };
  showTodoSyncNeeds('todo-sync-create-needs', []);
  showTodoSyncNeeds('todo-sync-update-needs', []);
  const notes = el('todo-sync-suggest-notes');
  notes.textContent = typeof body.notes === 'string' ? body.notes : '';
  notes.hidden = notes.textContent === '';
  const hint = el('todo-sync-suggest-hint');
  hint.textContent = '儲存前請先用「試推一筆」確認外部編號路徑';
  hint.hidden = false;
  todoSyncDirty = true;
}

function setSuggestBusy(button, busy) {
  button.disabled = busy;
  if (busy) setButtonLabel(button, 'AI 分析中…');
  else if (button.id === 'todo-sync-next') refreshTodoSyncFooter();
  else setButtonLabel(button, '讓 AI 重新設定');
}

// 讀工具清單後請 AI 建議設定；建議失敗時不動欄位、帶著錯誤進入對應欄位步驟。
async function connectAndSuggestTodoSync(button) {
  if (!validateTodoSyncConnection()) return;
  setTodoSyncError('todo-sync-editor-error', '');
  if (todoSyncSuggestFilled()) {
    const overwrite = await confirmTodoSyncOverwrite();
    if (!overwrite) return;
  }
  setSuggestBusy(button, true);
  try {
    const tools = await loadTodoSyncTools();
    if (!tools.ok) {
      setTodoSyncError('todo-sync-editor-error', tools.error);
      return;
    }
    todoSyncSetupDone = true;
    const payload = { url: el('todo-sync-url').value.trim() };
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
      showTodoSyncStep(2, true);
      setTodoSyncError('todo-sync-editor-error', body.error || '無法分析連接器');
      return;
    }
    applyTodoSyncSuggestion(body);
    showTodoSyncStep(2, true);
  } finally {
    setSuggestBusy(button, false);
  }
}

// 試推與預覽前一律先存目前內容；新連接器以「未啟用」建立，既有連接器不送 enabled（維持原本的啟用狀態）。
async function ensureTodoSyncSaved() {
  return saveTodoSyncConnector(todoSyncEditingId == null ? { enabled: false } : { enabled: undefined });
}

async function previewTodoSync() {
  if (!await ensureTodoSyncSaved()) return;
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

// 試推確認框裡每個參數一欄：預填目前的預設值，已知選項時用下拉。
function buildTodoSyncPushParams() {
  const form = document.createElement('div');
  form.className = 'todo-sync-push-params';
  for (const row of el('todo-sync-param-rows').querySelectorAll('.todo-sync-param-row')) {
    const name = row.querySelector('.todo-sync-param-name').value.trim();
    if (!name) continue;
    const label = row.querySelector('.todo-sync-param-label').value.trim() || name;
    const current = row.querySelector('.todo-sync-param-default').value.trim();
    const options = row.todoSyncParam.options;
    const field = document.createElement('label');
    field.className = 'todo-sync-push-param';
    field.append(label + (row.querySelector('.todo-sync-param-required').checked ? '（必填）' : ''));
    let control;
    if (options.length) {
      control = document.createElement('select');
      const list = [['', '不指定'], ...options.map(option => [option.value, option.label])];
      if (current && !options.some(option => option.value === current)) list.push([current, current]);
      for (const [value, text] of list) {
        const option = document.createElement('option');
        option.value = value;
        option.textContent = text;
        control.appendChild(option);
      }
    } else {
      control = document.createElement('input');
      control.type = 'text';
      control.autocomplete = 'off';
    }
    control.className = 'todo-sync-push-param-value';
    control.dataset.param = name;
    control.value = current;
    field.appendChild(control);
    form.appendChild(field);
  }
  return form.children.length ? form : null;
}

function readTodoSyncPushParams(form) {
  const params = {};
  if (!form) return params;
  for (const control of form.querySelectorAll('.todo-sync-push-param-value')) {
    const value = control.value.trim();
    if (value) params[control.dataset.param] = value;
  }
  return params;
}

function confirmTodoSyncPush() {
  if (typeof openConfirmDialog !== 'function') return;
  const content = buildTodoSyncPushParams();
  openConfirmDialog({
    title: '試推一筆',
    body: todoSyncEditingId == null ? '這會先儲存這個連接器（先不啟用），再在外部服務真的建立一筆待辦。' : '這會先儲存目前的設定，再在外部服務真的建立一筆待辦。',
    content,
    confirmLabel: '建立',
    onConfirm: () => { runTodoSyncPush(readTodoSyncPushParams(content)); },
  });
}

async function runTodoSyncPush(params) {
  if (!await ensureTodoSyncSaved()) return;
  const result = el('todo-sync-push-result');
  const { res, body } = await todoSyncRead('/api/todo-connectors/' + todoSyncEditingId + '/test-push', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ params: params || {} }),
  });
  result.hidden = false;
  if (body.external_id) result.textContent = '已建立，外部編號 ' + body.external_id;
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
if (el('todo-sync-suggest')) el('todo-sync-suggest').addEventListener('click', () => { connectAndSuggestTodoSync(el('todo-sync-suggest')); });
if (el('todo-sync-preview')) el('todo-sync-preview').addEventListener('click', () => { previewTodoSync(); });
if (el('todo-sync-push')) el('todo-sync-push').addEventListener('click', confirmTodoSyncPush);
if (el('todo-sync-save')) el('todo-sync-save').addEventListener('click', () => { saveTodoSyncEditor(); });
if (el('todo-sync-param-add')) el('todo-sync-param-add').addEventListener('click', () => { addTodoSyncParamRow({}); updateTodoSyncParamHint(); });
if (el('todo-sync-create-tool')) el('todo-sync-create-tool').addEventListener('change', renderTodoSyncAll);
if (el('todo-sync-create-args')) el('todo-sync-create-args').addEventListener('input', renderTodoSyncAll);
if (el('todo-sync-param-rows')) el('todo-sync-param-rows').addEventListener('input', updateTodoSyncParamHint);

function renderTodoSyncParamRows(params, saved) {
  const list = el('todo-sync-param-rows');
  if (!list) return;
  list.replaceChildren();
  for (const param of params) addTodoSyncParamRow(Object.assign({}, param || {}, { saved: !!saved }));
  updateTodoSyncParamHint();
}

function addTodoSyncParamRow(param) {
  const list = el('todo-sync-param-rows');
  if (!list) return null;
  const row = document.createElement('div');
  row.className = 'todo-sync-param-row';
  row.todoSyncParam = {
    source: param.options_source && typeof param.options_source === 'object' ? param.options_source : null,
    options: Array.isArray(param.options) ? param.options : [],
    error: param.options_error || null,
    note: param.options_note || null,
    savedName: param.saved ? param.name || '' : '',
    savedSource: param.saved && param.options_source && typeof param.options_source === 'object' ? JSON.stringify(param.options_source) : null,
    fetching: false,
  };
  const grid = document.createElement('div');
  grid.className = 'todo-sync-param-grid';
  const defaultLabel = document.createElement('label');
  defaultLabel.className = 'todo-sync-param-field';
  defaultLabel.append('預設值', Object.assign(document.createElement('span'), { className: 'todo-sync-param-default-slot' }));
  grid.append(
    todoSyncParamField('名稱', 'todo-sync-param-name', param.name || ''),
    todoSyncParamField('顯示名稱', 'todo-sync-param-label', param.label || ''),
    todoSyncParamField('說明', 'todo-sync-param-description', param.description || ''),
    defaultLabel
  );
  const required = document.createElement('label');
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.className = 'todo-sync-param-required';
  box.checked = !!param.required;
  required.append(box, document.createTextNode(' 必填'));
  const remove = document.createElement('button');
  remove.type = 'button';
  decorateButton(remove, { icon: 'trash', label: '移除參數', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  remove.addEventListener('click', () => {
    row.remove();
    updateTodoSyncParamHint();
  });
  const actions = document.createElement('div');
  actions.className = 'todo-sync-param-actions';
  actions.append(required, remove);
  const options = document.createElement('p');
  options.className = 'todo-sync-param-options';
  row.append(grid, actions, options);
  list.appendChild(row);
  renderTodoSyncParamDefault(row, param.default == null ? '' : String(param.default));
  renderTodoSyncParamOptions(row);
  return row;
}

function renderTodoSyncParamDefault(row, current) {
  const slot = row.querySelector('.todo-sync-param-default-slot');
  const options = row.todoSyncParam.options;
  let control;
  if (options.length) {
    control = document.createElement('select');
    const list = [['', '不設預設值'], ...options.map(option => [option.value, option.label])];
    if (current && !options.some(option => option.value === current)) list.push([current, current]);
    for (const [value, text] of list) {
      const option = document.createElement('option');
      option.value = value;
      option.textContent = text;
      control.appendChild(option);
    }
    control.value = current;
  } else {
    control = document.createElement('input');
    control.type = 'text';
    control.autocomplete = 'off';
    control.value = current;
  }
  control.className = 'todo-sync-param-default';
  slot.replaceChildren(control);
}

function renderTodoSyncParamOptions(row) {
  const state = row.todoSyncParam;
  const box = row.querySelector('.todo-sync-param-options');
  box.replaceChildren();
  box.hidden = !state.source;
  if (!state.source) return;
  const add = text => {
    const span = document.createElement('span');
    span.textContent = text;
    box.appendChild(span);
  };
  const args = state.source.args && Object.keys(state.source.args).length ? ' ' + JSON.stringify(state.source.args) : '';
  add('選項來源：' + state.source.tool + args);
  const saved = todoSyncParamSaved(row);
  if (state.fetching) add('抓取中…');
  else if (state.options.length) {
    const labels = state.options.slice(0, 3).map(option => option.label).join('、');
    add('已抓到 ' + state.options.length + ' 個（' + labels + (state.options.length > 3 ? '…' : '') + '）');
  } else if (!state.error && !state.note) add('尚未抓到選項');
  if (state.note && !state.fetching && !state.options.length) add('AI 沒有試抓選項：' + state.note);
  if (state.error && !state.fetching) {
    add('抓取失敗：' + state.error);
    appendTodoSyncListPaths(row, box);
  }
  const load = document.createElement('button');
  load.type = 'button';
  load.disabled = state.fetching;
  if (saved) {
    load.className = 'todo-sync-param-refresh';
    decorateButton(load, { icon: 'refresh', label: '重新抓取' });
    load.addEventListener('click', () => { refreshTodoSyncParamOptions(row); });
  } else {
    load.className = 'secondary small todo-sync-param-fetch';
    load.textContent = '抓取選項';
    load.addEventListener('click', () => { fetchTodoSyncPreviewOptions(row); });
  }
  box.appendChild(load);
  const clear = document.createElement('button');
  clear.type = 'button';
  clear.className = 'secondary small tone-danger todo-sync-param-clear-source';
  clear.textContent = '移除選項來源';
  clear.addEventListener('click', () => {
    state.source = null;
    state.options = [];
    state.error = null;
    state.note = null;
    renderTodoSyncParamDefault(row, row.querySelector('.todo-sync-param-default').value);
    renderTodoSyncParamOptions(row);
    todoSyncDirty = true;
  });
  box.appendChild(clear);
}

// 抓取失敗的訊息列出回傳裡實際有清單的路徑時，每個路徑做成按鈕：點下就把清單路徑改成它並重新抓取。
function appendTodoSyncListPaths(row, box) {
  const state = row.todoSyncParam;
  const found = /回傳裡的清單在：(.+)$/.exec(state.error || '');
  if (!found || !state.source) return;
  const label = document.createElement('span');
  label.textContent = '改用清單路徑：';
  box.appendChild(label);
  for (const path of found[1].split('、')) {
    const choose = document.createElement('button');
    choose.type = 'button';
    choose.className = 'secondary small todo-sync-param-list-path';
    choose.textContent = path;
    choose.disabled = state.fetching;
    choose.addEventListener('click', () => {
      state.source = Object.assign({}, state.source, { list_path: path });
      state.error = null;
      state.note = null;
      todoSyncDirty = true;
      fetchTodoSyncPreviewOptions(row);
    });
    box.appendChild(choose);
  }
}

// 參數的選項來源尚未存檔，或與已存的不同：用對話框目前的網址與憑證抓，不存任何東西。
function todoSyncParamSaved(row) {
  const state = row.todoSyncParam;
  return todoSyncEditingId != null && state.savedName !== '' && !!state.source && state.savedSource === JSON.stringify(state.source);
}

async function fetchTodoSyncPreviewOptions(row) {
  const state = row.todoSyncParam;
  const source = state.source;
  if (!source || state.fetching) return;
  const current = row.querySelector('.todo-sync-param-default').value;
  const payload = { url: el('todo-sync-url').value.trim(), options_source: source };
  if (todoSyncReplaceToken) {
    const token = el('todo-sync-token').value;
    if (token) payload.token = token;
  }
  if (todoSyncEditingId != null) payload.id = todoSyncEditingId;
  state.fetching = true;
  state.note = null;
  renderTodoSyncParamOptions(row);
  let result;
  try {
    result = await todoSyncRead('/api/todo-connectors/options-preview', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(payload),
    });
  } finally {
    state.fetching = false;
  }
  if (state.source !== source || !row.isConnected) return;
  const { res, body } = result;
  if (!res.ok || body.ok === false) {
    state.error = body.error || '無法抓取選項';
  } else {
    state.options = Array.isArray(body.options) ? body.options : [];
    state.error = body.options_error || null;
  }
  renderTodoSyncParamDefault(row, current);
  renderTodoSyncParamOptions(row);
}

async function refreshTodoSyncParamOptions(row) {
  const state = row.todoSyncParam;
  const current = row.querySelector('.todo-sync-param-default').value;
  const { res, body } = await todoSyncRead('/api/todo-connectors/' + todoSyncEditingId + '/params/' + encodeURIComponent(state.savedName) + '/refresh-options', { method: 'POST' });
  if (!res.ok || body.ok === false) {
    state.error = body.error || '無法重新抓取選項';
  } else {
    state.options = Array.isArray(body.options) ? body.options : [];
    state.error = body.options_error || null;
  }
  renderTodoSyncParamDefault(row, current);
  renderTodoSyncParamOptions(row);
}

function todoSyncParamField(labelText, className, value) {
  const label = document.createElement('label');
  label.className = 'todo-sync-param-field';
  label.append(labelText);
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
  return [...list.querySelectorAll('.todo-sync-param-row')].map(row => {
    const param = {
      name: row.querySelector('.todo-sync-param-name').value.trim(),
      label: row.querySelector('.todo-sync-param-label').value.trim(),
      description: row.querySelector('.todo-sync-param-description').value,
      required: row.querySelector('.todo-sync-param-required').checked,
      default: row.querySelector('.todo-sync-param-default').value.trim() || null,
    };
    if (row.todoSyncParam.source) param.options_source = row.todoSyncParam.source;
    return param;
  }).filter(param => param.name !== '' || param.label !== '');
}

function updateTodoSyncParamHint() {
  const hint = el('todo-sync-param-hint');
  if (!hint) return;
  const missing = readTodoSyncParams().filter(param => param.required && param.default == null).length;
  hint.hidden = !missing;
  hint.textContent = missing ? '有 ' + missing + ' 個必填參數沒有預設值，請填預設值或在類型說明中告訴' + assistantName + '怎麼處理' : '';
}
if (el('todo-sync-token-replace')) {
  el('todo-sync-token-replace').addEventListener('click', () => {
    todoSyncReplaceToken = true;
    el('todo-sync-token').hidden = false;
    el('todo-sync-token').focus();
  });
}
