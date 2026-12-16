// 待辦資料層：每個待辦 id 在前端只有一份記錄，欄位是 API 給的樣子（不自己拼欄位、不存本地狀態）。
// 各清單與日曆只保留 id，畫面一律用 todoRecord(id) 取欄位；寫入成功後呼叫 todoStoreReload(id) 讀回最新資料。
// 記錄每次寫入都換成新物件，拿到的記錄是當下的快照。
const todoStore = {
  records: new Map(),
  // 最近一次 GET /api/todos 的 id（伺服器順序），之後讀到未完成或單筆的也附在後面
  listedIds: [],
  // GET /api/todos/completed 的 id，之後讀到已完成的也附在後面
  completedIds: [],
};

function todoRecord(id) {
  return todoStore.records.get(Number(id)) || null;
}

function todoIsActive(todo) {
  return !!todo && (todo.status === 'open' || todo.status === 'doing');
}

// 已完成日期與時間（本地）：已完成清單的 API 直接給 completed_date、completed_time；其他 API 只給 completed_at，由它換算。
// 不是已完成的記錄沒有這兩個欄位。
function todoCompletedParts(row, merged) {
  if (merged.status !== 'done') return { completed_date: undefined, completed_time: undefined };
  if (row.completed_date || !row.completed_at) return {};
  const text = scheduleTimeText(row.completed_at, TAIWAN_TIMEZONE);
  if (!/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}$/.test(text)) return {};
  return { completed_date: text.slice(0, 10), completed_time: text.slice(11) };
}

function todoStoreAppend(ids, id) {
  if (!ids.includes(id)) ids.push(id);
}

// 把 API 的一筆待辦併進記錄：回應有的欄位（含 null）取代舊值，沒有的欄位保留。
function todoStoreFill(row) {
  const id = Number(row.id);
  const merged = Object.assign({}, todoStore.records.get(id), row);
  for (const [field, value] of Object.entries(todoCompletedParts(row, merged))) {
    if (value === undefined) delete merged[field];
    else merged[field] = value;
  }
  todoStore.records.set(id, merged);
  return merged;
}

// todoStoreFill，並讓這筆出現在對應的清單：未完成的進未完成清單，已完成的進已完成清單。
function todoStoreSet(row) {
  const todo = todoStoreFill(row);
  if (todoIsActive(todo)) todoStoreAppend(todoStore.listedIds, todo.id);
  else if (todo.status === 'done') todoStoreAppend(todoStore.completedIds, todo.id);
  return todo;
}

function todoStoreReplaceListed(rows) {
  todoStore.listedIds = rows.map(row => todoStoreFill(row).id);
}

function todoStoreReplaceCompleted(rows) {
  todoStore.completedIds = rows.map(row => todoStoreFill(row).id);
}

// 月曆待辦項目的位置與期間 { kind, id, date, time, span_start, span_end, open_end, overdue_from, phase }；
// 沒有期間欄位的項目以 date 為期間。
function todoCalendarPosition(item) {
  const { kind, id, date, time, span_start, span_end, open_end, overdue_from, phase } = item;
  return {
    kind, id, date, time,
    span_start: span_start || date, span_end: span_end || date, open_end: !!open_end, overdue_from: overdue_from || null, phase: phase || 'due_only',
  };
}

// GET /api/calendar 的項目：待辦併進記錄（項目帶著待辦的全部欄位，title 是顯示用標題），只回傳位置與期間
// （todoCalendarPosition）；排程項目照舊。
function todoStoreFillCalendar(items) {
  return items.map(item => {
    if (item.kind !== 'todo') return item;
    const { kind, date, time, span_start, span_end, open_end, overdue_from, phase, ...todo } = item;
    todoStoreFill(todo);
    return todoCalendarPosition(item);
  });
}

function todoStoreForget(id) {
  const numeric = Number(id);
  todoStore.records.delete(numeric);
  todoStore.listedIds = todoStore.listedIds.filter(item => item !== numeric);
  todoStore.completedIds = todoStore.completedIds.filter(item => item !== numeric);
}

function todoStoreRecords(ids) {
  return ids.map(todoRecord).filter(Boolean);
}

// 清單 API 給的待辦，目前狀態不論。
function todoStoreListed() {
  return todoStoreRecords(todoStore.listedIds);
}

function todoStoreActive() {
  return todoStoreListed().filter(todoIsActive);
}

function todoStoreDueOn(date) {
  return todoStoreActive().filter(todo => todo.due_date === date);
}

function todoStoreCompletedOn(date) {
  return todoStoreRecords(todoStore.completedIds).filter(todo => todo.status === 'done' && todo.completed_date === date);
}
