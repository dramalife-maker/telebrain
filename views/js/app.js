updateSettingsState();

function todoSyncDrawerHasUnsaved() {
  const drawer = el('todo-sync-overlay');
  return !!(drawer && !drawer.hidden && typeof todoSyncDirty !== 'undefined' && todoSyncDirty);
}

function refreshVisibleTodos() {
  if (activeTool === 'overview' && typeof refreshOverviewPlanning === 'function') {
    refreshOverviewPlanning().catch(err => toolLoadFailure('overview', err));
  } else if (activeTool === 'calendar' && typeof refreshCalendarTool === 'function') {
    refreshCalendarTool().catch(err => toolLoadFailure('calendar', err));
  }
}

function refreshVisibleSchedules() {
  if (activeTool === 'schedule' && typeof refreshSchedules === 'function') {
    const preserve = typeof scheduleDetailHasUnsaved === 'function' && scheduleDetailHasUnsaved();
    withToolLoading('schedule', () => refreshSchedules({ keepSelection: true, preserveDetail: preserve }))
      .catch(err => toolLoadFailure('schedule', err));
  } else if (activeTool === 'overview' && typeof refreshOverviewPlanning === 'function') {
    refreshOverviewPlanning().catch(err => toolLoadFailure('overview', err));
  } else if (activeTool === 'calendar' && typeof refreshCalendarTool === 'function') {
    refreshCalendarTool().catch(err => toolLoadFailure('calendar', err));
  }
}

function refreshVisibleInbox() {
  refreshInboxBadge();
  if (activeTool === 'inbox' && typeof refreshInbox === 'function') {
    refreshInbox().catch(err => toolLoadFailure('inbox', err));
  }
}

function refreshVisibleContext() {
  if (activeTool !== 'data') return;
  if (typeof memoryDrawer !== 'undefined' && memoryDrawer) return;
  if (typeof showDataSection === 'function') {
    showDataSection(dataSection);
  }
}

onLiveEvent('status', () => { refreshStatus(); });
onLiveEvent('brain', () => { refreshBrain(); });
onLiveEvent('onboarding', () => { refreshChecklist(); });
onLiveEvent('inbox', () => { refreshVisibleInbox(); });
onLiveEvent('advice-thread', () => {
  if (typeof refreshAdviceThread === 'function') refreshAdviceThread();
});
onLiveEvent('logs', () => {
  if (activeTool === 'settings' && settingsSection === 'logs' && !simpleMode) {
    refreshLogs().catch(() => toolLoadFailure('logs'));
  }
});
onLiveEvent('todos', () => { refreshVisibleTodos(); });
onLiveEvent('schedules', () => { refreshVisibleSchedules(); });
onLiveEvent('studios', () => { refreshVisibleStudios(); });
onLiveEvent('memory', () => { refreshVisibleContext(); });
onLiveEvent('projects', () => { refreshVisibleContext(); });
onLiveEvent('sessions', () => { refreshVisibleContext(); });
onLiveEvent('todo-sync', () => {
  if (activeTool === 'schedule' && !todoSyncDrawerHasUnsaved()) {
    if (typeof refreshTodoSync === 'function') refreshTodoSync();
  }
});
// 首次設定精靈開著時自動化進不去，不讀開關。
onLiveEvent('settings', () => { if (!simpleMode) refreshTodoSyncFeature(); });
onLiveEvent('settings', () => {
  // 首次設定畫面、啟動步驟、收件匣步驟與進行中的儲存、套用不重讀設定
  if (activeTool !== 'settings' || simpleMode || settingsBusy || startingStepShown() || inboxSetupShown()) return;
  if (typeof settingsDirty === 'function' && settingsDirty()) return;
  if (typeof load === 'function') {
    load().catch(showLoadFailure);
  }
});

startLiveEvents();
refreshShell();
load().catch(showLoadFailure);
