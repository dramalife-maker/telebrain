// 首次設定的「選大腦」步驟。操作者點選的大腦直接寫進設定表單（預設 Agent、對應的 agent 列、空的 model 與 effort），
// 所以儲存與切到進階設定都帶著它；自動預選只呈現表單裡的大腦、不改表單。握手與偵測的結果都不擋後面的步驟。
// 沒有固定限制說明、偵測又回報不支援收件匣時顯示的限制。
const BRAIN_LIMITED_TEXT = '收件匣的主動建議、分類、討論不能用';
const BRAIN_PASSED_TEXT = '✓ 握手成功（只確認能啟動，沒有送出訊息）。';
const BRAIN_RESTART_HINT = '裝好後仍顯示「未安裝」時，結束 telebrain 再重新開啟：剛裝好的指令要重開後才找得到。';

// agents：偵測回應；selected：所選 profile；check：所選 profile 的握手（state 為 running、passed 或 failed）；
// request 讓過期的回應作廢。
let brainSetup = { agents: [], selected: '', check: null, loading: false, error: '', request: 0 };

function brainRowOf(profile) {
  const rows = [...el('agent-rows').querySelectorAll('.item-row')]
    .filter(row => agentRowKind(row) === profile);
  return rows.find(row => row.querySelector('[data-f=name]').value.trim() === profile)
    || rows.find(row => row.querySelector('[data-f=name]').value.trim() !== '')
    || null;
}

function brainSelectedInForm() {
  const name = val('f-brain.agent').trim();
  const row = [...el('agent-rows').querySelectorAll('.item-row')]
    .find(item => item.querySelector('[data-f=name]').value.trim() === name);
  const profile = row ? agentRowKind(row) : name;
  return BRAIN_GUIDES[profile] ? profile : 'claude-code';
}

function applyBrainToForm(profile) {
  const providerId = defaultProviderId(profile);
  let row = brainRowOf(profile);
  if (!row) {
    addAgentRow(profile, { provider_id: providerId, enabled: true });
    row = brainRowOf(profile);
  }
  // 精靈存的大腦用所選 kind 的預設 Provider
  const provider = row.querySelector('[data-f=provider]');
  if (provider.value !== String(providerId)) {
    provider.value = String(providerId);
    provider.dispatchEvent(new Event('change'));
  }
  row.querySelector('[data-f=enabled]').checked = true;
  row.querySelector('[data-f=model]').value = '';
  row.querySelector('[data-f=effort]').value = '';
  setBrainAgent(row.querySelector('[data-f=name]').value.trim());
  setVal('f-brain.model', '');
  setVal('f-brain.effort', '');
  updateSettingsState();
}

function brainInfo(profile) {
  return brainSetup.agents.find(agent => agent.profile === profile) || null;
}

// brainLimitText 是偵測到的 Provider 要顯示的限制；空字串代表沒有限制。
function brainLimitText(agent) {
  return BRAIN_GUIDES[agent.profile]?.limit || (agent.inbox_supported ? '' : BRAIN_LIMITED_TEXT);
}

function brainElement(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

function renderBrainList() {
  const list = el('setup-brain-list');
  list.replaceChildren();
  for (const agent of brainSetup.agents) {
    const guide = BRAIN_GUIDES[agent.profile];
    if (!guide) continue;
    const label = brainElement('label', 'setup-option');
    label.dataset.brain = agent.profile;
    const radio = document.createElement('input');
    radio.type = 'radio';
    radio.name = 'setup-brain';
    radio.value = agent.profile;
    radio.checked = brainSetup.selected === agent.profile;
    radio.addEventListener('change', () => {
      applyBrainToForm(agent.profile);
      showBrain(agent.profile);
      saveSetupProgress();
    });
    const text = brainElement('span', 'setup-option-text');
    const title = brainElement('span', 'setup-option-name', guide.name);
    const state = brainElement('span', 'setup-brain-state', agent.installed ? '已安裝' : '未安裝');
    state.dataset.installed = agent.installed ? 'true' : 'false';
    title.append(' ', state);
    text.appendChild(title);
    const limit = brainLimitText(agent);
    if (limit) text.appendChild(brainElement('span', 'setup-option-desc setup-brain-limit', limit));
    label.append(radio, text);
    list.appendChild(label);
  }
}

async function copyBrainCommand(command, button) {
  try {
    await navigator.clipboard.writeText(command);
    setButtonIcon(button, 'check');
    setButtonLabel(button, '已複製');
  } catch (_) {
    // 失敗的說明必須直接看得到
    button.className = 'secondary small';
    button.removeAttribute('aria-label');
    delete button.dataset.tip;
    button.textContent = '無法複製，請手動選取';
  }
}

function brainStepList(steps) {
  const list = brainElement('ol', 'setup-brain-steps');
  for (const step of steps) {
    const item = brainElement('li', '', step.text);
    if (step.command) {
      const line = brainElement('div', 'setup-brain-command');
      const button = iconButton({ icon: 'copy', label: '複製' });
      button.dataset.tipAlign = 'end';
      button.addEventListener('click', () => copyBrainCommand(step.command, button));
      line.append(brainElement('code', '', step.command), button);
      item.appendChild(line);
    }
    list.appendChild(item);
  }
  return list;
}

// brainGuideNodes 是一個 Provider 的教學節點。install 為 false 時不含安裝步驟；loginCollapsed 時登入步驟收合。
function brainGuideNodes(profile, { install = true, loginCollapsed = false } = {}) {
  const guide = BRAIN_GUIDES[profile];
  const nodes = [];
  if (install) {
    const part = brainElement('div', 'setup-brain-part');
    part.dataset.guide = 'install';
    part.append(brainElement('h3', '', '安裝'), brainStepList(guide.install));
    nodes.push(part);
  }
  const login = brainElement(loginCollapsed ? 'details' : 'div', 'setup-brain-part');
  login.dataset.guide = 'login';
  login.append(brainElement(loginCollapsed ? 'summary' : 'h3', '', loginCollapsed ? '登入說明' : '登入'), brainStepList(guide.login));
  nodes.push(login);
  const links = brainElement('p', 'setup-brain-links', '官方說明：');
  guide.links.forEach((link, index) => {
    const anchor = brainElement('a', '', link.label);
    anchor.href = link.url;
    anchor.target = '_blank';
    anchor.rel = 'noopener noreferrer';
    links.append(index === 0 ? '' : '、', anchor);
  });
  nodes.push(links);
  return nodes;
}

function renderBrainGuide(show) {
  const slot = el('setup-brain-guide');
  const profile = brainSetup.selected;
  slot.hidden = !show;
  if (!show) {
    slot.replaceChildren();
    delete slot.dataset.profile;
    return;
  }
  if (slot.dataset.profile === profile) return;
  slot.dataset.profile = profile;
  slot.replaceChildren(...brainGuideNodes(profile), brainElement('p', 'setup-hint', BRAIN_RESTART_HINT));
}

function brainStatusText(info) {
  if (brainSetup.loading) return { state: 'running', text: withAssistantName('檢查這台電腦裝了哪些{assistant}…') };
  if (brainSetup.error) return { state: 'failed', text: brainSetup.error + '。仍可繼續下面的步驟。' };
  if (!info) return null;
  if (!info.installed) return { state: 'missing', text: '這台電腦找不到指令 ' + info.command + '。照下面的步驟安裝後按「重新檢查」。仍可繼續下面的步驟，但裝好前' + assistantName + '無法回覆。' };
  if (!brainSetup.check) return null;
  if (brainSetup.check.state === 'running') return { state: 'running', text: '正在和 ' + BRAIN_GUIDES[info.profile].name + ' 握手…' };
  if (brainSetup.check.state === 'passed') return { state: 'passed', text: BRAIN_PASSED_TEXT };
  return { state: 'failed', text: brainSetup.check.reason + '。仍可繼續下面的步驟。' };
}

function renderBrainStep() {
  const info = brainInfo(brainSetup.selected);
  const status = brainStatusText(info);
  const node = el('setup-brain-status');
  node.hidden = !status;
  node.dataset.state = status ? status.state : '';
  node.textContent = status ? status.text : '';
  const needsGuide = !!info && (!info.installed || brainSetup.check?.state === 'failed');
  renderBrainGuide(needsGuide);
  el('setup-brain-recheck').hidden = brainSetup.loading || (!needsGuide && !brainSetup.error);
  refreshSetupSteps();
}

// handshakeResult 對已安裝的 profile 做一次握手，回傳 state（passed 或 failed）與給操作者看的 text；failed 另帶 reason。
async function handshakeResult(profile) {
  const failed = reason => ({ state: 'failed', reason, text: reason });
  try {
    const res = await fetch('/settings/api/setup/agents/check', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ profile }),
    });
    const json = await res.json().catch(() => ({}));
    if (!res.ok || !json.ok) return failed(json.error || '握手失敗');
    return json.passed ? { state: 'passed', text: BRAIN_PASSED_TEXT } : failed(json.reason || '握手失敗');
  } catch (_) {
    return failed(SETUP_OFFLINE);
  }
}

async function checkBrain(profile) {
  const request = ++brainSetup.request;
  brainSetup.check = { state: 'running' };
  renderBrainStep();
  const check = await handshakeResult(profile);
  if (request !== brainSetup.request) return;
  brainSetup.check = check;
  renderBrainStep();
}
// showBrain 呈現所選大腦的狀態，已安裝就自動握手。
function showBrain(profile) {
  brainSetup.selected = profile;
  brainSetup.check = null;
  brainSetup.request++;
  renderBrainStep();
  if (brainInfo(profile)?.installed) checkBrain(profile);
}

async function detectBrains() {
  const request = ++brainSetup.request;
  brainSetup.loading = true;
  brainSetup.error = '';
  brainSetup.check = null;
  renderBrainStep();
  let agents = null;
  try {
    const res = await fetch('/settings/api/setup/agents');
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) agents = json.agents || [];
  } catch (_) {}
  if (request !== brainSetup.request) return;
  brainSetup.loading = false;
  if (!agents) {
    brainSetup.error = withAssistantName('無法檢查{assistant}的安裝狀態');
    renderBrainStep();
    return;
  }
  brainSetup.agents = agents;
  const selected = brainSetup.selected || brainSelectedInForm();
  brainSetup.selected = selected;
  renderBrainList();
  showBrain(selected);
}

// 進入首次設定畫面時重新偵測；preselect 是接回的進度所選的 profile。
function startBrainSetup(preselect) {
  brainSetup = { agents: [], selected: preselect || '', check: null, loading: false, error: '', request: brainSetup.request };
  el('setup-brain-list').replaceChildren();
  detectBrains();
}

el('setup-brain-recheck').addEventListener('click', detectBrains);
