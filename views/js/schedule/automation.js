// 自動化工具：左側子選單（排程／追蹤事項／外部同步／心跳）、各項狀態摘要與唯讀的追蹤事項清單。
// 排程清單與詳情在 list.js／detail.js，外部同步在 settings/todo-sync.js；心跳欄位（f-heartbeat.*）屬於設定表單，儲存與套用在 settings/actions.js。

let automationSection = 'schedule';
let followupFilter = 'active';
let followupRows = [];
let followupActiveCount = null;
let followupRequest = 0;

const AUTOMATION_SECTIONS = ['schedule', 'followups', 'sync', 'heartbeat'];
const FOLLOWUP_FILTERS = [['active', '進行中'], ['done', '已完成'], ['abandoned', '已放棄']];
const FOLLOWUP_STATUS_TEXT = { active: '進行中', done: '已完成', abandoned: '已放棄' };

// 設定 features.todo_sync；null＝尚未讀到。外部同步的子選單項目與面板、待辦編輯器的連接器參數區只在 true 時顯示。
let todoSyncFeature = null;

// 套用開關的值；關閉時正停在外部同步面板就改到排程。
function applyTodoSyncFeature(enabled) {
  const changed = todoSyncFeature !== enabled;
  todoSyncFeature = enabled;
  document.querySelector('#automation-side [data-automation="sync"]').hidden = !enabled;
  el('automation-hint-sync').hidden = !enabled;
  if (!changed) return;
  if (!enabled) {
    const params = el('todo-editor-params');
    if (params) {
      params.hidden = true;
      params.replaceChildren();
    }
  }
  if (automationSection !== 'sync') return;
  showAutomationSection('sync');
  if (!enabled && activeTool === 'schedule') writeView();
  if (enabled && typeof refreshTodoSync === 'function') refreshTodoSync();
}

// 重讀儲存即套用到畫面的設定；讀不到時維持原值。
async function refreshTodoSyncFeature() {
  try {
    const res = await fetch('/settings/api/config');
    const body = await res.json();
    if (res.ok && body.ok !== false && body.config) {
      applyTodoSyncFeature(!!body.config.features?.todo_sync);
      applyInboxTabVisibility(body.config.inbox?.show_tab);
      applyAssistantName(body.config.brain?.display_name);
    }
  } catch (_) {}
}

// URL 的 section：followups | sync | 排程編號；其餘都是排程。
function automationSectionOf(section) {
  return section === 'followups' || section === 'sync' || section === 'heartbeat' ? section : 'schedule';
}

function showAutomationSection(name) {
  automationSection = AUTOMATION_SECTIONS.includes(name) ? name : 'schedule';
  if (automationSection === 'sync' && todoSyncFeature === false) automationSection = 'schedule';
  for (const button of document.querySelectorAll('#automation-side [data-automation]')) {
    const selected = button.dataset.automation === automationSection;
    button.classList.toggle('active', selected);
    if (selected) button.setAttribute('aria-current', 'page');
    else button.removeAttribute('aria-current');
  }
  el('schedule-nav').hidden = automationSection !== 'schedule';
  el('schedule-detail').hidden = automationSection !== 'schedule';
  el('automation-followups').hidden = automationSection !== 'followups';
  el('automation-sync').hidden = automationSection !== 'sync' || todoSyncFeature !== true;
  el('automation-heartbeat').hidden = automationSection !== 'heartbeat';
  if (automationSection === 'heartbeat') refreshHeartbeatPanel();
  const create = el('schedule-create-container');
  if (create) create.hidden = activeTool !== 'schedule' || automationSection !== 'schedule';
}

function chooseAutomationSection(name) {
  if (name === automationSection) return;
  guardScheduleUnsaved(() => {
    showAutomationSection(name);
    if (name === 'followups') refreshFollowups();
    if (name === 'sync' && typeof refreshTodoSync === 'function') refreshTodoSync();
    if (activeTool === 'schedule') writeView();
  });
}

for (const button of document.querySelectorAll('#automation-side [data-automation]')) {
  button.addEventListener('click', () => {
    const name = button.dataset.automation;
    if (name === automationSection) {
      if (name !== 'schedule' && typeof drilldownOpen === 'function') drilldownOpen('schedule', button);
      return;
    }
    chooseAutomationSection(name);
    if (name !== 'schedule' && typeof drilldownOpen === 'function') drilldownOpen('schedule', button);
  });
}

function setAutomationSummary(name, text, warn) {
  const node = el('automation-summary-' + name);
  if (!node) return;
  node.textContent = text;
  node.classList.toggle('automation-summary-warn', !!warn);
}

function todoSyncErrorCount() {
  const connectors = todoSyncStatus.connectors || [];
  return connectors.filter(item => item.last_error || Number(item.failures) > 0).length;
}

function renderAutomationSummary() {
  setAutomationSummary('schedule', String(schedulesList.length));
  setAutomationSummary('followups', followupActiveCount == null ? '' : followupActiveCount + ' 進行中');
  const errors = todoSyncErrorCount();
  if (!todoSyncConnectors.length) setAutomationSummary('sync', '未設定');
  else if (errors) setAutomationSummary('sync', errors + ' 個錯誤', true);
  else setAutomationSummary('sync', '運作正常');
  renderHeartbeatSummary();
}

// 心跳摘要讀表單目前的值（含尚未套用的修改）。
function renderHeartbeatSummary() {
  const enabled = el('f-heartbeat.enabled').checked;
  const minutes = val('f-heartbeat.interval_minutes');
  setAutomationSummary('heartbeat', enabled ? '每 ' + (minutes || '?') + ' 分鐘' : '已關閉');
  renderHeartbeatUpgrade();
}

const HEARTBEAT_UPGRADE_DISMISSED_KEY = 'telebrain.heartbeatUpgradeDismissed';
const HEARTBEAT_CHECK_IDS = ['due', 'inbox', 'stuck', 'preview'].map(name => 'f-heartbeat.check_' + name);
const HEARTBEAT_DEFAULT_ON_IDS = ['f-heartbeat.enabled', 'f-heartbeat.check_due', 'f-heartbeat.check_inbox'];
const HEARTBEAT_DAILY_CAP_FALLBACK = 20;
let heartbeatChecklistSaved = null;
let heartbeatRequest = 0;

function heartbeatUpgradeDismissed() {
  try { return localStorage.getItem(HEARTBEAT_UPGRADE_DISMISSED_KEY) === '1'; } catch (_) { return false; }
}

// 心跳關閉、或四個檢查全關時，顯示可關閉的升級提示；「先不要」記在瀏覽器。
function renderHeartbeatUpgrade() {
  const off = !el('f-heartbeat.enabled').checked || !HEARTBEAT_CHECK_IDS.some(id => el(id).checked);
  el('heartbeat-upgrade').hidden = !off || heartbeatUpgradeDismissed();
}

// 「打開」只勾選表單上的心跳與前兩項檢查，由使用者儲存。
el('heartbeat-upgrade-on').addEventListener('click', () => {
  for (const id of HEARTBEAT_DEFAULT_ON_IDS) {
    const input = el(id);
    input.checked = true;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  }
  renderHeartbeatSummary();
});

el('heartbeat-upgrade-later').addEventListener('click', () => {
  try { localStorage.setItem(HEARTBEAT_UPGRADE_DISMISSED_KEY, '1'); } catch (_) {}
  renderHeartbeatUpgrade();
});

for (const id of ['f-heartbeat.enabled', 'f-heartbeat.interval_minutes', ...HEARTBEAT_CHECK_IDS]) {
  el(id).addEventListener('input', renderHeartbeatSummary);
  el(id).addEventListener('change', renderHeartbeatSummary);
}

function renderHeartbeatToday(delivered, cap) {
  setText('heartbeat-today', '今天已發 ' + delivered + '/' + cap + ' 則');
  el('heartbeat-today-bar').style.width = Math.min(100, cap > 0 ? (delivered / cap) * 100 : 0) + '%';
}

async function refreshHeartbeatToday() {
  try {
    const res = await fetch('/api/heartbeat/today');
    const body = await res.json();
    if (res.ok && body.ok) renderHeartbeatToday(Number(body.delivered) || 0, Number(body.cap) || HEARTBEAT_DAILY_CAP_FALLBACK);
  } catch (_) {}
}

// 摘要列顯示已儲存內容的非空白行數；抽屜裡的文字框只在沒有未儲存的修改時被新讀到的內容取代。
function renderHeartbeatCount() {
  const count = (heartbeatChecklistSaved || '').split('\n').filter(line => line.trim()).length;
  setText('heartbeat-checklist-count', count ? count + ' 條' : '尚未設定');
}

async function requestHeartbeatChecklist(options) {
  const res = await fetch('/api/heartbeat/checklist', options);
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) throw new Error(body.error || (options ? '儲存失敗' : '讀取失敗'));
  return body;
}

function takeHeartbeatChecklist(content) {
  const box = el('heartbeat-checklist');
  if (heartbeatChecklistSaved === null || box.value === heartbeatChecklistSaved) box.value = content;
  heartbeatChecklistSaved = content;
  renderHeartbeatCount();
}

async function refreshHeartbeatChecklist(request) {
  try {
    const body = await requestHeartbeatChecklist();
    if (request === heartbeatRequest) takeHeartbeatChecklist(body.content || '');
  } catch (_) {}
}

// heartbeatDrawer 在抽屜開著時是 { loaded, busy }；loaded 之前不能編輯與儲存。
let heartbeatDrawer = null;

function heartbeatDirty() {
  return !!heartbeatDrawer?.loaded && el('heartbeat-checklist').value !== heartbeatChecklistSaved;
}

function renderHeartbeatDrawer() {
  const dirty = heartbeatDirty();
  el('heartbeat-drawer-dirty').hidden = !dirty;
  el('heartbeat-checklist').disabled = !heartbeatDrawer?.loaded;
  el('heartbeat-checklist-save').disabled = !dirty || heartbeatDrawer.busy;
}

function showHeartbeatDrawerError(message) {
  el('heartbeat-drawer-error').hidden = !message;
  setText('heartbeat-drawer-error', message || '');
}

async function openHeartbeatDrawer() {
  const drawer = { loaded: false, busy: false };
  heartbeatDrawer = drawer;
  setText('heartbeat-checklist-state', '');
  showHeartbeatDrawerError('');
  el('heartbeat-checklist').value = heartbeatChecklistSaved ?? '';
  el('heartbeat-drawer-overlay').hidden = false;
  document.querySelector('.shell').inert = true;
  renderHeartbeatDrawer();
  el('heartbeat-drawer-close').focus();
  try {
    const body = await requestHeartbeatChecklist();
    if (heartbeatDrawer !== drawer) return;
    takeHeartbeatChecklist(body.content || '');
  } catch (err) {
    if (heartbeatDrawer === drawer) showHeartbeatDrawerError(err.message);
    return;
  }
  drawer.loaded = true;
  renderHeartbeatDrawer();
  el('heartbeat-checklist').focus();
}

function closeHeartbeatDrawer() {
  if (!heartbeatDrawer) return;
  heartbeatDrawer = null;
  el('heartbeat-checklist').value = heartbeatChecklistSaved ?? '';
  el('heartbeat-drawer-overlay').hidden = true;
  document.querySelector('.shell').inert = false;
  // 確認框關閉時也會移動焦點，這裡必須排在它後面
  setTimeout(() => el('heartbeat-checklist-edit').focus(), 0);
}

function requestCloseHeartbeatDrawer() {
  if (!heartbeatDrawer || heartbeatDrawer.busy) return;
  if (!heartbeatDirty()) {
    closeHeartbeatDrawer();
    return;
  }
  openConfirmDialog({
    title: '放棄未儲存的修改？',
    body: '關閉後這次的修改不會保留。',
    confirmLabel: '放棄',
    cancelLabel: '繼續編輯',
    danger: true,
    onConfirm: closeHeartbeatDrawer,
  });
}

async function saveHeartbeatChecklist() {
  const drawer = heartbeatDrawer;
  if (!heartbeatDirty() || drawer.busy) return;
  const content = el('heartbeat-checklist').value;
  drawer.busy = true;
  showHeartbeatDrawerError('');
  renderHeartbeatDrawer();
  try {
    await requestHeartbeatChecklist({ method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ content }) });
  } catch (err) {
    drawer.busy = false;
    showHeartbeatDrawerError(err.message);
    renderHeartbeatDrawer();
    return;
  }
  drawer.busy = false;
  heartbeatChecklistSaved = content;
  renderHeartbeatCount();
  closeHeartbeatDrawer();
  setText('heartbeat-checklist-state', '已儲存');
}

el('heartbeat-checklist-edit').onclick = openHeartbeatDrawer;
el('heartbeat-drawer-close').onclick = requestCloseHeartbeatDrawer;
el('heartbeat-drawer-shade').onclick = requestCloseHeartbeatDrawer;
el('heartbeat-checklist-save').onclick = saveHeartbeatChecklist;
el('heartbeat-checklist').addEventListener('input', renderHeartbeatDrawer);
el('heartbeat-drawer-overlay').addEventListener('keydown', event => {
  if (event.key !== 'Escape' || event.isComposing) return;
  event.preventDefault();
  event.stopPropagation();
  requestCloseHeartbeatDrawer();
});
// 確認框關閉時解除 .shell 的 inert；抽屜開著時必須維持。
new MutationObserver(() => {
  if (heartbeatDrawer && el('settings-apply-overlay').hidden) document.querySelector('.shell').inert = true;
}).observe(el('settings-apply-overlay'), { attributes: true, attributeFilter: ['hidden'] });
window.addEventListener('beforeunload', event => {
  if (heartbeatDirty()) { event.preventDefault(); event.returnValue = ''; }
});
function refreshHeartbeatPanel() {
  const request = ++heartbeatRequest;
  refreshHeartbeatToday();
  refreshHeartbeatChecklist(request);
}

function followupFilterTabs() {
  const container = el('followup-filters');
  container.replaceChildren();
  for (const [status, label] of FOLLOWUP_FILTERS) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'schedule-filter-tab';
    button.dataset.status = status;
    button.setAttribute('role', 'tab');
    const selected = followupFilter === status;
    button.setAttribute('aria-selected', selected ? 'true' : 'false');
    button.textContent = selected ? label + ' ' + followupRows.length : label;
    button.addEventListener('click', () => {
      if (followupFilter === status) return;
      followupFilter = status;
      followupRows = [];
      followupFilterTabs();
      renderFollowups();
      refreshFollowups();
    });
    container.appendChild(button);
  }
}

function followupMeta(row) {
  return row.agent_type || '—';
}

function followupProgress(row) {
  const parts = [];
  if (row.status === 'active') parts.push('下次確認：' + row.next_run);
  parts.push('已確認 ' + row.attempt_count + ' 次');
  return parts.join(' · ');
}

function renderFollowups() {
  const container = el('followup-items');
  container.replaceChildren();
  if (!followupRows.length) {
    const empty = document.createElement('p');
    empty.className = 'schedule-empty-msg';
    empty.textContent = '沒有「' + FOLLOWUP_STATUS_TEXT[followupFilter] + '」的追蹤事項。';
    container.appendChild(empty);
    return;
  }
  for (const row of followupRows) {
    const item = document.createElement('div');
    item.className = 'followup-item';
    item.dataset.id = String(row.id);
    const head = document.createElement('div');
    head.className = 'followup-item-head';
    const title = document.createElement('b');
    title.className = 'followup-item-title';
    title.textContent = row.title;
    const badge = document.createElement('span');
    badge.className = 'schedule-status-badge followup-status-' + row.status;
    badge.textContent = FOLLOWUP_STATUS_TEXT[row.status] || row.status;
    head.append(title, badge);
    const meta = document.createElement('small');
    meta.className = 'followup-item-meta';
    meta.textContent = followupMeta(row);
    const progress = document.createElement('small');
    progress.className = 'followup-item-progress';
    progress.textContent = followupProgress(row);
    item.append(head, meta, progress);
    if (row.result_summary) {
      const result = document.createElement('p');
      result.className = 'followup-item-result';
      result.textContent = row.result_summary;
      item.appendChild(result);
    }
    container.appendChild(item);
  }
}

// 讀目前篩選的追蹤事項；只有「進行中」的筆數會進子選單摘要。
async function refreshFollowups() {
  const request = ++followupRequest;
  const status = followupFilter;
  const error = el('followup-error');
  try {
    const res = await fetch('/api/followups?status=' + status);
    let body = {};
    try { body = await res.json(); } catch (_) {}
    if (request !== followupRequest) return;
    if (res.status === 503) throw new Error(body.error || '服務未就緒，無法讀取追蹤事項');
    if (!res.ok || !body.ok) throw new Error(body.error || '無法載入追蹤事項');
    error.hidden = true;
    followupRows = body.followups || [];
    if (status === 'active') followupActiveCount = followupRows.length;
    followupFilterTabs();
    renderFollowups();
    renderAutomationSummary();
  } catch (err) {
    if (request !== followupRequest) return;
    error.hidden = false;
    error.textContent = err.message || '無法載入追蹤事項';
  }
}

async function loadActiveFollowupCount() {
  try {
    const res = await fetch('/api/followups?status=active');
    const body = await res.json();
    if (body && body.ok) {
      followupActiveCount = (body.followups || []).length;
      renderAutomationSummary();
    }
  } catch (_) {}
}

// 進入自動化時讀齊三項摘要所需的資料；追蹤事項區塊打開時另外重畫清單。
function refreshAutomationSummary() {
  renderAutomationSummary();
  if (typeof refreshTodoSync === 'function') refreshTodoSync();
  if (automationSection === 'followups') refreshFollowups();
  if (automationSection !== 'followups' || followupFilter !== 'active') loadActiveFollowupCount();
}
