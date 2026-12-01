const SETUP_TOKEN_FORMAT = /^\d{6,}:[A-Za-z0-9_-]{20,}$/;
const SETUP_TOKEN_HINTS = {
  empty: '貼上後就能進行下一步。',
  bad: '格式看起來不對，應該是「數字:英數字」，請整串複製。',
  ok: '格式正確。',
};
const SETUP_EMPTY_RESULT = '還沒收到任何訊息。確認你傳給的是剛建立的 bot，再按一次「偵測」。';
const SETUP_OFFLINE = '無法連線到 telebrain，請確認服務仍在運行後再試';
const SETUP_DM_NAME = '和 bot 的私訊';
// 儲存並啟動之前的步驟；card 是該步驟顯示的卡片。步驟列在它們之後另列收件匣步驟（inbox-setup.js）。
const SETUP_STEPS = [
  { id: 'provider', title: '選擇 AI Provider', card: 'setup-brain' },
  { id: 'token', title: 'Bot token', card: 'setup-step-1' },
  { id: 'chats', title: '找聊天', card: 'setup-step-2' },
  { id: 'start', title: '啟動', card: 'setup-step-start' },
];
const SETUP_STEP_BAR = [...SETUP_STEPS, { id: 'inbox', title: '收件匣' }];
// 續填進度存在 cookie：設定模式每次啟動的 port 不同，cookie 不分 port。只放非機密欄位，不得放 bot token。
const SETUP_COOKIE = 'telebrain_setup';
const SETUP_COOKIE_SECONDS = 7 * 24 * 60 * 60;
const SETUP_PROBE_ATTEMPTS = 60;
const SETUP_PROBE_INTERVAL_MS = 500;
// 進度 cookie 保留的啟動失敗原因最多這麼多字，cookie 有大小上限。
const SETUP_FAILURE_LIMIT = 300;
// 啟動步驟連續讀不到狀態這麼多次就提示操作者。
const STARTUP_UNREACHABLE_POLLS = 6;
// 啟動步驟的等待序號；改變後舊的等待作廢。
let startupWait = 0;

// step：目前步驟；providerDone：已離開第一步（之後才保存進度）；restored：chats 與 ids 是從保存的進度接回的，
// 輸入 token 不清掉它們。chats：偵測回應；picked：已選對話的索引；manual：IDs 開放手動編輯；
// message：偵測步驟的提示（role 為 status 或 alert）；detectedToken：目前 chats 是用哪個 token 偵測的。
// failure：在啟動步驟被拒的原因；非空字串時續填回到啟動步驟，離開該步驟即清空。
function newSetupState() {
  return { step: 'provider', providerDone: false, restored: false, chats: [], picked: null, manual: false, detecting: false, message: null, done: false, detectedToken: '', botUsername: '', failure: '' };
}
let setupState = newSetupState();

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

function setupStepReady(id) {
  if (id === 'provider') return !brainSetup.loading;
  const tokenOk = setupTokenState() === 'ok';
  if (id === 'token') return tokenOk;
  if (id === 'chats') return setupIdsReady();
  return tokenOk && setupIdsReady();
}

function setupStepIndex() {
  return SETUP_STEPS.findIndex(step => step.id === setupState.step);
}

function readSetupProgress() {
  const entry = document.cookie.split('; ').find(item => item.startsWith(SETUP_COOKIE + '='));
  if (!entry) return null;
  try {
    const progress = JSON.parse(decodeURIComponent(entry.slice(SETUP_COOKIE.length + 1)));
    return progress && Object.hasOwn(BRAIN_GUIDES, progress.brain) ? progress : null;
  } catch (_) {
    return null;
  }
}

function writeSetupCookie(value, seconds) {
  document.cookie = SETUP_COOKIE + '=' + value + '; Max-Age=' + seconds + '; Path=/; SameSite=Strict';
}

function saveSetupProgress() {
  if (!simpleMode || !setupState.providerDone || setupState.done) return;
  const progress = {
    brain: brainSetup.selected || brainSelectedInForm(),
    bot: setupState.botUsername,
    chat: setupState.picked === null ? null : setupState.chats[setupState.picked],
    manual: setupState.manual,
    admin: val('f-chat.admin_id').trim(),
    group: val('f-chat.group_id').trim(),
    failure: setupState.failure,
  };
  writeSetupCookie(encodeURIComponent(JSON.stringify(progress)), SETUP_COOKIE_SECONDS);
}

function clearSetupProgress() {
  writeSetupCookie('', 0);
}

function setupFillIds(admin, group) {
  setVal('f-chat.admin_id', admin);
  setVal('f-chat.group_id', group);
  for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).dispatchEvent(new Event('input', { bubbles: true }));
}

// 把步驟列畫進 listId，窄畫面的一行摘要畫進 compactId；current 是目前步驟的索引。
function renderSetupStepBar(listId, compactId, current) {
  const list = el(listId);
  if (list.childElementCount !== SETUP_STEP_BAR.length) list.replaceChildren(...SETUP_STEP_BAR.map(() => document.createElement('li')));
  SETUP_STEP_BAR.forEach((step, index) => {
    const item = list.children[index];
    const state = index < current ? 'done' : index === current ? 'current' : 'todo';
    item.dataset.step = step.id;
    item.dataset.state = state;
    if (state === 'current') item.setAttribute('aria-current', 'step');
    else item.removeAttribute('aria-current');
    const text = (state === 'done' ? '✓ ' : (index + 1) + '. ') + step.title;
    if (item.textContent !== text) item.textContent = text;
  });
  setText(compactId, `步驟 ${current + 1} / ${SETUP_STEP_BAR.length} · ${SETUP_STEP_BAR[current].title}`);
}

function renderSetupSummary() {
  const brain = BRAIN_GUIDES[brainSetup.selected || brainSelectedInForm()];
  const rows = [
    ['大腦', brain.name, 'provider'],
    ['Bot', setupState.botUsername ? '@' + setupState.botUsername : '啟動時驗證 token', 'token'],
    ['主場', setupHomeName(), 'chats'],
    ['管理員 ID', val('f-chat.admin_id').trim(), ''],
  ];
  const summary = el('setup-summary');
  const key = JSON.stringify(rows);
  if (summary.dataset.key === key) return;
  summary.dataset.key = key;
  summary.replaceChildren(...rows.map(([label, value, step]) => {
    const row = document.createElement('div');
    const term = document.createElement('dt');
    term.textContent = label;
    const detail = document.createElement('dd');
    detail.textContent = value;
    row.append(term, detail);
    if (step) {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'setup-link';
      button.dataset.edit = step;
      button.textContent = '修改';
      button.setAttribute('aria-label', '修改' + label);
      button.addEventListener('click', () => goSetupStep(step));
      row.appendChild(button);
    }
    return row;
  }));
}

function refreshSetupSteps() {
  if (!simpleMode) return;
  const tokenState = setupTokenState();
  const tokenOk = tokenState === 'ok';
  const hint = el('setup-token-hint');
  hint.dataset.state = tokenState;
  setText('setup-token-hint', SETUP_TOKEN_HINTS[tokenState]);
  el('setup-step-1').dataset.token = tokenState;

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

  for (const step of SETUP_STEPS) el(step.card).hidden = step.id !== setupState.step;
  renderSetupStepBar('setup-steps', 'setup-steps-compact', setupStepIndex());
  if (setupState.step === 'start') renderSetupSummary();
  const last = setupStepIndex() === SETUP_STEPS.length - 1;
  el('setup-back').hidden = setupStepIndex() === 0;
  el('setup-next').hidden = last;
  el('setup-next').disabled = !setupStepReady(setupState.step);
  const starting = !!settingsBusy;
  el('setup-start').hidden = !last;
  el('setup-start').disabled = starting || !setupStepReady('start');
  el('setup-spinner').hidden = !starting;
  setText('setup-start-text', starting ? '啟動中…' : '儲存並啟動');
}

function goSetupStep(id) {
  setupState.step = id;
  if (id !== 'start') setupState.failure = '';
  saveSetupProgress();
  refreshSetupSteps();
  const heading = el(SETUP_STEPS[setupStepIndex()].card).querySelector('h2');
  heading.setAttribute('tabindex', '-1');
  heading.focus();
}

// 離開第一步：把所選的大腦寫進表單；所選的 Provider 未安裝時先確認。
function leaveProviderStep() {
  const profile = brainSetup.selected || brainSelectedInForm();
  const proceed = () => {
    if (brainSelectedInForm() !== profile) applyBrainToForm(profile);
    setupState.providerDone = true;
    goSetupStep('token');
  };
  const info = brainInfo(profile);
  if (!info || info.installed) {
    proceed();
    return;
  }
  openConfirmDialog({
    title: BRAIN_GUIDES[profile].name + ' 還沒安裝',
    body: '可以先繼續設定，但啟動後大腦無法回覆，直到裝好為止。',
    confirmLabel: '仍然繼續',
    cancelLabel: '留在這一步',
    onConfirm: proceed,
  });
}

function setupNext() {
  if (!setupStepReady(setupState.step)) return;
  if (setupState.step === 'provider') {
    leaveProviderStep();
    return;
  }
  if (setupState.step === 'token' && setupState.restored) {
    setupState.restored = false;
    setupState.detectedToken = setupToken();
  }
  goSetupStep(SETUP_STEPS[setupStepIndex() + 1].id);
}

function setupBack() {
  if (setupStepIndex() > 0) goSetupStep(SETUP_STEPS[setupStepIndex() - 1].id);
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
  saveSetupProgress();
  refreshSetupSteps();
}

function clearSetupPick() {
  const filledByPick = setupState.picked !== null;
  setupState.picked = null;
  setupState.chats = [];
  setupState.detectedToken = '';
  setupState.botUsername = '';
  setupState.restored = false;
  renderSetupResults();
  if (!setupState.manual || filledByPick) setupFillIds('', '');
}

function onSetupTokenInput() {
  if (!simpleMode || setupState.restored || setupState.detectedToken === setupToken()) return;
  if (setupState.chats.length || setupState.picked !== null || setupState.message) {
    clearSetupPick();
    setupState.message = null;
    saveSetupProgress();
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
    } else {
      setupState.botUsername = json.bot?.username || '';
      if ((json.chats || []).length === 0) {
        setupState.message = { text: SETUP_EMPTY_RESULT, role: 'status' };
      } else {
        setupState.chats = json.chats;
        renderSetupResults();
      }
    }
    saveSetupProgress();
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
  saveSetupProgress();
  refreshSetupSteps();
  if (setupState.manual) el('f-chat.admin_id').focus();
}

// 接回保存的進度：停在第一個沒完成的步驟，bot token 要重新貼上；上次啟動被拒時回到啟動步驟。
function restoreSetupProgress(progress) {
  const failure = typeof progress.failure === 'string' ? progress.failure : '';
  Object.assign(setupState, {
    step: failure ? 'start' : 'token', providerDone: true, restored: true,
    chats: progress.chat ? [progress.chat] : [], picked: progress.chat ? 0 : null,
    manual: !!progress.manual, botUsername: progress.bot || '', failure,
  });
  setVal('f-chat.admin_id', progress.admin || '');
  setVal('f-chat.group_id', progress.group || '');
}

function restartSetup() {
  clearSetupProgress();
  clearBanner();
  fillForm(savedConfig);
  enterSetupMode(true);
  updateSettingsState();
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
    el('setup-step-1').hidden = false;
    el('setup-step-2').hidden = false;
    el('setup-step-start').hidden = true;
    el('setup-ids').hidden = false;
    for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).readOnly = false;
    return;
  }
  for (const id of ['f-chat.admin_id', 'f-chat.group_id']) if (val(id).trim() === '0') setVal(id, '');
  setupState = newSetupState();
  setupState.manual = val('f-chat.admin_id').trim() !== '' || val('f-chat.group_id').trim() !== '';
  const progress = readSetupProgress();
  if (progress) restoreSetupProgress(progress);
  el('setup-resume').hidden = !progress;
  const repaste = setupState.failure ? '請按「Bot」旁的「修改」重新貼上。' : '請重新貼上。';
  if (progress) setText('setup-resume-text', '已接回上次的進度：' + (progress.chat || progress.admin ? 'AI Provider 與聊天都還在' : 'AI Provider 還在') + '。bot token 不會存在瀏覽器，' + repaste);
  renderSetupResults();
  startBrainSetup(progress?.brain);
  if (progress) applyBrainToForm(progress.brain);
  refreshSetupSteps();
  if (setupState.failure) showStartFailure(setupState.failure);
}

function showStartFailure(reason) {
  showBanner('error', '啟動失敗：' + reason);
}

// 儲存並啟動：伺服器向 Telegram 確認通過才寫入設定並啟動。回傳 false 代表什麼都沒存，原因已顯示在頁面上。
async function submitFirstStart() {
  if (!validateThreadInputs() || !validateProviderInputs()) return false;
  setupState.failure = '';
  saveSetupProgress();
  const submitted = collect();
  const res = await fetch('/settings/api/setup/start', {
    method: 'POST', headers: { 'content-type': 'application/json' },
    body: JSON.stringify(submitted),
  });
  const json = await res.json();
  if (!res.ok || !json.ok) {
    if (json.errors) {
      showFieldErrors(json.errors);
      return false;
    }
    const reason = json.error || '請查看日誌後再試一次。';
    setupState.failure = reason.slice(0, SETUP_FAILURE_LIMIT);
    saveSetupProgress();
    showStartFailure(reason);
    return false;
  }
  // MCP port 綁不到時伺服器另選 port
  if (json.mcp_port && json.mcp_port !== submitted.mcp.port) {
    setupRequestedPort = submitted.mcp.port;
    submitted.mcp.port = json.mcp_port;
    setVal('f-mcp.port', json.mcp_port);
  }
  settingsSource = 'store';
  markProvidersSaved(submitted);
  savedConfig = submitted;
  savedBaseline = configSnapshot(submitted);
  return true;
}

function setupHomeName() {
  const picked = setupState.picked === null ? null : setupState.chats[setupState.picked];
  if (picked) return picked.kind === 'private' ? SETUP_DM_NAME : picked.title;
  const group = val('f-chat.group_id').trim();
  return group === '' ? SETUP_DM_NAME : '群組 ' + group;
}

// waitForConsole 等 url 那個 origin 開始回應；跨 origin 只看得出有沒有回應。
async function waitForConsole(url) {
  const interval = Number(window.__SETUP_PROBE_MS) || SETUP_PROBE_INTERVAL_MS;
  for (let attempt = 0; attempt < SETUP_PROBE_ATTEMPTS; attempt++) {
    await new Promise(resolve => setTimeout(resolve, interval));
    try {
      await fetch(new URL('/api/status', url), { mode: 'no-cors', cache: 'no-store' });
      return true;
    } catch (_) {}
  }
  return false;
}

function startingStepShown() {
  return document.getElementById('view-settings').classList.contains('setup-starting');
}

// 精靈的啟動步驟：套用之後顯示「啟動中…」，直到服務啟動完成。
function openStartingStep() {
  document.getElementById('view-settings').classList.add('simple-setup', 'setup-starting');
  el('setup-starting').hidden = false;
  el('setup-starting-waiting').hidden = false;
  showStartingProblem('');
  renderSetupStepBar('setup-starting-steps', 'setup-starting-steps-compact', SETUP_STEPS.length - 1);
  lockShellNavigation(true);
  const heading = el('setup-starting-heading');
  heading.setAttribute('tabindex', '-1');
  heading.focus();
}

function leaveStartingStep() {
  startupWait++;
  document.getElementById('view-settings').classList.remove('simple-setup', 'setup-starting');
  el('setup-starting').hidden = true;
  lockShellNavigation(simpleMode);
}

// url 是連不上時提供的重新連線網址；空字串收起提示。
function showStartingProblem(url) {
  el('setup-starting-problem').hidden = !url;
  if (url) el('setup-starting-link').href = url;
}

// 設定已交付套用：這個頁面的伺服器即將關閉。停在啟動步驟，執行中的控制台一回應就轉過去等啟動完成。
async function showSetupStarting() {
  clearSetupProgress();
  setupState.done = true;
  const requested = setupRequestedPort ? '&from_port=' + setupRequestedPort : '';
  const target = reconnectUrl('?view=settings&setup=starting' + requested);
  openStartingStep();
  if (await waitForConsole(target)) {
    location.replace(target);
    return;
  }
  el('setup-starting-waiting').hidden = true;
  showStartingProblem(target);
}

// 執行中控制台的啟動步驟：狀態回報啟動完成才進收件匣步驟。連續讀不到狀態時提示，之後照樣繼續等。
async function awaitStartup(fromPort) {
  openStartingStep();
  const wait = ++startupWait;
  const interval = Number(window.__SETUP_PROBE_MS) || SETUP_PROBE_INTERVAL_MS;
  let failures = 0;
  while (wait === startupWait) {
    let status = null;
    try {
      const res = await fetch('/api/status', { cache: 'no-store' });
      if (res.ok) status = await res.json();
    } catch (_) {}
    if (wait !== startupWait) return;
    failures = status ? 0 : failures + 1;
    showStartingProblem(failures >= STARTUP_UNREACHABLE_POLLS ? location.href : '');
    if (status?.startup_complete) {
      leaveStartingStep();
      openInboxSetup({ origin: 'wizard', fromPort });
      return;
    }
    await new Promise(resolve => setTimeout(resolve, interval));
  }
}

function showCompletionSection() {
  const view = document.getElementById('view-settings');
  view.classList.add('simple-setup', 'setup-done');
  el('setup-done').hidden = false;
  const heading = el('setup-done-title');
  heading.setAttribute('tabindex', '-1');
  heading.focus();
}
// 執行中控制台的完成畫面；fromPort 是原本要用、但被占用的 port。
function showCompletionView(fromPort) {
  const port = Number(savedConfig?.mcp?.port) || Number(location.port);
  const url = new URL(location.href);
  url.searchParams.set('setup', 'done');
  if (fromPort) url.searchParams.set('from_port', fromPort);
  history.replaceState(history.state, '', url.pathname + url.search);
  el('setup-done-live').hidden = false;
  el('setup-done-next').hidden = false;
  setText('setup-done-card-title', '設定完成');
  setText('setup-done-title', '到 Telegram 跟它打個招呼');
  setText('setup-done-text', '這份清單在「總覽」也看得到。');
  setText('setup-done-url', location.origin);
  const changed = !!fromPort && Number(fromPort) !== port;
  el('setup-done-port').hidden = !changed;
  if (changed) setText('setup-done-port', `${fromPort} 被其他程式占用，已改用 ${port}。之後請用上面的網址。`);
  el('setup-go-overview').href = '?view=overview';
  el('setup-go-settings').href = '?view=settings';
  showCompletionSection();
  // 剛完成設定的清單重新顯示在總覽
  setChecklistDismissed(false);
  refreshChecklist();
}

function completionViewShown() {
  return !simpleMode && document.getElementById('view-settings').classList.contains('setup-done');
}

function leaveCompletionView() {
  if (!completionViewShown()) return;
  document.getElementById('view-settings').classList.remove('simple-setup', 'setup-done');
  el('setup-done').hidden = true;
  const url = new URL(location.href);
  url.searchParams.delete('setup');
  url.searchParams.delete('from_port');
  history.replaceState(history.state, '', url.pathname + url.search);
}

el('f-chat.token').addEventListener('input', onSetupTokenInput);
el('f-chat.token').addEventListener('change', event => {
  const trimmed = event.target.value.trim();
  if (trimmed !== event.target.value) {
    event.target.value = trimmed;
    updateSettingsState();
  }
});
for (const id of ['f-chat.admin_id', 'f-chat.group_id']) el(id).addEventListener('input', saveSetupProgress);
el('setup-detect').addEventListener('click', runSetupDetect);
el('setup-manual').addEventListener('click', toggleSetupManual);
el('setup-back').addEventListener('click', setupBack);
el('setup-next').addEventListener('click', setupNext);
el('setup-restart').addEventListener('click', restartSetup);
el('setup-start').addEventListener('click', () => runSettingsAction(true));
el('setup-done-copy').addEventListener('click', event => copyBrainCommand(el('setup-done-url').textContent, event.currentTarget));
for (const [id, tool] of [['setup-go-overview', 'overview'], ['setup-go-settings', 'settings']]) {
  el(id).addEventListener('click', event => {
    if (!completionViewShown()) return;
    event.preventDefault();
    showTool(tool, tool === 'settings' ? 'chat' : null);
  });
}
