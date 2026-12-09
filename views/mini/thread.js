// 建議的討論面板：打開時讀討論串並每 3 秒輪詢，關閉或頁面在背景時停止。
const MINI_THREAD_POLL_MS = 3000;

const MINI_THREAD_COMMANDS = [
  { name: '/reset', description: '重開這則建議的討論 session', notice: '已重開討論 session，下一則訊息會開新的對話；建議內容與已回答問題仍會帶給助理' },
];

function miniMaxMessageId(messages) {
  return (messages || []).reduce((max, message) => (message.id > max ? message.id : max), 0);
}

function miniThreadTime(text) {
  const local = text ? scheduleTimeText(text, TAIWAN_TIMEZONE) : '';
  return local ? local.slice(5) : '';
}

// miniOutboundBubble 是討論裡一則擁有者代發（或助理代問）的訊息，失敗的另寫原因。
function miniOutboundBubble(record) {
  const bubble = miniEl('div', 'b me own' + (record.status === 'failed' || record.status === 'rejected' ? ' failed' : ''));
  bubble.dataset.status = record.status;
  bubble.append(miniEl('div', 'who', adviceOutboundLabel(record)), miniEl('div', null, record.text));
  if (record.status === 'failed' || record.status === 'rejected') bubble.appendChild(miniEl('div', 'send-error', '未送出：' + (record.error || '送出失敗')));
  const time = miniThreadTime(record.created_at);
  const where = record.status === 'sent' && record.destination ? ' · 已發到 ' + record.destination : record.status === 'pending' ? ' · 送出中' : '';
  if (time) bubble.appendChild(miniEl('small', null, time + where));
  return bubble;
}

async function miniThreadOpen(advice) {
  const thread = { messages: [], outbound: [], busy: false, localThinking: false, baseline: 0, timer: null, fetching: false };
  const list = miniEl('div', 'chat');
  list.id = 'mini-thread';
  const thinking = miniEl('div', 'thinking', '助理思考中…');
  thinking.id = 'mini-thinking';
  thinking.hidden = true;
  const notice = miniEl('p', 'note');
  notice.hidden = true;
  const error = miniEl('p', 'form-error');
  error.hidden = true;
  const input = miniEl('input');
  input.type = 'text';
  input.id = 'mini-thread-input';
  input.placeholder = '輸入訊息，/ 看指令';
  input.setAttribute('aria-label', '討論訊息');
  const send = miniButton('', 'sendbtn');
  send.setAttribute('aria-label', '送出');
  send.appendChild(iconSvg('send'));
  const menu = miniEl('div', 'cmds');
  menu.hidden = true;
  const row = miniEl('div', 'inp');
  row.append(input, send);
  const body = miniEl('div');
  body.append(list, thinking, notice, error, menu, row);

  const render = () => {
    const nodes = [];
    const entries = adviceThreadEntries({ messages: thread.messages, outbound: thread.outbound });
    if (entries.length === 0) nodes.push(miniEl('p', 'empty', '還沒有討論。回答問題或要求改草稿，助理會提議新版草稿。'));
    for (const entry of entries) {
      if (entry.type === 'outbound') {
        nodes.push(miniOutboundBubble(entry.item));
        continue;
      }
      const message = entry.item;
      const bubble = miniEl('div', 'b ' + (message.role === 'user' ? 'me' : 'a'));
      bubble.appendChild(miniEl('div', null, message.text));
      const time = miniThreadTime(message.created_at);
      if (time) bubble.appendChild(miniEl('small', null, time));
      nodes.push(bubble);
    }
    const nearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 40;
    list.replaceChildren(...nodes);
    if (nearBottom) list.scrollTop = list.scrollHeight;
    thinking.hidden = !(thread.busy || thread.localThinking);
  };

  const poll = async () => {
    if (thread.fetching || document.visibilityState === 'hidden') return;
    thread.fetching = true;
    try {
      const data = await miniApi('GET', '/inbox/advice/' + advice.id + '/thread');
      if (!thread.closed) {
        thread.messages = data.messages || [];
        thread.outbound = data.outbound || [];
        thread.busy = !!data.busy;
        if (thread.localThinking && thread.messages.some(message => message.role === 'brain' && message.id > thread.baseline)) thread.localThinking = false;
        render();
        miniInbox.threadData = data;
        if (miniInbox.current && miniInbox.current.id === advice.id) miniRenderDetail();
      }
    } catch (failure) {
      if (!thread.closed && thread.messages.length === 0) {
        error.textContent = '無法載入討論';
        error.hidden = false;
      }
    } finally {
      thread.fetching = false;
    }
  };

  const showMenu = () => {
    const typed = input.value.trim().toLowerCase();
    const matches = typed.startsWith('/') ? MINI_THREAD_COMMANDS.filter(command => command.name.startsWith(typed)) : [];
    menu.replaceChildren(...matches.map(command => {
      const item = miniButton(command.name + ' · ' + command.description, 'cmd', () => { input.value = command.name; menu.hidden = true; input.focus(); });
      return item;
    }));
    menu.hidden = matches.length === 0;
  };
  input.addEventListener('input', showMenu);

  const submit = async () => {
    const text = input.value.trim();
    if (!text || send.disabled) return;
    send.disabled = true;
    error.hidden = true;
    notice.hidden = true;
    menu.hidden = true;
    try {
      if (MINI_THREAD_COMMANDS.some(command => command.name === text.toLowerCase())) {
        await miniApi('POST', '/inbox/advice/' + advice.id + '/session/reset');
        input.value = '';
        notice.textContent = MINI_THREAD_COMMANDS[0].notice;
        notice.hidden = false;
        return;
      }
      const baseline = miniMaxMessageId(thread.messages);
      await miniApi('POST', '/inbox/advice/' + advice.id + '/messages', { text });
      input.value = '';
      thread.localThinking = true;
      thread.baseline = baseline;
      render();
      await poll();
    } catch (failure) {
      error.textContent = failure.message;
      error.hidden = false;
    } finally {
      send.disabled = false;
    }
  };
  send.addEventListener('click', submit);
  input.addEventListener('keydown', event => {
    if (event.key === 'Enter' && !event.isComposing) {
      event.preventDefault();
      submit();
    }
  });

  miniOpenSheet('討論 · 建議 ' + formatEntityRef('advice', advice.id), body, () => {
    thread.closed = true;
    clearInterval(thread.timer);
  });
  render();
  await poll();
  if (!thread.closed) thread.timer = setInterval(poll, MINI_THREAD_POLL_MS);
}
