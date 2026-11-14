let planningToday = null;
let planningSelectedDate = null;
let planningMonth = null;
let planningTodos = [];
let planningCalendarItems = [];
let overviewCalendarItems = [];
let planningExternalDestination = null;
let planningSkipped = 0;

async function patchTodoStatus(id, status) {
  const res = await fetch('/api/todos/' + encodeURIComponent(id), {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ status }),
  });
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) throw new Error(body.error || '更新失敗');
}

function showPlanningError(node, message) {
  if (!node) return;
  node.hidden = false;
  node.textContent = message || '操作失敗';
}
function clearPlanningError(node) {
  if (!node) return;
  node.hidden = true;
  node.textContent = '';
}

if (el('overview-back-today')) {
  el('overview-back-today').addEventListener('click', () => {
    selectOverviewDate(planningToday);
  });
}
el('calendar-prev').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), -1);
  await refreshCalendarTool();
});
el('calendar-next').addEventListener('click', async () => {
  planningMonth = shiftMonth(planningMonth || new Date(), 1);
  await refreshCalendarTool();
});
el('calendar-today').addEventListener('click', async () => {
  const base = parseYmd(planningToday) || new Date();
  planningMonth = new Date(base.getFullYear(), base.getMonth(), 1);
  planningSelectedDate = planningToday;
  await refreshCalendarTool();
});

// ---- 快速新增 (Quick Add) ----
let qaChosenDate = undefined;
let qaSubmitting = false;

function getTomorrowDateString() {
  const base = parseYmd(planningToday) || new Date();
  const d = new Date(base.getFullYear(), base.getMonth(), base.getDate() + 1);
  return ymd(d);
}

function updateQuickAddDates() {
  const container = el('qa-dates');
  if (!container) return;
  container.innerHTML = '';

  const todayStr = planningToday || ymd(new Date());
  const tomorrowStr = getTomorrowDateString();
  const selectedStr = planningSelectedDate;

  const opts = [
    [todayStr, '今天'],
    [tomorrowStr, '明天'],
  ];

  if (selectedStr && selectedStr !== todayStr && selectedStr !== tomorrowStr) {
    const parts = selectedStr.split('-');
    const label = (parts.length === 3 ? parseInt(parts[1], 10) + '/' + parseInt(parts[2], 10) : selectedStr);
    opts.push([selectedStr, label]);
  }
  opts.push(['', '沒有日期']);

  if (qaChosenDate === undefined) {
    if (selectedStr) {
      qaChosenDate = selectedStr;
    } else {
      qaChosenDate = todayStr;
    }
  }

  const hasChoice = opts.some(([val]) => val === qaChosenDate);
  if (!hasChoice) {
    qaChosenDate = selectedStr || todayStr;
  }

  for (const [val, label] of opts) {
    const btn = document.createElement('button');
    btn.type = 'button';
    const checked = qaChosenDate === val;
    btn.className = 'qa-date-btn' + (checked ? ' selected' : '');
    btn.dataset.date = val;
    btn.setAttribute('role', 'radio');
    btn.setAttribute('aria-checked', checked ? 'true' : 'false');
    btn.textContent = label;
    btn.addEventListener('click', () => {
      qaChosenDate = val;
      updateQuickAddDates();
    });
    container.appendChild(btn);
  }
}

function openQuickAdd() {
  const card = el('quick-add-card');
  const btn = el('quick-add-btn');
  const textarea = el('qa-content');
  if (!card || !btn) return;
  card.hidden = false;
  btn.setAttribute('aria-expanded', 'true');
  updateQuickAddDates();
  if (textarea) {
    textarea.focus();
    updateQaSubmitState();
  }
  const smooth = window.matchMedia('(prefers-reduced-motion: no-preference)').matches;
  card.scrollIntoView({ block: 'nearest', behavior: smooth ? 'smooth' : 'auto' });
}

function closeQuickAdd() {
  const card = el('quick-add-card');
  const btn = el('quick-add-btn');
  if (!card || !btn) return;
  card.hidden = true;
  btn.setAttribute('aria-expanded', 'false');
  btn.focus();
}

function toggleQuickAdd() {
  const card = el('quick-add-card');
  if (!card) return;
  if (card.hidden) openQuickAdd();
  else closeQuickAdd();
}

function updateQaSubmitState() {
  const textarea = el('qa-content');
  const submit = el('qa-submit');
  if (textarea && submit) {
    submit.disabled = qaSubmitting || !textarea.value.trim();
  }
}

async function submitQuickAdd() {
  const textarea = el('qa-content');
  const errEl = el('qa-error');
  if (!textarea || qaSubmitting) return;
  const content = textarea.value.trim();
  if (!content) return;

  const due_at = qaChosenDate || undefined;
  const payload = due_at ? { content, due_at } : { content };

  qaSubmitting = true;
  updateQaSubmitState();
  try {
    const res = await fetch('/api/todos', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok || !body.ok) {
      if (errEl) {
        errEl.textContent = body.error || '新增待辦失敗';
        errEl.hidden = false;
      }
      return;
    }

    textarea.value = '';
    qaChosenDate = undefined;
    if (errEl) errEl.hidden = true;
    closeQuickAdd();

    if (activeTool === 'overview') {
      await refreshOverviewPlanning();
    } else if (activeTool === 'calendar') {
      await refreshCalendarTool();
    }

    const newId = body.id;
    showTodoToast(`已新增「${content}」`, async () => {
      if (newId) {
        await patchTodoStatus(newId, 'cancelled');
        if (activeTool === 'overview') await refreshOverviewPlanning();
        else if (activeTool === 'calendar') await refreshCalendarTool();
      }
    });
  } catch (err) {
    if (errEl) {
      errEl.textContent = err.message || '新增待辦失敗';
      errEl.hidden = false;
    }
  } finally {
    qaSubmitting = false;
    updateQaSubmitState();
  }
}

// ---- 底部提示 (Toast) 與復原 (Undo) ----
let toastTimer = null;
let toastUndoAction = null;
let toastSequence = 0;
let toastHasFocus = false;

function startToastTimer(seq) {
  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  if (toastHasFocus) return;
  toastTimer = setTimeout(() => {
    hideTodoToast(seq);
  }, 6000);
}

function showTodoToast(text, onUndo) {
  const toast = el('todo-toast');
  const toastText = el('todo-toast-text');
  const undoBtn = el('todo-toast-undo');
  if (!toast || !toastText) return;
  const sequence = ++toastSequence;

  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  toast.classList.remove('is-error');
  toastText.textContent = text;
  toastUndoAction = onUndo;

  if (undoBtn) {
    undoBtn.hidden = !onUndo;
    undoBtn.disabled = false;
  }
  toast.hidden = false;

  startToastTimer(sequence);
}

function hideTodoToast(sequence = toastSequence) {
  if (sequence !== toastSequence) return;
  const toast = el('todo-toast');
  if (toast) toast.hidden = true;
  if (toastTimer) {
    clearTimeout(toastTimer);
    toastTimer = null;
  }
  toastUndoAction = null;
}

const toastRoot = el('todo-toast');
if (toastRoot) {
  toastRoot.addEventListener('focusin', () => {
    toastHasFocus = true;
    if (toastTimer) {
      clearTimeout(toastTimer);
      toastTimer = null;
    }
  });
  toastRoot.addEventListener('focusout', (e) => {
    if (toastRoot.contains(e.relatedTarget)) return;
    toastHasFocus = false;
    startToastTimer(toastSequence);
  });
}

if (el('todo-toast-undo')) {
  el('todo-toast-undo').addEventListener('click', async () => {
    if (typeof toastUndoAction === 'function') {
      const action = toastUndoAction;
      const sequence = toastSequence;
      toastUndoAction = null;
      if (toastTimer) {
        clearTimeout(toastTimer);
        toastTimer = null;
      }
      el('todo-toast-undo').disabled = true;
      try {
        await action();
        hideTodoToast(sequence);
      } catch (err) {
        if (sequence !== toastSequence) return;
        const toast = el('todo-toast');
        const toastText = el('todo-toast-text');
        const undoBtn = el('todo-toast-undo');
        if (toast) toast.classList.add('is-error');
        if (toastText) toastText.textContent = err.message || '復原失敗';
        if (undoBtn) undoBtn.hidden = true;
        startToastTimer(sequence);
      }
    }
  });
}

if (el('quick-add-btn')) {
  el('quick-add-btn').addEventListener('click', toggleQuickAdd);
}
if (el('qa-cancel')) {
  el('qa-cancel').addEventListener('click', closeQuickAdd);
}
if (el('qa-submit')) {
  el('qa-submit').addEventListener('click', submitQuickAdd);
}
if (el('qa-content')) {
  el('qa-content').addEventListener('input', updateQaSubmitState);
  el('qa-content').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      if (!el('qa-submit').disabled) {
        submitQuickAdd();
      }
    } else if (e.key === 'Escape') {
      closeQuickAdd();
    }
  });
}



