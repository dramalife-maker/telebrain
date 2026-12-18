function labelControls(root) {
  for (const row of root.querySelectorAll('.row')) {
    const label = row.querySelector('label');
    const control = row.querySelector('input, select, textarea');
    if (!label || !label.textContent.trim() || !control || label.contains(control)) continue;
    if (!control.id) control.id = 'control-' + (++controlSequence);
    label.htmlFor = control.id;
  }
}
labelControls(document);
new MutationObserver(records => {
  for (const record of records) {
    for (const node of record.addedNodes) {
      if (node.nodeType === 1) labelControls(node.parentElement || node);
    }
  }
}).observe(document.body, { childList: true, subtree: true });

for (const button of document.querySelectorAll('[data-go]')) {
  button.addEventListener('click', (e) => {
    e.preventDefault();
    showTool(button.dataset.go);
  });
}

for (const btn of document.querySelectorAll('nav.tools [data-tool]')) {
  btn.addEventListener('click', () => showTool(btn.getAttribute('data-tool')));
}

el('shell-settings').addEventListener('click', () => showTool('settings', settingsSection));
el('brain-indicator').addEventListener('click', () => showTool('settings', 'brain'));
el('update-pill').addEventListener('click', actOnUpdatePill);

// 套用設定 inbox.show_tab：false 時藏頂端的收件匣頁籤（未處理數字在頁籤裡）；用網址仍可開收件匣。
function applyInboxTabVisibility(show) {
  document.querySelector('nav.tools [data-tool="inbox"]').hidden = show === false;
}

const WIZARD_LOCKED_HINT = '完成設定後可用';

// 精靈進行中（simpleMode）停用頂部分頁與大腦指示。
function lockShellNavigation(locked) {
  for (const button of [...document.querySelectorAll('nav.tools [data-tool]'), el('brain-indicator'), el('update-pill')]) {
    button.disabled = locked;
    button.title = locked ? WIZARD_LOCKED_HINT : '';
  }
}

// 精靈進行中不論要求哪個工具，都停在設定頁的精靈。
function showTool(name, section) {
  const resolved = simpleMode ? resolveView('settings', 'chat') : resolveView(name, section);
  name = resolved.tool;
  leaveCompletionView();
  leaveInboxSetup();
  activeTool = name;
  for (const panel of document.querySelectorAll('[data-tool-panel]')) {
    panel.hidden = panel.getAttribute('data-tool-panel') !== name;
  }
  for (const btn of document.querySelectorAll('nav.tools [data-tool]')) {
    const selected = btn.getAttribute('data-tool') === name;
    btn.classList.toggle('active', selected);
    if (selected) btn.setAttribute('aria-current', 'page');
    else btn.removeAttribute('aria-current');
    if (selected) btn.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }
  const isPlanning = name === 'overview' || name === 'calendar';
  if (el('quick-add-container')) el('quick-add-container').hidden = !isPlanning;
  if (el('schedule-create-container')) el('schedule-create-container').hidden = name !== 'schedule';
  if (typeof syncDrilldownOnToolSwitch === 'function') {
    syncDrilldownOnToolSwitch(name, resolved.section);
  }
  stopPolls();
  if (name === 'overview') {
    refreshChecklist();
    planningSelectedDate = null;
    refreshStatus().catch(() => {});
    withToolLoading('overview', () => refreshOverviewPlanning()).catch(err => toolLoadFailure('overview', err));
  } else if (name === 'calendar') {
    withToolLoading('calendar', () => refreshCalendarTool()).catch(err => toolLoadFailure('calendar', err));
  } else if (name === 'schedule') {
    activeScheduleFilter = '全部';
    showAutomationSection(automationSectionOf(resolved.section));
    if (resolved.section && automationSection === 'schedule') {
      selectedScheduleId = parseInt(resolved.section, 10);
    }
    refreshAutomationSummary();
    withToolLoading('schedule', () => refreshSchedules()).catch(err => toolLoadFailure('schedule', err));
  } else if (name === 'inbox') {
    selectedInboxSection = resolved.section || null;
    if (typeof refreshInbox === 'function') {
      withToolLoading('inbox', () => refreshInbox()).catch(err => toolLoadFailure('inbox', err));
    }
  } else if (name === 'data') {
    showDataSection(resolved.section);
  } else if (name === 'usage') {
    showUsageRange(resolved.section);
  } else if (name === 'studios') {
    showStudios(resolved.section);
  } else if (name === 'settings') {
    if (savedBaseline === null) {
      withToolLoading('settings', () => load()).catch(err => toolLoadFailure('settings', err));
    } else {
      showSection(simpleMode ? 'chat' : resolved.section);
    }
  }
  writeView();
}

function openScheduleDetail(id) {
  activeScheduleFilter = '全部';
  if (id != null) selectedScheduleId = Number(id);
  showTool('schedule', id != null ? String(id) : null);
}

// 桌面版的 WebView2 關掉了瀏覽器快捷鍵，上一頁由頁面處理；一般瀏覽器維持原生行為。
// preventDefault 讓同一次按鍵或側鍵只回一頁。
function desktopGoBack(event) {
  if (!(window.chrome && window.chrome.webview)) return;
  event.preventDefault();
  history.back();
}
document.addEventListener('keydown', (event) => {
  if (event.altKey && !event.ctrlKey && !event.shiftKey && !event.metaKey && event.key === 'ArrowLeft') desktopGoBack(event);
}, true);
document.addEventListener('mouseup', (event) => {
  if (event.button === 3) desktopGoBack(event);
}, true);
