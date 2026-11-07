function renderScheduleList(schedules) {
  el('schedule-empty').hidden = schedules.length !== 0;
  const list = el('schedule-list');
  list.innerHTML = '';
  for (const row of schedules) {
    const tr = document.createElement('tr');
    const agent = row.agent_type ? row.agent_type + (row.agent_model ? ' (' + row.agent_model + ')' : '') : '';
    const cells = [
      row.id ?? '',
      row.title || '',
      row.next_run || '',
      row.cron || '',
      row.status || '',
      agent,
      row.project_name || '',
    ];
    for (const value of cells) {
      const td = document.createElement('td');
      td.textContent = value;
      tr.appendChild(td);
    }
    const actionsTd = document.createElement('td');
    const detailBtn = document.createElement('button');
    detailBtn.type = 'button';
    detailBtn.className = 'secondary small';
    detailBtn.dataset.scheduleId = String(row.id);
    detailBtn.textContent = '詳情';
    detailBtn.onclick = () => openScheduleDrawer(row.id);
    actionsTd.appendChild(detailBtn);
    tr.appendChild(actionsTd);
    list.appendChild(tr);
  }
}

async function refreshSchedules() {
  const notice = el('schedule-notice');
  const status = el('schedule-status-filter').value;
  const res = await fetch('/api/schedules?status=' + encodeURIComponent(status));
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 503) {
    notice.hidden = false;
    notice.textContent = body.error || '服務未就緒，無法瀏覽排程';
    el('schedule-table').hidden = true;
    return;
  }
  if (!res.ok || !body.ok) {
    notice.hidden = false;
    notice.textContent = body.error || '無法載入排程';
    el('schedule-table').hidden = true;
    return;
  }
  notice.hidden = true;
  el('schedule-table').hidden = false;
  renderScheduleList(body.schedules || []);
}

el('schedule-status-filter').addEventListener('change', () => refreshSchedules());
