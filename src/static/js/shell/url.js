function resolveView(name, section) {
  const legacy = {
    status: ['overview', null], logs: ['settings', 'logs'],
    memory: ['data', 'memory'], project: ['data', 'project'],
    session: ['data', 'session'], template: ['schedule', null],
  };
  if (Object.hasOwn(legacy, name)) [name, section] = legacy[name];
  if (!['overview', 'calendar', 'schedule', 'data', 'settings'].includes(name)) {
    name = location.pathname.endsWith('/settings') ? 'settings' : 'overview';
  }
  const sections = name === 'data' ? ['memory', 'project', 'session'] :
    name === 'settings' ? ['chat', 'inbox', 'whitelist', 'brain', 'agents', 'models', 'system', 'logs'] : [];
  if (!sections.includes(section)) section = sections[0] || null;
  return { tool: name, section };
}

function currentView() {
  const params = new URLSearchParams(location.search);
  return resolveView(params.get('view'), params.get('section'));
}

function writeView() {
  const url = new URL(location.href);
  url.searchParams.set('view', activeTool);
  const section = activeTool === 'data' ? dataSection : activeTool === 'settings' ? settingsSection : null;
  if (section) url.searchParams.set('section', section);
  else url.searchParams.delete('section');
  history.replaceState(null, '', url.pathname + url.search + url.hash);
}
