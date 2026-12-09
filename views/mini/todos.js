// 待辦頁籤與待辦編輯面板（行事曆也用這個面板）。待辦資料放在 shared/todo-store.js 的資料層。
const MINI_COMPLETED_DAYS = 7;

const miniTodos = {
  today: '',
  types: null,
  completedOpen: false,
  // 已完成區目前讀到的最早一天（YYYY-MM-DD）；沒讀過是空字串
  completedFrom: '',
  // 已送出完成、等伺服器回覆的待辦 id；畫面先當作已完成
  pending: new Set(),
};

// miniShiftDay 是 day（YYYY-MM-DD）前後 delta 天的日期；用日曆日運算，換日光節約時間的日子也不差一天。
function miniShiftDay(day, delta) {
  const date = parseYmd(day);
  return ymd(new Date(date.getFullYear(), date.getMonth(), date.getDate() + delta));
}

function miniDueText(todo, today) {
  if (!todo.due_date) return '';
  const day = todo.due_date === today ? '今天' : memoryDayLabel(todo.due_date);
  return todo.due_time ? day + ' ' + todo.due_time : day;
}

// miniTodoGroups 把進行中的待辦依到期日分成今天（含逾期）、本週、之後、無期限；每組內做中（doing）的在前，再依到期時間排序。
function miniTodoGroups(todos, today) {
  const weekEnd = miniShiftDay(ymd(weekMonday(parseYmd(today))), 6);
  const rank = todo => (todo.status === 'doing' ? 0 : 1);
  const sorted = [...todos].sort((a, b) => rank(a) - rank(b) || String(a.due_at || '9').localeCompare(String(b.due_at || '9')) || a.id - b.id);
  const groups = [
    { name: '今天', todos: sorted.filter(todo => todo.due_date && todo.due_date <= today) },
    { name: '本週', todos: sorted.filter(todo => todo.due_date && todo.due_date > today && todo.due_date <= weekEnd) },
    { name: '之後', todos: sorted.filter(todo => todo.due_date && todo.due_date > weekEnd) },
    { name: '無期限', todos: sorted.filter(todo => !todo.due_date) },
  ];
  return groups.filter(group => group.todos.length > 0);
}

function miniTodoTitle(todo) {
  return todo.title || '（無標題）';
}

function miniTodoRow(todo) {
  const isDone = todo.status === 'done' || miniTodos.pending.has(todo.id);
  const row = miniEl('div', 'row');
  const isDoing = todo.status === 'doing' && !isDone;
  const check = miniButton('', 'chk' + (isDone ? ' done' : isDoing ? ' doing' : ''), () => miniTodoSetStatus(todo.id, todo.status === 'done' ? 'open' : 'done'));
  check.setAttribute('aria-label', isDone ? '改回未完成：' + miniTodoTitle(todo) : '完成：' + miniTodoTitle(todo));
  check.disabled = miniTodos.pending.has(todo.id);
  if (isDone) check.appendChild(iconSvg('check'));
  const text = miniEl('div', 't');
  text.appendChild(miniEl('div', isDone ? 'done-t' : '', miniTodoTitle(todo)));
  text.tabIndex = 0;
  text.setAttribute('role', 'button');
  const open = () => miniOpenTodo(todo.id);
  text.addEventListener('click', open);
  text.addEventListener('keydown', event => { if (event.key === 'Enter') open(); });
  row.append(check, text);
  if (isDoing) row.appendChild(miniEl('span', 'pill doing', '進行中'));
  const due = isDone ? '' : miniDueText(todo, miniTodos.today);
  if (due) row.appendChild(miniEl('span', 'pill due', due));
  return row;
}

function miniTodoGroupNode(name, todos) {
  const fragment = document.createDocumentFragment();
  fragment.appendChild(miniEl('div', 'sec-title', name));
  const group = miniEl('div', 'group');
  group.append(...todos.map(miniTodoRow));
  fragment.appendChild(group);
  return fragment;
}

function miniRenderTodos() {
  const body = document.getElementById('mini-body');
  const active = todoStoreActive();
  const nodes = [];
  for (const group of miniTodoGroups(active, miniTodos.today)) nodes.push(miniTodoGroupNode(group.name, group.todos));
  if (active.length === 0) nodes.push(miniEl('p', 'empty', '沒有進行中的待辦'));
  const toggle = miniButton((miniTodos.completedOpen ? '▾ ' : '▸ ') + '已完成', 'fold', miniToggleCompleted);
  toggle.setAttribute('aria-expanded', String(miniTodos.completedOpen));
  nodes.push(toggle);
  if (miniTodos.completedOpen) {
    const done = todoStoreRecords(todoStore.completedIds).filter(todo => todo.status === 'done');
    const groups = miniCompletedGroups(done, miniTodos.today);
    for (const group of groups) nodes.push(miniTodoGroupNode(group.name, group.todos));
    if (groups.length === 0) nodes.push(miniEl('p', 'empty', '這段時間沒有完成的待辦'));
    nodes.push(miniButton('顯示更早', 'fold', miniShowEarlierCompleted));
  }
  body.replaceChildren(...nodes);
}

// miniCompletedGroups 把已完成的待辦依完成日期分組，新的在前：今天、昨天，其餘寫 M/D（週）。
function miniCompletedGroups(todos, today) {
  const days = [...new Set(todos.map(todo => todo.completed_date))].sort().reverse();
  const yesterday = miniShiftDay(today, -1);
  return days.map(day => ({
    name: day === today ? '今天' : day === yesterday ? '昨天' : (parseYmd(day).getMonth() + 1) + '/' + parseYmd(day).getDate() + '（' + MINI_WEEKDAYS[parseYmd(day).getDay()] + '）',
    todos: todos.filter(todo => todo.completed_date === day).sort((a, b) => String(b.completed_time || '').localeCompare(String(a.completed_time || ''))),
  }));
}

// miniFetchCompleted 讀 from 到 to（含）完成的待辦，併進資料層；回傳讀到的列。
async function miniFetchCompleted(from, to) {
  const data = await miniApi('GET', '/todos/completed?from=' + from + '&to=' + to);
  const rows = data.todos || [];
  for (const row of rows) todoStoreSet(row);
  return rows;
}

// miniLoadCompleted 讀最近 7 天；已經按過「顯示更早」的，從讀到的最早一天讀到今天。
async function miniLoadCompleted() {
  const to = miniTodos.today;
  const from = miniTodos.completedFrom || miniShiftDay(to, -(MINI_COMPLETED_DAYS - 1));
  todoStore.completedIds = [];
  await miniFetchCompleted(from, to);
  miniTodos.completedFrom = from;
}

// miniShowEarlierCompleted 多讀前 7 天，接在下面。
async function miniShowEarlierCompleted() {
  const to = miniShiftDay(miniTodos.completedFrom, -1);
  const from = miniShiftDay(to, -(MINI_COMPLETED_DAYS - 1));
  try {
    await miniFetchCompleted(from, to);
    miniTodos.completedFrom = from;
  } catch (error) {
    miniError(error);
  }
  miniRenderTodos();
}
async function miniToggleCompleted() {
  miniTodos.completedOpen = !miniTodos.completedOpen;
  if (miniTodos.completedOpen) {
    try {
      await miniLoadCompleted();
    } catch (error) {
      miniError(error);
    }
  }
  miniRenderTodos();
}

async function miniTodosShow() {
  try {
    const data = await miniApi('GET', '/todos');
    miniTodos.today = data.today || memoryToday();
    todoStoreReplaceListed(data.todos || []);
    if (miniTodos.completedOpen) await miniLoadCompleted();
  } catch (error) {
    miniError(error);
    if (!miniTodos.today) return;
  }
  miniRenderTodos();
}

// miniTodoSetStatus 改狀態（完成或改回進行中）；失敗時還原並顯示錯誤。
async function miniTodoSetStatus(id, status) {
  miniTodos.pending.add(id);
  miniRefreshTodoViews();
  try {
    await miniApi('PATCH', '/todos/' + id, { status });
    todoStoreSet((await miniApi('GET', '/todos/' + id)).todo);
    if (status === 'done') miniHaptic();
  } catch (error) {
    miniError(error);
  } finally {
    miniTodos.pending.delete(id);
    miniRefreshTodoViews();
  }
}

// 待辦變動後重畫目前在看的頁籤（待辦或行事曆）。
function miniRefreshTodoViews() {
  if (miniCurrentTab === 'todo') miniRenderTodos();
  else if (miniCurrentTab === 'cal') miniCalendarShow();
}

async function miniLoadTodoTypes() {
  if (miniTodos.types) return miniTodos.types;
  const data = await miniApi('GET', '/todo-types');
  miniTodos.types = data.types || [];
  return miniTodos.types;
}

// miniLoadParamDefs 讀連接器的參數定義與預設連接器；外部同步關閉（409）或讀不到時沒有定義，表格只列待辦已有的參數。
async function miniLoadParamDefs() {
  try {
    const data = await miniApi('GET', '/todo-param-defs');
    return { connectors: data.connectors || [], defaultId: data.default_connector_id == null ? null : data.default_connector_id };
  } catch (_) {
    return { connectors: [], defaultId: null };
  }
}

// miniOpenTodo 讀回最新的待辦再開編輯面板。
async function miniOpenTodo(id) {
  try {
    const [data, , defs] = await Promise.all([miniApi('GET', '/todos/' + id), miniLoadTodoTypes(), miniLoadParamDefs()]);
    miniTodoSheet(todoStoreSet(data.todo), defs);
  } catch (error) {
    miniError(error);
  }
}

// miniParamDefsOf 是類型所屬連接器（沒有就是預設連接器）定義的參數。
function miniParamDefsOf(types, defs, typeId) {
  const entry = types.find(item => String(item.id) === String(typeId));
  const connectorId = entry ? entry.connector_id : defs.defaultId;
  const connector = connectorId == null ? null : defs.connectors.find(item => String(item.id) === String(connectorId));
  return connector && Array.isArray(connector.params) ? connector.params : [];
}

const MINI_STATUSES = [['open', '未開始'], ['doing', '進行中'], ['done', '已完成']];

// miniStatusControl 是編輯面板最上面的三段狀態：點了就送出，送出時停用，失敗還原並交給 fail 顯示錯誤。
function miniStatusControl(todo, fail, clearError) {
  let current = MINI_STATUSES.some(([status]) => status === todo.status) ? todo.status : 'open';
  const group = miniEl('div', 'seg status');
  group.id = 'mini-status';
  group.setAttribute('role', 'group');
  group.setAttribute('aria-label', '狀態');
  const buttons = MINI_STATUSES.map(([status, label]) => {
    const button = miniButton(label, 's-' + status, () => choose(status));
    button.dataset.status = status;
    return button;
  });
  const render = () => {
    for (const button of buttons) {
      const isOn = button.dataset.status === current;
      button.classList.toggle('on', isOn);
      button.setAttribute('aria-pressed', String(isOn));
    }
  };
  const choose = async status => {
    if (status === current) return;
    const previous = current;
    current = status;
    render();
    clearError();
    for (const button of buttons) button.disabled = true;
    try {
      await miniApi('PATCH', '/todos/' + todo.id, { status });
      todoStoreSet((await miniApi('GET', '/todos/' + todo.id)).todo);
      if (status === 'done') miniHaptic();
      miniRefreshTodoViews();
    } catch (error) {
      current = previous;
      render();
      fail(error.message);
    } finally {
      for (const button of buttons) button.disabled = false;
    }
  };
  render();
  group.append(...buttons);
  return group;
}

async function miniFillAdviceSource(node, todo, adviceId) {
  let data;
  try {
    data = await miniApi('GET', '/inbox/advice/' + encodeURIComponent(adviceId));
  } catch (_) {
    return;
  }
  if (!node.isConnected) return;
  const link = miniEl('button', 'todo-source-link', ['收件匣建議 ' + formatEntityRef('advice', adviceId), data.title].filter(Boolean).join(' '));
  link.type = 'button';
  link.addEventListener('click', () => miniShowTab('inbox', Number(adviceId)));
  const others = (Array.isArray(data.todo_ids) ? data.todo_ids : []).filter(id => String(id) !== String(todo.id));
  node.replaceChildren('來源：', link, ...(others.length ? ['（另有待辦 ' + others.map(id => formatEntityRef('todo', id)).join('、') + '）'] : []));
}

// miniTodoSheet 開待辦面板：todo 為 null 時是新增（沒有參數表格）；defs 是 miniLoadParamDefs 的結果。
async function miniTodoSheet(todo, defs = { connectors: [], defaultId: null }) {
  if (!todo) {
    try {
      await miniLoadTodoTypes();
    } catch (error) {
      miniError(error);
      return;
    }
  }
  const types = miniTodos.types || [];
  const title = miniEl('input');
  title.type = 'text';
  title.value = todo ? todo.title || '' : '';
  title.maxLength = 200;
  const date = miniEl('input');
  date.type = 'date';
  date.value = todo && todo.due_date ? todo.due_date : '';
  const type = miniEl('select');
  type.appendChild(new Option('無類型', ''));
  for (const entry of types) type.appendChild(new Option(entry.name, String(entry.id)));
  type.value = todo && todo.type ? String(todo.type.id) : '';
  const content = miniEl('textarea');
  content.rows = 6;
  content.value = todo ? todo.content || '' : '';
  // 備註至少 6 行，內容多了往下長高。
  const growContent = () => {
    content.style.height = 'auto';
    content.style.height = content.scrollHeight + 'px';
  };
  content.addEventListener('input', growContent);
  const error = miniEl('p', 'form-error');
  error.setAttribute('role', 'alert');
  error.hidden = true;
  const save = miniButton(todo ? '儲存' : '新增', 'full');
  const body = miniEl('div');
  const fail = message => { error.textContent = message; error.hidden = false; };
  if (todo && todo.status !== 'cancelled') body.appendChild(miniStatusControl(todo, fail, () => { error.hidden = true; }));
  // 備註下面的「參數（N）」區塊：表格和控制台同一支 shared/todo-params.js；預設收合，
  // 必填的連接器參數空白或存檔被參數錯誤擋下時展開；換類型時帶著目前的值重畫。
  const params = miniEl('div', 'todo-params-box');
  const fold = miniEl('div', 'todo-params-fold');
  const foldToggle = iconButton({ icon: 'chevron-right', label: '參數（0）', withText: true });
  foldToggle.classList.add('todo-params-fold-toggle', 'secondary');
  const foldWarn = miniEl('span', 'todo-params-fold-warn', '有必填未填');
  foldWarn.hidden = true;
  foldToggle.appendChild(foldWarn);
  const setFold = open => {
    params.hidden = !open;
    foldToggle.setAttribute('aria-expanded', String(open));
    setButtonIcon(foldToggle, open ? 'chevron-down' : 'chevron-right');
  };
  // 必填的連接器參數沒填：該列標紅、區塊標題顯示提示。
  const refreshFold = () => {
    setButtonLabel(foldToggle, '參數（' + todoParamRows(params).length + '）');
    let missing = false;
    for (const { row, fixed, value } of todoParamRows(params)) {
      const empty = fixed && value === '' && row.querySelector('.todo-param-required') !== null;
      row.classList.toggle('todo-param-empty', empty);
      if (empty) missing = true;
    }
    foldWarn.hidden = !missing;
    return missing;
  };
  const drawParams = values => {
    renderTodoParamTable(params, { defs: miniParamDefsOf(types, defs, type.value), values });
    for (const input of params.querySelectorAll('tr[data-fixed] input[data-param]')) {
      if (input.closest('tr').querySelector('.todo-param-required') && !input.placeholder) input.placeholder = '必填';
    }
    if (refreshFold()) setFold(true);
  };
  fold.append(foldToggle, params);
  setFold(false);
  // 來源是收件匣建議時：先是純文字，讀到那張建議後換成可點的「收件匣建議 A-id 標題」，另有待辦時附「（另有待辦 T-12）」；讀不到維持純文字。
  const adviceId = todo && todo.source_type === 'inbox_advice' && todo.source ? todo.source.advice_id : null;
  const source = adviceId == null ? null : miniEl('p', 'todo-source', '來源：收件匣建議 ' + formatEntityRef('advice', adviceId));
  if (source) miniFillAdviceSource(source, todo, adviceId);
  if (todo) {
    drawParams(todo.params);
    type.addEventListener('change', () => drawParams(todoParamValues(params)));
    foldToggle.addEventListener('click', () => setFold(params.hidden));
    for (const name of ['input', 'change', 'click']) params.addEventListener(name, refreshFold);
  }
  body.append(miniField('標題', title), miniField('到期日', date), miniField('類型', type), miniField('備註', content), ...(todo ? [fold] : []), ...(source ? [source] : []), error, save);
  const close = miniOpenSheet(todo ? '編輯待辦' : '新增待辦', body);
  growContent();

  save.addEventListener('click', async () => {
    error.hidden = true;
    const text = title.value.trim();
    if (!text) return fail('標題不能空白');
    const typeId = type.value ? Number(type.value) : null;
    const paramError = todo ? todoParamError(params) : '';
    if (paramError) {
      setFold(true);
      return todoParamShowError(params, paramError);
    }
    save.disabled = true;
    try {
      if (!todo) {
        const fields = { title: text, content: content.value };
        if (typeId !== null) fields.type_id = typeId;
        if (date.value) fields.due_at = date.value;
        await miniApi('POST', '/todos', fields);
      } else {
        const patch = {};
        if (text !== (todo.title || '')) patch.title = text;
        if (content.value !== (todo.content || '')) patch.content = content.value;
        if (typeId !== (todo.type ? todo.type.id : null)) patch.type_id = typeId;
        // 只在日期改了才送，沒改就不送，原有的到期時間才會保留（桌面編輯器同一規則）
        if (date.value !== (todo.due_date || '')) patch.due_at = date.value || null;
        const changedParams = todoParamPatch(todo.params, params);
        if (changedParams) patch.params = changedParams;
        if (Object.keys(patch).length > 0) await miniApi('PATCH', '/todos/' + todo.id, patch);
      }
    } catch (failure) {
      save.disabled = false;
      return fail(failure.message);
    }
    close();
    miniHaptic();
    miniReloadCurrent();
  });

  if (todo && (todo.status === 'open' || todo.status === 'doing')) {
    const cancel = miniButton('取消這個待辦', 'full danger', async () => {
      if (!await miniConfirm('要取消「' + miniTodoTitle(todo) + '」嗎？')) return;
      try {
        await miniApi('PATCH', '/todos/' + todo.id, { status: 'cancelled' });
      } catch (failure) {
        return fail(failure.message);
      }
      close();
      miniReloadCurrent();
    });
    body.appendChild(cancel);
  }
}
