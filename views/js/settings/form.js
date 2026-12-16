function loadBrainBriefingDefault() {
  const text = settingsDefaults && settingsDefaults.brain_briefing;
  if (typeof text !== 'string') {
    showBanner('error', '尚未取得內建預設，請重新載入頁面後再試');
    return;
  }
  setVal('f-brain.briefing', text);
  updateSettingsState();
}
// 逐鍵覆蓋的區塊；其餘的值（providers、agents）整個以畫面為準。
const SETTINGS_SECTIONS = ['chat', 'mcp', 'brain', 'heartbeat', 'scheduler', 'inbox', 'features', 'miniapp', 'mcp_gateway'];

// collect 是要送出的整份設定：以 savedConfig（最近一次讀到或存成功的整份設定）的深複製為底，再蓋上畫面欄位，
// 沒有畫面欄位的鍵必須原樣送回。區塊裡的清單與對照表（allowed、白名單）整個以畫面為準。
function collect() {
  const base = savedConfig ? JSON.parse(JSON.stringify(savedConfig)) : {};
  const screen = collectFields();
  const config = { ...base, ...screen };
  for (const section of SETTINGS_SECTIONS) config[section] = { ...base[section], ...screen[section] };
  return config;
}

// collectFields 是畫面欄位組成的設定。
function collectFields() {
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
      display_name: val('f-brain.display_name').trim(),
      briefing: optStr('f-brain.briefing'),
      session_reset_after_hours: num('f-brain.session_reset_after_hours'),
    },
    heartbeat: {
      enabled: el('f-heartbeat.enabled').checked,
      interval_minutes: num('f-heartbeat.interval_minutes'),
      active_hours: optStr('f-heartbeat.active_hours'),
      check_due: el('f-heartbeat.check_due').checked,
      check_inbox: el('f-heartbeat.check_inbox').checked,
      check_stuck: el('f-heartbeat.check_stuck').checked,
      check_briefing: el('f-heartbeat.check_briefing').checked,
    },
    scheduler: {
      poll_interval_seconds: num('f-scheduler.poll_interval_seconds'),
      max_lateness_minutes: num('f-scheduler.max_lateness_minutes'),
    },
    inbox: {
      digest_times: val('f-inbox.digest_times').split(',').map(s => s.trim()).filter(Boolean),
      owner_aliases: val('f-inbox.owner_aliases').split(/[,，、]/).map(s => s.trim()).filter(Boolean),
      analysis_agent: val('f-inbox.analysis_agent'),
      raw_retention_days: num('f-inbox.raw_retention_days'),
      summary_retention_days: num('f-inbox.summary_retention_days'),
      processed_retention_days: num('f-inbox.processed_retention_days'),
      dm_whitelist: collectWhitelist('dm'),
      group_whitelist: collectWhitelist('group'),
      user_client_configured: !!(window.__inboxUserClientConfigured),
      user_client_api_id: optNum('f-uc.api_id'),
      user_client_api_hash: val('f-uc.api_hash').trim(),
      advice_enabled: !!(el('f-inbox.advice_enabled') && el('f-inbox.advice_enabled').checked),
      show_tab: el('f-inbox.show_tab').checked,
    },
    features: {
      todo_sync: el('f-features.todo_sync').checked,
      advice_auto_ask: el('f-features.advice_auto_ask').checked,
      habit_learning: el('f-features.habit_learning').checked,
      coworker_bot: el('f-features.coworker_bot').checked,
    },
    miniapp: {
      enabled: el('f-miniapp.enabled').checked,
      port: num('f-miniapp.port'),
      public_url: val('f-miniapp.public_url').trim(),
    },
    mcp_gateway: {
      enabled: el('f-mcp_gateway.enabled').checked,
      port: num('f-mcp_gateway.port'),
      allowed_hosts: val('f-mcp_gateway.allowed_hosts').split(/[\s,，、]+/).filter(Boolean),
    },
    providers: collectProviders(),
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

  const brainAgentName = config.brain && config.brain.agent;
  const brainAgentCfg = brainAgentName && config.agents && config.agents[brainAgentName];
  const brainProfile = (config.providers || []).find(provider => provider.id === brainAgentCfg?.provider_id)?.kind || brainAgentName || 'claude-code';
  populateModelSelect(el('f-brain.model'), brainProfile, (config.brain && config.brain.model) || '');
  setVal('f-brain.effort', config.brain && config.brain.effort);
  setVal('f-brain.session_reset_after_hours', config.brain && config.brain.session_reset_after_hours);
  setVal('f-brain.operator_salutation', config.brain && config.brain.operator_salutation);
  setVal('f-brain.display_name', config.brain && config.brain.display_name);
  setVal('f-brain.briefing', config.brain && config.brain.briefing);

  // agent 列的 Provider 選項來自啟動設定，必須先畫
  resetAgentRows();
  renderProviderLaunch(config.providers || []);
  const agents = config.agents || {};
  Object.keys(agents).forEach(name => addAgentRow(name, agents[name]));
  setBrainAgent(brainAgentName);
  setAnalysisAgent((config.inbox && config.inbox.analysis_agent) || '');
  loadAnalysisKindSupport();
  if (typeof showAgentCreatedNote === 'function') showAgentCreatedNote('');
  if (typeof filterAgentRows === 'function') filterAgentRows();
  restoreAgentSelection();

  setVal('f-mcp.host', config.mcp && config.mcp.host);
  setVal('f-mcp.port', config.mcp && config.mcp.port);
  setVal('f-mcp.token', config.mcp && config.mcp.token);
  const heartbeat = config.heartbeat || {};
  el('f-heartbeat.enabled').checked = !!heartbeat.enabled;
  setVal('f-heartbeat.interval_minutes', heartbeat.interval_minutes);
  setVal('f-heartbeat.active_hours', heartbeat.active_hours || '');
  for (const name of ['due', 'inbox', 'stuck', 'briefing']) el('f-heartbeat.check_' + name).checked = !!heartbeat['check_' + name];
  if (typeof renderHeartbeatSummary === 'function') renderHeartbeatSummary();
  el('f-features.todo_sync').checked = !!config.features?.todo_sync;
  el('f-features.advice_auto_ask').checked = !!config.features?.advice_auto_ask;
  el('f-features.habit_learning').checked = !!config.features?.habit_learning;
  el('f-features.coworker_bot').checked = !!config.features?.coworker_bot;
  const miniapp = config.miniapp || {};
  el('f-miniapp.enabled').checked = !!miniapp.enabled;
  setVal('f-miniapp.port', miniapp.port ?? 8767);
  setVal('f-miniapp.public_url', miniapp.public_url || '');
  const gateway = config.mcp_gateway || {};
  el('f-mcp_gateway.enabled').checked = !!gateway.enabled;
  setVal('f-mcp_gateway.port', gateway.port ?? 8768);
  setVal('f-mcp_gateway.allowed_hosts', (gateway.allowed_hosts || []).join('\n'));
  renderMiniAppSection();
  setVal('f-scheduler.poll_interval_seconds', config.scheduler && config.scheduler.poll_interval_seconds);
  setVal('f-scheduler.max_lateness_minutes', config.scheduler && config.scheduler.max_lateness_minutes);

  const inbox = config.inbox || {};
  window.__inboxUserClientConfigured = !!inbox.user_client_configured;
  setVal('f-inbox.digest_times', (inbox.digest_times || []).join(', '));
  setVal('f-inbox.owner_aliases', (inbox.owner_aliases || []).join(', '));
  setVal('f-inbox.raw_retention_days', inbox.raw_retention_days);
  setVal('f-inbox.summary_retention_days', inbox.summary_retention_days);
  setVal('f-inbox.processed_retention_days', inbox.processed_retention_days);
  if (el('f-inbox.advice_enabled')) el('f-inbox.advice_enabled').checked = !!inbox.advice_enabled;
  el('f-inbox.show_tab').checked = inbox.show_tab !== false;
  fillWhitelist('dm', inbox.dm_whitelist || []);
  fillWhitelist('group', inbox.group_whitelist || []);
  setVal('f-uc.api_id', inbox.user_client_api_id);
  setVal('f-uc.api_hash', inbox.user_client_api_hash || '');
  refreshUserClientStatus();
  refreshInboxWatch();
}

function sectionFor(field) {
  if (!field || field === 'general') return null;
  if (field.startsWith('mcp.')) return 'system';
  if (field.startsWith('scheduler.')) return 'scheduler';
  if (field.startsWith('chat.')) return 'chat';
  if (field.startsWith('inbox.') || field.startsWith('user-client')) return 'inbox';
  if (field.startsWith('brain.')) return 'brain';
  if (field.startsWith('heartbeat.')) return 'heartbeat';
  if (field.startsWith('features.')) return 'features';
  if (field.startsWith('miniapp.')) return 'miniapp';
  if (field.startsWith('mcp_gateway.')) return 'external-ai';
  if (field.startsWith('agents')) return 'agents';
  if (field.startsWith('providers')) return 'models';
  return null;
}

function markFieldError(input, errorId, message) {
  if (typeof openSettingsRow === 'function') openSettingsRow(input);
  const folded = input.closest('details');
  if (folded) folded.open = true;
  if (typeof revealAgentField === 'function') revealAgentField(input);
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
  if (firstSection === 'heartbeat') {
    showTool('schedule', 'heartbeat');
    el('automation-heartbeat').querySelector('.invalid')?.focus();
  } else if (firstSection) {
    showSection(firstSection);
    form.querySelector('.invalid')?.focus();
  }
  if (general.length) showBanner('error', general.join('\n'));
}

function clearFieldErrors() {
  const scopes = [form, el('automation-heartbeat')];
  for (const node of scopes.flatMap(scope => [...scope.querySelectorAll('.validation-error')])) node.remove();
  for (const input of scopes.flatMap(scope => [...scope.querySelectorAll('.invalid')])) {
    input.classList.remove('invalid');
    input.removeAttribute('aria-invalid');
    input.removeAttribute('aria-describedby');
  }
}

