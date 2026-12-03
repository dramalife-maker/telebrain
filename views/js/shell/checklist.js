// 「下一步」清單：完成畫面與總覽頁共用，狀態來自 GET /api/onboarding。「不再顯示」由伺服器記住（POST /api/onboarding/dismiss），只收起總覽的清單。
const CHECKLIST_AUTOSTART_TEXT = '在右下角系統匣的 telebrain 圖示按右鍵，勾選「登入時自動啟動」。勾好後這裡會自動打勾。';

// data 是最近一次的回應，null 為還沒讀到；request 讓過期的回應作廢。
const checklistState = { data: null, request: 0 };


function checklistComplete(data) {
  return data.brain_replied && data.inbox_connected && data.project_count > 0 && data.auto_start;
}

function checklistRequiredText() {
  const chat = savedConfig?.chat;
  const home = !chat ? '主場' : String(chat.group_id) === String(chat.admin_id) ? SETUP_DM_NAME : '群組 ' + chat.group_id;
  return '在「' + home + '」傳一句話給 bot，例如「明天下午三點提醒我繳電費」。' + assistantName + '回覆後這裡會自動打勾。';
}

function checklistItems(data) {
  return [
    { id: 'brain', title: '到 Telegram 跟 bot 說一句話', tag: '必做', done: data.brain_replied, text: data.brain_failure ? '' : checklistRequiredText() },
    { id: 'inbox', title: '連接收件匣', tag: '選做', done: data.inbox_connected, text: '讓 telebrain 看你挑選的對話，主動整理待辦。', open: () => showTool('settings', 'inbox') },
    { id: 'project', title: '註冊專案', tag: '選做', done: data.project_count > 0, text: withAssistantName('讓{assistant}知道你的專案資料夾在哪裡。'), open: openProjectRegistration },
    { id: 'autostart', title: '開機自動啟動', tag: '選做', done: data.auto_start, text: CHECKLIST_AUTOSTART_TEXT },
  ];
}

function openProjectRegistration() {
  showTool('data', 'project-first');
  openNewProjectForm();
  if (typeof drilldownOpen === 'function') drilldownOpen('data', el('context-add-project'));
}

// 最近一次大腦回合失敗時的原因與那個 Provider 的登入步驟。
function checklistFailure(data) {
  const nodes = [brainElement('p', 'setup-brain-status', assistantName + '回覆失敗：' + data.brain_failure)];
  nodes[0].dataset.state = 'failed';
  if (Object.hasOwn(BRAIN_GUIDES, data.brain_profile)) {
    const guide = brainElement('div', 'setup-brain-guide');
    guide.append(...brainGuideNodes(data.brain_profile, { install: false }));
    nodes.push(guide);
  }
  return nodes;
}

function checklistRow(item, data) {
  const row = brainElement('li', 'checklist-item');
  row.dataset.item = item.id;
  const failed = item.id === 'brain' && !!data.brain_failure;
  row.dataset.state = item.done ? 'done' : failed ? 'failed' : 'todo';
  const mark = brainElement('span', 'checklist-mark', item.done ? '✓' : failed ? '!' : '');
  mark.setAttribute('aria-hidden', 'true');
  const body = brainElement('div', 'checklist-body');
  const title = brainElement('span', 'checklist-title', item.title);
  title.append(brainElement('span', 'checklist-tag', item.tag), brainElement('span', 'visually-hidden', item.done ? '（已完成）' : '（未完成）'));
  body.appendChild(title);
  if (!item.done && item.text) body.appendChild(brainElement('span', 'setup-hint', item.text));
  if (failed) body.append(...checklistFailure(data));
  row.append(mark, body);
  if (!item.done && item.open) {
    const button = brainElement('button', 'secondary small', '去設定');
    button.type = 'button';
    button.dataset.open = item.id;
    button.setAttribute('aria-label', '去設定' + item.title);
    button.addEventListener('click', item.open);
    row.appendChild(button);
  }
  return row;
}

// 內容沒變時保留原節點。
function fillChecklist(container, data) {
  const key = JSON.stringify([data, checklistRequiredText()]);
  if (container.dataset.key === key) return;
  container.dataset.key = key;
  const list = brainElement('ul', 'checklist');
  list.append(...checklistItems(data).map(item => checklistRow(item, data)));
  container.replaceChildren(list);
}

function renderChecklists() {
  const data = checklistState.data;
  const known = !!data && data.running;
  const showOverview = known && !checklistComplete(data) && !data.dismissed;
  el('overview-checklist').hidden = !showOverview;
  if (showOverview) fillChecklist(el('overview-checklist-items'), data);
  if (!completionViewShown() || !known) return;
  fillChecklist(el('setup-done-checklist'), data);
  const stuck = !!data.brain_failure && !data.brain_replied;
  setText('setup-done-title', stuck ? '還差一步' : '到 Telegram 跟它打個招呼');
  setText('setup-done-card-title', stuck ? '設定完成，但' + assistantName + '還沒回覆成功' : '設定完成');
}

async function refreshChecklist() {
  if (activeTool !== 'overview' && !completionViewShown()) return;
  const request = ++checklistState.request;
  try {
    const res = await fetch('/api/onboarding');
    const json = await res.json();
    if (request !== checklistState.request || !res.ok || !json.ok) return;
    checklistState.data = json;
  } catch (_) {
    return;
  }
  renderChecklists();
}

// message 空字串代表清掉錯誤。
function showChecklistError(message) {
  setText('overview-checklist-error', message);
  el('overview-checklist-error').hidden = !message;
}

async function dismissChecklist() {
  const button = el('overview-checklist-dismiss');
  button.disabled = true;
  showChecklistError('');
  try {
    const res = await fetch('/api/onboarding/dismiss', { method: 'POST' });
    const json = await res.json();
    if (!res.ok || !json.ok) throw new Error(json.error || 'HTTP ' + res.status);
    // 收起前送出的查詢，回應一律作廢
    checklistState.request++;
    checklistState.data = { ...checklistState.data, dismissed: true };
    renderChecklists();
  } catch (error) {
    showChecklistError('無法收起清單：' + error.message);
  } finally {
    button.disabled = false;
  }
}

el('overview-checklist-dismiss').addEventListener('click', dismissChecklist);
