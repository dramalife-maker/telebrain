function renderOverviewTodos() {
  const root = el('overview-todo-groups');
  root.innerHTML = '';
  const heading = el('overview-list-heading');
  const back = el('overview-back-today');
  const viewingToday = !planningSelectedDate || planningSelectedDate === planningToday;
  back.hidden = viewingToday;
  if (viewingToday) {
    heading.textContent = '今日清單';
    const overdue = [];
    const today = [];
    const undated = [];
    for (const todo of planningTodos) {
      if (todo._localStatus && todo._localStatus !== 'open') {
        if (todo.due_date && planningToday && todo.due_date < planningToday) overdue.push(todo);
        else if (todo.due_date === planningToday) today.push(todo);
        else if (!todo.due_date) undated.push(todo);
        else continue;
      } else if (!todo.due_date) undated.push(todo);
      else if (planningToday && todo.due_date < planningToday) overdue.push(todo);
      else if (todo.due_date === planningToday) today.push(todo);
    }
    if (!overdue.length && !today.length) {
      const empty = document.createElement('p');
      empty.className = 'empty-state';
      empty.textContent = '今天沒有到期的待辦。';
      root.appendChild(empty);
    }
    for (const [title, rows, collapsible] of [
      ['逾期', overdue, false],
      ['今天', today, false],
      ['未排日期（' + undated.length + '）', undated, true],
    ]) {
      if (!rows.length && collapsible) {
        const details = document.createElement('details');
        details.className = 'todo-group';
        const summary = document.createElement('summary');
        summary.textContent = title;
        details.appendChild(summary);
        root.appendChild(details);
        continue;
      }
      if (!rows.length) continue;
      if (collapsible) {
        const details = document.createElement('details');
        details.className = 'todo-group';
        const summary = document.createElement('summary');
        summary.textContent = title;
        details.appendChild(summary);
        for (const todo of rows) details.appendChild(renderTodoRow(todo, { errorEl: el('overview-todos-error') }));
        root.appendChild(details);
      } else {
        const group = document.createElement('div');
        group.className = 'todo-group';
        const label = document.createElement('p');
        label.className = 'todo-group-title';
        label.textContent = title;
        group.appendChild(label);
        for (const todo of rows) group.appendChild(renderTodoRow(todo, { errorEl: el('overview-todos-error') }));
        root.appendChild(group);
      }
    }
  } else {
    heading.textContent = planningSelectedDate + ' 的項目';
    const dayTodos = planningTodos.filter(t => t.due_date === planningSelectedDate);
    const daySchedules = planningCalendarItems.filter(i => i.kind === 'schedule' && i.date === planningSelectedDate);
    if (!dayTodos.length && !daySchedules.length) {
      const empty = document.createElement('p');
      empty.className = 'empty-state';
      empty.textContent = '這天沒有項目。';
      root.appendChild(empty);
    }
    for (const todo of dayTodos) root.appendChild(renderTodoRow(todo, { errorEl: el('overview-todos-error') }));
    for (const item of daySchedules) {
      const row = document.createElement('div');
      row.className = 'todo-row';
      const main = document.createElement('div');
      main.className = 'todo-main';
      const content = document.createElement('p');
      content.className = 'todo-content';
      content.textContent = item.title || '';
      main.appendChild(content);
      const meta = document.createElement('p');
      meta.className = 'todo-meta';
      meta.textContent = (item.time ? item.time + ' · ' : '') + '排程';
      main.appendChild(meta);
      row.appendChild(main);
      const actions = document.createElement('span');
      actions.className = 'item-actions';
      const openBtn = document.createElement('button');
      openBtn.type = 'button';
      openBtn.className = 'secondary small';
      openBtn.textContent = '開啟';
      openBtn.addEventListener('click', () => openScheduleDrawer(item.id));
      actions.appendChild(openBtn);
      row.appendChild(actions);
      root.appendChild(row);
    }
  }
  syncAddTodoDefaults();
}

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

