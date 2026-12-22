let planningToday = null;
let planningSelectedDate = null;
let planningMonth = null;
// 月曆項目的位置：待辦是 { kind, id, date, time }，欄位在 todo-store.js；排程項目照 API。
let planningCalendarItems = [];
let overviewCalendarItems = [];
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
    idLabel.textContent = formatEntityRef('todo', todo.id);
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

// 改狀態並讀回最新資料（伺服器可能補開始時間等欄位）；回傳讀回的待辦，已不存在時丟出錯誤。
async function changeTodoStatus(id, status) {
  await patchTodoStatus(id, status);
  const todo = await todoStoreReload(id);
  if (!todo) throw new Error('找不到待辦');
  return todo;
}

// 取消打勾後的狀態：開始時間（本機時間；只有日期時為當天 00:00）不晚於現在是 'doing'，其他是 'open'。
function todoReopenStatus(todo, now = new Date()) {
  const parts = String((todo && todo.start_date) || '').split('-').map(Number);
  if (parts.length !== 3 || parts.some(part => !Number.isInteger(part))) return 'open';
  const [hour, minute] = String((todo && todo.start_time) || '00:00').split(':').map(Number);
  const start = new Date(parts[0], parts[1] - 1, parts[2], hour || 0, minute || 0);
  return start <= now ? 'doing' : 'open';
}

// 新增成功後讀回那一筆；讀不到時由接著的整頁重讀補上。
async function reloadCreatedTodo(id) {
  if (id == null) return;
  try {
    await todoStoreReload(id);
  } catch (_) {}
}

// setTodoStatusWithUndo 把待辦改成 nextStatus 再呼叫 rerender（可為 async）；改成完成或取消時顯示可復原的提示，
// 復原改回原本的狀態。失敗時把錯誤寫進 errorNode（錯誤沒有訊息時用 failText）並回 false。
async function setTodoStatusWithUndo(todo, nextStatus, { rerender, errorNode, failText }) {
  const todoId = todo.id;
  const prevStatus = (todoRecord(todoId) || todo).status || 'open';
  try {
    const changed = await changeTodoStatus(todoId, nextStatus);
    clearPlanningError(errorNode);
    await rerender();
    const verb = nextStatus === 'done' ? '已完成' : nextStatus === 'cancelled' ? '已取消' : '';
    if (verb) {
      showTodoToast(`${verb}「${todoDisplayTitle(changed)}」`, async () => {
        await changeTodoStatus(todoId, prevStatus);
        await rerender();
      });
    }
    return true;
  } catch (err) {
    showPlanningError(errorNode, err.message || failText);
    return false;
  }
}

// todoCancelButton 是待辦列的取消鈕；options 同 setTodoStatusWithUndo。
function todoCancelButton(todo, options) {
  const button = makeEl('button', 'todo-cancel-btn');
  button.type = 'button';
  decorateButton(button, { icon: 'x', label: '取消', tone: 'danger' });
  button.dataset.tipAlign = 'end';
  button.addEventListener('click', () => setTodoStatusWithUndo(todo, 'cancelled', options));
  return button;
}

// postTodo 送出 POST /api/todos，回新待辦的 id；失敗丟 Error（伺服器沒給訊息時用 failText）。
async function postTodo(payload, failText) {
  const res = await fetch('/api/todos', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok || !body.ok) throw new Error(body.error || failText);
  return body.id;
}

// announceCreatedTodo 讀回剛新增的待辦、呼叫 rerender（可為 async），再顯示可復原的提示；復原把它改成取消。
async function announceCreatedTodo(id, title, rerender) {
  await reloadCreatedTodo(id);
  await rerender();
  showTodoToast(`已新增「${title}」`, async () => {
    if (id) {
      await changeTodoStatus(id, 'cancelled');
      await rerender();
    }
  });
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
// 使用者改過的期限；null 表示跟著目前選取的日子。
let qaChosenDue = null;
let qaSubmitting = false;

function syncQuickAddDue() {
  const input = el('qa-due');
  if (input && qaChosenDue === null) input.value = planningSelectedDate || planningToday || ymd(new Date());
}

function selectQuickAddStatus(status) {
  for (const button of el('qa-status').querySelectorAll('button')) {
    button.setAttribute('aria-pressed', button.dataset.status === status ? 'true' : 'false');
  }
}

// 類型選項同編輯視窗；「一般」是沒有類型。
async function fillQuickAddTypes() {
  await loadTodoEditorCatalog();
  const select = el('qa-type');
  const chosen = select.value;
  select.replaceChildren(new Option('一般', ''), ...todoEditorTypes.filter(type => type && type.id != null).map(type => new Option(String(type.name || ''), String(type.id))));
  select.value = [...select.options].some(option => option.value === chosen) ? chosen : '';
}

// 選到的類型是否有要填的參數；一般不算。
function quickAddTypeHasParams(typeId) {
  if (!typeId || todoSyncFeature === false) return false;
  const connector = connectorForTodoType(typeId);
  return !!(connector && Array.isArray(connector.params) && connector.params.length);
}

function openQuickAdd() {
  const card = el('quick-add-card');
  const btn = el('quick-add-btn');
  if (!card || !btn) return;
  card.hidden = false;
  btn.setAttribute('aria-expanded', 'true');
  syncQuickAddDue();
  fillQuickAddTypes();
  el('qa-title').focus();
  updateQaSubmitState();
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
  const title = el('qa-title');
  const submit = el('qa-submit');
  if (title && submit) {
    submit.disabled = qaSubmitting || !title.value.trim();
  }
}

function quickAddPayload() {
  const status = el('qa-status').querySelector('[aria-pressed="true"]').dataset.status;
  const payload = { title: el('qa-title').value.trim(), content: el('qa-content').value.trim(), status };
  const typeId = el('qa-type').value;
  const start = el('qa-start').value;
  const due = el('qa-due').value;
  if (typeId) payload.type_id = Number(typeId);
  if (start) payload.start_at = start.replace('T', ' ');
  if (due) payload.due_at = due;
  return payload;
}

function clearQuickAdd() {
  for (const id of ['qa-title', 'qa-content', 'qa-start', 'qa-type']) el(id).value = '';
  selectQuickAddStatus('open');
  qaChosenDue = null;
}
async function submitQuickAdd() {
  const errEl = el('qa-error');
  if (!el('qa-title') || qaSubmitting) return;
  const payload = quickAddPayload();
  if (!payload.title) return;
  const needsParams = quickAddTypeHasParams(el('qa-type').value);

  qaSubmitting = true;
  updateQaSubmitState();
  try {
    const newId = await postTodo(payload, '新增待辦失敗');
    clearQuickAdd();
    if (errEl) errEl.hidden = true;
    closeQuickAdd();
    await announceCreatedTodo(newId, payload.title, async () => {
      if (activeTool === 'overview') await refreshOverviewPlanning();
      else if (activeTool === 'calendar') await refreshCalendarTool();
    });
    // 有參數的類型接著開編輯視窗填寫
    if (needsParams && newId) await openTodoEditor(newId);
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
if (el('quick-add-card')) {
  el('qa-title').addEventListener('input', updateQaSubmitState);
  el('qa-due').addEventListener('input', () => { qaChosenDue = el('qa-due').value; });
  el('qa-status').addEventListener('click', event => {
    const button = event.target.closest('button[data-status]');
    if (button) selectQuickAddStatus(button.dataset.status);
  });
  // Ctrl／Cmd+Enter 在任一欄位送出；單按 Enter 不送出
  el('quick-add-card').addEventListener('keydown', event => {
    if (event.isComposing) return;
    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      submitQuickAdd();
    } else if (event.key === 'Escape') {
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

// 編輯器載入時開始欄位（YYYY-MM-DDTHH:MM）與期限欄位（YYYY-MM-DD）的顯示值，儲存時以此判斷哪些欄位被改過。
let todoEditorInitial = { start: '', due: '' };
// 狀態分段按鈕目前選的狀態。
let todoEditorStatus = 'open';
let todoEditorTimer = null;

// 待辦的開始或期限，格式 YYYY-MM-DD 或 YYYY-MM-DD HH:MM；只有日期時時間為 null。
function storedTodoWhenParts(todo, kind) {
  const text = String((todo && todo[kind + '_at']) || '');
  const match = text.match(/^(\d{4}-\d{2}-\d{2})(?:[ T](\d{2}:\d{2}))?/);
  if (match) return { date: match[1], time: match[2] || null };
  const date = todo && todo[kind + '_date'];
  if (!date) return null;
  return { date: String(date), time: (todo[kind + '_time'] || '').slice(0, 5) || null };
}

// 開始只有日期時以該日 00:00 顯示。
function todoEditorStartValue(todo) {
  const parts = storedTodoWhenParts(todo, 'start');
  return parts ? parts.date + 'T' + (parts.time || '00:00') : '';
}

function todoEditorDueValue(todo) {
  const parts = storedTodoWhenParts(todo, 'due');
  return parts ? parts.date : '';
}

// 台灣時間（UTC+8、無日光節約）的 YYYY-MM-DD[ T]HH:MM 轉成毫秒；日期之外沒有時間時為 00:00。
function todoWhenMillis(text) {
  const match = String(text || '').match(/^(\d{4}-\d{2}-\d{2})(?:[ T](\d{2}:\d{2}))?/);
  if (!match) return null;
  const millis = Date.parse(match[1] + 'T' + (match[2] || '00:00') + ':00+08:00');
  return Number.isNaN(millis) ? null : millis;
}

// YYYY-MM-DD HH:MM → M/D HH:MM
function todoWhenLabel(text) {
  const match = String(text || '').match(/^\d{4}-(\d{2})-(\d{2})[ T](\d{2}:\d{2})/);
  if (!match) return '';
  return Number(match[1]) + '/' + Number(match[2]) + ' ' + match[3];
}

// 「N 天 N 小時 N 分」，值為 0 的單位省略，不足 1 分為「0 分」。
function todoDurationText(millis) {
  const minutes = Math.max(0, Math.floor(millis / 60000));
  const parts = [];
  const days = Math.floor(minutes / 1440);
  const hours = Math.floor((minutes % 1440) / 60);
  const rest = minutes % 60;
  if (days) parts.push(days + ' 天');
  if (hours) parts.push(hours + ' 小時');
  if (rest || parts.length === 0) parts.push(rest + ' 分');
  return parts.join(' ');
}

// 狀態行：進行中「◐ 開始・已進行」、完成「✓ 完成・從開始到完成」；缺少需要的時間時不顯示。
function todoStatusLine(todo, nowMillis) {
  const startParts = storedTodoWhenParts(todo, 'start');
  const startText = startParts ? startParts.date + ' ' + (startParts.time || '00:00') : '';
  const startMillis = todoWhenMillis(startText);
  if (todo.status === 'doing') {
    if (startMillis == null) return null;
    return { kind: 'doing', text: '◐ ' + todoWhenLabel(startText) + ' 開始・已進行 ' + todoDurationText(nowMillis - startMillis) };
  }
  if (todo.status === 'done') {
    const completedText = typeof scheduleTimeText === 'function' ? scheduleTimeText(todo.completed_at, planningTimezone) : '';
    const completedMillis = todoWhenMillis(completedText);
    if (completedMillis == null) return null;
    let text = '✓ ' + todoWhenLabel(completedText) + ' 完成';
    if (startMillis != null) text += '・從開始到完成 ' + todoDurationText(completedMillis - startMillis);
    return { kind: 'done', text };
  }
  return null;
}

function renderTodoEditorStatusLine() {
  const node = el('todo-editor-status-line');
  if (!node) return;
  const line = todoEditorTodo && todoEditorStatus === todoEditorTodo.status
    ? todoStatusLine(todoEditorTodo, Date.now())
    : null;
  node.hidden = !line;
  node.className = 'todo-editor-status-line' + (line ? ' ' + line.kind : '');
  node.textContent = line ? line.text : '';
}

function selectTodoEditorStatus(status) {
  todoEditorStatus = status;
  for (const button of document.querySelectorAll('#todo-editor-status button[data-status]')) {
    button.setAttribute('aria-pressed', button.dataset.status === status ? 'true' : 'false');
  }
  renderTodoEditorStatusLine();
}

function todoSourceLabel(todo) {
  const kind = String((todo && todo.source_type) || '');
  if (kind === 'manual') return '控制台';
  if (kind === 'chat') return 'Telegram 聊天';
  if (kind === 'inbox_candidate') return '收件匣候選';
  if (kind === 'inbox_advice') {
    const id = todo.source && todo.source.advice_id;
    if (id == null || id === '') return '';
    return '收件匣建議 ' + formatEntityRef('advice', id);
  }
  return '';
}

function todoSourceAdviceId(todo) {
  if (String((todo && todo.source_type) || '') !== 'inbox_advice') return null;
  const id = todo.source && todo.source.advice_id;
  return id == null || id === '' ? null : id;
}

// 收件匣建議來源：先是純文字；讀到那張建議後換成可點的「收件匣建議 A-id 標題」，這張建議另有待辦時附「（這張建議另有待辦 T-12）」。
// 讀不到就維持純文字。
async function fillTodoEditorAdviceSource(todo, seq) {
  const adviceId = todoSourceAdviceId(todo);
  if (adviceId == null) return;
  let body = null;
  try {
    const res = await fetch('/api/inbox/advice/' + encodeURIComponent(adviceId));
    if (res.ok) body = await res.json();
  } catch (_) {}
  if (!body || seq !== todoEditorSeq) return;
  const link = document.createElement('a');
  link.href = '/?view=inbox&section=advice-' + encodeURIComponent(adviceId);
  link.textContent = ['收件匣建議 ' + formatEntityRef('advice', adviceId), body.title].filter(Boolean).join(' ');
  const others = (Array.isArray(body.todo_ids) ? body.todo_ids : []).filter(id => String(id) !== String(todo.id));
  const nodes = [link];
  if (others.length) nodes.push(document.createTextNode('（這張建議另有待辦 ' + others.map(id => formatEntityRef('todo', id)).join('、') + '）'));
  el('todo-editor-source').replaceChildren(...nodes);
}

// 連到建議的待辦沒跟著建議更新時，說明原因並提供恢復；已完成或已取消的待辦不提供。
function renderTodoEditorAdviceSync(todo) {
  const box = el('todo-editor-advice-sync');
  if (!box) return;
  const state = String((todo && todo.advice_sync) || '');
  const note = state === 'stopped' ? '你改過內文，已停止自動更新' : state === 'none' ? '這張待辦不會自動更新' : '';
  box.hidden = !note || todo.status === 'done' || todo.status === 'cancelled';
  el('todo-editor-advice-sync-note').textContent = note;
}

function requestResumeTodoAdviceSync() {
  const todo = todoEditorTodo;
  if (!todo) return;
  openConfirmDialog({
    title: '恢復自動更新？',
    body: '會用建議的最新內容覆蓋目前內文。',
    confirmLabel: '覆蓋並恢復',
    onConfirm: () => resumeTodoAdviceSync(todo.id),
  });
}

// 只換掉內文欄；其他欄位未存的修改保留。
async function resumeTodoAdviceSync(id) {
  hideTodoEditorErrors();
  const seq = todoEditorSeq;
  const button = el('todo-editor-advice-resume');
  button.disabled = true;
  try {
    const res = await fetch('/api/todos/' + encodeURIComponent(id) + '/advice-sync/resume', { method: 'POST' });
    const body = await res.json().catch(() => ({}));
    if (!res.ok || body.ok === false) throw new Error(body.error || '恢復自動更新失敗');
    const todo = await todoStoreReload(id);
    if (!todo || seq !== todoEditorSeq) return;
    todoEditorTodo = todo;
    el('todo-editor-content').value = String(todo.content || '');
    renderTodoEditorAdviceSync(todo);
  } catch (err) {
    if (seq !== todoEditorSeq) return;
    const node = el('todo-editor-error');
    node.hidden = false;
    node.textContent = err.message || '恢復自動更新失敗';
  } finally {
    button.disabled = false;
  }
}

function editorDirtyPatch(todo) {
  const title = el('todo-editor-title-input').value.trim();
  const content = el('todo-editor-content').value.trim();
  const typeId = el('todo-editor-type').value;
  const start = el('todo-editor-start').value;
  const due = el('todo-editor-due-date').value;
  const patch = {};
  if (todoEditorStatus !== todo.status) patch.status = todoEditorStatus;
  if (title !== String((todo && todo.title) || '').trim()) patch.title = title;
  const origContent = String((todo && todo.content) || '').trim();
  if (content !== origContent) patch.content = content === '' ? null : content;
  const origType = todo && todo.type && todo.type.id != null ? String(todo.type.id) : '';
  if (typeId !== origType) patch.type_id = typeId === '' ? null : Number(typeId);
  if (start !== todoEditorInitial.start) patch.start_at = start === '' ? null : start.replace('T', ' ');
  if (due !== todoEditorInitial.due) patch.due_at = due === '' ? null : due;
  const params = todoParamPatch(todo && todo.params, el('todo-editor-params'));
  if (params) patch.params = params;
  return { title, patch };
}

function hideTodoEditorErrors() {
  for (const id of ['todo-editor-title-error', 'todo-editor-error']) {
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

// 開著待辦詳細時，網址帶 todo 與選定日期 date；頁面重新載入（含從別頁按上一頁回來）時依此重開一次。
let todoEditorRestore = (() => {
  const params = new URLSearchParams(location.search);
  return params.has('todo') ? { id: params.get('todo'), date: params.get('date') } : null;
})();

function takeTodoEditorRestore() {
  const restore = todoEditorRestore;
  todoEditorRestore = null;
  return restore;
}

function writeTodoEditorUrl(id) {
  const url = new URL(location.href);
  if (id == null) {
    url.searchParams.delete('todo');
    url.searchParams.delete('date');
  } else {
    url.searchParams.set('todo', id);
    if (planningSelectedDate) url.searchParams.set('date', planningSelectedDate);
  }
  history.replaceState(history.state, '', url.pathname + url.search + url.hash);
}

// 讀不到或已刪除的待辦不提示，只把網址清掉。
async function restoreTodoEditor(id) {
  let todo = null;
  try {
    todo = await todoStoreReload(id);
  } catch (_) {}
  if (todo) showTodoEditor(todo, null);
  else writeTodoEditorUrl(null);
}

function hideTodoEditor() {
  const overlay = el('todo-editor-overlay');
  if (overlay) overlay.hidden = true;
  todoEditorSeq += 1;
  clearInterval(todoEditorTimer);
  todoEditorTimer = null;
  writeTodoEditorUrl(null);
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
  if (Object.keys(draft.patch).length === 0) {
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
  el('todo-editor-params').hidden = false;
}

// 表格目前的值：換類型時帶到新的表格。
function currentTodoEditorParamValues() {
  return todoParamValues(el('todo-editor-params'));
}

async function loadTodoEditorCatalog() {
  try {
    // 外部同步關閉時不讀連接器；開關狀態未知時照讀，409 的回應當作沒有連接器。
    const syncRead = url => (todoSyncFeature === false ? Promise.resolve(null) : fetch(url));
    const [typesRes, connectorsRes, settingsRes] = await Promise.all([
      fetch('/api/todo-types'),
      syncRead('/api/todo-connectors'),
      syncRead('/api/todo-sync/settings'),
    ]);
    const typesBody = await typesRes.json().catch(() => ({}));
    const connectorsBody = connectorsRes ? await connectorsRes.json().catch(() => ({})) : {};
    const settingsBody = settingsRes ? await settingsRes.json().catch(() => ({})) : {};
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
  const connector = todoSyncFeature === false ? null : connectorForTodoType(typeId);
  const defs = connector && Array.isArray(connector.params) ? connector.params : [];
  renderTodoParamTable(box, { defs, values });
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
    todo = await todoStoreReload(loading.id);
    if (!todo) failure = '找不到待辦';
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
  writeTodoEditorUrl(todo.id);
  hideTodoEditorErrors();
  el('todo-editor-title-input').value = String(todo.title || '');
  el('todo-editor-content').value = String(todo.content || '');
  renderTodoEditorAdviceSync(todo);
  todoEditorInitial = { start: todoEditorStartValue(todo), due: todoEditorDueValue(todo) };
  el('todo-editor-start').value = todoEditorInitial.start;
  el('todo-editor-due-date').value = todoEditorInitial.due;
  selectTodoEditorStatus(todo.status);
  clearInterval(todoEditorTimer);
  todoEditorTimer = setInterval(renderTodoEditorStatusLine, 60000);
  const source = todoSourceLabel(todo);
  const sourceEl = el('todo-editor-source');
  sourceEl.hidden = !source;
  el('todo-editor-source-section').hidden = !source;
  sourceEl.textContent = source;
  fillTodoEditorAdviceSource(todo, seq);
  const selected = todo.type && todo.type.id != null ? String(todo.type.id) : '';
  const select = el('todo-editor-type');
  select.replaceChildren();
  const none = document.createElement('option');
  none.value = '';
  none.textContent = '無類型';
  select.appendChild(none);
  if (el('todo-editor-type-link')) el('todo-editor-type-link').hidden = true;
  overlay.hidden = false;
  // 連接器定義到齊前表格先藏起來（存檔仍認得已存的參數），到齊才一次畫好
  renderTodoEditorParams(selected, todo.params);
  el('todo-editor-params').hidden = true;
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
  const paramError = todoParamError(el('todo-editor-params'));
  if (paramError) {
    todoParamShowError(el('todo-editor-params'), paramError);
    return;
  }
  const draft = editorDirtyPatch(todo);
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
    await reloadCreatedTodo(id);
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

for (const button of document.querySelectorAll('#todo-editor-status button[data-status]')) {
  button.addEventListener('click', () => selectTodoEditorStatus(button.dataset.status));
}
if (el('todo-editor-cancel')) el('todo-editor-cancel').addEventListener('click', requestCloseTodoEditor);
if (el('todo-editor-save')) el('todo-editor-save').addEventListener('click', saveTodoEditor);
if (el('todo-editor-advice-resume')) el('todo-editor-advice-resume').addEventListener('click', requestResumeTodoAdviceSync);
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
  if (nextStatus === ((todoRecord(todo.id) || todo).status || 'open')) return;
  await setTodoStatusWithUndo(todo, nextStatus, { rerender: refreshActivePlanningView, errorNode: getActivePlanningErrorNode(), failText: '更新狀態失敗' });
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
    await todoStoreReload(todo.id);
    refreshActivePlanningView();
  } catch (err) {
    showPlanningError(getActivePlanningErrorNode(), err.message || '更新類型失敗');
  }
}

async function applyTodoCancel(todo) {
  closeTodoContextMenu();
  await setTodoStatusWithUndo(todo, 'cancelled', { rerender: refreshActivePlanningView, errorNode: getActivePlanningErrorNode(), failText: '取消待辦失敗' });
}

async function openTodoContextMenu(row, clientX, clientY) {
  const todoId = row.dataset.id;
  if (!todoId) return;
  const todo = todoRecord(todoId);
  if (!todo) return;

  currentContextTodo = todo;
  currentContextTrigger = row.querySelector('.todo-content') || row;

  const menu = el('todo-context-menu');
  if (!menu) return;

  const curStatus = todo.status || 'open';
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



