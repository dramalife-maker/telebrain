const MEMORY_UNAVAILABLE = '服務未就緒，無法管理記憶';
let memoryUi = { key: null, editingId: null, draft: false };

function resetMemoryUi() {
  memoryUi = { key: null, editingId: null, draft: false };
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

async function reloadMemories(focusSelector) {
  await loadContextResource('memories', false);
  renderContextPage();
  if (focusSelector) {
    const target = document.querySelector(focusSelector);
    if (target) target.focus();
  }
}

function buildMemoryEditor(initial, placeholder) {
  const input = ctxEl('textarea', 'ctx-memory-input');
  input.rows = 4;
  input.value = initial;
  input.placeholder = placeholder || '';
  input.setAttribute('aria-label', '記憶內容');
  return input;
}

function buildMemoryDraft(key) {
  const box = ctxEl('div', 'ctx-memory ctx-memory-draft');
  const input = buildMemoryEditor('', '');
  setNamedAttribute(input, 'placeholder', '寫下{assistant}在這個情境要記得的事');
  input.setAttribute('aria-label', '新增記憶內容');
  box.appendChild(input);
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
  const actions = ctxEl('div', 'ctx-editor-actions');
  const cancel = ctxButton('取消', 'secondary ctx-cancel', { icon: 'x', tone: 'danger', withText: true });
  const save = ctxButton('儲存', 'ctx-save', { icon: 'save', withText: true });
  actions.append(cancel, save);
  box.appendChild(actions);
  cancel.addEventListener('click', () => {
    memoryUi.draft = false;
    renderContextDetail();
    const add = el('context-memory-add');
    if (add) add.focus();
  });
  save.addEventListener('click', async () => {
    const body = { content: input.value };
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

function buildMemoryCard(row, key) {
  const editing = memoryUi.editingId === row.id;
  const card = ctxEl('div', 'ctx-memory');
  card.dataset.id = String(row.id);
  if (editing) {
    card.classList.add('ctx-memory-editing');
    const input = buildMemoryEditor(row.content || '');
    card.appendChild(input);
    const actions = ctxEl('div', 'ctx-editor-actions');
    const cancel = ctxButton('取消', 'secondary ctx-cancel', { icon: 'x', tone: 'danger', withText: true });
    const save = ctxButton('儲存', 'ctx-save', { icon: 'save', withText: true });
    actions.append(cancel, save);
    card.appendChild(actions);
    cancel.addEventListener('click', () => {
      memoryUi.editingId = null;
      renderContextDetail();
      const edit = document.querySelector('.ctx-memory[data-id="' + row.id + '"] .ctx-memory-edit');
      if (edit) edit.focus();
    });
    save.addEventListener('click', async () => {
      ctxSetError(card, '');
      save.disabled = true;
      try {
        await ctxSend('/api/memories/' + row.id, 'PUT', { content: input.value }, '儲存失敗');
      } catch (err) {
        save.disabled = false;
        ctxSetError(card, err.message);
        return;
      }
      memoryUi.editingId = null;
      await reloadMemories('.ctx-memory[data-id="' + row.id + '"] .ctx-memory-edit');
    });
    return card;
  }
  const main = ctxEl('div', 'ctx-memory-main');
  main.appendChild(ctxEl('p', 'ctx-memory-body', row.content || ''));
  const actions = ctxEl('div', 'ctx-memory-actions');
  const edit = ctxButton('編輯', 'ctx-memory-edit', { icon: 'pencil' });
  const remove = ctxButton('刪除這則記憶', 'ctx-memory-delete', { icon: 'trash', tone: 'danger' });
  remove.dataset.tipAlign = 'end';
  actions.append(edit, remove);
  main.appendChild(actions);
  card.appendChild(main);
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
  if (meta.childNodes.length) card.appendChild(meta);
  edit.addEventListener('click', () => {
    memoryUi.editingId = row.id;
    renderContextDetail();
    const input = document.querySelector('.ctx-memory[data-id="' + row.id + '"] .ctx-memory-input');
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
  if (memoryUi.key !== key) memoryUi = { key, editingId: null, draft: false };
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
  if (memoryUi.draft) section.appendChild(buildMemoryDraft(key));
  if (rows.length === 0 && !memoryUi.draft) {
    section.appendChild(ctxEl('p', 'ctx-empty', overview || key === 'global'
      ? '尚無記憶。新增一則需要長期保留的資訊。'
      : '還沒有記憶。在 Telegram 這個情境裡說「記住…」，或按「新增記憶到這裡」。'));
  }
  for (const row of rows) section.appendChild(buildMemoryCard(row, key));
  return section;
}
