let currentInboxData = null;
const inboxBusyItems = new Set();
let inboxDismissAllBusy = false;
let inboxKeepExpiredOpen = false;

function inboxTimezone() {
  return (savedConfig && savedConfig.scheduler && savedConfig.scheduler.timezone) || 'Asia/Taipei';
}

function formatInboxDigestLine(lastUtc, nextUtc, tz) {
  const lastText = lastUtc ? scheduleTimeText(lastUtc, tz) : '';
  const nextText = nextUtc ? scheduleTimeText(nextUtc, tz) : '';
  if (lastText && nextText) return '上次摘要 ' + lastText + ' · 下一次 ' + nextText;
  if (lastText) return '上次摘要 ' + lastText;
  if (nextText) return '下一次 ' + nextText;
  return '';
}

function formatInboxSource(chatTitle, topicTitle, dateUtc, tz) {
  const parts = [];
  if (chatTitle) parts.push(chatTitle);
  if (topicTitle) parts.push(topicTitle);
  if (dateUtc) parts.push(scheduleTimeText(dateUtc, tz));
  return parts.join(' · ');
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

  const tz = inboxTimezone();
  const digestEl = el('inbox-digest-line');
  if (digestEl) digestEl.textContent = formatInboxDigestLine(res.last_digest_at, res.next_digest_at, tz);

  const candidates = res.candidates || [];
  const advice = res.advice || [];

  const activeCand = candidates.filter(c => !c.expired);
  const activeAdv = advice.filter(a => !a.expired);
  const expItems = [
    ...candidates.filter(c => c.expired).map(c => ({ ...c, kind: 'candidate' })),
    ...advice.filter(a => a.expired).map(a => ({ ...a, kind: 'advice' })),
  ];

  const totalCount = activeCand.length + activeAdv.length + expItems.length;
  if (totalCount === 0) {
    renderEmptyList(activeCand.length, activeAdv.length);
    renderInboxAllDone(res.next_digest_at, tz);
    selectedInboxSection = null;
    writeView();
    return;
  }

  const allSections = [
    ...activeCand.map(c => 'candidate-' + c.id),
    ...activeAdv.map(a => 'advice-' + a.id),
    ...expItems.map(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id),
  ];

  let selected = selectedInboxSection;
  if (!selected || !allSections.includes(selected)) {
    selected = allSections[0];
    selectedInboxSection = selected;
    writeView();
  }

  const isSelectedExpired = expItems.some(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id === selected);

  renderInboxList(activeCand, activeAdv, expItems, selected, isSelectedExpired, tz);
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

function renderInboxList(activeCand, activeAdv, expItems, selected, isSelectedExpired, tz) {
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
      const title = '#' + a.id + ' ' + (a.summary || '');
      container.appendChild(createInboxItemButton(sec, title, src, selected === sec, false));
    }
  }

  // 3. 原生 details 的已過期分組；沒有過期項目時不顯示。
  if (expItems.length === 0) return;
  const details = document.createElement('details');
  details.id = 'inbox-expired-details';
  details.className = 'inbox-expired-group';
  if (isSelectedExpired || inboxKeepExpiredOpen) details.open = true;

  const summary = document.createElement('summary');
  summary.className = 'inbox-expired-summary';
  summary.textContent = '已過期 ' + expItems.length + ' · 不計入待處理';
  details.appendChild(summary);

  const actions = document.createElement('div');
  actions.className = 'inbox-expired-actions';
  const dismissAll = document.createElement('button');
  dismissAll.type = 'button';
  dismissAll.id = 'inbox-expired-dismiss-all';
  dismissAll.className = 'inbox-btn-secondary inbox-expired-dismiss-all';
  dismissAll.textContent = '全部略過';
  dismissAll.disabled = inboxDismissAllBusy;
  dismissAll.addEventListener('click', () => confirmDismissAllExpired());
  actions.appendChild(dismissAll);
  details.appendChild(actions);

  const expList = document.createElement('div');
  expList.className = 'inbox-expired-list';
  for (const x of expItems) {
    const isCand = x.kind === 'candidate';
    const sec = (isCand ? 'candidate-' : 'advice-') + x.id;
    const title = isCand ? x.label : '#' + x.id + ' ' + (x.summary || '');
    const src = formatInboxSource(x.chat_title, x.thread_title, isCand ? x.message_date : x.sent_at, tz);
    const busy = isCand && inboxBusyItems.has(x.id);
    expList.appendChild(createInboxItemButton(sec, title, src, selected === sec, busy));
  }

  details.appendChild(expList);
  container.appendChild(details);
}

// 依 currentInboxData 與目前選取重畫清單，不重畫右欄詳情。
function rerenderInboxList() {
  const candidates = (currentInboxData && currentInboxData.candidates) || [];
  const advice = (currentInboxData && currentInboxData.advice) || [];
  const expItems = [
    ...candidates.filter(c => c.expired).map(c => ({ ...c, kind: 'candidate' })),
    ...advice.filter(a => a.expired).map(a => ({ ...a, kind: 'advice' })),
  ];
  const selected = selectedInboxSection;
  const isSelectedExpired = expItems.some(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id === selected);
  renderInboxList(
    candidates.filter(c => !c.expired),
    advice.filter(a => !a.expired),
    expItems,
    selected,
    isSelectedExpired,
    inboxTimezone()
  );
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
        detail.textContent = '#' + a.id + ' ' + (a.summary || '');
        return;
      }
    }
  };
}
