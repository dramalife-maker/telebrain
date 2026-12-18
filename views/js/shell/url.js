// 情境頁的 section：memories | sessions | global | project-<id> | chat-<chat_id>；
// 'project-first' 是舊 `project` 的暫時值，資料載入後由 showDataSection 換成第一個專案。
function resolveDataSection(section) {
  const aliases = { memory: 'memories', session: 'sessions', project: 'project-first' };
  if (Object.hasOwn(aliases, section)) return aliases[section];
  return /^(memories|sessions|global|project-first|project-\d+|chat--?\d+)$/.test(section) ? section : 'memories';
}

function resolveView(name, section) {
  const legacy = {
    status: ['overview', null], logs: ['settings', 'logs'],
    memory: ['data', 'memories'], project: ['data', 'project-first'],
    session: ['data', 'sessions'], template: ['schedule', null],
  };
  if (Object.hasOwn(legacy, name)) [name, section] = legacy[name];
  if (!['overview', 'calendar', 'inbox', 'schedule', 'data', 'usage', 'studios', 'settings'].includes(name)) {
    name = location.pathname.endsWith('/settings') ? 'settings' : 'overview';
  }
  if (name === 'inbox') {
    const sec = (section && /^(candidate-\d+|advice-\d+)$/.test(String(section))) ? String(section) : null;
    return { tool: name, section: sec };
  }
  if (name === 'data') return { tool: name, section: resolveDataSection(section) };
  if (name === 'usage') return { tool: name, section: ['today', '7d', '30d'].includes(section) ? section : '7d' };
  if (name === 'studios') {
    const match = /^W-(\d+)$/i.exec(String(section || ''));
    return { tool: name, section: match ? 'W-' + Number(match[1]) : null };
  }
  if (name === 'schedule') {
    const sec = (section && /^(\d+|followups|sync|heartbeat)$/.test(String(section))) ? String(section) : null;
    return { tool: name, section: sec };
  }
  if (name === 'settings' && section === 'whitelist') section = 'inbox';
  const sections = name === 'settings' ? ['chat', 'inbox', 'miniapp', 'brain', 'external-ai', 'agents', 'models', 'ai-overview', 'system', 'scheduler', 'todo-types', 'logs', 'features', 'updates'] : [];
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
  let section = activeTool === 'data' ? dataSection
    : activeTool === 'usage' ? usageRange
    : activeTool === 'studios' ? (selectedStudioId != null ? 'W-' + selectedStudioId : null)
    : activeTool === 'settings' ? settingsSection
    : (activeTool === 'schedule' && automationSection !== 'schedule' ? automationSection
    : (activeTool === 'schedule' && selectedScheduleId != null ? String(selectedScheduleId)
    : (activeTool === 'inbox' && selectedInboxSection ? selectedInboxSection : null)));

  if (typeof isDrilldownViewport === 'function' && isDrilldownViewport()) {
    const container = typeof getDrilldownContainer === 'function' ? getDrilldownContainer(activeTool) : null;
    if (container && container.getAttribute('data-drill') !== 'detail') {
      section = null;
    }
  }

  if (section) url.searchParams.set('section', section);
  else url.searchParams.delete('section');
  history.replaceState(history.state, '', url.pathname + url.search + url.hash);
}
