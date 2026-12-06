// 收件匣連接元件（#inbox-connect）：申請 API ID 與 Hash、登入使用者帳號、勾選要監聽的聊天、主動建議開關。
// 有兩個外殼：首次設定在啟動後以整頁進入（shell 為 page，origin 為 wizard），設定的「收件匣」以置中對話框打開
// （shell 為 dialog；mode 為 connect 或 relogin，relogin 跳過 API 金鑰步驟）。儲存只改兩個白名單與主動建議
// （PUT /settings/api/setup/inbox）；跳過不寫任何設定。欄位不在設定表單裡。
const INBOX_POLL_INTERVAL_MS = 1000;
const INBOX_POLL_ATTEMPTS = 15;
const INBOX_LOADING_TEXT = '正在取得最近對話…（最多 15 秒）';
const INBOX_TIMEOUT_TEXT = '還拿不到最近對話。按「重新取得」再試；也可以先儲存目前的勾選。';
const INBOX_NO_CONFIG_TEXT = '讀不到目前的白名單，為了不覆蓋它，這次不能儲存。請重新打開這一步。';

// whitelist：目前已存的項目（chat id → { kind, label }），null 為讀不到；picks：畫面上列出的聊天，
// chat id → { kind, name, label, checked }；advice：{ supported, stored }，supported 為 null 表示查不到；
// request 讓過期的非同步結果作廢。
function newInboxSetup(origin, fromPort) {
  return { origin, fromPort, shell: 'page', mode: 'connect', screen: '', busy: false, whitelist: null, picks: new Map(), loading: false, advice: { supported: null, stored: false }, request: 0 };
}
let inboxSetup = newInboxSetup('wizard', null);
let inboxSetupSerial = 0;

function inboxSetupShown() {
  if (inboxSetup.shell === 'dialog') return !el('inbox-connect-overlay').hidden;
  return document.getElementById('view-settings').classList.contains('inbox-setup');
}

function inboxSetupStale(request) {
  return request !== inboxSetup.request || !inboxSetupShown();
}

function showInboxError(text) {
  el('inbox-setup-error').hidden = !text;
  setText('inbox-setup-error', text || '');
}

// 小步驟列：取得 API 金鑰、驗證碼（含兩步驟驗證密碼）、選對話；重新登入沒有金鑰與選對話這兩步。
function renderInboxSubsteps(name) {
  const relogin = inboxSetup.shell === 'dialog' && inboxSetup.mode === 'relogin';
  const current = name === 'password' ? 'code' : name;
  const order = ['login', 'code', 'pick'];
  for (const item of document.querySelectorAll('#inbox-connect-steps [data-inbox-step]')) {
    const step = item.dataset.inboxStep;
    item.hidden = relogin && step === 'pick';
    item.textContent = step === 'login' && relogin ? '手機號碼' : { login: '取得 API 金鑰', code: '驗證碼', pick: '選對話' }[step];
    item.classList.toggle('done', !!current && order.indexOf(step) < order.indexOf(current));
    if (step === current) item.setAttribute('aria-current', 'step');
    else item.removeAttribute('aria-current');
  }
}

// API 金鑰的欄位與教學；重新登入時收起，已存的金鑰沿用。
function setInboxKeyVisible(visible) {
  for (const node of document.querySelectorAll('.inbox-key-only')) node.hidden = !visible;
  el('inbox-relogin-hint').hidden = visible;
}

function showInboxScreen(name) {
  inboxSetup.screen = name;
  for (const card of document.querySelectorAll('[data-inbox-screen]')) card.hidden = card.dataset.inboxScreen !== name;
  el('inbox-setup-save').hidden = name !== 'pick';
  renderInboxSubsteps(name);
}

function setInboxLoading(loading, status, state) {
  inboxSetup.loading = loading;
  const node = el('inbox-setup-dialog-status');
  node.hidden = !status;
  node.dataset.state = state || '';
  setText('inbox-setup-dialog-status', status || '');
  el('inbox-setup-save').disabled = loading || !inboxSetup.whitelist || inboxSetup.busy;
}

function inboxChoice(id, pick) {
  const label = document.createElement('label');
  label.className = 'setup-option';
  const box = document.createElement('input');
  box.type = 'checkbox';
  box.value = id;
  box.checked = pick.checked;
  box.addEventListener('change', () => { pick.checked = box.checked; });
  const text = brainElement('span', 'setup-option-text');
  text.append(brainElement('span', 'setup-option-name', pick.name), brainElement('span', 'setup-option-desc', 'ID ' + id));
  label.append(box, text);
  return label;
}

function renderInboxChoices() {
  for (const [kind, slot] of [['dm', 'inbox-setup-dms'], ['group', 'inbox-setup-groups']]) {
    const choices = [...inboxSetup.picks].filter(([, pick]) => pick.kind === kind).map(([id, pick]) => inboxChoice(id, pick));
    el(slot).replaceChildren(...(choices.length ? choices : [brainElement('p', 'setup-hint', '沒有可選的對話。')]));
  }
}

// 讀目前的白名單與主動建議；讀不到時回 null。
async function readStoredInbox() {
  try {
    const res = await fetch('/settings/api/config');
    const json = await res.json();
    if (!res.ok || json.source !== 'store') return null;
    return { inbox: json.config.inbox || {}, brain: json.config.brain?.agent, agents: json.config.agents || {}, providers: json.config.providers || [] };
  } catch (_) {
    return null;
  }
}

// 所選大腦能不能讀收件匣內容；查不到時回 null。
async function inboxBrainSupport(profile) {
  try {
    const res = await fetch('/settings/api/setup/agents');
    const json = await res.json();
    const found = (json.agents || []).find(agent => agent.profile === profile);
    return res.ok && found ? !!found.inbox_supported : null;
  } catch (_) {
    return null;
  }
}

function renderInboxAdvice(configured) {
  const advice = inboxSetup.advice;
  el('inbox-setup-advice-row').hidden = advice.supported !== true;
  // 沒設定過收件匣時預設開啟，設定過就照目前的值
  el('inbox-setup-advice').checked = configured ? advice.stored : true;
}

// 讀完目前設定才能知道白名單、主動建議與 api 欄位的預填值。
async function prepareInboxSetup(request) {
  const stored = await readStoredInbox();
  if (inboxSetupStale(request)) return false;
  if (!stored) {
    inboxSetup.whitelist = null;
    return true;
  }
  const entries = (kind, list) => (list || []).map(entry => [String(entry.chat_id), { kind, label: entry.label || '', autoAsk: !!entry.allow_auto_ask }]);
  inboxSetup.whitelist = new Map([...entries('dm', stored.inbox.dm_whitelist), ...entries('group', stored.inbox.group_whitelist)]);
  if (stored.inbox.user_client_api_id) el('inbox-setup-api-id').value = stored.inbox.user_client_api_id;
  if (stored.inbox.user_client_api_hash) el('inbox-setup-api-hash').value = stored.inbox.user_client_api_hash;
  const providerId = stored.agents[stored.brain]?.provider_id;
  const profile = stored.providers.find(provider => provider.id === providerId)?.kind || stored.brain;
  const supported = await inboxBrainSupport(profile);
  if (inboxSetupStale(request)) return false;
  inboxSetup.advice = { supported, stored: !!stored.inbox.advice_enabled };
  renderInboxAdvice(inboxSetup.whitelist.size > 0);
  return true;
}

async function userClientConnected() {
  try {
    const res = await fetch('/settings/api/user-client/status');
    const json = await res.json();
    return res.ok && !!json.connected;
  } catch (_) {
    return false;
  }
}

async function recentDialogs() {
  try {
    const res = await fetch('/settings/api/inbox/recent-dialogs');
    const json = await res.json();
    return res.ok && json.ok ? json.dialogs || [] : [];
  } catch (_) {
    return [];
  }
}

// 目前白名單先列出並勾選，再接上最近對話。
function seedInboxPicks() {
  inboxSetup.picks = new Map([...inboxSetup.whitelist].map(([id, entry]) => [id, { kind: entry.kind, name: entry.label || id, label: entry.label, autoAsk: entry.autoAsk, checked: true }]));
}

// 登入後收訊程式要連上才有清單，最多等 INBOX_POLL_ATTEMPTS 次。
async function loadInboxDialogs() {
  const request = ++inboxSetup.request;
  showInboxScreen('pick');
  el('inbox-setup-retry').hidden = true;
  if (!inboxSetup.whitelist) {
    el('inbox-setup-dms').replaceChildren();
    el('inbox-setup-groups').replaceChildren();
    setInboxLoading(false, INBOX_NO_CONFIG_TEXT, 'failed');
    return;
  }
  if (!inboxSetup.picks.size) seedInboxPicks();
  renderInboxChoices();
  setInboxLoading(true, INBOX_LOADING_TEXT, 'running');
  const interval = Number(window.__INBOX_POLL_MS) || INBOX_POLL_INTERVAL_MS;
  const attempts = Number(window.__INBOX_POLL_ATTEMPTS) || INBOX_POLL_ATTEMPTS;
  let dialogs = [];
  for (let attempt = 0; attempt < attempts && !dialogs.length; attempt++) {
    if (attempt > 0) await new Promise(resolve => setTimeout(resolve, interval));
    if (inboxSetupStale(request)) return;
    dialogs = await recentDialogs();
    if (inboxSetupStale(request)) return;
  }
  for (const dialog of dialogs) {
    const id = String(dialog.chat_id);
    if (!inboxSetup.picks.has(id)) {
      inboxSetup.picks.set(id, { kind: dialog.is_group ? 'group' : 'dm', name: dialog.title || id, label: dialog.title || '', checked: false });
    }
  }
  renderInboxChoices();
  el('inbox-setup-retry').hidden = dialogs.length > 0;
  setInboxLoading(false, dialogs.length ? '' : INBOX_TIMEOUT_TEXT, dialogs.length ? '' : 'failed');
}

// 打開收件匣步驟：帳號已登入時直接選聊天，否則從申請教學開始。
async function openInboxSetup({ origin, fromPort = null }) {
  inboxSetup = newInboxSetup(origin, fromPort);
  const request = inboxSetup.request = ++inboxSetupSerial * 1000;
  const view = document.getElementById('view-settings');
  view.classList.add('simple-setup', 'inbox-setup');
  el('inbox-setup').hidden = false;
  for (const id of ['inbox-setup-api-id', 'inbox-setup-api-hash', 'inbox-setup-phone', 'inbox-setup-code', 'inbox-setup-password']) el(id).value = '';
  el('inbox-setup-dms').replaceChildren();
  el('inbox-setup-groups').replaceChildren();
  el('inbox-setup-advice-row').hidden = true;
  showInboxError('');
  showInboxScreen('');
  const fromWizard = origin === 'wizard';
  el('inbox-setup-steps').hidden = !fromWizard;
  el('inbox-setup-steps-compact').hidden = !fromWizard;
  el('inbox-setup').appendChild(el('inbox-connect'));
  setInboxKeyVisible(true);
  if (fromWizard) renderSetupStepBar('inbox-setup-steps', 'inbox-setup-steps-compact', SETUP_STEP_BAR.length - 1);
  setText('inbox-setup-skip', '跳過');
  setButtonTone(el('inbox-setup-skip'), null);
  if (fromWizard) {
    const url = new URL(location.href);
    url.searchParams.set('setup', 'inbox');
    if (fromPort) url.searchParams.set('from_port', fromPort);
    history.replaceState(history.state, '', url.pathname + url.search);
  }
  const heading = el('inbox-setup-heading');
  heading.setAttribute('tabindex', '-1');
  heading.focus();
  const [prepared, connected] = await Promise.all([prepareInboxSetup(request), userClientConnected()]);
  if (!prepared || inboxSetupStale(request)) return;
  if (connected) loadInboxDialogs();
  else showInboxScreen('login');
}

// 離開收件匣步驟，畫面回到一般設定。
function leaveInboxSetup() {
  if (!inboxSetupShown()) return;
  inboxSetup.request = -1;
  document.getElementById('view-settings').classList.remove('simple-setup', 'inbox-setup');
  el('inbox-setup').hidden = true;
  const url = new URL(location.href);
  if (url.searchParams.get('setup') === 'inbox') {
    url.searchParams.delete('setup');
    url.searchParams.delete('from_port');
    history.replaceState(history.state, '', url.pathname + url.search);
  }
}

// 設定頁的連接對話框：把共用元件移進對話框；mode 為 connect（從 API 金鑰開始）或 relogin（只問手機號碼與驗證碼）。
async function openInboxConnect(mode, { showKey = false } = {}) {
  inboxSetup = newInboxSetup('settings', null);
  inboxSetup.shell = 'dialog';
  inboxSetup.mode = mode;
  const request = inboxSetup.request = ++inboxSetupSerial * 1000;
  el('inbox-connect-host').appendChild(el('inbox-connect'));
  el('inbox-connect-overlay').hidden = false;
  setText('inbox-connect-title', mode === 'relogin' ? '重新登入 Telegram' : '連接 Telegram 個人帳號');
  setText('inbox-setup-skip', '取消');
  setButtonTone(el('inbox-setup-skip'), 'danger');
  for (const id of ['inbox-setup-api-id', 'inbox-setup-api-hash', 'inbox-setup-phone', 'inbox-setup-code', 'inbox-setup-password']) el(id).value = '';
  el('inbox-setup-dms').replaceChildren();
  el('inbox-setup-groups').replaceChildren();
  el('inbox-setup-advice-row').hidden = true;
  showInboxError('');
  setInboxKeyVisible(mode === 'connect' || showKey);
  showInboxScreen('');
  const [prepared, connected] = await Promise.all([prepareInboxSetup(request), userClientConnected()]);
  if (!prepared || inboxSetupStale(request)) return;
  // 更換 API 金鑰時舊值不帶進欄位
  if (showKey) { el('inbox-setup-api-id').value = ''; el('inbox-setup-api-hash').value = ''; }
  if (mode === 'connect' && connected) loadInboxDialogs();
  else showInboxScreen('login');
  const target = mode === 'connect' || showKey ? el('inbox-setup-api-id') : el('inbox-setup-phone');
  if (inboxSetup.screen === 'login') target.focus();
}

function leaveInboxConnect() {
  inboxSetup.request = -1;
  el('inbox-connect-overlay').hidden = true;
  el('inbox-setup').appendChild(el('inbox-connect'));
}

// saved 表示剛存過設定。首次設定接著顯示完成畫面；設定頁的對話框關閉後重讀帳號狀態與勾選。
async function closeInboxSetup(saved, { banner = '' } = {}) {
  const { origin, fromPort, shell } = inboxSetup;
  if (shell === 'dialog') {
    leaveInboxConnect();
    await refreshUserClientStatus();
    if (typeof refreshInboxWatch === 'function') refreshInboxWatch();
    if (banner) showBanner('info', banner);
    return;
  }
  leaveInboxSetup();
  if (saved) await load();
  if (origin === 'wizard') {
    showTool('settings', 'chat');
    showCompletionView(fromPort);
    return;
  }
  showTool('settings', 'inbox');
  if (saved) showBanner('info', '已儲存監聽的聊天，立即生效。');
}
// 送出一個登入步驟；成功回回應內容，被拒時顯示原因並回 null。
async function sendInboxLogin(step, body) {
  if (inboxSetup.busy) return null;
  inboxSetup.busy = true;
  const request = inboxSetup.request;
  showInboxError('');
  const buttons = ['inbox-setup-send', 'inbox-setup-sign-in', 'inbox-setup-unlock'].map(el);
  for (const button of buttons) button.disabled = true;
  let answer = null;
  try {
    const res = await fetch('/settings/api/user-client/' + step, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) answer = json;
    else showInboxError(json.error || '登入失敗，請稍後再試');
  } catch (_) {
    showInboxError(SETUP_OFFLINE);
  }
  inboxSetup.busy = false;
  for (const button of buttons) button.disabled = false;
  return inboxSetupStale(request) ? null : answer;
}

function continueInboxLogin(answer) {
  if (!answer) return;
  if (answer.step === 'authorized') {
    el('inbox-setup-password').value = '';
    if (inboxSetup.shell === 'dialog' && inboxSetup.mode === 'relogin') closeInboxSetup(false, { banner: '已重新登入，監聽的對話沒有變。' });
    else loadInboxDialogs();
    return;
  }
  const next = answer.step === 'need_password' ? 'password' : 'code';
  showInboxScreen(next);
  el('inbox-setup-' + next).focus();
}

async function saveInboxSetup() {
  if (inboxSetup.busy || inboxSetup.loading || !inboxSetup.whitelist) return;
  const list = kind => [...inboxSetup.picks]
    .filter(([, pick]) => pick.kind === kind && pick.checked)
    .map(([id, pick]) => ({ chat_id: Number(id), ...(pick.label ? { label: pick.label } : {}), ...(pick.autoAsk ? { allow_auto_ask: true } : {}) }));
  const advice = inboxSetup.advice;
  const body = {
    dm_whitelist: list('dm'),
    group_whitelist: list('group'),
    // 大腦不支援時維持關閉；查不到支援狀態時不改
    advice_enabled: advice.supported === null ? advice.stored : advice.supported && el('inbox-setup-advice').checked,
  };
  inboxSetup.busy = true;
  el('inbox-setup-save').disabled = true;
  showInboxError('');
  let failure = '';
  try {
    const res = await fetch('/settings/api/setup/inbox', { method: 'PUT', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
    const json = await res.json().catch(() => ({}));
    if (!res.ok || !json.ok) failure = json.error || '儲存失敗，請稍後再試';
  } catch (_) {
    failure = SETUP_OFFLINE;
  }
  inboxSetup.busy = false;
  if (failure) {
    el('inbox-setup-save').disabled = false;
    showInboxError(failure);
    return;
  }
  if (inboxSetup.shell === 'dialog') {
    adoptSavedInbox(body);
    await closeInboxSetup(true, { banner: '已儲存監聽的聊天，立即生效。' });
    return;
  }
  settingsChannel?.postMessage('saved');
  await closeInboxSetup(true);
}

el('inbox-setup-send').addEventListener('click', async () => continueInboxLogin(await sendInboxLogin('start', {
  api_id: Number(el('inbox-setup-api-id').value.trim()) || 0,
  api_hash: el('inbox-setup-api-hash').value.trim(),
  phone: el('inbox-setup-phone').value.trim(),
})));
el('inbox-setup-sign-in').addEventListener('click', async () => continueInboxLogin(await sendInboxLogin('code', { code: el('inbox-setup-code').value.trim() })));
el('inbox-setup-unlock').addEventListener('click', async () => continueInboxLogin(await sendInboxLogin('password', { password: el('inbox-setup-password').value })));
el('inbox-setup-restart').addEventListener('click', () => {
  showInboxError('');
  showInboxScreen('login');
});
el('inbox-setup-retry').addEventListener('click', loadInboxDialogs);
el('inbox-setup-save').addEventListener('click', saveInboxSetup);
el('inbox-setup-skip').addEventListener('click', () => closeInboxSetup(false));
el('inbox-connect-overlay').addEventListener('keydown', event => {
  if (event.key === 'Escape' && !inboxSetup.busy) {
    event.preventDefault();
    closeInboxSetup(false);
  }
});
