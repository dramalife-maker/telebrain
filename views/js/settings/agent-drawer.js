// Agent 的記憶檔與 skill 編輯抽屜（#agent-drawer-overlay）。這裡的儲存直接寫入家裡的檔案，不經設定的儲存與套用。

// 開著的抽屜；null 是沒開。saved 是檔案裡的值，loaded 之前不能儲存。
let agentDrawer = null;

function agentDrawerValues() {
  const body = el('agent-drawer-body').value;
  if (agentDrawer.kind === 'memory') return { body };
  return { name: el('agent-skill-name').value.trim(), description: el('agent-skill-description').value.trim(), body };
}

function fillAgentDrawer(values) {
  el('agent-skill-name').value = values.name || '';
  el('agent-skill-description').value = values.description || '';
  el('agent-drawer-body').value = values.body || '';
}

function agentDrawerDirty() {
  return !!agentDrawer?.loaded && JSON.stringify(agentDrawerValues()) !== JSON.stringify(agentDrawer.saved);
}

function renderAgentDrawer() {
  if (!agentDrawer) return;
  const dirty = agentDrawerDirty();
  const ready = agentDrawer.loaded && !agentDrawer.busy;
  el('agent-drawer-dirty').hidden = !dirty;
  setText('agent-drawer-size', agentBytes(el('agent-drawer-body').value));
  el('agent-drawer-save').disabled = !ready || !dirty;
  el('agent-drawer-revert').disabled = !ready || !dirty;
  el('agent-skill-delete').disabled = !ready;
  el('agent-skill-delete').hidden = agentDrawer.kind !== 'skill';
}

function showAgentDrawerError(message) {
  el('agent-drawer-error').hidden = !message;
  setText('agent-drawer-error', message || '');
}

function agentSkillURL(drawer) {
  return `${drawer.url}/skills/${drawer.ref.root}/${encodeURIComponent(drawer.ref.folder)}`;
}

function describeAgentDrawer(title, path) {
  setText('agent-drawer-title', title);
  setText('agent-drawer-path', path);
}

// kind：memory、skill（ref 指出哪一個）或 new（新增 skill）。
async function openAgentDrawer({ kind, row, ref, opener }) {
  const info = row.agentHome.info;
  if (!info) return;
  const drawer = { kind, row, ref, opener, url: `/settings/api/agents/${info.id}`, saved: null, loaded: false, busy: false };
  agentDrawer = drawer;
  const separator = info.home.includes('\\') ? '\\' : '/';
  setText('agent-drawer-kind', kind === 'memory' ? '記憶' : 'Skill');
  if (kind === 'memory') describeAgentDrawer('MEMORY.md', [info.home, '.brain', 'MEMORY.md'].join(separator));
  else if (kind === 'new') describeAgentDrawer('新增 skill', '儲存後建立在家裡的 skills 資料夾');
  else describeAgentDrawer(ref.folder, '');
  el('agent-drawer-fields').hidden = kind === 'memory';
  fillAgentDrawer({});
  el('agent-drawer-body').disabled = true;
  setText('agent-drawer-status', '');
  showAgentDrawerError('');
  el('agent-drawer-overlay').hidden = false;
  document.querySelector('.shell').inert = true;
  renderAgentDrawer();
  el('agent-drawer-close').focus();

  let values = {};
  if (kind !== 'new') {
    const { json, error } = await agentRequest(kind === 'memory' ? drawer.url + '/memory' : agentSkillURL(drawer));
    if (agentDrawer !== drawer) return;
    if (error) {
      showAgentDrawerError(error);
      return;
    }
    if (kind === 'memory') {
      values = { body: json.content };
    } else {
      values = { name: json.skill.name, description: json.skill.description, body: json.body };
      describeAgentDrawer(json.skill.name, json.skill.path);
    }
  }
  fillAgentDrawer(values);
  el('agent-drawer-body').disabled = false;
  drawer.saved = agentDrawerValues();
  drawer.loaded = true;
  renderAgentDrawer();
  el(kind === 'new' ? 'agent-skill-name' : 'agent-drawer-body').focus();
}

async function saveAgentDrawer() {
  const drawer = agentDrawer;
  if (!drawer?.loaded || drawer.busy || !agentDrawerDirty()) return;
  const values = agentDrawerValues();
  const send = (url, method, body) => agentRequest(url, { method, headers: { 'content-type': 'application/json' }, body: JSON.stringify(body) });
  drawer.busy = true;
  showAgentDrawerError('');
  setText('agent-drawer-status', '儲存中…');
  renderAgentDrawer();
  let request;
  if (drawer.kind === 'memory') request = send(drawer.url + '/memory', 'PUT', { content: values.body });
  else if (drawer.kind === 'new') request = send(drawer.url + '/skills', 'POST', values);
  else request = send(agentSkillURL(drawer), 'PUT', values);
  const { json, error } = await request;
  drawer.busy = false;
  if (agentDrawer !== drawer) return;
  setText('agent-drawer-status', error ? '' : '已儲存');
  if (error) {
    showAgentDrawerError(error);
    renderAgentDrawer();
    return;
  }
  drawer.saved = values;
  if (drawer.kind === 'memory') {
    loadAgentMemory(drawer.row);
  } else {
    drawer.kind = 'skill';
    drawer.opener = null;
    drawer.ref = { root: json.skill.root, folder: json.skill.folder };
    describeAgentDrawer(json.skill.name, json.skill.path);
    loadAgentSkills(drawer.row);
  }
  renderAgentDrawer();
}

// 焦點回到打開抽屜的那一列；清單重畫過就找同一個 skill。
function focusAfterAgentDrawer(drawer) {
  const key = drawer.ref ? drawer.ref.root + '/' + drawer.ref.folder : '';
  let target = drawer.opener?.isConnected ? drawer.opener : null;
  if (!target && drawer.kind === 'memory') target = drawer.row.querySelector('.agent-memory button');
  if (!target) target = [...drawer.row.querySelectorAll('.agent-pick')].find(item => item.dataset.skill === key);
  (target || drawer.row.querySelector('.agent-skill-add'))?.focus();
}

function closeAgentDrawer() {
  const drawer = agentDrawer;
  if (!drawer) return;
  agentDrawer = null;
  el('agent-drawer-overlay').hidden = true;
  document.querySelector('.shell').inert = false;
  // 確認框關閉時也會移動焦點，這裡必須排在它後面
  setTimeout(() => focusAfterAgentDrawer(drawer), 0);
}

function requestCloseAgentDrawer() {
  if (!agentDrawer || agentDrawer.busy) return;
  if (!agentDrawerDirty()) {
    closeAgentDrawer();
    return;
  }
  openConfirmDialog({
    title: '放棄未儲存的變更？',
    body: '關閉後這次的修改不會保留。',
    confirmLabel: '放棄',
    cancelLabel: '繼續編輯',
    danger: true,
    onConfirm: closeAgentDrawer,
  });
}

function confirmDeleteAgentSkill(name, onConfirm) {
  openConfirmDialog({
    title: `刪除 skill「${name}」？`,
    body: '會刪掉家裡這個 skill 的整個資料夾，無法復原。',
    confirmLabel: '刪除',
    cancelLabel: '取消',
    danger: true,
    onConfirm,
  });
}

function deleteAgentSkill() {
  const drawer = agentDrawer;
  if (drawer?.kind !== 'skill') return;
  confirmDeleteAgentSkill(drawer.saved.name, async () => {
    // busy 期間不能關閉、儲存或再刪一次
    drawer.busy = true;
    renderAgentDrawer();
    const { error } = await agentRequest(agentSkillURL(drawer), { method: 'DELETE' });
    drawer.busy = false;
    if (error) {
      showAgentDrawerError(error);
      renderAgentDrawer();
      return;
    }
    await loadAgentSkills(drawer.row);
    drawer.opener = null;
    drawer.ref = null;
    if (agentDrawer === drawer) closeAgentDrawer();
  });
}

el('agent-drawer-close').onclick = requestCloseAgentDrawer;
el('agent-drawer-shade').onclick = requestCloseAgentDrawer;
el('agent-drawer-save').onclick = saveAgentDrawer;
el('agent-skill-delete').onclick = deleteAgentSkill;
el('agent-drawer-revert').onclick = () => {
  fillAgentDrawer(agentDrawer.saved);
  showAgentDrawerError('');
  renderAgentDrawer();
};
el('agent-drawer-overlay').addEventListener('input', () => {
  setText('agent-drawer-status', '');
  renderAgentDrawer();
});
el('agent-drawer-overlay').addEventListener('keydown', event => {
  if (event.key !== 'Escape' || event.isComposing) return;
  event.preventDefault();
  event.stopPropagation();
  requestCloseAgentDrawer();
});
// 確認框關閉時解除 .shell 的 inert；抽屜開著時必須維持。
new MutationObserver(() => {
  if (agentDrawer && el('settings-apply-overlay').hidden) document.querySelector('.shell').inert = true;
}).observe(el('settings-apply-overlay'), { attributes: true, attributeFilter: ['hidden'] });
window.addEventListener('beforeunload', event => {
  if (agentDrawerDirty()) { event.preventDefault(); event.returnValue = ''; }
});
