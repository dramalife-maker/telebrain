

function configSnapshot(config) {
  const copy = JSON.parse(JSON.stringify(config));
  if (copy.inbox) delete copy.inbox.user_client_configured;
  return JSON.stringify(copy);
}
function settingsDirty() {
  return savedBaseline !== null && configSnapshot(collect()) !== savedBaseline;
}
function updateSettingsState() {
  const dirty = settingsDirty();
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
  el('apply').textContent = settingsBusy === '套用中…' ? '套用中…' : '套用並重啟';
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


