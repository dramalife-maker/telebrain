function marksForDate(dateText) {
  const marks = { todo: false, schedule: false };
  for (const todo of planningTodos) {
    if (todo.due_date === dateText && (!todo._localStatus || todo._localStatus === 'open')) marks.todo = true;
  }
  for (const item of planningCalendarItems) {
    if (item.date === dateText && item.kind === 'schedule') marks.schedule = true;
  }
  return marks;
}

function renderMonthCal(target, monthDate, selectedDate, onSelect) {
  target.innerHTML = '';
  const dows = ['日', '一', '二', '三', '四', '五', '六'];
  for (const label of dows) {
    const cell = document.createElement('div');
    cell.className = 'cal-dow';
    cell.textContent = label;
    target.appendChild(cell);
  }
  let cursor = monthGridStart(monthDate);
  for (let i = 0; i < 42; i++) {
    const dateText = ymd(cursor);
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'cal-cell';
    if (cursor.getMonth() !== monthDate.getMonth()) btn.classList.add('muted');
    if (dateText === planningToday) btn.classList.add('today');
    if (dateText === selectedDate) btn.classList.add('selected');
    btn.setAttribute('aria-label', dateText);
    const day = document.createElement('span');
    day.textContent = String(cursor.getDate());
    btn.appendChild(day);
    const marks = marksForDate(dateText);
    if (marks.todo || marks.schedule) {
      const wrap = document.createElement('span');
      wrap.className = 'cal-marks';
      if (marks.todo) {
        const dot = document.createElement('span');
        dot.className = 'cal-dot';
        wrap.appendChild(dot);
      }
      if (marks.schedule) {
        const dot = document.createElement('span');
        dot.className = 'cal-dot schedule';
        wrap.appendChild(dot);
      }
      btn.appendChild(wrap);
    }
    const captured = dateText;
    btn.addEventListener('click', () => onSelect(captured));
    target.appendChild(btn);
    cursor = new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate() + 1);
  }
}

function syncAddTodoDefaults() {
  const due = planningSelectedDate || planningToday || '';
  if (el('overview-todo-due') && !el('overview-todo-content').value) el('overview-todo-due').value = due;
  if (el('calendar-todo-due') && !el('calendar-todo-content').value) el('calendar-todo-due').value = due;
  const monthLabel = planningMonth
    ? planningMonth.getFullYear() + ' 年 ' + (planningMonth.getMonth() + 1) + ' 月'
    : '';
  if (el('overview-cal-heading') && monthLabel) el('overview-cal-heading').textContent = monthLabel;
  if (el('calendar-month-label')) el('calendar-month-label').textContent = monthLabel;
  if (el('calendar-day-heading')) {
    el('calendar-day-heading').textContent = (planningSelectedDate || planningToday || '選定日') + ' 明細';
  }
}

function renderCalendarDetails() {
  const detail = el('calendar-day-detail');
  const undatedRoot = el('calendar-undated');
  detail.innerHTML = '';
  undatedRoot.innerHTML = '';
  const day = planningSelectedDate || planningToday;
  const dayTodos = planningTodos.filter(t => t.due_date === day);
  const daySchedules = planningCalendarItems.filter(i => i.kind === 'schedule' && i.date === day);
  if (!dayTodos.length && !daySchedules.length) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = '這天沒有項目。';
    detail.appendChild(empty);
  }
  for (const todo of dayTodos) detail.appendChild(renderTodoRow(todo, { errorEl: el('calendar-error') }));
  for (const item of daySchedules) {
    const row = document.createElement('div');
    row.className = 'todo-row';
    const main = document.createElement('div');
    main.className = 'todo-main';
    const content = document.createElement('p');
    content.className = 'todo-content';
    content.textContent = item.title || '';
    main.appendChild(content);
    const meta = document.createElement('p');
    meta.className = 'todo-meta';
    meta.textContent = (item.time ? item.time + ' · ' : '') + '排程';
    main.appendChild(meta);
    row.appendChild(main);
    const actions = document.createElement('span');
    actions.className = 'item-actions';
    const openBtn = document.createElement('button');
    openBtn.type = 'button';
    openBtn.className = 'secondary small';
    openBtn.textContent = '開啟';
    openBtn.addEventListener('click', () => openScheduleDrawer(item.id));
    actions.appendChild(openBtn);
    row.appendChild(actions);
    detail.appendChild(row);
  }
  const undated = planningTodos.filter(t => !t.due_date);
  el('calendar-undated-count').textContent = String(undated.length);
  if (!undated.length) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = '沒有未排日期的待辦。';
    undatedRoot.appendChild(empty);
  } else {
    for (const todo of undated) undatedRoot.appendChild(renderTodoRow(todo, { errorEl: el('calendar-error') }));
  }
  const skipped = el('calendar-skipped');
  if (planningSkipped > 0) {
    skipped.hidden = false;
    skipped.textContent = '有 ' + planningSkipped + ' 個排程無法顯示';
  } else {
    skipped.hidden = true;
    skipped.textContent = '';
  }
}

async function loadPlanningData(monthDate) {
  const todosRes = await fetch('/api/todos');
  let todosBody = {};
  try { todosBody = await todosRes.json(); } catch (_) {}
  if (todosRes.status === 503) throw new Error(todosBody.error || '服務未就緒，無法管理待辦');
  if (!todosRes.ok || !todosBody.ok) throw new Error(todosBody.error || '無法載入待辦');
  planningToday = todosBody.today;
  planningExternalDestination = todosBody.external_destination || null;
  planningTodos = (todosBody.todos || []).map(t => Object.assign({}, t, { _localStatus: 'open' }));
  if (!planningSelectedDate) planningSelectedDate = planningToday;
  if (!planningMonth) {
    const base = parseYmd(planningSelectedDate || planningToday) || new Date();
    planningMonth = new Date(base.getFullYear(), base.getMonth(), 1);
  } else if (monthDate) {
    planningMonth = new Date(monthDate.getFullYear(), monthDate.getMonth(), 1);
  }
  const range = monthRange(planningMonth);
  const calRes = await fetch('/api/calendar?from=' + encodeURIComponent(range.from) + '&to=' + encodeURIComponent(range.to));
  let calBody = {};
  try { calBody = await calRes.json(); } catch (_) {}
  if (!calRes.ok || !calBody.ok) throw new Error(calBody.error || '無法載入月曆');
  planningCalendarItems = calBody.items || [];
  planningSkipped = Number(calBody.skipped_schedules || 0);
}

function selectOverviewDate(dateText) {
  planningSelectedDate = dateText;
  renderOverviewTodos();
  renderMonthCal(el('overview-mini-cal'), planningMonth, planningSelectedDate, selectOverviewDate);
}

async function refreshOverviewPlanning() {
  clearPlanningError(el('overview-todos-error'));
  clearPlanningError(el('overview-followups-error'));
  try {
    await loadPlanningData(planningMonth);
    const dest = el('overview-external-dest');
    if (planningExternalDestination) {
      dest.hidden = false;
      dest.textContent = '收件匣待辦會送到 ' + planningExternalDestination;
    } else {
      dest.hidden = true;
      dest.textContent = '';
    }
    renderMonthCal(el('overview-mini-cal'), planningMonth, planningSelectedDate, selectOverviewDate);
    renderOverviewTodos();
  } catch (err) {
    showPlanningError(el('overview-todos-error'), err.message || '無法載入待辦');
  }
  try {
    const res = await fetch('/api/followups');
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (res.status === 503) throw new Error(body.error || '服務未就緒，無法讀取進行中工作');
    if (!res.ok || !body.ok) throw new Error(body.error || '無法載入進行中工作');
    renderFollowups(body.followups || []);
  } catch (err) {
    showPlanningError(el('overview-followups-error'), err.message || '無法載入進行中工作');
  }
}

function selectCalendarDate(dateText) {
  planningSelectedDate = dateText;
  syncAddTodoDefaults();
  renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
  renderCalendarDetails();
}

async function refreshCalendarTool() {
  clearPlanningError(el('calendar-error'));
  try {
    await loadPlanningData(planningMonth);
    syncAddTodoDefaults();
    renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
    renderCalendarDetails();
  } catch (err) {
    showPlanningError(el('calendar-error'), err.message || '無法載入行事曆');
  }
}

