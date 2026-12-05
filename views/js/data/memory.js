const MEMORY_UNAVAILABLE = '服務未就緒，無法管理記憶';
// 標籤篩選值：空字串是全部，'none' 是無標籤，'tag:<名稱>' 是單一標籤。
let memoryUi = { key: null, editingId: null, draft: false, query: '', tag: '', expiredOpen: false };

// 結束編輯與草稿；同一情境的搜尋、篩選與展開狀態保留。
function resetMemoryUi() {
  memoryUi.editingId = null;
  memoryUi.draft = false;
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

// 台灣時區的今天（YYYY-MM-DD）。
function memoryToday() {
  return new Intl.DateTimeFormat('en-CA', { timeZone: TAIWAN_TIMEZONE, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
}

// M/D；不是今年的帶年份。
function memoryDayLabel(day) {
  const [year, month, date] = day.split('-').map(Number);
  const short = month + '/' + date;
  return String(year) === memoryToday().slice(0, 4) ? short : year + '/' + short;
}

// 從 current 與今天較晚的那天往後加；加月時日期不超出該月月底。
function memoryExtended(current, days, months) {
  const today = memoryToday();
  const base = parseYmd(current > today ? current : today);
  if (!months) return ymd(new Date(base.getFullYear(), base.getMonth(), base.getDate() + days));
  const last = new Date(base.getFullYear(), base.getMonth() + months + 1, 0).getDate();
  return ymd(new Date(base.getFullYear(), base.getMonth() + months, Math.min(base.getDate(), last)));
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
  const field = ctxEl('label', 'ctx-memory-field');
  field.append(ctxEl('span', null, label), control);
  return field;
}

function memoryTextInput(className, value) {
  const input = ctxEl('input', 'ctx-input ' + className);
  input.type = 'text';
  input.value = value || '';
  return input;
}

// 標題、標籤、內容、有效期四個欄位；values() 讀目前輸入。
function buildMemoryFields(row) {
  const box = ctxEl('div', 'ctx-memory-fields');
  const title = memoryTextInput('ctx-memory-title', row.title);
  const tag = memoryTextInput('ctx-memory-tag', row.tag);
  const suggestions = ctxEl('datalist');
  suggestions.id = 'context-memory-tags';
  for (const name of memoryTags(contextStore.memories)) {
    const option = ctxEl('option');
    option.value = name;
    suggestions.appendChild(option);
  }
  tag.setAttribute('list', suggestions.id);
  const content = ctxEl('textarea', 'ctx-memory-input');
  content.rows = 4;
  content.value = row.content || '';
  content.setAttribute('aria-label', '記憶內容');
  const expires = ctxEl('input', 'ctx-input ctx-memory-expires');
  expires.type = 'date';
  expires.value = row.expires_at || '';
  const shortcuts = ctxEl('div', 'ctx-memory-shortcuts');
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
  const names = ctxEl('div', 'ctx-memory-pair');
  names.append(memoryField('標題', title), memoryField('標籤', tag));
  const expiry = ctxEl('div', 'ctx-memory-expiry-field');
  expiry.append(memoryField('有效到', expires), shortcuts);
  box.append(names, memoryField('內容', content), expiry, suggestions);
  const values = () => ({ title: title.value.trim(), tag: tag.value.trim(), content: content.value, expires_at: expires.value });
  return { box, content, values };
}

function memoryEditorActions() {
  const actions = ctxEl('div', 'ctx-editor-actions');
  const cancel = ctxButton('取消', 'secondary ctx-cancel', { icon: 'x', tone: 'danger', withText: true });
  const save = ctxButton('儲存', 'ctx-save', { icon: 'save', withText: true });
  actions.append(cancel, save);
  return { actions, cancel, save };
}

function buildMemoryDraft(key) {
  const box = ctxEl('div', 'ctx-memory ctx-memory-draft');
  const fields = buildMemoryFields({});
  setNamedAttribute(fields.content, 'placeholder', '寫下{assistant}在這個情境要記得的事');
  fields.content.setAttribute('aria-label', '新增記憶內容');
  box.appendChild(fields.box);
  let scope = null;
  if (key === 'memories') {
    scope = ctxEl('div', 'ctx-scope');
    const globalLabel = ctxEl('label', 'ctx-scope-option');
    const globalBox = ctxEl('input', 'ctx-scope-global');
    globalBox.type = 'checkbox';
    globalBox.checked = true;
    globalLabel.append(globalBox, ' 全域');
    const chatLabel = ctxEl('label', 'ctx-scope-option');
    const chatInput = ctxEl('input', 'ctx-scope-chat');
    chatInput.type = 'text';
    chatInput.disabled = true;
    chatLabel.append('chat_id ', chatInput);
    const threadLabel = ctxEl('label', 'ctx-scope-option');
    const threadInput = ctxEl('input', 'ctx-scope-thread');
    threadInput.type = 'text';
    threadInput.disabled = true;
    threadLabel.append('thread_id ', threadInput);
    globalBox.addEventListener('change', () => {
      chatInput.disabled = globalBox.checked;
      threadInput.disabled = globalBox.checked;
    });
    scope.append(globalLabel, chatLabel, threadLabel);
    box.appendChild(scope);
  }
  const { actions, cancel, save } = memoryEditorActions();
  box.appendChild(actions);
  cancel.addEventListener('click', () => {
    memoryUi.draft = false;
    renderContextDetail();
    const add = el('context-memory-add');
    if (add) add.focus();
  });
  save.addEventListener('click', async () => {
    const values = fields.values();
    const body = { content: values.content };
    for (const name of ['title', 'tag', 'expires_at']) if (values[name]) body[name] = values[name];
    if (scope) {
      if (!scope.querySelector('.ctx-scope-global').checked) {
        const chatId = scope.querySelector('.ctx-scope-chat').value.trim();
        if (!chatId) { ctxSetError(box, '非全域時請填 chat_id'); return; }
        body.chat_id = chatId;
        const thread = scope.querySelector('.ctx-scope-thread').value.trim();
        if (thread) body.message_thread_id = thread;
      }
    } else if (key.startsWith('chat-')) {
      body.chat_id = key.slice(5);
    }
    ctxSetError(box, '');
    save.disabled = true;
    try {
      await ctxSend('/api/memories', 'POST', body, '新增失敗');
    } catch (err) {
      save.disabled = false;
      ctxSetError(box, err.message);
      return;
    }
    memoryUi.draft = false;
    await reloadMemories('#context-memory-add');
  });
  return box;
}

function buildMemoryEditorCard(row) {
  const card = ctxEl('div', 'ctx-memory ctx-memory-editing');
  card.dataset.id = String(row.id);
  card.appendChild(ctxEl('span', 'ctx-memory-id', '#' + row.id));
  const fields = buildMemoryFields(row);
  const { actions, cancel, save } = memoryEditorActions();
  card.append(fields.box, actions);
  const focusEdit = '.ctx-memory[data-id="' + row.id + '"] .ctx-memory-edit';
  const close = () => {
    memoryUi.editingId = null;
    renderContextDetail();
    const edit = document.querySelector(focusEdit);
    if (edit) edit.focus();
  };
  cancel.addEventListener('click', close);
  save.addEventListener('click', async () => {
    // 只送改過的欄位；空字串清除該欄位。
    const body = {};
    for (const [name, value] of Object.entries(fields.values())) {
      if (value !== (row[name] || '')) body[name] = value;
    }
    if (Object.keys(body).length === 0) { close(); return; }
    ctxSetError(card, '');
    save.disabled = true;
    try {
      await ctxSend('/api/memories/' + row.id, 'PUT', body, '儲存失敗');
    } catch (err) {
      save.disabled = false;
      ctxSetError(card, err.message);
      return;
    }
    memoryUi.editingId = null;
    await reloadMemories(focusEdit);
  });
  return card;
}

function buildMemoryCard(row, key) {
  if (memoryUi.editingId === row.id) return buildMemoryEditorCard(row);
  const card = ctxEl('div', 'ctx-memory');
  card.dataset.id = String(row.id);
  if (row.expired) card.classList.add('ctx-memory-old');
  const main = ctxEl('div', 'ctx-memory-main');
  main.append(ctxEl('span', 'ctx-memory-id', '#' + row.id), ctxEl('p', 'ctx-memory-body', row.display_title || row.content || ''));
  const meta = ctxEl('div', 'ctx-memory-meta');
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
  if (memoryHasThread(row)) meta.appendChild(ctxEl('span', 'ctx-thread', 'thread ' + row.message_thread_id));
  if (meta.childNodes.length) main.appendChild(meta);
  const expiry = !row.expires_at ? '永久'
    : row.expired ? memoryDayLabel(row.expires_at) + ' 已過期'
    : '到 ' + memoryDayLabel(row.expires_at);
  main.appendChild(ctxEl('span', row.expires_at ? 'ctx-memory-expiry ctx-memory-dated' : 'ctx-memory-expiry', expiry));
  const actions = ctxEl('div', 'ctx-memory-actions');
  // 建議還在收件匣清單裡才給連結
  if (row.source_advice_id != null && contextStore.advice.some(advice => advice.id === row.source_advice_id)) {
    const source = ctxButton('建議 #' + row.source_advice_id, 'ctx-memory-source');
    source.addEventListener('click', () => showTool('inbox', 'advice-' + row.source_advice_id));
    actions.appendChild(source);
  }
  const edit = ctxButton('編輯', 'ctx-memory-edit', { icon: 'pencil' });
  const remove = ctxButton('刪除這則記憶', 'ctx-memory-delete', { icon: 'trash', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  actions.append(edit, remove);
  main.appendChild(actions);
  card.appendChild(main);
  edit.addEventListener('click', () => {
    memoryUi.editingId = row.id;
    memoryUi.draft = false;
    renderContextDetail();
    const input = document.querySelector('.ctx-memory[data-id="' + row.id + '"] .ctx-memory-title');
    if (input) input.focus();
  });
  remove.addEventListener('click', () => {
    const preview = (row.content || '').trim().slice(0, 80);
    openConfirmDialog({
      title: '刪除這則記憶？',
      body: '「' + preview + '」刪除後' + assistantName + '就不會再記得，無法復原。',
      confirmLabel: '刪除',
      danger: true,
      onConfirm: () => deleteMemory(row),
    });
  });
  return card;
}

// 依標籤分組（標籤字典序，無標籤最後）；已過期的另外收在底部可展開區。
function renderMemoryList(list, key) {
  list.replaceChildren();
  const rows = contextMemories(key).filter(row => row.id === memoryUi.editingId || memoryMatches(row));
  const active = rows.filter(row => !row.expired);
  const groups = [...memoryTags(active), ''];
  for (const tag of groups) {
    const members = active.filter(row => (row.tag || '') === tag);
    if (members.length === 0) continue;
    const group = ctxEl('div', 'ctx-memory-group');
    group.dataset.tag = tag;
    const head = ctxEl('h4', 'ctx-memory-group-head', tag || '（無標籤）');
    head.appendChild(ctxEl('span', null, members.length + ' 筆'));
    group.append(head, ...members.map(row => buildMemoryCard(row, key)));
    list.appendChild(group);
  }
  const expired = rows.filter(row => row.expired);
  if (expired.length) {
    const details = ctxEl('details', 'ctx-memory-expired');
    details.open = memoryUi.expiredOpen || !!memoryUi.query.trim() || expired.some(row => row.id === memoryUi.editingId);
    const summary = ctxEl('summary', null, '已過期 · ' + expired.length);
    setNamedText(summary.appendChild(ctxEl('span')), '（不會給{assistant}看，可延期或刪除）');
    summary.addEventListener('click', () => { memoryUi.expiredOpen = !details.open; });
    details.append(summary, ...expired.map(row => buildMemoryCard(row, key)));
    list.appendChild(details);
  }
  if (rows.length === 0 && contextMemories(key).length > 0) list.appendChild(ctxEl('p', 'ctx-empty', '沒有符合的記憶。'));
}

function buildMemoryToolbar(key, list) {
  const bar = ctxEl('div', 'ctx-memory-toolbar');
  const search = ctxEl('input', 'list-search');
  search.id = 'context-memory-search';
  search.type = 'search';
  search.placeholder = '搜尋標題或內容…';
  search.setAttribute('aria-label', '搜尋記憶');
  search.value = memoryUi.query;
  const filter = ctxEl('select', 'ctx-memory-filter');
  filter.id = 'context-memory-tag';
  filter.setAttribute('aria-label', '依標籤篩選');
  const options = [['', '全部標籤'], ...memoryTags(contextMemories(key)).map(tag => ['tag:' + tag, tag]), ['none', '（無標籤）']];
  if (!options.some(([value]) => value === memoryUi.tag)) memoryUi.tag = '';
  for (const [value, label] of options) {
    const option = ctxEl('option', null, label);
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
  if (memoryUi.key !== key) memoryUi = { key, editingId: null, draft: false, query: '', tag: '', expiredOpen: false };
  const section = ctxEl('section', 'ctx-section');
  section.id = 'context-memories';
  section.setAttribute('aria-label', '記憶');
  const overview = key === 'memories';
  const rows = contextMemories(key);
  const error = contextStore.errors.memories;
  const head = ctxEl('div', 'ctx-section-head');
  const title = ctxEl('h3', 'ctx-section-title', overview ? '全部記憶' : '這裡的記憶');
  title.append(ctxEl('span', 'ctx-count', String(rows.length)), ctxEl('span', 'ctx-live', '立即生效'));
  head.appendChild(title);
  if (!error) {
    const add = ctxButton(overview ? '新增記憶' : '新增記憶到這裡', '', { icon: 'plus' });
    add.dataset.tipAlign = 'end';
    add.id = 'context-memory-add';
    add.addEventListener('click', () => {
      memoryUi.draft = true;
      memoryUi.editingId = null;
      renderContextDetail();
      const input = document.querySelector('#context-memories .ctx-memory-draft .ctx-memory-input');
      if (input) input.focus();
    });
    head.appendChild(add);
  }
  section.appendChild(head);
  if (error) {
    section.appendChild(ctxEl('p', 'ctx-notice', error));
    return section;
  }
  const list = ctxEl('div', 'ctx-memory-list');
  if (rows.length > 0) section.appendChild(buildMemoryToolbar(key, list));
  if (memoryUi.draft) section.appendChild(buildMemoryDraft(key));
  if (rows.length === 0 && !memoryUi.draft) {
    section.appendChild(ctxEl('p', 'ctx-empty', overview || key === 'global'
      ? '尚無記憶。新增一則需要長期保留的資訊。'
      : '還沒有記憶。在 Telegram 這個情境裡說「記住…」，或按「新增記憶到這裡」。'));
  }
  if (rows.length > 0) {
    renderMemoryList(list, key);
    section.appendChild(list);
  }
  return section;
}
