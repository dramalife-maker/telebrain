// 工作室頁籤與決定詳情頁：只列出和回答在等擁有者的決定，沒有其他工作室功能。
const MINI_DECISION_HANDLED = '這項決定已經處理過了';
const MINI_DECISION_MAX_CHARS = 2000;
const MINI_STEP_PILLS = { done: ['st-done', '完成'], doing: ['st-doing', '進行中'], todo: ['st-open', '未開始'] };

const miniStudio = {
  // GET /studio-decisions 的清單；null 是還沒讀到
  decisions: null,
  // 打開的那一項：GET /studio-decisions/{id} 的內容
  current: null,
  // 最後一次要打開的編號；較早的回應晚到時不蓋過它
  opening: 0,
  closeDetail: null,
};

// miniIsHandled 說明錯誤是不是「這一項不在等了」：答過、換成新問題、任務結束（409）或任務刪除（404）。
function miniIsHandled(error) {
  return error instanceof MiniApiError && (error.status === 409 || error.status === 404);
}

// miniWaitedText 是一項決定等了多久。
function miniWaitedText(askedAt) {
  const minutes = Math.floor((Date.now() - Date.parse(askedAt)) / 60000);
  if (!(minutes >= 1)) return '剛剛問的';
  if (minutes < 60) return '等了 ' + minutes + ' 分鐘';
  const hours = Math.floor(minutes / 60);
  return hours < 24 ? '等了 ' + hours + ' 小時' : '等了 ' + Math.floor(hours / 24) + ' 天';
}

async function miniStudioLoad() {
  const data = await miniApi('GET', '/studio-decisions');
  miniStudio.decisions = data.decisions || [];
  miniTabBadge('studio', miniStudio.decisions.length);
}

async function miniStudioShow() {
  try {
    await miniStudioLoad();
  } catch (error) {
    miniError(error);
  }
  if (miniCurrentTab !== 'studio') return;
  miniRenderDecisions();
  const open = miniStudio.current;
  if (open && miniStudio.decisions && !miniStudio.decisions.some(entry => entry.id === open.decision.id)) miniDecisionHandled();
}

function miniRenderDecisions() {
  const body = document.getElementById('mini-body');
  if (!miniStudio.decisions) {
    body.replaceChildren(makeEl('p', 'empty', '無法讀取工作室的決定'));
    return;
  }
  if (miniStudio.decisions.length === 0) {
    body.replaceChildren(makeEl('p', 'empty', '沒有在等你的決定'));
    return;
  }
  const list = makeEl('div', 'group');
  for (const decision of miniStudio.decisions) {
    const row = makeEl('div', 'row tap');
    row.tabIndex = 0;
    row.setAttribute('role', 'button');
    row.dataset.id = String(decision.id);
    const text = makeEl('div', 't');
    text.append(makeEl('div', 'ttl', decision.question), makeEl('div', 'sub', decision.studio_name + ' · ' + decision.task_title), makeEl('div', 'sub', miniWaitedText(decision.asked_at)));
    row.append(text, iconSvg('chevron-right'));
    const open = () => miniDecisionOpen(decision.id);
    row.addEventListener('click', open);
    row.addEventListener('keydown', event => { if (event.key === 'Enter') open(); });
    list.appendChild(row);
  }
  body.replaceChildren(makeEl('div', 'sec-title', '等你決定 · ' + miniStudio.decisions.length), list);
}

// 詳情頁 ----------------------------------------------------------------

async function miniDecisionOpen(id) {
  miniStudio.opening = id;
  let detail;
  try {
    detail = await miniApi('GET', '/studio-decisions/' + id);
  } catch (error) {
    if (miniStudio.opening !== id) return;
    if (miniIsHandled(error)) miniDecisionHandled();
    else miniError(error);
    return;
  }
  if (miniStudio.opening !== id || miniCurrentTab !== 'studio') return;
  if (!miniStudio.current) {
    miniStudio.closeDetail = miniDecisionClose;
    miniPushLayer(miniStudio.closeDetail);
  }
  miniStudio.current = detail;
  document.getElementById('mini-decision').hidden = false;
  miniSetHash('studio/' + id);
  miniRenderDecision(detail);
}

// miniDecisionClose 關掉詳情、回到清單；選了沒送的不送出。
function miniDecisionClose() {
  miniStudio.opening = 0;
  if (!miniStudio.current) return;
  miniDropLayer(miniStudio.closeDetail);
  miniStudio.current = null;
  miniStudio.closeDetail = null;
  const page = document.getElementById('mini-decision');
  page.hidden = true;
  page.replaceChildren();
  miniSetHash('studio');
  miniStudioShow();
}

// miniDecisionHandled 說這一項已經處理過，並顯示現在的清單。
function miniDecisionHandled() {
  miniToast(MINI_DECISION_HANDLED, null, true);
  if (miniStudio.current) {
    miniDecisionClose();
    return;
  }
  miniSetHash('studio');
  miniStudioShow();
}

function miniDecisionOptions(options) {
  const group = makeEl('fieldset', 'options');
  group.appendChild(makeEl('legend', null, '選一個'));
  options.forEach((option, index) => {
    const label = makeEl('label', 'option');
    const radio = makeEl('input');
    radio.type = 'radio';
    radio.name = 'mini-decision-option';
    radio.value = String(index);
    const text = makeEl('span', 't');
    text.appendChild(makeEl('b', null, option.label));
    if (option.desc) text.appendChild(makeEl('span', 'desc', option.desc));
    label.append(radio, text);
    group.appendChild(label);
  });
  return group;
}

// miniDecisionTask 是收合的任務交代與步驟。
function miniDecisionTask(detail) {
  const fold = makeEl('details', 'card taskfold');
  fold.append(makeEl('summary', null, '任務交代與步驟'), makeEl('h4', null, '交代'), makeEl('p', null, detail.task));
  const steps = detail.steps || [];
  if (steps.length > 0) {
    fold.appendChild(makeEl('h4', null, '步驟 · ' + steps.length));
    const list = makeEl('ul', 'steps');
    for (const step of steps) {
      const [pillClass, label] = MINI_STEP_PILLS[step.mark] || MINI_STEP_PILLS.todo;
      const item = makeEl('li');
      item.append(makeEl('span', null, step.text), makeEl('span', 'pill ' + pillClass, label));
      list.appendChild(item);
    }
    fold.appendChild(list);
  }
  return fold;
}

function miniRenderDecision(detail) {
  const { decision } = detail;
  const page = document.getElementById('mini-decision');
  const back = miniButton('工作室', 'back', miniDecisionClose);
  back.prepend(iconSvg('chevron-left'));
  const card = makeEl('div', 'card');
  const meta = makeEl('div', 'meta');
  meta.append(makeEl('span', 'pill todo', decision.studio_name), makeEl('span', null, decision.task_title), makeEl('span', null, miniWaitedText(decision.asked_at)));
  const options = miniDecisionOptions(detail.options || []);
  const words = makeEl('textarea');
  words.rows = 3;
  words.maxLength = MINI_DECISION_MAX_CHARS;
  words.placeholder = '都不合適時，直接寫你要的';
  card.append(meta, makeEl('h2', null, decision.question), options, miniField('或自己寫', words));

  const chosen = () => options.querySelector('input:checked');
  const send = miniButton('送出決定', 'p');
  const sync = () => { send.disabled = !chosen() && !words.value.trim(); };
  // 選項和自己寫的只能有一個
  options.addEventListener('change', () => {
    words.value = '';
    sync();
  });
  words.addEventListener('input', () => {
    const option = chosen();
    if (option && words.value) option.checked = false;
    sync();
  });
  send.addEventListener('click', () => {
    const option = chosen();
    miniDecisionSend(decision.id, option ? { option: Number(option.value) } : { text: words.value.trim() }, send, sync);
  });
  sync();
  const footer = makeEl('div', 'mainbtn');
  footer.appendChild(send);
  page.replaceChildren(back, card, miniDecisionTask(detail), footer);
  page.scrollTop = 0;
}

// miniDecisionSend 送出一項決定；失敗時選的和寫的都留著，可以再按一次。
async function miniDecisionSend(id, answer, button, sync) {
  button.disabled = true;
  const isOpen = () => miniStudio.current && miniStudio.current.decision.id === id;
  try {
    await miniApi('POST', '/studio-decisions/' + id + '/answer', answer);
  } catch (error) {
    if (!isOpen()) return;
    if (miniIsHandled(error)) {
      miniDecisionHandled();
      return;
    }
    miniError(error);
    sync();
    return;
  }
  miniHaptic();
  miniToast('已送出決定');
  if (miniStudio.decisions) miniStudio.decisions = miniStudio.decisions.filter(entry => entry.id !== id);
  if (isOpen()) miniDecisionClose();
}
