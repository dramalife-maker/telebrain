// 設定的「AI Provider」區：所選分頁的安裝狀態、重新檢查（重新偵測並握手）、安裝與登入教學、限制，以及用這個
// Provider 建立 Agent。模型清單由 models.js 呈現。
const PROVIDER_LIMITED_TEXT = '限制：' + BRAIN_LIMITED_TEXT + '。';

// agents：偵測回應，null 為還沒取得；checks：各 profile 最近一次檢查的結果（state 為 running、passed、failed 或
// missing）；request 讓過期的偵測回應作廢。
const providerState = { selected: 'claude-code', agents: null, error: '', checks: {}, request: 0 };

function providerInfo(profile) {
  return providerState.agents?.find(agent => agent.profile === profile) || null;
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

  el('provider-missing-note').hidden = !info || info.installed;
  setText('provider-limit', !info ? '' : info.inbox_supported ? '限制：無。' : PROVIDER_LIMITED_TEXT);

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

function createAgentFromProvider() {
  const profile = providerState.selected;
  const name = unusedAgentName(profile);
  addAgentRow(name, { profile, enabled: true }, true);
  const search = el('agent-search');
  search.value = '';
  filterAgentRows();
  updateSettingsState();
  showSection('agents');
  showAgentCreatedNote('已新增使用 ' + BRAIN_GUIDES[profile].name + ' 的 Agent「' + name + '」，還沒儲存。可以改名稱或選模型，再按「儲存」。大腦沒有變。');
  const input = [...el('agent-rows').querySelectorAll('[data-f=name]')].find(item => item.value === name);
  input.focus();
  input.select();
}

el('provider-recheck').addEventListener('click', recheckProvider);
el('provider-create-agent').addEventListener('click', createAgentFromProvider);
