const adviceAcceptBusy = new Set();
const adviceAcceptErrors = new Map();

// adviceDismissButtons 是建議的「已處理」「不需要」兩顆略過按鈕，依序並排。
function adviceDismissButtons(advice) {
  const choices = [
    { id: 'inbox-advice-handled', icon: 'check', reason: 'handled', label: '已處理' },
    { id: 'inbox-advice-not-needed', icon: 'x', reason: 'not_needed', label: '不需要' },
  ];
  return choices.map(choice => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.id = choice.id;
    btn.className = 'inbox-btn-secondary';
    decorateButton(btn, { icon: choice.icon, label: choice.label });
    btn.addEventListener('click', () => {
      if (typeof handleDismissItem === 'function') {
        handleDismissItem('advice', advice.id, adviceHeading(advice) || ('建議 ' + formatEntityRef('advice', advice.id)), choice.reason);
      }
    });
    return btn;
  });
}

function renderAdviceTodoAction(advice, mainCol) {
  if (isTrackedAdvice(advice) && !adviceHasTodo(advice)) {
    renderAdviceTrackActions(advice, mainCol);
    return;
  }
  const wrap = document.createElement('div');
  wrap.className = 'inbox-actions-row';
  const dismissBtns = adviceDismissButtons(advice);
  // 知會卡以「記下來」為主要按鈕，待辦卡以「加入待辦」為主；已經記下過的建議沒有「記下來」，主按鈕是「加入待辦」
  const informational = isInformationalAdvice(advice);
  const memoBtn = adviceHasSavedMemory(advice) ? null : adviceMemoButton(advice, informational && !adviceHasTodo(advice));
  if (adviceHasTodo(advice)) {
    const done = document.createElement('span');
    done.id = 'inbox-advice-todo';
    done.className = 'inbox-advice-todo';
    done.textContent = '已加入待辦 ' + adviceTodoLabel(advice);
    wrap.append(done, ...(memoBtn ? [memoBtn] : []), ...dismissBtns);
    mainCol.appendChild(wrap);
    return;
  }

  const errBox = document.createElement('div');
  errBox.id = 'inbox-advice-accept-error';
  errBox.className = 'inbox-error';
  const err = adviceAcceptErrors.get(advice.id);
  if (err) {
    errBox.textContent = err;
    errBox.hidden = false;
  } else {
    errBox.hidden = true;
  }

  const busy = adviceAcceptBusy.has(advice.id);
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.id = 'inbox-advice-accept';
  btn.className = informational && memoBtn ? 'inbox-btn-secondary' : 'inbox-btn-primary';
  btn.disabled = busy;
  if (busy) btn.textContent = '加入中…';
  else decorateButton(btn, { icon: 'plus', label: '加入待辦', withText: true });

  const hint = document.createElement('span');
  hint.setAttribute('role', 'status');
  hint.className = 'inbox-busy-hint';
  setNamedText(hint, '正在交給{assistant}整理成待辦，可能要十幾秒；可以先處理其他項目。');
  hint.hidden = !busy;

  btn.addEventListener('click', () => { handleAcceptAdvice(advice); });
  wrap.append(...(!memoBtn ? [btn] : informational ? [memoBtn, btn] : [btn, memoBtn]), ...dismissBtns, hint);
  mainCol.append(errBox, wrap);
}

async function handleAcceptAdvice(advice) {
  const id = advice.id;
  adviceAcceptErrors.delete(id);
  adviceAcceptBusy.add(id);
  if (selectedInboxSection === 'advice-' + id) renderInboxDetail('advice-' + id);

  let res;
  let body;
  try {
    res = await fetch('/api/inbox/advice/' + id + '/accept', { method: 'POST' });
    body = await res.json().catch(() => ({}));
  } catch (_) {
    adviceAcceptBusy.delete(id);
    adviceAcceptErrors.set(id, '網路錯誤，請稍後重試');
    if (selectedInboxSection === 'advice-' + id) renderInboxDetail('advice-' + id);
    return;
  }

  adviceAcceptBusy.delete(id);
  if (res.ok) {
    const ref = (body && body.ref) || '';
    if (currentInboxData && currentInboxData.advice) {
      const item = currentInboxData.advice.find(entry => entry.id === id);
      if (item) {
        if (ref && isPendingInboxItem(item) && currentInboxData.pending_count > 0) {
          currentInboxData.pending_count--;
          updateInboxBadge(currentInboxData.pending_count);
        }
        item.todo_ref = ref;
        item.todo_ids = [];
        item.kind = 'action';
        rerenderInboxList();
      }
    }
    if (selectedInboxSection === 'advice-' + id) renderInboxDetail('advice-' + id);
    return;
  }
  if (res.status === 400) {
    if (typeof refreshInbox === 'function') await refreshInbox();
    return;
  }
  let msg = (body && body.error) || '加入失敗';
  if (res.status === 504) {
    msg = ((body && body.error) ? body.error + '，' : '') + '可稍後重新整理確認結果。';
  }
  adviceAcceptErrors.set(id, msg);
  if (selectedInboxSection === 'advice-' + id) renderInboxDetail('advice-' + id);
}

const candidateErrors = new Map();

function showCandidateError(id, msg) {
  candidateErrors.set(id, msg);
}

function clearCandidateError(id) {
  candidateErrors.delete(id);
}

function announceInboxMessage(msg) {
  if (typeof showTodoToast === 'function') {
    showTodoToast(msg);
  } else {
    alert(msg);
  }
}

const adviceDismissReasonLabels = { handled: '已處理', not_needed: '不需要' };

// handleDismissItem 略過一則候選或建議；建議帶 reason（handled／not_needed），候選不帶。doneText 給了就取代提示開頭的「已標為…」。
async function handleDismissItem(kind, id, title, reason, doneText) {
  const isCand = kind === 'candidate';
  const sec = (isCand ? 'candidate-' : 'advice-') + id;
  const dismissUrl = isCand ? `/api/inbox/candidates/${id}/dismiss` : `/api/inbox/advice/${id}/dismiss`;

  let stashedItem = null;
  if (currentInboxData) {
    if (isCand && currentInboxData.candidates) {
      stashedItem = currentInboxData.candidates.find(c => c.id === id);
    } else if (!isCand && currentInboxData.advice) {
      stashedItem = currentInboxData.advice.find(a => a.id === id);
    }
  }

  try {
    const res = reason
      ? await fetch(dismissUrl, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ reason }) })
      : await fetch(dismissUrl, { method: 'POST' });
    if (!res.ok) {
      if (res.status === 400) {
        announceInboxMessage('這則已在 Telegram 處理過');
        await refreshInbox();
        return;
      }
      throw new Error('略過失敗');
    }
  } catch (err) {
    announceInboxMessage(err.message || '略過失敗');
    return;
  }

  const label = reason ? adviceDismissReasonLabels[reason] : '';
  const done = doneText || (label ? '已標為' + label : '已略過');
  finishDismiss(kind, id, stashedItem, done + '「' + title + '」');
}

// finishDismiss 收掉已在伺服器略過的項目、選下一個，並提供復原的提示。
function finishDismiss(kind, id, stashedItem, message) {
  const isCand = kind === 'candidate';
  const sec = (isCand ? 'candidate-' : 'advice-') + id;
  const restoreUrl = isCand ? `/api/inbox/candidates/${id}/restore` : `/api/inbox/advice/${id}/restore`;
  if (currentInboxData) {
    if (isCand && currentInboxData.candidates) {
      currentInboxData.candidates = currentInboxData.candidates.filter(c => c.id !== id);
    } else if (!isCand && currentInboxData.advice) {
      currentInboxData.advice = currentInboxData.advice.filter(a => a.id !== id);
    }
    if (stashedItem && isPendingInboxItem(stashedItem) && currentInboxData.pending_count > 0) {
      currentInboxData.pending_count--;
      updateInboxBadge(currentInboxData.pending_count);
    }
  }

  const nextSec = findNextInboxSection(sec);
  refreshInboxAfterChange(nextSec);
  writeView();

  if (typeof showTodoToast === 'function') {
    showTodoToast(message, async () => {
      const res = await fetch(restoreUrl, { method: 'POST' });
      if (!res.ok) throw new Error('復原失敗');

      if (stashedItem && currentInboxData) {
        if (isCand && currentInboxData.candidates) {
          currentInboxData.candidates.unshift(stashedItem);
        } else if (!isCand && currentInboxData.advice) {
          currentInboxData.advice.unshift(stashedItem);
        }
        if (isPendingInboxItem(stashedItem)) {
          currentInboxData.pending_count = (currentInboxData.pending_count || 0) + 1;
          updateInboxBadge(currentInboxData.pending_count);
        }
      }
      selectedInboxSection = sec;
      refreshInboxAfterChange(sec);
      writeView();
    });
  }
}

// isPendingInboxItem 是算進待處理數字的項目：沒過期、沒加入待辦，也不在追蹤中的建議。
function isPendingInboxItem(item) {
  return !item.expired && !adviceHasTodo(item) && !isTrackedAdvice(item);
}

function inboxItemSection(entry) {
  return (entry.kind === 'candidate' ? 'candidate-' : 'advice-') + entry.id;
}

function inboxItemApiBase(entry) {
  return entry.kind === 'candidate' ? `/api/inbox/candidates/${entry.id}` : `/api/inbox/advice/${entry.id}`;
}

function expiredInboxEntries() {
  return partitionInbox(currentInboxData).expItems.map(entry => {
    const list = entry.kind === 'candidate' ? currentInboxData.candidates : currentInboxData.advice;
    return { kind: entry.kind, id: entry.id, item: list.find(item => item.id === entry.id) };
  });
}

function confirmDismissAllExpired() {
  if (inboxDismissAllBusy) return;
  const count = expiredInboxEntries().length;
  if (count === 0) return;
  openConfirmDialog({
    title: `略過 ${count} 則過期項目？`,
    body: '這些項目會從清單移除，完成後可以用提示上的「復原」整批還原。',
    confirmLabel: '全部略過',
    cancelLabel: '取消',
    onConfirm: () => { runDismissAllExpired(); },
  });
}

function removeInboxEntry(entry) {
  if (!currentInboxData) return;
  if (entry.kind === 'candidate') {
    currentInboxData.candidates = (currentInboxData.candidates || []).filter(c => c.id !== entry.id);
  } else {
    currentInboxData.advice = (currentInboxData.advice || []).filter(a => a.id !== entry.id);
  }
}

async function runDismissAllExpired() {
  const entries = expiredInboxEntries();
  if (entries.length === 0 || inboxDismissAllBusy) return;
  inboxDismissAllBusy = true;
  inboxKeepExpiredOpen = true;
  const button = el('inbox-expired-dismiss-all');
  if (button) button.disabled = true;

  const dismissed = [];
  let failed = 0;
  for (const entry of entries) {
    try {
      const res = await fetch(inboxItemApiBase(entry) + '/dismiss', { method: 'POST' });
      if (!res.ok) throw new Error('略過失敗');
    } catch (err) {
      failed++;
      continue;
    }
    dismissed.push(entry);
    removeInboxEntry(entry);
    const sec = inboxItemSection(entry);
    if (selectedInboxSection === sec) {
      refreshInboxAfterChange(findNextInboxSection(sec));
    } else {
      rerenderInboxList();
    }
  }

  inboxDismissAllBusy = false;
  rerenderInboxList();
  inboxKeepExpiredOpen = false;
  writeView();
  const retryButton = el('inbox-expired-dismiss-all');
  if (retryButton && document.activeElement === document.body) retryButton.focus();

  if (dismissed.length === 0) {
    announceInboxMessage(failed + ' 則略過失敗');
    return;
  }
  const text = failed === 0
    ? '已略過 ' + dismissed.length + ' 則過期項目'
    : '已略過 ' + dismissed.length + ' 則，' + failed + ' 則失敗';
  if (typeof showTodoToast === 'function') {
    showTodoToast(text, () => restoreDismissedExpired(dismissed));
  }
}

async function restoreDismissedExpired(entries) {
  const restored = [];
  let failed = 0;
  for (const entry of entries) {
    try {
      const res = await fetch(inboxItemApiBase(entry) + '/restore', { method: 'POST' });
      if (!res.ok) throw new Error('復原失敗');
      restored.push(entry);
    } catch (err) {
      failed++;
    }
  }
  if (currentInboxData) {
    for (const entry of [...restored].reverse()) {
      if (entry.kind === 'candidate') {
        currentInboxData.candidates = [entry.item, ...(currentInboxData.candidates || [])];
      } else {
        currentInboxData.advice = [entry.item, ...(currentInboxData.advice || [])];
      }
    }
  }
  if (restored.length > 0) {
    const hadSelection = !!selectedInboxSection;
    if (!hadSelection) selectedInboxSection = inboxItemSection(restored[0]);
    inboxKeepExpiredOpen = true;
    if (hadSelection) {
      rerenderInboxList();
    } else {
      refreshInboxAfterChange(selectedInboxSection);
    }
    inboxKeepExpiredOpen = false;
    writeView();
  }
  if (failed > 0) throw new Error(failed + ' 則復原失敗');
}

function findNextInboxSection(removedSec) {
  if (!currentInboxData) return null;
  // inboxSections 的順序：過期的排在最後
  const left = inboxSections(partitionInbox(currentInboxData)).filter(sec => sec !== removedSec);
  return left[0] || null;
}

function refreshInboxAfterChange(nextSec) {
  selectedInboxSection = nextSec;
  const tz = TAIWAN_TIMEZONE;
  const groups = partitionInbox(currentInboxData);
  if (inboxSections(groups).length === 0) {
    renderEmptyList();
    renderInboxAllDone(currentInboxData ? currentInboxData.next_digest_at : null, tz);
    return;
  }
  renderInboxList(groups, nextSec, tz);
  renderInboxDetail(nextSec);
}

function renderCandidateDetail(candidate, container, tz) {
  if (typeof stopAdviceThread === 'function') {
    stopAdviceThread();
  }
  container.replaceChildren();

  const backBtn = document.createElement('button');
  backBtn.type = 'button';
  backBtn.className = 'drill-back';
  decorateButton(backBtn, { icon: 'chevron-left', label: '收件匣' });
  backBtn.dataset.tipAlign = 'start';
  container.appendChild(backBtn);

  const isBusy = inboxBusyItems.has(candidate.id);
  const err = candidateErrors.get(candidate.id);

  const head = document.createElement('div');
  head.className = 'inbox-detail-heading';

  const kind = document.createElement('span');
  kind.className = 'inbox-kind-label';
  kind.textContent = candidate.expired ? '已過期的候選 · 仍可處理' : '待確認的候選';

  const h2 = document.createElement('h2');
  h2.id = 'inbox-cand-title';
  h2.className = 'inbox-detail-title';
  h2.textContent = candidate.label;

  head.append(kind, h2);

  const card = document.createElement('div');
  card.className = 'inbox-card';

  const src = document.createElement('span');
  src.className = 'inbox-card-source';
  src.textContent = formatInboxSource(candidate.chat_title, candidate.thread_title, candidate.message_date, tz);

  const body = document.createElement('p');
  body.className = 'inbox-card-body';
  body.textContent = candidate.text || '（原文已超過保留期，只留下摘要）';

  card.append(src, body);

  const errBox = document.createElement('div');
  errBox.id = 'inbox-action-error';
  errBox.className = 'inbox-error';
  if (err) {
    errBox.textContent = err;
    errBox.hidden = false;
  } else {
    errBox.hidden = true;
  }

  const actions = document.createElement('div');
  actions.className = 'inbox-actions-row';

  const acceptBtn = document.createElement('button');
  acceptBtn.type = 'button';
  acceptBtn.id = 'inbox-cand-accept';
  acceptBtn.className = 'inbox-btn-primary';
  acceptBtn.disabled = isBusy;

  if (isBusy) {
    const sp = document.createElement('span');
    sp.className = 'spin';
    sp.style.borderColor = '#71717A';
    sp.style.borderTopColor = '#FFFFFF';
    sp.setAttribute('aria-hidden', 'true');
    acceptBtn.appendChild(sp);
    acceptBtn.appendChild(document.createTextNode('加入中…'));
  } else {
    decorateButton(acceptBtn, { icon: 'plus', label: '加入待辦', withText: true });
  }

  const dismissBtn = document.createElement('button');
  dismissBtn.type = 'button';
  dismissBtn.id = 'inbox-cand-dismiss';
  dismissBtn.className = 'inbox-btn-secondary';
  dismissBtn.disabled = isBusy;
  decorateButton(dismissBtn, { icon: 'x', label: '略過' });

  const statusMsg = document.createElement('span');
  statusMsg.setAttribute('role', 'status');
  statusMsg.className = 'inbox-busy-hint';
  setNamedText(statusMsg, '正在交給{assistant}整理成待辦，可能要十幾秒；可以先處理其他項目。');
  statusMsg.hidden = !isBusy;

  actions.append(acceptBtn, dismissBtn, statusMsg);

  acceptBtn.addEventListener('click', () => handleAcceptCandidate(candidate));
  dismissBtn.addEventListener('click', () => {
    if (typeof handleDismissItem === 'function') {
      handleDismissItem('candidate', candidate.id, candidate.label);
    }
  });

  container.append(head, card, errBox, actions);
}

async function handleAcceptCandidate(candidate) {
  const id = candidate.id;
  clearCandidateError(id);
  inboxBusyItems.add(id);

  const row = document.querySelector(`#inbox-list-items button.inbox-item[data-section="candidate-${id}"]`);
  if (row && !row.querySelector('.spin')) {
    const sp = document.createElement('span');
    sp.className = 'spin';
    sp.setAttribute('aria-hidden', 'true');
    row.querySelector('.inbox-item-title-row')?.appendChild(sp);
  }

  if (selectedInboxSection === 'candidate-' + id) {
    renderInboxDetail('candidate-' + id);
  }

  let res, body;
  try {
    res = await fetch(`/api/inbox/candidates/${id}/accept`, { method: 'POST' });
    body = await res.json().catch(() => ({}));
  } catch (_) {
    inboxBusyItems.delete(id);
    showCandidateError(id, '網路錯誤，請稍後重試');
    if (selectedInboxSection === 'candidate-' + id) renderInboxDetail('candidate-' + id);
    return;
  }

  if (res.ok) {
    inboxBusyItems.delete(id);
    if (currentInboxData && currentInboxData.candidates) {
      currentInboxData.candidates = currentInboxData.candidates.filter(c => c.id !== id);
      if (!candidate.expired && currentInboxData.pending_count > 0) {
        currentInboxData.pending_count--;
        updateInboxBadge(currentInboxData.pending_count);
      }
    }
    const nextSec = findNextInboxSection('candidate-' + id);
    refreshInboxAfterChange(nextSec);
    writeView();
    return;
  }

  inboxBusyItems.delete(id);
  const sp = row?.querySelector('.spin');
  if (sp) sp.remove();

  if (res.status === 400) {
    announceInboxMessage('這則已在 Telegram 處理過');
    await refreshInbox();
    return;
  }

  if (res.status === 504) {
    const msg = ((body && body.error) ? body.error + '，' : '') + '可稍後重新整理確認結果。';
    showCandidateError(id, msg);
    if (selectedInboxSection === 'candidate-' + id) renderInboxDetail('candidate-' + id);
    return;
  }

  const msg = (body && body.error) || '加入失敗';
  showCandidateError(id, msg);
  if (selectedInboxSection === 'candidate-' + id) renderInboxDetail('candidate-' + id);
}

let copyStatusTimer = null;
let currentAdviceId = null;
let currentAdviceItem = null;

// 提議可改的欄位，依詳情頁的順序；list 欄位是字串陣列。
const PROPOSAL_FIELDS = [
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
const PROPOSAL_STALE_NOTE = '建議已有新進展，這份提議是在更新前提出的';

function proposalFieldText(field, value) {
  if (field.text) return field.text(value);
  return Array.isArray(value) ? value.join('\n') : (value || '');
}

// proposalChanges 是提議裡和目前內容不同的欄位。
function proposalChanges(proposal, current) {
  return PROPOSAL_FIELDS.filter(field => proposal[field.key] !== undefined && proposal[field.key] !== null
    && proposalFieldText(field, proposal[field.key]) !== proposalFieldText(field, current[field.key]));
}

// 提議的內容只能以文字節點放入。
function proposalFieldNode(field, currentValue, proposed) {
  const wrap = document.createElement('div');
  wrap.className = 'inbox-proposal-field';
  wrap.dataset.field = field.key;
  const label = document.createElement('div');
  label.className = 'inbox-proposal-label';
  label.textContent = field.label;
  const old = document.createElement('p');
  old.className = 'inbox-proposal-old';
  old.textContent = proposalFieldText(field, currentValue) || '（無）';
  const body = document.createElement('p');
  body.className = 'inbox-proposal-body';
  const text = proposalFieldText(field, proposed);
  if (field.key !== 'reply_draft') {
    body.textContent = text || '（無）';
  } else {
    const diff = diffDraftProposal(proposalFieldText(field, currentValue), text);
    label.textContent += diff.overLimit ? ' · 內容較長，未標示改動處' : ' · 綠色是改動處';
    for (const token of diff.tokens) {
      if (token.type !== 'added') {
        body.appendChild(document.createTextNode(token.text));
        continue;
      }
      const mark = document.createElement('mark');
      mark.className = 'draft-proposal-change';
      mark.textContent = token.text;
      body.appendChild(mark);
    }
  }
  wrap.append(label, old, body);
  return wrap;
}

// 採用後清單與詳情照提議重畫。
function applyAdoptedProposal(advice, proposal, changes) {
  const title = adoptedAdviceTitle(advice, proposal);
  for (const field of changes) advice[field.key] = proposal[field.key];
  advice.title = title;
  redrawAdvice(advice);
}

function updateAdviceDetailProposal(proposal, currentReplyDraft) {
  const root = el('inbox-proposal-root');
  if (!root) return;
  root.replaceChildren();

  const advice = currentAdviceItem;
  if (!proposal || !advice) return;
  const current = { ...advice, reply_draft: currentReplyDraft || advice.reply_draft };
  const changes = proposalChanges(proposal, current);
  if (changes.length === 0) return;

  const box = document.createElement('section');
  box.className = 'inbox-proposal-box';
  setNamedAttribute(box, 'aria-label', '{assistant}提議的更新');

  const title = document.createElement('div');
  title.className = 'inbox-proposal-title';
  setNamedText(title, '{assistant}提議的更新');
  box.appendChild(title);

  if (proposal.stale) {
    const stale = document.createElement('p');
    stale.className = 'inbox-proposal-stale';
    stale.textContent = PROPOSAL_STALE_NOTE;
    box.appendChild(stale);
  }
  for (const field of changes) box.appendChild(proposalFieldNode(field, current[field.key], proposal[field.key]));

  const errEl = document.createElement('p');
  errEl.id = 'inbox-proposal-error';
  errEl.className = 'inbox-proposal-error';
  errEl.setAttribute('role', 'alert');
  errEl.hidden = true;

  const actions = document.createElement('div');
  actions.className = 'inbox-proposal-actions';

  const adoptBtn = document.createElement('button');
  adoptBtn.type = 'button';
  adoptBtn.id = 'inbox-proposal-adopt';
  adoptBtn.className = 'inbox-proposal-adopt-btn';
  adoptBtn.textContent = '採用提議';

  const keepBtn = document.createElement('button');
  keepBtn.type = 'button';
  keepBtn.id = 'inbox-proposal-keep';
  keepBtn.className = 'inbox-proposal-keep-btn';
  keepBtn.textContent = '保留原本';

  actions.append(adoptBtn, keepBtn);
  box.append(errEl, actions);
  root.appendChild(box);

  const decide = async (action, failure, done) => {
    adoptBtn.disabled = true;
    keepBtn.disabled = true;
    errEl.hidden = true;
    try {
      const res = await fetch(`/api/inbox/advice/${advice.id}/proposal/${action}`, { method: 'POST' });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || failure);
      }
      box.remove();
      done();
    } catch (e) {
      errEl.textContent = e.message || failure;
      errEl.hidden = false;
      adoptBtn.disabled = false;
      keepBtn.disabled = false;
    }
  };

  adoptBtn.addEventListener('click', () => decide('adopt', '採用失敗', () => {
    applyAdoptedProposal(advice, proposal, changes);
    announceInboxMessage('已採用提議');
  }));
  keepBtn.addEventListener('click', () => decide('discard', '保留失敗', () => {
    if (typeof refreshAdviceThread === 'function') refreshAdviceThread();
  }));
}

function updateAdviceDetailAnswers(answers) {
  const ol = el('inbox-advice-questions');
  if (!ol) return;

  const items = ol.querySelectorAll('li');
  items.forEach((li, idx) => {
    const existingBadge = li.querySelector('.inbox-question-answered-badge');
    if (existingBadge) existingBadge.remove();
    const existingAnswer = li.querySelector('.inbox-question-answer-text');
    if (existingAnswer) existingAnswer.remove();

    const ans = answers ? (answers[String(idx)] || answers[idx]) : null;
    if (ans) {
      const badge = document.createElement('span');
      badge.className = 'inbox-question-answered-badge';
      badge.textContent = '✓ 已回答';
      li.appendChild(badge);

      const p = document.createElement('p');
      p.className = 'inbox-question-answer-text';
      p.appendChild(document.createTextNode(ans));
      li.appendChild(p);
    }
  });
}

// 自動詢問已經代回過的次數；沒有就不畫。
function adviceAskedPill(advice) {
  const pill = document.createElement('span');
  pill.id = 'inbox-advice-asked';
  pill.className = 'inbox-asked-pill';
  pill.textContent = '已代回 ' + advice.auto_ask_count + '/3';
  return pill;
}

function adviceWaitingPill() {
  const pill = document.createElement('span');
  pill.id = 'inbox-advice-waiting';
  pill.className = 'inbox-waiting-pill';
  pill.textContent = ADVICE_WAITING_LABEL;
  return pill;
}

function renderAdviceDetail(advice, container, tz) {
  const restoreMemoFocus = currentAdviceId === advice.id ? holdMemoFocus() : () => {};
  const restoreTrackingFocus = currentAdviceId === advice.id ? holdTrackingFocus() : () => {};
  currentAdviceId = advice.id;
  currentAdviceItem = advice;

  const mainCol = document.createElement('div');
  mainCol.className = 'inbox-detail-main';

  // 同一張建議重畫時只換主欄；討論面板必須留在畫面上，輸入中的文字、焦點與組字才會保留
  const keptAside = container.querySelector(`#inbox-thread-root[data-advice-id="${advice.id}"]`);
  if (keptAside) {
    keptAside.previousElementSibling.replaceWith(mainCol);
  } else {
    container.replaceChildren();

    const backBtn = document.createElement('button');
    backBtn.type = 'button';
    backBtn.className = 'drill-back';
    decorateButton(backBtn, { icon: 'chevron-left', label: '收件匣' });
    backBtn.dataset.tipAlign = 'start';
    container.appendChild(backBtn);

    const layout = document.createElement('div');
    layout.className = 'inbox-advice-layout';

    const asideCol = document.createElement('div');
    asideCol.id = 'inbox-thread-root';
    asideCol.className = 'inbox-detail-aside';

    layout.append(mainCol, asideCol);
    container.appendChild(layout);
  }

  // 1. 標題與來源
  const head = document.createElement('div');
  head.className = 'inbox-detail-heading';

  const metaRow = document.createElement('div');
  metaRow.className = 'inbox-advice-meta';

  const tag = document.createElement('span');
  tag.className = 'inbox-tag';
  tag.textContent = '建議 ' + formatEntityRef('advice', advice.id);

  const src = document.createElement('span');
  src.className = 'inbox-card-source';
  src.textContent = '來源：' + formatInboxSource(advice.chat_title, advice.thread_title, advice.sent_at, tz);

  metaRow.append(tag, adviceKindButton(advice), ...(advice.auto_ask_count > 0 ? [adviceAskedPill(advice)] : []), ...(advice.awaiting_owner ? [adviceWaitingPill()] : []), src);

  const h2 = document.createElement('h2');
  h2.className = 'inbox-detail-title';
  h2.textContent = adviceHeading(advice) || ('建議 ' + formatEntityRef('advice', advice.id));

  head.append(metaRow, h2);
  mainCol.appendChild(head);

  // 2. 摘要
  const summarySec = document.createElement('section');
  summarySec.className = 'inbox-detail-section';
  summarySec.setAttribute('aria-label', '摘要');
  const sumH3 = document.createElement('h3');
  sumH3.className = 'inbox-section-title';
  sumH3.textContent = '摘要';
  const sumP = document.createElement('p');
  sumP.className = 'inbox-section-body';
  sumP.textContent = advice.summary || '';
  summarySec.append(sumH3, sumP);
  mainCol.appendChild(summarySec);
  if (isTrackedAdvice(advice) && !adviceHasTodo(advice)) mainCol.appendChild(adviceTrackingSection(advice));
  mainCol.appendChild(advicePhotoSection(advice.id));

  // 3. 事實（有才顯示）
  const hasFacts = advice.facts && (typeof advice.facts === 'string' ? advice.facts.trim() !== '' : advice.facts.length > 0);
  if (hasFacts) {
    const factsSec = document.createElement('section');
    factsSec.id = 'inbox-advice-facts';
    factsSec.className = 'inbox-detail-section';
    factsSec.setAttribute('aria-label', '事實');
    const fH3 = document.createElement('h3');
    fH3.className = 'inbox-section-title';
    fH3.textContent = '事實';
    const fP = document.createElement('p');
    fP.className = 'inbox-section-body';
    fP.textContent = typeof advice.facts === 'string' ? advice.facts : advice.facts.join('\n');
    factsSec.append(fH3, fP);
    mainCol.appendChild(factsSec);
  }

  // 4. 下一步建議
  const nextSec = document.createElement('section');
  nextSec.className = 'inbox-detail-section inbox-next-step';
  nextSec.setAttribute('aria-label', '下一步建議');
  const nH3 = document.createElement('h3');
  nH3.className = 'inbox-next-step-title';
  nH3.textContent = '下一步建議';
  const nP = document.createElement('p');
  nP.className = 'inbox-section-body';
  nP.textContent = advice.next_step || '';
  nextSec.append(nH3, nP);
  // 知會卡與由知會轉成的待辦卡沒有下一步，空的待辦段落不顯示
  const sparse = isInformationalAdvice(advice) || !advice.next_step;
  if (!sparse) mainCol.appendChild(nextSec);

  // 5. 待釐清問題
  const questions = advice.questions || [];
  const qSec = document.createElement('section');
  qSec.className = 'inbox-detail-section';
  qSec.setAttribute('aria-label', '待釐清問題');
  const qH3 = document.createElement('h3');
  qH3.className = 'inbox-section-title';
  qH3.textContent = '待釐清問題 · ' + questions.length;
  const qOl = document.createElement('ol');
  qOl.id = 'inbox-advice-questions';
  qOl.className = 'inbox-questions-list';
  for (const q of questions) {
    const li = document.createElement('li');
    li.textContent = q;
    qOl.appendChild(li);
  }
  qSec.append(qH3, qOl);
  if (questions.length || !sparse) mainCol.appendChild(qSec);

  // 6. 回覆草稿（必須以文字節點插入，不可用 innerHTML）
  const draftCard = document.createElement('div');
  draftCard.className = 'inbox-card inbox-draft-card';

  const draftHead = document.createElement('div');
  draftHead.className = 'inbox-draft-head';

  const draftHeading = document.createElement('span');
  draftHeading.id = 'inbox-draft-heading';
  draftHeading.className = 'inbox-draft-heading';
  draftHeading.textContent = '回覆草稿';

  const copyWrap = document.createElement('div');
  copyWrap.className = 'inbox-copy-wrap';

  const copyStatus = document.createElement('span');
  copyStatus.id = 'inbox-copy-status';
  copyStatus.setAttribute('role', 'status');
  copyStatus.className = 'inbox-copy-status';

  const copyBtn = document.createElement('button');
  copyBtn.type = 'button';
  copyBtn.id = 'inbox-advice-copy';
  copyBtn.className = 'inbox-btn-secondary inbox-btn-small';
  decorateButton(copyBtn, { icon: 'copy', label: '複製草稿' });
  copyBtn.dataset.tipAlign = 'end';

  copyWrap.append(copyStatus, copyBtn);
  draftHead.append(draftHeading, copyWrap);

  const rawDraft = advice.reply_draft || '';
  const draftP = document.createElement('p');
  draftP.id = 'inbox-advice-draft';
  draftP.className = 'inbox-draft-body';

  const parts = rawDraft.split(/(\[請填入[^\]]*\])/g);
  let placeholderCount = 0;
  for (const part of parts) {
    if (!part) continue;
    if (/^\[請填入[^\]]*\]$/.test(part)) {
      placeholderCount++;
      const mark = document.createElement('mark');
      mark.className = 'draft-placeholder';
      mark.appendChild(document.createTextNode(part));
      draftP.appendChild(mark);
    } else {
      draftP.appendChild(document.createTextNode(part));
    }
  }

  if (placeholderCount > 0) {
    const hint = document.createElement('span');
    hint.className = 'inbox-draft-hint';
    hint.textContent = ' · 有 ' + placeholderCount + ' 處要你自己填';
    draftHeading.appendChild(hint);
  }

  // 5.5 草稿提議區
  const proposalRoot = document.createElement('div');
  proposalRoot.id = 'inbox-proposal-root';
  mainCol.appendChild(proposalRoot);

  draftCard.append(draftHead, draftP);
  if (rawDraft || !sparse) mainCol.appendChild(draftCard);

  const memoRoot = document.createElement('div');
  memoRoot.id = 'inbox-memo-root';
  mainCol.appendChild(memoRoot);
  renderAdviceMemo(advice);

  renderAdviceTodoAction(advice, mainCol);

  const relatedRoot = document.createElement('div');
  relatedRoot.id = 'inbox-related-root';
  mainCol.appendChild(relatedRoot);
  loadAdviceRelated(advice);
  loadSavedMemories(advice);
  restoreMemoFocus();
  restoreTrackingFocus();

  copyBtn.addEventListener('click', async () => {
    const statusEl = el('inbox-copy-status');
    try {
      if (!navigator.clipboard || !navigator.clipboard.writeText) {
        throw new Error('Clipboard unavailable');
      }
      const textToCopy = (currentAdviceItem && currentAdviceItem.reply_draft) || rawDraft;
      await navigator.clipboard.writeText(textToCopy);
      if (statusEl) statusEl.textContent = '已複製';
    } catch (_) {
      if (statusEl) statusEl.textContent = '複製失敗';
    }
    clearTimeout(copyStatusTimer);
    copyStatusTimer = setTimeout(() => {
      const s = el('inbox-copy-status');
      if (s) s.textContent = '';
    }, 2000);
  });

  if (typeof renderAdviceThread === 'function') {
    renderAdviceThread(advice.id);
  }
}

window.renderInboxDetail = function(section) {
  const detail = el('inbox-detail');
  if (!detail) return;
  if (!currentInboxData) return;

  const tz = TAIWAN_TIMEZONE;
  const candidates = currentInboxData.candidates || [];
  const advice = currentInboxData.advice || [];

  if (section && section.startsWith('candidate-')) {
    const id = parseInt(section.slice('candidate-'.length), 10);
    const c = candidates.find(item => item.id === id);
    if (c) {
      renderCandidateDetail(c, detail, tz);
      return;
    }
  }

  if (section && section.startsWith('advice-')) {
    const id = parseInt(section.slice('advice-'.length), 10);
    const a = advice.find(item => item.id === id);
    if (a) {
      if (typeof renderAdviceDetail === 'function') {
        renderAdviceDetail(a, detail, tz);
      } else {
        detail.textContent = formatEntityRef('advice', a.id) + ' ' + adviceHeading(a);
      }
      return;
    }
  }
};

window.updateAdviceDetailProposal = updateAdviceDetailProposal;
window.updateAdviceDetailAnswers = updateAdviceDetailAnswers;
