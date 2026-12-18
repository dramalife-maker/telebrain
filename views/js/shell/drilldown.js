// 640px 以下清單／詳情單欄點進去與返回控制

const DRILLDOWN_QUERY = window.matchMedia('(max-width: 640px)');
const drillState = new Map();

function isDrilldownViewport() {
  return DRILLDOWN_QUERY.matches;
}

function getDrilldownContainer(tool) {
  if (tool === 'usage' || tool === 'studios') return null;
  if (tool === 'settings') {
    return document.querySelector('#view-settings .main.list-detail');
  }
  return document.getElementById('view-' + tool);
}

function resolveActiveTool(tool) {
  if (tool) return tool;
  if (typeof activeTool !== 'undefined' && activeTool) return activeTool;
  const p = new URLSearchParams(location.search);
  const v = p.get('view');
  return ['settings', 'schedule', 'data', 'inbox'].includes(v) ? v : 'settings';
}

function getListElement(container) {
  if (!container) return null;
  return container.querySelector('.list-detail-list');
}

function restoreListState(tool) {
  const container = getDrilldownContainer(tool);
  if (!container) return;
  const list = getListElement(container);
  const state = drillState.get(tool);

  if (state) {
    if (container && typeof state.containerTop === 'number') container.scrollTop = state.containerTop;
    if (list && typeof state.listTop === 'number') list.scrollTop = state.listTop;
    if (typeof state.windowTop === 'number') window.scrollTo(0, state.windowTop);
    if (state.trigger && typeof state.trigger.focus === 'function' && state.trigger.isConnected) {
      state.trigger.focus();
    } else {
      focusActiveListItem(tool, container);
    }
  } else {
    focusActiveListItem(tool, container);
  }
}

function focusActiveListItem(tool, container) {
  if (!container) return;
  let target = null;
  if (tool === 'schedule') {
    target = container.querySelector('.schedule-item[aria-current="true"]') || container.querySelector('.schedule-item');
  } else if (tool === 'inbox') {
    target = container.querySelector('.inbox-item[aria-current="true"]') || container.querySelector('.inbox-item');
  } else if (tool === 'data') {
    target = container.querySelector('.context-item[aria-current="true"]') || container.querySelector('.context-item');
  } else if (tool === 'settings') {
    target = container.querySelector('nav.side [data-section].active') || container.querySelector('nav.side [data-section]');
  }
  if (target && typeof target.focus === 'function') target.focus();
}

function drilldownOpen(tool, triggerEl) {
  if (!isDrilldownViewport()) return;
  tool = resolveActiveTool(tool);
  const container = getDrilldownContainer(tool);
  if (!container) return;

  const list = getListElement(container);
  const trigger = triggerEl || document.activeElement;
  drillState.set(tool, {
    containerTop: container.scrollTop,
    listTop: list ? list.scrollTop : 0,
    windowTop: window.scrollY || document.documentElement.scrollTop || 0,
    trigger
  });

  container.setAttribute('data-drill', 'detail');
  if (typeof writeView === 'function') writeView();
  history.pushState({ drill: tool }, '', location.href);

  const backBtn = container.querySelector('.drill-back');
  if (backBtn && typeof backBtn.focus === 'function') backBtn.focus();
}

function drilldownBack(tool) {
  tool = resolveActiveTool(tool);
  const container = getDrilldownContainer(tool);
  if (!container) return;

  if (history.state && history.state.drill === tool) {
    history.back();
    return;
  }

  container.removeAttribute('data-drill');
  restoreListState(tool);
  if (typeof writeView === 'function') writeView();
}

function syncDrilldownFromUrl(tool) {
  if (!isDrilldownViewport()) return;
  tool = resolveActiveTool(tool);
  const container = getDrilldownContainer(tool);
  if (!container) return;

  const params = new URLSearchParams(location.search);
  const hasSection = params.has('section') && params.get('section') !== '';
  if (hasSection) {
    container.setAttribute('data-drill', 'detail');
  } else {
    container.removeAttribute('data-drill');
  }
}

function syncDrilldownOnToolSwitch(name, section) {
  const container = getDrilldownContainer(name);
  if (!container) return;
  if (!isDrilldownViewport()) {
    container.removeAttribute('data-drill');
    return;
  }
  const params = new URLSearchParams(location.search);
  const hasSectionInUrl = params.has('section') && params.get('section') !== '';
  if (hasSectionInUrl) {
    container.setAttribute('data-drill', 'detail');
  } else {
    container.removeAttribute('data-drill');
  }
}

window.addEventListener('popstate', event => {
  if (!isDrilldownViewport()) return;
  const state = event.state;
  const tools = ['settings', 'schedule', 'data', 'inbox'];
  for (const tool of tools) {
    const container = getDrilldownContainer(tool);
    if (!container) continue;
    const isDetail = container.getAttribute('data-drill') === 'detail';

    if (!state || state.drill !== tool) {
      if (isDetail) {
        container.removeAttribute('data-drill');
        restoreListState(tool);
        if (typeof writeView === 'function') writeView();
      }
    } else if (state.drill === tool) {
      if (!isDetail) {
        container.setAttribute('data-drill', 'detail');
        const backBtn = container.querySelector('.drill-back');
        if (backBtn && typeof backBtn.focus === 'function') backBtn.focus();
      }
    }
  }
});

DRILLDOWN_QUERY.addEventListener('change', e => {
  const tools = ['settings', 'schedule', 'data', 'inbox'];
  if (!e.matches) {
    for (const tool of tools) {
      const container = getDrilldownContainer(tool);
      if (container) container.removeAttribute('data-drill');
    }
  } else {
    syncDrilldownFromUrl();
  }
});

document.addEventListener('click', e => {
  const btn = e.target.closest('.drill-back');
  if (!btn) return;
  e.preventDefault();
  const container = btn.closest('.list-detail');
  if (!container) return;
  let tool = null;
  if (container.id === 'view-schedule') tool = 'schedule';
  else if (container.id === 'view-data') tool = 'data';
  else if (container.id === 'view-inbox') tool = 'inbox';
  else if (container.closest('#view-settings') || container.classList.contains('main')) tool = 'settings';
  if (tool) drilldownBack(tool);
});

window.isDrilldownViewport = isDrilldownViewport;
window.drilldownOpen = drilldownOpen;
window.drilldownBack = drilldownBack;
window.getDrilldownContainer = getDrilldownContainer;
window.syncDrilldownFromUrl = syncDrilldownFromUrl;
window.syncDrilldownOnToolSwitch = syncDrilldownOnToolSwitch;
