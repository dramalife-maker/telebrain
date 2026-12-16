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
  const untyped = todo => !!todo && todo.status !== 'cancelled' && !(todo.type && todo.type.id);
  for (const item of planningCalendarItems) {
    if (item.kind !== 'todo') continue;
    const todo = todoRecord(item.id);
    if (todo && todo.status !== 'done' && untyped(todo)) return true;
  }
  for (const todo of todoStoreListed()) {
    if (todo.status !== 'done' && !todo.due_date && untyped(todo)) return true;
  }
  return calendarDoneTodos().some(untyped);
}

// 已完成的待辦：依完成日放在月格與側欄，資料來自 GET /api/todos/completed 取回的格子範圍。
function calendarDoneTodos() {
  return todoStoreRecords(todoStore.completedIds).filter(todo => todo.status === 'done' && todo.completed_date);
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

function calendarTodoTypeId(todo) {
  return (todo.type && todo.type.id) ? String(todo.type.id) : 'none';
}

// calendarSpanItems 是月格畫成跨日長條的待辦：期間跨兩天以上、未完成也未取消、類型沒有隱藏。
function calendarSpanItems() {
  return planningCalendarItems.filter(item => {
    if (!calendarIsSpan(item)) return false;
    const todo = todoRecord(item.id);
    return !!todo && todo.status !== 'cancelled' && todo.status !== 'done' && !isTypeHidden(calendarTodoTypeId(todo));
  });
}

// calendarWeekLanes 把一週（weekStart 到 weekEnd）內的長條排進列：裁到這週後先開始、較長、id 較小的在上，
// 不重疊的共用一列。每筆是 { item, from, to, lane }。
function calendarWeekLanes(weekStart, weekEnd, spans) {
  const placed = spans
    .filter(item => item.span_start <= weekEnd && item.span_end >= weekStart)
    .map(item => ({
      item,
      from: item.span_start > weekStart ? item.span_start : weekStart,
      to: item.span_end < weekEnd ? item.span_end : weekEnd,
    }))
    .sort((a, b) => a.from.localeCompare(b.from) || b.to.localeCompare(a.to) || a.item.id - b.item.id);
  const laneEnds = [];
  for (const entry of placed) {
    let lane = laneEnds.findIndex(end => end < entry.from);
    if (lane < 0) lane = laneEnds.length;
    laneEnds[lane] = entry.to;
    entry.lane = lane;
  }
  return placed;
}

// calendarSpanRange 是期間的 M/D–M/D，畫到今天的是 M/D 起。
function calendarSpanRange(item) {
  const short = date => {
    const [, month, day] = date.split('-').map(Number);
    return month + '/' + day;
  };
  return item.open_end ? short(item.span_start) + ' 起' : short(item.span_start) + '–' + short(item.span_end);
}

// calendarSpanFor 是待辦在月曆上跨兩天以上的期間項目，沒有時是 null。
function calendarSpanFor(todoId) {
  return planningCalendarItems.find(item => item.kind === 'todo' && item.id === todoId && calendarIsSpan(item)) || null;
}

// calendarSpanSegment 是長條在 dateText 那格的一段；這週第一段帶標記與標題。
function calendarSpanSegment(entry, dateText) {
  const { item } = entry;
  const todo = todoRecord(item.id);
  const title = todo ? todoDisplayTitle(todo) : '';
  const bar = document.createElement('span');
  bar.className = 'cal-bar cal-span';
  bar.dataset.kind = 'todo';
  bar.dataset.id = String(item.id);
  bar.dataset.phase = item.phase;
  const overdue = !!item.overdue_from && dateText >= item.overdue_from;
  const status = overdue ? 'overdue' : (item.phase === 'in_progress' ? 'doing' : 'open');
  bar.classList.add(status);
  bar.dataset.status = status;
  if (dateText === item.span_start) bar.classList.add('span-start');
  if (dateText === item.span_end) bar.classList.add('span-end');
  if (dateText > entry.from) bar.classList.add('joins-prev');
  if (dateText < entry.to) bar.classList.add('joins-next');
  if (item.open_end && dateText === item.span_end) bar.classList.add('open-end');
  bar.title = title + ' ' + calendarSpanRange(item);
  if (dateText === entry.from) {
    bar.dataset.days = String(daysBetween(entry.from, entry.to) + 1);
    const label = document.createElement('span');
    label.className = 'cal-span-label';
    label.append((item.phase === 'in_progress' ? '◐' : '○') + ' ' + title);
    if (item.phase === 'should_start') {
      const tag = document.createElement('span');
      tag.className = 'cal-bar-tag';
      tag.textContent = '該開始了';
      label.append(' ', tag);
    }
    bar.appendChild(label);
  }
  return bar;
}

// itemsForDate 是這天的單日項目：期間只有一天的待辦（放在期間那天）、完成日是這天的已完成待辦與排程；
// 跨日長條另外畫。
function itemsForDate(dateText) {
  const items = [];
  const addTodo = (todo, time, item) => {
    if (isTypeHidden(calendarTodoTypeId(todo))) return;
    items.push({
      kind: 'todo',
      id: todo.id,
      title: todoDisplayTitle(todo),
      date: dateText,
      time,
      status: todo.status,
      type: todo.type,
      overdue_from: item ? item.overdue_from : null,
    });
  };
  for (const item of planningCalendarItems) {
    if (item.kind === 'todo') {
      if (calendarIsSpan(item) || (item.span_start || item.date) !== dateText) continue;
      const todo = todoRecord(item.id);
      if (!todo || todo.status === 'cancelled' || todo.status === 'done') continue;
      addTodo(todo, item.time, item);
    } else if (item.kind === 'schedule' && item.date === dateText) {
      items.push(item);
    }
  }
  for (const todo of calendarDoneTodos()) {
    if (todo.completed_date === dateText) addTodo(todo, todo.completed_time || null, null);
  }
  return items;
}

function calendarSingleBar(item, dateText) {
  const bar = document.createElement('span');
  bar.className = 'cal-bar';
  if (item.kind === 'schedule') {
    bar.classList.add('schedule');
    bar.dataset.status = 'schedule';
    bar.dataset.kind = 'schedule';
    bar.textContent = '◷ ' + (item.time ? item.time + ' ' : '') + (item.title || '');
    return bar;
  }
  bar.dataset.kind = 'todo';
  bar.dataset.id = String(item.id);
  const isOverdue = item.status !== 'done' && (item.overdue_from ? dateText >= item.overdue_from : dateText < planningToday);
  const status = isOverdue ? 'overdue' : item.status;
  bar.classList.add(status);
  bar.dataset.status = status;
  let mark = '○';
  if (item.status === 'doing') mark = '◐';
  else if (item.status === 'done') mark = '✓';
  bar.textContent = mark + ' ' + (item.title || '');
  return bar;
}

const CALENDAR_CELL_ROWS = 3;

// 同一週的長條列數取那週各格放得下的最小值，長條整週都在或整週都不在；單日項目照各格自己的空間。
function fitCalendarCells(cells) {
  const weekLaneRows = [];
  for (const cell of cells) weekLaneRows[cell.week] = Math.min(weekLaneRows[cell.week] ?? Infinity, cell.room());
  for (const cell of cells) cell.fit(weekLaneRows[cell.week]);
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
  const weeks = monthGridWeeks(monthDate);
  target.style.setProperty('--cal-weeks', weeks);
  const spans = calendarSpanItems();
  let weekLanes = [];
  for (let i = 0; i < weeks * 7; i++) {
    const dateText = ymd(cursor);
    if (i % 7 === 0) {
      const weekEnd = ymd(new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate() + 6));
      weekLanes = calendarWeekLanes(dateText, weekEnd, spans);
    }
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

    const covering = weekLanes.filter(entry => entry.from <= dateText && dateText <= entry.to);
    const laneCount = covering.reduce((count, entry) => Math.max(count, entry.lane + 1), 0);
    const rows = [];
    for (let lane = 0; lane < laneCount; lane++) {
      const entry = covering.find(candidate => candidate.lane === lane);
      if (entry) {
        rows.push(calendarSpanSegment(entry, dateText));
      } else {
        const gap = document.createElement('span');
        gap.className = 'cal-lane-gap';
        gap.setAttribute('aria-hidden', 'true');
        rows.push(gap);
      }
    }
    const singles = itemsForDate(dateText);
    for (const item of singles) rows.push(calendarSingleBar(item, dateText));
    const total = covering.length + singles.length;
    const lanes = rows.slice(0, Math.min(laneCount, CALENDAR_CELL_ROWS));
    const extras = rows.slice(laneCount, laneCount + CALENDAR_CELL_ROWS);
    const shown = [...lanes, ...extras];
    for (const row of shown) btn.appendChild(row);
    if (total) {
      const more = document.createElement('span');
      more.className = 'cal-more';
      btn.appendChild(more);
      // measure 是這格放得下幾列：all 表示全部放得下、不需要「還有 n 項」，rows 是留一列給它之後的列數
      const measure = () => {
        const style = getComputedStyle(btn);
        const headerStyle = getComputedStyle(header);
        const gap = parseFloat(style.rowGap) || 0;
        const available = btn.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom)
          - header.getBoundingClientRect().height - parseFloat(headerStyle.marginBottom);
        const needed = Math.min(rows.length, CALENDAR_CELL_ROWS);
        const all = total === covering.length + extras.length && rows.length <= CALENDAR_CELL_ROWS && needed * (18 + gap) <= available;
        const fitting = Math.max(0, Math.min(CALENDAR_CELL_ROWS, Math.floor((available - 18 - gap - 2) / (18 + gap))));
        return { all, rows: fitting };
      };
      fitCells.push({
        week: Math.floor(i / 7),
        room: () => {
          const fits = measure();
          return fits.all ? Infinity : fits.rows;
        },
        fit: weekLaneRows => {
          const fits = measure();
          const laneRows = Math.min(lanes.length, weekLaneRows);
          const capacity = fits.all && laneRows === lanes.length ? CALENDAR_CELL_ROWS : fits.rows;
          lanes.forEach((row, index) => { row.hidden = index >= laneRows; });
          extras.forEach((row, index) => { row.hidden = index >= capacity - laneRows; });
          const visible = shown.filter(row => !row.hidden && row.classList.contains('cal-bar')).length;
          more.hidden = visible === total;
          more.textContent = '還有 ' + (total - visible) + ' 項';
          more.title = more.textContent;
          const style = getComputedStyle(btn);
          const columnGap = parseFloat(getComputedStyle(target).columnGap) || 0;
          const cellWidth = btn.getBoundingClientRect().width;
          for (const bar of btn.querySelectorAll('.cal-span[data-days]')) {
            const label = bar.querySelector('.cal-span-label');
            const barStyle = getComputedStyle(bar);
            const days = Number(bar.dataset.days);
            const inset = parseFloat(style.paddingLeft) + parseFloat(style.borderLeftWidth);
            const width = days * cellWidth + (days - 1) * columnGap - 2 * inset
              - parseFloat(barStyle.paddingLeft) - parseFloat(barStyle.paddingRight) - parseFloat(barStyle.borderLeftWidth);
            label.style.width = Math.max(0, width) + 'px';
          }
        },
      });
    }

    const captured = dateText;
    btn.addEventListener('click', () => onSelect(captured));
    target.appendChild(btn);
    cursor = new Date(cursor.getFullYear(), cursor.getMonth(), cursor.getDate() + 1);
  }
  const fitItems = () => fitCalendarCells(fitCells);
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
  const todoId = todo.id;
  const row = document.createElement('div');
  row.className = 'todo-row';
  row.dataset.id = String(todoId);
  const curStatus = todo.status || 'open';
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
    const prevStatus = todoRecord(todoId).status || 'open';
    let nextStatus = 'doing';
    if (prevStatus === 'open') nextStatus = 'doing';
    else if (prevStatus === 'doing') nextStatus = 'done';
    else if (prevStatus === 'done') nextStatus = 'open';

    try {
      const changed = await changeTodoStatus(todoId, nextStatus);
      clearPlanningError(el('calendar-error'));
      await renderCalendarAfterChange();
      if (nextStatus === 'done') {
        showTodoToast(`已完成「${todoDisplayTitle(changed)}」`, async () => {
          await changeTodoStatus(todoId, prevStatus);
          await renderCalendarAfterChange();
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
  const span = curStatus === 'done' ? null : calendarSpanFor(todo.id);
  if (span) metaBits.push(calendarSpanRange(span));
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
  cancelBtn.className = 'todo-cancel-btn';
  decorateButton(cancelBtn, { icon: 'x', label: '取消', tone: 'danger' });
  cancelBtn.dataset.tipAlign = 'end';
  cancelBtn.addEventListener('click', async () => {
    const prevStatus = todoRecord(todoId).status || 'open';
    try {
      const changed = await changeTodoStatus(todoId, 'cancelled');
      clearPlanningError(el('calendar-error'));
      await renderCalendarAfterChange();
      showTodoToast(`已取消「${todoDisplayTitle(changed)}」`, async () => {
        await changeTodoStatus(todoId, prevStatus);
        await renderCalendarAfterChange();
      });
    } catch (err) {
      showPlanningError(el('calendar-error'), err.message || '取消待辦失敗');
    }
  });
  actions.appendChild(cancelBtn);
  row.appendChild(actions);

  return row;
}

// 待辦狀態改變後重讀這個月的月曆位置再重畫；待辦記錄已由寫入後的讀回更新，這裡只換位置與期間，
// 記錄裡還沒有的待辦才併進記錄。
async function renderCalendarAfterChange() {
  const month = ymd(planningMonth);
  let items = null;
  let failure = '';
  try {
    const range = monthRange(planningMonth);
    const res = await fetch('/api/calendar?from=' + encodeURIComponent(range.from) + '&to=' + encodeURIComponent(range.to));
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (!res.ok || !body.ok) throw new Error(body.error || '無法載入月曆');
    items = body.items || [];
  } catch (err) {
    failure = err.message || '無法載入月曆';
  }
  // 等待期間換了月份時，這次的結果與失敗都屬於舊月份
  if (ymd(planningMonth) !== month) return;
  if (items) {
    planningCalendarItems = items.map(item => {
      if (item.kind !== 'todo' || !todoRecord(item.id)) return todoStoreFillCalendar([item])[0];
      return todoCalendarPosition(item);
    });
  } else {
    showPlanningError(el('calendar-error'), failure);
  }
  renderCalendarViews();
}

// 月曆與選定日明細一起重畫。
function renderCalendarViews() {
  renderMonthCal(el('calendar-grid'), planningMonth, planningSelectedDate, selectCalendarDate);
  renderCalendarDetails();
}

// getDayTodos 是這天側欄的待辦：期間涵蓋這天的未完成待辦、還沒進月曆資料的到期日是這天的待辦、這天完成的待辦。
function getDayTodos(day) {
  const seenIds = new Set();
  const result = [];
  const shown = (todo) => {
    if (!todo || seenIds.has(todo.id) || todo.status === 'cancelled') return;
    if (isTypeHidden(calendarTodoTypeId(todo))) return;
    seenIds.add(todo.id);
    result.push(todo);
  };
  const calendarTodoIds = new Set(planningCalendarItems.filter(item => item.kind === 'todo').map(item => item.id));
  for (const todo of todoStoreListed()) {
    if (todo.due_date === day && todo.status !== 'done' && !calendarTodoIds.has(todo.id)) shown(todo);
  }
  for (const item of planningCalendarItems) {
    if (item.kind !== 'todo' || !calendarSpanCovers(item, day)) continue;
    const todo = todoRecord(item.id);
    if (todo && todo.status !== 'done') shown(todo);
  }
  for (const todo of calendarDoneTodos()) {
    if (todo.completed_date === day) shown(todo);
  }
  return result;
}

function renderCalendarDetails() {
  const detail = el('calendar-day-detail');
  const undatedRoot = el('calendar-undated');
  const restoreFocus = keepTodoRowFocus(['calendar-day-detail', 'calendar-undated']);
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
  const undated = todoStoreListed().filter(t => !t.due_date && !t.start_date && t.status !== 'cancelled' && t.status !== 'done');
  const visibleUndated = undated.filter(t => !isTypeHidden(calendarTodoTypeId(t)));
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
  restoreFocus();
}

async function loadPlanningData(monthDate, scope = 'calendar') {
  const todosRes = await fetch('/api/todos');
  let todosBody = {};
  try { todosBody = await todosRes.json(); } catch (_) {}
  if (todosRes.status === 503) throw new Error(todosBody.error || '服務未就緒，無法管理待辦');
  if (!todosRes.ok || !todosBody.ok) throw new Error(todosBody.error || '無法載入待辦');
  planningToday = todosBody.today;
  planningTimezone = todosBody.timezone || TAIWAN_TIMEZONE;
  todoStoreReplaceListed(todosBody.todos || []);
  const restore = takeTodoEditorRestore();
  if (restore && restore.date && parseYmd(restore.date)) planningSelectedDate = restore.date;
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
    overviewCalendarItems = todoStoreFillCalendar(calBody.items || []);
  } else {
    planningCalendarItems = todoStoreFillCalendar(calBody.items || []);
    planningSkipped = Number(calBody.skipped_schedules || 0);
    await loadCompletedRange(range.from, range.to);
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
  if (restore) restoreTodoEditor(restore.id);
}

function selectOverviewDate(dateText) {
  planningSelectedDate = dateText;
  qaChosenDue = null;
  if (typeof syncQuickAddDue === 'function') syncQuickAddDue();
  if (typeof renderOverviewWeekStrip === 'function') renderOverviewWeekStrip();
  renderOverviewTodos();
}

// GET /api/todos/completed 取 [from, to] 完成的待辦，取代資料層的已完成清單。
async function loadCompletedRange(from, to) {
  const completedRes = await fetch('/api/todos/completed?from=' + encodeURIComponent(from) + '&to=' + encodeURIComponent(to));
  let completedBody = {};
  try { completedBody = await completedRes.json(); } catch (_) {}
  if (completedRes.status === 503) throw new Error(completedBody.error || '服務未就緒，無法管理待辦');
  if (!completedRes.ok || !completedBody.ok) throw new Error(completedBody.error || '無法載入已完成待辦');
  todoStoreReplaceCompleted((completedBody.todos || []).filter(todo => todo && todo.status === 'done' && todo.completed_date));
}

async function loadOverviewCompleted() {
  const monday = weekMonday(parseYmd(planningToday) || new Date());
  const sunday = new Date(monday.getFullYear(), monday.getMonth(), monday.getDate() + 6);
  await loadCompletedRange(ymd(monday), ymd(sunday));
}

async function refreshOverviewPlanning() {
  clearPlanningError(el('overview-todos-error'));
  clearPlanningError(el('overview-followups-error'));
  try {
    await loadPlanningData(null, 'overview');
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
  qaChosenDue = null;
  if (typeof syncQuickAddDue === 'function') syncQuickAddDue();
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
        const newId = body.id;
        await reloadCreatedTodo(newId);
        await refreshCalendarTool();
        showTodoToast(`已新增「${title}」`, async () => {
          if (newId) {
            await changeTodoStatus(newId, 'cancelled');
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
    renderCalendarViews();
  });
}

