let planningToday = null;
let planningSelectedDate = null;
let planningMonth = null;
let planningTodos = [];
let planningCalendarItems = [];
let overviewCalendarItems = [];
let overviewCompletedTodos = [];
let planningTimezone = TAIWAN_TIMEZONE;
let planningSkipped = 0;

// title 去掉空白後仍是空的，顯示改用 content。
function todoDisplayTitle(todo) {
  const title = String((todo && todo.title) || '').trim();
  if (title) return title;
  return String((todo && todo.content) || '');
}

// start_date 為 YYYY-MM-DD。有 start_time 時插在日期與「開始」之間。
function todoStartLabel(todo) {
  const date = todo && todo.start_date;
  if (!date) return '';
  const parts = String(date).split('-');
  if (parts.length !== 3) return '';
  const month = parseInt(parts[1], 10);
  const day = parseInt(parts[2], 10);
  if (!month || !day) return '';
  const time = todo.start_time ? ' ' + todo.start_time : '';
  return month + '/' + day + time + ' 開始';
}

// 第一個非空白行是 title，其後各行 trim 後是 content。
function splitTodoDraft(text) {
  const lines = String(text || '').replace(/\r\n/g, '\n').split('\n');
  let title = '';
  let index = 0;
  for (; index < lines.length; index++) {
    if (lines[index].trim()) {
      title = lines[index].trim();
      index += 1;
      break;
    }
  }
  return { title, content: lines.slice(index).join('\n').trim() };
}

function appendTodoRowDetails(main, todo) {
  const title = document.createElement('button');
  title.type = 'button';
  title.className = 'todo-content';
  title.textContent = todoDisplayTitle(todo);
  title.addEventListener('click', (event) => {
    event.preventDefault();
    event.stopPropagation();
    if (typeof openTodoEditor === 'function') openTodoEditor(todo.id, title);
  });
  main.appendChild(title);
  if (todo.id != null) {
    const idLabel = document.createElement('span');
    idLabel.className = 'todo-id-label';
    idLabel.textContent = '#' + todo.id;
    main.appendChild(idLabel);
  }
  const typeName = todo.type && String(todo.type.name || '').trim();
  if (typeName) {
    const label = document.createElement('span');
    label.className = 'todo-type-label';
    label.textContent = typeName;
    main.appendChild(label);
  }
  const start = todoStartLabel(todo);
  if (start) {
    const label = document.createElement('span');
    label.className = 'todo-start-label';
    label.textContent = start;
    main.appendChild(label);
  }
  if (String(todo.content || '').trim()) {
    const mark = document.createElement('span');
    mark.className = 'todo-body-indicator';
    mark.textContent = '內文';
    main.appendChild(mark);
  }
}

async function patchTodoStatus(id, status) {
  const res = await fetch('/api/todos/' + encodeURIComponent(id), {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status }),
  });
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) throw new Error(body.error || '更新失敗');
}

// 待辦列裡可取得焦點的控制項，重繪前後以 class 對應。
const TODO_ROW_CONTROLS = ['todo-checkbox', 'status-cycle-btn', 'todo-content', 'todo-cancel-btn'];

// 在清掉 listIds 這些清單的列之前呼叫，重繪完呼叫回傳的函式。焦點原本在其中的待辦列時，回到同一筆待辦的同一個
// 控制項（可能在另一個清單）；找不到或無法取得焦點時移到原清單，原清單被隱藏時依 listIds 的順序找下一個。
// 清單容器必須有 tabindex，被清掉的列必須離開 DOM。
function keepTodoRowFocus(listIds) {
  const active = document.activeElement;
  const row = active && active.closest('.todo-row[data-id]');
  const lists = listIds.map(el);
  const home = row && lists.find(list => list.contains(row));
  const control = home && TODO_ROW_CONTROLS.find(name => active.classList.contains(name));
  if (!control) return () => {};
  const selector = '.todo-row[data-id="' + row.dataset.id + '"] .' + control;
  return () => {
    const rebuilt = lists.map(list => list.querySelector(selector)).filter(Boolean);
    for (const target of [...rebuilt, home, ...lists]) {
      target.focus({ preventScroll: true });
      if (document.activeElement === target) return;
    }
  };
}

function showPlanningError(node, message) {
  if (!node) return;
  node.hidden = false;
  node.textContent = message || '操作失敗';
}
function clearPlanningError(node) {
  if (!node) return;
  node.hidden = true;
  node.textContent = '';
}

if (el('overview-back-today')) {
  el('overview-back-today').addEventListener('click', () => {
    selectOverviewDate(planningToday);
  });
}
el('calendar-prev').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), -1);
  await refreshCalendarTool();
});
el('calendar-next').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), 1);
  await refreshCalendarTool();
});
el('calendar-today').addEventListener('click', async () => {
  const base = parseYmd(planningToday) || new Date();
  planningMonth = new Date(base.getFullYear(), base.getMonth(), 1);
  planningSelectedDate = planningToday;
  await refreshCalendarTool();
});

// ---- 快速新增 (Quick Add) ----
let qaChosenDate = undefined;
let qaSubmitting = false;

function getTomorrowDateString() {
  const base = parseYmd(planningToday) || new Date();
  const d = new Date(base.getFullYear(), base.getMonth(), base.getDate() + 1);
  return ymd(d);
}

function updateQuickAddDates() {
  const container = el('qa-dates');
  if (!container) return;
  container.innerHTML = '';

  const todayStr = planningToday || ymd(new Date());
  const tomorrowStr = getTomorrowDateString();
  const selectedStr = planningSelectedDate;

  const opts = [
    [todayStr, '今天'],
    [tomorrowStr, '明天'],
  ];

  if (selectedStr && selectedStr !== todayStr && selectedStr !== tomorrowStr) {
    const parts = selectedStr.split('-');
    const label = (parts.length === 3 ? parseInt(parts[1], 10) + '/' + parseInt(parts[2], 10) : selectedStr);
    opts.push([selectedStr, label]);
  }
  opts.push(['', '沒有日期']);

  if (qaChosenDate === undefined) {
    if (selectedStr) {
      qaChosenDate = selectedStr;
    } else {
      qaChosenDate = todayStr;
    }
  }

  const hasChoice = opts.some(([val]) => val === qaChosenDate);
  if (!hasChoice) {
    qaChosenDate = selectedStr || todayStr;
  }

  for (const [val, label] of opts) {
    const btn = document.createElement('button');
    btn.type = 'button';
    const checked = qaChosenDate === val;
    btn.className = 'qa-date-btn' + (checked ? ' selected' : '');
    btn.dataset.date = val;
    btn.setAttribute('role', 'radio');
    btn.setAttribute('aria-checked', checked ? 'true' : 'false');
    btn.textContent = label;
    btn.addEventListener('click', () => {
      qaChosenDate = val;
      updateQuickAddDates();
    });
    container.appendChild(btn);
  }
}

function openQuickAdd() {
  const card = el('quick-add-card');
  const btn = el('quick-add-btn');
  const textarea = el('qa-content');
  if (!card || !btn) return;
  card.hidden = false;
  btn.setAttribute('aria-expanded', 'true');
  updateQuickAddDates();
  if (textarea) {
    textarea.focus();
    updateQaSubmitState();
  }
  const smooth = window.matchMedia('(prefers-reduced-motion: no-preference)').matches;
  card.scrollIntoView({ block: 'nearest', behavior: smooth ? 'smooth' : 'auto' });
}

function closeQuickAdd() {
  const card = el('quick-add-card');
  const btn = el('quick-add-btn');
  if (!card || !btn) return;
  card.hidden = true;
  btn.setAttribute('aria-expanded', 'false');
  btn.focus();
}

function toggleQuickAdd() {
  const card = el('quick-add-card');
  if (!card) return;
  if (card.hidden) openQuickAdd();
  else closeQuickAdd();
}

function updateQaSubmitState() {
  const textarea = el('qa-content');
  const submit = el('qa-submit');
  if (textarea && submit) {
    submit.disabled = qaSubmitting || !textarea.value.trim();
  }
}

async function submitQuickAdd() {
  const textarea = el('qa-content');
  const errEl = el('qa-error');
  if (!textarea || qaSubmitting) return;
  const draft = splitTodoDraft(textarea.value);
  if (!draft.title) return;

  const due_at = qaChosenDate || undefined;
  const payload = { title: draft.title, content: draft.content };
  if (due_at) payload.due_at = due_at;

  qaSubmitting = true;
  updateQaSubmitState();
  try {
    const res = await fetch('/api/todos', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok || !body.ok) {
      if (errEl) {
        errEl.textContent = body.error || '新增待辦失敗';
        errEl.hidden = false;
      }
      return;
    }

    textarea.value = '';
    qaChosenDate = undefined;
    if (errEl) errEl.hidden = true;
    closeQuickAdd();

    if (activeTool === 'overview') {
      await refreshOverviewPlanning();
    } else if (activeTool === 'calendar') {
      await refreshCalendarTool();
    }

    const newId = body.id;
    showTodoToast(`已新增「${draft.title}」`, async () => {
      if (newId) {
        await patchTodoStatus(newId, 'cancelled');
        if (activeTool === 'overview') await refreshOverviewPlanning();
        else if (activeTool === 'calendar') await refreshCalendarTool();
      }
    });
  } catch (err) {
    if (errEl) {
      errEl.textContent = err.message || '新增待辦失敗';
      errEl.hidden = false;
    }
  } finally {
    qaSubmitting = false;
    updateQaSubmitState();
  }
}

// ---- 底部提示 (Toast) 與復原 (Undo) ----
let toastTimer = null;
let toastUndoAction = null;
let toastSequence = 0;
let toastHasFocus = false;

function startToastTimer(seq) {
  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  if (toastHasFocus) return;
  toastTimer = setTimeout(() => {
    hideTodoToast(seq);
  }, 6000);
}

function showTodoToast(text, onUndo) {
  const toast = el('todo-toast');
  const toastText = el('todo-toast-text');
  const undoBtn = el('todo-toast-undo');
  if (!toast || !toastText) return;
  const sequence = ++toastSequence;

  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  toast.classList.remove('is-error');
  toastText.textContent = text;
  toastUndoAction = onUndo;

  if (undoBtn) {
    undoBtn.hidden = !onUndo;
    undoBtn.disabled = false;
  }
  toast.hidden = false;

  startToastTimer(sequence);
}

function hideTodoToast(sequence = toastSequence) {
  if (sequence !== toastSequence) return;
  const toast = el('todo-toast');
  if (toast) toast.hidden = true;
  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  toastUndoAction = null;
}

const toastRoot = el('todo-toast');
if (toastRoot) {
  toastRoot.addEventListener('focusin', () => {
    toastHasFocus = true;
    if (toastTimer) {
      clearTimeout(toastTimer);
      toastTimer = null;
    }
  });
  toastRoot.addEventListener('focusout', (e) => {
    if (toastRoot.contains(e.relatedTarget)) return;
    toastHasFocus = false;
    startToastTimer(toastSequence);
  });
}

if (el('todo-toast-undo')) {
  el('todo-toast-undo').addEventListener('click', async () => {
    if (typeof toastUndoAction === 'function') {
      const action = toastUndoAction;
      const sequence = toastSequence;
      toastUndoAction = null;
      if (toastTimer) {
        clearTimeout(toastTimer);
        toastTimer = null;
      }
      el('todo-toast-undo').disabled = true;
      try {
        await action();
        hideTodoToast(sequence);
      } catch (err) {
        if (sequence !== toastSequence) return;
        const toast = el('todo-toast');
        const toastText = el('todo-toast-text');
        const undoBtn = el('todo-toast-undo');
        if (toast) toast.classList.add('is-error');
        if (toastText) toastText.textContent = err.message || '復原失敗';
        if (undoBtn) undoBtn.hidden = true;
        startToastTimer(sequence);
      }
    }
  });
}

if (el('quick-add-btn')) {
  el('quick-add-btn').addEventListener('click', toggleQuickAdd);
}
if (el('qa-cancel')) {
  el('qa-cancel').addEventListener('click', closeQuickAdd);
}
if (el('qa-submit')) {
  el('qa-submit').addEventListener('click', submitQuickAdd);
}
if (el('qa-content')) {
  el('qa-content').addEventListener('input', updateQaSubmitState);
  el('qa-content').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      if (!el('qa-submit').disabled) {
        submitQuickAdd();
      }
    } else if (e.key === 'Escape') {
      closeQuickAdd();
    }
  });
}

// 編輯對話框。欄位只填 GET /api/todos/{id} 取回的資料；PATCH 只帶和它不同的欄位，清空的文字、類型或日期送 null。
let todoEditorTodo = null;
// 正在讀取、還沒打開的那一次開啟 { id, tool }；null 為沒有。較新的開啟會取代它。
let todoEditorLoading = null;
let todoEditorTypes = [];
let todoEditorConnectors = [];
let todoEditorDefaultConnector = null;
let todoEditorReturn = null;
let todoEditorSeq = 0;

function todoEditorWhen(date, time) {
  const day = String(date || '').trim();
  const clock = String(time || '').trim();
  if (!day && clock) return { error: true, value: null };
  if (!day) return { error: false, value: null };
  return { error: false, value: clock ? day + ' ' + clock : day };
}

function storedTodoWhen(todo, kind) {
  const at = todo && todo[kind + '_at'];
  if (at) return String(at);
  const date = todo && todo[kind + '_date'];
  if (!date) return null;
  const time = todo[kind + '_time'];
  return time ? date + ' ' + time : String(date);
}

function todoSourceLabel(todo) {
  const kind = String((todo && todo.source_type) || '');
  if (kind === 'manual') return '控制台';
  if (kind === 'chat') return 'Telegram 聊天';
  if (kind === 'inbox_candidate') return '收件匣候選';
  if (kind === 'inbox_advice') {
    const id = todo.source && todo.source.advice_id;
    if (id == null || id === '') return '';
    return '收件匣建議 #' + id;
  }
  return '';
}

function editorDirtyPatch(todo) {
  const title = el('todo-editor-title-input').value.trim();
  const content = el('todo-editor-content').value.trim();
  const typeId = el('todo-editor-type').value;
  const start = todoEditorWhen(el('todo-editor-start-date').value, el('todo-editor-start-time').value);
  const due = todoEditorWhen(el('todo-editor-due-date').value, el('todo-editor-due-time').value);
  const patch = {};
  if (title !== String((todo && todo.title) || '').trim()) patch.title = title;
  const origContent = String((todo && todo.content) || '').trim();
  if (content !== origContent) patch.content = content === '' ? null : content;
  const origType = todo && todo.type && todo.type.id != null ? String(todo.type.id) : '';
  if (typeId !== origType) patch.type_id = typeId === '' ? null : Number(typeId);
  if (!start.error && start.value !== storedTodoWhen(todo, 'start')) patch.start_at = start.value;
  if (!due.error && due.value !== storedTodoWhen(todo, 'due')) patch.due_at = due.value;
  const params = readTodoEditorParams();
  if (params && todoEditorParamsChanged(todo, params)) patch.params = params;
  return { title, start, due, patch };
}

function readTodoEditorParams() {
  const box = el('todo-editor-params');
  if (!box || box.hidden) return null;
  const params = {};
  for (const input of box.querySelectorAll('input[data-param]')) {
    params[input.dataset.param] = input.value;
  }
  return params;
}

function todoEditorParamsChanged(todo, params) {
  const stored = todo && todo.params && typeof todo.params === 'object' ? todo.params : {};
  const keys = new Set([...Object.keys(stored), ...Object.keys(params)]);
  for (const key of keys) {
    if (String(stored[key] == null ? '' : stored[key]) !== String(params[key] == null ? '' : params[key])) return true;
  }
  return false;
}

function hideTodoEditorErrors() {
  for (const id of ['todo-editor-title-error', 'todo-editor-start-error', 'todo-editor-due-error', 'todo-editor-error']) {
    const node = el(id);
    if (!node) continue;
    node.hidden = true;
    node.textContent = '';
  }
}

function focusTodoTitle(id, fallback) {
  const btn = fallback && fallback.isConnected
    ? fallback
    : document.querySelector('.todo-row[data-id="' + id + '"] .todo-content');
  if (btn) btn.focus();
}

function hideTodoEditor() {
  const overlay = el('todo-editor-overlay');
  if (overlay) overlay.hidden = true;
  todoEditorSeq += 1;
}

function closeTodoEditor() {
  const id = todoEditorTodo && todoEditorTodo.id;
  const btn = todoEditorReturn;
  hideTodoEditor();
  todoEditorTodo = null;
  todoEditorReturn = null;
  focusTodoTitle(id, btn);
}

function requestCloseTodoEditor() {
  if (!todoEditorTodo) return;
  const draft = editorDirtyPatch(todoEditorTodo);
  const dirty = draft.start.error || draft.due.error || Object.keys(draft.patch).length > 0;
  if (!dirty) {
    closeTodoEditor();
    return;
  }
  const btn = todoEditorReturn;
  const id = todoEditorTodo.id;
  openConfirmDialog({
    title: '放棄修改？',
    body: '關閉後這次的修改不會儲存。',
    confirmLabel: '放棄',
    cancelLabel: '繼續編輯',
    onConfirm: () => {
      hideTodoEditor();
      todoEditorTodo = null;
      todoEditorReturn = null;
      setTimeout(() => focusTodoTitle(id, btn), 0);
    },
  });
}

async function fillTodoEditorTypes(seq, selected) {
  const select = el('todo-editor-type');
  const link = el('todo-editor-type-link');
  if (!select) return;
  let types = [];
  try {
    const res = await fetch('/api/todo-types');
    const body = await res.json().catch(() => ({}));
    if (Array.isArray(body.types)) types = body.types;
  } catch (_) {}
  if (seq !== todoEditorSeq) return;
  const chosen = select.value;
  select.replaceChildren();
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '無類型';
  select.appendChild(none);
  for (const type of types) {
    if (!type || type.id == null) continue;
    const option = document.createElement('option');
    option.value = String(type.id);
    option.textContent = String(type.name || '');
    select.appendChild(option);
  }
  const preferred = chosen || selected || '';
  select.value = [...select.options].some(option => option.value === preferred) ? preferred : '';
  if (link) link.hidden = types.length > 0;
  if (!select.dataset.paramsBound) {
    select.dataset.paramsBound = '1';
    select.addEventListener('change', () => renderTodoEditorParams(select.value, currentTodoEditorParamValues()));
  }
  renderTodoEditorParams(select.value, currentTodoEditorParamValues());
}

function currentTodoEditorParamValues() {
  const typed = readTodoEditorParams();
  if (typed) return typed;
  const stored = todoEditorTodo && todoEditorTodo.params;
  return stored && typeof stored === 'object' ? stored : {};
}

async function loadTodoEditorCatalog() {
  try {
    const [typesRes, connectorsRes, settingsRes] = await Promise.all([
      fetch('/api/todo-types'),
      fetch('/api/todo-connectors'),
      fetch('/api/todo-sync/settings'),
    ]);
    const typesBody = await typesRes.json().catch(() => ({}));
    const connectorsBody = await connectorsRes.json().catch(() => ({}));
    const settingsBody = await settingsRes.json().catch(() => ({}));
    todoEditorTypes = Array.isArray(typesBody.types) ? typesBody.types : [];
    todoEditorConnectors = Array.isArray(connectorsBody.connectors) ? connectorsBody.connectors : [];
    todoEditorDefaultConnector = settingsBody.default_connector_id == null ? null : settingsBody.default_connector_id;
  } catch (_) {
    todoEditorTypes = [];
    todoEditorConnectors = [];
    todoEditorDefaultConnector = null;
  }
}

function connectorForTodoType(typeId) {
  const type = todoEditorTypes.find(item => String(item.id) === String(typeId));
  const connectorId = type ? type.connector_id : todoEditorDefaultConnector;
  if (connectorId == null || connectorId === '') return null;
  return todoEditorConnectors.find(item => String(item.id) === String(connectorId)) || null;
}

function renderTodoEditorParams(typeId, values) {
  const box = el('todo-editor-params');
  if (!box) return;
  const connector = connectorForTodoType(typeId);
  const defs = connector && Array.isArray(connector.params) ? connector.params : [];
  box.replaceChildren();
  if (!defs.length) {
    box.hidden = true;
    return;
  }
  box.hidden = false;
  const stored = values && typeof values === 'object' ? values : {};
  for (const param of defs) {
    const field = document.createElement('div');
    field.className = 'todo-editor-field todo-editor-param';
    const label = document.createElement('label');
    label.textContent = String(param.label || param.name || '') + (param.required ? ' *' : '');
    const input = document.createElement('input');
    input.type = 'text';
    input.dataset.param = param.name;
    input.value = stored[param.name] == null ? '' : String(stored[param.name]);
    input.placeholder = param.default == null ? '' : String(param.default);
    input.autocomplete = 'off';
    field.append(label, input);
    if (param.description) {
      const help = document.createElement('p');
      help.className = 'hint';
      help.textContent = String(param.description);
      field.appendChild(help);
    }
    box.appendChild(field);
  }
}

async function loadTodo(id) {
  const res = await fetch('/api/todos/' + encodeURIComponent(id));
  const body = await res.json().catch(() => ({}));
  if (!res.ok || !body.ok || !body.todo) throw new Error(body.error || '讀取待辦失敗');
  return body.todo;
}

// 讀到待辦才打開編輯器；讀取失敗時在目前頁面顯示原因。讀取期間換了頁面或改開別筆，這次作廢。
async function openTodoEditor(id, titleButton) {
  if (!el('todo-editor-overlay') || id == null) return;
  if (todoEditorLoading && todoEditorLoading.id === Number(id)) return;
  const loading = { id: Number(id), tool: activeTool };
  todoEditorLoading = loading;
  let todo = null;
  let failure = '';
  try {
    todo = await loadTodo(loading.id);
  } catch (err) {
    failure = err.message;
  }
  if (todoEditorLoading !== loading) return;
  todoEditorLoading = null;
  if (activeTool !== loading.tool) return;
  const errorNode = getActivePlanningErrorNode();
  if (!todo) {
    showPlanningError(errorNode, '無法開啟待辦：' + failure);
    return;
  }
  clearPlanningError(errorNode);
  showTodoEditor(todo, titleButton);
}

function showTodoEditor(todo, titleButton) {
  const overlay = el('todo-editor-overlay');
  todoEditorTodo = todo;
  todoEditorReturn = titleButton || null;
  todoEditorSeq += 1;
  const seq = todoEditorSeq;
  hideTodoEditorErrors();
  el('todo-editor-title-input').value = String(todo.title || '');
  el('todo-editor-content').value = String(todo.content || '');
  el('todo-editor-start-date').value = todo.start_date || '';
  el('todo-editor-start-time').value = todo.start_time || '';
  el('todo-editor-due-date').value = todo.due_date || '';
  el('todo-editor-due-time').value = todo.due_time || '';
  const source = todoSourceLabel(todo);
  const sourceEl = el('todo-editor-source');
  sourceEl.hidden = !source;
  sourceEl.textContent = source;
  const doneEl = el('todo-editor-completed');
  if (todo.completed_at) {
    const time = typeof scheduleTimeText === 'function'
      ? scheduleTimeText(todo.completed_at, planningTimezone)
      : String(todo.completed_at);
    doneEl.hidden = !time;
    doneEl.textContent = time ? '完成於 ' + time : '';
  } else {
    doneEl.hidden = true;
    doneEl.textContent = '';
  }
  const selected = todo.type && todo.type.id != null ? String(todo.type.id) : '';
  const select = el('todo-editor-type');
  select.replaceChildren();
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '無類型';
  select.appendChild(none);
  if (el('todo-editor-type-link')) el('todo-editor-type-link').hidden = true;
  overlay.hidden = false;
  const paramsBox = el('todo-editor-params');
  if (paramsBox) {
    paramsBox.hidden = true;
    paramsBox.replaceChildren();
  }
  el('todo-editor-title-input').focus();
  loadTodoEditorCatalog().then(() => {
    if (seq !== todoEditorSeq) return;
    fillTodoEditorTypes(seq, selected);
  });
}

async function saveTodoEditor() {
  const todo = todoEditorTodo;
  if (!todo) return;
  hideTodoEditorErrors();
  const draft = editorDirtyPatch(todo);
  if (draft.start.error) {
    const node = el('todo-editor-start-error');
    node.hidden = false;
    node.textContent = '有開始時間時要填開始日期';
    return;
  }
  if (draft.due.error) {
    const node = el('todo-editor-due-error');
    node.hidden = false;
    node.textContent = '有期限時間時要填期限日期';
    return;
  }
  if (Object.keys(draft.patch).length === 0) {
    closeTodoEditor();
    return;
  }
  if (!draft.title) {
    const node = el('todo-editor-title-error');
    node.hidden = false;
    node.textContent = '標題不能空白';
    return;
  }
  const saveBtn = el('todo-editor-save');
  if (saveBtn) saveBtn.disabled = true;
  try {
    const res = await fetch('/api/todos/' + encodeURIComponent(todo.id), {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(draft.patch),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok || body.ok === false) {
      const node = el('todo-editor-error');
      node.hidden = false;
      node.textContent = body.error || '更新待辦失敗';
      return;
    }
    const id = todo.id;
    const btn = todoEditorReturn;
    hideTodoEditor();
    todoEditorTodo = null;
    todoEditorReturn = null;
    focusTodoTitle(id, btn);
    if (activeTool === 'overview') await refreshOverviewPlanning();
    else if (activeTool === 'calendar') await refreshCalendarTool();
    focusTodoTitle(id, null);
  } catch (err) {
    const node = el('todo-editor-error');
    node.hidden = false;
    node.textContent = err.message || '更新待辦失敗';
  } finally {
    if (saveBtn) saveBtn.disabled = false;
  }
}

if (el('todo-editor-cancel')) el('todo-editor-cancel').addEventListener('click', requestCloseTodoEditor);
if (el('todo-editor-save')) el('todo-editor-save').addEventListener('click', saveTodoEditor);
if (el('todo-editor-overlay')) {
  el('todo-editor-overlay').addEventListener('keydown', (event) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      requestCloseTodoEditor();
    }
  });
}

// --- Todo Context Menu ---
let currentContextTodo = null;
let currentContextTrigger = null;

// 右鍵選單用的那一筆（狀態、類型）。只在月曆上的待辦以月曆資料湊成，欄位不完整，不可拿來填編輯器。
function findPlanningTodo(id) {
  const numId = Number(id);
  let found = (typeof planningTodos !== 'undefined' && Array.isArray(planningTodos))
    ? planningTodos.find(t => t.id === numId)
    : null;
  if (!found) found = overviewCompletedTodos.find(t => t.id === numId);
  if (!found && typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
    const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === numId);
    if (cal) {
      found = {
        id: cal.id,
        title: cal.title || '',
        content: cal.content || '',
        type: cal.type || null,
        status: cal.status || 'open',
        _localStatus: cal.status || 'open',
        due_date: cal.date,
        due_time: cal.time,
      };
    }
  }
  return found;
}

function getActivePlanningErrorNode() {
  if (el('view-calendar') && !el('view-calendar').hidden) {
    return el('calendar-error');
  }
  return el('overview-todos-error');
}

function refreshActivePlanningView() {
  if (typeof renderOverviewTodos === 'function' && el('view-overview') && !el('view-overview').hidden) {
    renderOverviewTodos();
    if (typeof renderOverviewWeekStrip === 'function') renderOverviewWeekStrip();
  }
  if (typeof renderCalendarDetails === 'function' && el('view-calendar') && !el('view-calendar').hidden) {
    if (typeof renderMonthCal === 'function' && el('calendar-grid')) {
      renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
    }
    renderCalendarDetails();
  }
}

function positionContextMenu(menu, x, y) {
  menu.hidden = false;
  menu.style.display = 'flex';
  const rect = menu.getBoundingClientRect();
  const pad = 8;
  let left = x;
  let top = y;
  if (left + rect.width > window.innerWidth - pad) {
    left = window.innerWidth - rect.width - pad;
  }
  if (top + rect.height > window.innerHeight - pad) {
    top = window.innerHeight - rect.height - pad;
  }
  if (left < pad) left = pad;
  if (top < pad) top = pad;
  menu.style.left = left + 'px';
  menu.style.top = top + 'px';
}

function positionSubmenu(submenu, parentBtn) {
  submenu.hidden = false;
  submenu.style.display = 'flex';
  const parentRect = parentBtn.getBoundingClientRect();
  const subRect = submenu.getBoundingClientRect();
  const pad = 8;
  let left = parentRect.right;
  if (left + subRect.width > window.innerWidth - pad) {
    left = parentRect.left - subRect.width;
  }
  if (left < pad) left = pad;
  let top = parentRect.top;
  if (top + subRect.height > window.innerHeight - pad) {
    top = window.innerHeight - subRect.height - pad;
  }
  if (top < pad) top = pad;
  submenu.style.left = left + 'px';
  submenu.style.top = top + 'px';
}

function closeTodoContextMenu() {
  const menu = el('todo-context-menu');
  const submenu = el('todo-context-type-submenu');
  if (submenu) {
    submenu.hidden = true;
    submenu.style.display = 'none';
  }
  const parentBtn = menu ? menu.querySelector('[data-action="type-menu"]') : null;
  if (parentBtn) parentBtn.setAttribute('aria-expanded', 'false');
  if (menu) {
    menu.hidden = true;
    menu.style.display = 'none';
  }

  const todoId = currentContextTodo ? currentContextTodo.id : null;
  const trigger = (currentContextTrigger && currentContextTrigger.isConnected)
    ? currentContextTrigger
    : (todoId != null
      ? (document.querySelector('.todo-row[data-id="' + todoId + '"] .todo-content')
         || document.querySelector('.cal-bar[data-kind="todo"][data-id="' + todoId + '"]')
         || document.querySelector('.todo-row[data-id="' + todoId + '"]'))
      : null);

  if (trigger && typeof trigger.focus === 'function') {
    trigger.focus();
  }
  currentContextTodo = null;
  currentContextTrigger = null;
}

function openTodoTypeSubmenu() {
  const submenu = el('todo-context-type-submenu');
  const parentBtn = el('todo-context-menu')?.querySelector('[data-action="type-menu"]');
  if (!submenu || !parentBtn) return;
  parentBtn.setAttribute('aria-expanded', 'true');
  positionSubmenu(submenu, parentBtn);
}

function closeTodoTypeSubmenu(refocusParent = false) {
  const submenu = el('todo-context-type-submenu');
  const parentBtn = el('todo-context-menu')?.querySelector('[data-action="type-menu"]');
  if (submenu) {
    submenu.hidden = true;
    submenu.style.display = 'none';
  }
  if (parentBtn) {
    parentBtn.setAttribute('aria-expanded', 'false');
    if (refocusParent) parentBtn.focus();
  }
}

async function populateTodoTypeSubmenu(todo) {
  const submenu = el('todo-context-type-submenu');
  if (!submenu) return;
  submenu.replaceChildren();

  const noTypeBtn = document.createElement('button');
  noTypeBtn.type = 'button';
  noTypeBtn.setAttribute('role', 'menuitemradio');
  noTypeBtn.className = 'todo-context-item';
  noTypeBtn.dataset.action = 'set-type';
  noTypeBtn.textContent = '無類型';
  const hasNoType = !todo.type && !todo.type_id;
  noTypeBtn.setAttribute('aria-checked', hasNoType ? 'true' : 'false');
  noTypeBtn.addEventListener('click', () => applyTodoType(todo, null));
  submenu.appendChild(noTypeBtn);

  let types = [];
  try {
    const res = await fetch('/api/todo-types');
    if (res.ok) {
      const data = await res.json();
      if (Array.isArray(data.types)) types = data.types;
    }
  } catch (_) {}

  for (const t of types) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.setAttribute('role', 'menuitemradio');
    btn.className = 'todo-context-item';
    btn.dataset.action = 'set-type';
    btn.dataset.typeId = String(t.id);
    btn.textContent = t.name;
    const isChecked = todo.type && (todo.type.id === t.id || todo.type.name === t.name);
    btn.setAttribute('aria-checked', isChecked ? 'true' : 'false');
    btn.addEventListener('click', () => applyTodoType(todo, t.id));
    submenu.appendChild(btn);
  }
}

async function applyTodoStatus(todo, nextStatus) {
  closeTodoContextMenu();
  const prevStatus = todo._localStatus || todo.status || 'open';
  if (nextStatus === prevStatus) return;
  try {
    await patchTodoStatus(todo.id, nextStatus);
    todo._localStatus = nextStatus;
    todo.status = nextStatus;
    if (typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
      const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
      if (cal) cal.status = nextStatus;
    }
    refreshActivePlanningView();
    if (nextStatus === 'done') {
      showTodoToast(`已完成「${todoDisplayTitle(todo)}」`, async () => {
        await patchTodoStatus(todo.id, prevStatus);
        todo._localStatus = prevStatus;
        todo.status = prevStatus;
        if (typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
          const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
          if (cal) cal.status = prevStatus;
        }
        refreshActivePlanningView();
      });
    }
  } catch (err) {
    showPlanningError(getActivePlanningErrorNode(), err.message || '更新狀態失敗');
  }
}

async function applyTodoType(todo, typeId) {
  closeTodoContextMenu();
  try {
    const res = await fetch('/api/todos/' + encodeURIComponent(todo.id), {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ type_id: typeId }),
    });
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (!res.ok || !body.ok) throw new Error(body.error || '更新類型失敗');

    const typeObj = typeId ? { id: typeId } : null;
    todo.type = typeObj;
    todo.type_id = typeId;
    if (typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
      const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
      if (cal) cal.type = typeObj;
    }
    refreshActivePlanningView();
  } catch (err) {
    showPlanningError(getActivePlanningErrorNode(), err.message || '更新類型失敗');
  }
}

async function applyTodoCancel(todo) {
  closeTodoContextMenu();
  const prevStatus = todo._localStatus || todo.status || 'open';
  try {
    await patchTodoStatus(todo.id, 'cancelled');
    todo._localStatus = 'cancelled';
    todo.status = 'cancelled';
    if (typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
      const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
      if (cal) cal.status = 'cancelled';
    }
    refreshActivePlanningView();
    showTodoToast(`已取消「${todoDisplayTitle(todo)}」`, async () => {
      await patchTodoStatus(todo.id, prevStatus);
      todo._localStatus = prevStatus;
      todo.status = prevStatus;
      if (typeof planningCalendarItems !== 'undefined' && Array.isArray(planningCalendarItems)) {
        const cal = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
        if (cal) cal.status = prevStatus;
      }
      refreshActivePlanningView();
    });
  } catch (err) {
    showPlanningError(getActivePlanningErrorNode(), err.message || '取消待辦失敗');
  }
}

async function openTodoContextMenu(row, clientX, clientY) {
  const todoId = row.dataset.id;
  if (!todoId) return;
  const todo = findPlanningTodo(todoId);
  if (!todo) return;

  currentContextTodo = todo;
  currentContextTrigger = row.querySelector('.todo-content') || row;

  const menu = el('todo-context-menu');
  if (!menu) return;

  const curStatus = todo._localStatus || todo.status || 'open';
  for (const item of menu.querySelectorAll('[data-action="status"]')) {
    item.setAttribute('aria-checked', item.dataset.status === curStatus ? 'true' : 'false');
  }

  const submenu = el('todo-context-type-submenu');
  if (submenu) {
    submenu.hidden = true;
    submenu.style.display = 'none';
  }
  const parentBtn = menu.querySelector('[data-action="type-menu"]');
  if (parentBtn) parentBtn.setAttribute('aria-expanded', 'false');

  await populateTodoTypeSubmenu(todo);
  positionContextMenu(menu, clientX, clientY);

  const firstItem = menu.querySelector('[role^="menuitem"]');
  if (firstItem) firstItem.focus();
}

function initTodoContextMenu() {
  const menu = el('todo-context-menu');
  if (!menu) return;

  for (const btn of menu.querySelectorAll('.todo-context-item')) {
    const action = btn.dataset.action;
    if (action === 'edit') {
      btn.addEventListener('click', () => {
        const todo = currentContextTodo;
        const trigger = currentContextTrigger;
        closeTodoContextMenu();
        if (todo && typeof openTodoEditor === 'function') {
          openTodoEditor(todo.id, trigger);
        }
      });
    } else if (action === 'status') {
      btn.addEventListener('click', () => {
        if (currentContextTodo) applyTodoStatus(currentContextTodo, btn.dataset.status);
      });
    } else if (action === 'type-menu') {
      btn.addEventListener('click', (e) => {
        e.stopPropagation();
        openTodoTypeSubmenu();
      });
      btn.addEventListener('mouseenter', () => openTodoTypeSubmenu());
    } else if (action === 'cancel') {
      btn.addEventListener('click', () => {
        if (currentContextTodo) applyTodoCancel(currentContextTodo);
      });
    }
  }

  for (const btn of menu.querySelectorAll('.todo-context-item:not([data-action="type-menu"])')) {
    btn.addEventListener('mouseenter', () => closeTodoTypeSubmenu(false));
  }

  document.addEventListener('keydown', (e) => {
    if (menu.hidden) {
      const isContextKey = e.key === 'ContextMenu' || (e.shiftKey && (e.key === 'F10' || e.keyCode === 121));
      if (isContextKey) {
        const active = document.activeElement;
        const row = active && active.closest('.todo-row, .cal-bar');
        if (row && !row.closest('.schedule-row') && !row.classList.contains('schedule') && row.dataset.kind !== 'schedule') {
          e.preventDefault();
          const target = active.closest('.todo-content') || active;
          const rect = target.getBoundingClientRect();
          openTodoContextMenu(row, rect.left + rect.width / 2, rect.bottom);
        }
      }
      return;
    }

    const submenu = el('todo-context-type-submenu');
    const submenuOpen = submenu && !submenu.hidden;
    const inSubmenu = submenuOpen && submenu.contains(document.activeElement);

    if (e.key === 'ArrowDown') {
      e.preventDefault();
      const items = inSubmenu
        ? [...submenu.querySelectorAll('[role^="menuitem"]')]
        : [...menu.querySelectorAll(':scope > [role^="menuitem"], :scope > .todo-context-submenu-wrapper > [role^="menuitem"]')];
      const idx = items.indexOf(document.activeElement);
      const next = items[(idx + 1) % items.length];
      if (next) next.focus();
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      const items = inSubmenu
        ? [...submenu.querySelectorAll('[role^="menuitem"]')]
        : [...menu.querySelectorAll(':scope > [role^="menuitem"], :scope > .todo-context-submenu-wrapper > [role^="menuitem"]')];
      const idx = items.indexOf(document.activeElement);
      const prev = items[(idx - 1 + items.length) % items.length];
      if (prev) prev.focus();
    } else if (e.key === 'ArrowRight') {
      if (!inSubmenu && document.activeElement && document.activeElement.getAttribute('data-action') === 'type-menu') {
        e.preventDefault();
        openTodoTypeSubmenu();
        const first = submenu ? submenu.querySelector('[role^="menuitem"]') : null;
        if (first) first.focus();
      }
    } else if (e.key === 'ArrowLeft') {
      if (inSubmenu) {
        e.preventDefault();
        closeTodoTypeSubmenu(true);
      }
    } else if (e.key === 'Escape') {
      e.preventDefault();
      if (inSubmenu) {
        closeTodoTypeSubmenu(true);
      } else {
        closeTodoContextMenu();
      }
    } else if (e.key === 'Enter' || e.key === ' ') {
      if (!inSubmenu && document.activeElement && document.activeElement.getAttribute('data-action') === 'type-menu') {
        e.preventDefault();
        if (submenuOpen) {
          closeTodoTypeSubmenu(true);
        } else {
          openTodoTypeSubmenu();
          const first = submenu ? submenu.querySelector('[role^="menuitem"]') : null;
          if (first) first.focus();
        }
      }
    }
  });

  document.addEventListener('contextmenu', (e) => {
    const row = e.target.closest('.todo-row, .cal-bar');
    if (!row) {
      if (!menu.hidden && !menu.contains(e.target)) closeTodoContextMenu();
      return;
    }
    if (row.closest('.schedule-row') || row.classList.contains('schedule') || row.dataset.kind === 'schedule') {
      return;
    }
    e.preventDefault();
    openTodoContextMenu(row, e.clientX, e.clientY);
  });

  document.addEventListener('pointerdown', (e) => {
    if (!menu.hidden) {
      const submenu = el('todo-context-type-submenu');
      if (!menu.contains(e.target) && (!submenu || !submenu.contains(e.target))) {
        closeTodoContextMenu();
      }
    }
  });

  let touchTimer = null;
  let touchStartPos = null;
  document.addEventListener('touchstart', (e) => {
    const row = e.target.closest('.todo-row, .cal-bar');
    if (!row || row.closest('.schedule-row') || row.classList.contains('schedule') || row.dataset.kind === 'schedule') {
      return;
    }
    const touch = e.touches[0];
    touchStartPos = { x: touch.clientX, y: touch.clientY };
    if (touchTimer) clearTimeout(touchTimer);
    touchTimer = setTimeout(() => {
      touchTimer = null;
      openTodoContextMenu(row, touchStartPos.x, touchStartPos.y);
    }, 500);
  }, { passive: true });

  document.addEventListener('touchmove', (e) => {
    if (!touchTimer || !touchStartPos || !e.touches[0]) return;
    const dx = Math.abs(e.touches[0].clientX - touchStartPos.x);
    const dy = Math.abs(e.touches[0].clientY - touchStartPos.y);
    if (dx > 10 || dy > 10) {
      clearTimeout(touchTimer);
      touchTimer = null;
    }
  }, { passive: true });

  document.addEventListener('touchend', () => {
    if (touchTimer) {
      clearTimeout(touchTimer);
      touchTimer = null;
    }
  }, { passive: true });
}

initTodoContextMenu();



