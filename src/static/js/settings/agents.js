function addAgentRow(name, agent) {
  agent = agent || {};
  const row = document.createElement('div');
  row.className = 'item-row';
  row.innerHTML =
    '<div class="item-head"><button type="button" class="secondary small danger remove-row">刪除</button></div>' +
    '<div class="row"><label>名稱</label><input data-f="name" type="text"></div>' +
    '<div class="row"><label>Profile</label><select data-f="profile">' +
      '<option value="claude-code">claude-code</option>' +
      '<option value="cursor">cursor</option>' +
      '<option value="kiro">kiro</option>' +
      '<option value="codex">codex</option>' +
      '<option value="agy">agy</option>' +
    '</select></div>' +
    '<div class="row"><label>模型</label><select data-f="model"><option value="">（預設）</option></select></div>' +
    '<div class="row"><label>Effort</label><input data-f="effort" type="text"></div>' +
    '<div class="row"><label>啟用</label><input data-f="enabled" type="checkbox"></div>' +
    '<div class="row"><label>擅長</label><input data-f="good_at" type="text"></div>';
  row.querySelector('[data-f=name]').value = name || '';
  row.querySelector('[data-f=effort]').value = agent.effort || '';
  row.querySelector('[data-f=enabled]').checked = agent.enabled !== false;
  const profileSel = row.querySelector('[data-f=profile]');
  profileSel.value = agent.profile || 'claude-code';
  row.querySelector('[data-f=good_at]').value = agent.good_at || '';
  row.querySelector('.remove-row').onclick = () => row.remove();
  el('agent-rows').appendChild(row);
  const modelSel = row.querySelector('[data-f=model]');
  populateModelSelect(modelSel, profileSel.value, agent.model || '');
  profileSel.addEventListener('change', () => {
    populateModelSelect(modelSel, profileSel.value, modelSel.value);
  });
}

el('add-allowed').onclick = () => addAllowedRow('', {});
el('add-agent').onclick = () => addAgentRow('', { enabled: true, profile: 'claude-code' });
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
      profile: row.querySelector('[data-f=profile]').value,
      good_at: row.querySelector('[data-f=good_at]').value,
    };
  }
  return agents;
}

