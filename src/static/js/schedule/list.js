let schedulesList = [];
let activeScheduleFilter = '全部';
let selectedScheduleId = null;

const SCHEDULE_FILTER_NAMES = ['全部', '啟用中', '已暫停', '上次失敗', '已結束'];

function deriveScheduleStatus(s) {
  if (s.status === 'done') return '已結束';
  if (s.paused_at) return '已暫停';
  if (s.last_result === 'failed') return '上次失敗';
  return '啟用中';
}

function getScheduleTimezone() {
  if (typeof savedConfig !== 'undefined' && savedConfig?.scheduler?.timezone) {
    return savedConfig.scheduler.timezone;
  }
  return null;
}

function countScheduleFilters(schedules) {
  const counts = { '全部': schedules.length, '啟用中': 0, '已暫停': 0, '上次失敗': 0, '已結束': 0 };
  for (const s of schedules) {
    const st = deriveScheduleStatus(s);
    if (counts[st] !== undefined) counts[st]++;
  }
  return counts;
}

function renderScheduleFilters() {
  const container = el('schedule-list-filters');
  if (!container) return;
  const counts = countScheduleFilters(schedulesList);
  container.innerHTML = '';
  for (const name of SCHEDULE_FILTER_NAMES) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'schedule-filter-tab';
    btn.setAttribute('role', 'tab');
    const isSelected = activeScheduleFilter === name;
    btn.setAttribute('aria-selected', isSelected ? 'true' : 'false');
    btn.textContent = `${name} ${counts[name] || 0}`;
    btn.addEventListener('click', () => {
      if (activeScheduleFilter === name) return;
      guardScheduleUnsaved(() => {
        activeScheduleFilter = name;
        renderScheduleFilters();
        renderScheduleItems();
        // pick first matching or keep selection if in list
        const filtered = getFilteredSchedules();
        if (selectedScheduleId != null && filtered.some(s => s.id === selectedScheduleId)) {
          updateSelectedScheduleButtons();
        } else {
          selectSchedule(filtered.length ? filtered[0].id : null);
        }
      });
    });
    container.appendChild(btn);
  }
  if (el('schedule-total-count')) {
    el('schedule-total-count').textContent = `${schedulesList.length} 個`;
  }
}

function getFilteredSchedules() {
  if (activeScheduleFilter === '全部') return schedulesList;
  return schedulesList.filter(s => deriveScheduleStatus(s) === activeScheduleFilter);
}

function updateSelectedScheduleButtons() {
  const container = el('schedule-list-items');
  if (!container) return;
  for (const btn of container.querySelectorAll('.schedule-item-btn')) {
    const isCur = btn.dataset.id === String(selectedScheduleId);
    if (isCur) btn.setAttribute('aria-current', 'true');
    else btn.removeAttribute('aria-current');
  }
}

function selectSchedule(id, options = {}) {
  selectedScheduleId = id;
  updateSelectedScheduleButtons();
  renderScheduleDetail(id, options);
  if (activeTool === 'schedule') {
    writeView();
  }
}

function guardScheduleUnsaved(callback) {
  if (scheduleDetailHasUnsaved()) {
    openConfirmDialog({
      title: '放棄未儲存的變更？',
      body: '目前有未儲存的排程修改，切換後將會遺失。',
      confirmLabel: '確定',
      cancelLabel: '先不要',
      onConfirm: callback,
    });
    return;
  }
  callback();
}

function renderScheduleItems() {
  const container = el('schedule-list-items');
  const empty = el('schedule-list-empty');
  if (!container || !empty) return;
  const filtered = getFilteredSchedules();
  container.innerHTML = '';
  container.append(empty);
  if (filtered.length === 0) {
    empty.hidden = false;
    empty.textContent = `沒有「${activeScheduleFilter}」的排程。`;
    return;
  }
  empty.hidden = true;

  const tz = getScheduleTimezone();
  for (const s of filtered) {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'schedule-item schedule-item-btn';
    btn.dataset.id = String(s.id);
    if (selectedScheduleId === s.id) {
      btn.setAttribute('aria-current', 'true');
    }

    const st = deriveScheduleStatus(s);
    let stClass = 'active';
    if (st === '已暫停') stClass = 'paused';
    else if (st === '上次失敗') stClass = 'failed';
    else if (st === '已結束') stClass = 'done';

    const rule = scheduleRuleText(s);
    const isMono = s.is_recurring && rule === s.cron;
    const ruleHtml = isMono ? `<code>${escapeHtml(rule)}</code>` : escapeHtml(rule);
    const metaHtml = (s.kind === 'agent' && s.agent_type)
      ? `${ruleHtml} · ${escapeHtml(s.agent_type)}`
      : ruleHtml;

    let nextText = '—';
    if (st === '已暫停') nextText = '已暫停';
    else if (st === '已結束' || !s.next_run) nextText = '—';
    else nextText = scheduleTimeText(s.next_run, tz);

    btn.innerHTML = `
      <span class="schedule-item-title">${escapeHtml(s.title || '')}</span>
      <span class="schedule-status-badge schedule-status-${stClass}">${st}</span>
      <span class="schedule-item-meta">${metaHtml}</span>
      <span class="schedule-item-next">${escapeHtml(nextText)}</span>
    `;

    btn.addEventListener('click', () => {
      if (selectedScheduleId === s.id) {
        if (typeof drilldownOpen === 'function') drilldownOpen('schedule', btn);
        return;
      }
      guardScheduleUnsaved(() => {
        selectSchedule(s.id);
        if (typeof drilldownOpen === 'function') drilldownOpen('schedule', btn);
      });
    });

    container.appendChild(btn);
  }
}

async function refreshSchedules(options = {}) {
  const notice = el('schedule-notice');
  const nav = el('schedule-nav');
  const detail = el('schedule-detail');

  let res;
  try {
    res = await fetch('/api/schedules?status=all');
  } catch (err) {
    if (notice) { notice.hidden = false; notice.textContent = '無法載入排程'; }
    if (nav) nav.hidden = true;
    if (detail) detail.hidden = true;
    return;
  }

  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 503) {
    if (notice) { notice.hidden = false; notice.textContent = body.error || '服務未就緒，無法瀏覽排程'; }
    if (nav) nav.hidden = true;
    if (detail) detail.hidden = true;
    return;
  }
  if (!res.ok || !body.ok) {
    if (notice) { notice.hidden = false; notice.textContent = body.error || '無法載入排程'; }
    if (nav) nav.hidden = true;
    if (detail) detail.hidden = true;
    return;
  }

  if (notice) notice.hidden = true;
  if (nav) nav.hidden = false;
  if (detail) detail.hidden = false;

  schedulesList = body.schedules || [];
  renderScheduleFilters();
  renderScheduleItems();

  const filtered = getFilteredSchedules();
  // Check if current view section points to a schedule
  let targetId = selectedScheduleId;
  const view = currentView();
  if (view.tool === 'schedule' && view.section) {
    const parsed = parseInt(view.section, 10);
    if (!isNaN(parsed) && schedulesList.some(s => s.id === parsed)) {
      targetId = parsed;
    }
  }

  if (options.keepSelection && targetId != null && schedulesList.some(s => s.id === targetId)) {
    selectSchedule(targetId, options);
  } else if (targetId != null && filtered.some(s => s.id === targetId)) {
    selectSchedule(targetId, options);
  } else if (filtered.length > 0) {
    selectSchedule(filtered[0].id, options);
  } else {
    selectSchedule(null, options);
  }
}
