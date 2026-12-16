// 建議一鍵代發（控制台）：回覆草稿旁的「送出」、每題待釐清問題旁的「代問」，與送出前的確認框。
// 內容只以文字節點放入；送出的文字就是確認框裡最後看到的那一份。
let adviceSendDialog = null;

function adviceSendButton(id, label, icon, primary) {
  const button = document.createElement('button');
  button.type = 'button';
  button.id = id;
  button.className = (primary ? 'inbox-btn-primary' : 'inbox-btn-secondary') + ' inbox-btn-small advice-send-control';
  decorateButton(button, { icon, label, withText: true });
  return button;
}

// 依討論串讀回的 send、answers 與目前的草稿，重畫「送出」與每題未回答問題的「代問」；send 為空（功能關閉）時全部拿掉。
function updateAdviceSendControls(data) {
  document.querySelectorAll('.advice-send-control').forEach(node => node.remove());
  const advice = currentAdviceItem;
  if (!data || !data.send || !advice || advice.id !== activeThreadAdviceId) return;
  const send = data.send;

  const draft = data.reply_draft || '';
  const copyWrap = document.querySelector('.inbox-copy-wrap');
  if (copyWrap && draft.trim()) {
    const button = adviceSendButton('inbox-advice-send', '送出', 'send', true);
    const problem = advicePlaceholderCount(draft) > 0 ? adviceSendProblem(draft) : '';
    button.disabled = !!problem;
    button.addEventListener('click', () => openAdviceSend({ kind: 'draft', text: draft, send, adviceId: advice.id, trigger: button }));
    copyWrap.appendChild(button);
    const body = el('inbox-advice-draft');
    if (problem && body) {
      const hint = document.createElement('p');
      hint.id = 'inbox-advice-send-hint';
      hint.className = 'advice-send-hint advice-send-control';
      hint.textContent = problem;
      body.after(hint);
    }
  }

  const questions = advice.questions || [];
  document.querySelectorAll('#inbox-advice-questions li').forEach((item, index) => {
    if (!questions[index] || adviceQuestionAnswered(data.answers, index)) return;
    const button = adviceSendButton('inbox-advice-ask-' + index, '代問', 'ask', false);
    button.addEventListener('click', () => openAdviceSend({ kind: 'question', index, text: questions[index], send, adviceId: advice.id, trigger: button }));
    item.insertBefore(button, item.childNodes[1] || null);
  });
}

function adviceSendDestination(send) {
  const parts = adviceSendTargetParts(send);
  const box = el('advice-send-dest');
  const strong = text => {
    const node = document.createElement('b');
    node.textContent = text;
    return node;
  };
  const nodes = ['將以', strong('你的帳號'), '傳到 ', strong(parts.chat), '（chat id ' + parts.chatId + '）'];
  if (parts.topic) nodes.push('的話題 ', strong(parts.topic));
  if (parts.quote) {
    nodes.push('，回覆這一句：');
    const quote = document.createElement('div');
    quote.className = 'advice-send-quote';
    quote.textContent = '「' + parts.quote + '」';
    nodes.push(quote);
  } else {
    nodes.push('，沒有可回覆的訊息，會直接發在聊天裡。');
  }
  box.replaceChildren(...nodes.map(node => (typeof node === 'string' ? document.createTextNode(node) : node)));
}

// title 給了就取代確認框標題；notice 給了就先顯示在錯誤區（例如催促草稿沒通過自動檢查的原因）。
function openAdviceSend({ kind, index, text, send, adviceId, trigger, title, notice }) {
  adviceSendDialog = { kind, index, adviceId, key: newAdviceSendKey(), busy: false, trigger };
  el('advice-send-title').textContent = title || (kind === 'question' ? '代問這一題' : '送出回覆');
  adviceSendDestination(send);
  el('advice-send-text').value = text;
  el('advice-send-error').textContent = notice || '';
  el('advice-send-error').hidden = !notice;
  syncAdviceSendDialog();
  el('advice-send-overlay').hidden = false;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = true;
  el('advice-send-text').focus();
}

function closeAdviceSend() {
  const dialog = adviceSendDialog;
  adviceSendDialog = null;
  el('advice-send-overlay').hidden = true;
  const shell = document.querySelector('.shell');
  if (shell) shell.inert = false;
  if (dialog && dialog.trigger && dialog.trigger.isConnected && !dialog.trigger.disabled) dialog.trigger.focus();
}

// 內容有問題時顯示原因並停用「確認送出」；送出中也停用。
function syncAdviceSendDialog() {
  const problem = adviceSendProblem(el('advice-send-text').value);
  const busy = !!(adviceSendDialog && adviceSendDialog.busy);
  el('advice-send-problem').textContent = problem;
  el('advice-send-confirm').disabled = !!problem || busy;
  el('advice-send-cancel').disabled = busy;
  el('advice-send-text').readOnly = busy;
}

async function confirmAdviceSend() {
  const dialog = adviceSendDialog;
  if (!dialog || dialog.busy || adviceSendProblem(el('advice-send-text').value)) return;
  dialog.busy = true;
  el('advice-send-error').hidden = true;
  syncAdviceSendDialog();
  const fail = message => {
    dialog.busy = false;
    el('advice-send-error').textContent = message;
    el('advice-send-error').hidden = false;
    syncAdviceSendDialog();
  };
  let response;
  let body;
  try {
    const tokenResponse = await fetch('/api/inbox/send-token');
    const tokenBody = await tokenResponse.json().catch(() => ({}));
    if (!tokenResponse.ok || !tokenBody.token) {
      fail(adviceSendFailureText(tokenResponse.status, tokenBody));
      return;
    }
    const payload = { text: el('advice-send-text').value.trim(), origin_kind: dialog.kind, idempotency_key: dialog.key };
    if (dialog.kind === 'question') payload.question_index = dialog.index;
    response = await fetch('/api/inbox/advice/' + dialog.adviceId + '/send', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-Telebrain-Send-Token': tokenBody.token },
      body: JSON.stringify(payload),
    });
    body = await response.json().catch(() => ({}));
  } catch (_) {
    // 不確定有沒有送出：沿用同一個識別，再按一次也不會重送
    fail('網路錯誤，不確定有沒有送出；可以再按一次確認送出');
    return;
  }
  if (response.ok) {
    closeAdviceSend();
    announceInboxMessage('已送出');
    if (typeof refreshAdviceThread === 'function') refreshAdviceThread();
    return;
  }
  // 伺服器已經回了結果：下一次按是新的一次嘗試，換一個識別（進行中的那則除外）
  if (response.status !== 409) dialog.key = newAdviceSendKey();
  fail(adviceSendFailureText(response.status, body));
}

setButtonTone(el('advice-send-cancel'), 'danger');
el('advice-send-text').addEventListener('input', syncAdviceSendDialog);
el('advice-send-confirm').addEventListener('click', confirmAdviceSend);
el('advice-send-cancel').addEventListener('click', () => { if (adviceSendDialog && !adviceSendDialog.busy) closeAdviceSend(); });
el('advice-send-overlay').addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    event.preventDefault();
    if (adviceSendDialog && !adviceSendDialog.busy) closeAdviceSend();
    return;
  }
  if (event.key !== 'Tab') return;
  const focusable = [el('advice-send-text'), el('advice-send-cancel'), el('advice-send-confirm')].filter(node => !node.disabled);
  const first = focusable[0];
  const last = focusable[focusable.length - 1];
  if (event.shiftKey && document.activeElement === first) { event.preventDefault(); last.focus(); }
  else if (!event.shiftKey && document.activeElement === last) { event.preventDefault(); first.focus(); }
});

window.updateAdviceSendControls = updateAdviceSendControls;
