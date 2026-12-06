// 待辦頁籤與待辦編輯面板（行事曆也用這個面板）。待辦資料放在 shared/todo-store.js 的資料層。
const MINI_COMPLETED_DAYS = 30;

const miniTodos = {
  today: '',
  types: null,
  completedOpen: false,
  // 已送出完成、等伺服器回覆的待辦 id；畫面先當作已完成
  pending: new Set(),
};

function miniDueText(todo, today) {
  if (!todo.due_date) return '';
  const day = todo.due_date === today ? '今天' : memoryDayLabel(todo.due_date);
  return todo.due_time ? day + ' ' + todo.due_time : day;
}

// miniTodoGroups 把進行中的待辦依到期日分成今天（含逾期）、本週、之後、無期限；每組依到期時間排序。
function miniTodoGroups(todos, today) {
  const weekEnd = ymd(new Date(weekMonday(parseYmd(today)).getTime() + 6 * 86400000));
  const sorted = [...todos].sort((a, b) => String(a.due_at || '9').localeCompare(String(b.due_at || '9')) || a.id - b.id);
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
  const check = miniButton('', 'chk' + (isDone ? ' done' : ''), () => miniTodoSetStatus(todo.id, todo.status === 'done' ? 'open' : 'done'));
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
    const done = todoStoreRecords(todoStore.completedIds).filter(todo => todo.status === 'done')
      .sort((a, b) => String(b.completed_date + (b.completed_time || '')).localeCompare(String(a.completed_date + (a.completed_time || ''))));
    nodes.push(done.length > 0 ? miniTodoGroupNode('已完成', done) : miniEl('p', 'empty', '最近沒有完成的待辦'));
  }
  body.replaceChildren(...nodes);
}

async function miniLoadCompleted() {
  const to = miniTodos.today;
  const from = ymd(new Date(parseYmd(to).getTime() - MINI_COMPLETED_DAYS * 86400000));
  const data = await miniApi('GET', '/todos/completed?from=' + from + '&to=' + to);
  todoStoreReplaceCompleted(data.todos || []);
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
  else if (miniCurrentTab === 'cal') miniRenderCalendar();
}

async function miniLoadTodoTypes() {
  if (miniTodos.types) return miniTodos.types;
  const data = await miniApi('GET', '/todo-types');
  miniTodos.types = data.types || [];
  return miniTodos.types;
}

// miniOpenTodo 讀回最新的待辦再開編輯面板。
async function miniOpenTodo(id) {
  try {
    const [data] = await Promise.all([miniApi('GET', '/todos/' + id), miniLoadTodoTypes()]);
    miniTodoSheet(todoStoreSet(data.todo));
  } catch (error) {
    miniError(error);
  }
}

// miniTodoSheet 開待辦面板：todo 為 null 時是新增。
async function miniTodoSheet(todo) {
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
  const time = miniEl('input');
  time.type = 'time';
  time.value = todo && todo.due_time ? todo.due_time : '';
  const type = miniEl('select');
  type.appendChild(new Option('無類型', ''));
  for (const entry of types) type.appendChild(new Option(entry.name, String(entry.id)));
  type.value = todo && todo.type ? String(todo.type.id) : '';
  const content = miniEl('textarea');
  content.rows = 4;
  content.value = todo ? todo.content || '' : '';
  const error = miniEl('p', 'form-error');
  error.setAttribute('role', 'alert');
  error.hidden = true;
  const save = miniButton(todo ? '儲存' : '新增', 'full');
  const body = miniEl('div');
  const due = miniEl('div', 'pair');
  due.append(miniField('到期日', date), miniField('時間', time));
  body.append(miniField('標題', title), due, miniField('類型', type), miniField('備註', content), error, save);
  const close = miniOpenSheet(todo ? '編輯待辦' : '新增待辦', body);

  const fail = message => { error.textContent = message; error.hidden = false; };
  save.addEventListener('click', async () => {
    error.hidden = true;
    const text = title.value.trim();
    if (!text) return fail('標題不能空白');
    if (time.value && !date.value) return fail('要先選到期日');
    const dueAt = date.value ? (time.value ? date.value + ' ' + time.value : date.value) : null;
    const typeId = type.value ? Number(type.value) : null;
    save.disabled = true;
    try {
      if (!todo) {
        const fields = { title: text, content: content.value };
        if (typeId !== null) fields.type_id = typeId;
        if (dueAt) fields.due_at = dueAt;
        await miniApi('POST', '/todos', fields);
      } else {
        const patch = {};
        if (text !== (todo.title || '')) patch.title = text;
        if (content.value !== (todo.content || '')) patch.content = content.value;
        if (typeId !== (todo.type ? todo.type.id : null)) patch.type_id = typeId;
        if (dueAt !== (todo.due_at || null)) patch.due_at = dueAt;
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
