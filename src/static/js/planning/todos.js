let planningToday = null;
let planningSelectedDate = null;
let planningMonth = null;
let planningTodos = [];
let planningCalendarItems = [];
let planningExternalDestination = null;
let planningSkipped = 0;
const undoneTodoIds = new Set();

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

function renderTodoRow(todo, opts) {
  const wrap = document.createElement('div');
  wrap.className = 'todo-row';
  wrap.dataset.id = String(todo.id);
  if (todo._localStatus === 'done') wrap.classList.add('is-done');
  if (todo._localStatus === 'cancelled') wrap.classList.add('is-cancelled');
  const main = document.createElement('div');
  main.className = 'todo-main';
  const content = document.createElement('p');
  content.className = 'todo-content';
  content.textContent = todo.content || '';
  main.appendChild(content);
  const metaBits = [];
  if (todo.due_time) metaBits.push(todo.due_time);
  if (!todo.due_date && todo.due_at) metaBits.push(String(todo.due_at));
  if (metaBits.length) {
    const meta = document.createElement('p');
    meta.className = 'todo-meta';
    meta.textContent = metaBits.join(' · ');
    main.appendChild(meta);
  }
  wrap.appendChild(main);
  const actions = document.createElement('span');
  actions.className = 'item-actions';
  if (todo._localStatus && todo._localStatus !== 'open') {
    const undo = document.createElement('button');
    undo.type = 'button';
    undo.className = 'secondary small';
    undo.textContent = '復原';
    undo.addEventListener('click', async () => {
      try {
        await patchTodoStatus(todo.id, 'open');
        todo._localStatus = 'open';
        undoneTodoIds.delete(todo.id);
        renderOverviewTodos();
        renderCalendarDetails();
      } catch (err) {
        showPlanningError(opts.errorEl, err.message || '復原失敗');
      }
    });
    actions.appendChild(undo);
  } else {
    for (const [label, status] of [['完成', 'done'], ['取消', 'cancelled']]) {
      const btn = document.createElement('button');
      btn.type = 'button';
      btn.className = 'secondary small' + (status === 'cancelled' ? ' danger' : '');
      btn.textContent = label;
      btn.addEventListener('click', async () => {
        try {
          await patchTodoStatus(todo.id, status);
          todo._localStatus = status;
          undoneTodoIds.add(todo.id);
          clearPlanningError(opts.errorEl);
          renderOverviewTodos();
          renderCalendarDetails();
        } catch (err) {
          showPlanningError(opts.errorEl, err.message || '操作失敗');
        }
      });
      actions.appendChild(btn);
    }
  }
  wrap.appendChild(actions);
  return wrap;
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

async function submitTodoForm(formId, contentId, dueId, errorId) {
  const contentInput = el(contentId);
  const dueInput = el(dueId);
  const errorEl = el(errorId);
  clearPlanningError(errorEl);
  const content = (contentInput.value || '').trim();
  const due_at = (dueInput.value || '').trim() || null;
  if (!content) {
    showPlanningError(errorEl, '內容不能空白');
    contentInput.focus();
    return;
  }
  const res = await fetch('/api/todos', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, due_at }),
  });
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) {
    showPlanningError(errorEl, body.error || '新增失敗');
    return;
  }
  contentInput.value = '';
  if (activeTool === 'overview') await refreshOverviewPlanning();
  else await refreshCalendarTool();
  contentInput.focus();
}

el('overview-back-today').addEventListener('click', () => {
  selectOverviewDate(planningToday);
});
el('overview-cal-prev').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), -1);
  await refreshOverviewPlanning();
});
el('overview-cal-next').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), 1);
  await refreshOverviewPlanning();
});
el('overview-cal-today').addEventListener('click', async () => {
  const base = parseYmd(planningToday) || new Date();
  planningMonth = new Date(base.getFullYear(), base.getMonth(), 1);
  planningSelectedDate = planningToday;
  await refreshOverviewPlanning();
});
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
el('overview-add-todo').addEventListener('submit', (e) => {
  e.preventDefault();
  submitTodoForm('overview-add-todo', 'overview-todo-content', 'overview-todo-due', 'overview-todo-form-error');
});
el('calendar-add-todo').addEventListener('submit', (e) => {
  e.preventDefault();
  submitTodoForm('calendar-add-todo', 'calendar-todo-content', 'calendar-todo-due', 'calendar-todo-form-error');
});
el('add-todo-action').addEventListener('click', () => {
  const input = activeTool === 'calendar' ? el('calendar-todo-content') : el('overview-todo-content');
  const due = activeTool === 'calendar' ? el('calendar-todo-due') : el('overview-todo-due');
  const form = activeTool === 'calendar' ? el('calendar-add-todo') : el('overview-add-todo');
  if (due && input && !input.value) due.value = planningSelectedDate || planningToday || '';
  form.hidden = false;
  if (input) {
    input.focus();
    const smooth = window.matchMedia('(prefers-reduced-motion: no-preference)').matches;
    input.scrollIntoView({ block: 'center', behavior: smooth ? 'smooth' : 'auto' });
  }
});

for (const button of document.querySelectorAll('[data-close-todo]')) {
  button.addEventListener('click', () => {
    el(button.dataset.closeTodo + '-add-todo').hidden = true;
    el('add-todo-action').focus();
  });
}



