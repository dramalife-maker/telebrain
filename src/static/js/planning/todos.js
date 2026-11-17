let planningToday = null;
let planningSelectedDate = null;
let planningMonth = null;
let planningTodos = [];
let planningCalendarItems = [];
let overviewCalendarItems = [];
let planningExternalDestination = null;
let planningTimezone = 'UTC';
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
    if (typeof openTodoEditor === 'function') openTodoEditor(todo, title);
  });
  main.appendChild(title);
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

// 編輯對話框。PATCH 只帶改過的欄位；清空的文字、類型或日期送 null。
let todoEditorTodo = null;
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
  return { title, start, due, patch };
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
}

function openTodoEditor(todo, titleButton) {
  const overlay = el('todo-editor-overlay');
  if (!overlay || !todo) return;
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
  el('todo-editor-title-input').focus();
  fillTodoEditorTypes(seq, selected);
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



