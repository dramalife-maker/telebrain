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

function setMemoryUnavailable(message) {
  el('memory-notice').hidden = false;
  el('memory-notice').textContent = message || '服務未就緒，無法管理記憶';
  el('memory-editor').hidden = true;
}

function setMemoryAvailable() {
  el('memory-notice').hidden = true;
  el('memory-notice').textContent = '';
  el('memory-editor').hidden = false;
}

function renderMemoryList(memories) {
  el('memory-list-empty').hidden = memories.length !== 0;
  const list = el('memory-list');
  list.innerHTML = '';
  for (const row of memories) {
    const wrap = document.createElement('div');
    wrap.className = 'item-row memory-row';
    wrap.dataset.id = String(row.id);
    wrap.innerHTML =
      '<div class="item-head">' +
        '<span class="memory-meta"></span>' +
        '<span class="item-actions">' +
          '<button type="button" class="secondary small" data-act="save">儲存</button>' +
          '<button type="button" class="secondary small danger" data-act="delete">刪除</button>' +
        '</span>' +
      '</div>' +
      '<textarea data-act="content" aria-label="記憶內容"></textarea>';
    wrap.querySelector('.memory-meta').textContent = '#' + row.id + ' · ' + memoryScopeLabel(row);
    wrap.querySelector('textarea').value = row.content || '';
    list.appendChild(wrap);
  }
}

async function refreshMemories() {
  const res = await fetch('/api/memories');
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 503) {
    setMemoryUnavailable(body.error || '服務未就緒，無法管理記憶');
    return;
  }
  if (!res.ok || !body.ok) {
    setMemoryUnavailable(body.error || '無法載入記憶');
    return;
  }
  setMemoryAvailable();
  renderMemoryList(body.memories || []);
}

function syncMemoryScopeInputs() {
  const global = el('memory-new-global').checked;
  el('memory-new-chat').disabled = global;
  el('memory-new-thread').disabled = global;
}

async function addMemory() {
  const err = el('memory-form-error');
  err.hidden = true;
  err.textContent = '';
  const content = el('memory-new-content').value;
  const body = { content };
  if (!el('memory-new-global').checked) {
    body.chat_id = el('memory-new-chat').value.trim();
    if (!body.chat_id) {
      err.textContent = '非全域時請填 chat_id';
      err.hidden = false;
      return;
    }
    const thread = el('memory-new-thread').value.trim();
    if (thread) body.message_thread_id = thread;
  }
  const res = await fetch('/api/memories', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(body),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    err.textContent = json.error || '新增失敗';
    err.hidden = false;
    return;
  }
  el('memory-new-content').value = '';
  await refreshMemories();
}

async function saveMemory(id, content) {
  const res = await fetch('/api/memories/' + id, {
    method: 'PUT',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ content }),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    alert(json.error || '儲存失敗');
    return;
  }
  await refreshMemories();
}

async function deleteMemory(id, content) {
  const preview = content.trim().slice(0, 40);
  if (!confirm('確定刪除記憶 #' + id + (preview ? '「' + preview + '」' : '') + '？')) return;
  const res = await fetch('/api/memories/' + id, { method: 'DELETE' });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    alert(json.error || '刪除失敗');
    return;
  }
  await refreshMemories();
}

el('memory-new-global').addEventListener('change', syncMemoryScopeInputs);
el('memory-add').addEventListener('click', () => addMemory());
el('memory-list').addEventListener('click', (ev) => {
  const btn = ev.target.closest('[data-act]');
  if (!btn || btn.tagName !== 'BUTTON') return;
  const row = btn.closest('.memory-row');
  if (!row) return;
  const id = Number(row.dataset.id);
  if (btn.getAttribute('data-act') === 'save') {
    saveMemory(id, row.querySelector('textarea').value);
  } else if (btn.getAttribute('data-act') === 'delete') {
    deleteMemory(id, row.querySelector('textarea').value);
  }
});
syncMemoryScopeInputs();
