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

async function handleDismissItem(kind, id, title) {
  const isCand = kind === 'candidate';
  const sec = (isCand ? 'candidate-' : 'advice-') + id;
  const dismissUrl = isCand ? `/api/inbox/candidates/${id}/dismiss` : `/api/inbox/advice/${id}/dismiss`;
  const restoreUrl = isCand ? `/api/inbox/candidates/${id}/restore` : `/api/inbox/advice/${id}/restore`;

  let stashedItem = null;
  if (currentInboxData) {
    if (isCand && currentInboxData.candidates) {
      stashedItem = currentInboxData.candidates.find(c => c.id === id);
    } else if (!isCand && currentInboxData.advice) {
      stashedItem = currentInboxData.advice.find(a => a.id === id);
    }
  }

  try {
    const res = await fetch(dismissUrl, { method: 'POST' });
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

  if (currentInboxData) {
    if (isCand && currentInboxData.candidates) {
      currentInboxData.candidates = currentInboxData.candidates.filter(c => c.id !== id);
    } else if (!isCand && currentInboxData.advice) {
      currentInboxData.advice = currentInboxData.advice.filter(a => a.id !== id);
    }
    if (stashedItem && !stashedItem.expired && currentInboxData.pending_count > 0) {
      currentInboxData.pending_count--;
      updateInboxBadge(currentInboxData.pending_count);
    }
  }

  const nextSec = findNextInboxSection(sec);
  refreshInboxAfterChange(nextSec);
  writeView();

  if (typeof showTodoToast === 'function') {
    showTodoToast('已略過「' + title + '」', async () => {
      const res = await fetch(restoreUrl, { method: 'POST' });
      if (!res.ok) throw new Error('復原失敗');

      if (stashedItem && currentInboxData) {
        if (isCand && currentInboxData.candidates) {
          currentInboxData.candidates.unshift(stashedItem);
        } else if (!isCand && currentInboxData.advice) {
          currentInboxData.advice.unshift(stashedItem);
        }
        if (!stashedItem.expired) {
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

function findNextInboxSection(removedSec) {
  if (!currentInboxData) return null;
  const candidates = currentInboxData.candidates || [];
  const advice = currentInboxData.advice || [];

  const live = [
    ...candidates.map(c => ({ id: 'candidate-' + c.id, exp: c.expired })),
    ...advice.map(a => ({ id: 'advice-' + a.id, exp: a.expired })),
  ].filter(x => x.id !== removedSec);

  const unexpired = live.filter(x => !x.exp);
  if (unexpired.length > 0) return unexpired[0].id;
  if (live.length > 0) return live[0].id;
  return null;
}

function refreshInboxAfterChange(nextSec) {
  selectedInboxSection = nextSec;
  const tz = inboxTimezone();
  const candidates = (currentInboxData && currentInboxData.candidates) || [];
  const advice = (currentInboxData && currentInboxData.advice) || [];

  const activeCand = candidates.filter(c => !c.expired);
  const activeAdv = advice.filter(a => !a.expired);
  const expItems = [
    ...candidates.filter(c => c.expired).map(c => ({ ...c, kind: 'candidate' })),
    ...advice.filter(a => a.expired).map(a => ({ ...a, kind: 'advice' })),
  ];

  if (activeCand.length === 0 && activeAdv.length === 0 && expItems.length === 0) {
    renderEmptyList();
    renderInboxAllDone(currentInboxData ? currentInboxData.next_digest_at : null, tz);
    return;
  }

  const isSelectedExpired = expItems.some(x => (x.kind === 'candidate' ? 'candidate-' : 'advice-') + x.id === nextSec);
  renderInboxList(activeCand, activeAdv, expItems, nextSec, isSelectedExpired, tz);
  renderInboxDetail(nextSec);
}

function renderCandidateDetail(candidate, container, tz) {
  container.replaceChildren();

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
    acceptBtn.textContent = '加入待辦';
  }

  const dismissBtn = document.createElement('button');
  dismissBtn.type = 'button';
  dismissBtn.id = 'inbox-cand-dismiss';
  dismissBtn.className = 'inbox-btn-secondary';
  dismissBtn.disabled = isBusy;
  dismissBtn.textContent = '略過';

  const statusMsg = document.createElement('span');
  statusMsg.setAttribute('role', 'status');
  statusMsg.className = 'inbox-busy-hint';
  statusMsg.textContent = '正在交給大腦整理成待辦，可能要十幾秒；可以先處理其他項目。';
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

function renderAdviceDetail(advice, container, tz) {
  container.replaceChildren();

  // 1. 標題與來源
  const head = document.createElement('div');
  head.className = 'inbox-detail-heading';

  const metaRow = document.createElement('div');
  metaRow.className = 'inbox-advice-meta';

  const tag = document.createElement('span');
  tag.className = 'inbox-tag';
  tag.textContent = '建議 #' + advice.id;

  const src = document.createElement('span');
  src.className = 'inbox-card-source';
  src.textContent = '來源：' + formatInboxSource(advice.chat_title, advice.thread_title, advice.sent_at, tz);

  metaRow.append(tag, src);

  const h2 = document.createElement('h2');
  h2.className = 'inbox-detail-title';
  h2.textContent = advice.summary || ('建議 #' + advice.id);

  head.append(metaRow, h2);
  container.appendChild(head);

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
  container.appendChild(summarySec);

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
    container.appendChild(factsSec);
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
  container.appendChild(nextSec);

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
  container.appendChild(qSec);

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
  copyBtn.textContent = '複製草稿';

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

  draftCard.append(draftHead, draftP);
  container.appendChild(draftCard);

  copyBtn.addEventListener('click', async () => {
    const statusEl = el('inbox-copy-status');
    try {
      if (!navigator.clipboard || !navigator.clipboard.writeText) {
        throw new Error('Clipboard unavailable');
      }
      await navigator.clipboard.writeText(rawDraft);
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

  // 7. 略過按鈕
  const dismissWrap = document.createElement('div');
  const dismissBtn = document.createElement('button');
  dismissBtn.type = 'button';
  dismissBtn.id = 'inbox-advice-dismiss';
  dismissBtn.className = 'inbox-btn-secondary';
  dismissBtn.textContent = '略過';
  dismissBtn.addEventListener('click', () => {
    if (typeof handleDismissItem === 'function') {
      handleDismissItem('advice', advice.id, advice.summary || ('建議 #' + advice.id));
    }
  });
  dismissWrap.appendChild(dismissBtn);
  container.appendChild(dismissWrap);
}

window.renderInboxDetail = function(section) {
  const detail = el('inbox-detail');
  if (!detail) return;
  if (!currentInboxData) return;

  const tz = inboxTimezone();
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
        detail.textContent = '#' + a.id + ' ' + (a.summary || '');
      }
      return;
    }
  }
};
