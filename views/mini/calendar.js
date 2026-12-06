// 行事曆頁籤：月或週格、有行程的日子標點、下方列出選到那天的待辦與排程。
const MINI_WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六'];

// completed 是這個日期範圍內完成的待辦（記錄 id）；待辦頁的已完成清單（todoStore.completedIds）另存，兩邊不互相覆蓋。
const miniCalendar = { mode: 'month', selected: '', today: '', items: [], completed: [] };

function miniCalendarStart() {
  if (miniCalendar.selected) return;
  miniCalendar.today = memoryToday();
  miniCalendar.selected = miniCalendar.today;
}

// miniCalendarDays 是格子裡的日期（Date）：月檢視是整個月曆格，週檢視是選到那天所在的週日起一週。
function miniCalendarDays() {
  const selected = parseYmd(miniCalendar.selected);
  if (miniCalendar.mode === 'week') {
    const start = new Date(selected.getFullYear(), selected.getMonth(), selected.getDate() - selected.getDay());
    return Array.from({ length: 7 }, (_, index) => new Date(start.getFullYear(), start.getMonth(), start.getDate() + index));
  }
  const month = new Date(selected.getFullYear(), selected.getMonth(), 1);
  const start = monthGridStart(month);
  return Array.from({ length: monthGridWeeks(month) * 7 }, (_, index) => new Date(start.getFullYear(), start.getMonth(), start.getDate() + index));
}

function miniCalendarRange() {
  const days = miniCalendarDays();
  return { from: ymd(days[0]), to: ymd(days[days.length - 1]) };
}

async function miniCalendarShow() {
  miniCalendarStart();
  const range = miniCalendarRange();
  const [calendar, completed] = await Promise.allSettled([
    miniApi('GET', '/calendar?from=' + range.from + '&to=' + range.to),
    miniApi('GET', '/todos/completed?from=' + range.from + '&to=' + range.to),
  ]);
  if (calendar.status === 'fulfilled') {
    miniCalendar.today = calendar.value.today || miniCalendar.today;
    miniCalendar.items = todoStoreFillCalendar(calendar.value.items || []);
  } else {
    miniError(calendar.reason);
  }
  if (completed.status === 'fulfilled') miniCalendar.completed = (completed.value.todos || []).map(row => todoStoreFill(row).id);
  else if (calendar.status === 'fulfilled') miniError(completed.reason);
  miniRenderCalendar();
}

function miniCalendarMove(delta) {
  const selected = parseYmd(miniCalendar.selected);
  const next = miniCalendar.mode === 'week'
    ? new Date(selected.getFullYear(), selected.getMonth(), selected.getDate() + 7 * delta)
    : new Date(selected.getFullYear(), selected.getMonth() + delta, 1);
  miniCalendar.selected = ymd(next);
  miniCalendarShow();
}

function miniCalendarTitle(days) {
  if (miniCalendar.mode === 'month') {
    const selected = parseYmd(miniCalendar.selected);
    return selected.getFullYear() + ' 年 ' + (selected.getMonth() + 1) + ' 月';
  }
  const label = day => (day.getMonth() + 1) + '/' + day.getDate();
  return label(days[0]) + ' – ' + label(days[days.length - 1]);
}

// miniCalendarEntries 是行事曆上的全部項目：排程；還沒完成、沒取消的待辦在到期日；完成的待辦在完成日（時間是完成時間）。取消的待辦不出現。
function miniCalendarEntries() {
  const entries = [];
  for (const item of miniCalendar.items) {
    if (item.kind !== 'todo') {
      entries.push(item);
      continue;
    }
    const record = todoRecord(item.id);
    if (record && (record.status === 'open' || record.status === 'doing')) entries.push(item);
  }
  for (const id of miniCalendar.completed) {
    const record = todoRecord(id);
    if (record && record.status === 'done' && record.completed_date) entries.push({ kind: 'todo', id, date: record.completed_date, time: record.completed_time || null, isDone: true });
  }
  return entries;
}

function miniCalendarItemsOn(date) {
  return miniCalendarEntries().filter(item => item.date === date)
    .sort((a, b) => String(a.time || '').localeCompare(String(b.time || '')));
}
const MINI_CALENDAR_STATUS_LABELS = { done: '已完成', late: '逾期', doing: '進行中', open: '未開始' };

// miniCalendarStatus 是待辦在行事曆列右邊的狀態：已完成、到期日早於台灣今天（日期字串比較）的逾期、進行中，其餘未開始。
function miniCalendarStatus(record, today) {
  if (!record) return 'open';
  if (record.status === 'done') return 'done';
  if (record.due_date && record.due_date < today) return 'late';
  return record.status === 'doing' ? 'doing' : 'open';
}

function miniCalendarItemRow(item) {
  const isTodo = item.kind === 'todo';
  const record = isTodo ? todoRecord(item.id) : null;
  const row = miniEl('div', 'row' + (item.isDone ? ' done-cal' : ''));
  row.appendChild(miniEl('span', 'time', item.time || '全天'));
  const text = miniEl('div', 't');
  text.appendChild(miniEl('div', null, (item.isDone ? '✓ ' : '') + (record ? miniTodoTitle(record) : item.title)));
  row.appendChild(text);
  if (isTodo) {
    const status = item.isDone ? 'done' : miniCalendarStatus(record, miniCalendar.today);
    const label = miniEl('span', 'pill st-' + status, MINI_CALENDAR_STATUS_LABELS[status]);
    label.dataset.status = status;
    row.appendChild(label);
    row.classList.add('tap');
    row.tabIndex = 0;
    row.setAttribute('role', 'button');
    row.addEventListener('click', () => miniOpenTodo(item.id));
    row.addEventListener('keydown', event => { if (event.key === 'Enter') miniOpenTodo(item.id); });
  } else {
    row.appendChild(miniEl('span', 'pill', '排程'));
  }
  return row;
}

function miniRenderCalendar() {
  const days = miniCalendarDays();
  const selected = parseYmd(miniCalendar.selected);
  const marked = new Set(miniCalendarEntries().map(item => item.date));

  const segment = miniEl('div', 'seg');
  for (const [mode, label] of [['month', '月'], ['week', '週']]) {
    const button = miniButton(label, miniCalendar.mode === mode ? 'on' : '', () => { miniCalendar.mode = mode; miniCalendarShow(); });
    button.setAttribute('aria-pressed', String(miniCalendar.mode === mode));
    segment.appendChild(button);
  }

  const head = miniEl('div', 'calh');
  const previous = miniButton('‹', 'nav', () => miniCalendarMove(-1));
  previous.setAttribute('aria-label', miniCalendar.mode === 'week' ? '上一週' : '上個月');
  const next = miniButton('›', 'nav', () => miniCalendarMove(1));
  next.setAttribute('aria-label', miniCalendar.mode === 'week' ? '下一週' : '下個月');
  head.append(previous, miniEl('b', null, miniCalendarTitle(days)), next);

  const grid = miniEl('div', 'grid');
  for (const name of MINI_WEEKDAYS) grid.appendChild(miniEl('div', 'w', name));
  for (const day of days) {
    const date = ymd(day);
    const isOther = miniCalendar.mode === 'month' && day.getMonth() !== selected.getMonth();
    const cell = miniButton(String(day.getDate()), 'd' + (isOther ? ' o' : '') + (date === miniCalendar.today ? ' today' : '') + (date === miniCalendar.selected ? ' sel' : ''));
    cell.dataset.date = date;
    cell.setAttribute('aria-label', (day.getMonth() + 1) + '月' + day.getDate() + '日' + (marked.has(date) ? '，有行程' : ''));
    if (marked.has(date)) cell.appendChild(miniEl('i'));
    cell.addEventListener('click', () => {
      miniCalendar.selected = date;
      if (isOther) miniCalendarShow();
      else miniRenderCalendar();
    });
    grid.appendChild(cell);
  }
  const calendar = miniEl('div', 'cal');
  calendar.append(head, grid);

  const items = miniCalendarItemsOn(miniCalendar.selected);
  const list = miniEl('div', 'group');
  if (items.length === 0) list.appendChild(miniEl('div', 'row', '這天沒有行程'));
  else list.append(...items.map(miniCalendarItemRow));
  const title = (selected.getMonth() + 1) + '/' + selected.getDate() + '（' + MINI_WEEKDAYS[selected.getDay()] + '）';
  document.getElementById('mini-body').replaceChildren(segment, calendar, miniEl('div', 'sec-title', title), list);
}
