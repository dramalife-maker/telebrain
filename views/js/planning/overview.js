const WEEKDAYS_ZH = ['日', '一', '二', '三', '四', '五', '六'];

// 「回到今天」佔位固定；選今天時 visibility:hidden（不可聚焦、不在無障礙樹）。
function setOverviewBackTodayVisible(btn, visible) {
  if (!btn) return;
  btn.style.visibility = visible ? '' : 'hidden';
}

function renderOverviewWeekStrip() {
  const container = el('overview-week-days');
  const heading = el('overview-heading');
  const backBtn = el('overview-back-today');
  if (!container) return;

  const base = parseYmd(planningToday) || new Date();
  const selectedYmd = planningSelectedDate || planningToday;
  const selectedDate = parseYmd(selectedYmd) || base;
  const isToday = !planningSelectedDate || planningSelectedDate === planningToday;

  setOverviewBackTodayVisible(backBtn, !isToday);

  if (heading) {
    const selWeekday = WEEKDAYS_ZH[selectedDate.getDay()];
    const selMonth = selectedDate.getMonth() + 1;
    const selDay = selectedDate.getDate();
    heading.textContent = `週${selWeekday}，${selMonth} 月 ${selDay} 日`;
  }

  container.innerHTML = '';
  const days = weekDays(base);

  for (const d of days) {
    const dateStr = ymd(d);
    const w = WEEKDAYS_ZH[d.getDay()];
    const n = d.getDate();
    const isThisToday = (dateStr === planningToday);
    const isSelected = (dateStr === selectedYmd);

    const dayTodos = planningTodos.filter(t => {
      const active = !t._localStatus ? (t.status === 'open' || t.status === 'doing') : (t._localStatus === 'open' || t._localStatus === 'doing');
      return active && t.due_date === dateStr;
    });
    const daySchedules = overviewCalendarItems.filter(i => i.kind === 'schedule' && i.date === dateStr);
    const count = dayTodos.length + daySchedules.length;
    const doneCount = overviewCompletedFor(dateStr).length;
    const preview = dayTodos[0] ? todoDisplayTitle(dayTodos[0]) : (daySchedules[0] ? daySchedules[0].title : '');

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'week-day';
    btn.dataset.date = dateStr;
    btn.setAttribute('aria-label', dateStr);
    btn.setAttribute('aria-pressed', isSelected ? 'true' : 'false');

    const topSpan = document.createElement('span');
    topSpan.className = 'week-day-top';

    const labelSpan = document.createElement('span');
    labelSpan.textContent = `週${w} ${n}` + (isThisToday ? ' · 今天' : '');
    topSpan.appendChild(labelSpan);

    const counts = document.createElement('span');
    counts.className = 'week-day-counts';
    if (count > 0) {
      const countSpan = document.createElement('span');
      countSpan.textContent = String(count);
      counts.appendChild(countSpan);
    }
    if (doneCount > 0) {
      const doneSpan = document.createElement('span');
      doneSpan.className = 'week-day-done';
      doneSpan.textContent = '✓ ' + doneCount;
      counts.appendChild(doneSpan);
    }
    if (counts.childNodes.length) topSpan.appendChild(counts);
    btn.appendChild(topSpan);

    const prevSpan = document.createElement('span');
    prevSpan.className = 'week-day-preview';
    prevSpan.textContent = preview || '';
    btn.appendChild(prevSpan);

    btn.addEventListener('click', () => {
      selectOverviewDate(dateStr);
    });

    container.appendChild(btn);
  }
}

let overviewUndatedExpanded = false;
let overviewCompletedExpanded = false;
let overviewCompletedExpandedDate = null;

function overviewCompletedFor(dateStr) {
  return (typeof overviewCompletedTodos !== 'undefined' ? overviewCompletedTodos : []).filter(todo => {
    const status = todo._localStatus || todo.status;
    return status === 'done' && todo.completed_date === dateStr;
  });
}

function overviewClockTime() {
  const zone = (typeof planningTimezone === 'string' && planningTimezone) || TAIWAN_TIMEZONE;
  try {
    const parts = new Intl.DateTimeFormat('en-GB', {
      timeZone: zone,
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23',
    }).formatToParts(new Date());
    const hour = parts.find(part => part.type === 'hour');
    const minute = parts.find(part => part.type === 'minute');
    if (!hour || !minute) return '';
    return hour.value + ':' + minute.value;
  } catch (_) {
    return '';
  }
}

function rememberOverviewCompleted(todo) {
  const stamped = Object.assign({}, todo, {
    status: 'done',
    _localStatus: 'done',
    completed_date: planningToday,
    completed_time: todo.completed_time || overviewClockTime(),
  });
  overviewCompletedTodos = [stamped].concat(
    (overviewCompletedTodos || []).filter(item => item.id !== todo.id)
  );
}

function forgetOverviewCompleted(id) {
  overviewCompletedTodos = (overviewCompletedTodos || []).filter(item => item.id !== id);
}

function renderOverviewTodoRow(todo, opts = {}) {
  const row = document.createElement('div');
  row.className = 'todo-row';
  row.dataset.id = String(todo.id);
  const curStatus = todo._localStatus || todo.status || 'open';
  if (curStatus === 'done') row.classList.add('is-done');
  if (curStatus === 'cancelled') row.classList.add('is-cancelled');
  if (opts.isOverdue) row.classList.add('is-overdue');

  const checkbox = document.createElement('input');
  checkbox.type = 'checkbox';
  checkbox.className = 'todo-checkbox';
  checkbox.id = 'overview-todo-' + todo.id;
  checkbox.checked = (curStatus === 'done');
  checkbox.addEventListener('change', async () => {
    const prevStatus = todo._localStatus || todo.status || 'open';
    const nextStatus = checkbox.checked ? 'done' : 'open';
    try {
      await patchTodoStatus(todo.id, nextStatus);
      todo._localStatus = nextStatus;
      todo.status = nextStatus;
      if (nextStatus === 'done') rememberOverviewCompleted(todo);
      else forgetOverviewCompleted(todo.id);
      clearPlanningError(el('overview-todos-error'));
      renderOverviewTodos();
      renderOverviewWeekStrip();
      if (nextStatus === 'done') {
        showTodoToast(`已完成「${todoDisplayTitle(todo)}」`, async () => {
          await patchTodoStatus(todo.id, prevStatus);
          todo._localStatus = prevStatus;
          todo.status = prevStatus;
          forgetOverviewCompleted(todo.id);
          renderOverviewTodos();
          renderOverviewWeekStrip();
        });
      }
    } catch (err) {
      checkbox.checked = !checkbox.checked;
      showPlanningError(el('overview-todos-error'), err.message || '更新失敗');
    }
  });
  row.appendChild(checkbox);

  const main = document.createElement('div');
  main.className = 'todo-main';

  if (curStatus === 'doing') {
    const sym = document.createElement('span');
    sym.className = 'todo-status-symbol';
    sym.textContent = '◐';
    main.appendChild(sym);
  }

  appendTodoRowDetails(main, todo);

  if (opts.isOverdue && todo.due_date) {
    const dateSpan = document.createElement('span');
    dateSpan.className = 'todo-date overdue';
    dateSpan.textContent = todo.due_date;
    main.appendChild(dateSpan);
  } else if (!todo.due_date && todo.due_at) {
    const rawSpan = document.createElement('span');
    rawSpan.className = 'todo-raw-due';
    rawSpan.textContent = String(todo.due_at);
    main.appendChild(rawSpan);
  }

  row.appendChild(main);

  const cancelBtn = document.createElement('button');
  cancelBtn.type = 'button';
  cancelBtn.className = 'secondary small danger todo-cancel-btn';
  cancelBtn.textContent = '取消';
  cancelBtn.addEventListener('click', async () => {
    const prevStatus = todo._localStatus || todo.status || 'open';
    try {
      await patchTodoStatus(todo.id, 'cancelled');
      todo._localStatus = 'cancelled';
      clearPlanningError(el('overview-todos-error'));
      renderOverviewTodos();
      renderOverviewWeekStrip();
      showTodoToast(`已取消「${todoDisplayTitle(todo)}」`, async () => {
        await patchTodoStatus(todo.id, prevStatus);
        todo._localStatus = prevStatus;
        renderOverviewTodos();
        renderOverviewWeekStrip();
      });
    } catch (err) {
      showPlanningError(el('overview-todos-error'), err.message || '取消失敗');
    }
  });
  row.appendChild(cancelBtn);

  return row;
}

function renderOverviewCompletedRow(todo) {
  const row = document.createElement('div');
  row.className = 'todo-row is-done overview-completed-row';
  row.dataset.id = String(todo.id);

  const checkbox = document.createElement('input');
  checkbox.type = 'checkbox';
  checkbox.className = 'todo-checkbox';
  checkbox.id = 'overview-completed-todo-' + todo.id;
  checkbox.checked = true;
  checkbox.addEventListener('change', async () => {
    if (checkbox.checked) return;
    try {
      await patchTodoStatus(todo.id, 'open');
      todo._localStatus = 'open';
      todo.status = 'open';
      forgetOverviewCompleted(todo.id);
      const existing = planningTodos.find(item => item.id === todo.id);
      if (existing) {
        existing._localStatus = 'open';
        existing.status = 'open';
      } else {
        planningTodos.push(todo);
      }
      clearPlanningError(el('overview-todos-error'));
      renderOverviewTodos();
      renderOverviewWeekStrip();
    } catch (err) {
      checkbox.checked = true;
      showPlanningError(el('overview-todos-error'), err.message || '更新失敗');
    }
  });
  row.appendChild(checkbox);

  const main = document.createElement('div');
  main.className = 'todo-main';
  appendTodoRowDetails(main, todo);
  if (todo.completed_time) {
    const time = document.createElement('span');
    time.className = 'overview-completed-time';
    time.textContent = String(todo.completed_time);
    main.appendChild(time);
  }
  row.appendChild(main);
  return row;
}

function renderOverviewTodos() {
  const back = el('overview-back-today');
  const viewingToday = !planningSelectedDate || planningSelectedDate === planningToday;
  setOverviewBackTodayVisible(back, !viewingToday);

  const selDate = planningSelectedDate || planningToday;
  const base = parseYmd(planningToday) || new Date();
  const selObj = parseYmd(selDate) || base;
  const dayLabelText = viewingToday ? '今天' : ('週' + WEEKDAYS_ZH[selObj.getDay()] + ' ' + (selObj.getMonth() + 1) + '/' + selObj.getDate());

  const undatedToggle = el('overview-undated-toggle');
  if (undatedToggle && !undatedToggle._wired) {
    undatedToggle._wired = true;
    undatedToggle.addEventListener('click', () => {
      overviewUndatedExpanded = !overviewUndatedExpanded;
      renderOverviewTodos();
    });
  }

  const inlineInput = el('overview-inline-add');
  if (inlineInput) {
    inlineInput.placeholder = `＋ 新增到${dayLabelText}，按 Enter`;
    if (!inlineInput._wired) {
      inlineInput._wired = true;
      inlineInput.addEventListener('keydown', async (e) => {
        if (e.key === 'Enter') {
          e.preventDefault();
          const title = inlineInput.value.trim();
          if (!title || inlineInput.disabled) return;
          const due_at = planningSelectedDate || planningToday;
          inlineInput.disabled = true;
          try {
            const res = await fetch('/api/todos', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ title, due_at }),
            });
            let body = {};
            try { body = await res.json(); } catch (_) {}
            if (!res.ok || !body.ok) throw new Error(body.error || '新增失敗');
            inlineInput.value = '';
            clearPlanningError(el('overview-todos-error'));
            await refreshOverviewPlanning();
            showTodoToast(`已新增「${title}」`, async () => {
              if (body.id) {
                await patchTodoStatus(body.id, 'cancelled');
                await refreshOverviewPlanning();
              }
            });
          } catch (err) {
            showPlanningError(el('overview-todos-error'), err.message || '新增失敗');
          } finally {
            inlineInput.disabled = false;
          }
        }
      });
    }
  }

  const isActive = (t) => {
    const s = t._localStatus || t.status || 'open';
    return s === 'open' || s === 'doing';
  };

  const overdue = [];
  const dayTodos = [];
  const undated = [];

  for (const todo of planningTodos) {
    if (!isActive(todo)) continue;
    if (viewingToday && todo.due_date && planningToday && todo.due_date < planningToday) {
      overdue.push(todo);
    } else if (todo.due_date === selDate) {
      dayTodos.push(todo);
    } else if (!todo.due_date) {
      undated.push(todo);
    }
  }

  const schedules = overviewCalendarItems.filter(i => i.kind === 'schedule' && i.date === selDate);

  const restoreFocus = keepTodoRowFocus(['overview-day-list', 'overview-overdue-list', 'overview-undated-list', 'overview-completed-list']);
  const overdueCol = el('overview-col-overdue');
  const overdueList = el('overview-overdue-list');
  const overdueCount = el('overview-overdue-count');
  if (overdueList) overdueList.innerHTML = '';
  if (overdueCol) {
    if (viewingToday && overdue.length > 0) {
      overdueCol.hidden = false;
      if (overdueCount) overdueCount.textContent = String(overdue.length);
      if (overdueList) {
        for (const todo of overdue) {
          overdueList.appendChild(renderOverviewTodoRow(todo, { isOverdue: true }));
        }
      }
    } else {
      overdueCol.hidden = true;
    }
  }

  const dayTitle = el('overview-day-title');
  const daySchedules = el('overview-day-schedules');
  const dayList = el('overview-day-list');
  const dayEmpty = el('overview-day-empty');

  if (dayTitle) {
    dayTitle.innerHTML = `${dayLabelText}<span>${dayTodos.length + schedules.length}</span>`;
  }
  if (daySchedules) {
    daySchedules.innerHTML = '';
    for (const s of schedules) {
      const item = document.createElement('a');
      item.href = '#';
      item.className = 'overview-schedule-item';
      item.dataset.scheduleId = String(s.id);
      const timeSpan = document.createElement('span');
      timeSpan.className = 'overview-schedule-time';
      timeSpan.textContent = s.time || '';
      item.appendChild(timeSpan);
      const titleSpan = document.createElement('span');
      titleSpan.className = 'overview-schedule-title';
      titleSpan.textContent = s.title || '';
      item.appendChild(titleSpan);
      item.addEventListener('click', (e) => {
        e.preventDefault();
        openScheduleDetail(s.id);
      });
      daySchedules.appendChild(item);
    }
  }
  if (dayList) {
    dayList.innerHTML = '';
    for (const todo of dayTodos) {
      dayList.appendChild(renderOverviewTodoRow(todo, { isOverdue: !!todo.due_date && todo.due_date < planningToday }));
    }
  }
  const completedForDay = overviewCompletedFor(selDate);
  if (overviewCompletedExpandedDate !== selDate) {
    overviewCompletedExpandedDate = selDate;
    overviewCompletedExpanded = false;
  }
  const completedBox = el('overview-completed');
  const completedToggle = el('overview-completed-toggle');
  const completedList = el('overview-completed-list');
  if (completedToggle && !completedToggle._wired) {
    completedToggle._wired = true;
    completedToggle.addEventListener('click', () => {
      overviewCompletedExpanded = !overviewCompletedExpanded;
      renderOverviewTodos();
    });
  }
  if (completedBox) completedBox.hidden = completedForDay.length === 0;
  if (completedToggle) {
    completedToggle.setAttribute('aria-expanded', overviewCompletedExpanded ? 'true' : 'false');
    completedToggle.replaceChildren();
    const label = document.createElement('span');
    label.textContent = '已完成 ' + completedForDay.length;
    const arrow = document.createElement('span');
    arrow.id = 'overview-completed-arrow';
    arrow.textContent = overviewCompletedExpanded ? '▾' : '▸';
    completedToggle.append(label, arrow);
  }
  if (completedList) {
    completedList.hidden = !overviewCompletedExpanded;
    completedList.replaceChildren();
    if (overviewCompletedExpanded) {
      for (const todo of completedForDay) completedList.appendChild(renderOverviewCompletedRow(todo));
    }
  }

  if (dayEmpty) {
    dayEmpty.hidden = (dayTodos.length > 0 || schedules.length > 0 || completedForDay.length > 0);
  }

  const undatedCount = el('overview-undated-count');
  const undatedArrow = el('overview-undated-arrow');
  const undatedPreview = el('overview-undated-preview');
  const undatedList = el('overview-undated-list');

  if (undatedCount) undatedCount.textContent = String(undated.length);
  if (undatedToggle) {
    undatedToggle.hidden = !planningToday;
    undatedToggle.setAttribute('aria-expanded', overviewUndatedExpanded ? 'true' : 'false');
  }
  if (undatedArrow) undatedArrow.textContent = overviewUndatedExpanded ? '▾' : '▸';

  if (undatedPreview) {
    if (overviewUndatedExpanded || undated.length === 0) {
      undatedPreview.hidden = true;
      undatedPreview.textContent = '';
    } else {
      undatedPreview.hidden = false;
      const peek = undated.slice(0, 3).map(t => todoDisplayTitle(t)).join('、') + (undated.length > 3 ? '…' : '');
      undatedPreview.textContent = peek;
    }
  }
  if (undatedList) {
    undatedList.hidden = !overviewUndatedExpanded;
    undatedList.innerHTML = '';
    if (overviewUndatedExpanded) {
      for (const todo of undated) {
        undatedList.appendChild(renderOverviewTodoRow(todo, { isOverdue: false }));
      }
    }
  }

  restoreFocus();
  syncAddTodoDefaults();
  updateOverviewInboxEntry();
}

let cachedOverviewInboxData = null;

function updateOverviewInboxEntry(data) {
  if (data !== undefined) {
    cachedOverviewInboxData = data;
  }
  const section = el('overview-inbox-section');
  if (!section) return;

  const current = cachedOverviewInboxData;
  if (!current) {
    section.hidden = true;
    return;
  }

  const errEl = el('overview-inbox-error');
  const summaryEl = el('overview-inbox-summary');
  const linkEl = el('overview-inbox-link');

  if (current.error) {
    section.hidden = false;
    if (errEl) {
      errEl.textContent = '無法載入收件匣';
      errEl.hidden = false;
    }
    if (summaryEl) {
      summaryEl.textContent = '';
      summaryEl.hidden = true;
    }
    if (linkEl) {
      linkEl.hidden = true;
    }
    return;
  }

  if (current.enabled === false) {
    section.hidden = true;
    return;
  }

  section.hidden = false;
  if (errEl) {
    errEl.hidden = true;
    errEl.textContent = '';
  }

  const pendingCount = Number(current.pending_count || 0);

  if (linkEl) {
    linkEl.textContent = `${pendingCount} →`;
    linkEl.hidden = false;
  }

  if (summaryEl) {
    summaryEl.hidden = false;
    if (pendingCount === 0) {
      summaryEl.textContent = '都處理完了';
    } else {
      const candidates = Array.isArray(current.candidates) ? current.candidates : [];
      const advice = Array.isArray(current.advice) ? current.advice : [];
      const n = candidates.filter(c => !c.expired).length;
      const m = advice.filter(a => !a.expired).length;
      summaryEl.textContent = `${n} 個待確認 · ${m} 則建議`;
    }
  }
}

window.updateOverviewInboxEntry = updateOverviewInboxEntry;

function renderFollowups(followups) {
  const root = el('overview-followup-list');
  root.innerHTML = '';
  if (!followups.length) {
    const empty = document.createElement('p');
    empty.className = 'empty-state';
    empty.textContent = '目前沒有進行中的 agent 工作。';
    root.appendChild(empty);
    return;
  }
  for (const row of followups) {
    const wrap = document.createElement('div');
    wrap.className = 'followup-row';
    const title = document.createElement('p');
    title.textContent = row.title || '';
    wrap.appendChild(title);
    const meta = document.createElement('p');
    meta.className = 'todo-meta';
    meta.textContent = '下次 ' + (row.next_run || '—') + ' · 已嘗試 ' + (row.attempt_count || 0) + ' 次';
    wrap.appendChild(meta);
    root.appendChild(wrap);
  }
}

