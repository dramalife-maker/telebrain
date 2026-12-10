// 收件匣建議討論面板（和助理討論）
let activeThreadAdviceId = null;
let currentThreadData = null;
let isThreadFetching = false;
let localThinkingAdviceId = null;
// 送出前討論中最大的訊息資料庫 id；0 表示送出前沒有訊息。
let sentBaselineMessageId = 0;
// 討論輸入框的指令清單。整行去前後空白、轉小寫後等於 name 時執行 run，不當訊息送出；run 失敗丟 Error，
// 成功後面板顯示 notice（可含 {assistant}）。name 必須是小寫、以 / 開頭。
const THREAD_COMMANDS = [
  {
    name: '/reset',
    description: '重開這則建議的討論 session',
    run: resetAdviceSession,
    notice: '已重開討論 session，下一則訊息會開新的對話；建議內容與已回答問題仍會帶給{assistant}',
  },
];

async function resetAdviceSession(adviceId) {
  const res = await fetch(`/api/inbox/advice/${adviceId}/session/reset`, { method: 'POST' });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || `重開失敗 (HTTP ${res.status})`);
}

// 指令選單：輸入框開頭是 / 時列出名稱以輸入內容開頭的指令。
function createThreadCommandMenu(textarea) {
  const element = document.createElement('div');
  element.id = 'inbox-thread-commands';
  element.className = 'inbox-thread-commands';
  element.hidden = true;
  const heading = document.createElement('div');
  heading.id = 'inbox-thread-commands-title';
  heading.className = 'inbox-thread-commands-title';
  heading.textContent = '指令';
  const list = document.createElement('div');
  list.id = 'inbox-thread-command-list';
  list.setAttribute('role', 'listbox');
  list.setAttribute('aria-labelledby', heading.id);
  element.append(heading, list);
  textarea.setAttribute('aria-autocomplete', 'list');
  textarea.setAttribute('aria-controls', list.id);

  let matches = [];
  let active = 0;

  const close = () => {
    element.hidden = true;
    textarea.removeAttribute('aria-activedescendant');
  };
  const highlight = (index) => {
    active = (index + matches.length) % matches.length;
    [...list.children].forEach((option, i) => option.setAttribute('aria-selected', String(i === active)));
    textarea.setAttribute('aria-activedescendant', list.children[active].id);
  };
  const fill = (name) => {
    textarea.value = name;
    close();
    textarea.focus();
  };
  const option = (command, index) => {
    const row = document.createElement('div');
    row.id = 'inbox-thread-command-' + index;
    row.className = 'inbox-thread-command';
    row.setAttribute('role', 'option');
    const name = document.createElement('span');
    name.className = 'inbox-thread-command-name';
    name.textContent = command.name;
    const description = document.createElement('span');
    description.className = 'inbox-thread-command-desc';
    description.textContent = command.description;
    row.append(name, description);
    // 焦點必須留在輸入框
    row.addEventListener('mousedown', (e) => e.preventDefault());
    row.addEventListener('click', () => fill(command.name));
    return row;
  };
  const update = () => {
    const typed = textarea.value.toLowerCase();
    matches = typed.startsWith('/') ? THREAD_COMMANDS.filter((command) => command.name.startsWith(typed)) : [];
    if (!matches.length) {
      close();
      return;
    }
    list.replaceChildren(...matches.map(option));
    element.hidden = false;
    highlight(0);
  };
  // 回傳 true 表示按鍵已由選單處理。輸入內容已是反白的指令時，不攔截 Enter、Tab。
  const handleKey = (e) => {
    if (element.hidden) return false;
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      highlight(active + (e.key === 'ArrowDown' ? 1 : -1));
    } else if (e.key === 'Escape') {
      close();
    } else if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey) {
      if (textarea.value.toLowerCase() === matches[active].name) {
        close();
        return false;
      }
      fill(matches[active].name);
    } else {
      return false;
    }
    e.preventDefault();
    e.stopPropagation();
    return true;
  };

  textarea.addEventListener('input', update);
  textarea.addEventListener('blur', close);
  return { element, handleKey };
}

function getLocalDateParts(utcText, tz) {
  if (!utcText) return null;
  let d;
  if (utcText instanceof Date) {
    d = utcText;
  } else {
    const str = String(utcText).trim();
    const iso = str.includes('T') ? (str.endsWith('Z') ? str : str + 'Z') : str.replace(' ', 'T') + 'Z';
    d = new Date(iso);
  }
  if (isNaN(d.getTime())) return null;

  try {
    const dtf = new Intl.DateTimeFormat('en-CA', {
      timeZone: tz || TAIWAN_TIMEZONE,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    });
    const parts = Object.fromEntries(dtf.formatToParts(d).map(p => [p.type, p.value]));
    return {
      year: parts.year,
      month: parts.month,
      day: parts.day,
      hour: parts.hour,
      minute: parts.minute,
      ymd: `${parts.year}-${parts.month}-${parts.day}`,
      md: `${parseInt(parts.month, 10)}/${parseInt(parts.day, 10)}`,
      time: `${parts.hour}:${parts.minute}`,
    };
  } catch (_) {
    return null;
  }
}

function formatThreadDateSeparator(utcText, tz) {
  const msgParts = getLocalDateParts(utcText, tz);
  if (!msgParts) return '';

  const now = new Date();
  const todayParts = getLocalDateParts(now, tz);
  if (!todayParts) return msgParts.md;

  if (msgParts.ymd === todayParts.ymd) {
    return '今天';
  }

  const yesterday = new Date(now.getTime() - 86400000);
  const yesterdayParts = getLocalDateParts(yesterday, tz);
  if (yesterdayParts && msgParts.ymd === yesterdayParts.ymd) {
    return '昨天';
  }

  return msgParts.md;
}

function stopAdviceThread() {
  activeThreadAdviceId = null;
  currentThreadData = null;
  isThreadFetching = false;
  localThinkingAdviceId = null;
  sentBaselineMessageId = 0;
}

async function renderAdviceThread(adviceId) {
  activeThreadAdviceId = adviceId;
  const root = el('inbox-thread-root');
  if (!root) return;
  // 面板已屬於這張建議時只重讀討論
  if (root.dataset.adviceId === String(adviceId)) return refreshAdviceThread();
  root.dataset.adviceId = String(adviceId);

  root.replaceChildren();

  const panel = document.createElement('section');
  panel.className = 'inbox-thread-panel';
  setNamedAttribute(panel, 'aria-label', '和{assistant}討論');

  // Head
  const head = document.createElement('div');
  head.className = 'inbox-thread-head';

  const title = document.createElement('h3');
  title.className = 'inbox-thread-title';
  const titleText = document.createElement('span');
  titleText.append('和', assistantNameNode(), '討論 ' + formatEntityRef('advice', adviceId));
  title.appendChild(titleText);

  const countSpan = document.createElement('span');
  countSpan.id = 'inbox-thread-count';
  countSpan.className = 'inbox-thread-count';
  countSpan.textContent = '0 則';
  title.appendChild(countSpan);

  const sub = document.createElement('span');
  sub.className = 'inbox-thread-sub';
  sub.textContent = `與 Telegram 的「建議 ${formatEntityRef('advice', adviceId)}」同一串，兩邊同步`;

  head.append(title, sub);

  // Messages Scroll Area (column-reverse)
  const messagesArea = document.createElement('div');
  messagesArea.id = 'inbox-thread-messages';
  messagesArea.className = 'inbox-thread-messages';

  const listContainer = document.createElement('div');
  listContainer.id = 'inbox-thread-list';
  listContainer.className = 'inbox-thread-list';

  messagesArea.appendChild(listContainer);

  // Floating '有新訊息' button
  const newMsgBtn = document.createElement('button');
  newMsgBtn.type = 'button';
  newMsgBtn.id = 'inbox-thread-new-msg';
  newMsgBtn.className = 'inbox-thread-new-msg-btn';
  newMsgBtn.textContent = '有新訊息';
  newMsgBtn.hidden = true;
  newMsgBtn.addEventListener('click', () => {
    messagesArea.scrollTop = 0;
    newMsgBtn.hidden = true;
  });

  messagesArea.appendChild(newMsgBtn);

  // Error Alert
  const errorBox = document.createElement('div');
  errorBox.id = 'inbox-thread-error';
  errorBox.className = 'inbox-thread-error';
  errorBox.setAttribute('role', 'alert');
  errorBox.hidden = true;

  // 面板本身的提示，不是討論訊息。
  const noticeBox = document.createElement('div');
  noticeBox.id = 'inbox-thread-notice';
  noticeBox.className = 'inbox-thread-notice';
  noticeBox.setAttribute('role', 'status');
  noticeBox.hidden = true;

  // Footer / Input Area
  const footer = document.createElement('div');
  footer.className = 'inbox-thread-footer';

  const label = document.createElement('label');
  label.htmlFor = 'inbox-thread-input';
  label.className = 'visually-hidden';
  label.textContent = `回覆建議 ${formatEntityRef('advice', adviceId)}`;

  const textarea = document.createElement('textarea');
  textarea.id = 'inbox-thread-input';
  textarea.className = 'inbox-thread-input';
  textarea.rows = 2;
  textarea.placeholder = '回答問題或要求改草稿…（Enter 送出，Shift+Enter 換行）';

  const sendBtn = document.createElement('button');
  sendBtn.type = 'submit';
  sendBtn.id = 'inbox-thread-send';
  sendBtn.className = 'inbox-thread-send-btn';
  decorateButton(sendBtn, { icon: 'send', label: '送出', withText: true });

  const commandMenu = createThreadCommandMenu(textarea);
  footer.append(commandMenu.element, label, textarea, sendBtn);

  panel.append(head, messagesArea, errorBox, noticeBox, footer);
  root.appendChild(panel);

  // Send action
  const doSend = async () => {
    const text = textarea.value.trim();
    if (!text) return;
    if (sendBtn.disabled) return;

    sendBtn.disabled = true;
    errorBox.hidden = true;
    errorBox.textContent = '';
    noticeBox.hidden = true;

    const baselineId = maxThreadMessageId(currentThreadData && currentThreadData.messages);

    try {
      const command = THREAD_COMMANDS.find((candidate) => candidate.name === text.toLowerCase());
      if (command) {
        await command.run(adviceId);
        textarea.value = '';
        setNamedText(noticeBox, command.notice);
        noticeBox.hidden = false;
        return;
      }

      const res = await fetch(`/api/inbox/advice/${adviceId}/messages`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ text }),
      });
      const data = await res.json().catch(() => ({}));
      if (res.status === 202) {
        textarea.value = '';
        localThinkingAdviceId = adviceId;
        sentBaselineMessageId = baselineId;
        updateThinkingDisplay(true);
        await refreshAdviceThread();
      } else {
        const errText = data.error || `送出失敗 (HTTP ${res.status})`;
        errorBox.textContent = errText;
        errorBox.hidden = false;
      }
    } catch (err) {
      errorBox.textContent = err.message || '網路錯誤，送出失敗';
      errorBox.hidden = false;
    } finally {
      sendBtn.disabled = false;
    }
  };

  sendBtn.addEventListener('click', (e) => {
    e.preventDefault();
    doSend();
  });

  textarea.addEventListener('keydown', (e) => {
    // 輸入法組字中的按鍵屬於輸入法
    if (e.isComposing || e.keyCode === 229) return;
    if (commandMenu.handleKey(e)) return;
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      doSend();
    }
  });

  await refreshAdviceThread();
}

function maxThreadMessageId(messages) {
  return (messages || []).reduce((max, m) => (m.id > max ? m.id : max), 0);
}

function updateThinkingDisplay(isThinking) {
  let thinkingEl = el('inbox-thread-thinking');
  if (isThinking) {
    if (!thinkingEl) {
      const listContainer = el('inbox-thread-list');
      if (listContainer) {
        thinkingEl = document.createElement('div');
        thinkingEl.id = 'inbox-thread-thinking';
        thinkingEl.className = 'inbox-thread-thinking';
        thinkingEl.setAttribute('role', 'status');

        const sp = document.createElement('span');
        sp.className = 'spin';
        sp.setAttribute('aria-hidden', 'true');

        const text = document.createElement('span');
        setNamedText(text, '{assistant}思考中，可以先去處理其他項目');
        thinkingEl.append(sp, text);
        listContainer.appendChild(thinkingEl);
      }
    } else {
      thinkingEl.hidden = false;
    }
  } else if (thinkingEl) {
    thinkingEl.hidden = true;
  }
}

async function refreshAdviceThread() {
  if (!activeThreadAdviceId) return;
  if (isThreadFetching) return;
  isThreadFetching = true;

  const currentId = activeThreadAdviceId;
  const messagesArea = el('inbox-thread-messages');
  const wasAtBottom = messagesArea ? Math.abs(messagesArea.scrollTop) <= 24 : true;
  const prevScrollTop = messagesArea ? messagesArea.scrollTop : 0;

  try {
    const res = await fetch(`/api/inbox/advice/${currentId}/thread`);
    if (!res.ok) {
      if (currentId === activeThreadAdviceId) {
        const errBox = el('inbox-thread-error');
        if (errBox && !currentThreadData) {
          errBox.textContent = '無法載入討論';
          errBox.hidden = false;
        }
      }
      return;
    }
    const data = await res.json();
    if (!data || !data.ok || currentId !== activeThreadAdviceId) return;

    currentThreadData = data;
    renderThreadMessages(adviceThreadEntries(data), wasAtBottom, prevScrollTop);

    // Thinking state
    let isThinking = !!data.busy;
    if (localThinkingAdviceId === currentId) {
      const hasBrainAfterSent = (data.messages || []).some(
        m => m.role === 'brain' && m.id > sentBaselineMessageId
      );
      if (hasBrainAfterSent) {
        localThinkingAdviceId = null;
        sentBaselineMessageId = 0;
        isThinking = !!data.busy;
      } else {
        isThinking = true;
      }
    }
    updateThinkingDisplay(isThinking);

    // Sync proposal and answered questions with detail view if functions exist
    if (typeof updateAdviceDetailProposal === 'function') {
      updateAdviceDetailProposal(data.proposal, data.reply_draft);
    }
    if (typeof updateAdviceDetailAnswers === 'function') {
      updateAdviceDetailAnswers(data.answers);
    }
    if (typeof updateAdviceSendControls === 'function') {
      updateAdviceSendControls(data);
    }
  } catch (err) {
    console.error('[thread.js] error in refreshAdviceThread:', err);
  } finally {
    isThreadFetching = false;
  }
}

// 代發紀錄的一則：標明「你代發」或「助理代問」，失敗的另寫原因。
function outboundThreadMessage(record, tz) {
  const msgWrap = document.createElement('div');
  msgWrap.className = 'inbox-thread-msg';
  msgWrap.dataset.role = record.origin === 'auto' ? 'auto-ask' : 'owner-send';
  msgWrap.dataset.status = record.status;

  const who = document.createElement('span');
  who.className = 'inbox-thread-who';
  who.textContent = adviceOutboundLabel(record);

  const bubble = document.createElement('p');
  bubble.className = 'inbox-thread-bubble';
  bubble.textContent = record.text;

  const meta = document.createElement('span');
  meta.className = 'inbox-thread-meta';
  const time = (getLocalDateParts(record.created_at, tz) || {}).time || '';
  meta.textContent = time + (record.status === 'sent' && record.destination ? ' · 已發到 ' + record.destination : record.status === 'pending' ? ' · 送出中' : '');

  msgWrap.append(who, bubble);
  if (record.status === 'failed' || record.status === 'rejected') {
    const failure = document.createElement('span');
    failure.className = 'inbox-thread-send-error';
    failure.textContent = '未送出：' + (record.error || '送出失敗');
    msgWrap.appendChild(failure);
  }
  msgWrap.appendChild(meta);
  return msgWrap;
}

function renderThreadMessages(entries, wasAtBottom, prevScrollTop) {
  const listContainer = el('inbox-thread-list');
  const countEl = el('inbox-thread-count');
  const messagesArea = el('inbox-thread-messages');
  const newMsgBtn = el('inbox-thread-new-msg');
  if (!listContainer) return;

  if (countEl) {
    countEl.textContent = `${entries.length} 則`;
  }

  try {
  const prevCount = listContainer.querySelectorAll('.inbox-thread-msg').length;
  listContainer.replaceChildren();

  if (entries.length === 0) {
    const emptyP = document.createElement('p');
    emptyP.className = 'inbox-thread-empty';
    setNamedText(emptyP, '還沒有討論。回答左邊的問題或要求改草稿，{assistant}會提議新版草稿；在 Telegram 回覆那則訊息也會出現在這裡。');
    listContainer.appendChild(emptyP);
    if (newMsgBtn) newMsgBtn.hidden = true;
    return;
  }

  const tz = TAIWAN_TIMEZONE;
  let lastSep = null;

  for (const entry of entries) {
    const m = entry.item;
    const sepText = formatThreadDateSeparator(m.created_at, tz);
    if (sepText && sepText !== lastSep) {
      lastSep = sepText;
      const sep = document.createElement('div');
      sep.className = 'inbox-thread-date-sep';

      const lineLeft = document.createElement('span');
      lineLeft.className = 'inbox-thread-sep-line';

      const textSpan = document.createElement('span');
      textSpan.className = 'inbox-thread-sep-text';
      textSpan.textContent = sepText;

      const lineRight = document.createElement('span');
      lineRight.className = 'inbox-thread-sep-line';

      sep.append(lineLeft, textSpan, lineRight);
      listContainer.appendChild(sep);
    }

    if (entry.type === 'outbound') {
      listContainer.appendChild(outboundThreadMessage(m, tz));
      continue;
    }

    const msgWrap = document.createElement('div');
    msgWrap.className = 'inbox-thread-msg';
    msgWrap.dataset.role = m.role;

    const bubble = document.createElement('p');
    bubble.className = 'inbox-thread-bubble';
    bubble.textContent = m.text; // STRICT text node

    const meta = document.createElement('span');
    meta.className = 'inbox-thread-meta';
    const parts = getLocalDateParts(m.created_at, tz);
    const timeText = parts ? parts.time : '';
    const viaText = m.via === 'console' ? '控制台' : 'Telegram';
    meta.textContent = `${timeText} · ${viaText}`;

    msgWrap.append(bubble, meta);
    listContainer.appendChild(msgWrap);
  }

  // Scroll management
  if (messagesArea) {
    if (wasAtBottom) {
      messagesArea.scrollTop = 0;
      if (newMsgBtn) newMsgBtn.hidden = true;
    } else {
      if (typeof prevScrollTop === 'number') {
        messagesArea.scrollTop = prevScrollTop;
      }
      if (entries.length > prevCount && prevCount > 0) {
        if (newMsgBtn) newMsgBtn.hidden = false;
      }
    }
  }
  } catch (err) {
    console.error('[renderThreadMessages] error:', err);
  }
}

window.renderAdviceThread = renderAdviceThread;
window.refreshAdviceThread = refreshAdviceThread;
window.stopAdviceThread = stopAdviceThread;
