// 設定的「AI Provider」區：所選分頁（一個分頁一種 kind）的安裝狀態、重新檢查（重新偵測並握手）、安裝與登入教學、
// 限制、該 kind 每個 Provider 的啟動設定，以及用某個 Provider 建立 Agent。模型清單由 models.js 呈現。
// 啟動設定的欄位就是表單狀態：每個 Provider 一個 .provider-item，collectProviders 從畫面組回設定的 providers。

// agents：偵測回應，null 為還沒取得；checks：各 profile 最近一次檢查的結果（state 為 running、passed、failed 或
// missing）；request 讓過期的偵測回應作廢。accounts：claude-code Provider 的帳號狀態（以 provider_id 為鍵），null 為還沒取得，accountsRequest 讓過期的回應作廢。
const providerState = { selected: 'claude-code', agents: null, error: '', checks: {}, request: 0, accounts: null, accountsRequest: 0 };

function providerInfo(profile) {
  return providerState.agents?.find(agent => agent.profile === profile) || null;
}

// 環境變數的值是秘密：伺服器只回這個遮罩，原樣存回代表沿用原值。
const PROVIDER_SECRET_MASK = '__KEEP__';

function providerItems() {
  return [...el('provider-launch').querySelectorAll('.provider-item')];
}

// 表單裡的 Provider：id、kind、name。
function providerList() {
  return providerItems().map(item => ({ id: Number(item.dataset.providerId), kind: item.dataset.kind, name: item.dataset.name }));
}

function providerById(id) {
  return providerList().find(provider => provider.id === Number(id)) || null;
}

// 某 kind 的預設 Provider 是該 kind id 最小的那個；沒有時回 null。
function defaultProviderId(kind) {
  const ids = providerList().filter(provider => provider.kind === kind).map(provider => provider.id);
  return ids.length ? Math.min(...ids) : null;
}

function providerField(label, control) {
  const row = makeEl('div', 'row');
  row.append(makeEl('label', '', label), control);
  return row;
}

function providerInput(name, type, label, value) {
  const input = document.createElement('input');
  input.type = type;
  input.dataset.e = name;
  input.autocomplete = 'off';
  input.spellcheck = false;
  input.setAttribute('aria-label', label);
  input.value = value;
  return input;
}

function providerEnvRow(name, value) {
  const row = makeEl('div', 'provider-env-row');
  const nameInput = providerInput('name', 'text', '環境變數名稱', name);
  nameInput.placeholder = '名稱';
  const valueInput = providerInput('value', 'password', '環境變數的值', value);
  valueInput.placeholder = '值';
  // 選取整段，打字就取代遮罩
  valueInput.addEventListener('focus', () => valueInput.select());
  const remove = iconButton({ icon: 'trash', label: '移除', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  remove.dataset.e = 'remove';
  remove.addEventListener('click', () => { row.remove(); updateSettingsState(); });
  row.append(nameInput, valueInput, remove);
  return row;
}

function providerArgsText(args) {
  return (args || []).join('\n');
}

function providerItem(provider) {
  const item = makeEl('div', 'provider-item');
  item.dataset.providerId = String(provider.id);
  item.dataset.kind = provider.kind;
  item.dataset.name = provider.name;
  // stored 是載入或上次儲存的值；沒改過的欄位原樣送回
  item.stored = { command: provider.command || '', args: provider.args ?? null, configDir: provider.config_dir || '' };

  const command = providerInput('command', 'text', provider.name + ' 的指令', item.stored.command);
  command.dataset.p = 'command';
  command.placeholder = '空白＝用預設指令';

  const useDefault = document.createElement('input');
  useDefault.type = 'checkbox';
  useDefault.dataset.p = 'default-args';
  useDefault.checked = item.stored.args === null;
  const useDefaultLabel = makeEl('label', 'provider-default-args');
  useDefaultLabel.append(useDefault, document.createTextNode(' 使用預設參數'));
  const args = document.createElement('textarea');
  args.dataset.p = 'args';
  args.rows = 3;
  args.spellcheck = false;
  args.setAttribute('aria-label', provider.name + ' 的參數');
  args.placeholder = '一行一個參數；留空＝不帶任何參數';
  args.value = providerArgsText(item.stored.args);
  args.hidden = useDefault.checked;
  useDefault.addEventListener('change', () => { args.hidden = useDefault.checked; });
  const argsBox = makeEl('div', 'provider-args');
  argsBox.append(useDefaultLabel, args);

  const env = makeEl('div', 'provider-env');
  env.dataset.p = 'env';
  env.append(...Object.entries(provider.env || {}).map(([name, value]) => providerEnvRow(name, value)));
  const addEnv = iconButton({ icon: 'plus', label: '新增環境變數', withText: true });
  addEnv.classList.add('secondary', 'small');
  addEnv.dataset.p = 'add-env';
  addEnv.addEventListener('click', () => {
    const row = providerEnvRow('', '');
    env.append(row);
    updateSettingsState();
    row.querySelector('[data-e=name]').focus();
  });
  const envBox = makeEl('div', 'provider-env-box');
  envBox.append(env, addEnv, makeEl('p', 'setup-hint', '值是機密：存檔後只顯示遮罩，保留遮罩就沿用原值。'));

  const create = makeEl('button', '', '用這個 Provider 建立 Agent');
  create.type = 'button';
  create.dataset.p = 'create-agent';
  create.addEventListener('click', () => createAgentFromProvider(provider.id));
  const actions = makeEl('div', 'provider-row');
  actions.append(create, makeEl('span', 'setup-hint', '到 Agent 區新增一筆使用這個 Provider 的 Agent，' + assistantName + '不變。'));

  const head = makeEl('div', 'provider-item-head');
  head.append(makeEl('h3', 'provider-item-title', provider.name));
  const note = makeEl('p', 'setup-hint provider-delete-note');
  note.dataset.state = 'bad';
  note.dataset.p = 'delete-note';
  note.setAttribute('role', 'alert');
  note.hidden = true;
  if (provider.kind === 'claude-code') {
    const remove = iconButton({ icon: 'trash', label: '刪除 Provider', tone: 'danger' });
    remove.dataset.tipAlign = 'end';
    remove.dataset.p = 'delete-provider';
    remove.addEventListener('click', () => deleteProviderItem(item));
    head.append(remove);
  }
  const fields = [head, note, providerField('指令', command), providerField('參數', argsBox), providerField('環境變數', envBox)];
  if (provider.kind === 'claude-code') fields.push(providerField('帳號資料夾', accountFolderBox(item, provider)));
  item.append(...fields, actions);
  return item;
}

// PowerShell 登入指令：帳號資料夾空白時登入這台電腦預設的帳號。
function claudeLoginCommand(folder) {
  const dir = folder.trim();
  if (dir === '') return 'claude';
  const shown = /^~(?=[\\/]|$)/.test(dir) ? '$HOME' + dir.slice(1) : dir;
  return '$env:CLAUDE_CONFIG_DIR="' + shown + '"; claude';
}

// claude-code Provider 的帳號資料夾：輸入框、可複製的登入指令、登入狀態與重新檢查。
function accountFolderBox(item, provider) {
  const folder = providerInput('config-dir', 'text', provider.name + ' 的帳號資料夾', item.stored.configDir);
  folder.dataset.p = 'config-dir';
  folder.placeholder = '空白＝這台電腦預設的 Claude 登入';
  const login = makeEl('code');
  login.dataset.p = 'login-command';
  const copy = iconButton({ icon: 'copy', label: '複製' });
  copy.dataset.tipAlign = 'end';
  copy.dataset.p = 'copy-login';
  copy.addEventListener('click', () => copyBrainCommand(claudeLoginCommand(folder.value), copy));
  const line = makeEl('div', 'setup-brain-command');
  line.append(login, copy);
  const showLogin = () => {
    const text = claudeLoginCommand(folder.value);
    if (login.textContent !== text) login.textContent = text;
  };
  folder.addEventListener('input', showLogin);
  showLogin();

  const state = makeEl('p', 'setup-brain-status');
  state.dataset.p = 'account-state';
  state.setAttribute('role', 'status');
  state.setAttribute('aria-live', 'polite');
  const recheck = iconButton({ icon: 'refresh', label: '重新檢查' });
  recheck.classList.add('boxed');
  recheck.dataset.tipAlign = 'end';
  recheck.dataset.p = 'recheck-account';
  recheck.addEventListener('click', loadClaudeAccounts);
  const stateRow = makeEl('div', 'provider-row');
  stateRow.append(state, recheck);

  const box = makeEl('div', 'provider-account');
  box.append(folder, makeEl('p', 'setup-hint', '用這個資料夾登入 Claude Code：在終端機貼上這行，進入後輸入 /login。'), line, stateRow);
  return box;
}

// 帳號狀態的一行字；account 是 null 時為讀不到。
function claudeAccountText(account) {
  if (!account) return { state: 'failed', text: '讀不到帳號狀態，請再按「重新檢查」。' };
  switch (account.state) {
    case 'signed_in': return { state: 'passed', text: '已登入 ' + account.email + (account.plan ? '（' + account.plan + '）' : '') };
    case 'signed_in_no_email': return { state: 'passed', text: '已登入（看不到 email）' };
    case 'api_key': return { state: 'passed', text: '使用 API key' };
    default: return { state: 'failed', text: '還沒登入' };
  }
}

function renderClaudeAccounts() {
  for (const item of providerItems()) {
    const state = item.querySelector('[data-p=account-state]');
    if (!state) continue;
    if (providerState.accounts === null) {
      state.dataset.state = '';
      state.textContent = '檢查中…';
      continue;
    }
    if (item.dataset.unsaved) {
      state.dataset.state = '';
      state.textContent = '還沒儲存，存檔後才會檢查登入狀態。';
      continue;
    }
    const shown = claudeAccountText(providerState.accounts[item.dataset.providerId] || null);
    state.dataset.state = shown.state;
    state.textContent = shown.text;
  }
}

// 讀每個 claude-code Provider 已儲存的帳號資料夾裡的登入狀態；伺服器只回狀態、email 與方案。
async function loadClaudeAccounts() {
  const request = ++providerState.accountsRequest;
  providerState.accounts = null;
  renderClaudeAccounts();
  let accounts = {};
  try {
    const res = await fetch('/settings/api/setup/claude-accounts');
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) accounts = Object.fromEntries((json.accounts || []).map(account => [String(account.provider_id), account]));
  } catch (_) {}
  if (request !== providerState.accountsRequest) return;
  providerState.accounts = accounts;
  renderClaudeAccounts();
}

// 存檔會改掉帳號資料夾的已存 Provider；沒改就是空陣列，新增還沒存的不算。
function changedAccountFolders() {
  return providerItems().filter(item => {
    const input = item.querySelector('[data-p=config-dir]');
    return input && !item.dataset.unsaved && input.value.trim() !== item.stored.configDir;
  });
}

// 改帳號資料夾前先問；回 false 代表使用者不改，呼叫端不存檔。
async function confirmAccountFolderChange() {
  if (changedAccountFolders().length === 0) return true;
  // 讓確認框的上一個按鈕處理完（它會在回呼後關閉對話框），再開這一個
  await Promise.resolve();
  return new Promise(resolve => openConfirmDialog({
    title: '改帳號資料夾？',
    body: '改了帳號資料夾，用這個 Provider 的對話都會重新開始。要繼續嗎？',
    confirmLabel: '繼續',
    cancelLabel: '先不要',
    onConfirm: () => resolve(true),
    onCancel: () => resolve(false),
  }));
}
const PROVIDER_NAME_MAX = 40;

// 新 Provider 的名稱有問題時回說明，沒問題回空字串；比對不分大小寫。
function providerNameProblem(name) {
  const trimmed = name.trim();
  const length = [...trimmed].length;
  if (length < 1 || length > PROVIDER_NAME_MAX) return 'Provider 名稱要 1 到 ' + PROVIDER_NAME_MAX + ' 個字。';
  if (providerList().some(provider => provider.name.trim().toLowerCase() === trimmed.toLowerCase())) return '已經有叫「' + trimmed + '」的 Provider（名稱不分大小寫）。';
  return '';
}

function closeProviderAddRow() {
  el('provider-add-row').hidden = true;
  el('provider-add-name').value = '';
  setMessage('provider-add-error', '');
}

function openProviderAddRow() {
  el('provider-add-row').hidden = false;
  setMessage('provider-add-error', '');
  el('provider-add-name').focus();
}

// 新增一個 claude-code Provider：id 是現有最大的 id 加 1，存檔走一般的儲存並套用。
function addClaudeProvider() {
  const name = el('provider-add-name').value.trim();
  const problem = providerNameProblem(name);
  if (problem) {
    setMessage('provider-add-error', problem);
    el('provider-add-name').focus();
    return;
  }
  const id = Math.max(0, ...providerList().map(provider => provider.id)) + 1;
  const item = providerItem({ id, kind: 'claude-code', name, command: '', args: null, env: {}, config_dir: '' });
  item.dataset.unsaved = '1';
  el('provider-launch').append(item);
  closeProviderAddRow();
  refreshAgentProviderOptions();
  renderClaudeAccounts();
  renderProviderPanel();
  updateSettingsState();
  item.querySelector('[data-p=config-dir]').focus();
}

// 用 id 這個 Provider 的工作室編號（W-n）；讀不到清單時回 null。
async function studioRefsOfProvider(id) {
  try {
    const res = await fetch('/api/studios');
    const json = await res.json();
    if (!res.ok) return null;
    return (json.studios || []).filter(studio => String(studio.provider_id) === id).map(studio => formatEntityRef('studio', studio.id));
  } catch (_) {
    return null;
  }
}

// 刪除一個 Provider；有 Agent 或工作室在用時不刪，在該 Provider 上列出 Agent 名稱與工作室編號。
async function deleteProviderItem(item) {
  const id = item.dataset.providerId;
  const agents = agentRows()
    .filter(row => row.querySelector('[data-f=provider]').value === id)
    .map(row => '「' + (row.querySelector('[data-f=name]').value.trim() || '未命名') + '」');
  const studios = await studioRefsOfProvider(id);
  const note = item.querySelector('[data-p=delete-note]');
  const users = [];
  if (agents.length > 0) users.push('Agent ' + agents.join('、'));
  if (studios?.length > 0) users.push('工作室 ' + studios.join('、'));
  const problem = studios === null ? '讀不到工作室清單，無法確認有沒有工作室在用 ' + item.dataset.name + '，請再按一次。'
    : users.length > 0 ? '不能刪除 ' + item.dataset.name + '：' + users.join('，') + ' 還在用它。先把它們改用別的 Provider。' : '';
  note.hidden = problem === '';
  note.textContent = problem;
  if (problem !== '') return;
  openConfirmDialog({
    title: '刪除 Provider「' + item.dataset.name + '」？',
    body: '按「儲存並套用」後才會真的刪除。',
    confirmLabel: '刪除',
    cancelLabel: '先不要',
    danger: true,
    onConfirm: () => {
      item.remove();
      refreshAgentProviderOptions();
      renderProviderPanel();
      updateSettingsState();
    },
  });
}
function renderProviderLaunch(providers) {
  el('provider-launch').replaceChildren(...providers.map(providerItem));
  if (providerState.accounts !== null) renderClaudeAccounts();
  renderProviderPanel();
}

function collectProviderArgs(item) {
  if (item.querySelector('[data-p=default-args]').checked) return null;
  const text = item.querySelector('[data-p=args]').value;
  if (item.stored.args !== null && text === providerArgsText(item.stored.args)) return item.stored.args;
  return text.split(/\r?\n/).filter(line => line.trim() !== '');
}

// 名稱和值都空白的列不算；同一個 Provider 的重複名稱由 validateProviderInputs 擋下。
function providerEnvEntries(item) {
  return [...item.querySelectorAll('.provider-env-row')]
    .map(row => ({ row, name: row.querySelector('[data-e=name]').value.trim(), value: row.querySelector('[data-e=value]').value }))
    .filter(entry => entry.name !== '' || entry.value !== '');
}

function collectProviders() {
  return providerItems().map(item => ({
    id: Number(item.dataset.providerId),
    kind: item.dataset.kind,
    name: item.dataset.name,
    command: item.querySelector('[data-p=command]').value.trim(),
    args: collectProviderArgs(item),
    env: Object.fromEntries(providerEnvEntries(item).map(entry => [entry.name, entry.value])),
    config_dir: item.querySelector('[data-p=config-dir]')?.value.trim() ?? '',
  }));
}

// 同一個 Provider 的環境變數名稱不得重複（不分大小寫）：組成物件時後面的值會蓋掉前面的。
function validateProviderInputs() {
  for (const item of providerItems()) {
    const seen = new Set();
    for (const entry of providerEnvEntries(item)) {
      const key = entry.name.toUpperCase();
      if (seen.has(key)) {
        showSection('models');
        selectModelProfileTab(item.dataset.kind);
        showBanner('error', item.dataset.name + ' 的環境變數「' + entry.name + '」重複了。');
        entry.row.querySelector('[data-e=name]').focus();
        return false;
      }
      seen.add(key);
    }
  }
  return true;
}

// 儲存成功後，送出的值與畫面上的環境變數都換回遮罩。
function markProvidersSaved(submitted) {
  for (const provider of submitted.providers) {
    provider.env = Object.fromEntries(Object.keys(provider.env).map(name => [name, PROVIDER_SECRET_MASK]));
  }
  for (const item of providerItems()) {
    const saved = submitted.providers.find(provider => provider.id === Number(item.dataset.providerId));
    if (!saved) continue;
    delete item.dataset.unsaved;
    item.stored = { command: saved.command, args: saved.args, configDir: saved.config_dir };
    for (const entry of providerEnvEntries(item)) entry.row.querySelector('[data-e=value]').value = PROVIDER_SECRET_MASK;
  }
  loadClaudeAccounts();
}

function renderProviderPanel() {
  const profile = providerState.selected;
  const info = providerInfo(profile);
  const badge = el('provider-installed');
  badge.hidden = !info;
  badge.dataset.installed = info ? String(info.installed) : '';
  setText('provider-installed', info ? (info.installed ? '已安裝' : '未安裝') : '');

  const check = providerState.error ? { state: 'failed', text: providerState.error } : providerState.checks[profile];
  const status = el('provider-check');
  status.hidden = !check;
  status.dataset.state = check ? check.state : '';
  setText('provider-check', check ? check.text : '');
  el('provider-recheck').disabled = check?.state === 'running';

  let ofKind = 0;
  const defaultId = defaultProviderId(profile);
  for (const item of providerItems()) {
    item.hidden = item.dataset.kind !== profile;
    if (!item.hidden) ofKind++;
    const remove = item.querySelector('[data-p=delete-provider]');
    if (remove) remove.hidden = Number(item.dataset.providerId) === defaultId;
  }
  el('provider-add').hidden = profile !== 'claude-code';
  if (profile !== 'claude-code') closeProviderAddRow();
  const fallback = providerById(defaultProviderId(profile));
  el('provider-default-note').hidden = ofKind < 2;
  setText('provider-default-note', ofKind < 2 ? '' : '安裝狀態與握手以「' + fallback.name + '」為準，用的是已儲存的啟動設定。');

  el('provider-missing-note').hidden = !info || info.installed;
  setText('provider-limit', !info ? '' : '限制：' + (brainLimitText(info) || '無') + '。');

  // 安裝狀態不明時兩段都展開
  const installed = !!info?.installed;
  const guide = el('provider-guide');
  const key = profile + ':' + installed;
  if (guide.dataset.key === key) return;
  guide.dataset.key = key;
  guide.replaceChildren(...brainGuideNodes(profile, { install: !installed, loginCollapsed: installed }));
}

async function detectProviders() {
  const request = ++providerState.request;
  let agents = null;
  try {
    const res = await fetch('/settings/api/setup/agents');
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) agents = json.agents || [];
  } catch (_) {}
  if (request !== providerState.request) return false;
  providerState.agents = agents;
  providerState.error = agents ? '' : '無法檢查安裝狀態，請再按一次「重新檢查」。';
  renderProviderPanel();
  return !!agents;
}

async function recheckProvider() {
  const profile = providerState.selected;
  providerState.error = '';
  providerState.checks[profile] = { state: 'running', text: '檢查中…' };
  renderProviderPanel();
  if (!await detectProviders()) {
    delete providerState.checks[profile];
    renderProviderPanel();
    return;
  }
  const info = providerInfo(profile);
  let result;
  if (!info?.installed) {
    result = { state: 'missing', text: '這台電腦找不到指令 ' + (info?.command || profile) + '。照下面的步驟安裝後再按「重新檢查」。' + BRAIN_RESTART_HINT };
  } else {
    result = await handshakeResult(profile);
  }
  providerState.checks[profile] = result;
  renderProviderPanel();
}

function showProviderTab(profile) {
  providerState.selected = profile;
  renderProviderPanel();
}

// 進入 AI Provider 區時重新偵測安裝狀態。
function openProviderSection() {
  renderProviderPanel();
  detectProviders();
  loadClaudeAccounts();
}

// unusedAgentName 是 base，已被使用時依序為 base-2、base-3…。
function unusedAgentName(base) {
  const taken = new Set([...el('agent-rows').querySelectorAll('[data-f=name]')].map(input => input.value.trim()));
  let name = base;
  for (let n = 2; taken.has(name); n++) name = base + '-' + n;
  return name;
}

// Agent 區上方的提示；text 為空字串時收起。
function showAgentCreatedNote(text) {
  el('agent-created-note').hidden = !text;
  setText('agent-created-note', text);
}

function createAgentFromProvider(providerId) {
  const provider = providerById(providerId);
  const name = unusedAgentName(provider.kind);
  addAgentRow(name, { provider_id: provider.id, enabled: true }, true);
  const search = el('agent-search');
  search.value = '';
  filterAgentRows();
  updateSettingsState();
  showSection('agents');
  showAgentCreatedNote('已新增使用 ' + provider.name + ' 的 Agent「' + name + '」，還沒儲存。可以改名稱或選模型，再按「儲存並套用」。' + assistantName + '沒有變。');
  const input = [...el('agent-rows').querySelectorAll('[data-f=name]')].find(item => item.value === name);
  input.focus();
  input.select();
}

el('provider-recheck').addEventListener('click', recheckProvider);
decorateButton(el('provider-add'), { icon: 'plus', label: '新增 Provider', withText: true });
decorateButton(el('provider-add-confirm'), { icon: 'check', label: '新增', withText: true });
decorateButton(el('provider-add-cancel'), { icon: 'x', label: '取消', tone: 'danger', withText: true });
el('provider-add').addEventListener('click', openProviderAddRow);
el('provider-add-confirm').addEventListener('click', addClaudeProvider);
el('provider-add-cancel').addEventListener('click', closeProviderAddRow);
el('provider-add-name').addEventListener('keydown', event => {
  if (event.key === 'Enter') { event.preventDefault(); addClaudeProvider(); }
  if (event.key === 'Escape') { event.preventDefault(); closeProviderAddRow(); }
});
