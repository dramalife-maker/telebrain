// Agent 區：左欄清單（#agent-list）與右欄詳情（#agent-rows）。每個 agent 一個 .agent-item-row，持有它的所有欄位
// （collectAgents 讀的就是這些欄位）；它的清單項是 row.listItem。同時只顯示選中的一列。

const agentField = (label, field, control) =>
  '<div class="row agent-field"><label>' + label + '</label><span class="agent-value" data-show="' + field + '"></span>' +
  '<span class="agent-editor" hidden>' + control + '</span><button type="button" class="agent-edit-field"></button></div>';

const AGENT_DETAIL =
  '<div class="agent-head"><h3 class="agent-name"></h3><button type="button" class="agent-toggle-btn"></button>' +
    '<button type="button" class="agent-delete-btn"></button></div>' +
  '<p class="agent-sub"></p>' +
  '<input data-f="enabled" type="checkbox" hidden>' +
  '<div class="agent-card"><h4>身分</h4>' +
    agentField('名稱', 'name', '<input data-f="name" type="text" aria-label="名稱">') +
    agentField('擅長', 'good_at', '<input data-f="good_at" type="text" aria-label="擅長">') +
  '</div>' +
  '<div class="agent-card"><h4>模型</h4>' +
    agentField('AI Provider', 'provider', '<select data-f="provider" aria-label="AI Provider"></select>') +
    agentField('模型', 'model', '<select data-f="model" aria-label="模型"><option value="">（預設）</option></select><input data-f="effort" type="text" aria-label="Effort" placeholder="effort">') +
  '</div>' +
  '<div class="agent-card"><h4>工作環境</h4>' +
    agentField('家', 'home_dir', '<input data-f="home_dir" type="text" aria-label="家" placeholder="留空用預設資料夾">') +
    '<p class="agent-gitignore" hidden>這個家是 git 專案，建議在 .gitignore 加上 .brain/</p>' +
    '<div class="row"><label>可存取專案</label><div class="agent-project-list"></div></div>' +
  '</div>' +
  '<div class="agent-card"><h4>記憶</h4><div class="agent-memory"></div></div>' +
  '<div class="agent-card"><h4>Skill<button type="button" class="agent-skill-add" disabled></button></h4><div class="agent-skill-list"></div></div>';

// 清單重畫前選中的 agent 名稱，重畫後選回它。
let selectedAgentName = '';

function agentRows() {
  return [...el('agent-rows').querySelectorAll('.agent-item-row')];
}

// Provider 新增或刪除後，每一列的 Provider 下拉照現有的 Provider 重建，選中的值不變；已被刪掉的顯示為不存在。
function refreshAgentProviderOptions() {
  for (const row of agentRows()) {
    const select = row.querySelector('[data-f=provider]');
    const current = select.value;
    select.replaceChildren(...providerList().map(provider => new Option(provider.name, String(provider.id))));
    if (!providerById(current)) select.append(new Option('（不存在的 Provider）', current));
    select.value = current;
    if (row.syncSummary) row.syncSummary();
  }
}

function openAgentField(field) {
  if (!field) return;
  field.querySelector('.agent-value').hidden = true;
  field.querySelector('.agent-edit-field').hidden = true;
  field.querySelector('.agent-editor').hidden = false;
}

function selectAgentRow(row) {
  for (const other of agentRows()) {
    other.hidden = other !== row;
    other.listItem.setAttribute('aria-current', other === row ? 'true' : 'false');
  }
  selectedAgentName = row.querySelector('[data-f=name]').value.trim();
  showAgentHome(row);
}

function resetAgentRows() {
  const current = agentRows().find(row => !row.hidden);
  if (current) selectedAgentName = current.querySelector('[data-f=name]').value.trim();
  el('agent-rows').replaceChildren();
  el('agent-list').replaceChildren();
}

// 清單畫完後選回原本的 agent，沒有就選第一個。
function restoreAgentSelection() {
  const rows = agentRows();
  const row = rows.find(item => item.querySelector('[data-f=name]').value.trim() === selectedAgentName) || rows[0];
  if (row) selectAgentRow(row);
}

function addAgentRow(name, agent, isNew) {
  agent = agent || {};
  const row = document.createElement('section');
  row.className = 'item-row agent-item-row';
  row.hidden = true;
  row.innerHTML = AGENT_DETAIL;
  decorateButton(row.querySelector('.agent-toggle-btn'), { icon: 'power', label: '停用' });
  decorateButton(row.querySelector('.agent-delete-btn'), { icon: 'trash', label: '刪除 agent', tone: 'danger' });
  const skillAdd = row.querySelector('.agent-skill-add');
  decorateButton(skillAdd, { icon: 'plus', label: '新增 skill' });
  skillAdd.dataset.tipAlign = 'end';
  for (const button of row.querySelectorAll('.agent-edit-field')) {
    decorateButton(button, { icon: 'pencil', label: '修改' });
    button.dataset.tipAlign = 'end';
  }

  const listItem = document.createElement('button');
  listItem.type = 'button';
  listItem.className = 'agent-list-item';
  listItem.innerHTML = '<i class="agent-dot"></i><span class="agent-list-text"><span class="agent-list-title"><b class="agent-list-name"></b><span class="agent-badge" hidden></span></span><span class="agent-list-sub"></span></span>';
  setNamedText(listItem.querySelector('.agent-badge'), '{assistant}使用中');
  listItem.agentRow = row;
  row.listItem = listItem;

  const initialName = name || '';
  const initialProviderId = agent.provider_id ?? defaultProviderId('claude-code');
  const initialProvider = providerById(initialProviderId);

  const field = key => row.querySelector(`[data-f="${key}"]`);
  const nameInput = field('name');
  const effortInput = field('effort');
  const enabledInput = field('enabled');
  const providerSel = field('provider');
  const modelSel = field('model');
  const goodAtInput = field('good_at');
  const homeInput = field('home_dir');

  row.agentHome = agentHomeState(initialName, agent, isNew);
  homeInput.value = agent.home_dir || '';
  // 欄位錯誤以 f-agents.<名稱>.home_dir 找到輸入框
  const syncHomeId = () => { homeInput.id = 'f-agents.' + nameInput.value.trim() + '.home_dir'; };
  nameInput.value = initialName;
  syncHomeId();
  // 大腦或收件匣分析用的是這一列時，改名後下拉跟著新名稱
  let followsBrain = false;
  let followsAnalysis = false;
  nameInput.addEventListener('focus', () => {
    const current = nameInput.value.trim();
    const unique = current !== '' && agentRows().every(other => other === row || other.querySelector('[data-f="name"]').value.trim() !== current);
    followsBrain = unique && el('f-brain.agent').value === current;
    followsAnalysis = unique && el('f-inbox.analysis_agent').value === current;
  });
  nameInput.addEventListener('input', () => {
    syncHomeId();
    const current = nameInput.value.trim();
    if (followsBrain && current) setBrainAgent(current);
    if (followsAnalysis && current) setAnalysisAgent(current);
  });

  effortInput.value = agent.effort || '';
  enabledInput.checked = agent.enabled !== false;
  goodAtInput.value = agent.good_at || '';
  providerSel.append(...providerList().map(provider => new Option(provider.name, String(provider.id))));
  if (!initialProvider) providerSel.append(new Option('（不存在的 Provider）', String(initialProviderId)));
  providerSel.value = String(initialProviderId);
  const kindOfRow = () => providerById(providerSel.value)?.kind || 'claude-code';
  populateModelSelect(modelSel, kindOfRow(), agent.model || '');

  function syncSummary() {
    const curName = nameInput.value.trim() || '（未命名）';
    const curGoodAt = goodAtInput.value.trim();
    const curModel = modelSel.value.trim();
    const curEffort = effortInput.value.trim();
    const curEnabled = enabledInput.checked;
    const show = (key, text) => { row.querySelector(`[data-show="${key}"]`).textContent = text; };
    row.querySelector('.agent-name').textContent = curName;
    show('name', curName);
    show('good_at', curGoodAt || '（未填寫）');
    show('provider', providerById(providerSel.value)?.name || '（不存在的 Provider）');
    show('model', curModel || curEffort ? `${curModel || '（預設）'} · ${curEffort || '（預設）'}` : '（預設）');
    show('home_dir', homeInput.value.trim() || row.agentHome.info?.default_home || '（預設資料夾）');
    const id = row.agentHome.id || row.agentHome.info?.id;
    row.querySelector('.agent-sub').textContent = [curGoodAt, id ? `編號 ${id}` : ''].filter(Boolean).join(' · ');
    const toggle = row.querySelector('.agent-toggle-btn');
    setButtonLabel(toggle, curEnabled ? '停用' : '啟用');
    setButtonTone(toggle, curEnabled ? 'danger' : 'success');
    listItem.querySelector('.agent-list-name').textContent = curName;
    listItem.querySelector('.agent-list-sub').textContent = curEnabled ? curGoodAt : '已停用';
    listItem.querySelector('.agent-dot').dataset.enabled = curEnabled ? 'true' : 'false';
  }
  row.syncSummary = syncSummary;

  const changed = () => {
    syncSummary();
    updateSettingsState();
  };
  providerSel.addEventListener('change', () => {
    populateModelSelect(modelSel, kindOfRow(), modelSel.value);
    changed();
  });
  [nameInput, effortInput, goodAtInput, modelSel, homeInput].forEach(input => input.addEventListener('input', changed));
  modelSel.addEventListener('change', changed);
  enabledInput.addEventListener('change', changed);

  for (const button of row.querySelectorAll('.agent-edit-field')) {
    button.onclick = () => {
      const box = button.closest('.agent-field');
      openAgentField(box);
      box.querySelector('input, select').focus();
    };
  }
  listItem.onclick = () => selectAgentRow(row);
  row.querySelector('.agent-skill-add').onclick = event => openAgentDrawer({ kind: 'new', row, opener: event.currentTarget });

  const setEnabled = value => {
    enabledInput.checked = value;
    changed();
  };
  row.querySelector('.agent-toggle-btn').onclick = () => setEnabled(!enabledInput.checked);
  row.querySelector('.agent-delete-btn').onclick = () => {
    openConfirmDialog({
      title: `刪除 agent「${nameInput.value.trim() || '未命名 agent'}」？`,
      body: '儲存後才會真正刪除。同名重建會是新的 agent 與新的家。',
      confirmLabel: '刪除',
      cancelLabel: '取消',
      danger: true,
      alternative: { label: '改為停用', onClick: () => setEnabled(false) },
      onConfirm: () => {
        const next = listItem.nextElementSibling || listItem.previousElementSibling;
        listItem.remove();
        row.remove();
        if (next) selectAgentRow(next.agentRow);
        updateSettingsState();
      }
    });
  };

  syncSummary();
  if (isNew) {
    el('agent-rows').prepend(row);
    el('agent-list').prepend(listItem);
    for (const box of row.querySelectorAll('.agent-field')) openAgentField(box);
    selectAgentRow(row);
  } else {
    el('agent-rows').appendChild(row);
    el('agent-list').appendChild(listItem);
  }
}

// agent 列所選 Provider 的 kind；Provider 不存在時是空字串。
function agentRowKind(row) {
  return providerById(row.querySelector('[data-f=provider]').value)?.kind || '';
}

// 表單裡有名稱的 agent，每個一項 [名稱, 顯示文字]。
function agentOptions() {
  const options = [];
  for (const row of agentRows()) {
    const name = row.querySelector('[data-f=name]').value.trim();
    if (!name || options.some(option => option[0] === name)) continue;
    const provider = providerById(row.querySelector('[data-f=provider]').value);
    const disabled = row.querySelector('[data-f=enabled]').checked ? '' : '，停用';
    options.push([name, `${name}（${provider?.name || '不存在的 Provider'}${disabled}）`]);
  }
  return options;
}

// 把 options（[值, 文字, 是否停用]）畫進 select 並選 wanted；wanted 不在其中時仍列出並標示未設定。停用的選項被選著時照常顯示。
function fillAgentSelect(select, options, wanted) {
  if (!options.some(option => option[0] === wanted)) options.push([wanted, wanted ? wanted + '（未設定）' : '（未設定）']);
  const key = JSON.stringify(options);
  if (select.dataset.key !== key) {
    select.dataset.key = key;
    select.replaceChildren(...options.map(([value, text, disabled]) => {
      const option = new Option(text, value);
      option.disabled = !!disabled;
      return option;
    }));
  }
  if (select.value !== wanted) select.value = wanted;
}

// 大腦的「預設 Agent」下拉列出表單裡有名稱的 agent；selected 不在其中時仍列出並標示未設定。清單同時標出它。
function setBrainAgent(selected) {
  const wanted = selected || '';
  for (const row of agentRows()) {
    const name = row.querySelector('[data-f=name]').value.trim();
    row.listItem.querySelector('.agent-badge').hidden = !name || name !== wanted;
  }
  fillAgentSelect(el('f-brain.agent'), agentOptions(), wanted);
}

// 各 provider kind 能不能分析收件匣（GET /settings/api/setup/agents 的 inbox_supported）：kind 對 true／false。
// 查詢失敗是 null；沒列到的 kind 沒有鍵。兩者都視為未知，不擋。
let analysisKindSupport = null;
let analysisKindRequest = 0;

async function loadAnalysisKindSupport() {
  const request = ++analysisKindRequest;
  let support = null;
  try {
    const res = await fetch('/settings/api/setup/agents');
    const json = await res.json().catch(() => ({}));
    if (res.ok && json.ok) support = Object.fromEntries((json.agents || []).map(agent => [agent.profile, !!agent.inbox_supported]));
  } catch (_) {}
  if (request !== analysisKindRequest) return;
  analysisKindSupport = support;
  setAnalysisAgent(val('f-inbox.analysis_agent'));
}

// 收件匣「分析用的 Agent」下拉：第一項是空值「跟助理相同」，其後是表單裡有名稱的 agent；
// 所選 provider 不能分析收件匣的 agent 停用並註明。
function setAnalysisAgent(selected) {
  const kindOf = {};
  for (const row of agentRows()) {
    const name = row.querySelector('[data-f=name]').value.trim();
    if (name && !(name in kindOf)) kindOf[name] = agentRowKind(row);
  }
  const options = agentOptions().map(([name, text]) => analysisKindSupport?.[kindOf[name]] === false ? [name, text + ' — 不能分析收件匣', true] : [name, text]);
  fillAgentSelect(el('f-inbox.analysis_agent'), [['', '跟助理相同'], ...options], selected || '');
}

el('f-brain.agent').addEventListener('change', event => {
  const row = agentRows().find(item => item.querySelector('[data-f=name]').value.trim() === event.target.value);
  if (row) populateModelSelect(el('f-brain.model'), agentRowKind(row), val('f-brain.model'));
});

el('brain-to-providers').addEventListener('click', event => {
  event.preventDefault();
  showSection('models');
});

function filterAgentRows() {
  const query = el('agent-search').value.trim().toLowerCase();
  for (const row of agentRows()) {
    const name = row.querySelector('[data-f="name"]').value.toLowerCase();
    const goodAt = row.querySelector('[data-f="good_at"]').value.toLowerCase();
    row.listItem.hidden = !!query && !name.includes(query) && !goodAt.includes(query);
  }
}

el('agent-search').addEventListener('input', filterAgentRows);

el('add-allowed').onclick = () => addAllowedRow('', {});
el('add-agent').onclick = () => {
  addAgentRow('', { enabled: true }, true);
  filterAgentRows();
  updateSettingsState();
  agentRows()[0].querySelector('[data-f=name]').focus();
};
el('load-brain-briefing-default').onclick = () => loadBrainBriefingDefault();

el('check-port').onclick = async () => {
  const port = Number(val('f-mcp.port'));
  const res = await fetch('/settings/api/check-port', {
    method: 'POST', headers: {'content-type': 'application/json'},
    body: JSON.stringify({port}),
  }).then(r => r.json());
  const result = el('check-port-result');
  result.textContent = res.available ? '✓ 可用' : '✗ 被佔用';
  result.style.color = res.available ? 'var(--success)' : 'var(--danger)';
};

function collectAgents() {
  const agents = {};
  for (const row of agentRows()) {
    const name = row.querySelector('[data-f=name]').value.trim();
    if (!name) continue;
    agents[name] = {
      model: (() => { const v = row.querySelector('[data-f=model]').value.trim(); return v === '' ? null : v; })(),
      effort: (() => { const v = row.querySelector('[data-f=effort]').value.trim(); return v === '' ? null : v; })(),
      enabled: row.querySelector('[data-f=enabled]').checked,
      provider_id: Number(row.querySelector('[data-f=provider]').value),
      good_at: row.querySelector('[data-f=good_at]').value,
    };
    const state = row.agentHome;
    const home = row.querySelector('[data-f=home_dir]').value.trim();
    if (state.hasHome || home) agents[name].home_dir = home;
    if (state.projects) agents[name].projects = [...state.projects].sort((first, second) => first - second);
    // id 必須是最後一個鍵：adoptSavedAgents 事後補上它，快照才比得相同
    if (state.id !== undefined) agents[name].id = state.id;
  }
  return agents;
}
