let scheduleDrawerId = null;
let scheduleDrawerKind = null;
let scheduleDrawerOriginalSnapshot = '';
let scheduleDrawerAgentsMap = {};
let scheduleDrawerReturnFocus = null;

function scheduleDrawerAgentProfile(agentName) {
  return (scheduleDrawerAgentsMap[agentName] || {}).profile || 'claude-code';
}

function scheduleDrawerSnapshot() {
  const isAgent = scheduleDrawerKind === 'agent';
  return JSON.stringify({
    title: el('schedule-drawer-title').value,
    sphere: el('schedule-drawer-sphere').value,
    chat_id: el('schedule-drawer-chat-id').value,
    thread_id: el('schedule-drawer-thread-id').value,
    prompt: el('schedule-drawer-prompt').value,
    agent_type: isAgent ? el('schedule-drawer-agent-type').value : null,
    agent_model: isAgent ? el('schedule-drawer-agent-model').value : null,
    project_id: isAgent ? el('schedule-drawer-project').value : null,
  });
}

function scheduleDrawerDirty() {
  return scheduleDrawerSnapshot() !== scheduleDrawerOriginalSnapshot;
}

function closeScheduleDrawer() {
  if (scheduleDrawerDirty() && !confirm('有未儲存的變更，確定放棄？')) return;
  hideScheduleDrawer();
}

function hideScheduleDrawer() {
  el('schedule-drawer').hidden = true;
  el('schedule-drawer-overlay').hidden = true;
  scheduleDrawerId = null;
  for (const panel of document.querySelectorAll('[data-tool-panel], nav.tools, .top-bar, #shell-status, #page-actions')) panel.inert = false;
  if (scheduleDrawerReturnFocus?.isConnected) scheduleDrawerReturnFocus.focus();
  scheduleDrawerReturnFocus = null;
}

function populateScheduleSelect(select, items, selectedValue, placeholder) {
  select.innerHTML = '';
  if (placeholder !== undefined) {
    const opt = document.createElement('option');
    opt.value = '';
    opt.textContent = placeholder;
    select.appendChild(opt);
  }
  for (const item of items) {
    const opt = document.createElement('option');
    opt.value = item.value;
    opt.textContent = item.label;
    select.appendChild(opt);
  }
  select.value = selectedValue == null ? '' : String(selectedValue);
}

async function openScheduleDrawer(id) {
  const trigger = document.activeElement;
  const res = await fetch('/api/schedules/' + encodeURIComponent(id));
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) {
    alert(body.error || '無法載入排程詳情');
    return;
  }
  const schedule = body.schedule;
  scheduleDrawerId = schedule.id;
  scheduleDrawerKind = schedule.kind;
  const isAgent = schedule.kind === 'agent';

  el('schedule-drawer-kind').textContent = schedule.kind || '';
  el('schedule-drawer-next-run').textContent = schedule.next_run || '';
  el('schedule-drawer-cron').textContent = schedule.cron || '';
  el('schedule-drawer-status').textContent = schedule.status || '';
  el('schedule-drawer-title').value = schedule.title || '';
  el('schedule-drawer-sphere').value = schedule.sphere || 'personal';
  el('schedule-drawer-chat-id').value = schedule.chat_id || '';
  el('schedule-drawer-thread-id').value = schedule.message_thread_id || '';
  el('schedule-drawer-prompt').value = schedule.prompt || '';
  el('schedule-drawer-agent-fields').hidden = !isAgent;

  if (isAgent) {
    const [configBody, projectsBody] = await Promise.all([
      fetch('/settings/api/config').then(r => r.json()).catch(() => ({})),
      fetch('/api/projects').then(r => r.json()).catch(() => ({})),
    ]);
    scheduleDrawerAgentsMap = (configBody.config && configBody.config.agents) || {};
    const agentNames = Object.keys(scheduleDrawerAgentsMap);
    populateScheduleSelect(
      el('schedule-drawer-agent-type'),
      agentNames.map(name => ({ value: name, label: name })),
      schedule.agent_type || '',
    );
    populateModelSelect(
      el('schedule-drawer-agent-model'),
      scheduleDrawerAgentProfile(schedule.agent_type || ''),
      schedule.agent_model || '',
    );
    const projects = (projectsBody.projects || []).map(p => ({ value: p.id, label: p.name }));
    populateScheduleSelect(
      el('schedule-drawer-project'),
      projects,
      schedule.project_id != null ? schedule.project_id : '',
      '（無）',
    );
  }

  el('schedule-drawer-error').hidden = true;
  el('schedule-drawer-error').textContent = '';
  scheduleDrawerOriginalSnapshot = scheduleDrawerSnapshot();
  el('schedule-drawer-overlay').hidden = false;
  el('schedule-drawer').hidden = false;
  scheduleDrawerReturnFocus = trigger;
  for (const panel of document.querySelectorAll('[data-tool-panel], nav.tools, .top-bar, #shell-status, #page-actions')) panel.inert = true;
  el('schedule-drawer-title').focus();
}

async function saveScheduleDrawer() {
  const err = el('schedule-drawer-error');
  err.hidden = true;
  err.textContent = '';

  const title = el('schedule-drawer-title').value.trim();
  const prompt = el('schedule-drawer-prompt').value;
  const chatId = el('schedule-drawer-chat-id').value.trim();
  if (!title) { err.hidden = false; err.textContent = '標題不可為空'; return; }
  if (!prompt.trim()) { err.hidden = false; err.textContent = 'prompt 不可為空'; return; }
  if (!chatId) { err.hidden = false; err.textContent = 'chat_id 不可為空'; return; }

  const payload = {
    title,
    prompt,
    sphere: el('schedule-drawer-sphere').value,
    chat_id: chatId,
    message_thread_id: el('schedule-drawer-thread-id').value.trim() || null,
  };
  if (scheduleDrawerKind === 'agent') {
    const agentType = el('schedule-drawer-agent-type').value;
    if (!agentType) { err.hidden = false; err.textContent = 'agent 不可為空'; return; }
    const projectValue = el('schedule-drawer-project').value;
    payload.agent = {
      agent_type: agentType,
      agent_model: el('schedule-drawer-agent-model').value.trim() || null,
      project_id: projectValue ? Number(projectValue) : null,
    };
  }

  const res = await fetch('/api/schedules/' + encodeURIComponent(scheduleDrawerId), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload),
  });
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) {
    err.hidden = false;
    err.textContent = body.error || '儲存失敗';
    return;
  }
  const savedId = String(scheduleDrawerId);
  hideScheduleDrawer();
  try { await refreshSchedules(); }
  catch (_) { toolLoadFailure('schedule'); }
  const replacement = [...el('schedule-list').querySelectorAll('[data-schedule-id]')]
    .find(button => button.dataset.scheduleId === savedId);
  (replacement || el('schedule-status-filter')).focus();
}

el('schedule-drawer-close').addEventListener('click', closeScheduleDrawer);
el('schedule-drawer-save').addEventListener('click', saveScheduleDrawer);
el('schedule-drawer-agent-type').addEventListener('change', () => {
  const profile = scheduleDrawerAgentProfile(el('schedule-drawer-agent-type').value);
  populateModelSelect(el('schedule-drawer-agent-model'), profile, '');
});
el('schedule-drawer-overlay').addEventListener('click', closeScheduleDrawer);
document.addEventListener('keydown', (e) => {
  if (el('schedule-drawer').hidden) return;
  if (e.key === 'Escape') { e.preventDefault(); closeScheduleDrawer(); }
  if (e.key === 'Tab') {
    const controls = [...el('schedule-drawer').querySelectorAll('button, input, select, textarea, a[href]')]
      .filter(control => !control.disabled && control.getClientRects().length);
    const first = controls[0], last = controls[controls.length - 1];
    if (e.shiftKey && document.activeElement === first) { e.preventDefault(); last.focus(); }
    if (!e.shiftKey && document.activeElement === last) { e.preventDefault(); first.focus(); }
  }
});

