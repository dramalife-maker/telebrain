function addAgentRow(name, agent, isNew) {
  agent = agent || {};
  const row = document.createElement('div');
  row.className = 'item-row agent-item-row';

  const initialName = name || '';
  const initialProviderId = agent.provider_id ?? defaultProviderId('claude-code');
  const initialProvider = providerById(initialProviderId);
  const initialProviderName = initialProvider?.name || '（不存在的 Provider）';
  const initialModel = agent.model || '';
  const initialEffort = agent.effort || '';
  const initialEnabled = agent.enabled !== false;
  const initialGoodAt = agent.good_at || '';

  const headBtn = document.createElement('button');
  headBtn.type = 'button';
  headBtn.className = 'agent-row-head';
  headBtn.setAttribute('aria-expanded', isNew ? 'true' : 'false');
  headBtn.innerHTML =
    '<b class="agent-name">' + escapeHtml(initialName || '（未命名）') + '</b>' +
    '<span class="agent-profile-model">' + escapeHtml(initialProviderName) + ' · ' + escapeHtml(initialModel || '（預設）') + '</span>' +
    '<span class="agent-skill">' + escapeHtml(initialGoodAt) + '</span>' +
    '<span class="agent-status" data-enabled="' + (initialEnabled ? 'true' : 'false') + '">' + (initialEnabled ? '啟用' : '停用') + '</span>';

  const detail = document.createElement('div');
  detail.className = 'agent-row-detail';
  if (!isNew) detail.hidden = true;

  detail.innerHTML =
    '<div class="agent-detail-summary">' +
      '<span>AI Provider <b class="agent-summary-profile">' + escapeHtml(initialProviderName) + '</b> · 模型 <b class="agent-summary-model">' + escapeHtml(initialModel || '（預設）') + '</b> · effort <b class="agent-summary-effort">' + escapeHtml(initialEffort || '（預設）') + '</b></span>' +
      '<span class="agent-summary-skill">擅長：' + escapeHtml(initialGoodAt || '（未填寫）') + '</span>' +
    '</div>' +
    '<div class="agent-row-actions">' +
      '<button type="button" class="secondary small agent-edit-btn">編輯</button>' +
      '<button type="button" class="secondary small agent-toggle-btn">' + (initialEnabled ? '停用' : '啟用') + '</button>' +
      '<button type="button" class="secondary small danger agent-delete-btn">刪除…</button>' +
    '</div>' +
    '<div class="agent-row-editor"' + (isNew ? '' : ' hidden') + '>' +
      '<div class="row"><label>名稱</label><input data-f="name" type="text"></div>' +
      '<div class="row"><label>AI Provider</label><select data-f="provider"></select></div>' +
      '<div class="row"><label>模型</label><select data-f="model"><option value="">（預設）</option></select></div>' +
      '<div class="row"><label>Effort</label><input data-f="effort" type="text"></div>' +
      '<div class="row"><label>啟用</label><input data-f="enabled" type="checkbox"></div>' +
      '<div class="row"><label>擅長</label><input data-f="good_at" type="text"></div>' +
    '</div>';

  row.appendChild(headBtn);
  row.appendChild(detail);

  const nameInput = detail.querySelector('[data-f="name"]');
  const effortInput = detail.querySelector('[data-f="effort"]');
  const enabledInput = detail.querySelector('[data-f="enabled"]');
  const providerSel = detail.querySelector('[data-f="provider"]');
  const modelSel = detail.querySelector('[data-f="model"]');
  const goodAtInput = detail.querySelector('[data-f="good_at"]');

  nameInput.value = initialName;
  effortInput.value = initialEffort;
  enabledInput.checked = initialEnabled;
  providerSel.append(...providerList().map(provider => new Option(provider.name, String(provider.id))));
  if (!initialProvider) providerSel.append(new Option(initialProviderName, String(initialProviderId)));
  providerSel.value = String(initialProviderId);
  const kindOfRow = () => providerById(providerSel.value)?.kind || 'claude-code';
  goodAtInput.value = initialGoodAt;

  populateModelSelect(modelSel, kindOfRow(), initialModel);
  providerSel.addEventListener('change', () => {
    populateModelSelect(modelSel, kindOfRow(), modelSel.value);
    syncSummary();
    updateSettingsState();
  });

  function syncSummary() {
    const curName = nameInput.value.trim();
    const curProvider = providerById(providerSel.value)?.name || '（不存在的 Provider）';
    const curModel = modelSel.value.trim();
    const curEffort = effortInput.value.trim();
    const curEnabled = enabledInput.checked;
    const curGoodAt = goodAtInput.value.trim();

    headBtn.querySelector('.agent-name').textContent = curName || '（未命名）';
    headBtn.querySelector('.agent-profile-model').textContent = `${curProvider} · ${curModel || '（預設）'}`;
    headBtn.querySelector('.agent-skill').textContent = curGoodAt;
    const statusEl = headBtn.querySelector('.agent-status');
    statusEl.textContent = curEnabled ? '啟用' : '停用';
    statusEl.dataset.enabled = curEnabled ? 'true' : 'false';

    detail.querySelector('.agent-summary-profile').textContent = curProvider;
    detail.querySelector('.agent-summary-model').textContent = curModel || '（預設）';
    detail.querySelector('.agent-summary-effort').textContent = curEffort || '（預設）';
    detail.querySelector('.agent-summary-skill').textContent = `擅長：${curGoodAt || '（未填寫）'}`;
    detail.querySelector('.agent-toggle-btn').textContent = curEnabled ? '停用' : '啟用';
  }

  headBtn.onclick = () => {
    const expanded = headBtn.getAttribute('aria-expanded') === 'true';
    headBtn.setAttribute('aria-expanded', expanded ? 'false' : 'true');
    detail.hidden = expanded;
  };

  const editorEl = detail.querySelector('.agent-row-editor');
  const editBtn = detail.querySelector('.agent-edit-btn');
  editBtn.onclick = () => {
    editorEl.hidden = !editorEl.hidden;
  };

  const toggleBtn = detail.querySelector('.agent-toggle-btn');
  toggleBtn.onclick = () => {
    enabledInput.checked = !enabledInput.checked;
    syncSummary();
    updateSettingsState();
  };

  const deleteBtn = detail.querySelector('.agent-delete-btn');
  deleteBtn.onclick = () => {
    const curName = nameInput.value.trim() || '未命名 agent';
    openConfirmDialog({
      title: `刪除 agent「${curName}」？`,
      body: '儲存後才會真正刪除。',
      confirmLabel: '刪除',
      cancelLabel: '取消',
      danger: true,
      alternative: {
        label: '改為停用',
        onClick: () => {
          enabledInput.checked = false;
          syncSummary();
          updateSettingsState();
        }
      },
      onConfirm: () => {
        row.remove();
        updateSettingsState();
      }
    });
  };

  [nameInput, effortInput, goodAtInput, modelSel].forEach(input => {
    input.addEventListener('input', () => {
      syncSummary();
      updateSettingsState();
    });
  });
  enabledInput.addEventListener('change', () => {
    syncSummary();
    updateSettingsState();
  });

  const rowsContainer = el('agent-rows');
  if (isNew && rowsContainer.firstChild) {
    rowsContainer.insertBefore(row, rowsContainer.firstChild);
  } else {
    rowsContainer.appendChild(row);
  }
}

// agent 列所選 Provider 的 kind；Provider 不存在時是空字串。
function agentRowKind(row) {
  return providerById(row.querySelector('[data-f=provider]').value)?.kind || '';
}

// 大腦的「預設 Agent」下拉列出表單裡有名稱的 agent；selected 不在其中時仍列出並標示未設定。
function setBrainAgent(selected) {
  const select = el('f-brain.agent');
  const wanted = selected || '';
  const options = [];
  for (const row of el('agent-rows').querySelectorAll('.item-row')) {
    const name = row.querySelector('[data-f=name]').value.trim();
    if (!name || options.some(option => option[0] === name)) continue;
    const provider = providerById(row.querySelector('[data-f=provider]').value);
    const disabled = row.querySelector('[data-f=enabled]').checked ? '' : '，停用';
    options.push([name, `${name}（${provider?.name || '不存在的 Provider'}${disabled}）`]);
  }
  if (!options.some(option => option[0] === wanted)) options.push([wanted, wanted ? wanted + '（未設定）' : '（未設定）']);
  const key = JSON.stringify(options);
  if (select.dataset.key !== key) {
    select.dataset.key = key;
    select.replaceChildren(...options.map(([value, text]) => new Option(text, value)));
  }
  if (select.value !== wanted) select.value = wanted;
}

el('f-brain.agent').addEventListener('change', event => {
  const row = [...el('agent-rows').querySelectorAll('.item-row')].find(item => item.querySelector('[data-f=name]').value.trim() === event.target.value);
  if (row) populateModelSelect(el('f-brain.model'), agentRowKind(row), val('f-brain.model'));
});

el('brain-to-providers').addEventListener('click', event => {
  event.preventDefault();
  showSection('models');
});

function filterAgentRows() {
  const agentSearchInput = el('agent-search');
  const q = (agentSearchInput?.value || '').trim().toLowerCase();
  const rowsBox = el('agent-rows');
  if (!rowsBox) return;
  for (const row of rowsBox.querySelectorAll('.item-row')) {
    const name = (row.querySelector('[data-f="name"]')?.value || '').toLowerCase();
    const goodAt = (row.querySelector('[data-f="good_at"]')?.value || '').toLowerCase();
    const match = !q || name.includes(q) || goodAt.includes(q);
    row.hidden = !match;
    row.style.display = match ? '' : 'none';
  }
}

const agentSearchInput = el('agent-search');
if (agentSearchInput) {
  agentSearchInput.addEventListener('input', filterAgentRows);
}

el('add-allowed').onclick = () => addAllowedRow('', {});
el('add-agent').onclick = () => {
  addAgentRow('', { enabled: true }, true);
  filterAgentRows();
  updateSettingsState();
};
el('advanced-settings').onclick = () => openAdvanced();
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
  for (const row of el('agent-rows').querySelectorAll('.item-row')) {
    const name = row.querySelector('[data-f=name]').value.trim();
    if (!name) continue;
    agents[name] = {
      model: (() => { const v = row.querySelector('[data-f=model]').value.trim(); return v === '' ? null : v; })(),
      effort: (() => { const v = row.querySelector('[data-f=effort]').value.trim(); return v === '' ? null : v; })(),
      enabled: row.querySelector('[data-f=enabled]').checked,
      provider_id: Number(row.querySelector('[data-f=provider]').value),
      good_at: row.querySelector('[data-f=good_at]').value,
    };
  }
  return agents;
}
