const SETUP_TOKEN_FORMAT = /^\d{6,}:[A-Za-z0-9_-]{20,}$/;
const SETUP_TOKEN_HINTS = {
  empty: '貼上後就能進行下一步。',
  bad: '格式看起來不對，應該是「數字:英數字」，請整串複製。',
  ok: '格式正確。',
};
const SETUP_EMPTY_RESULT = '還沒收到任何訊息。確認你傳給的是剛建立的 bot，再按一次「偵測」。';
const SETUP_OFFLINE = '無法連線到 telebrain，請確認服務仍在運行後再試';
const SETUP_DM_NAME = '和 bot 的私訊';

// chats：偵測回應；picked：已選對話的索引；manual：IDs 開放手動編輯；
// message：步驟 2 的提示（role 為 status 或 alert）。
// detectedToken：目前 chats 是用哪個 token 偵測的。
let setupState = { chats: [], picked: null, manual: false, detecting: false, message: null, done: false, detectedToken: '' };

function setupToken() {
  return val('f-chat.token').trim();
}

function setupTokenState() {
  const token = setupToken();
  if (!token) return 'empty';
  return SETUP_TOKEN_FORMAT.test(token) ? 'ok' : 'bad';
}

function setupIdsReady() {
  const group = val('f-chat.group_id').trim();
  return /^\d+$/.test(val('f-chat.admin_id').trim()) && (group === '' || /^-?\d+$/.test(group));
}

function setupFillIds(admin, group) {
  setVal('f-chat.admin_id', admin);
  setVal('f-chat.group_id', group);
  for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).dispatchEvent(new Event('input', { bubbles: true }));
}

function setupMarkState(mark, state, text) {
  mark.dataset.state = state;
  if (mark.textContent !== text) mark.textContent = text;
}

function refreshSetupSteps() {
  if (!simpleMode) return;
  const tokenState = setupTokenState();
  const tokenOk = tokenState === 'ok';
  const idsReady = setupIdsReady();
  const hint = el('setup-token-hint');
  hint.dataset.state = tokenState;
  setText('setup-token-hint', SETUP_TOKEN_HINTS[tokenState]);
  el('setup-step-1').dataset.token = tokenState;
  setupMarkState(el('setup-mark-1'), tokenOk ? 'done' : 'todo', tokenOk ? '✓' : '2');
  el('setup-step-2').dataset.locked = tokenOk ? 'false' : 'true';
  setupMarkState(el('setup-mark-2'), idsReady ? 'done' : tokenOk ? 'todo' : 'locked', idsReady ? '✓' : '3');

  const detect = el('setup-detect');
  detect.disabled = !tokenOk || setupState.detecting;
  setText('setup-detect', setupState.detecting ? '偵測中…' : setupState.chats.length ? '重新偵測' : '偵測');
  setText('setup-manual', setupState.manual ? '改用偵測' : '我想手動填寫');

  const showIds = setupState.manual || setupState.picked !== null;
  el('setup-ids').hidden = !showIds;
  for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).readOnly = !setupState.manual;

  const message = el('setup-detect-message');
  message.hidden = !setupState.message;
  if (setupState.message) {
    setText('setup-detect-message', setupState.message.text);
    message.setAttribute('role', setupState.message.role);
  }

  const starting = !!settingsBusy;
  el('setup-start').disabled = starting || !tokenOk || !idsReady;
  el('setup-spinner').hidden = !starting;
  setText('setup-start-text', starting ? '啟動中…' : '儲存並啟動');
}

function setupChatLabel(chat) {
  if (chat.kind === 'private') return (chat.from_name || chat.title) + '（你的私訊）';
  return chat.title;
}

function setupChatDescription(chat) {
  if (chat.kind === 'private') return '私訊 · 管理員 ID ' + (chat.from_id == null ? '未知' : chat.from_id);
  const sender = chat.from_name || '未知';
  return '群組 · ID ' + chat.chat_id + ' · 由 ' + sender + ' 傳送，會一併填入管理員';
}

function renderSetupResults() {
  const slot = el('setup-results-slot');
  slot.replaceChildren();
  if (setupState.chats.length === 0) return;
  const fieldset = document.createElement('fieldset');
  fieldset.id = 'setup-results';
  fieldset.className = 'setup-results';
  const legend = document.createElement('legend');
  legend.textContent = '偵測到 ' + setupState.chats.length + ' 個對話，選要當主場的那個';
  fieldset.appendChild(legend);
  setupState.chats.forEach((chat, index) => {
    const label = document.createElement('label');
    label.className = 'setup-option';
    const radio = document.createElement('input');
    radio.type = 'radio';
    radio.name = 'setup-chat';
    radio.checked = setupState.picked === index;
    radio.addEventListener('change', () => pickSetupChat(index));
    const text = document.createElement('span');
    text.className = 'setup-option-text';
    const name = document.createElement('span');
    name.className = 'setup-option-name';
    name.textContent = setupChatLabel(chat);
    const desc = document.createElement('span');
    desc.className = 'setup-option-desc';
    desc.textContent = setupChatDescription(chat);
    text.append(name, desc);
    label.append(radio, text);
    fieldset.appendChild(label);
  });
  slot.appendChild(fieldset);
}

function pickSetupChat(index) {
  const chat = setupState.chats[index];
  setupState.picked = index;
  setupState.manual = chat.from_id == null;
  const admin = chat.from_id == null ? '' : String(chat.from_id);
  setupFillIds(admin, chat.kind === 'private' ? '' : String(chat.chat_id));
  refreshSetupSteps();
}

function clearSetupPick() {
  const filledByPick = setupState.picked !== null;
  setupState.picked = null;
  setupState.chats = [];
  setupState.detectedToken = '';
  renderSetupResults();
  if (!setupState.manual || filledByPick) setupFillIds('', '');
}

function onSetupTokenInput() {
  if (!simpleMode || setupState.detectedToken === setupToken()) return;
  if (setupState.chats.length || setupState.picked !== null || setupState.message) {
    clearSetupPick();
    setupState.message = null;
    refreshSetupSteps();
  }
}

async function runSetupDetect() {
  if (setupState.detecting || setupTokenState() !== 'ok') return;
  const sentToken = setupToken();
  setupState.detecting = true;
  setupState.message = null;
  refreshSetupSteps();
  try {
    const res = await fetch('/settings/api/setup/detect', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ token: sentToken }),
    });
    const json = await res.json().catch(() => ({}));
    if (setupToken() !== sentToken) return;
    clearSetupPick();
    setupState.detectedToken = sentToken;
    if (!res.ok || !json.ok) {
      setupState.message = { text: json.error || '偵測失敗，請稍後再試', role: 'alert' };
    } else if ((json.chats || []).length === 0) {
      setupState.message = { text: SETUP_EMPTY_RESULT, role: 'status' };
    } else {
      setupState.chats = json.chats;
      renderSetupResults();
    }
  } catch (_) {
    if (setupToken() !== sentToken) return;
    clearSetupPick();
    setupState.message = { text: SETUP_OFFLINE, role: 'alert' };
  } finally {
    setupState.detecting = false;
    refreshSetupSteps();
  }
}

function toggleSetupManual() {
  setupState.manual = !setupState.manual;
  if (!setupState.manual && setupState.picked === null) setupFillIds('', '');
  refreshSetupSteps();
  if (setupState.manual) el('f-chat.admin_id').focus();
}

// 進入或離開首次設定畫面；離開時還原為一般設定表單的欄位狀態。
function enterSetupMode(on) {
  const token = el('f-chat.token');
  if (on) token.setAttribute('aria-describedby', 'setup-token-hint');
  else token.removeAttribute('aria-describedby');
  el('setup-footer').hidden = !on;
  el('setup-done').hidden = true;
  document.getElementById('view-settings').classList.remove('setup-done');
  if (!on) {
    el('setup-ids').hidden = false;
    for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).readOnly = false;
    return;
  }
  for (const id of ['f-chat.admin_id', 'f-chat.group_id']) if (val(id).trim() === '0') setVal(id, '');
  setupState = { chats: [], picked: null, manual: val('f-chat.admin_id').trim() !== '' || val('f-chat.group_id').trim() !== '', detecting: false, message: null, done: false, detectedToken: '' };
  renderSetupResults();
  refreshSetupSteps();
  startBrainSetup();
}

function setupHomeName() {
  const picked = setupState.picked === null ? null : setupState.chats[setupState.picked];
  if (picked) return picked.kind === 'private' ? SETUP_DM_NAME : picked.title;
  const group = val('f-chat.group_id').trim();
  return group === '' ? SETUP_DM_NAME : '群組 ' + group;
}

function showSetupDone() {
  setupState.done = true;
  setText('setup-done-text', '在「' + setupHomeName() + '」傳一句話，例如「明天下午三點提醒我繳電費」。幾秒內收到回覆，就代表一切正常。');
  el('setup-go-overview').href = reconnectUrl('?view=status');
  el('setup-go-settings').href = reconnectUrl('?view=settings');
  document.getElementById('view-settings').classList.add('setup-done');
  el('setup-done').hidden = false;
  el('setup-done').querySelector('h1').setAttribute('tabindex', '-1');
  el('setup-done').querySelector('h1').focus();
}

el('f-chat.token').addEventListener('input', onSetupTokenInput);
el('f-chat.token').addEventListener('change', event => {
  const trimmed = event.target.value.trim();
  if (trimmed !== event.target.value) {
    event.target.value = trimmed;
    updateSettingsState();
  }
});
el('setup-detect').addEventListener('click', runSetupDetect);
el('setup-manual').addEventListener('click', toggleSetupManual);
el('setup-start').addEventListener('click', () => runSettingsAction(true));
