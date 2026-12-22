// 收件匣頁籤與建議詳情頁。討論面板在 thread.js；知會／待辦／追蹤類型、記憶草稿預填與草稿差異來自 shared/。
const miniInbox = {
  data: null,
  current: null,
  threadData: null,
  related: null,
  // 建議 id → 圖片的 blob: 網址；詳情關閉時全部釋放
  photos: new Map(),
  memoStates: new Map(),
  // 已記下的記憶全文：記憶 id → GET /memories 的一列；null 是讀過但已不存在（被刪除），沒有這個 id 是還沒讀到
  savedRows: new Map(),
  busy: new Set(),
  // 正在擬催促草稿的建議 id
  nudging: new Set(),
  // 建議 id → 擬好的催促草稿 { text, refusal }；送出面板關掉後可從追蹤卡再打開
  nudgeDrafts: new Map(),
  closeDetail: null,
};

function miniAdviceList() {
  return (miniInbox.data && miniInbox.data.advice) || [];
}

// miniInboxGroups 是清單有內容的組，依待處理、追蹤中、已轉待辦、已過期的順序。
function miniInboxGroups(advice) {
  const groups = adviceGroups(advice);
  return [
    { name: '待處理', items: groups.pending },
    { name: '追蹤中', items: groups.tracked },
    { name: '已轉待辦', items: groups.withTodo },
    { name: '已過期', items: groups.expired },
  ].filter(group => group.items.length > 0);
}

function miniAdviceSource(advice) {
  const parts = [advice.chat_title];
  if (advice.thread_title) parts.push(advice.thread_title);
  if (advice.sent_at) parts.push(scheduleTimeText(advice.sent_at, TAIWAN_TIMEZONE).slice(5));
  return parts.filter(Boolean).join(' · ');
}

// 類型標籤的樣式：知會 fyi、追蹤 track、待辦 todo。
function miniKindClass(advice) {
  if (isInformationalAdvice(advice)) return 'fyi';
  return isTrackedAdvice(advice) ? 'track' : 'todo';
}

function miniKindPill(advice) {
  return makeEl('span', 'pill ' + miniKindClass(advice), adviceKindLabel(advice.kind));
}

function miniInboxBadge(count) {
  const tab = document.querySelector('.tabs [data-tab="inbox"]');
  let badge = tab.querySelector('.badge');
  if (!count) {
    if (badge) badge.remove();
    return;
  }
  if (!badge) {
    badge = makeEl('span', 'badge');
    tab.appendChild(badge);
  }
  badge.textContent = String(count);
}

async function miniInboxLoad() {
  const data = await miniApi('GET', '/inbox');
  miniInbox.data = data;
  miniInboxBadge(data.enabled === false ? 0 : data.pending_count || 0);
}

async function miniInboxShow() {
  try {
    await miniInboxLoad();
  } catch (error) {
    miniError(error);
  }
  miniRenderInboxList();
  if (miniInbox.current) {
    const fresh = miniAdviceList().find(entry => entry.id === miniInbox.current.id);
    if (fresh) miniInbox.current = fresh;
    miniRenderDetail();
  }
}

function miniRenderInboxList() {
  const body = document.getElementById('mini-body');
  if (!miniInbox.data) {
    body.replaceChildren(makeEl('p', 'empty', '無法讀取收件匣'));
    return;
  }
  if (miniInbox.data.enabled === false) {
    body.replaceChildren(makeEl('p', 'empty', '收件匣沒有開啟'));
    return;
  }
  const groups = miniInboxGroups(miniAdviceList());
  if (groups.length === 0) {
    body.replaceChildren(makeEl('p', 'empty', '目前沒有建議'));
    return;
  }
  const nodes = [];
  for (const group of groups) {
    nodes.push(makeEl('div', 'sec-title', group.name + ' · ' + group.items.length));
    const list = makeEl('div', 'group');
    for (const advice of group.items) {
      const row = makeEl('div', 'row tap' + (advice.expired ? ' old' : ''));
      row.tabIndex = 0;
      row.setAttribute('role', 'button');
      row.dataset.id = String(advice.id);
      const text = makeEl('div', 't');
      text.appendChild(makeEl('div', 'ttl', adviceHeading(advice) || '建議 ' + formatEntityRef('advice', advice.id)));
      if (isTrackedAdvice(advice) && !adviceHasTodo(advice)) text.appendChild(makeEl('div', 'sub track', adviceTrackingLine(advice)));
      text.appendChild(makeEl('div', 'sub', miniAdviceSource(advice)));
      if (advice.awaiting_owner) text.append(makeEl('div', 'waiting', ADVICE_WAITING_LABEL));
      row.append(text, adviceHasTodo(advice) ? makeEl('span', 'pill todo', adviceTodoLabel(advice)) : miniKindPill(advice));
      const open = () => miniInboxOpen(advice.id);
      row.addEventListener('click', open);
      row.addEventListener('keydown', event => { if (event.key === 'Enter') open(); });
      list.appendChild(row);
    }
    nodes.push(list);
  }
  body.replaceChildren(...nodes);
}

// 詳情頁 ----------------------------------------------------------------

function miniMemoState(advice) {
  const source = JSON.stringify(advice.memo || null);
  let state = miniInbox.memoStates.get(advice.id);
  if (!state || state.source !== source) {
    state = { source, draft: memoDraftOf(advice), open: false, replaceId: null, saving: false, error: '' };
    miniInbox.memoStates.set(advice.id, state);
  }
  return state;
}

async function miniInboxOpen(id) {
  let advice = miniAdviceList().find(entry => entry.id === id);
  if (!advice && !miniInbox.data) {
    try {
      await miniInboxLoad();
    } catch (error) {
      miniError(error);
      return;
    }
    advice = miniAdviceList().find(entry => entry.id === id);
  }
  if (!advice) {
    miniToast('找不到這則建議', null, true);
    miniSetHash('inbox');
    return;
  }
  const isSwitch = !!miniInbox.current;
  miniInbox.current = advice;
  miniInbox.threadData = null;
  miniInbox.related = null;
  const page = document.getElementById('mini-detail');
  page.hidden = false;
  if (!isSwitch) {
    miniInbox.closeDetail = miniInboxClose;
    miniPushLayer(miniInbox.closeDetail);
  }
  miniSetHash('inbox/' + id);
  miniRenderDetail();
  miniLoadPhotos(advice);
  miniLoadDetailThread(advice);
  miniLoadRelated(advice);
  miniLoadSavedMemories(advice);
}

function miniInboxClose() {
  if (!miniInbox.current) return;
  miniDropLayer(miniInbox.closeDetail);
  miniInbox.current = null;
  miniInbox.closeDetail = null;
  for (const urls of miniInbox.photos.values()) for (const url of urls) URL.revokeObjectURL(url);
  miniInbox.photos.clear();
  const page = document.getElementById('mini-detail');
  page.hidden = true;
  page.replaceChildren();
  miniSetHash('inbox');
  miniInboxShow();
}

function miniSection(title, text) {
  const card = makeEl('div', 'card');
  card.append(makeEl('h4', null, title), makeEl('p', null, text));
  return card;
}

function miniDetailHead(advice) {
  const back = miniButton('收件匣', 'back', miniInboxClose);
  back.prepend(iconSvg('chevron-left'));
  const card = makeEl('div', 'card');
  const meta = makeEl('div', 'meta');
  const kind = miniButton(adviceKindLabel(advice.kind) + ' ⇄', 'pill ' + miniKindClass(advice), () => miniKindSheet(advice));
  kind.id = 'mini-kind';
  kind.setAttribute('aria-haspopup', 'dialog');
  kind.setAttribute('aria-label', '類型是' + adviceKindLabel(advice.kind) + '，點一下改成' + adviceOtherKinds(advice.kind).map(adviceKindLabel).join('或'));
  const asked = advice.auto_ask_count > 0 ? [makeEl('span', 'pill asked', adviceAutoAskLabel(advice))] : [];
  const waiting = advice.awaiting_owner ? [makeEl('span', 'pill waiting', ADVICE_WAITING_LABEL)] : [];
  meta.append(kind, ...asked, ...waiting, makeEl('span', null, miniAdviceSource(advice)));
  card.append(meta, makeEl('h2', null, adviceHeading(advice) || '建議 ' + formatEntityRef('advice', advice.id)));
  // 有自己的標題時，摘要放在內文
  if (advice.summary && advice.summary !== adviceHeading(advice)) card.appendChild(makeEl('p', 'summary', advice.summary));
  const facts = Array.isArray(advice.facts) ? advice.facts : advice.facts ? [advice.facts] : [];
  if (facts.length > 0) card.append(makeEl('h4', null, '事實'), makeEl('p', null, facts.join('\n')));
  const sparse = isInformationalAdvice(advice) || !advice.next_step;
  if (!sparse) card.append(makeEl('h4', null, '下一步建議'), makeEl('p', null, advice.next_step));
  const questions = advice.questions || [];
  if (questions.length > 0) {
    card.appendChild(makeEl('h4', null, '待釐清問題 · ' + questions.length));
    const list = makeEl('ol', 'questions');
    const send = miniSendTarget();
    const answers = miniInbox.threadData && miniInbox.threadData.answers;
    questions.forEach((question, index) => {
      const item = makeEl('li', null, question);
      if (send && !adviceQuestionAnswered(answers, index)) item.appendChild(miniAskButton(advice, index, question, send));
      list.appendChild(item);
    });
    card.appendChild(list);
  }
  return [back, card];
}

function miniReplyDraft(advice) {
  const draft = advice.reply_draft || '';
  const sparse = isInformationalAdvice(advice) || !advice.next_step;
  if (!draft && sparse) return null;
  const card = makeEl('div', 'card');
  const head = makeEl('div', 'draft-head');
  head.appendChild(makeEl('h4', null, '回覆草稿'));
  const copy = miniButton('複製草稿', 'copy', async () => {
    try {
      await navigator.clipboard.writeText(draft);
      copy.textContent = '已複製';
    } catch (_) {
      copy.textContent = '無法複製，請長按選取';
    }
  });
  copy.prepend(iconSvg('copy'));
  const actions = makeEl('div', 'draft-actions');
  actions.appendChild(copy);
  const send = miniSendTarget();
  const sending = send && draft.trim() ? miniDraftSendControls(advice, draft, send) : null;
  if (sending) actions.appendChild(sending.button);
  head.appendChild(actions);
  const body = makeEl('p', 'draft');
  for (const part of draft.split(/(\[請填入[^\]]*\])/g)) {
    if (!part) continue;
    if (/^\[請填入[^\]]*\]$/.test(part)) body.appendChild(makeEl('mark', null, part));
    else body.appendChild(document.createTextNode(part));
  }
  card.append(head, body);
  if (sending && sending.hint) card.appendChild(sending.hint);
  return card;
}

function miniProposalBox(advice) {
  const proposal = miniInbox.threadData && miniInbox.threadData.proposal;
  if (!proposal) return null;
  const current = { ...advice, reply_draft: (miniInbox.threadData && miniInbox.threadData.reply_draft) || advice.reply_draft };
  const changes = adviceProposalChanges(proposal, current);
  if (changes.length === 0) return null;
  const box = makeEl('section', 'card proposal');
  box.id = 'mini-proposal';
  box.appendChild(makeEl('h4', null, '助理提議的更新'));
  if (proposal.stale) box.appendChild(makeEl('p', 'note', '建議已有新進展，這份提議是在更新前提出的'));
  for (const field of changes) {
    const oldText = adviceProposalText(field, current[field.key]);
    const newText = adviceProposalText(field, proposal[field.key]);
    box.append(makeEl('div', 'plabel', field.label), makeEl('p', 'pold', oldText || '（無）'));
    const body = makeEl('p', 'pnew');
    if (field.key === 'reply_draft') {
      for (const token of diffDraftProposal(oldText, newText).tokens) {
        if (token.type === 'added') body.appendChild(makeEl('mark', null, token.text));
        else body.appendChild(document.createTextNode(token.text));
      }
    } else {
      body.textContent = newText || '（無）';
    }
    box.appendChild(body);
  }
  const error = makeEl('p', 'form-error');
  error.hidden = true;
  const adopt = miniButton('採用提議', 'full');
  const keep = miniButton('保留原本', 'full quiet');
  const decide = async (action, done) => {
    adopt.disabled = true;
    keep.disabled = true;
    try {
      await miniApi('POST', '/inbox/advice/' + advice.id + '/proposal/' + action);
    } catch (failure) {
      error.textContent = failure.message;
      error.hidden = false;
      adopt.disabled = false;
      keep.disabled = false;
      return;
    }
    done();
  };
  adopt.addEventListener('click', () => decide('adopt', () => {
    const title = adoptedAdviceTitle(advice, proposal);
    for (const field of changes) advice[field.key] = proposal[field.key];
    advice.title = title;
    miniInbox.threadData = { ...miniInbox.threadData, proposal: null };
    miniInbox.memoStates.delete(advice.id);
    miniHaptic();
    miniToast('已採用提議');
    miniRenderDetail();
  }));
  keep.addEventListener('click', () => decide('discard', () => {
    miniInbox.threadData = { ...miniInbox.threadData, proposal: null };
    miniRenderDetail();
  }));
  box.append(error, adopt, keep);
  return box;
}

function miniOwnMemoryIds(advice) {
  return new Set((advice.memories || []).map(memory => memory.id));
}

// miniSimilarChoices 是記憶草稿旁的新增／取代單選；這則建議自己存過的記憶不列。
function miniSimilarChoices(advice, state) {
  const own = miniOwnMemoryIds(advice);
  const related = ((miniInbox.related && miniInbox.related.memories) || []).filter(memory => !own.has(memory.id));
  if (related.length === 0) return null;
  const choices = makeEl('fieldset', 'sim');
  choices.appendChild(makeEl('legend', null, '相似的記憶'));
  const options = [[null, '新增一筆'], ...related.map(memory => [memory.id, '取代 ' + formatEntityRef('memory', memory.id) + ' ' + memory.display_title + (memory.expired ? '（已過期）' : '')])];
  for (const [value, label] of options) {
    const row = makeEl('label');
    const radio = makeEl('input');
    radio.type = 'radio';
    radio.name = 'mini-memo-replace';
    radio.checked = state.replaceId === value;
    radio.addEventListener('change', () => { state.replaceId = value; });
    row.append(radio, makeEl('span', null, label));
    choices.appendChild(row);
  }
  return choices;
}

// miniSavedCard 是一筆已記下的記憶：實際存進去的標題、內容、標籤與有效期；isLast 的那張帶「再記一筆」。
function miniSavedCard(advice, memory, isLast) {
  const row = miniInbox.savedRows.get(memory.id);
  const card = makeEl('div', 'saved');
  card.dataset.id = String(memory.id);
  const head = makeEl('div', 'hd');
  head.appendChild(iconSvg('check'));
  head.appendChild(document.createTextNode(row === null ? '已記下 ' + formatEntityRef('memory', memory.id) + '（這筆記憶已刪除）' : '已記下 ' + formatEntityRef('memory', memory.id)));
  card.appendChild(head);
  if (row !== null) card.appendChild(makeEl('div', 'mt', row ? row.title || row.display_title : memory.display_title));
  if (row) card.appendChild(makeEl('p', 'mc', row.content || ''));
  const foot = makeEl('div', 'foot');
  const chips = makeEl('div', 'chips');
  if (row && row.tag) chips.appendChild(makeEl('span', 'chip', '# ' + row.tag));
  if (row) chips.appendChild(makeEl('span', 'chip' + (row.expired ? ' exp' : ''), memoryExpiryLabel(row)));
  foot.appendChild(chips);
  if (isLast) {
    const more = miniButton('再記一筆', 'more', () => miniMemoSheet(advice, true));
    more.id = 'mini-memo-more';
    more.prepend(iconSvg('plus'));
    foot.appendChild(more);
  }
  card.appendChild(foot);
  return card;
}

// miniMemoCards 是詳情裡的記憶區：記下過就是每筆一張綠色「已記下」卡（依 id），否則是紫色草稿卡。
function miniMemoCards(advice) {
  const saved = advice.memories || [];
  if (saved.length > 0) {
    const memories = [...saved].sort((a, b) => a.id - b.id);
    return memories.map((memory, index) => miniSavedCard(advice, memory, index === memories.length - 1));
  }
  // 追蹤中的建議沒有「記下來」，草稿卡不畫
  if (isTrackedAdvice(advice)) return [];
  const card = miniMemoCard(advice);
  return card ? [card] : [];
}

function miniMemoCard(advice) {
  const state = miniMemoState(advice);
  if (!advice.memo && !state.open) return null;
  const card = makeEl('div', 'memo');
  card.id = 'mini-memo';
  const head = makeEl('div', 'hd');
  head.appendChild(iconSvg('bookmark'));
  head.appendChild(document.createTextNode('記憶草稿'));
  const edit = miniButton('', 'ed', () => miniMemoSheet(advice, false));
  edit.setAttribute('aria-label', '編輯記憶草稿');
  edit.appendChild(iconSvg('pencil'));
  head.appendChild(edit);
  const draft = state.draft;
  const chips = makeEl('div', 'chips');
  if (draft.tag) chips.appendChild(makeEl('span', 'chip', '# ' + draft.tag));
  chips.appendChild(makeEl('span', 'chip' + (draft.expires_at ? ' exp' : ''), draft.expires_at ? '有效到 ' + memoryDayLabel(draft.expires_at) : '永久'));
  card.append(head, makeEl('div', 'mt', draft.title), makeEl('p', 'mc', draft.content), chips);
  const choices = miniSimilarChoices(advice, state);
  if (choices) card.appendChild(choices);
  card.appendChild(makeEl('p', 'note', '內容來自收件匣，存之前請確認'));
  if (state.error) {
    const error = makeEl('p', 'form-error', state.error);
    error.setAttribute('role', 'alert');
    card.appendChild(error);
  }
  return card;
}
function miniRelatedCard() {
  const related = miniInbox.related;
  if (!related) return null;
  const total = related.memories.length + related.advice.length;
  if (total === 0) return null;
  const card = makeEl('div', 'card rel');
  card.id = 'mini-related';
  card.appendChild(makeEl('h4', null, '相關 · ' + total));
  const add = (kind, isMemory, title, reason, isOld, activate) => {
    const item = miniButton('', 'ritem' + (isOld ? ' old' : ''));
    item.append(makeEl('span', 'k' + (isMemory ? ' m' : ''), kind), makeEl('span', 'rt', title), makeEl('span', 'r', reason));
    const peek = makeEl('p', 'peek');
    peek.hidden = true;
    item.addEventListener('click', () => activate(peek));
    card.append(item, peek);
  };
  const toggle = async (peek, read) => {
    if (!peek.hidden) {
      peek.hidden = true;
      return;
    }
    peek.textContent = await read();
    peek.hidden = false;
  };
  for (const memory of related.memories) {
    add('記憶', true, formatEntityRef('memory', memory.id) + ' ' + memory.display_title, memory.reason + (memory.expired ? ' · 已過期' : ''), memory.expired, peek => toggle(peek, async () => {
      try {
        const data = await miniApi('GET', '/memories');
        const found = (data.memories || []).find(entry => entry.id === memory.id);
        return found ? found.content : '找不到這則記憶';
      } catch (_) {
        return '無法讀取記憶';
      }
    }));
  }
  for (const entry of related.advice) {
    add('卡片', false, formatEntityRef('advice', entry.id) + ' ' + adviceHeading(entry), entry.reason + ' · ' + entry.status, entry.status === '已處理', peek => {
      if (miniAdviceList().some(listed => listed.id === entry.id)) miniInboxOpen(entry.id);
      else toggle(peek, async () => entry.summary);
    });
  }
  return card;
}

// miniActionBar 是詳情底部固定的兩列：上列「已處理」「不需要」，下列討論與依種類排的主要與次要按鈕。
function miniActionBar(advice) {
  const bar = makeEl('div', 'mainbtn');
  bar.id = 'mini-actions';
  const reasons = makeEl('div', 'reasons');
  reasons.id = 'mini-dismiss-row';
  const handled = miniButton('已處理', '', () => miniDismissAdvice(advice, 'handled'));
  handled.id = 'mini-dismiss-handled';
  const notNeeded = miniButton('不需要', '', () => miniDismissAdvice(advice, 'not_needed'));
  notNeeded.id = 'mini-dismiss-not-needed';
  reasons.append(handled, notNeeded);
  const row = makeEl('div', 'btnrow');
  bar.append(reasons, row);
  const discuss = miniButton('', 'g', () => miniThreadOpen(advice));
  discuss.setAttribute('aria-label', '討論');
  discuss.appendChild(iconSvg('chat'));
  // 追蹤中：主要是「催」、次要是「結案」（以已處理略過），上列只留「不需要」
  if (isTrackedAdvice(advice) && !adviceHasTodo(advice)) {
    const nudging = miniInbox.nudging.has(advice.id);
    const nudge = miniButton(nudging ? '擬稿中…' : '催', 'p', () => miniNudgeAdvice(advice));
    nudge.id = 'mini-nudge';
    nudge.disabled = nudging;
    const close = miniButton('結案', 'g', () => miniDismissAdvice(advice, 'handled', '已結案'));
    close.id = 'mini-close';
    handled.remove();
    reasons.classList.add('single');
    row.append(discuss, nudge, close);
    return bar;
  }
  const hasSaved = (advice.memories || []).length > 0;
  const memo = miniButton('記下來', '', () => miniMemoPrimary(advice));
  memo.id = 'mini-memo-save';
  memo.disabled = miniMemoState(advice).saving;
  const accept = miniButton(miniInbox.busy.has(advice.id) ? '加入中…' : '加入待辦', '', () => miniAcceptAdvice(advice));
  accept.id = 'mini-accept';
  accept.disabled = miniInbox.busy.has(advice.id);
  // 記下過的建議沒有「記下來」（再記一筆在已記下卡上），主按鈕是「加入待辦」
  if (adviceHasTodo(advice)) {
    const done = makeEl('span', 'done-ref', '已加入待辦 ' + adviceTodoLabel(advice));
    done.id = 'mini-todo-ref';
    memo.classList.add('g');
    row.append(discuss, done, ...(hasSaved ? [] : [memo]));
    return bar;
  }
  const primary = isInformationalAdvice(advice) && !hasSaved ? memo : accept;
  primary.classList.add('p');
  if (hasSaved) {
    row.append(discuss, accept);
    return bar;
  }
  const secondary = primary === memo ? accept : memo;
  secondary.classList.add('g');
  row.append(discuss, primary, secondary);
  return bar;
}

function miniRenderDetail() {
  const advice = miniInbox.current;
  const page = document.getElementById('mini-detail');
  if (!advice) return;
  const scroll = page.scrollTop;
  const [back, card] = miniDetailHead(advice);
  const nodes = [back, card];
  const photos = makeEl('div', 'photos');
  photos.id = 'mini-photos';
  for (const url of miniInbox.photos.get(advice.id) || []) {
    const image = makeEl('img');
    image.src = url;
    image.alt = '訊息圖片';
    image.addEventListener('click', () => image.classList.toggle('big'));
    photos.appendChild(image);
  }
  if (photos.children.length > 0) nodes.push(photos);
  nodes.push(...[miniTrackingCard(advice), miniReplyDraft(advice), miniProposalBox(advice), ...miniMemoCards(advice), miniRelatedCard()].filter(Boolean));
  nodes.push(miniActionBar(advice));
  page.replaceChildren(...nodes);
  page.scrollTop = scroll;
}

async function miniLoadPhotos(advice) {
  let ids = [];
  try {
    const data = await miniApi('GET', '/inbox/advice/' + advice.id);
    ids = (data.images || []).map(image => image.message_id);
  } catch (_) {
    return;
  }
  const urls = [];
  for (const messageId of ids) {
    try {
      urls.push(await miniBlobUrl('/inbox/advice/' + advice.id + '/images/' + messageId));
    } catch (_) {
      // 讀不到的圖片略過，其他照常顯示
    }
  }
  if (!miniInbox.current || miniInbox.current.id !== advice.id) {
    for (const url of urls) URL.revokeObjectURL(url);
    return;
  }
  miniInbox.photos.set(advice.id, urls);
  miniRenderDetail();
}

async function miniLoadDetailThread(advice) {
  try {
    miniInbox.threadData = await miniApi('GET', '/inbox/advice/' + advice.id + '/thread');
  } catch (_) {
    return;
  }
  if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
}

// miniLoadSavedMemories 讀這則建議存過的記憶全文；已經被刪除的記為 null。
async function miniLoadSavedMemories(advice) {
  if ((advice.memories || []).length === 0) return;
  let rows;
  try {
    rows = (await miniApi('GET', '/memories')).memories || [];
  } catch (_) {
    return;
  }
  for (const memory of advice.memories) miniInbox.savedRows.set(memory.id, rows.find(row => row.id === memory.id) || null);
  if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
}

async function miniLoadRelated(advice) {
  try {
    const data = await miniApi('GET', '/inbox/advice/' + advice.id + '/related');
    miniInbox.related = { memories: data.memories || [], advice: data.advice || [] };
  } catch (_) {
    return;
  }
  if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
}

// 動作 ------------------------------------------------------------------

// miniKindSheet 開類型選單：列出另外兩種類型，選了就改。
function miniKindSheet(advice) {
  const body = makeEl('div', 'kindbox');
  adviceOtherKinds(advice.kind).forEach((kind, index) => {
    const choice = miniButton('改成' + adviceKindLabel(kind), index === 0 ? 'full' : 'full quiet', () => {
      close();
      miniSetKind(advice, kind);
    });
    choice.id = 'mini-kind-' + kind;
    body.appendChild(choice);
  });
  const close = miniOpenSheet('改成其他類型', body);
  const first = body.querySelector('button');
  if (first) first.focus();
}

// miniSetKind 改這則建議的類型；切進或切出追蹤時重讀收件匣，追蹤欄位與待處理數由伺服器給。
async function miniSetKind(advice, kind) {
  const button = document.getElementById('mini-kind');
  if (button) button.disabled = true;
  try {
    await miniApi('POST', '/inbox/advice/' + advice.id + '/kind', { kind });
  } catch (error) {
    miniError(error);
    if (button) button.disabled = false;
    return;
  }
  const reload = kind === 'track' || isTrackedAdvice(advice);
  advice.kind = kind;
  if (reload) await miniInboxShow();
  else miniRenderDetail();
}

// miniTrackingCard 是追蹤中建議的追蹤卡：等誰、等什麼、期限（可編輯），與擬好的催促草稿。
function miniTrackingCard(advice) {
  if (!isTrackedAdvice(advice) || adviceHasTodo(advice)) return null;
  const tracking = advice.tracking || {};
  const card = makeEl('div', 'trackcard');
  card.id = 'mini-tracking';
  const head = makeEl('div', 'hd');
  head.appendChild(document.createTextNode('追蹤'));
  const edit = miniButton('', 'ed', () => miniTrackingSheet(advice));
  edit.id = 'mini-tracking-edit';
  edit.setAttribute('aria-label', '編輯追蹤');
  edit.appendChild(iconSvg('pencil'));
  head.appendChild(edit);
  const fields = makeEl('dl', 'tf');
  const due = tracking.due_date ? memoryDayLabel(tracking.due_date) : '沒有期限';
  for (const [label, value, name] of [['等誰', tracking.waiting_on || '', 'waiting_on'], ['等什麼', tracking.waiting_for || '', 'waiting_for'], ['期限', due + ' · 已等 ' + adviceWaitedDays(tracking.since) + ' 天', 'due_date']]) {
    const detail = makeEl('dd', null, value);
    detail.dataset.field = name;
    fields.append(makeEl('dt', null, label), detail);
  }
  card.append(head, fields);
  const draft = miniInbox.nudgeDrafts.get(advice.id);
  if (draft) {
    const box = makeEl('div', 'nudge');
    box.id = 'mini-nudge-draft';
    const top = makeEl('div', 'draft-head');
    top.appendChild(makeEl('h4', null, '催促草稿'));
    const actions = makeEl('div', 'draft-actions');
    const copy = miniButton('複製', 'copy', async () => {
      try {
        await navigator.clipboard.writeText(draft.text);
        copy.textContent = '已複製';
      } catch (_) {
        copy.textContent = '無法複製，請長按選取';
      }
    });
    copy.prepend(iconSvg('copy'));
    actions.appendChild(copy);
    const send = miniSendTarget();
    if (send) {
      const again = miniButton('送出', 'askbtn go', () => miniNudgeSendSheet(advice, draft, send));
      again.id = 'mini-nudge-open';
      again.prepend(iconSvg('send'));
      actions.appendChild(again);
    }
    top.appendChild(actions);
    box.appendChild(top);
    if (draft.refusal) {
      const refusal = makeEl('p', 'note', draft.refusal);
      refusal.id = 'mini-nudge-refusal';
      box.appendChild(refusal);
    }
    box.appendChild(makeEl('p', 'draft', draft.text));
    card.appendChild(box);
  }
  return card;
}

// miniTrackingSheet 開追蹤的編輯面板；存檔送 POST /inbox/advice/{id}/tracking，空白期限送 null。
function miniTrackingSheet(advice) {
  const tracking = advice.tracking || {};
  const input = (type, value, maxLength) => {
    const control = makeEl('input');
    control.type = type;
    control.value = value || '';
    if (maxLength) control.maxLength = maxLength;
    return control;
  };
  const waitingOn = input('text', tracking.waiting_on, 40);
  waitingOn.id = 'mini-tracking-waiting-on';
  const waitingFor = input('text', tracking.waiting_for, 100);
  waitingFor.id = 'mini-tracking-waiting-for';
  const due = input('date', tracking.due_date);
  due.id = 'mini-tracking-due-date';
  const quick = makeEl('div', 'quick');
  const clear = miniButton('不設期限', 'chipbtn', () => { due.value = ''; });
  clear.id = 'mini-tracking-clear-due';
  quick.appendChild(clear);
  const error = makeEl('p', 'form-error');
  error.id = 'mini-tracking-error';
  error.setAttribute('role', 'alert');
  error.hidden = true;
  const save = miniButton('儲存', 'full', async () => {
    const { body, error: problem } = adviceTrackingRequest({ waiting_on: waitingOn.value, waiting_for: waitingFor.value, due_date: due.value });
    if (problem) {
      error.textContent = problem;
      error.hidden = false;
      return;
    }
    save.disabled = true;
    error.hidden = true;
    let data;
    try {
      data = await miniApi('POST', '/inbox/advice/' + advice.id + '/tracking', body);
    } catch (failure) {
      error.textContent = failure.message;
      error.hidden = false;
      save.disabled = false;
      return;
    }
    advice.tracking = data.tracking;
    close();
    miniHaptic();
    miniToast('已更新追蹤');
    if (miniInbox.current) miniRenderDetail();
  });
  save.id = 'mini-tracking-save';
  const body = makeEl('div');
  body.append(miniField('等誰', waitingOn), miniField('等什麼', waitingFor), miniField('期限', due), quick, error, save);
  const close = miniOpenSheet('編輯追蹤', body);
}

function miniNudgeSendSheet(advice, draft, send) {
  miniSendSheet({ advice, kind: 'draft', text: draft.text, send, title: '送出催促', notice: draft.refusal });
}

// miniNudgeAdvice 請伺服器擬催促草稿（一次 AI 分析，要幾秒）；拿到後記在追蹤卡，還在這則詳情時直接開送出面板。
async function miniNudgeAdvice(advice) {
  if (miniInbox.nudging.has(advice.id)) return;
  miniInbox.nudging.add(advice.id);
  miniRenderDetail();
  let data;
  try {
    data = await miniApi('POST', '/inbox/advice/' + advice.id + '/nudge');
  } catch (error) {
    miniInbox.nudging.delete(advice.id);
    miniError(error);
    if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
    return;
  }
  const draft = { text: data.draft || '', refusal: data.refusal || '' };
  miniInbox.nudgeDrafts.set(advice.id, draft);
  miniInbox.nudging.delete(advice.id);
  const here = miniInbox.current && miniInbox.current.id === advice.id;
  if (!here) return;
  if (!miniSendTarget()) await miniLoadDetailThread(advice);
  miniRenderDetail();
  const send = miniSendTarget();
  if (!send) {
    miniToast('找不到可以送出的對象，草稿放在追蹤卡，請複製後自己傳', null, true);
    return;
  }
  miniNudgeSendSheet(advice, draft, send);
}

// miniLeaveAdvice 離開詳情、把這則從清單拿掉，並給「復原」。
function miniLeaveAdvice(advice, message) {
  const data = miniInbox.data;
  if (data) {
    data.advice = data.advice.filter(entry => entry.id !== advice.id);
    if (!advice.expired && !adviceHasTodo(advice) && !isTrackedAdvice(advice) && data.pending_count > 0) data.pending_count--;
    miniInboxBadge(data.pending_count);
  }
  miniInboxClose();
  miniToast(message, async () => {
    await miniApi('POST', '/inbox/advice/' + advice.id + '/restore');
    await miniInboxShow();
  });
}

// miniDismissAdvice 帶原因略過建議：reason 是 handled（已處理）或 not_needed（不需要）；doneText 給了就取代提示文字。
async function miniDismissAdvice(advice, reason, doneText) {
  try {
    await miniApi('POST', '/inbox/advice/' + advice.id + '/dismiss', { reason });
  } catch (error) {
    miniError(error);
    return;
  }
  miniLeaveAdvice(advice, doneText || (reason === 'handled' ? '已標為已處理' : '已標為不需要'));
}

async function miniAcceptAdvice(advice) {
  miniInbox.busy.add(advice.id);
  miniRenderDetail();
  try {
    const data = await miniApi('POST', '/inbox/advice/' + advice.id + '/accept');
    advice.todo_ref = data.ref || '待辦';
    advice.todo_ids = [];
    miniHaptic();
    miniToast('已加入待辦 ' + (data.ref ? formatEntityRef('todo', data.ref) : advice.todo_ref));
  } catch (error) {
    miniError(error);
  } finally {
    miniInbox.busy.delete(advice.id);
    if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
  }
}

// 記下來：建議帶了記憶草稿、也還沒記過就直接存；否則先開編輯面板確認內容。
function miniMemoPrimary(advice) {
  const state = miniMemoState(advice);
  const savedBefore = (advice.memories || []).length > 0;
  if (state.open || (advice.memo && !savedBefore)) miniSaveMemo(advice);
  else miniMemoSheet(advice, false);
}

// miniSaveMemo 送出記憶草稿；成功回 true。onError 給了就把錯誤交給它（面板裡顯示），否則顯示在草稿卡。
async function miniSaveMemo(advice, onError) {
  const state = miniMemoState(advice);
  if (state.saving) return false;
  const draft = { title: state.draft.title.trim(), content: state.draft.content, tag: state.draft.tag.trim(), expires_at: state.draft.expires_at };
  const body = state.replaceId == null ? draft : { ...draft, replace_id: state.replaceId };
  state.saving = true;
  state.error = '';
  miniRenderDetail();
  let data;
  try {
    data = await miniApi('POST', '/inbox/advice/' + advice.id + '/memo', body);
  } catch (error) {
    state.saving = false;
    if (onError) onError(error.message);
    else state.error = error.message;
    miniRenderDetail();
    return false;
  }
  miniInbox.memoStates.delete(advice.id);
  miniHaptic();
  if (data.dismissed) {
    miniLeaveAdvice(advice, adviceMemoSavedNotice(data.memory_id));
    return true;
  }
  const memory = { id: data.memory_id, display_title: draft.title || Array.from(draft.content).slice(0, 30).join('') };
  advice.memories = [...(advice.memories || []).filter(entry => entry.id !== memory.id), memory];
  miniToast('已記下 ' + formatEntityRef('memory', memory.id));
  miniRenderDetail();
  miniLoadSavedMemories(advice);
  return true;
}

// miniMemoSheet 開記憶草稿的編輯面板；saving 為真（已有記下的記憶、再記一筆）時主按鈕是「記下來」，直接送出。
async function miniMemoSheet(advice, saving) {
  const state = miniMemoState(advice);
  state.open = true;
  const draft = state.draft;
  const title = makeEl('input');
  title.type = 'text';
  title.maxLength = 60;
  title.value = draft.title;
  const tag = makeEl('input');
  tag.type = 'text';
  tag.maxLength = 30;
  tag.value = draft.tag;
  tag.setAttribute('list', 'mini-memo-tags');
  const suggestions = makeEl('datalist');
  suggestions.id = 'mini-memo-tags';
  miniApi('GET', '/memories/tags').then(data => {
    for (const name of (data && data.tags) || []) {
      const option = makeEl('option');
      option.value = name;
      suggestions.appendChild(option);
    }
  }).catch(() => {});
  const content = makeEl('textarea');
  content.rows = 5;
  content.value = draft.content;
  const expires = makeEl('input');
  expires.type = 'date';
  expires.value = draft.expires_at;
  const quick = makeEl('div', 'quick');
  for (const [label, next] of [['+1 週', () => memoryExtended(expires.value, 7, 0)], ['+1 月', () => memoryExtended(expires.value, 0, 1)], ['永久', () => '']]) {
    quick.appendChild(miniButton(label, 'chipbtn', () => { expires.value = next(); }));
  }
  const error = makeEl('p', 'form-error');
  error.hidden = true;
  const done = miniButton(saving ? '記下來' : '完成編輯', 'full', async () => {
    if (!saving) return close();
    draft.title = title.value;
    draft.tag = tag.value;
    draft.content = content.value;
    draft.expires_at = expires.value;
    done.disabled = true;
    error.hidden = true;
    const saved = await miniSaveMemo(advice, message => { error.textContent = message; error.hidden = false; });
    if (saved) close();
    else done.disabled = false;
  });
  const body = makeEl('div');
  const choices = saving ? miniSimilarChoices(advice, state) : null;
  body.append(miniField('標題', title), miniField('標籤', tag), miniField('內容', content), miniField('有效到', expires), quick, suggestions, ...(choices ? [choices] : []), error, done);
  const close = miniOpenSheet(saving ? '再記一筆' : '編輯記憶草稿', body, () => {
    draft.title = title.value;
    draft.tag = tag.value;
    draft.content = content.value;
    draft.expires_at = expires.value;
    if (miniInbox.current) miniRenderDetail();
  });
}
