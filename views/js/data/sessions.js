const sessionColumns = ['Chat', 'Thread', 'Agent', '摘要', '更新時間'];

function contextSessions(key) {
  if (key === 'sessions') return contextStore.sessions;
  return contextStore.sessions.filter(row => String(row.chat_id) === key.slice(5));
}

// SQLite 的 updated_at 為 UTC `YYYY-MM-DD HH:MM:SS`；以瀏覽器時區顯示 `YYYY-MM-DD HH:mm`。
function formatSessionTime(text) {
  const value = String(text || '').trim();
  if (!value) return '—';
  const hasZone = /(?:Z|[+-]\d{2}:?\d{2})$/i.test(value);
  const date = new Date(hasZone ? value : value.replace(' ', 'T') + 'Z');
  if (Number.isNaN(date.getTime())) return value;
  const pad = number => String(number).padStart(2, '0');
  return date.getFullYear() + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate()) + ' ' + pad(date.getHours()) + ':' + pad(date.getMinutes());
}

function buildSessionRow(row) {
  const tr = document.createElement('tr');
  const cells = [
    [contextChatName(row.chat_id), 'ctx-cell-chat'],
    [row.thread_id || '—', 'ctx-mono'],
    [row.agent || '—', ''],
    [row.summary || '', 'ctx-cell-summary'],
    [formatSessionTime(row.updated_at), 'ctx-cell-time'],
  ];
  for (const [text, className] of cells) tr.appendChild(makeEl('td', className, text));
  return tr;
}

function buildSessionSection(key) {
  const section = makeEl('section', 'ctx-section');
  section.id = 'context-sessions';
  section.setAttribute('aria-label', '對話紀錄');
  const overview = key === 'sessions';
  const rows = contextSessions(key);
  const error = contextStore.errors.sessions;
  const title = makeEl('h3', 'ctx-section-title', overview ? '全部對話' : '相關對話紀錄');
  title.append(makeEl('span', 'ctx-count', String(rows.length)), makeEl('span', 'ctx-readonly', '唯讀'));
  section.appendChild(title);
  if (error) {
    section.appendChild(makeEl('p', 'ctx-notice', error));
    return section;
  }
  if (rows.length === 0) {
    section.appendChild(makeEl('p', 'ctx-empty', overview
      ? '尚無對話紀錄。從 Telegram 開始對話後，摘要會出現在這裡。'
      : '這裡還沒有對話紀錄。'));
    return section;
  }
  const wrap = makeEl('div', 'ctx-table-wrap');
  wrap.setAttribute('role', 'region');
  wrap.setAttribute('aria-label', '對話紀錄清單');
  wrap.tabIndex = 0;
  const table = document.createElement('table');
  const headRow = document.createElement('tr');
  for (const name of sessionColumns) {
    const th = makeEl('th', null, name);
    th.scope = 'col';
    headRow.appendChild(th);
  }
  const thead = document.createElement('thead');
  thead.appendChild(headRow);
  const tbody = document.createElement('tbody');
  for (const row of rows) tbody.appendChild(buildSessionRow(row));
  table.append(thead, tbody);
  wrap.appendChild(table);
  section.appendChild(wrap);
  return section;
}
