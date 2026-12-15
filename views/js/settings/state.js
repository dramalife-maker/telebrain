

function configSnapshot(config) {
  const copy = JSON.parse(JSON.stringify(config));
  if (copy.inbox) delete copy.inbox.user_client_configured;
  return JSON.stringify(copy);
}
const settingsPendingGroups = new Set();
// 儲存即生效的設定路徑：不算進套用時要重啟的變更。必須與 application/settings/command 不標待套用的設定一致。
const SETTINGS_LIVE_PATHS = new Set(['inbox.show_tab', 'inbox.analysis_agent']);
// 變更裡要套用（重啟）才生效的路徑。
function settingsRestartPaths(changes) {
  return changes.filter(path => !SETTINGS_LIVE_PATHS.has(path));
}
function settingsDirty() {
  return savedBaseline !== null && configSnapshot(collect()) !== savedBaseline;
}
function settingsChanges() {
  if (savedBaseline === null) return [];
  const before = JSON.parse(savedBaseline);
  const after = JSON.parse(configSnapshot(collect()));
  const changes = [];
  function compare(left, right, path) {
    if (JSON.stringify(left) === JSON.stringify(right)) return;
    if (path === 'agents' || path === 'chat.allowed' || Array.isArray(left) || Array.isArray(right)
        || left === null || right === null || typeof left !== 'object' || typeof right !== 'object') {
      changes.push(path);
      return;
    }
    for (const key of new Set([...Object.keys(left), ...Object.keys(right)])) {
      compare(left[key], right[key], path ? path + '.' + key : key);
    }
  }
  compare(before, after, '');
  return changes;
}
function updateSettingsState() {
  // agent 的新增、改名與停用要反映在大腦下拉
  if (typeof setBrainAgent === 'function' && el('f-brain.agent').options.length) setBrainAgent(val('f-brain.agent'));
  if (typeof setAnalysisAgent === 'function' && el('f-inbox.analysis_agent').options.length) setAnalysisAgent(val('f-inbox.analysis_agent'));
  const changes = settingsChanges();
  const dirty = changes.length > 0;
  const state = el('settings-state');
  state.dataset.state = dirty ? 'dirty' : pendingApply ? 'pending' : 'saved';
  const message = settingsBusy || (savedBaseline === null ? '尚未載入設定' : dirty ? '有未儲存的變更' : pendingApply ? '已儲存 · 待套用' : '沒有未儲存的變更');
  if (state.textContent !== message) state.textContent = message;
  const statusAction = el('shell-settings');
  statusAction.hidden = !dirty && !pendingApply;
  setText('shell-settings', dirty ? '有未儲存變更' : pendingApply ? '已儲存待套用' : '');
  statusAction.dataset.state = state.dataset.state;
  // 只剩已儲存未套用的變更：沒有「儲存」，主按鈕是「套用」
  const onlyPending = !dirty && pendingApply;
  const restartChanges = settingsRestartPaths(changes);
  // 只有儲存即生效的變更、也沒有等著套用的：只剩「儲存」
  const onlyLive = dirty && restartChanges.length === 0 && !pendingApply;
  const applyLabel = settingsBusy === '套用中…' ? '套用中…' : onlyPending ? '套用' : '儲存並套用';
  for (const id of ['save', 'heartbeat-save']) {
    el(id).hidden = onlyLive;
    el(id).disabled = !!settingsBusy || savedBaseline === null;
    setButtonLabel(el(id), applyLabel);
  }
  for (const id of ['save-only', 'heartbeat-save-only']) {
    el(id).hidden = onlyPending;
    el(id).disabled = !!settingsBusy || savedBaseline === null;
    setButtonLabel(el(id), settingsBusy === '儲存中…' ? '儲存中…' : '儲存');
  }
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  const unapplied = !simpleMode && (changes.length > 0 || pendingApply);
  const pendingNames = [...settingsPendingGroups].map(name => settingsGroupNames[name]).join('、');
  const countText = restartChanges.length > 0
    ? `有 ${restartChanges.length} 項變更尚未套用，套用時會重啟 telebrain。`
    : onlyLive
      ? `有 ${changes.length} 項變更尚未儲存，儲存後立即生效。`
      : '已儲存的變更尚未套用' + (pendingNames ? '：' + pendingNames : '') + '，套用時會重啟 telebrain。';
  for (const bar of ['settings-save-bar', 'heartbeat-save-bar']) el(bar).hidden = !unapplied;
  for (const id of ['settings-change-count', 'heartbeat-change-count']) setText(id, countText);
  for (const name of Object.keys(settingsGroupNames)) {
    const badge = document.getElementById(name === 'heartbeat' ? 'automation-badge-heartbeat' : 'settings-badge-' + name);
    if (!badge) continue;
    const changed = restartChanges.some(path => settingsGroupForPath(path) === name);
    const pending = pendingApply && settingsPendingGroups.has(name);
    badge.hidden = simpleMode || (!changed && !pending);
    badge.classList.toggle('pending', !changed && pending);
    if (badge.textContent !== '未套用') badge.textContent = '未套用';
  }
  if (typeof refreshReadfirstRows === 'function') refreshReadfirstRows(changes);
  if (typeof refreshSetupSteps === 'function') refreshSetupSteps();
}
form.addEventListener('input', updateSettingsState);
form.addEventListener('change', updateSettingsState);
el('automation-heartbeat').addEventListener('input', updateSettingsState);
el('automation-heartbeat').addEventListener('change', updateSettingsState);
new MutationObserver(() => { if (savedBaseline !== null) updateSettingsState(); }).observe(form, { childList: true, subtree: true });
window.addEventListener('beforeunload', event => {
  if (settingsDirty()) { event.preventDefault(); event.returnValue = ''; }
});
if (settingsChannel) settingsChannel.onmessage = () => { el('settings-conflict').hidden = false; };
el('reload-settings').onclick = () => {
  if (settingsBusy || (settingsDirty() && !confirm('有未儲存的變更，確定重新載入？'))) return;
  load().catch(showLoadFailure);
};
for (const id of ['discard-settings', 'heartbeat-discard']) el(id).onclick = () => {
  if (settingsBusy || !savedConfig) return;
  fillForm(savedConfig);
  if (typeof closeSettingsEdits === 'function') closeSettingsEdits();
  clearFieldErrors();
  updateSettingsState();
  if (typeof focusSettingsAfterAction === 'function') focusSettingsAfterAction();
};


