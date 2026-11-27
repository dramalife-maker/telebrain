// 首次設定的「選大腦」步驟。操作者點選的大腦直接寫進設定表單（預設 Agent、對應的 agent 列、空的 model 與 effort），
// 所以儲存與切到進階設定都帶著它；自動預選只呈現表單裡的大腦、不改表單。握手與偵測的結果都不擋後面的步驟。
const BRAIN_LIMITED_TEXT = '收件匣的主動建議、分類、討論不能用';
const BRAIN_RESTART_HINT = '裝好後仍顯示「未安裝」時，結束 telebrain 再重新開啟：剛裝好的指令要重開後才找得到。';

// agents：偵測回應；selected：所選 profile；check：所選 profile 的握手（state 為 running、passed 或 failed）；
// request 讓過期的回應作廢。
let brainSetup = { agents: [], selected: '', check: null, loading: false, error: '', request: 0 };

function brainRowOf(profile) {
  const rows = [...el('agent-rows').querySelectorAll('.item-row')]
    .filter(row => row.querySelector('[data-f=profile]').value === profile);
  return rows.find(row => row.querySelector('[data-f=name]').value.trim() === profile)
    || rows.find(row => row.querySelector('[data-f=name]').value.trim() !== '')
    || null;
}

function brainSelectedInForm() {
  const name = val('f-brain.agent').trim();
  const row = [...el('agent-rows').querySelectorAll('.item-row')]
    .find(item => item.querySelector('[data-f=name]').value.trim() === name);
  const profile = row ? row.querySelector('[data-f=profile]').value : name;
  return BRAIN_GUIDES[profile] ? profile : 'claude-code';
}

function applyBrainToForm(profile) {
  let row = brainRowOf(profile);
  if (!row) {
    addAgentRow(profile, { profile, enabled: true });
    row = brainRowOf(profile);
  }
  row.querySelector('[data-f=enabled]').checked = true;
  row.querySelector('[data-f=model]').value = '';
  row.querySelector('[data-f=effort]').value = '';
  setVal('f-brain.agent', row.querySelector('[data-f=name]').value.trim());
  setVal('f-brain.model', '');
  setVal('f-brain.effort', '');
  updateSettingsState();
}

function brainInfo(profile) {
  return brainSetup.agents.find(agent => agent.profile === profile) || null;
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
    });
    const text = brainElement('span', 'setup-option-text');
    const title = brainElement('span', 'setup-option-name', guide.name);
    const state = brainElement('span', 'setup-brain-state', agent.installed ? '已安裝' : '未安裝');
    state.dataset.installed = agent.installed ? 'true' : 'false';
    title.append(' ', state);
    text.appendChild(title);
    if (!agent.inbox_supported) text.appendChild(brainElement('span', 'setup-option-desc setup-brain-limit', BRAIN_LIMITED_TEXT));
    label.append(radio, text);
    list.appendChild(label);
  }
}

async function copyBrainCommand(command, button) {
  try {
    await navigator.clipboard.writeText(command);
    button.textContent = '已複製';
  } catch (_) {
    button.textContent = '無法複製，請手動選取';
  }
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
  slot.replaceChildren();
  const guide = BRAIN_GUIDES[profile];
  slot.appendChild(brainElement('h3', '', '安裝與登入 ' + guide.name));
  const steps = brainElement('ol', 'setup-brain-steps');
  for (const step of guide.steps) {
    const item = brainElement('li', '', step.text);
    if (step.command) {
      const line = brainElement('div', 'setup-brain-command');
      const button = brainElement('button', 'secondary small', '複製');
      button.type = 'button';
      button.addEventListener('click', () => copyBrainCommand(step.command, button));
      line.append(brainElement('code', '', step.command), button);
      item.appendChild(line);
    }
    steps.appendChild(item);
  }
  slot.appendChild(steps);
  const links = brainElement('p', 'setup-brain-links', '官方說明：');
  guide.links.forEach((link, index) => {
    const anchor = brainElement('a', '', link.label);
    anchor.href = link.url;
    anchor.target = '_blank';
    anchor.rel = 'noopener noreferrer';
    links.append(index === 0 ? '' : '、', anchor);
  });
  slot.append(links, brainElement('p', 'setup-hint', BRAIN_RESTART_HINT));
}

function brainStatusText(info) {
  if (brainSetup.loading) return { state: 'running', text: '檢查這台電腦裝了哪些大腦…' };
  if (brainSetup.error) return { state: 'failed', text: brainSetup.error + '。仍可繼續下面的步驟。' };
  if (!info) return null;
  if (!info.installed) return { state: 'missing', text: '這台電腦找不到指令 ' + info.command + '。照下面的步驟安裝後按「重新檢查」。仍可繼續下面的步驟，但裝好前大腦無法回覆。' };
  if (!brainSetup.check) return null;
  if (brainSetup.check.state === 'running') return { state: 'running', text: '正在和 ' + BRAIN_GUIDES[info.profile].name + ' 握手…' };
  if (brainSetup.check.state === 'passed') return { state: 'passed', text: '✓ 握手成功（只確認能啟動，沒有送出訊息）。' };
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
  const ready = !!info && info.installed && brainSetup.check?.state === 'passed';
  setupMarkState(el('setup-mark-brain'), ready ? 'done' : 'todo', ready ? '✓' : '1');
}

async function checkBrain(profile) {
  const request = ++brainSetup.request;
  brainSetup.check = { state: 'running' };
  renderBrainStep();
  let check;
  try {
    const res = await fetch('/settings/api/setup/agents/check', {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ profile }),
    });
    const json = await res.json().catch(() => ({}));
    if (!res.ok || !json.ok) check = { state: 'failed', reason: json.error || '握手失敗' };
    else check = json.passed ? { state: 'passed' } : { state: 'failed', reason: json.reason || '握手失敗' };
  } catch (_) {
    check = { state: 'failed', reason: SETUP_OFFLINE };
  }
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
    brainSetup.error = '無法檢查大腦的安裝狀態';
    renderBrainStep();
    return;
  }
  brainSetup.agents = agents;
  const selected = brainSetup.selected || brainSelectedInForm();
  brainSetup.selected = selected;
  renderBrainList();
  showBrain(selected);
}

// 進入首次設定畫面時重新偵測。
function startBrainSetup() {
  brainSetup = { agents: [], selected: '', check: null, loading: false, error: '', request: brainSetup.request };
  el('setup-brain-list').replaceChildren();
  detectBrains();
}

el('setup-brain-recheck').addEventListener('click', detectBrains);
