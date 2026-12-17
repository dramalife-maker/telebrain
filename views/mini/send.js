// 建議一鍵代發（手機版）：回覆草稿旁的「送出」、每題旁的「代問」，與從下方滑出的確認面板。
// 路由與控制台是同一個處理函式，通行證就是授權；送出的文字就是確認面板裡最後看到的那一份。

// miniSendTarget 是討論串讀回的送出目的地；還沒讀到討論串時沒有。
function miniSendTarget() {
  return (miniInbox.threadData && miniInbox.threadData.send) || null;
}

function miniSendDestination(send) {
  const parts = adviceSendTargetParts(send);
  const strong = text => miniEl('b', null, text);
  const box = miniEl('div', 'dest');
  box.append('將以', strong('你的帳號'), '傳到 ', strong(parts.chat), '（chat id ' + parts.chatId + '）');
  if (parts.topic) box.append('的話題 ', strong(parts.topic));
  if (parts.quote) box.append('，回覆這一句：', miniEl('div', 'quote', '「' + parts.quote + '」'));
  else box.append('，沒有可回覆的訊息，會直接發在聊天裡。');
  return box;
}

// miniAskButton 是待釐清問題旁的「代問」。
function miniAskButton(advice, index, text, send) {
  const button = miniButton('代問', 'askbtn', () => miniSendSheet({ advice, kind: 'question', index, text, send }));
  button.id = 'mini-ask-' + index;
  button.prepend(iconSvg('ask'));
  return button;
}

// miniDraftSendControls 是回覆草稿標題列的「送出」，與草稿還有未填處時的說明。
function miniDraftSendControls(advice, draft, send) {
  const problem = advicePlaceholderCount(draft) > 0 ? adviceSendProblem(draft) : '';
  const button = miniButton('送出', 'askbtn go', () => miniSendSheet({ advice, kind: 'draft', text: draft, send }));
  button.id = 'mini-send';
  button.disabled = !!problem;
  button.prepend(iconSvg('send'));
  return { button, hint: problem ? miniEl('p', 'note', problem) : null };
}

// title 給了就取代面板標題；notice 給了就先顯示在錯誤區（例如催促草稿沒通過自動檢查的原因）。
function miniSendSheet({ advice, kind, index, text, send, title, notice }) {
  const state = { key: newAdviceSendKey(), busy: false };
  const input = miniEl('textarea');
  input.id = 'mini-send-text';
  input.rows = 5;
  input.value = text;
  input.setAttribute('aria-label', '要送出的內容');
  const problem = miniEl('p', 'note');
  problem.id = 'mini-send-problem';
  const error = miniEl('p', 'form-error');
  error.id = 'mini-send-error';
  error.textContent = notice || '';
  error.hidden = !notice;
  error.setAttribute('role', 'alert');

  const confirm = miniButton('確認送出', 'full', async () => {
    if (state.busy || adviceSendProblem(input.value)) return;
    state.busy = true;
    error.hidden = true;
    sync();
    const payload = { text: input.value.trim(), origin_kind: kind, idempotency_key: state.key };
    if (kind === 'question') payload.question_index = index;
    try {
      await miniApi('POST', '/inbox/advice/' + advice.id + '/send', payload);
    } catch (failure) {
      state.busy = false;
      // 沒連上時不確定有沒有送出，沿用同一個識別；伺服器已回結果的，下一次按是新的一次嘗試
      if (failure.status !== 0 && failure.status !== 409) state.key = newAdviceSendKey();
      error.textContent = failure.status === 0 ? '網路錯誤，不確定有沒有送出；可以再按一次確認送出' : failure.message;
      error.hidden = false;
      sync();
      return;
    }
    close();
    miniHaptic();
    miniToast('已送出');
    miniLoadDetailThread(advice);
  });
  confirm.id = 'mini-send-confirm';

  const sync = () => {
    const reason = adviceSendProblem(input.value);
    problem.textContent = reason;
    confirm.disabled = !!reason || state.busy;
    input.readOnly = state.busy;
  };
  input.addEventListener('input', sync);

  const body = miniEl('div', 'sendbox');
  body.append(miniSendDestination(send), input, problem, error, confirm);
  const close = miniOpenSheet(title || (kind === 'question' ? '代問這一題' : '送出回覆'), body);
  sync();
}
