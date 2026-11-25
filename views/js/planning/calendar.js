let calendarTodoTypes = [];
const CALENDAR_HIDDEN_TYPES_KEY = 'telebrain_calendar_hidden_types';

function getHiddenTypeIds() {
  try {
    const raw = localStorage.getItem(CALENDAR_HIDDEN_TYPES_KEY);
    if (!raw) return new Set();
    const parsed = JSON.parse(raw);
    if (Array.isArray(parsed)) {
      return new Set(parsed.map(String));
    }
  } catch (_) {}
  return new Set();
}

function setHiddenTypeIds(idsSet) {
  try {
    localStorage.setItem(CALENDAR_HIDDEN_TYPES_KEY, JSON.stringify(Array.from(idsSet)));
  } catch (_) {}
}

function isTypeHidden(typeId) {
  const hidden = getHiddenTypeIds();
  return hidden.has(String(typeId));
}

function checkHasUntypedTodos() {
  for (const item of planningCalendarItems) {
    if (item.kind === 'todo' && item.status !== 'cancelled') {
      const local = planningTodos.find(t => t.id === item.id);
      const type = (local && local.type !== undefined) ? local.type : item.type;
      if (!type || !type.id) return true;
    }
  }
  for (const t of planningTodos) {
    const status = t._localStatus || t.status;
    if (status !== 'cancelled') {
      if (!t.due_date) {
        if (!t.type || !t.type.id) return true;
      }
    }
  }
  return false;
}

function getCalendarFilterList() {
  const hasUntyped = checkHasUntypedTodos();
  const list = [];
  for (const t of calendarTodoTypes) {
    list.push({ id: String(t.id), name: t.name });
  }
  if (hasUntyped) {
    list.push({ id: 'none', name: '無類型' });
  }
  return list;
}

function updateAllHiddenBanner(filterList) {
  const banner = el('calendar-all-types-hidden');
  if (!banner) return;
  if (!filterList || filterList.length === 0) {
    banner.hidden = true;
    return;
  }
  const hiddenIds = getHiddenTypeIds();
  const allHidden = filterList.every(f => hiddenIds.has(f.id));
  banner.hidden = !allHidden;
}

function renderCalendarTypeFilters() {
  const container = el('calendar-type-filters');
  if (!container) return;
  container.replaceChildren();

  const filterList = getCalendarFilterList();
  if (!filterList.length) {
    updateAllHiddenBanner([]);
    return;
  }

  const hiddenIds = getHiddenTypeIds();

  for (const filter of filterList) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'calendar-type-btn';
    btn.dataset.typeId = filter.id;
    const isHidden = hiddenIds.has(filter.id);
    btn.setAttribute('aria-pressed', isHidden ? 'false' : 'true');
    btn.textContent = filter.name;

    btn.addEventListener('click', () => {
      const currentHidden = getHiddenTypeIds();
      const currentlyHidden = currentHidden.has(filter.id);
      if (currentlyHidden) {
        currentHidden.delete(filter.id);
        btn.setAttribute('aria-pressed', 'true');
      } else {
        currentHidden.add(filter.id);
        btn.setAttribute('aria-pressed', 'false');
      }
      setHiddenTypeIds(currentHidden);
      updateAllHiddenBanner(filterList);
      renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
      renderCalendarDetails();
    });

    container.appendChild(btn);
  }

  updateAllHiddenBanner(filterList);
}

function itemsForDate(dateText) {
  const items = [];
  for (const item of planningCalendarItems) {
    if (item.date !== dateText) continue;
    if (item.kind === 'todo') {
      const local = planningTodos.find(t => t.id === item.id);
      const status = local ? (local._localStatus || local.status) : item.status;
      if (status !== 'cancelled') {
        const type = (local && local.type !== undefined) ? local.type : item.type;
        const typeId = (type && type.id) ? String(type.id) : 'none';
        if (isTypeHidden(typeId)) continue;
        items.push({
          kind: 'todo',
          id: item.id,
          title: todoDisplayTitle(item),
          date: item.date,
          time: item.time,
          status: status,
          type: type
        });
      }
    } else if (item.kind === 'schedule') {
      items.push(item);
    }
  }
  return items;
}

function renderMonthCal(target, monthDate, selectedDate, onSelect) {
  if (target.calendarResizeObserver) target.calendarResizeObserver.disconnect();
  target.innerHTML = '';
  const fitCells = [];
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

    const header = document.createElement('div');
    header.className = 'cell-header';
    const day = document.createElement('span');
    day.className = 'cell-day-num';
    day.textContent = String(cursor.getDate());
    header.appendChild(day);
    btn.appendChild(header);

    const items = itemsForDate(dateText);
    const displayItems = items.slice(0, 3);
    for (const item of displayItems) {
      const bar = document.createElement('span');
      bar.className = 'cal-bar';
      if (item.kind === 'schedule') {
        bar.classList.add('schedule');
        bar.dataset.status = 'schedule';
        bar.dataset.kind = 'schedule';
        bar.textContent = '◷ ' + (item.time ? item.time + ' ' : '') + (item.title || '');
      } else {
        bar.dataset.kind = 'todo';
        bar.dataset.id = String(item.id);
        const isOverdue = item.status !== 'done' && dateText < planningToday;
        if (isOverdue) {
          bar.classList.add('overdue');
          bar.dataset.status = 'overdue';
        } else {
          bar.classList.add(item.status);
          bar.dataset.status = item.status;
        }
        let mark = '○';
        if (item.status === 'doing') mark = '◐';
        else if (item.status === 'done') mark = '✓';
        bar.textContent = mark + ' ' + (item.title || '');
      }
      btn.appendChild(bar);
    }
    if (items.length) {
      const more = document.createElement('span');
      more.className = 'cal-more';
      btn.appendChild(more);
      fitCells.push(() => {
        const style = getComputedStyle(btn);
        const headerStyle = getComputedStyle(header);
        const gap = parseFloat(style.rowGap) || 0;
        const available = btn.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom)
          - header.getBoundingClientRect().height - parseFloat(headerStyle.marginBottom);
        const bars = [...btn.querySelectorAll('.cal-bar')];
        const allFit = items.length <= bars.length && items.length * (18 + gap) <= available;
        const count = allFit ? items.length : Math.max(0, Math.min(bars.length, Math.floor((available - 18 - gap - 2) / (18 + gap))));
        bars.forEach((bar, index) => { bar.hidden = index >= count; });
        more.hidden = count === items.length;
        more.textContent = '還有 ' + (items.length - count) + ' 項';
        more.title = more.textContent;
      });
    }

    const captured = dateText;
    btn.addEventListener('click', () => onSelect(captured));
    target.appendChild(btn);
    cursor = new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate() + 1);
  }
  const fitItems = () => fitCells.forEach(fit => fit());
  target.calendarResizeObserver = new ResizeObserver(fitItems);
  target.calendarResizeObserver.observe(target);
  fitItems();
}

function syncAddTodoDefaults() {
  const monthLabel = planningMonth
    ? planningMonth.getFullYear() + ' 年 ' + (planningMonth.getMonth() + 1) + ' 月'
    : '';
  if (el('calendar-month-label')) el('calendar-month-label').textContent = monthLabel;
  if (el('calendar-day-heading')) {
    el('calendar-day-heading').textContent = (planningSelectedDate || planningToday || '選定日') + ' 明細';
  }
}

function renderCalendarTodoRow(todo) {
  const row = document.createElement('div');
  row.className = 'todo-row';
  row.dataset.id = String(todo.id);
  const curStatus = todo._localStatus || todo.status || 'open';
  if (curStatus === 'done') row.classList.add('is-done');
  if (curStatus === 'cancelled') row.classList.add('is-cancelled');
  const isOverdue = curStatus !== 'done' && todo.due_date && todo.due_date < planningToday;
  if (isOverdue) row.classList.add('is-overdue');

  const cycleBtn = document.createElement('button');
  cycleBtn.type = 'button';
  cycleBtn.className = 'status-cycle-btn ' + curStatus + (isOverdue ? ' overdue' : '');

  let mark = '○';
  let label = '未開始';
  if (curStatus === 'doing') { mark = '◐'; label = '進行中'; }
  else if (curStatus === 'done') { mark = '✓'; label = '已完成'; }

  const statusLabel = (isOverdue ? '逾期・' : '') + label;
  cycleBtn.setAttribute('aria-label', todoDisplayTitle(todo) + '：' + statusLabel + '，點一下切換狀態');
  cycleBtn.textContent = mark + ' ' + statusLabel;

  cycleBtn.addEventListener('click', async () => {
    const prevStatus = todo._localStatus || todo.status || 'open';
    let nextStatus = 'doing';
    if (prevStatus === 'open') nextStatus = 'doing';
    else if (prevStatus === 'doing') nextStatus = 'done';
    else if (prevStatus === 'done') nextStatus = 'open';

    try {
      await patchTodoStatus(todo.id, nextStatus);
      todo._localStatus = nextStatus;
      const calItem = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
      if (calItem) calItem.status = nextStatus;
      clearPlanningError(el('calendar-error'));
      renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
      renderCalendarDetails();
      if (nextStatus === 'done') {
        showTodoToast(`已完成「${todoDisplayTitle(todo)}」`, async () => {
          await patchTodoStatus(todo.id, prevStatus);
          todo._localStatus = prevStatus;
          if (calItem) calItem.status = prevStatus;
          renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
          renderCalendarDetails();
        });
      }
    } catch (err) {
      showPlanningError(el('calendar-error'), err.message || '更新待辦狀態失敗');
    }
  });
  row.appendChild(cycleBtn);

  const main = document.createElement('div');
  main.className = 'todo-main';
  appendTodoRowDetails(main, todo);

  const metaBits = [];
  if (todo.due_time) metaBits.push(todo.due_time);
  if (!todo.due_date && todo.due_at) metaBits.push(String(todo.due_at));
  if (metaBits.length) {
    const meta = document.createElement('p');
    meta.className = 'todo-meta';
    meta.textContent = metaBits.join(' · ');
    main.appendChild(meta);
  }
  row.appendChild(main);

  const actions = document.createElement('span');
  actions.className = 'item-actions';
  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'secondary small todo-cancel-btn';
  cancelBtn.textContent = '取消';
  cancelBtn.addEventListener('click', async () => {
    const prevStatus = todo._localStatus || todo.status || 'open';
    try {
      await patchTodoStatus(todo.id, 'cancelled');
      todo._localStatus = 'cancelled';
      const calItem = planningCalendarItems.find(i => i.kind === 'todo' && i.id === todo.id);
      if (calItem) calItem.status = 'cancelled';
      clearPlanningError(el('calendar-error'));
      renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
      renderCalendarDetails();
      showTodoToast(`已取消「${todoDisplayTitle(todo)}」`, async () => {
        await patchTodoStatus(todo.id, prevStatus);
        todo._localStatus = prevStatus;
        if (calItem) calItem.status = prevStatus;
        renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
        renderCalendarDetails();
      });
    } catch (err) {
      showPlanningError(el('calendar-error'), err.message || '取消待辦失敗');
    }
  });
  actions.appendChild(cancelBtn);
  row.appendChild(actions);

  return row;
}

function getDayTodos(day) {
  const seenIds = new Set();
  const result = [];
  for (const t of planningTodos) {
    if (t.due_date === day) {
      const status = t._localStatus || t.status;
      if (status !== 'cancelled') {
        const typeId = (t.type && t.type.id) ? String(t.type.id) : 'none';
        if (isTypeHidden(typeId)) continue;
        seenIds.add(t.id);
        result.push(t);
      }
    }
  }
  for (const item of planningCalendarItems) {
    if (item.kind === 'todo' && item.date === day && !seenIds.has(item.id)) {
      if (item.status !== 'cancelled') {
        const typeId = (item.type && item.type.id) ? String(item.type.id) : 'none';
        if (isTypeHidden(typeId)) continue;
        seenIds.add(item.id);
        result.push({
          id: item.id,
          title: item.title || '',
          content: item.content || '',
          type: item.type || null,
          start_date: item.start_date || '',
          start_time: item.start_time || '',
          due_date: item.date,
          due_time: item.time,
          status: item.status,
          _localStatus: item.status
        });
      }
    }
  }
  return result;
}

function renderCalendarDetails() {
  const detail = el('calendar-day-detail');
  const undatedRoot = el('calendar-undated');
  detail.innerHTML = '';
  undatedRoot.innerHTML = '';
  const day = planningSelectedDate || planningToday;
  const dayTodos = getDayTodos(day);
  const daySchedules = planningCalendarItems.filter(i => i.kind === 'schedule' && i.date === day);
  if (!dayTodos.length && !daySchedules.length) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = '這天沒有項目。';
    detail.appendChild(empty);
  }
  for (const todo of dayTodos) detail.appendChild(renderCalendarTodoRow(todo));
  for (const item of daySchedules) {
    const row = document.createElement('div');
    row.className = 'todo-row schedule-row';
    const main = document.createElement('div');
    main.className = 'todo-main';
    const content = document.createElement('p');
    content.className = 'todo-content';
    content.textContent = (item.time ? item.time + ' ' : '') + (item.title || '');
    main.appendChild(content);
    const meta = document.createElement('p');
    meta.className = 'todo-meta';
    meta.textContent = '排程';
    main.appendChild(meta);
    row.appendChild(main);
    const actions = document.createElement('span');
    actions.className = 'item-actions';
    const openBtn = document.createElement('button');
    openBtn.type = 'button';
    openBtn.className = 'secondary small';
    openBtn.textContent = '開啟';
    openBtn.addEventListener('click', (e) => {
      e.stopPropagation();
      openScheduleDetail(item.id);
    });
    actions.appendChild(openBtn);
    row.appendChild(actions);
    row.addEventListener('click', () => openScheduleDetail(item.id));
    detail.appendChild(row);
  }
  const undated = planningTodos.filter(t => !t.due_date && (!t._localStatus || t._localStatus !== 'cancelled'));
  const visibleUndated = undated.filter(t => {
    const typeId = (t.type && t.type.id) ? String(t.type.id) : 'none';
    return !isTypeHidden(typeId);
  });
  el('calendar-undated-count').textContent = String(visibleUndated.length);
  if (!visibleUndated.length) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = '沒有未排日期的待辦。';
    undatedRoot.appendChild(empty);
  } else {
    for (const todo of visibleUndated) undatedRoot.appendChild(renderCalendarTodoRow(todo));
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

async function loadPlanningData(monthDate, scope = 'calendar') {
  const todosRes = await fetch('/api/todos');
  let todosBody = {};
  try { todosBody = await todosRes.json(); } catch (_) {}
  if (todosRes.status === 503) throw new Error(todosBody.error || '服務未就緒，無法管理待辦');
  if (!todosRes.ok || !todosBody.ok) throw new Error(todosBody.error || '無法載入待辦');
  planningToday = todosBody.today;
  planningTimezone = todosBody.timezone || TAIWAN_TIMEZONE;
  planningExternalDestination = todosBody.external_destination || null;
  planningTodos = (todosBody.todos || []).map(t => Object.assign({}, t, { _localStatus: t.status || 'open' }));
  if (!planningSelectedDate) planningSelectedDate = planningToday;
  if (scope === 'calendar' && !planningMonth) {
    const base = parseYmd(planningSelectedDate || planningToday) || new Date();
    planningMonth = new Date(base.getFullYear(), base.getMonth(), 1);
  } else if (scope === 'calendar' && monthDate) {
    planningMonth = new Date(monthDate.getFullYear(), monthDate.getMonth(), 1);
  }
  let range;
  if (scope === 'overview') {
    const monday = weekMonday(parseYmd(planningToday) || new Date());
    const sunday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 6);
    range = { from: ymd(monday), to: ymd(sunday) };
  } else {
    range = monthRange(planningMonth);
  }
  const calRes = await fetch('/api/calendar?from=' + encodeURIComponent(range.from) + '&to=' + encodeURIComponent(range.to));
  let calBody = {};
  try { calBody = await calRes.json(); } catch (_) {}
  if (!calRes.ok || !calBody.ok) throw new Error(calBody.error || '無法載入月曆');
  if (scope === 'overview') {
    overviewCalendarItems = calBody.items || [];
  } else {
    planningCalendarItems = calBody.items || [];
    planningSkipped = Number(calBody.skipped_schedules || 0);
  }
  if (scope === 'calendar') {
    try {
      const typesRes = await fetch('/api/todo-types');
      if (typesRes.ok) {
        const typesBody = await typesRes.json().catch(() => ({}));
        calendarTodoTypes = Array.isArray(typesBody.types) ? typesBody.types : [];
      } else {
        calendarTodoTypes = [];
      }
    } catch (_) {
      calendarTodoTypes = [];
    }
  }
}

function selectOverviewDate(dateText) {
  planningSelectedDate = dateText;
  qaChosenDate = undefined;
  if (typeof updateQuickAddDates === 'function') updateQuickAddDates();
  if (typeof renderOverviewWeekStrip === 'function') renderOverviewWeekStrip();
  renderOverviewTodos();
}

async function loadOverviewCompleted() {
  const monday = weekMonday(parseYmd(planningToday) || new Date());
  const sunday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 6);
  const from = ymd(monday);
  const to = ymd(sunday);
  const completedRes = await fetch('/api/todos/completed?from=' + encodeURIComponent(from) + '&to=' + encodeURIComponent(to));
  let completedBody = {};
  try { completedBody = await completedRes.json(); } catch (_) {}
  if (completedRes.status === 503) throw new Error(completedBody.error || '服務未就緒，無法管理待辦');
  if (!completedRes.ok || !completedBody.ok) throw new Error(completedBody.error || '無法載入已完成待辦');
  overviewCompletedTodos = (completedBody.todos || []).filter(todo => todo && todo.status === 'done' && todo.completed_date).map(todo => Object.assign({}, todo, { _localStatus: todo.status }));
}

async function refreshOverviewPlanning() {
  clearPlanningError(el('overview-todos-error'));
  clearPlanningError(el('overview-followups-error'));
  try {
    await loadPlanningData(null, 'overview');
    const dest = el('overview-external-dest');
    if (planningExternalDestination) {
      dest.hidden = false;
      dest.textContent = '收件匣待辦會送到 ' + planningExternalDestination;
    } else {
      dest.hidden = true;
      dest.textContent = '';
    }
    if (typeof renderOverviewWeekStrip === 'function') renderOverviewWeekStrip();
    renderOverviewTodos();
    await loadOverviewCompleted();
    if (typeof renderOverviewWeekStrip === 'function') renderOverviewWeekStrip();
    renderOverviewTodos();
  } catch (err) {
    showPlanningError(el('overview-todos-error'), err.message || '無法載入待辦');
    throw err;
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
  qaChosenDate = undefined;
  if (typeof updateQuickAddDates === 'function') updateQuickAddDates();
  syncAddTodoDefaults();
  renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
  renderCalendarDetails();
}

async function refreshCalendarTool() {
  clearPlanningError(el('calendar-error'));
  try {
    await loadPlanningData(planningMonth);
    syncAddTodoDefaults();
    renderCalendarTypeFilters();
    renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
    renderCalendarDetails();
  } catch (err) {
    showPlanningError(el('calendar-error'), err.message || '無法載入行事曆');
    throw err;
  }
}

if (el('calendar-inline-add')) {
  el('calendar-inline-add').addEventListener('keydown', async (e) => {
    if (e.key === 'Enter') {
      const input = e.target;
      const title = input.value.trim();
      if (!title || input.disabled) return;
      const due_at = planningSelectedDate || planningToday;
      input.disabled = true;
      try {
        const res = await fetch('/api/todos', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ title, due_at: due_at || undefined })
        });
        const body = await res.json().catch(() => ({}));
        if (!res.ok || !body.ok) throw new Error(body.error || '新增失敗');
        input.value = '';
        clearPlanningError(el('calendar-error'));
        await refreshCalendarTool();
        const newId = body.id;
        showTodoToast(`已新增「${title}」`, async () => {
          if (newId) {
            await patchTodoStatus(newId, 'cancelled');
            await refreshCalendarTool();
          }
        });
      } catch (err) {
        showPlanningError(el('calendar-error'), err.message || '新增待辦失敗');
      } finally {
        input.disabled = false;
      }
    }
  });
}

if (el('calendar-show-all-types')) {
  el('calendar-show-all-types').addEventListener('click', () => {
    setHiddenTypeIds(new Set());
    renderCalendarTypeFilters();
    renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
    renderCalendarDetails();
  });
}

