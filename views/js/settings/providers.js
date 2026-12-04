// 設定的「AI Provider」區：所選分頁（一個分頁一種 kind）的安裝狀態、重新檢查（重新偵測並握手）、安裝與登入教學、
// 限制、該 kind 每個 Provider 的啟動設定，以及用某個 Provider 建立 Agent。模型清單由 models.js 呈現。
// 啟動設定的欄位就是表單狀態：每個 Provider 一個 .provider-item，collectProviders 從畫面組回設定的 providers。

// agents：偵測回應，null 為還沒取得；checks：各 profile 最近一次檢查的結果（state 為 running、passed、failed 或
// missing）；request 讓過期的偵測回應作廢。
const providerState = { selected: 'claude-code', agents: null, error: '', checks: {}, request: 0 };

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
  const row = brainElement('div', 'row');
  row.append(brainElement('label', '', label), control);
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
  const row = brainElement('div', 'provider-env-row');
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
  const item = brainElement('div', 'provider-item');
  item.dataset.providerId = String(provider.id);
  item.dataset.kind = provider.kind;
  item.dataset.name = provider.name;
  // stored 是載入或上次儲存的值；沒改過的欄位原樣送回
  item.stored = { command: provider.command || '', args: provider.args ?? null };

  const command = providerInput('command', 'text', provider.name + ' 的指令', item.stored.command);
  command.dataset.p = 'command';
  command.placeholder = '空白＝用預設指令';

  const useDefault = document.createElement('input');
  useDefault.type = 'checkbox';
  useDefault.dataset.p = 'default-args';
  useDefault.checked = item.stored.args === null;
  const useDefaultLabel = brainElement('label', 'provider-default-args');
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
  const argsBox = brainElement('div', 'provider-args');
  argsBox.append(useDefaultLabel, args);

  const env = brainElement('div', 'provider-env');
  env.dataset.p = 'env';
  env.append(...Object.entries(provider.env || {}).map(([name, value]) => providerEnvRow(name, value)));
  const addEnv = iconButton({ icon: 'plus', label: '新增環境變數' });
  addEnv.classList.add('boxed');
  addEnv.dataset.tipAlign = 'start';
  addEnv.dataset.p = 'add-env';
  addEnv.addEventListener('click', () => {
    const row = providerEnvRow('', '');
    env.append(row);
    updateSettingsState();
    row.querySelector('[data-e=name]').focus();
  });
  const envBox = brainElement('div', 'provider-env-box');
  envBox.append(env, addEnv, brainElement('p', 'setup-hint', '值是機密：存檔後只顯示遮罩，保留遮罩就沿用原值。'));

  const create = brainElement('button', '', '用這個 Provider 建立 Agent');
  create.type = 'button';
  create.dataset.p = 'create-agent';
  create.addEventListener('click', () => createAgentFromProvider(provider.id));
  const actions = brainElement('div', 'provider-row');
  actions.append(create, brainElement('span', 'setup-hint', '到 Agent 區新增一筆使用這個 Provider 的 Agent，' + assistantName + '不變。'));

  item.append(brainElement('h3', 'provider-item-title', provider.name), providerField('指令', command), providerField('參數', argsBox), providerField('環境變數', envBox), actions);
  return item;
}

function renderProviderLaunch(providers) {
  el('provider-launch').replaceChildren(...providers.map(providerItem));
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
    item.stored = { command: saved.command, args: saved.args };
    for (const entry of providerEnvEntries(item)) entry.row.querySelector('[data-e=value]').value = PROVIDER_SECRET_MASK;
  }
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
  for (const item of providerItems()) {
    item.hidden = item.dataset.kind !== profile;
    if (!item.hidden) ofKind++;
  }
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
