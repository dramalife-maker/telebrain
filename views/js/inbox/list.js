let currentInboxData = null;
const inboxBusyItems = new Set();
let inboxDismissAllBusy = false;
let inboxKeepExpiredOpen = false;

// inboxDigestLines 是摘要時間的各行；沒有時間的那項不佔行。
function inboxDigestLines(lastUtc, nextUtc, tz) {
  const lines = [];
  for (const [title, utc] of [['上次摘要 ', lastUtc], ['下一次 ', nextUtc]]) {
    const text = utc ? scheduleTimeText(utc, tz) : '';
    if (!text) continue;
    const line = document.createElement('div');
    line.textContent = title + text;
    lines.push(line);
  }
  return lines;
}

function formatInboxSource(chatTitle, topicTitle, dateUtc, tz) {
  const parts = [];
  if (chatTitle) parts.push(chatTitle);
  if (topicTitle) parts.push(topicTitle);
  if (dateUtc) parts.push(scheduleTimeText(dateUtc, tz));
  return parts.join(' · ');
}

// partitionInbox 把清單分成五組。追蹤中的建議與加入待辦的建議（連著待辦的）各自成一組，不算待處理，也不會過期；連著待辦的追蹤建議歸已轉待辦。
function partitionInbox(data) {
  const candidates = (data && data.candidates) || [];
  const advice = (data && data.advice) || [];
  const own = advice.filter(a => !adviceHasTodo(a) && !isTrackedAdvice(a));
  return {
    activeCand: candidates.filter(c => !c.expired),
    activeAdv: own.filter(a => !a.expired),
    tracked: advice.filter(a => !adviceHasTodo(a) && isTrackedAdvice(a)),
    followed: advice.filter(a => adviceHasTodo(a)),
    expItems: [
      ...candidates.filter(c => c.expired).map(c => ({ ...c, kind: 'candidate' })),
      ...own.filter(a => a.expired).map(a => ({ ...a, kind: 'advice' })),
    ],
  };
}

function inboxSections({ activeCand, activeAdv, tracked, followed, expItems }) {
  return [
    ...activeCand.map(c => 'candidate-' + c.id),
    ...activeAdv.map(a => 'advice-' + a.id),
    ...tracked.map(a => 'advice-' + a.id),
    ...followed.map(a => 'advice-' + a.id),
    ...expItems.map(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id),
  ];
}

async function refreshInbox() {
  const notice = el('inbox-notice');
  if (notice) notice.hidden = true;
  let res;
  try {
    const response = await fetch('/api/inbox');
    if (!response.ok) throw new Error('HTTP ' + response.status);
    res = await response.json();
    if (!res || !res.ok) throw new Error('無法讀取');
  } catch (err) {
    throw err;
  }

  currentInboxData = res;
  if (res.enabled === false) {
    updateInboxBadge(0);
    const digestEl = el('inbox-digest-line');
    if (digestEl) digestEl.textContent = '';
    const listEl = el('inbox-list-items');
    if (listEl) listEl.replaceChildren();
    renderInboxDisabled();
    return;
  }

  updateInboxBadge(res.pending_count || 0);

  const tz = TAIWAN_TIMEZONE;
  const digestEl = el('inbox-digest-line');
  if (digestEl) digestEl.replaceChildren(...inboxDigestLines(res.last_digest_at, res.next_digest_at, tz));

  const groups = partitionInbox(res);
  const allSections = inboxSections(groups);
  if (allSections.length === 0) {
    renderEmptyList();
    renderInboxAllDone(res.next_digest_at, tz);
    selectedInboxSection = null;
    writeView();
    return;
  }

  let selected = selectedInboxSection;
  if (!selected || !allSections.includes(selected)) {
    selected = allSections[0];
    selectedInboxSection = selected;
    writeView();
  }

  renderInboxList(groups, selected, tz);
  renderInboxDetail(selected);
}

function renderEmptyList() {
  const container = el('inbox-list-items');
  if (!container) return;
  container.replaceChildren();

  const cHead = document.createElement('div');
  cHead.className = 'inbox-group-header';
  cHead.id = 'inbox-group-candidates-title';
  cHead.textContent = '待確認 0';
  const cEmpty = document.createElement('p');
  cEmpty.className = 'inbox-group-empty';
  cEmpty.textContent = '沒有待確認的候選。';

  const aHead = document.createElement('div');
  aHead.className = 'inbox-group-header';
  aHead.id = 'inbox-group-advice-title';
  aHead.textContent = '建議 0';
  const aEmpty = document.createElement('p');
  aEmpty.className = 'inbox-group-empty';
  aEmpty.textContent = '目前沒有建議。';

  container.append(cHead, cEmpty, aHead, aEmpty);
}

function renderInboxDisabled() {
  const detail = el('inbox-detail');
  if (!detail) return;
  detail.replaceChildren();

  const wrap = document.createElement('div');
  wrap.className = 'inbox-empty-wrap';

  const h2 = document.createElement('h2');
  h2.className = 'inbox-empty-title';
  h2.textContent = '收件匣尚未啟用';

  const p = document.createElement('p');
  p.className = 'inbox-empty-desc';
  p.textContent = '可在 ';

  const a = document.createElement('a');
  a.href = '?view=settings&section=inbox';
  a.className = 'inbox-settings-link';
  a.textContent = '設定 › 收件匣規則';
  a.addEventListener('click', e => {
    e.preventDefault();
    showTool('settings', 'inbox');
  });

  p.appendChild(a);
  p.appendChild(document.createTextNode(' 啟用收件匣。'));
  wrap.append(h2, p);
  detail.appendChild(wrap);
}

function renderInboxAllDone(nextDigestUtc, tz) {
  const detail = el('inbox-detail');
  if (!detail) return;
  detail.replaceChildren();

  const wrap = document.createElement('div');
  wrap.className = 'inbox-empty-wrap';

  const h2 = document.createElement('h2');
  h2.className = 'inbox-empty-title';
  h2.textContent = '都處理完了';

  const p = document.createElement('p');
  p.className = 'inbox-empty-desc';
  const nextText = nextDigestUtc ? scheduleTimeText(nextDigestUtc, tz) : '';
  p.textContent = (nextText ? '下一次摘要在 ' + nextText + '。' : '') + '有新的候選或建議會出現在這裡，也會在 Telegram 通知你。';

  wrap.append(h2, p);
  detail.appendChild(wrap);
}

function createInboxItemButton(sec, title, source, isSelected, isBusy) {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'inbox-item';
  btn.dataset.section = sec;
  btn.setAttribute('aria-current', isSelected ? 'true' : 'false');

  const titleRow = document.createElement('span');
  titleRow.className = 'inbox-item-title-row';

  const titleSpan = document.createElement('span');
  titleSpan.className = 'inbox-item-title';
  titleSpan.textContent = title;
  titleRow.appendChild(titleSpan);

  if (isBusy) {
    const spinner = document.createElement('span');
    spinner.className = 'spin';
    spinner.setAttribute('aria-hidden', 'true');
    titleRow.appendChild(spinner);
  }

  const sourceSpan = document.createElement('span');
  sourceSpan.className = 'inbox-item-source';
  sourceSpan.textContent = source;

  btn.append(titleRow, sourceSpan);

  btn.addEventListener('click', () => {
    if (selectedInboxSection === sec) {
      if (typeof drilldownOpen === 'function') drilldownOpen('inbox', btn);
      return;
    }
    selectedInboxSection = sec;
    for (const other of document.querySelectorAll('#inbox-list-items button.inbox-item')) {
      other.setAttribute('aria-current', other.dataset.section === sec ? 'true' : 'false');
    }
    renderInboxDetail(sec);
    writeView();
    if (typeof drilldownOpen === 'function') drilldownOpen('inbox', btn);
  });

  return btn;
}

// 等擁有者確認的建議在來源下面多一行。
function markWaitingItem(button, advice) {
  if (!advice.awaiting_owner) return button;
  const label = document.createElement('span');
  label.className = 'inbox-item-waiting';
  label.textContent = ADVICE_WAITING_LABEL;
  button.appendChild(label);
  return button;
}

// 知會與追蹤建議在標題旁標類型；待辦建議不標。
function markKindItem(button, advice) {
  if (!isInformationalAdvice(advice) && !isTrackedAdvice(advice)) return button;
  const label = document.createElement('span');
  label.className = 'inbox-kind inbox-kind-' + advice.kind;
  label.textContent = adviceKindLabel(advice.kind);
  button.querySelector('.inbox-item-title-row').appendChild(label);
  return button;
}

// 追蹤中建議的第二行：等誰與期限或已等幾天，來源移到下一行。
function markTrackingItem(button, advice) {
  const line = document.createElement('span');
  line.className = 'inbox-item-tracking';
  line.textContent = adviceTrackingLine(advice);
  button.querySelector('.inbox-item-source').before(line);
  return button;
}

function renderInboxList({ activeCand, activeAdv, tracked, followed, expItems }, selected, tz) {
  const isSelectedExpired = expItems.some(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id === selected);
  const container = el('inbox-list-items');
  if (!container) return;
  container.replaceChildren();

  // 1. 待確認
  const cHead = document.createElement('div');
  cHead.className = 'inbox-group-header';
  cHead.id = 'inbox-group-candidates-title';
  cHead.textContent = '待確認 ' + activeCand.length;
  container.appendChild(cHead);

  if (activeCand.length === 0) {
    const emptyP = document.createElement('p');
    emptyP.className = 'inbox-group-empty';
    emptyP.textContent = '沒有待確認的候選。';
    container.appendChild(emptyP);
  } else {
    for (const c of activeCand) {
      const sec = 'candidate-' + c.id;
      const src = formatInboxSource(c.chat_title, c.thread_title, c.message_date, tz);
      const busy = inboxBusyItems.has(c.id);
      container.appendChild(createInboxItemButton(sec, c.label, src, selected === sec, busy));
    }
  }

  // 2. 建議
  const aHead = document.createElement('div');
  aHead.className = 'inbox-group-header';
  aHead.id = 'inbox-group-advice-title';
  aHead.textContent = '建議 ' + activeAdv.length;
  container.appendChild(aHead);

  if (activeAdv.length === 0) {
    const emptyP = document.createElement('p');
    emptyP.className = 'inbox-group-empty';
    emptyP.textContent = '目前沒有建議。';
    container.appendChild(emptyP);
  } else {
    for (const a of activeAdv) {
      const sec = 'advice-' + a.id;
      const src = formatInboxSource(a.chat_title, a.thread_title, a.sent_at, tz);
      const title = formatEntityRef('advice', a.id) + ' ' + adviceHeading(a);
      container.appendChild(markWaitingItem(markKindItem(createInboxItemButton(sec, title, src, selected === sec, false), a), a));
    }
  }

  // 3. 追蹤中；沒有時不顯示。
  if (tracked.length > 0) {
    const head = document.createElement('div');
    head.className = 'inbox-group-header';
    head.id = 'inbox-group-tracked-title';
    head.textContent = '追蹤中 ' + tracked.length;
    container.appendChild(head);
    for (const a of tracked) {
      const sec = 'advice-' + a.id;
      const src = formatInboxSource(a.chat_title, a.thread_title, a.sent_at, tz);
      const item = createInboxItemButton(sec, formatEntityRef('advice', a.id) + ' ' + adviceHeading(a), src, selected === sec, false);
      container.appendChild(markWaitingItem(markTrackingItem(markKindItem(item, a), a), a));
    }
  }

  // 4. 已轉待辦；沒有時不顯示。
  if (followed.length > 0) {
    const head = document.createElement('div');
    head.className = 'inbox-group-header';
    head.id = 'inbox-group-followed-title';
    head.textContent = '已轉待辦 ' + followed.length;
    container.appendChild(head);
    for (const a of followed) {
      const sec = 'advice-' + a.id;
      const src = formatInboxSource(a.chat_title, a.thread_title, a.sent_at, tz);
      const item = createInboxItemButton(sec, formatEntityRef('advice', a.id) + ' ' + adviceHeading(a), src, selected === sec, false);
      const todo = document.createElement('span');
      todo.className = 'inbox-item-todo';
      todo.textContent = adviceTodoLabel(a);
      item.querySelector('.inbox-item-title-row').appendChild(todo);
      container.appendChild(markKindItem(item, a));
    }
  }

  // 5. 原生 details 的已過期分組；沒有過期項目時不顯示。
  if (expItems.length === 0) return;
  const details = document.createElement('details');
  details.id = 'inbox-expired-details';
  details.className = 'inbox-expired-group';
  if (isSelectedExpired || inboxKeepExpiredOpen) details.open = true;

  const summary = document.createElement('summary');
  summary.className = 'inbox-expired-summary';
  summary.append(iconSvg('chevron-right'), '已過期 ' + expItems.length + ' · 不計入待處理');
  details.appendChild(summary);

  const actions = document.createElement('div');
  actions.className = 'inbox-expired-actions';
  const dismissAll = document.createElement('button');
  dismissAll.type = 'button';
  dismissAll.id = 'inbox-expired-dismiss-all';
  dismissAll.className = 'inbox-btn-secondary inbox-expired-dismiss-all';
  decorateButton(dismissAll, { icon: 'x', label: '全部略過' });
  dismissAll.dataset.tipAlign = 'start';
  dismissAll.disabled = inboxDismissAllBusy;
  dismissAll.addEventListener('click', () => confirmDismissAllExpired());
  actions.appendChild(dismissAll);
  details.appendChild(actions);

  const expList = document.createElement('div');
  expList.className = 'inbox-expired-list';
  for (const x of expItems) {
    const isCand = x.kind === 'candidate';
    const sec = (isCand ? 'candidate-' : 'advice-') + x.id;
    const title = isCand ? x.label : formatEntityRef('advice', x.id) + ' ' + adviceHeading(x);
    const src = formatInboxSource(x.chat_title, x.thread_title, isCand ? x.message_date : x.sent_at, tz);
    const busy = isCand && inboxBusyItems.has(x.id);
    const item = createInboxItemButton(sec, title, src, selected === sec, busy);
    expList.appendChild(isCand ? item : markWaitingItem(markKindItem(item, x), x));
  }

  details.appendChild(expList);
  container.appendChild(details);
}

// 依 currentInboxData 與目前選取重畫清單，不重畫右欄詳情。
function rerenderInboxList() {
  renderInboxList(partitionInbox(currentInboxData), selectedInboxSection, TAIWAN_TIMEZONE);
}

// 暫時的 renderInboxDetail 樁函式，後續由 detail.js 覆寫
if (typeof renderInboxDetail !== 'function') {
  window.renderInboxDetail = function(section) {
    const detail = el('inbox-detail');
    if (!detail) return;
    if (!currentInboxData) return;
    const candidates = currentInboxData.candidates || [];
    const advice = currentInboxData.advice || [];
    if (section && section.startsWith('candidate-')) {
      const id = parseInt(section.slice('candidate-'.length), 10);
      const c = candidates.find(item => item.id === id);
      if (c) {
        detail.textContent = c.label;
        return;
      }
    }
    if (section && section.startsWith('advice-')) {
      const id = parseInt(section.slice('advice-'.length), 10);
      const a = advice.find(item => item.id === id);
      if (a) {
        detail.textContent = formatEntityRef('advice', a.id) + ' ' + adviceHeading(a);
        return;
      }
    }
  };
}
