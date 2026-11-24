function loadBrainBriefingDefault() {
  const text = settingsDefaults && settingsDefaults.brain_briefing;
  if (typeof text !== 'string') {
    showBanner('error', '尚未取得內建預設，請重新載入頁面後再試');
    return;
  }
  setVal('f-brain.briefing', text);
  updateSettingsState();
}
function collect() {
  let allowed = collectAllowed();
  let home_thread_id = optNum('f-chat.home_thread_id');
  let group_id = num('f-chat.group_id');
  if (simpleMode) {
    const admin_id = num('f-chat.admin_id');
    const typedGroup = val('f-chat.group_id').trim();
    const homeGroup = typedGroup !== '' ? typedGroup : admin_id > 0 ? String(admin_id) : '';
    allowed = {};
    if (homeGroup !== '') {
      allowed[homeGroup] = { user_ids: [admin_id], require_mention: false };
    }
    group_id = homeGroup === '' ? 0 : Number(homeGroup);
    home_thread_id = null;
  }
  return {
    chat: {
      platform: chatPlatform,
      token: val('f-chat.token'),
      admin_id: num('f-chat.admin_id'),
      group_id,
      home_thread_id,
      allowed,
    },
    mcp: {
      host: val('f-mcp.host').trim(),
      port: num('f-mcp.port'),
      token: val('f-mcp.token'),
    },
    brain: {
      agent: val('f-brain.agent').trim(),
      model: optStr('f-brain.model'),
      effort: optStr('f-brain.effort'),
      operator_salutation: optStr('f-brain.operator_salutation'),
      briefing: optStr('f-brain.briefing'),
      session_reset_after_hours: num('f-brain.session_reset_after_hours'),
    },
    heartbeat: {
      enabled: el('f-heartbeat.enabled').checked,
      interval_minutes: num('f-heartbeat.interval_minutes'),
      active_hours: optStr('f-heartbeat.active_hours'),
    },
    scheduler: {
      poll_interval_seconds: num('f-scheduler.poll_interval_seconds'),
      max_lateness_minutes: num('f-scheduler.max_lateness_minutes'),
      timezone: val('f-scheduler.timezone').trim(),
    },
    inbox: {
      digest_times: val('f-inbox.digest_times').split(',').map(s => s.trim()).filter(Boolean),
      raw_retention_days: num('f-inbox.raw_retention_days'),
      summary_retention_days: num('f-inbox.summary_retention_days'),
      processed_retention_days: num('f-inbox.processed_retention_days'),
      dm_whitelist: collectWhitelist('dm'),
      group_whitelist: collectWhitelist('group'),
      user_client_configured: !!(window.__inboxUserClientConfigured),
      user_client_api_id: optNum('f-uc.api_id'),
      user_client_api_hash: val('f-uc.api_hash').trim(),
      todo_destination: val('f-inbox.todo_destination') || 'mytodo',
      todo_mcp_name: val('f-inbox.todo_mcp_name').trim(),
      todo_mcp_url: val('f-inbox.todo_mcp_url').trim(),
      todo_mcp_token: val('f-inbox.todo_mcp_token'),
      todo_instruction: val('f-inbox.todo_instruction'),
      advice_enabled: !!(el('f-inbox.advice_enabled') && el('f-inbox.advice_enabled').checked),
    },
    agents: collectAgents(),
  };
}

function fillForm(config) {
  chatPlatform = (config.chat && config.chat.platform) || 'telegram';
  const token = (config.chat && config.chat.token) || '';
  setVal('f-chat.token', token);
  el('token-set-note').hidden = !token;
  setVal('f-chat.admin_id', config.chat && config.chat.admin_id);
  setVal('f-chat.group_id', config.chat && config.chat.group_id);
  setVal('f-chat.home_thread_id', config.chat && config.chat.home_thread_id);
  el('allowed-rows').innerHTML = '';
  const allowed = (config.chat && config.chat.allowed) || {};
  const allowedKeys = Object.keys(allowed);
  if (allowedKeys.length === 0) addAllowedRow('', {});
  else allowedKeys.forEach(id => addAllowedRow(id, allowed[id]));

  setVal('f-brain.agent', config.brain && config.brain.agent);
  const brainAgentName = config.brain && config.brain.agent;
  const brainAgentCfg = brainAgentName && config.agents && config.agents[brainAgentName];
  const brainProfile = (brainAgentCfg && brainAgentCfg.profile) || brainAgentName || 'claude-code';
  populateModelSelect(el('f-brain.model'), brainProfile, (config.brain && config.brain.model) || '');
  setVal('f-brain.effort', config.brain && config.brain.effort);
  setVal('f-brain.session_reset_after_hours', config.brain && config.brain.session_reset_after_hours);
  setVal('f-brain.operator_salutation', config.brain && config.brain.operator_salutation);
  setVal('f-brain.briefing', config.brain && config.brain.briefing);

  el('agent-rows').innerHTML = '';
  const agents = config.agents || {};
  Object.keys(agents).forEach(name => addAgentRow(name, agents[name]));
  if (typeof filterAgentRows === 'function') filterAgentRows();

  setVal('f-mcp.host', config.mcp && config.mcp.host);
  setVal('f-mcp.port', config.mcp && config.mcp.port);
  setVal('f-mcp.token', config.mcp && config.mcp.token);
  const heartbeat = config.heartbeat || {};
  el('f-heartbeat.enabled').checked = !!heartbeat.enabled;
  setVal('f-heartbeat.interval_minutes', heartbeat.interval_minutes);
  setVal('f-heartbeat.active_hours', heartbeat.active_hours || '');
  setVal('f-scheduler.poll_interval_seconds', config.scheduler && config.scheduler.poll_interval_seconds);
  setVal('f-scheduler.max_lateness_minutes', config.scheduler && config.scheduler.max_lateness_minutes);
  setVal('f-scheduler.timezone', config.scheduler && config.scheduler.timezone);

  const inbox = config.inbox || {};
  window.__inboxUserClientConfigured = !!inbox.user_client_configured;
  setVal('f-inbox.digest_times', (inbox.digest_times || []).join(', '));
  setVal('f-inbox.raw_retention_days', inbox.raw_retention_days);
  setVal('f-inbox.summary_retention_days', inbox.summary_retention_days);
  setVal('f-inbox.processed_retention_days', inbox.processed_retention_days);
  setVal('f-inbox.todo_destination', inbox.todo_destination || 'mytodo');
  setVal('f-inbox.todo_mcp_name', inbox.todo_mcp_name || '');
  setVal('f-inbox.todo_mcp_url', inbox.todo_mcp_url || '');
  setVal('f-inbox.todo_mcp_token', inbox.todo_mcp_token || '');
  setVal('f-inbox.todo_instruction', inbox.todo_instruction || '');
  if (el('f-inbox.advice_enabled')) el('f-inbox.advice_enabled').checked = !!inbox.advice_enabled;
  syncTodoDestinationFields();
  fillWhitelist('dm', inbox.dm_whitelist || []);
  fillWhitelist('group', inbox.group_whitelist || []);
  setVal('f-uc.api_id', inbox.user_client_api_id);
  setVal('f-uc.api_hash', inbox.user_client_api_hash || '');
  refreshUserClientStatus();
  refreshInboxDialogs();
}

function sectionFor(field) {
  if (!field || field === 'general') return null;
  if (field.startsWith('mcp.') || field.startsWith('scheduler.')) {
    return 'system';
  }
  if (field.startsWith('chat.')) return 'chat';
  if (field.startsWith('inbox.') || field.startsWith('user-client')) return 'inbox';
  if (field.startsWith('brain.') || field.startsWith('heartbeat.')) return 'brain';
  if (field.startsWith('agents')) return 'agents';
  return null;
}

function markFieldError(input, errorId, message) {
  if (typeof openSettingsRow === 'function') openSettingsRow(input);
  input.classList.add('invalid');
  const div = document.createElement('div');
  div.className = 'field-error validation-error';
  div.id = errorId;
  div.setAttribute('role', 'alert');
  input.setAttribute('aria-invalid', 'true');
  input.setAttribute('aria-describedby', div.id);
  div.textContent = message;
  input.closest('.row').after(div);
}

function showFieldErrors(errors) {
  clearFieldErrors();
  const general = [];
  let firstSection = null;
  for (const err of errors) {
    const input = el('f-' + err.field);
    const section = sectionFor(err.field);
    if (section && !firstSection) firstSection = section;
    if (input) {
      markFieldError(input, 'error-' + input.id, err.message);
    } else {
      general.push(err.field === 'general' ? err.message : err.field + '：' + err.message);
    }
  }
  if (firstSection) {
    showSection(firstSection);
    form.querySelector('.invalid')?.focus();
  }
  if (general.length) showBanner('error', general.join('\n'));
}

function syncTodoDestinationFields() {
  const dest = val('f-inbox.todo_destination') || 'mytodo';
  const box = el('todo-mcp-fields');
  if (box) box.hidden = dest !== 'mcp_agent';
}
el('f-inbox.todo_destination') && (el('f-inbox.todo_destination').onchange = syncTodoDestinationFields);
syncTodoDestinationFields();

function clearFieldErrors() {
  for (const node of form.querySelectorAll('.validation-error')) node.remove();
  for (const input of form.querySelectorAll('.invalid')) {
    input.classList.remove('invalid');
    input.removeAttribute('aria-invalid');
    input.removeAttribute('aria-describedby');
  }
}

