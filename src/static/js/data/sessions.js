function renderSessionList(sessions) {
  el('session-empty').hidden = sessions.length !== 0;
  const list = el('session-list');
  list.innerHTML = '';
  for (const row of sessions) {
    const tr = document.createElement('tr');
    const cells = [
      row.chat_id || '',
      row.thread_id || '',
      row.agent || '',
      row.project_name || '',
      row.summary || '',
      row.updated_at || '',
    ];
    for (let i = 0; i < cells.length; i++) {
      const td = document.createElement('td');
      if (i === 4) td.className = 'session-summary';
      td.textContent = cells[i];
      tr.appendChild(td);
    }
    list.appendChild(tr);
  }
}

async function refreshSessions() {
  const notice = el('session-notice');
  const res = await fetch('/api/sessions');
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 503) {
    notice.hidden = false;
    notice.textContent = body.error || '服務未就緒，無法瀏覽 session';
    el('session-table').hidden = true;
    return;
  }
  if (!res.ok || !body.ok) {
    notice.hidden = false;
    notice.textContent = body.error || '無法載入 session';
    el('session-table').hidden = true;
    return;
  }
  notice.hidden = true;
  el('session-table').hidden = false;
  renderSessionList(body.sessions || []);
}

