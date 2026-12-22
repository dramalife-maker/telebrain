// 行事曆頁籤：上方是今天的進行中區塊，接著月或週格、有行程的日子標點、下方列出選到那天的待辦與排程。
const MINI_WEEKDAYS = ['日', '一', '二', '三', '四', '五', '六'];

// completed 是這個日期範圍內完成的待辦（記錄 id）；待辦頁的已完成清單（todoStore.completedIds）另存，兩邊不互相覆蓋。
// now 是期間涵蓋今天的月曆項目，給進行中區塊用：今天在格子範圍內時就是 items，否則另外只查今天。
const miniCalendar = { mode: 'month', selected: '', today: '', items: [], completed: [], now: [] };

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
  const today = miniCalendar.today;
  const todayInRange = range.from <= today && today <= range.to;
  const [now, calendar, completed] = await Promise.allSettled([
    todayInRange ? null : miniApi('GET', '/calendar?from=' + today + '&to=' + today),
    miniApi('GET', '/calendar?from=' + range.from + '&to=' + range.to),
    miniApi('GET', '/todos/completed?from=' + range.from + '&to=' + range.to),
  ]);
  if (calendar.status === 'fulfilled') {
    miniCalendar.today = calendar.value.today || miniCalendar.today;
    miniCalendar.items = todoStoreFillCalendar(calendar.value.items || []);
  } else {
    miniError(calendar.reason);
  }
  if (todayInRange) miniCalendar.now = miniCalendar.items;
  else miniCalendar.now = now.status === 'fulfilled' ? todoStoreFillCalendar(now.value.items || []) : [];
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

// miniCalendarEntries 是行事曆上的全部項目：排程；還沒完成、沒取消的待辦在期間（span_start 到 span_end）的每一天；
// 完成的待辦在完成日（時間是完成時間）。取消的待辦不出現。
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

// miniCalendarItemsOn 是這天的項目；期間跨過這天但不是到期日的待辦時間是全天。
function miniCalendarItemsOn(date) {
  return miniCalendarEntries()
    .filter(item => (item.kind === 'todo' && !item.isDone ? calendarSpanCovers(item, date) : item.date === date))
    .map(item => (item.kind === 'todo' && !item.isDone && item.date !== date ? { ...item, time: null } : item))
    .sort((a, b) => String(a.time || '').localeCompare(String(b.time || '')));
}

// miniCalendarMarked 是要標點的日子：排程、完成日，以及未完成待辦的期間開始日與到期日。
function miniCalendarMarked() {
  const marked = new Set();
  for (const item of miniCalendarEntries()) {
    marked.add(item.date);
    if (item.kind === 'todo' && !item.isDone && item.span_start) marked.add(item.span_start);
  }
  return marked;
}

// miniProgressText 是進行中待辦的天數：第 N 天（開始那天算第 1 天），加上還剩幾天、今天截止、逾期幾天或沒有截止日；
// late 是有逾期。
function miniProgressText(item, record, today) {
  const day = '第 ' + (daysBetween(item.span_start, today) + 1) + ' 天，';
  if (!record.due_date) return { text: day + '沒有截止日', late: false };
  const left = daysBetween(today, record.due_date);
  if (left > 0) return { text: day + '還剩 ' + left + ' 天', late: false };
  if (left === 0) return { text: day + '今天截止', late: false };
  return { text: day + '逾期 ' + -left + ' 天', late: true };
}

// miniShouldStartText 是該開始的待辦的預定開始日，到期日已過時加上逾期幾天。
function miniShouldStartText(item, record, today) {
  const [, month, date] = item.span_start.split('-').map(Number);
  const late = !!record.due_date && record.due_date < today;
  return { text: month + '/' + date + ' 預定開始', late: late ? '逾期 ' + daysBetween(record.due_date, today) + ' 天' : '' };
}

function miniProgressRow(item, record, sub, late) {
  const row = makeEl('div', 'row tap progress-row');
  row.dataset.id = String(item.id);
  const text = makeEl('div', 't');
  text.appendChild(makeEl('div', 'ttl', miniTodoTitle(record)));
  const subLine = makeEl('div', 'sub');
  if (late === true) subLine.classList.add('late');
  subLine.append(sub);
  if (typeof late === 'string' && late) {
    subLine.append('，');
    subLine.appendChild(makeEl('span', 'late', late));
  }
  text.appendChild(subLine);
  row.appendChild(text);
  row.tabIndex = 0;
  row.setAttribute('role', 'button');
  row.addEventListener('click', () => miniOpenTodo(item.id));
  row.addEventListener('keydown', event => { if (event.key === 'Enter') miniOpenTodo(item.id); });
  return row;
}

// miniProgressBlock 是以今天為準的進行中區塊：進行中的待辦（開始早的在前）與該開始了的待辦；兩邊都沒有時是 null。
function miniProgressBlock() {
  const today = miniCalendar.today;
  const started = (a, b) => a.item.span_start.localeCompare(b.item.span_start)
    || String(a.record.start_time || '').localeCompare(String(b.record.start_time || '')) || a.item.id - b.item.id;
  const doing = [];
  const due = [];
  for (const item of miniCalendar.now) {
    if (item.kind !== 'todo') continue;
    const record = todoRecord(item.id);
    if (!record) continue;
    if (item.phase === 'in_progress' && record.status === 'doing') doing.push({ item, record });
    else if (item.phase === 'should_start' && record.status === 'open') due.push({ item, record });
  }
  if (!doing.length && !due.length) return null;
  const block = makeEl('div', 'progress-block');
  block.id = 'mini-progress';
  if (doing.length) {
    const list = makeEl('div', 'group');
    for (const { item, record } of doing.sort(started)) {
      const { text, late } = miniProgressText(item, record, today);
      list.appendChild(miniProgressRow(item, record, text, late));
    }
    block.append(makeEl('div', 'sec-title', '進行中'), list);
  }
  if (due.length) {
    const list = makeEl('div', 'group');
    for (const { item, record } of due.sort(started)) {
      const { text, late } = miniShouldStartText(item, record, today);
      list.appendChild(miniProgressRow(item, record, text, late));
    }
    block.append(makeEl('div', 'sec-title', '該開始了'), list);
  }
  return block;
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
  const row = makeEl('div', 'row' + (item.isDone ? ' done-cal' : ''));
  row.appendChild(makeEl('span', 'time', item.time || '全天'));
  const text = makeEl('div', 't');
  text.appendChild(makeEl('div', null, (item.isDone ? '✓ ' : '') + (record ? miniTodoTitle(record) : item.title)));
  row.appendChild(text);
  if (isTodo) {
    const status = item.isDone ? 'done' : miniCalendarStatus(record, miniCalendar.today);
    const label = makeEl('span', 'pill st-' + status, MINI_CALENDAR_STATUS_LABELS[status]);
    label.dataset.status = status;
    row.appendChild(label);
    row.classList.add('tap');
    row.tabIndex = 0;
    row.setAttribute('role', 'button');
    row.addEventListener('click', () => miniOpenTodo(item.id));
    row.addEventListener('keydown', event => { if (event.key === 'Enter') miniOpenTodo(item.id); });
  } else {
    row.appendChild(makeEl('span', 'pill', '排程'));
  }
  return row;
}

function miniRenderCalendar() {
  const days = miniCalendarDays();
  const selected = parseYmd(miniCalendar.selected);
  const marked = miniCalendarMarked();

  const segment = makeEl('div', 'seg');
  for (const [mode, label] of [['month', '月'], ['week', '週']]) {
    const button = miniButton(label, miniCalendar.mode === mode ? 'on' : '', () => { miniCalendar.mode = mode; miniCalendarShow(); });
    button.setAttribute('aria-pressed', String(miniCalendar.mode === mode));
    segment.appendChild(button);
  }

  const head = makeEl('div', 'calh');
  const previous = miniButton('‹', 'nav', () => miniCalendarMove(-1));
  previous.setAttribute('aria-label', miniCalendar.mode === 'week' ? '上一週' : '上個月');
  const next = miniButton('›', 'nav', () => miniCalendarMove(1));
  next.setAttribute('aria-label', miniCalendar.mode === 'week' ? '下一週' : '下個月');
  head.append(previous, makeEl('b', null, miniCalendarTitle(days)), next);

  const grid = makeEl('div', 'grid');
  for (const name of MINI_WEEKDAYS) grid.appendChild(makeEl('div', 'w', name));
  for (const day of days) {
    const date = ymd(day);
    const isOther = miniCalendar.mode === 'month' && day.getMonth() !== selected.getMonth();
    const cell = miniButton(String(day.getDate()), 'd' + (isOther ? ' o' : '') + (date === miniCalendar.today ? ' today' : '') + (date === miniCalendar.selected ? ' sel' : ''));
    cell.dataset.date = date;
    cell.setAttribute('aria-label', (day.getMonth() + 1) + '月' + day.getDate() + '日' + (marked.has(date) ? '，有行程' : ''));
    if (marked.has(date)) cell.appendChild(makeEl('i'));
    cell.addEventListener('click', () => {
      miniCalendar.selected = date;
      if (isOther) miniCalendarShow();
      else miniRenderCalendar();
    });
    grid.appendChild(cell);
  }
  const calendar = makeEl('div', 'cal');
  calendar.append(head, grid);

  const items = miniCalendarItemsOn(miniCalendar.selected);
  const list = makeEl('div', 'group');
  if (items.length === 0) list.appendChild(makeEl('div', 'row', '這天沒有行程'));
  else list.append(...items.map(miniCalendarItemRow));
  const title = (selected.getMonth() + 1) + '/' + selected.getDate() + '（' + MINI_WEEKDAYS[selected.getDay()] + '）';
  const progress = miniProgressBlock();
  document.getElementById('mini-body').replaceChildren(...[segment, progress, calendar, makeEl('div', 'sec-title', title), list].filter(Boolean));
}
