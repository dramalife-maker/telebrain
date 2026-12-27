// 工作室工具（URL `view=studios`，section 是 W-<n>）：左欄工作室清單（可收成圖示），中間是跟 PM 的對話，
// 右側任務面板列出任務並可點進任務頁看步驟、更新、結果與 worker 的即時輸出。
// 資料來自 /api/studios 與 /api/studio-tasks；收到即時事件 `studios` 後重讀，輸入框裡的字不被洗掉。

let studiosList = [];
let selectedStudioId = null;
let studiosRequest = 0;
let studioViewRequest = 0;
let studioMessages = [];
let studioMessagesStudio = null;
let studioHasOlder = false;
let studioTasks = [];
let studioPanelOpen = false;
let studioTaskPageId = null;
let studioTaskDetail = null;
let studioTaskRequest = 0;
let studioTaskLog = [];
let studioTaskLogAfter = 0;
let studioTaskLogLoading = false;
let studioStepsOpen = false;
const studioFoldedGroups = new Set(['done']);
let studioProviders = [];
let studioProjects = [];
let studioFormTarget = null;
let studioReferencesLoaded = false;

const STUDIO_MESSAGE_PAGE = 50;
const STUDIO_LOG_PAGE = 200;
const STUDIO_PANEL_DEFAULT = 400;
const STUDIO_PANEL_MIN = 320;
const STUDIO_PANEL_MAX = 760;
const STUDIO_PANEL_KEY = 'telebrain.studios.panelWidth';
const STUDIO_COLLAPSE_KEY = 'telebrain.studios.listCollapsed';

const STUDIO_STATE_LABELS = { idle: '閒置', working: '工作中', paused: '已暫停' };
const STUDIO_TASK_LABELS = {
  queued: '排隊中', running: '進行中', needs_you: '需要你', review: '可以標完成', done: '已完成', failed: '失敗', stopped: '已停止',
};
// STUDIO_LABEL_ICONS 是任務標籤上各狀態的圖示（index.html 的 #i-…）。
const STUDIO_LABEL_ICONS = {
  queued: 'clock', running: 'play', needs_you: 'ask', review: 'check', done: 'check-all', failed: 'x', stopped: 'stop',
};
const STUDIO_TASK_GROUPS = [
  { key: 'needs_you', label: '需要你', statuses: ['needs_you', 'review'] },
  { key: 'running', label: '進行中', statuses: ['running'] },
  { key: 'queued', label: '排隊中', statuses: ['queued'] },
  { key: 'done', label: '已完成', statuses: ['done', 'failed', 'stopped'] },
];
const STUDIO_STEP_MARKS = { done: '✓', doing: '✱', todo: '○' };
const STUDIO_STEP_NAMES = { done: '完成', doing: '進行中', todo: '還沒做' };

// showStudioResult 在工作室頁自己的訊息列顯示動作的結果：失敗是 alert，成功是 status；訊息留到關掉、做下一個動作或換工作室。
function showStudioResult(kind, text) {
  const box = el('studio-result');
  const line = el('studio-result-text');
  box.dataset.kind = kind;
  line.setAttribute('role', kind === 'error' ? 'alert' : 'status');
  line.textContent = text;
  box.hidden = false;
}

function clearStudioResult() {
  const box = el('studio-result');
  if (!box || box.hidden) return;
  box.hidden = true;
  el('studio-result-text').textContent = '';
}

function studioRef(id) {
  return formatEntityRef('studio', id);
}

function studioTimeText(text) {
  return typeof scheduleTimeText === 'function' ? scheduleTimeText(text) : text;
}

function studioStorageGet(key) {
  try { return localStorage.getItem(key); } catch (_) { return null; }
}

function studioStorageSet(key, value) {
  try {
    if (value == null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch (_) {}
}

function selectedStudioRow() {
  return studiosList.find(row => row.id === selectedStudioId) || null;
}

// showStudios 切到工作室工具並選取 section 指的工作室。
function showStudios(section) {
  const match = /^W-(\d+)$/i.exec(section || '');
  const id = match ? Number(match[1]) : null;
  if (id !== selectedStudioId) resetStudioView();
  selectedStudioId = id;
  closeStudioForm();
  applyStudioListCollapsed();
  applyStudioPanelWidth();
  withToolLoading('studios', async () => {
    await loadStudioReferences();
    await refreshStudios();
  }).catch(err => toolLoadFailure('studios', err));
}

// refreshStudios 讀清單；沒有選取的工作室或它已不存在時選第一個。
async function refreshStudios() {
  const request = ++studiosRequest;
  const body = await requestJSON('/api/studios');
  if (request !== studiosRequest) return;
  studiosList = body.studios || [];
  if (!studiosList.some(row => row.id === selectedStudioId)) {
    const next = studiosList.length ? studiosList[0].id : null;
    if (next !== selectedStudioId) resetStudioView();
    selectedStudioId = next;
  }
  renderStudiosList();
  renderStudioHead();
  await refreshStudioView();
  writeView();
}

// 即時事件 studios：只在工作室工具開著時重讀。
function refreshVisibleStudios() {
  if (activeTool !== 'studios') return;
  refreshStudios().catch(err => toolLoadFailure('studios', err));
}

function resetStudioView() {
  clearStudioResult();
  studioMessages = [];
  studioMessagesStudio = null;
  studioHasOlder = false;
  studioTasks = [];
  closeStudioTaskPage();
  const message = el('studio-message');
  if (message) message.value = '';
  setMessage('studio-compose-error', '');
}

async function refreshStudioView() {
  const id = selectedStudioId;
  const request = ++studioViewRequest;
  if (id == null) {
    renderStudioMain();
    return;
  }
  const [messages, tasks] = await Promise.all([
    requestJSON(`/api/studios/${id}/messages`),
    requestJSON(`/api/studios/${id}/tasks`),
  ]);
  if (request !== studioViewRequest || id !== selectedStudioId) return;
  const page = messages.messages || [];
  if (studioMessagesStudio !== id) {
    studioMessages = [];
    studioHasOlder = page.length >= STUDIO_MESSAGE_PAGE;
    studioMessagesStudio = id;
  }
  const atBottom = studioConversationAtBottom();
  mergeStudioMessages(page);
  studioTasks = tasks.tasks || [];
  renderStudioMain();
  if (atBottom) scrollStudioConversationToBottom();
  if (studioTaskPageId != null) await refreshStudioTaskPage();
}

function mergeStudioMessages(page) {
  const byId = new Map(studioMessages.map(message => [message.id, message]));
  for (const message of page) byId.set(message.id, message);
  studioMessages = [...byId.values()].sort((a, b) => a.id - b.id);
}

async function loadOlderStudioMessages() {
  const id = selectedStudioId;
  if (id == null || !studioMessages.length) return;
  const button = el('studio-older');
  button.disabled = true;
  clearStudioResult();
  try {
    const body = await requestJSON(`/api/studios/${id}/messages?before=${studioMessages[0].id}`);
    if (id !== selectedStudioId) return;
    const page = body.messages || [];
    studioHasOlder = page.length >= STUDIO_MESSAGE_PAGE;
    const box = el('studio-conversation');
    const before = box.scrollHeight;
    mergeStudioMessages(page);
    renderStudioMessages();
    box.scrollTop += box.scrollHeight - before;
  } catch (err) {
    showStudioResult('error', `讀取較早的訊息失敗：${err.message}`);
  } finally {
    button.disabled = false;
  }
}

function studioConversationAtBottom() {
  const box = el('studio-conversation');
  if (!box || !studioMessages.length) return true;
  return box.scrollHeight - box.scrollTop - box.clientHeight < 80;
}

function scrollStudioConversationToBottom() {
  const box = el('studio-conversation');
  box.scrollTop = box.scrollHeight;
}

// ── 左欄清單 ──

function renderStudiosList() {
  const list = el('studios-items');
  list.replaceChildren();
  el('studios-empty').hidden = studiosList.length > 0;
  for (const row of studiosList) {
    const item = document.createElement('li');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'studio-item';
    button.dataset.studio = String(row.id);
    button.dataset.state = row.state;
    button.setAttribute('aria-current', row.id === selectedStudioId ? 'true' : 'false');
    button.title = `${studioRef(row.id)} ${row.name}`;
    const dot = document.createElement('span');
    dot.className = 'studio-item-dot';
    dot.setAttribute('aria-hidden', 'true');
    const initial = document.createElement('span');
    initial.className = 'studio-item-initial';
    initial.setAttribute('aria-hidden', 'true');
    initial.textContent = Array.from(row.name)[0] || '?';
    const text = document.createElement('span');
    text.className = 'studio-item-text';
    const name = document.createElement('span');
    name.className = 'studio-item-name';
    name.textContent = row.name;
    const meta = document.createElement('span');
    meta.className = 'studio-item-meta';
    const state = STUDIO_STATE_LABELS[row.state] || row.state;
    const unreadText = row.unread > 0 ? `${row.unread} 件完成未看` : '';
    meta.textContent = row.running_tasks > 0 ? `${state} · ${row.running_tasks} 件在跑` : state;
    text.append(name, meta);
    button.append(dot, initial, text);
    if (row.unread > 0) button.appendChild(studioUnreadDot(unreadText));
    if (row.needs_you > 0) {
      const badge = document.createElement('span');
      badge.className = 'studio-badge';
      badge.textContent = String(row.needs_you);
      badge.title = `${row.needs_you} 件需要你`;
      button.appendChild(badge);
    }
    button.setAttribute('aria-label', `${row.name}，${state}${unreadText ? `，${unreadText}` : ''}${row.needs_you > 0 ? `，${row.needs_you} 件需要你` : ''}`);
    button.addEventListener('click', () => selectStudio(row.id));
    item.appendChild(button);
    list.appendChild(item);
  }
}

// studioUnreadDot 是「完成未看」的藍色圓點；label 是它的無障礙名稱。
function studioUnreadDot(label) {
  const dot = document.createElement('span');
  dot.className = 'studio-unread';
  dot.setAttribute('role', 'img');
  dot.setAttribute('aria-label', label);
  return dot;
}

function selectStudio(id) {
  if (id === selectedStudioId) return;
  resetStudioView();
  selectedStudioId = id;
  renderStudiosList();
  renderStudioHead();
  renderStudioMain();
  refreshStudioView().catch(err => toolLoadFailure('studios', err));
  writeView();
}

function applyStudioListCollapsed() {
  const collapsed = studioStorageGet(STUDIO_COLLAPSE_KEY) === 'true';
  el('studios-nav').dataset.collapsed = collapsed ? 'true' : 'false';
  const button = el('studios-collapse');
  button.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
  setButtonLabel(button, collapsed ? '展開工作室清單' : '收起工作室清單');
}

function toggleStudioListCollapsed() {
  const collapsed = el('studios-nav').dataset.collapsed !== 'true';
  studioStorageSet(STUDIO_COLLAPSE_KEY, collapsed ? 'true' : null);
  applyStudioListCollapsed();
}

// ── 標題列 ──

function studioProjectNames(row) {
  return (row.project_ids || []).map(id => {
    const project = studioProjects.find(entry => entry.id === id);
    return project ? (project.writable ? `${project.name}（可寫）` : project.name) : `專案 #${id}`;
  });
}

function studioPmStateText(row) {
  if (row.pm_status === 'running') return 'PM 正在回覆';
  if (row.pm_status === 'idle') return 'PM 待命';
  if (row.pm_status === 'blocked') return 'PM 卡住了';
  if (!row.pm_status && row.pm_waiting > 0 && row.status !== 'paused') return `PM 開不起來，${row.pm_waiting} 則訊息排著，會再試`;
  if (!row.pm_status) return '';
  return `PM ${row.pm_status}`;
}

function renderStudioHead() {
  const row = selectedStudioRow();
  if (!row) return;
  el('studio-title').textContent = row.name;
  el('studio-title').title = studioRef(row.id);
  const model = `${row.pm_model || '全域模型'}／${row.pm_effort || '全域強度'}`;
  const projects = studioProjectNames(row);
  el('studio-pm-line').textContent = [
    studioRef(row.id), studioPmStateText(row), model, projects.length ? `專案 ${projects.join('、')}` : '沒有專案',
  ].filter(Boolean).join(' · ');
  el('studio-pm-line').title = el('studio-pm-line').textContent;
  const pill = el('studio-need-pill');
  pill.hidden = !(row.needs_you > 0);
  pill.textContent = `${row.needs_you} 件需要你`;
  const paused = row.status === 'paused';
  el('studio-paused-pill').hidden = !paused;
  el('studio-paused-note').hidden = !paused;
  el('studio-pause-label').textContent = paused ? '繼續' : '暫停工作室';
  el('studio-pause').querySelector('use').setAttribute('href', paused ? '#i-play' : '#i-pause');
  el('studio-mark-read').disabled = !(row.unread > 0);
}

// ── 暫停 ──

function toggleStudioMenu() {
  const menu = el('studio-menu');
  const open = menu.hidden;
  menu.hidden = !open;
  el('studio-menu-open').setAttribute('aria-expanded', open ? 'true' : 'false');
  if (open) el('studio-pause').focus();
}

function closeStudioMenu() {
  const menu = el('studio-menu');
  if (!menu || menu.hidden) return;
  menu.hidden = true;
  el('studio-menu-open').setAttribute('aria-expanded', 'false');
}

// toggleStudioPause 暫停或繼續目前的工作室；暫停時訊息照收、排著，繼續後從排隊處接著做。
async function toggleStudioPause() {
  const row = selectedStudioRow();
  closeStudioMenu();
  if (!row) return;
  clearStudioResult();
  const paused = row.status === 'paused';
  try {
    const body = await requestJSON(`/api/studios/${row.id}/${paused ? 'resume' : 'pause'}`, { method: 'POST' });
    if (body.studio) Object.assign(row, body.studio);
    renderStudioHead();
    showStudioResult('info', paused ? '工作室繼續了，排著的訊息和任務會接著做。' : '工作室已暫停，正在跑的 worker 會做完手上這一輪。');
  } catch (err) {
    showStudioResult('error', `${paused ? '繼續' : '暫停'}失敗：${err.message}`);
  }
  el('studio-menu-open').focus();
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

// markAllStudioTasksRead 把目前工作室所有沒看過的完成回報標為已讀；失敗時圓點留著並顯示錯誤。
async function markAllStudioTasksRead() {
  const row = selectedStudioRow();
  closeStudioMenu();
  if (!row) return;
  clearStudioResult();
  try {
    await requestJSON(`/api/studios/${row.id}/read`, { method: 'POST' });
  } catch (err) {
    showStudioResult('error', `全部標為已讀失敗：${err.message}`);
    return;
  }
  showStudioResult('info', '已全部標為已讀。');
  el('studio-menu-open').focus();
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

// ── 對話 ──

function studioProviderUsable(row) {
  return row.provider_id != null && !!studioProviders.find(entry => entry.id === row.provider_id);
}

function renderStudioMain() {
  const row = selectedStudioRow();
  const body = el('studio-body');
  const empty = el('studio-empty');
  body.hidden = !row;
  empty.hidden = !!row;
  empty.textContent = studiosList.length ? '選一個工作室' : '還沒有工作室。按「新增工作室」開一個，再跟它的 PM 說要做什麼。';
  if (!row) {
    el('studio-panel').hidden = true;
    return;
  }
  const usable = studioProviderUsable(row);
  const notice = el('studio-provider-notice');
  notice.hidden = usable || (row.provider_id != null && !studioReferencesLoaded);
  notice.textContent = row.provider_id == null
    ? '請先選擇 AI Provider（按「工作室設定」），選好才能跟 PM 說話。'
    : 'AI Provider 不存在或不是 claude-code，請按「工作室設定」重新選擇。';
  const blocked = !notice.hidden;
  el('studio-message').disabled = blocked;
  el('studio-send').disabled = blocked;
  el('studio-replying').hidden = row.pm_status !== 'running';
  renderStudioMessages();
  renderStudioPanel();
}

// 選項按鈕只放在帶這件任務的最新一則 PM 訊息的文字下面。
function studioChoiceOwners() {
  const owners = new Map();
  for (const message of studioMessages) {
    if (message.role !== 'pm') continue;
    for (const card of message.cards || []) if (!card.deleted) owners.set(card.task_id, message.id);
  }
  return owners;
}

function renderStudioMessages() {
  const list = el('studio-messages');
  list.replaceChildren();
  el('studio-conversation-empty').hidden = studioMessages.length > 0;
  el('studio-older').hidden = !studioHasOlder;
  const owners = studioChoiceOwners();
  let previous = null;
  for (const message of studioMessages) {
    list.appendChild(studioMessageItem(message, owners, studioShowsLabels(message, previous)));
    previous = message;
  }
}

// studioLabelKey 是一則訊息所講任務的編號串；只有 PM 訊息與擁有者按選項的回答會有，其他都是空字串。
function studioLabelKey(message) {
  if (message.role !== 'pm' && message.role !== 'owner') return '';
  return (message.cards || []).map(card => card.task_id).join(',');
}

// studioShowsLabels：訊息有任務標籤，且前一則不是同一角色講同一組任務時才顯示標籤。
function studioShowsLabels(message, previous) {
  const key = studioLabelKey(message);
  if (!key) return false;
  return !previous || previous.role !== message.role || studioLabelKey(previous) !== key;
}

function studioTaskLabels(cards) {
  const labels = document.createElement('div');
  labels.className = 'studio-labels';
  for (const card of cards) labels.appendChild(studioTaskLabel(card));
  return labels;
}

function studioMessageItem(message, owners, showLabels) {
  const item = document.createElement('li');
  item.className = 'studio-msg';
  item.dataset.role = message.role;
  item.dataset.message = String(message.id);
  const body = document.createElement('div');
  body.className = 'studio-msg-body';
  const time = document.createElement('time');
  time.className = 'studio-msg-time';
  time.textContent = studioTimeText(message.created_at);
  if (message.role === 'owner') {
    const bubble = document.createElement('p');
    bubble.className = 'studio-bubble';
    bubble.textContent = message.body;
    if (message.home_message) {
      // 從主場抄過來的原話：標「主場」，時間是擁有者當初說的時間。
      item.dataset.home = 'true';
      time.textContent = `主場 · ${studioTimeText(message.said_at || message.created_at)}`;
      time.title = message.home_message;
    }
    if (showLabels) body.appendChild(studioTaskLabels(message.cards));
    body.append(bubble, time);
    item.appendChild(body);
    return item;
  }
  if (message.role === 'coordinator') {
    const avatar = document.createElement('span');
    avatar.className = 'studio-avatar';
    avatar.setAttribute('aria-hidden', 'true');
    avatar.textContent = '協';
    const label = document.createElement('span');
    label.className = 'studio-msg-label';
    label.textContent = message.passed ? `協調者 · 轉交了你在主場說的 ${message.passed} 則話` : '協調者';
    const text = document.createElement('p');
    text.className = 'studio-coordinator-text';
    text.textContent = message.body;
    body.append(label, text, time);
    item.append(avatar, body);
    return item;
  }
  if (message.role === 'system') {
    body.textContent = message.body;
    item.appendChild(body);
    return item;
  }
  const avatar = document.createElement('span');
  avatar.className = 'studio-avatar';
  avatar.setAttribute('aria-hidden', 'true');
  avatar.textContent = 'PM';
  const cards = message.cards || [];
  if (showLabels) body.appendChild(studioTaskLabels(cards));
  if (message.body) body.appendChild(renderMarkdown(message.body));
  for (const card of cards) {
    const waiting = !card.deleted && card.status === 'needs_you' && card.question && (card.options || []).length;
    if (!waiting || owners.get(card.task_id) !== message.id) continue;
    const question = document.createElement('p');
    question.className = 'studio-choices-question';
    question.textContent = cards.length > 1 ? `等你：${card.title}：${card.question}` : `等你：${card.question}`;
    body.append(question, studioChoices(card.task_id, card.options, '選一個回覆'));
  }
  body.appendChild(time);
  item.append(avatar, body);
  return item;
}

// studioTaskLabel 是訊息上方標出所講任務的一行：回覆箭頭、任務狀態圖示、任務標題與完成未看的圓點，按了打開任務頁。
function studioTaskLabel(card) {
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'studio-label';
  button.dataset.task = String(card.task_id);
  const arrow = document.createElement('span');
  arrow.className = 'studio-label-arrow';
  arrow.setAttribute('aria-hidden', 'true');
  arrow.textContent = '↪';
  const title = document.createElement('span');
  title.className = 'studio-label-title';
  if (card.deleted) {
    button.dataset.deleted = 'true';
    button.disabled = true;
    title.textContent = '這件任務已刪除';
    button.append(arrow, title);
    return button;
  }
  button.dataset.status = card.status;
  button.setAttribute('aria-current', card.task_id === studioTaskPageId ? 'true' : 'false');
  const status = document.createElement('span');
  status.className = 'studio-label-status';
  status.setAttribute('role', 'img');
  status.setAttribute('aria-label', STUDIO_TASK_LABELS[card.status] || card.status);
  status.appendChild(iconSvg(STUDIO_LABEL_ICONS[card.status] || 'tasks'));
  title.textContent = card.title;
  button.append(arrow, status, title);
  if (card.unread) button.appendChild(studioUnreadDot('完成未看'));
  button.title = `${STUDIO_TASK_LABELS[card.status] || card.status} · ${card.title}`;
  button.addEventListener('click', () => openStudioTaskPage(card.task_id));
  return button;
}

function studioPill(status) {
  const pill = document.createElement('span');
  pill.className = 'studio-pill';
  pill.dataset.status = status;
  pill.textContent = STUDIO_TASK_LABELS[status] || status;
  return pill;
}

function studioChoiceButtons(taskId, options, container) {
  return options.map((option, index) => {
    const button = document.createElement('button');
    button.type = 'button';
    if (index > 0) button.className = 'secondary';
    button.textContent = option.label;
    if (option.desc) button.title = option.desc;
    button.addEventListener('click', () => answerStudioTask(taskId, index + 1, container));
    return button;
  });
}

function studioChoices(taskId, options, label) {
  const group = document.createElement('div');
  group.className = 'studio-choices';
  group.setAttribute('role', 'group');
  group.setAttribute('aria-label', label);
  group.append(...studioChoiceButtons(taskId, options, group));
  return group;
}

async function answerStudioTask(taskId, option, group) {
  clearStudioResult();
  for (const button of group.querySelectorAll('button')) button.disabled = true;
  try {
    await requestJSON(`/api/studio-tasks/${taskId}/answer`, { method: 'POST', body: { option } });
  } catch (err) {
    showStudioResult('error', `回答失敗：${err.message}`);
    for (const button of group.querySelectorAll('button')) button.disabled = false;
  }
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

async function submitStudioMessage(event) {
  event.preventDefault();
  const id = selectedStudioId;
  const input = el('studio-message');
  const body = input.value.trim();
  if (id == null || !body) return;
  const button = el('studio-send');
  button.disabled = true;
  setMessage('studio-compose-error', '');
  try {
    await requestJSON(`/api/studios/${id}/messages`, { method: 'POST', body: { body } });
    if (id === selectedStudioId) input.value = '';
    await refreshStudios();
    scrollStudioConversationToBottom();
  } catch (err) {
    setMessage('studio-compose-error', err.message);
  } finally {
    button.disabled = false;
    renderStudioMain();
  }
}

// Enter 送出、Shift+Enter 換行；選字中的 Enter 不送。
function studioSubmitOnEnter(form) {
  return event => {
    if (event.key !== 'Enter' || event.shiftKey || event.isComposing || event.keyCode === 229) return;
    event.preventDefault();
    form.requestSubmit();
  };
}

// ── 任務面板 ──

function setStudioPanelOpen(open) {
  studioPanelOpen = open;
  if (!open) closeStudioTaskPage();
  renderStudioPanel();
  renderStudioMessages();
}

function renderStudioPanel() {
  const row = selectedStudioRow();
  const panel = el('studio-panel');
  panel.hidden = !row || !studioPanelOpen;
  el('studio-panel-toggle').setAttribute('aria-expanded', panel.hidden ? 'false' : 'true');
  if (panel.hidden) return;
  el('studio-task-list').hidden = studioTaskPageId != null;
  el('studio-task-page').hidden = studioTaskPageId == null;
  renderStudioTaskGroups();
}

function renderStudioTaskGroups() {
  const box = el('studio-task-groups');
  box.replaceChildren();
  el('studio-tasks-empty').hidden = studioTasks.length > 0;
  for (const group of STUDIO_TASK_GROUPS) {
    const tasks = studioTasks.filter(task => group.statuses.includes(task.status));
    if (!tasks.length) continue;
    const section = document.createElement('section');
    section.className = 'studio-task-group';
    section.dataset.group = group.key;
    const folded = studioFoldedGroups.has(group.key);
    const heading = document.createElement('h3');
    const toggle = document.createElement('button');
    toggle.type = 'button';
    toggle.className = 'studio-fold';
    toggle.setAttribute('aria-expanded', folded ? 'false' : 'true');
    toggle.innerHTML = '<svg class="icon" aria-hidden="true" focusable="false"><use href="#i-chevron-right"/></svg>';
    const label = document.createElement('span');
    label.textContent = `${group.label}（${tasks.length}）`;
    toggle.appendChild(label);
    if (tasks.some(task => task.unread)) toggle.appendChild(studioUnreadDot('完成未看'));
    toggle.addEventListener('click', () => {
      if (studioFoldedGroups.has(group.key)) studioFoldedGroups.delete(group.key);
      else studioFoldedGroups.add(group.key);
      renderStudioTaskGroups();
    });
    heading.appendChild(toggle);
    section.appendChild(heading);
    const list = document.createElement('ul');
    list.className = 'studio-task-items';
    list.hidden = folded;
    for (const task of tasks) list.appendChild(studioTaskItem(task));
    section.appendChild(list);
    box.appendChild(section);
  }
}

function studioStepProgress(task) {
  const steps = task.steps || [];
  return { done: steps.filter(step => step.mark === 'done').length, total: steps.length };
}

function studioTaskItem(task) {
  const item = document.createElement('li');
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'studio-task-item';
  button.dataset.task = String(task.id);
  const head = document.createElement('span');
  head.className = 'studio-task-item-head';
  const title = document.createElement('span');
  title.className = 'studio-task-item-title';
  title.textContent = task.title;
  head.append(title);
  if (task.unread) head.appendChild(studioUnreadDot('完成未看'));
  head.append(studioPill(task.status));
  button.appendChild(head);
  let next = task.summary;
  if (task.status === 'needs_you' && task.question) next = `等你：${task.question}`;
  else if (task.status === 'running') {
    const steps = task.steps || [];
    const step = steps.find(entry => entry.mark === 'doing') || steps.find(entry => entry.mark === 'todo');
    if (step) next = `下一步：${step.text}`;
  }
  if (next) {
    const line = document.createElement('span');
    line.className = 'studio-task-item-next';
    line.textContent = next;
    button.appendChild(line);
  }
  const progress = studioStepProgress(task);
  if (progress.total && (task.status === 'running' || task.status === 'needs_you')) {
    const bar = document.createElement('span');
    bar.className = 'studio-progress';
    bar.dataset.waiting = task.status === 'needs_you' ? 'true' : 'false';
    bar.setAttribute('aria-hidden', 'true');
    const fill = document.createElement('span');
    fill.style.width = `${Math.round((progress.done / progress.total) * 100)}%`;
    bar.appendChild(fill);
    button.appendChild(bar);
  }
  const meta = document.createElement('span');
  meta.className = 'studio-task-item-meta';
  meta.textContent = [progress.total ? `步驟 ${progress.done}／${progress.total}` : '', studioTimeText(task.created_at)].filter(Boolean).join(' · ');
  button.appendChild(meta);
  button.addEventListener('click', () => openStudioTaskPage(task.id));
  item.appendChild(button);
  return item;
}

function openFirstNeedsYouTask() {
  const task = studioTasks.find(entry => entry.status === 'needs_you') || studioTasks.find(entry => entry.status === 'review');
  if (task) openStudioTaskPage(task.id);
  else setStudioPanelOpen(true);
}

// ── 面板寬度：拖左緣或用方向鍵調，按兩下回到預設；只記在 localStorage ──

function studioPanelMaxWidth() {
  return Math.max(STUDIO_PANEL_MIN, Math.min(STUDIO_PANEL_MAX, Math.floor(window.innerWidth * 0.7)));
}

function clampStudioPanelWidth(width) {
  return Math.min(studioPanelMaxWidth(), Math.max(STUDIO_PANEL_MIN, Math.round(width)));
}

function studioPanelWidth() {
  const saved = Number(studioStorageGet(STUDIO_PANEL_KEY));
  return clampStudioPanelWidth(Number.isFinite(saved) && saved > 0 ? saved : STUDIO_PANEL_DEFAULT);
}

function applyStudioPanelWidth(width) {
  const value = width == null ? studioPanelWidth() : clampStudioPanelWidth(width);
  el('studio-panel').style.width = value + 'px';
  const handle = el('studio-panel-handle');
  handle.setAttribute('aria-valuenow', String(value));
  handle.setAttribute('aria-valuemax', String(studioPanelMaxWidth()));
  return value;
}

function saveStudioPanelWidth(width) {
  const value = applyStudioPanelWidth(width);
  studioStorageSet(STUDIO_PANEL_KEY, String(value));
}

function startStudioPanelDrag(event) {
  if (event.button !== 0) return;
  event.preventDefault();
  const handle = el('studio-panel-handle');
  const startX = event.clientX;
  const startWidth = el('studio-panel').getBoundingClientRect().width;
  handle.dataset.dragging = 'true';
  if (handle.setPointerCapture) handle.setPointerCapture(event.pointerId);
  const move = moveEvent => applyStudioPanelWidth(startWidth + (startX - moveEvent.clientX));
  const end = endEvent => {
    handle.removeEventListener('pointermove', move);
    handle.removeEventListener('pointerup', end);
    handle.removeEventListener('pointercancel', end);
    delete handle.dataset.dragging;
    saveStudioPanelWidth(startWidth + (startX - endEvent.clientX));
  };
  handle.addEventListener('pointermove', move);
  handle.addEventListener('pointerup', end);
  handle.addEventListener('pointercancel', end);
}

function onStudioPanelHandleKey(event) {
  const current = el('studio-panel').getBoundingClientRect().width;
  if (event.key === 'ArrowLeft') saveStudioPanelWidth(current + 20);
  else if (event.key === 'ArrowRight') saveStudioPanelWidth(current - 20);
  else return;
  event.preventDefault();
}

function resetStudioPanelWidth() {
  studioStorageSet(STUDIO_PANEL_KEY, null);
  applyStudioPanelWidth(STUDIO_PANEL_DEFAULT);
}

// ── 任務頁 ──

function openStudioTaskPage(taskId) {
  clearStudioResult();
  if (studioTaskPageId !== taskId) {
    closeStudioTaskPage();
    studioTaskPageId = taskId;
  }
  studioPanelOpen = true;
  renderStudioPanel();
  renderStudioMessages();
  refreshStudioTaskPage().catch(err => showStudioResult('error', `讀取任務失敗：${err.message}`));
}

function closeStudioTaskPage() {
  studioTaskPageId = null;
  studioTaskDetail = null;
  studioTaskRequest++;
  studioTaskLog = [];
  studioTaskLogAfter = 0;
  studioStepsOpen = false;
  closeStudioTaskMenu();
  const form = el('studio-task-rename-form');
  if (form) form.hidden = true;
  const title = el('studio-task-title');
  if (title) title.hidden = false;
  const log = el('studio-task-log');
  if (log) log.replaceChildren();
  const input = el('studio-task-message');
  if (input) input.value = '';
  setMessage('studio-task-compose-error', '');
}

function backToStudioTaskList() {
  closeStudioTaskPage();
  renderStudioPanel();
  renderStudioMessages();
}

async function refreshStudioTaskPage() {
  const id = studioTaskPageId;
  if (id == null) return;
  const request = ++studioTaskRequest;
  let body;
  try {
    body = await requestJSON(`/api/studio-tasks/${id}`);
  } catch (err) {
    if (err.status === 404 && id === studioTaskPageId) {
      backToStudioTaskList();
      return;
    }
    throw err;
  }
  if (request !== studioTaskRequest || id !== studioTaskPageId) return;
  studioTaskDetail = body;
  renderStudioTaskPage();
  await loadStudioTaskLog(id);
}

const studioReadRequested = new Set();

// markStudioTaskRead 在看得到任務頁的結果時把回報標為已讀（分頁看不到、換到別的工具時不標）。
function markStudioTaskRead() {
  const data = studioTaskDetail;
  if (!data || !data.task.unread || !data.result) return;
  const id = data.task.id;
  if (activeTool !== 'studios' || !studioPanelOpen || studioTaskPageId !== id || document.visibilityState !== 'visible') return;
  if (studioReadRequested.has(id)) return;
  studioReadRequested.add(id);
  requestJSON(`/api/studio-tasks/${id}/read`, { method: 'POST' })
    .then(() => refreshStudios())
    .catch(() => studioReadRequested.delete(id));
}

async function loadStudioTaskLog(id) {
  if (studioTaskLogLoading) return;
  studioTaskLogLoading = true;
  try {
    for (;;) {
      const body = await requestJSON(`/api/studio-tasks/${id}/log?after=${studioTaskLogAfter}`);
      if (id !== studioTaskPageId) return;
      const entries = body.entries || [];
      for (const entry of entries) {
        if (entry.id <= studioTaskLogAfter) continue;
        studioTaskLog.push(entry);
        studioTaskLogAfter = entry.id;
        el('studio-task-log').appendChild(studioLogItem(entry));
      }
      if (entries.length < STUDIO_LOG_PAGE) break;
    }
    renderStudioTaskLogEmpty();
  } finally {
    studioTaskLogLoading = false;
  }
}

// 輸出只保留 7 天：已結束的任務沒有輸出時，說明是被清掉或本來就沒有。
function renderStudioTaskLogEmpty() {
  const empty = el('studio-task-log-empty');
  empty.hidden = studioTaskLog.length > 0;
  const ended = !!(studioTaskDetail && studioTaskDetail.task.ended_at);
  empty.textContent = ended ? '沒有保留的輸出：worker 輸出只保留 7 天。' : '還沒有輸出。';
}

function studioLogItem(entry) {
  const item = document.createElement('li');
  item.className = 'studio-log';
  item.dataset.kind = entry.kind;
  item.dataset.entry = String(entry.id);
  const label = document.createElement('span');
  label.className = 'studio-log-label';
  const body = document.createElement('div');
  body.className = 'studio-log-body';
  if (entry.kind === 'tool') {
    label.textContent = '工具';
    body.textContent = entry.body;
  } else if (entry.kind === 'owner') {
    label.textContent = `你 · ${studioTimeText(entry.at)}`;
    body.textContent = entry.body;
  } else {
    label.textContent = entry.sub ? `worker（${entry.sub}）` : 'worker';
    body.appendChild(renderMarkdown(entry.body));
  }
  item.append(label, body);
  return item;
}

function renderStudioTaskPage() {
  const data = studioTaskDetail;
  if (!data) return;
  const task = data.task;
  const running = task.status === 'running' || data.worker_running;
  el('studio-task-title').textContent = task.title;
  const status = el('studio-task-status');
  status.dataset.status = task.status;
  status.textContent = STUDIO_TASK_LABELS[task.status] || task.status;
  const summary = el('studio-task-summary');
  summary.hidden = !task.summary;
  summary.textContent = task.summary || '';
  const model = [task.model, task.effort].filter(Boolean).join('／');
  // 排隊中就被停止的任務，started_at 記的是停止的時間（與 ended_at 相同），不是真的開始過。
  const neverStarted = task.status === 'stopped' && task.started_at && task.started_at === task.ended_at;
  el('studio-task-meta').textContent = [
    model ? `worker ${model}` : '',
    task.handover ? `來源：協調者轉交 #${task.handover}` : '來源：工作室',
    `建立 ${studioTimeText(task.created_at)}`,
    neverStarted ? '未開始就停止' : (task.started_at ? `開始 ${studioTimeText(task.started_at)}` : ''),
    task.ended_at ? `結束 ${studioTimeText(task.ended_at)}` : '',
  ].filter(Boolean).join(' · ');

  const ask = el('studio-task-ask');
  const waiting = task.status === 'needs_you' && !!task.question;
  ask.hidden = !waiting;
  const options = el('studio-task-options');
  options.replaceChildren();
  if (waiting) {
    el('studio-task-question').textContent = task.question;
    options.append(...studioChoiceButtons(task.id, task.options || [], options));
    options.hidden = !(task.options || []).length;
  }

  el('studio-task-text').replaceChildren(renderMarkdown(task.task || ''));
  renderStudioTaskResult(data.result);
  renderStudioTaskSteps(task);
  renderStudioTaskEvents(data.events || []);
  renderStudioTaskLogEmpty();

  const open = task.status === 'running' || task.status === 'needs_you';
  const reviewing = task.status === 'review';
  const input = el('studio-task-message');
  input.disabled = !open && !reviewing;
  el('studio-task-send').disabled = input.disabled;
  const note = el('studio-task-compose-note');
  note.hidden = !input.disabled;
  note.textContent = task.status === 'queued'
    ? '這件任務還在排隊，開始後才能跟它說話。'
    : data.resumable ? (task.status === 'stopped' ? '你停掉了這件任務，按「接續」讓 worker 接著做。' : '這件任務被程式重啟中斷了，按「接續」讓 worker 接著做。') : '這件任務已結束，不能再跟 worker 說話；要接著做請跟 PM 說。';
  const resume = el('studio-task-resume');
  resume.hidden = !data.resumable;
  resume.disabled = false;
  const complete = el('studio-task-complete');
  complete.hidden = !reviewing;
  complete.disabled = false;
  input.placeholder = task.status === 'needs_you' ? '回答 worker 的問題，或補充說明'
    : reviewing ? '還沒好？說要補什麼，worker 會接著做' : '跟這件任務說';
  // worker 已經做完、等 PM 回報的任務停不了，所以進行中的任務還要有 worker 在跑。
  el('studio-task-stop').hidden = !(task.status === 'queued' || task.status === 'needs_you' || data.worker_running);
  markStudioTaskRead();
}

function renderStudioTaskResult(result) {
  const section = el('studio-task-result');
  const box = el('studio-task-result-body');
  box.replaceChildren();
  section.hidden = !result;
  if (!result) return;
  const report = result.report || {};
  const conclusion = document.createElement('p');
  conclusion.className = 'studio-task-question';
  conclusion.textContent = report.conclusion || result.conclusion;
  box.appendChild(conclusion);
  if (report.summary) box.appendChild(renderMarkdown(report.summary));
  if (report.blocker) {
    const blocker = document.createElement('p');
    const strong = document.createElement('b');
    strong.textContent = '卡在哪';
    blocker.append(strong, '：' + report.blocker);
    box.appendChild(blocker);
  }
  if (report.evidence && report.evidence.length) {
    const list = document.createElement('ul');
    for (const text of report.evidence) {
      const li = document.createElement('li');
      li.appendChild(renderMarkdown(text));
      list.appendChild(li);
    }
    box.appendChild(list);
  }
}

function renderStudioTaskSteps(task) {
  const steps = task.steps || [];
  const progress = studioStepProgress(task);
  el('studio-steps-label').textContent = steps.length ? `步驟 ${progress.done}／${progress.total}` : '步驟';
  el('studio-steps-toggle').setAttribute('aria-expanded', studioStepsOpen ? 'true' : 'false');
  const list = el('studio-task-steps');
  list.hidden = !studioStepsOpen || !steps.length;
  el('studio-task-steps-empty').hidden = !studioStepsOpen || steps.length > 0;
  list.replaceChildren();
  for (const step of steps) {
    const item = document.createElement('li');
    item.dataset.mark = step.mark;
    const mark = document.createElement('span');
    mark.className = 'studio-step-mark';
    mark.title = STUDIO_STEP_NAMES[step.mark] || '有問題';
    mark.textContent = STUDIO_STEP_MARKS[step.mark] || '!';
    const text = document.createElement('span');
    text.className = 'studio-step-text';
    text.textContent = step.text;
    item.append(mark, text);
    list.appendChild(item);
  }
}

function renderStudioTaskEvents(events) {
  const list = el('studio-task-events');
  list.replaceChildren();
  el('studio-task-updates').hidden = events.length === 0;
  for (const event of events) {
    const item = document.createElement('li');
    item.dataset.kind = event.kind;
    const time = document.createElement('time');
    time.className = 'studio-event-time';
    time.textContent = studioTimeText(event.at);
    const text = document.createElement('div');
    text.className = 'studio-event-text';
    text.appendChild(renderMarkdown(event.summary || ''));
    item.append(time, text);
    list.appendChild(item);
  }
}

async function submitStudioTaskMessage(event) {
  event.preventDefault();
  const id = studioTaskPageId;
  const input = el('studio-task-message');
  const body = input.value.trim();
  if (id == null || !body || input.disabled) return;
  el('studio-task-send').disabled = true;
  setMessage('studio-task-compose-error', '');
  try {
    await requestJSON(`/api/studio-tasks/${id}/messages`, { method: 'POST', body: { body } });
    if (id === studioTaskPageId) input.value = '';
    await refreshStudios();
  } catch (err) {
    setMessage('studio-task-compose-error', err.message);
    if (studioTaskDetail) renderStudioTaskPage();
  }
}

function confirmStopStudioTask() {
  const data = studioTaskDetail;
  if (!data) return;
  const id = data.task.id;
  openConfirmDialog({
    title: '停止這件任務？',
    body: data.task.status === 'queued'
      ? '它還在排隊，停止後不會開始。之後想做可以按「接續」。'
      : '會立刻中斷 worker 正在做的事，已做的部分不會回復。之後想繼續可以按「接續」。',
    confirmLabel: '停止',
    cancelLabel: '先不要',
    danger: true,
    onConfirm: async () => {
      clearStudioResult();
      try {
        await requestJSON(`/api/studio-tasks/${id}/stop`, { method: 'POST' });
      } catch (err) {
        showStudioResult('error', `停止失敗：${err.message}`);
      }
      await refreshStudios().catch(err => toolLoadFailure('studios', err));
    },
  });
}

// 把可以標完成的任務標為完成；按下後停用按鈕，任務重讀後按它的狀態重畫。
async function completeStudioTask() {
  const data = studioTaskDetail;
  if (!data) return;
  el('studio-task-complete').disabled = true;
  clearStudioResult();
  try {
    await requestJSON(`/api/studio-tasks/${data.task.id}/complete`, { method: 'POST' });
  } catch (err) {
    showStudioResult('error', `標為完成失敗：${err.message}`);
  }
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

// 接續停掉的、或被程式重啟中斷的任務；按下後停用按鈕，任務重讀後按它的狀態重畫。
async function resumeStudioTask() {
  const data = studioTaskDetail;
  if (!data) return;
  el('studio-task-resume').disabled = true;
  clearStudioResult();
  try {
    await requestJSON(`/api/studio-tasks/${data.task.id}/resume`, { method: 'POST' });
  } catch (err) {
    showStudioResult('error', `接續失敗：${err.message}`);
  }
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

function toggleStudioTaskMenu() {
  const menu = el('studio-task-menu');
  const open = menu.hidden;
  menu.hidden = !open;
  el('studio-task-menu-open').setAttribute('aria-expanded', open ? 'true' : 'false');
  if (open) el('studio-task-rename').focus();
}

function closeStudioTaskMenu() {
  const menu = el('studio-task-menu');
  if (!menu || menu.hidden) return;
  menu.hidden = true;
  el('studio-task-menu-open').setAttribute('aria-expanded', 'false');
}

function startStudioTaskRename() {
  closeStudioTaskMenu();
  if (!studioTaskDetail) return;
  el('studio-task-rename-form').hidden = false;
  el('studio-task-title').hidden = true;
  setMessage('studio-task-rename-error', '');
  const input = el('studio-task-rename-input');
  input.value = studioTaskDetail.task.title;
  input.focus();
  input.select();
}

function cancelStudioTaskRename() {
  el('studio-task-rename-form').hidden = true;
  el('studio-task-title').hidden = false;
  setMessage('studio-task-rename-error', '');
}

async function submitStudioTaskRename(event) {
  event.preventDefault();
  const id = studioTaskPageId;
  const title = el('studio-task-rename-input').value.trim();
  if (!title) {
    setMessage('studio-task-rename-error', '請輸入任務名稱。');
    return;
  }
  try {
    await requestJSON(`/api/studio-tasks/${id}`, { method: 'PATCH', body: { title } });
    cancelStudioTaskRename();
    await refreshStudios();
  } catch (err) {
    setMessage('studio-task-rename-error', err.message);
  }
}

function confirmDeleteStudioTask() {
  closeStudioTaskMenu();
  const data = studioTaskDetail;
  if (!data) return;
  const task = data.task;
  const running = task.status === 'running' || data.worker_running;
  openConfirmDialog({
    title: `刪除「${task.title}」？`,
    body: '這件任務的步驟、更新和 worker 輸出會一起刪掉，刪了不能復原。' + (running ? '正在跑的 worker 會先停止。' : ''),
    confirmLabel: '刪除',
    cancelLabel: '先不要',
    danger: true,
    onConfirm: async () => {
      clearStudioResult();
      try {
        await requestJSON(`/api/studio-tasks/${task.id}`, { method: 'DELETE' });
        if (studioTaskPageId === task.id) backToStudioTaskList();
      } catch (err) {
        showStudioResult('error', `刪除失敗：${err.message}`);
      }
      await refreshStudios().catch(err => toolLoadFailure('studios', err));
    },
  });
}

function toggleStudioSteps() {
  studioStepsOpen = !studioStepsOpen;
  if (studioTaskDetail) renderStudioTaskSteps(studioTaskDetail.task);
}

// ── 工作室設定表單 ──

// 設定裡 claude-code 類的 AI Provider 與專案清單；表單、標題列的名稱都由它查。讀不到就留上一份。
async function loadStudioReferences() {
  const [config, projects] = await Promise.all([
    requestJSON('/settings/api/config').catch(() => null),
    requestJSON('/api/projects').catch(() => null),
  ]);
  if (config && config.config) {
    studioProviders = (config.config.providers || []).filter(provider => provider.kind === 'claude-code');
    studioReferencesLoaded = true;
  }
  if (projects) studioProjects = projects.projects || [];
}

// 新增與設定共用同一份表單；設定時名稱不能改，送出用 PATCH。PM 模型取自模型目錄裡 claude-code 已啟用的模型，
// 強度是自由輸入，空白就用全域設定。
async function openStudioForm(row) {
  studioFormTarget = row || null;
  el('studio-form-overlay').hidden = false;
  el('studio-form-error').hidden = true;
  el('studio-form-title').textContent = row ? `工作室設定：${studioRef(row.id)} ${row.name}` : '新增工作室';
  el('studio-form-restart').hidden = !row;
  const name = el('studio-form-name');
  name.value = row ? row.name : '';
  name.disabled = !!row;
  el('studio-form-purpose').value = row ? row.purpose : '';
  el('studio-form-effort').value = row ? row.pm_effort : '';
  setButtonLabel(el('studio-form-submit'), row ? '儲存' : '新增');
  setButtonIcon(el('studio-form-submit'), row ? 'save' : 'plus');
  el('studio-form-provider').replaceChildren(new Option('請選擇', ''));
  el('studio-form-projects').replaceChildren();
  el('studio-form-model').replaceChildren(new Option('（全域設定）', ''));

  await loadStudioReferences();
  const provider = el('studio-form-provider');
  provider.replaceChildren(new Option('請選擇', ''));
  for (const entry of studioProviders) provider.appendChild(new Option(entry.name, String(entry.id)));
  if (row && row.provider_id != null && studioProviders.some(entry => entry.id === row.provider_id)) provider.value = String(row.provider_id);
  else if (studioProviders.length === 1) provider.value = String(studioProviders[0].id);
  el('studio-form-provider-hint').hidden = studioProviders.length > 0;
  el('studio-form-submit').disabled = studioProviders.length === 0;

  const chosen = new Set(row ? row.project_ids : []);
  const box = el('studio-form-projects');
  box.replaceChildren();
  el('studio-form-projects-empty').hidden = studioProjects.length > 0;
  for (const project of studioProjects) {
    const label = document.createElement('label');
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.value = String(project.id);
    input.checked = chosen.has(project.id);
    label.append(input, project.writable ? `${project.name}（可寫）` : project.name);
    box.appendChild(label);
  }

  const select = el('studio-form-model');
  select.replaceChildren(new Option('（全域設定）', ''));
  try {
    const body = await requestJSON('/api/models?profile=claude-code');
    for (const model of (body.models || []).filter(entry => entry.enabled)) select.appendChild(new Option(model.label || model.id, model.id));
  } catch (_) {
    // 讀不到清單時只能用全域設定
  }
  if (row && row.pm_model && ![...select.options].some(option => option.value === row.pm_model)) select.appendChild(new Option(row.pm_model, row.pm_model));
  select.value = row ? row.pm_model : '';
  (row ? el('studio-form-purpose') : name).focus();
}

function closeStudioForm() {
  const overlay = el('studio-form-overlay');
  if (!overlay) return;
  overlay.hidden = true;
  el('studio-form').reset();
  studioFormTarget = null;
}

async function submitStudioForm(event) {
  event.preventDefault();
  const error = el('studio-form-error');
  error.hidden = true;
  const providerValue = el('studio-form-provider').value;
  if (!providerValue) {
    error.textContent = '請選擇 AI Provider。';
    error.hidden = false;
    return;
  }
  const fields = {
    purpose: el('studio-form-purpose').value, provider_id: Number(providerValue),
    project_ids: [...document.querySelectorAll('#studio-form-projects input:checked')].map(input => Number(input.value)),
    pm_model: el('studio-form-model').value, pm_effort: el('studio-form-effort').value.trim(),
  };
  const editing = studioFormTarget;
  try {
    const body = await requestJSON(editing ? '/api/studios/' + editing.id : '/api/studios', {
      method: editing ? 'PATCH' : 'POST',
      body: editing ? fields : { name: el('studio-form-name').value, ...fields },
    });
    closeStudioForm();
    if (body.studio.id !== selectedStudioId) resetStudioView();
    selectedStudioId = body.studio.id;
    await refreshStudios();
  } catch (err) {
    error.textContent = err.message;
    error.hidden = false;
  }
}

function confirmRestartStudioPm() {
  const row = studioFormTarget;
  if (!row) return;
  openConfirmDialog({
    title: `重開「${row.name}」的 PM？`,
    body: 'PM 這一輪會停下，下次你傳訊息時從筆記重新開始；正在跑的 worker 不受影響。',
    confirmLabel: '重開 PM',
    cancelLabel: '先不要',
    onConfirm: async () => {
      clearStudioResult();
      try {
        await requestJSON(`/api/studios/${row.id}/restart-pm`, { method: 'POST' });
        closeStudioForm();
        showStudioResult('info', 'PM 已重開，下次傳訊息時會從筆記接著做。');
      } catch (err) {
        showStudioResult('error', `重開 PM 失敗：${err.message}`);
      }
      await refreshStudios().catch(err => toolLoadFailure('studios', err));
    },
  });
}

el('studios-collapse').addEventListener('click', toggleStudioListCollapsed);
document.addEventListener('visibilitychange', markStudioTaskRead);
el('studio-new-open').addEventListener('click', () => openStudioForm(null));
el('studio-edit').addEventListener('click', () => { const row = selectedStudioRow(); if (row) openStudioForm(row); });
el('studio-need-pill').addEventListener('click', openFirstNeedsYouTask);
el('studio-menu-open').addEventListener('click', toggleStudioMenu);
el('studio-pause').addEventListener('click', toggleStudioPause);
el('studio-mark-read').addEventListener('click', markAllStudioTasksRead);
el('studio-result-close').addEventListener('click', clearStudioResult);
el('studio-menu').addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  closeStudioMenu();
  el('studio-menu-open').focus();
});
el('studio-panel-toggle').addEventListener('click', () => setStudioPanelOpen(!studioPanelOpen));
el('studio-panel-close').addEventListener('click', () => setStudioPanelOpen(false));
el('studio-older').addEventListener('click', loadOlderStudioMessages);
el('studio-compose').addEventListener('submit', submitStudioMessage);
el('studio-message').addEventListener('keydown', studioSubmitOnEnter(el('studio-compose')));
el('studio-panel-handle').addEventListener('pointerdown', startStudioPanelDrag);
el('studio-panel-handle').addEventListener('keydown', onStudioPanelHandleKey);
el('studio-panel-handle').addEventListener('dblclick', resetStudioPanelWidth);
el('studio-task-back').addEventListener('click', backToStudioTaskList);
el('studio-task-menu-open').addEventListener('click', toggleStudioTaskMenu);
el('studio-task-rename').addEventListener('click', startStudioTaskRename);
el('studio-task-delete').addEventListener('click', confirmDeleteStudioTask);
el('studio-task-rename-form').addEventListener('submit', submitStudioTaskRename);
el('studio-task-rename-cancel').addEventListener('click', cancelStudioTaskRename);
el('studio-steps-toggle').addEventListener('click', toggleStudioSteps);
el('studio-task-compose').addEventListener('submit', submitStudioTaskMessage);
el('studio-task-message').addEventListener('keydown', studioSubmitOnEnter(el('studio-task-compose')));
el('studio-task-stop').addEventListener('click', confirmStopStudioTask);
el('studio-task-resume').addEventListener('click', resumeStudioTask);
el('studio-task-complete').addEventListener('click', completeStudioTask);
el('studio-form-cancel').addEventListener('click', () => closeStudioForm());
el('studio-form').addEventListener('submit', submitStudioForm);
el('studio-restart-pm').addEventListener('click', confirmRestartStudioPm);
el('studio-form-overlay').addEventListener('click', event => { if (event.target === event.currentTarget) closeStudioForm(); });
el('studio-form-overlay').addEventListener('keydown', event => { if (event.key === 'Escape') closeStudioForm(); });
document.addEventListener('click', event => {
  const studioMenu = el('studio-menu');
  if (!studioMenu.hidden && !studioMenu.contains(event.target) && !el('studio-menu-open').contains(event.target)) closeStudioMenu();
  const menu = el('studio-task-menu');
  if (!menu.hidden && !menu.contains(event.target) && !el('studio-task-menu-open').contains(event.target)) closeStudioTaskMenu();
});
el('studio-task-menu').addEventListener('keydown', event => {
  if (event.key !== 'Escape') return;
  closeStudioTaskMenu();
  el('studio-task-menu-open').focus();
});
window.addEventListener('resize', () => { if (activeTool === 'studios') applyStudioPanelWidth(); });
