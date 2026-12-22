// 建議的種類與記憶草稿預填：控制台與手機版共用，不讀頁面狀態。
function isInformationalAdvice(advice) {
  return advice.kind === 'fyi';
}

// 追蹤中的建議：擁有者在等對方，不算待處理，也不會過期。
function isTrackedAdvice(advice) {
  return advice.kind === 'track';
}

// 建議連著的待辦編號（字串）：todo_ids 優先；沒有時退回 todo_ref（一筆，可能帶 #）。
function adviceTodoIds(advice) {
  if (Array.isArray(advice.todo_ids) && advice.todo_ids.length) return advice.todo_ids.map(String);
  return advice.todo_ref ? [String(advice.todo_ref).replace(/^#/, '')] : [];
}

function adviceHasTodo(advice) {
  return adviceTodoIds(advice).length > 0;
}

// 連著的全部待辦，例如「T-12、T-15」。
function adviceTodoLabel(advice) {
  return adviceTodoIds(advice).map(id => formatEntityRef('todo', id)).join('、');
}

// 建議的三種類型，依類型選單的順序；沒有 kind 的建議是 action。
const ADVICE_KINDS = ['action', 'fyi', 'track'];

function adviceKindLabel(kind) {
  if (kind === 'fyi') return '知會';
  if (kind === 'track') return '追蹤';
  return '待辦';
}

// 類型選單列出的另外兩種類型。
function adviceOtherKinds(kind) {
  const current = ADVICE_KINDS.includes(kind) ? kind : 'action';
  return ADVICE_KINDS.filter(entry => entry !== current);
}

// YYYY-MM-DD 的 M/D。
function adviceDueLabel(day) {
  const [, month, date] = String(day).split('-').map(Number);
  return month + '/' + date;
}

// since（RFC3339）到 today（台灣時區的 YYYY-MM-DD）隔了幾個台灣日曆天；讀不懂時是 0。
function adviceWaitedDays(since, today = memoryToday()) {
  const start = parseYmd(scheduleTimeText(since, TAIWAN_TIMEZONE).slice(0, 10));
  const end = parseYmd(today);
  if (!start || !end) return 0;
  return Math.max(0, Math.round((Date.UTC(end.getFullYear(), end.getMonth(), end.getDate()) - Date.UTC(start.getFullYear(), start.getMonth(), start.getDate())) / 86400000));
}

// 追蹤中建議在清單的第二行：「等 <誰> · 期限 M/D」，沒有期限時是「等 <誰> · 已等 n 天」。
function adviceTrackingLine(advice, today = memoryToday()) {
  const tracking = advice.tracking || {};
  const who = '等 ' + (tracking.waiting_on || '對方');
  if (tracking.due_date) return who + ' · 期限 ' + adviceDueLabel(tracking.due_date);
  return who + ' · 已等 ' + adviceWaitedDays(tracking.since, today) + ' 天';
}

// 建議（或相關卡片）的顯示標題：標題，沒有就是摘要。
function adviceHeading(advice) {
  return advice.title || advice.summary || '';
}

// 採用提議後的顯示標題：提議帶標題就用它；原本以摘要當標題的建議跟著新摘要。
function adoptedAdviceTitle(advice, proposal) {
  if (proposal.title) return proposal.title;
  if (proposal.summary && (!advice.title || advice.title === advice.summary)) return proposal.summary;
  return advice.title;
}

// 沒有 memo 時以顯示標題（前 60 字）當標題、摘要加事實當內容預填。
function memoDraftOf(advice) {
  const memo = advice.memo;
  if (memo) return { title: memo.title || '', content: memo.content || '', tag: memo.tag || '', expires_at: memo.expires_at || '' };
  const facts = Array.isArray(advice.facts) ? advice.facts : [advice.facts];
  return {
    title: Array.from(adviceHeading(advice)).slice(0, 60).join(''),
    content: [advice.summary, ...facts].filter(Boolean).join('\n'),
    tag: advice.memo_tag || '',
    expires_at: '',
  };
}

// adviceGroups 把建議分成四組：待處理、追蹤中、已轉待辦、已過期。連著待辦的建議歸已轉待辦（追蹤中的也是）；
// 追蹤中與已轉待辦的建議不算待處理，也不會過期。
function adviceGroups(advice) {
  const own = advice.filter(entry => !adviceHasTodo(entry) && !isTrackedAdvice(entry));
  return {
    pending: own.filter(entry => !entry.expired),
    tracked: advice.filter(entry => !adviceHasTodo(entry) && isTrackedAdvice(entry)),
    withTodo: advice.filter(entry => adviceHasTodo(entry)),
    expired: own.filter(entry => entry.expired),
  };
}

// 自動代回過的建議掛的字樣，例如「已代回 2/3」。
function adviceAutoAskLabel(advice) {
  return '已代回 ' + advice.auto_ask_count + '/3';
}

// 討論裡的提議可改的欄位，依詳情頁的順序；list 欄位是字串陣列，text 把值換成比對與顯示用的文字。
const ADVICE_PROPOSAL_FIELDS = [
  { key: 'title', label: '標題' },
  { key: 'summary', label: '摘要' },
  { key: 'facts', label: '已知事實', list: true },
  { key: 'next_step', label: '下一步建議' },
  { key: 'questions', label: '待釐清問題', list: true },
  { key: 'reply_draft', label: '回覆草稿' },
  { key: 'memo', label: '記憶草稿', text: memo => (memo
    ? ['標題：' + (memo.title || '（無）'), '內容：' + memo.content, '標籤：' + (memo.tag || '（無）'), '有效期：' + (memo.expires_at || '永久')].join('\n')
    : '') },
  { key: 'kind', label: '卡片類型', text: kind => adviceKindLabel(kind) },
];

function adviceProposalText(field, value) {
  if (field.text) return field.text(value);
  return Array.isArray(value) ? value.join('\n') : (value || '');
}

// adviceProposalChanges 是提議裡和目前內容不同的欄位。
function adviceProposalChanges(proposal, current) {
  return ADVICE_PROPOSAL_FIELDS.filter(field => proposal[field.key] !== undefined && proposal[field.key] !== null
    && adviceProposalText(field, proposal[field.key]) !== adviceProposalText(field, current[field.key]));
}

// adviceTrackingRequest 把追蹤區的輸入（等誰、等什麼、期限）整理成 POST .../tracking 的本文；
// 等誰或等什麼空白時 error 是要顯示的文字，body 不送。
function adviceTrackingRequest({ waiting_on, waiting_for, due_date }) {
  const body = { waiting_on: String(waiting_on || '').trim(), waiting_for: String(waiting_for || '').trim(), due_date: due_date || null };
  if (!body.waiting_on) return { body, error: '等誰不可空白' };
  if (!body.waiting_for) return { body, error: '等什麼不可空白' };
  return { body, error: '' };
}

// 已記下的記憶的有效期字樣：永久、有效到 M/D 或 M/D 已過期。
function memoryExpiryLabel(row) {
  if (!row.expires_at) return '永久';
  return row.expired ? memoryDayLabel(row.expires_at) + ' 已過期' : '有效到 ' + memoryDayLabel(row.expires_at);
}

// 記下記憶的同時卡片被收進已處理時的提示。
function adviceMemoSavedNotice(memoryId) {
  return '已記下 ' + formatEntityRef('memory', memoryId) + ' · 卡片已收進已處理';
}
