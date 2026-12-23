const MEMORY_UNAVAILABLE = '服務未就緒，無法管理記憶';
// 內容字數上限（去頭尾空白後），與 domain/memory.MaxChars 一致。
const MEMORY_MAX_CHARS = 1200;
// 標籤篩選值：空字串是全部，'none' 是無標籤，'tag:<名稱>' 是單一標籤。
let memoryUi = { key: null, query: '', tag: '', expiredOpen: false };

// 換頁時丟掉開著的抽屜；同一情境的搜尋、篩選與展開狀態保留。
function resetMemoryUi() {
  if (memoryDrawer) memoryDrawer.opener = null;
  closeMemoryDrawer();
}
function memoryScopeLabel(row) {
  if (row.is_global) return '全域';
  const label = (row.chat_label && String(row.chat_label).trim()) || '';
  const chat = label || (row.chat_id || '');
  const thread = row.message_thread_id;
  if (label) {
    if (thread == null || thread === '') return label + ' / General';
    return label + ' / thread ' + thread;
  }
  if (thread == null || thread === '') return 'chat ' + chat + ' / General';
  return 'chat ' + chat + ' / thread ' + thread;
}

function contextMemories(key) {
  if (key === 'memories') return contextStore.memories;
  if (key === 'global') return contextStore.memories.filter(contextIsGlobal);
  const chatId = key.slice(5);
  return contextStore.memories.filter(row => !contextIsGlobal(row) && String(row.chat_id) === chatId);
}

function memoryHasThread(row) {
  return row.message_thread_id != null && row.message_thread_id !== '';
}

function memoryTags(rows) {
  return [...new Set(rows.map(row => row.tag).filter(Boolean))].sort();
}

// 標題或內容含關鍵字（不分大小寫），與 memory_search 同一規則；再套標籤篩選。
function memoryMatches(row) {
  if (memoryUi.tag === 'none' && row.tag) return false;
  if (memoryUi.tag.startsWith('tag:') && row.tag !== memoryUi.tag.slice(4)) return false;
  const needle = memoryUi.query.trim().toLowerCase();
  return !needle || [row.title, row.content].some(text => String(text || '').toLowerCase().includes(needle));
}

// openMemoryInContext 開「所有記憶」並把焦點放到那一筆。
let memoryFocusId = null;

function openMemoryInContext(id) {
  memoryUi.query = '';
  memoryUi.tag = '';
  memoryFocusId = id;
  showTool('data', 'memories');
}

function focusPendingMemory() {
  if (memoryFocusId == null) return;
  const card = document.querySelector('#context-memories .ctx-memory[data-id="' + memoryFocusId + '"]');
  if (!card) return;
  memoryFocusId = null;
  const folded = card.closest('details');
  if (folded) folded.open = true;
  card.tabIndex = -1;
  card.scrollIntoView({ block: 'center' });
  card.focus();
}

async function reloadMemories(focusSelector) {
  await loadContextResource('memories', false);
  renderContextPage();
  if (focusSelector) {
    const target = document.querySelector(focusSelector);
    if (target) target.focus();
  }
}

function memoryField(label, control) {
  const field = makeEl('label', 'ctx-memory-field');
  field.append(makeEl('span', null, label), control);
  return field;
}

function memoryTextInput(className, value) {
  const input = makeEl('input', 'ctx-input ' + className);
  input.type = 'text';
  input.value = value || '';
  return input;
}

// 習慣是標籤「習慣」的全域記憶；habit_chat_id 空值代表適用全部聊天。
function memoryHabitScope(row) {
  if (row.tag !== '習慣' || !row.is_global) return '';
  if (row.habit_chat_id == null) return '全部';
  return row.habit_chat_label || ('chat ' + row.habit_chat_id);
}

// 標題、標籤、內容、有效期四個欄位；values() 讀目前輸入。
function buildMemoryFields(row) {
  const box = makeEl('div', 'ctx-memory-fields');
  const title = memoryTextInput('ctx-memory-title', row.title);
  const tag = memoryTextInput('ctx-memory-tag', row.tag);
  const suggestions = makeEl('datalist');
  suggestions.id = 'context-memory-tags';
  for (const name of memoryTags(contextStore.memories)) {
    const option = makeEl('option');
    option.value = name;
    suggestions.appendChild(option);
  }
  tag.setAttribute('list', suggestions.id);
  const content = makeEl('textarea', 'ctx-memory-input');
  content.rows = 4;
  content.value = row.content || '';
  content.setAttribute('aria-label', '記憶內容');
  const expires = makeEl('input', 'ctx-input ctx-memory-expires');
  expires.type = 'date';
  expires.value = row.expires_at || '';
  const shortcuts = makeEl('div', 'ctx-memory-shortcuts');
  for (const [label, next] of [
    ['+1 週', () => memoryExtended(expires.value, 7, 0)],
    ['+1 月', () => memoryExtended(expires.value, 0, 1)],
    ['永久', () => ''],
  ]) {
    const button = ctxButton(label, 'secondary');
    button.addEventListener('click', () => {
      expires.value = next();
      expires.dispatchEvent(new Event('change', { bubbles: true }));
    });
    shortcuts.appendChild(button);
  }
  const names = makeEl('div', 'ctx-memory-pair');
  names.append(memoryField('標題', title), memoryField('標籤', tag));
  const expiry = makeEl('div', 'ctx-memory-expiry-field');
  expiry.append(memoryField('有效到', expires), shortcuts);
  const body = memoryField('內容', content);
  body.appendChild(makeEl('span', 'ctx-memory-count'));
  box.append(names, expiry, body, suggestions);
  const values = () => ({ title: title.value.trim(), tag: tag.value.trim(), content: content.value, expires_at: expires.value });
  return { box, content, values };
}

// 新增記憶的範圍選擇，只出現在總覽。
function buildMemoryScope() {
  const scope = makeEl('div', 'ctx-scope');
  const globalLabel = makeEl('label', 'ctx-scope-option');
  const globalBox = makeEl('input', 'ctx-scope-global');
  globalBox.type = 'checkbox';
  globalBox.checked = true;
  globalLabel.append(globalBox, ' 全域');
  const chatLabel = makeEl('label', 'ctx-scope-option');
  const chatInput = makeEl('input', 'ctx-scope-chat');
  chatInput.type = 'text';
  chatInput.disabled = true;
  chatLabel.append('chat_id ', chatInput);
  const threadLabel = makeEl('label', 'ctx-scope-option');
  const threadInput = makeEl('input', 'ctx-scope-thread');
  threadInput.type = 'text';
  threadInput.disabled = true;
  threadLabel.append('thread_id ', threadInput);
  globalBox.addEventListener('change', () => {
    chatInput.disabled = globalBox.checked;
    threadInput.disabled = globalBox.checked;
  });
  scope.append(globalLabel, chatLabel, threadLabel);
  return scope;
}

// memoryDrawer 在抽屜開著時是 { row, key, fields, opener, initial, busy }；row 為 null 代表新增。
// opener 是關閉後要拿回焦點的按鈕選擇器。
let memoryDrawer = null;

function memoryDrawerValues() {
  return JSON.stringify([...el('memory-drawer-body').querySelectorAll('input, textarea')].map(node => node.type === 'checkbox' ? node.checked : node.value));
}

function memoryDirty() {
  return !!memoryDrawer && memoryDrawerValues() !== memoryDrawer.initial;
}

function renderMemoryDrawer() {
  if (!memoryDrawer) return;
  const length = [...memoryDrawer.fields.content.value.trim()].length;
  const count = el('memory-drawer-body').querySelector('.ctx-memory-count');
  count.textContent = length + ' / ' + MEMORY_MAX_CHARS;
  count.classList.toggle('over', length > MEMORY_MAX_CHARS);
  el('memory-drawer-dirty').hidden = !memoryDirty();
  el('memory-drawer-save').disabled = memoryDrawer.busy || length > MEMORY_MAX_CHARS;
  el('memory-drawer-delete').disabled = memoryDrawer.busy;
}

function openMemoryDrawer(row, key) {
  const body = el('memory-drawer-body');
  const fields = buildMemoryFields(row || {});
  body.replaceChildren(fields.box);
  if (row) {
    // 限定聊天的習慣只能改回全部適用
    if (row.habit_chat_id != null && memoryHabitScope(row)) {
      const label = makeEl('label', 'ctx-scope-option');
      const clearHabit = makeEl('input', 'ctx-habit-clear');
      clearHabit.type = 'checkbox';
      label.append(clearHabit, ' 改為適用全部聊天（目前：' + memoryHabitScope(row) + '）');
      body.appendChild(label);
    }
  } else {
    setNamedAttribute(fields.content, 'placeholder', '寫下{assistant}在這個情境要記得的事');
    fields.content.setAttribute('aria-label', '新增記憶內容');
    if (key === 'memories') body.appendChild(buildMemoryScope());
  }
  setText('memory-drawer-title', row ? '編輯記憶' : '新增記憶');
  setText('memory-drawer-path', row ? formatEntityRef('memory', row.id) + ' · ' + memoryScopeLabel(row)
    : key === 'global' ? '全域' : key.startsWith('chat-') ? 'chat ' + key.slice(5) : '');
  el('memory-drawer-delete').hidden = !row;
  ctxSetError(el('memory-drawer-error'), '');
  const opener = row ? '.ctx-memory[data-id="' + row.id + '"] .ctx-memory-edit' : '#context-memory-add';
  memoryDrawer = { row, key, fields, opener, initial: '', busy: false };
  memoryDrawer.initial = memoryDrawerValues();
  el('memory-drawer-overlay').hidden = false;
  document.querySelector('.shell').inert = true;
  renderMemoryDrawer();
  body.querySelector('.ctx-memory-title').focus();
}

function closeMemoryDrawer() {
  const drawer = memoryDrawer;
  if (!drawer) return;
  memoryDrawer = null;
  el('memory-drawer-overlay').hidden = true;
  el('memory-drawer-body').replaceChildren();
  document.querySelector('.shell').inert = false;
  // 確認框關閉時也會移動焦點，這裡必須排在它後面
  if (drawer.opener) setTimeout(() => document.querySelector(drawer.opener)?.focus(), 0);
}

function requestCloseMemoryDrawer() {
  if (!memoryDrawer || memoryDrawer.busy) return;
  if (!memoryDirty()) {
    closeMemoryDrawer();
    return;
  }
  openConfirmDialog({
    title: '放棄未儲存的修改？',
    body: '關閉後這次的修改不會保留。',
    confirmLabel: '放棄',
    cancelLabel: '繼續編輯',
    danger: true,
    onConfirm: closeMemoryDrawer,
  });
}

// 編輯只送改過的欄位，空字串清除該欄位；回 null 代表輸入不完整，錯誤已顯示。
function memoryRequest({ row, key, fields }) {
  const values = fields.values();
  const box = el('memory-drawer-body');
  if (row) {
    const body = {};
    for (const [name, value] of Object.entries(values)) {
      if (value !== (row[name] || '')) body[name] = value;
    }
    if (box.querySelector('.ctx-habit-clear')?.checked) body.clear_habit_chat = true;
    return { url: '/api/memories/' + row.id, method: 'PUT', body, failure: '儲存失敗' };
  }
  const body = { content: values.content };
  for (const name of ['title', 'tag', 'expires_at']) if (values[name]) body[name] = values[name];
  if (box.querySelector('.ctx-scope')) {
    if (!box.querySelector('.ctx-scope-global').checked) {
      const chatId = box.querySelector('.ctx-scope-chat').value.trim();
      if (!chatId) { ctxSetError(el('memory-drawer-error'), '非全域時請填 chat_id'); return null; }
      body.chat_id = chatId;
      const thread = box.querySelector('.ctx-scope-thread').value.trim();
      if (thread) body.message_thread_id = thread;
    }
  } else if (key.startsWith('chat-')) {
    body.chat_id = key.slice(5);
  }
  return { url: '/api/memories', method: 'POST', body, failure: '新增失敗' };
}

async function saveMemoryDrawer() {
  const drawer = memoryDrawer;
  if (!drawer || el('memory-drawer-save').disabled) return;
  const request = memoryRequest(drawer);
  if (!request) return;
  if (request.method === 'PUT' && Object.keys(request.body).length === 0) { closeMemoryDrawer(); return; }
  ctxSetError(el('memory-drawer-error'), '');
  drawer.busy = true;
  renderMemoryDrawer();
  try {
    await ctxSend(request.url, request.method, request.body, request.failure);
  } catch (err) {
    drawer.busy = false;
    if (memoryDrawer !== drawer) return;
    ctxSetError(el('memory-drawer-error'), err.message);
    renderMemoryDrawer();
    return;
  }
  const opener = drawer.opener;
  if (memoryDrawer === drawer) closeMemoryDrawer();
  await reloadMemories(opener);
}

function confirmDeleteMemory(row, afterConfirm) {
  const preview = (row.content || '').trim().slice(0, 80);
  openConfirmDialog({
    title: '刪除這則記憶？',
    body: '「' + preview + '」刪除後' + assistantName + '就不會再記得，無法復原。',
    confirmLabel: '刪除',
    danger: true,
    onConfirm: () => { afterConfirm?.(); return deleteMemory(row); },
  });
}

el('memory-drawer-close').onclick = requestCloseMemoryDrawer;
el('memory-drawer-shade').onclick = requestCloseMemoryDrawer;
el('memory-drawer-save').onclick = saveMemoryDrawer;
el('memory-drawer-delete').onclick = () => confirmDeleteMemory(memoryDrawer.row, closeMemoryDrawer);
el('memory-drawer-body').addEventListener('input', renderMemoryDrawer);
el('memory-drawer-body').addEventListener('change', renderMemoryDrawer);
el('memory-drawer-overlay').addEventListener('keydown', event => {
  if (event.key !== 'Escape' || event.isComposing) return;
  event.preventDefault();
  event.stopPropagation();
  requestCloseMemoryDrawer();
});
// 確認框關閉時解除 .shell 的 inert；抽屜開著時必須維持。
new MutationObserver(() => {
  if (memoryDrawer && el('settings-apply-overlay').hidden) document.querySelector('.shell').inert = true;
}).observe(el('settings-apply-overlay'), { attributes: true, attributeFilter: ['hidden'] });
window.addEventListener('beforeunload', event => {
  if (memoryDirty()) { event.preventDefault(); event.returnValue = ''; }
});
function buildMemoryCard(row, key) {
  const card = makeEl('div', 'ctx-memory');
  card.dataset.id = String(row.id);
  if (row.expired) card.classList.add('ctx-memory-old');
  const main = makeEl('div', 'ctx-memory-main');
  main.append(makeEl('span', 'ctx-memory-id', formatEntityRef('memory', row.id)), makeEl('p', 'ctx-memory-body', row.display_title || row.content || ''));
  const meta = makeEl('div', 'ctx-memory-meta');
  if (key === 'memories') {
    const link = ctxButton(contextIsGlobal(row) ? '全域' : '聊天 · ' + contextChatName(row.chat_id), 'ctx-scope-link');
    link.dataset.context = contextIsGlobal(row) ? 'global' : 'chat-' + row.chat_id;
    link.title = memoryScopeLabel(row);
    link.addEventListener('click', () => {
      selectContext(link.dataset.context);
      focusContextTitle();
    });
    meta.appendChild(link);
  }
  if (memoryHasThread(row)) meta.appendChild(makeEl('span', 'ctx-thread', 'thread ' + row.message_thread_id));
  if (meta.childNodes.length) main.appendChild(meta);
  const habitScope = memoryHabitScope(row);
  if (habitScope) main.appendChild(makeEl('span', 'ctx-memory-habit', '適用：' + habitScope));
  const expiry = !row.expires_at ? '永久'
    : row.expired ? memoryDayLabel(row.expires_at) + ' 已過期'
    : '到 ' + memoryDayLabel(row.expires_at);
  main.appendChild(makeEl('span', row.expires_at ? 'ctx-memory-expiry ctx-memory-dated' : 'ctx-memory-expiry', expiry));
  const actions = makeEl('div', 'ctx-memory-actions');
  // 建議還在收件匣清單裡才給連結
  if (row.source_advice_id != null && contextStore.advice.some(advice => advice.id === row.source_advice_id)) {
    const source = ctxButton('建議 ' + formatEntityRef('advice', row.source_advice_id), 'ctx-memory-source');
    source.addEventListener('click', () => showTool('inbox', 'advice-' + row.source_advice_id));
    actions.appendChild(source);
  }
  const edit = ctxButton('編輯記憶', 'ctx-memory-edit', { icon: 'pencil' });
  const remove = ctxButton('刪除這則記憶', 'ctx-memory-delete', { icon: 'trash', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  actions.append(edit, remove);
  main.appendChild(actions);
  card.appendChild(main);
  edit.addEventListener('click', () => openMemoryDrawer(row, key));
  remove.addEventListener('click', () => confirmDeleteMemory(row));
  return card;
}

// 依標籤分組（標籤字典序，無標籤最後）；已過期的另外收在底部可展開區。
function renderMemoryList(list, key) {
  list.replaceChildren();
  const rows = contextMemories(key).filter(memoryMatches);
  const active = rows.filter(row => !row.expired);
  const groups = [...memoryTags(active), ''];
  for (const tag of groups) {
    const members = active.filter(row => (row.tag || '') === tag);
    if (members.length === 0) continue;
    const group = makeEl('div', 'ctx-memory-group');
    group.dataset.tag = tag;
    const head = makeEl('h4', 'ctx-memory-group-head', tag || '（無標籤）');
    head.appendChild(makeEl('span', null, members.length + ' 筆'));
    group.append(head, ...members.map(row => buildMemoryCard(row, key)));
    list.appendChild(group);
  }
  const expired = rows.filter(row => row.expired);
  if (expired.length) {
    const details = makeEl('details', 'ctx-memory-expired');
    details.open = memoryUi.expiredOpen || !!memoryUi.query.trim();
    const summary = makeEl('summary', null, '已過期 · ' + expired.length);
    setNamedText(summary.appendChild(makeEl('span')), '（不會給{assistant}看，可延期或刪除）');
    summary.addEventListener('click', () => { memoryUi.expiredOpen = !details.open; });
    details.append(summary, ...expired.map(row => buildMemoryCard(row, key)));
    list.appendChild(details);
  }
  if (rows.length === 0 && contextMemories(key).length > 0) list.appendChild(makeEl('p', 'ctx-empty', '沒有符合的記憶。'));
}

function buildMemoryToolbar(key, list) {
  const bar = makeEl('div', 'ctx-memory-toolbar');
  const search = makeEl('input', 'list-search');
  search.id = 'context-memory-search';
  search.type = 'search';
  search.placeholder = '搜尋標題或內容…';
  search.setAttribute('aria-label', '搜尋記憶');
  search.value = memoryUi.query;
  const filter = makeEl('select', 'ctx-memory-filter');
  filter.id = 'context-memory-tag';
  filter.setAttribute('aria-label', '依標籤篩選');
  const options = [['', '全部標籤'], ...memoryTags(contextMemories(key)).map(tag => ['tag:' + tag, tag]), ['none', '（無標籤）']];
  if (!options.some(([value]) => value === memoryUi.tag)) memoryUi.tag = '';
  for (const [value, label] of options) {
    const option = makeEl('option', null, label);
    option.value = value;
    filter.appendChild(option);
  }
  filter.value = memoryUi.tag;
  search.addEventListener('input', () => {
    memoryUi.query = search.value;
    renderMemoryList(list, key);
  });
  filter.addEventListener('change', () => {
    memoryUi.tag = filter.value;
    renderMemoryList(list, key);
  });
  bar.append(search, filter);
  return bar;
}

async function deleteMemory(row) {
  try {
    await ctxSend('/api/memories/' + row.id, 'DELETE', undefined, '刪除失敗');
  } catch (err) {
    ctxSetError(el('context-memories'), err.message);
    return;
  }
  await reloadMemories('#context-memory-add');
}

function buildMemorySection(key) {
  if (memoryUi.key !== key) memoryUi = { key, query: '', tag: '', expiredOpen: false };
  const section = makeEl('section', 'ctx-section');
  section.id = 'context-memories';
  section.setAttribute('aria-label', '記憶');
  const overview = key === 'memories';
  const rows = contextMemories(key);
  const error = contextStore.errors.memories;
  const head = makeEl('div', 'ctx-section-head');
  const title = makeEl('h3', 'ctx-section-title', overview ? '全部記憶' : '這裡的記憶');
  title.append(makeEl('span', 'ctx-count', String(rows.length)), makeEl('span', 'ctx-live', '立即生效'));
  head.appendChild(title);
  if (!error) {
    const add = ctxButton(overview ? '新增記憶' : '新增記憶到這裡', '', { icon: 'plus' });
    add.dataset.tipAlign = 'end';
    add.id = 'context-memory-add';
    add.addEventListener('click', () => openMemoryDrawer(null, key));
    head.appendChild(add);
  }
  section.appendChild(head);
  if (error) {
    section.appendChild(makeEl('p', 'ctx-notice', error));
    return section;
  }
  const list = makeEl('div', 'ctx-memory-list');
  if (rows.length > 0) section.appendChild(buildMemoryToolbar(key, list));
  if (rows.length === 0) {
    section.appendChild(makeEl('p', 'ctx-empty', overview || key === 'global'
      ? '尚無記憶。新增一則需要長期保留的資訊。'
      : '還沒有記憶。在 Telegram 這個情境裡說「記住…」，或按「新增記憶到這裡」。'));
  }
  if (rows.length > 0) {
    renderMemoryList(list, key);
    section.appendChild(list);
  }
  return section;
}
