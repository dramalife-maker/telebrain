// 建議詳情裡的知會／待辦標籤、記憶草稿卡與相關區。
// adviceMemoStates 保存每則建議畫面上的草稿：重畫詳情（即時事件）不丟輸入；建議的 memo 換了才重建。
const adviceMemoStates = new Map();
const adviceRelatedCache = new Map();
// 已記下的記憶全文：記憶 id → GET /api/memories 的一列；null 是讀過但已不存在（被刪除），沒有這個 id 是還沒讀到。
const adviceSavedRows = new Map();

function memoElement(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}

function memoButton(label, className) {
  const button = memoElement('button', className, label);
  button.type = 'button';
  return button;
}

// 重畫清單與這則建議的詳情；討論輸入框裡還沒送出的字保留。
function redrawAdvice(advice) {
  rerenderInboxList();
  if (selectedInboxSection !== 'advice-' + advice.id) return;
  const typed = el('inbox-thread-input') ? el('inbox-thread-input').value : '';
  renderInboxDetail('advice-' + advice.id);
  if (el('inbox-thread-input')) el('inbox-thread-input').value = typed;
}

function adviceKindButton(advice) {
  const button = memoButton(adviceKindLabel(advice.kind), 'inbox-kind' + (isInformationalAdvice(advice) ? ' inbox-kind-fyi' : ''));
  button.id = 'inbox-advice-kind';
  button.title = '點一下改成' + adviceKindLabel(isInformationalAdvice(advice) ? 'action' : 'fyi');
  button.addEventListener('click', async () => {
    const kind = isInformationalAdvice(advice) ? 'action' : 'fyi';
    button.disabled = true;
    let res;
    let body = {};
    try {
      res = await fetch('/api/inbox/advice/' + advice.id + '/kind', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ kind }) });
      body = await res.json().catch(() => ({}));
    } catch (_) {
      button.disabled = false;
      announceInboxMessage('網路錯誤，請稍後重試');
      return;
    }
    if (!res.ok) {
      button.disabled = false;
      announceInboxMessage(body.error || '切換失敗');
      if (res.status === 400) await refreshInbox();
      return;
    }
    advice.kind = kind;
    redrawAdvice(advice);
    if (el('inbox-advice-kind')) el('inbox-advice-kind').focus();
  });
  return button;
}

// holdMemoFocus 記下草稿表單裡的焦點與游標；詳情重畫後呼叫回傳的函式放回去。
function holdMemoFocus() {
  const active = document.activeElement;
  const name = active && [...active.classList].find(entry => entry.startsWith('inbox-memo-input-'));
  if (!name) return () => {};
  const { selectionStart, selectionEnd } = active;
  return () => {
    const next = document.querySelector('#inbox-memo-card .' + name);
    if (!next) return;
    next.focus();
    if (selectionStart != null) next.setSelectionRange(selectionStart, selectionEnd);
  };
}

// open：沒有 memo 或已記下過時，使用者按了「記下來」叫出草稿。
function adviceMemoState(advice) {
  const source = JSON.stringify(advice.memo || null);
  let state = adviceMemoStates.get(advice.id);
  if (!state || state.source !== source) {
    state = { source, draft: memoDraftOf(advice), open: false, editing: false, backup: null, replaceId: null, error: '', saving: false };
    adviceMemoStates.set(advice.id, state);
  }
  return state;
}

function adviceHasSavedMemory(advice) {
  return !!(advice.memories && advice.memories.length);
}

function adviceMemoButton(advice, primary) {
  const button = memoButton('記下來', primary ? 'inbox-btn-primary' : 'inbox-btn-secondary');
  button.id = 'inbox-advice-memo-save';
  button.disabled = adviceMemoState(advice).saving;
  decorateButton(button, { icon: 'save', label: '記下來', withText: true });
  button.addEventListener('click', () => {
    const state = adviceMemoState(advice);
    // 畫面上還沒有草稿時，第一下只叫出表單
    if (!state.editing && !state.open && (!advice.memo || adviceHasSavedMemory(advice))) {
      state.open = true;
      editAdviceMemo(advice);
      return;
    }
    saveAdviceMemo(advice);
  });
  return button;
}

function editAdviceMemo(advice) {
  const state = adviceMemoState(advice);
  state.backup = { draft: { ...state.draft }, replaceId: state.replaceId };
  state.editing = true;
  renderAdviceMemo(advice);
  const title = document.querySelector('#inbox-memo-card .inbox-memo-input-title');
  if (title) title.focus();
}

function adviceMemoReplaceChoices(advice, state) {
  const related = adviceRelatedCache.get(advice.id);
  const own = new Set((advice.memories || []).map(memory => memory.id));
  const memories = ((related && related.memories) || []).filter(memory => !own.has(memory.id));
  if (memories.length === 0) return null;
  const box = memoElement('fieldset', 'inbox-memo-similar');
  box.appendChild(memoElement('legend', null, '相似的記憶'));
  const choices = [[null, '新增一筆'], ...memories.map(memory => [memory.id, '取代 ' + formatEntityRef('memory', memory.id) + ' ' + memory.display_title + (memory.expired ? '（已過期）' : '')])];
  for (const [id, label] of choices) {
    const row = memoElement('label', 'inbox-memo-choice');
    const radio = memoElement('input');
    radio.type = 'radio';
    radio.name = 'inbox-memo-replace';
    radio.checked = state.replaceId === id;
    radio.addEventListener('change', () => { state.replaceId = id; });
    row.append(radio, memoElement('span', null, label));
    box.appendChild(row);
  }
  return box;
}

// adviceMemoForm 是草稿的表單；saving 為真（已有記下的記憶、再記一筆）時主按鈕是「記下來」，直接送出。
function adviceMemoForm(advice, state, saving = false) {
  const form = memoElement('div', 'inbox-memo-form');
  const field = (label, control, name) => {
    control.className = 'inbox-memo-input inbox-memo-input-' + name;
    control.value = state.draft[name === 'expires' ? 'expires_at' : name];
    control.addEventListener('input', () => { state.draft[name === 'expires' ? 'expires_at' : name] = control.value; });
    const wrap = memoElement('label', 'inbox-memo-field');
    wrap.append(memoElement('span', null, label), control);
    return wrap;
  };
  const input = type => {
    const control = memoElement('input');
    control.type = type;
    return control;
  };
  const title = input('text');
  const tag = input('text');
  tag.setAttribute('list', 'inbox-memo-tags');
  const content = memoElement('textarea');
  content.rows = 4;
  const expires = input('date');
  const suggestions = memoElement('datalist');
  suggestions.id = 'inbox-memo-tags';
  fetch('/api/memories/tags').then(res => res.json()).then(data => {
    for (const name of (data && data.tags) || []) {
      const option = memoElement('option');
      option.value = name;
      suggestions.appendChild(option);
    }
  }).catch(() => {});
  const pair = memoElement('div', 'inbox-memo-pair');
  pair.append(field('標題', title, 'title'), field('標籤', tag, 'tag'));
  const expiry = memoElement('div', 'inbox-memo-expiry');
  expiry.appendChild(field('有效到', expires, 'expires'));
  for (const [label, next] of [
    ['+1 週', () => memoryExtended(expires.value, 7, 0)],
    ['+1 月', () => memoryExtended(expires.value, 0, 1)],
    ['永久', () => ''],
  ]) {
    const shortcut = memoButton(label, 'inbox-btn-secondary inbox-btn-small');
    shortcut.addEventListener('click', () => {
      expires.value = next();
      state.draft.expires_at = expires.value;
      expires.dispatchEvent(new Event('change', { bubbles: true }));
    });
    expiry.appendChild(shortcut);
  }
  form.append(pair, field('內容', content, 'content'), expiry, suggestions);

  const actions = memoElement('div', 'inbox-actions-row');
  const done = memoButton(saving ? '記下來' : '完成編輯', saving ? 'inbox-btn-primary inbox-btn-small' : 'inbox-btn-secondary inbox-btn-small');
  const cancel = memoButton('取消', 'inbox-btn-secondary inbox-btn-small');
  const close = () => {
    state.editing = false;
    state.backup = null;
    state.error = '';
    renderAdviceMemo(advice);
  };
  done.addEventListener('click', saving ? () => saveAdviceMemo(advice) : close);
  cancel.addEventListener('click', () => {
    if (state.backup) {
      state.draft = state.backup.draft;
      state.replaceId = state.backup.replaceId;
    }
    state.open = false;
    close();
  });
  actions.append(done, cancel);
  return { form, actions };
}

// 讀這則建議存過的記憶全文；已經被刪除的記為 null。
async function loadSavedMemories(advice) {
  if (!adviceHasSavedMemory(advice)) return;
  let rows;
  try {
    const res = await fetch('/api/memories');
    if (!res.ok) return;
    rows = (await res.json()).memories || [];
  } catch (_) {
    return;
  }
  for (const memory of advice.memories) adviceSavedRows.set(memory.id, rows.find(row => row.id === memory.id) || null);
  renderAdviceMemo(advice);
}

function savedMemoryExpiry(row) {
  if (!row.expires_at) return '永久';
  return row.expired ? memoryDayLabel(row.expires_at) + ' 已過期' : '有效到 ' + memoryDayLabel(row.expires_at);
}

// 一筆已記下的記憶：實際存進去的標題、內容、標籤與有效期；isLast 的那張帶「再記一筆」。
function savedMemoryCard(advice, memory, isLast) {
  const row = adviceSavedRows.get(memory.id);
  const card = memoElement('section', 'inbox-saved-card');
  card.dataset.id = String(memory.id);
  const head = memoElement('div', 'inbox-saved-head');
  const mark = memoElement('span', 'inbox-saved-mark');
  mark.append(iconSvg('check'), document.createTextNode(row === null ? '已記下 ' + formatEntityRef('memory', memory.id) + '（這筆記憶已刪除）' : '已記下 ' + formatEntityRef('memory', memory.id)));
  head.appendChild(mark);
  if (row !== null) {
    const link = memoButton('在情境頁查看', 'inbox-saved-link');
    link.addEventListener('click', () => openMemoryInContext(memory.id));
    head.appendChild(link);
  }
  card.appendChild(head);
  if (row !== null) {
    card.append(memoElement('p', 'inbox-saved-title', row ? row.title || row.display_title : memory.display_title));
    if (row) card.appendChild(memoElement('p', 'inbox-saved-content', row.content || ''));
  }
  const foot = memoElement('div', 'inbox-saved-foot');
  const chips = memoElement('div', 'inbox-memo-chips');
  if (row && row.tag) chips.appendChild(memoElement('span', 'inbox-memo-chip', '# ' + row.tag));
  if (row) chips.appendChild(memoElement('span', 'inbox-memo-chip', savedMemoryExpiry(row)));
  foot.appendChild(chips);
  if (isLast) {
    const more = memoButton('再記一筆', 'inbox-saved-more');
    more.id = 'inbox-memo-more';
    more.prepend(iconSvg('plus'));
    more.addEventListener('click', () => {
      adviceMemoState(advice).open = true;
      editAdviceMemo(advice);
    });
    foot.appendChild(more);
  }
  card.appendChild(foot);
  return card;
}

// 填 #inbox-memo-root：已記下過就是每筆一張綠色「已記下」卡（再記一筆展開表單）；否則編輯中是表單、有草稿或叫出時是草稿卡，什麼都沒有就不放。
function renderAdviceMemo(advice) {
  const root = el('inbox-memo-root');
  if (!root || currentAdviceId !== advice.id) return;
  const restoreFocus = holdMemoFocus();
  root.replaceChildren();
  const state = adviceMemoState(advice);
  const saved = adviceHasSavedMemory(advice);
  if (!state.editing && !state.open && !saved && !advice.memo) return;

  if (saved) {
    const memories = [...advice.memories].sort((a, b) => a.id - b.id);
    root.append(...memories.map((memory, index) => savedMemoryCard(advice, memory, index === memories.length - 1 && !state.editing)));
    if (!state.editing) return;
  }

  const card = memoElement('section', 'inbox-memo-card');
  card.id = 'inbox-memo-card';
  card.setAttribute('aria-label', saved ? '再記一筆' : '記憶草稿');
  const head = memoElement('div', 'inbox-memo-head');
  head.appendChild(memoElement('span', null, saved ? '再記一筆' : '記憶草稿'));
  if (!state.editing) {
    const edit = memoButton('編輯草稿', 'inbox-btn-secondary inbox-btn-small inbox-memo-edit');
    decorateButton(edit, { icon: 'pencil', label: '編輯草稿' });
    edit.dataset.tipAlign = 'end';
    edit.addEventListener('click', () => editAdviceMemo(advice));
    head.appendChild(edit);
  }
  card.appendChild(head);
  card.appendChild(memoElement('p', 'inbox-memo-warning', '內容來自收件匣，存之前請確認'));
  let formActions = null;
  if (state.editing) {
    const { form, actions } = adviceMemoForm(advice, state, saved);
    card.appendChild(form);
    formActions = actions;
  } else {
    const draft = state.draft;
    const chips = memoElement('div', 'inbox-memo-chips');
    if (draft.tag) chips.appendChild(memoElement('span', 'inbox-memo-chip', draft.tag));
    chips.appendChild(memoElement('span', 'inbox-memo-chip', draft.expires_at ? '有效到 ' + memoryDayLabel(draft.expires_at) : '永久'));
    card.append(memoElement('p', 'inbox-memo-title', draft.title), memoElement('p', 'inbox-memo-content', draft.content), chips);
  }
  const choices = adviceMemoReplaceChoices(advice, state);
  if (choices) card.appendChild(choices);
  if (formActions) card.appendChild(formActions);
  if (state.error) {
    const error = memoElement('p', 'inbox-error', state.error);
    error.setAttribute('role', 'alert');
    card.appendChild(error);
  }
  root.appendChild(card);
  restoreFocus();
}
async function saveAdviceMemo(advice) {
  const state = adviceMemoState(advice);
  if (state.saving) return;
  const draft = { title: state.draft.title.trim(), content: state.draft.content, tag: state.draft.tag.trim(), expires_at: state.draft.expires_at };
  const body = state.replaceId == null ? draft : { ...draft, replace_id: state.replaceId };
  const button = el('inbox-advice-memo-save');
  state.saving = true;
  state.error = '';
  if (button) button.disabled = true;
  let res;
  let data = {};
  try {
    res = await fetch('/api/inbox/advice/' + advice.id + '/memo', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    data = await res.json().catch(() => ({}));
  } catch (_) {
    res = null;
    data = { error: '網路錯誤，請稍後重試' };
  }
  state.saving = false;
  if (button) button.disabled = false;
  if (!res || !res.ok) {
    state.error = data.error || '記下失敗';
    renderAdviceMemo(advice);
    return;
  }
  adviceMemoStates.delete(advice.id);
  adviceRelatedCache.delete(advice.id);
  // 即時事件可能已經換掉清單資料
  const listed = ((currentInboxData && currentInboxData.advice) || []).find(entry => entry.id === advice.id) || advice;
  if (data.dismissed) {
    finishDismiss('advice', advice.id, listed, '已記下 ' + formatEntityRef('memory', data.memory_id) + ' · 卡片已收進已處理');
    return;
  }
  const memory = { id: data.memory_id, display_title: draft.title || Array.from(draft.content).slice(0, 30).join('') };
  listed.memories = [...(listed.memories || []).filter(entry => entry.id !== memory.id), memory];
  redrawAdvice(listed);
}

// 先用快取畫出相關區與草稿卡的取代選項，再重讀；內容變了才重畫。
async function loadAdviceRelated(advice) {
  renderAdviceRelated(advice);
  let data;
  try {
    const res = await fetch('/api/inbox/advice/' + advice.id + '/related');
    if (!res.ok) return;
    data = await res.json();
  } catch (_) {
    return;
  }
  const related = { memories: data.memories || [], advice: data.advice || [] };
  if (JSON.stringify(related) === JSON.stringify(adviceRelatedCache.get(advice.id))) return;
  adviceRelatedCache.set(advice.id, related);
  if (currentAdviceId !== advice.id) return;
  renderAdviceRelated(advice);
  if (!adviceMemoState(advice).editing) renderAdviceMemo(advice);
}

function renderAdviceRelated(advice) {
  const root = el('inbox-related-root');
  if (!root || currentAdviceId !== advice.id) return;
  root.replaceChildren();
  const related = adviceRelatedCache.get(advice.id);
  const total = related ? related.memories.length + related.advice.length : 0;
  if (total === 0) return;
  const section = memoElement('section', 'inbox-related');
  section.id = 'inbox-related';
  section.setAttribute('aria-label', '相關');
  const heading = memoElement('h3', 'inbox-section-title', '相關 · ' + total);
  heading.appendChild(memoElement('span', 'inbox-related-why', '依同標籤、同群組、標題相近自動找出；點記憶可展開內容，點卡片會跳過去'));
  section.appendChild(heading);

  const add = (kind, title, reason, old, activate) => {
    const item = memoButton('', 'inbox-related-item' + (old ? ' is-old' : ''));
    item.append(memoElement('span', 'inbox-related-kind', kind), memoElement('span', 'inbox-related-title', title), memoElement('span', 'inbox-related-reason', reason));
    const peek = memoElement('p', 'inbox-related-peek');
    peek.hidden = true;
    item.addEventListener('click', () => activate(peek));
    section.append(item, peek);
  };
  const toggle = async (peek, read) => {
    if (!peek.hidden) { peek.hidden = true; return; }
    peek.textContent = await read();
    peek.hidden = false;
  };
  for (const memory of related.memories) {
    add('記憶', formatEntityRef('memory', memory.id) + ' ' + memory.display_title, memory.reason + (memory.expired ? ' · 已過期' : ''), memory.expired, peek => toggle(peek, async () => {
      try {
        const data = await (await fetch('/api/memories')).json();
        const found = (data.memories || []).find(entry => entry.id === memory.id);
        return found ? found.content : '找不到這則記憶';
      } catch (_) {
        return '無法讀取記憶';
      }
    }));
  }
  for (const card of related.advice) {
    add('卡片', formatEntityRef('advice', card.id) + ' ' + adviceHeading(card), card.reason + ' · ' + card.status, card.status === '已處理', peek => {
      const listed = ((currentInboxData && currentInboxData.advice) || []).some(entry => entry.id === card.id);
      if (!listed) {
        // 已處理的建議不在清單裡，只能就地展開摘要
        toggle(peek, async () => card.summary);
        return;
      }
      selectedInboxSection = 'advice-' + card.id;
      rerenderInboxList();
      renderInboxDetail(selectedInboxSection);
      writeView();
    });
  }
  root.appendChild(section);
}
