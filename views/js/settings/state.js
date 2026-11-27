

function configSnapshot(config) {
  const copy = JSON.parse(JSON.stringify(config));
  if (copy.inbox) delete copy.inbox.user_client_configured;
  return JSON.stringify(copy);
}
const settingsPendingGroups = new Set();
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
  el('save').disabled = !!settingsBusy || savedBaseline === null;
  el('apply').disabled = !!settingsBusy || savedBaseline === null;
  el('save').textContent = settingsBusy === '儲存中…' ? '儲存中…' : '儲存';
  el('apply').textContent = settingsBusy === '套用中…' ? '套用中…' : '套用並重啟…';
  if (typeof renderSettingsGroups === 'function') renderSettingsGroups();
  el('settings-save-bar').hidden = simpleMode || changes.length === 0;
  setText('settings-change-count', `${changes.length} 項未儲存。儲存後還要「套用並重啟」才生效。`);
  for (const name of Object.keys(settingsGroupNames)) {
    const badge = el('settings-badge-' + name);
    const changed = changes.some(path => settingsGroupForPath(path) === name);
    const pending = pendingApply && settingsPendingGroups.has(name);
    badge.hidden = !changed && !pending;
    badge.classList.toggle('pending', !changed && pending);
    const text = changed ? '未儲存' : '待套用';
    if (badge.textContent !== text) badge.textContent = text;
  }
  el('settings-pending-notice').hidden = simpleMode || !pendingApply;
  const groups = [...settingsPendingGroups].map(name => settingsGroupNames[name]).join('、');
  setText('settings-pending-text', '已儲存的變更要重啟才會生效' + (groups ? '：' + groups : ''));
  if (typeof refreshReadfirstRows === 'function') refreshReadfirstRows(changes);
  if (typeof refreshSetupSteps === 'function') refreshSetupSteps();
}
form.addEventListener('input', updateSettingsState);
form.addEventListener('change', updateSettingsState);
new MutationObserver(() => { if (savedBaseline !== null) updateSettingsState(); }).observe(form, { childList: true, subtree: true });
window.addEventListener('beforeunload', event => {
  if (settingsDirty()) { event.preventDefault(); event.returnValue = ''; }
});
if (settingsChannel) settingsChannel.onmessage = () => { el('settings-conflict').hidden = false; };
el('reload-settings').onclick = () => {
  if (settingsBusy || (settingsDirty() && !confirm('有未儲存的變更，確定重新載入？'))) return;
  load().catch(showLoadFailure);
};
el('discard-settings').onclick = () => {
  if (settingsBusy || !savedConfig) return;
  fillForm(savedConfig);
  if (typeof closeSettingsEdits === 'function') closeSettingsEdits();
  clearFieldErrors();
  updateSettingsState();
  if (typeof focusSettingsAfterAction === 'function') focusSettingsAfterAction();
};


