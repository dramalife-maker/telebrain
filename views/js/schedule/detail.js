let currentDetailSchedule = null;
let currentDraft = {};
let unsavedFields = new Set();
let promptExpanded = false;
let editingField = null;
let configCache = null;
let projectsCache = null;
let modelResetHintVisible = false;

// agent 所用 Provider 的 kind；模型清單以 kind 為 key。
function agentProviderKind(agentCfg) {
  return (configCache?.providers || []).find(provider => provider.id === agentCfg.provider_id)?.kind || 'claude-code';
}

function getAgentFollowModelLabel(agentName) {
  const agentCfg = (configCache && configCache.agents && configCache.agents[agentName]) || {};
  const m = agentCfg.model;
  return m ? `跟隨 Agent 預設（${m}）` : '跟隨 Agent 預設（profile 預設）';
}

async function populateScheduleDetailModelSelect(sel, agentType, currentModel) {
  const agentCfg = (configCache && configCache.agents && configCache.agents[agentType]) || {};
  const profile = agentProviderKind(agentCfg);
  const followLabel = getAgentFollowModelLabel(agentType);

  sel.innerHTML = `<option value="">${escapeHtml(followLabel)}</option>`;
  if (currentModel) {
    const tempOpt = document.createElement('option');
    tempOpt.value = currentModel;
    tempOpt.textContent = currentModel;
    tempOpt.selected = true;
    sel.appendChild(tempOpt);
  }

  const models = typeof fetchModels === 'function' ? await fetchModels(profile) : null;
  sel.innerHTML = `<option value="">${escapeHtml(followLabel)}</option>`;
  const enabledList = (models || []).filter(m => m.enabled);
  let foundSelected = !currentModel;
  for (const m of enabledList) {
    const opt = document.createElement('option');
    opt.value = m.id;
    opt.textContent = m.label || m.id;
    if (currentModel && m.id === currentModel) {
      opt.selected = true;
      foundSelected = true;
    }
    sel.appendChild(opt);
  }
  if (currentModel && !foundSelected) {
    const opt = document.createElement('option');
    opt.value = currentModel;
    opt.textContent = currentModel;
    opt.selected = true;
    sel.appendChild(opt);
  }
  sel.value = currentModel || '';
}

async function handleAgentChangeForModel(newAgent, prevAgent) {
  if (!newAgent) return;
  const agentCfg = (configCache && configCache.agents && configCache.agents[newAgent]) || {};
  const profile = agentProviderKind(agentCfg);
  const models = typeof fetchModels === 'function' ? await fetchModels(profile) : null;
  const enabledSet = new Set((models || []).filter(m => m.enabled).map(m => m.id));

  if (currentDraft.agent_model) {
    if (!enabledSet.has(currentDraft.agent_model)) {
      currentDraft.agent_model = null;
      modelResetHintVisible = true;
      const orig = currentDetailSchedule.agent_model || null;
      if (orig !== null) unsavedFields.add('agent_model');
      else unsavedFields.delete('agent_model');
    } else {
      modelResetHintVisible = false;
    }
  } else {
    modelResetHintVisible = false;
  }
}

function scheduleDetailHasUnsaved() {
  return unsavedFields.size > 0;
}

async function loadDetailAuxData() {
  if (!configCache) {
    try {
      const res = await fetch('/settings/api/config');
      const b = await res.json();
      configCache = b.config || {};
    } catch (_) { configCache = {}; }
  }
  if (!projectsCache) {
    try {
      const res = await fetch('/api/projects');
      const b = await res.json();
      projectsCache = b.projects || [];
    } catch (_) { projectsCache = []; }
  }
}

function updateSaveBar() {
  const saveBar = el('schedule-save-bar');
  const countEl = el('schedule-save-count');
  if (!saveBar) return;
  const count = unsavedFields.size;
  if (count > 0) {
    saveBar.hidden = false;
    if (countEl) countEl.textContent = `${count} 項未儲存。儲存後下次執行就會套用，不需重啟。`;
  } else {
    saveBar.hidden = true;
    const saveErr = el('schedule-save-error');
    if (saveErr) saveErr.hidden = true;
  }
}

function getChatOptions(currentChatId) {
  const allowed = (configCache && configCache.chat && configCache.chat.allowed) || {};
  const options = [];
  const seen = new Set();
  for (const [id, data] of Object.entries(allowed)) {
    const label = (data && data.label) ? data.label : id;
    options.push({ value: id, label });
    seen.add(id);
  }
  if (currentChatId && !seen.has(String(currentChatId))) {
    options.push({ value: String(currentChatId), label: String(currentChatId) });
  }
  return options;
}

function getAgentOptions() {
  const agents = (configCache && configCache.agents) || {};
  return Object.keys(agents);
}

function getProjectOptions() {
  const list = projectsCache || [];
  return [{ value: '', label: '（無）' }, ...list.map(p => ({ value: String(p.id), label: p.name }))];
}

async function renderScheduleDetail(id, options = {}) {
  const container = el('schedule-detail-inner');
  if (!container) return;

  const requestId = String((Number(container.dataset.request) || 0) + 1);
  container.dataset.request = requestId;

  if (id == null) {
    currentDetailSchedule = null;
    currentDraft = {};
    unsavedFields.clear();
    container.innerHTML = '<p class="schedule-empty-msg">目前沒有選定的排程。</p>';
    return;
  }

  await loadDetailAuxData();
  if (container.dataset.request !== requestId) return;

  // 重新載入目前顯示中的同一筆排程時保留既有內容，直到新資料到達
  const sameSchedule = currentDetailSchedule && String(currentDetailSchedule.id) === String(id);
  if (!sameSchedule) {
    container.innerHTML = '<p class="schedule-loading-msg">載入詳情中…</p>';
  }
  let res;
  try {
    res = await fetch('/api/schedules/' + encodeURIComponent(id));
  } catch (err) {
    if (container.dataset.request !== requestId) return;
    container.innerHTML = '<p class="field-error">無法載入排程詳情</p>';
    return;
  }

  if (container.dataset.request !== requestId) return;

  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok || !body.schedule) {
    if (container.dataset.request !== requestId) return;
    container.innerHTML = `<p class="field-error">${escapeHtml(body.error || '無法載入排程詳情')}</p>`;
    return;
  }

  if (container.dataset.request !== requestId) return;

  const shouldPreserve = Boolean(options.preserveDraft && currentDetailSchedule && currentDetailSchedule.id === id);

  currentDetailSchedule = body.schedule;

  if (shouldPreserve) {
    for (const key of ['title', 'sphere', 'kind', 'chat_id', 'message_thread_id', 'prompt', 'agent_type', 'agent_model', 'project_id']) {
      if (!unsavedFields.has(key)) {
        if (key === 'chat_id' || key === 'message_thread_id' || key === 'project_id') {
          currentDraft[key] = currentDetailSchedule[key] != null ? String(currentDetailSchedule[key]) : '';
        } else if (key === 'agent_model') {
          currentDraft[key] = currentDetailSchedule[key] || null;
        } else {
          currentDraft[key] = currentDetailSchedule[key] || '';
        }
      }
    }
    if (!unsavedFields.has('rule')) {
      currentDraft.cron = currentDetailSchedule.cron || '';
      currentDraft.is_recurring = currentDetailSchedule.is_recurring !== false;
      currentDraft.previewNextRun = null;
    }
  } else {
    currentDraft = {
      title: currentDetailSchedule.title || '',
      sphere: currentDetailSchedule.sphere || 'personal',
      kind: currentDetailSchedule.kind || 'static',
      cron: currentDetailSchedule.cron || '',
      is_recurring: currentDetailSchedule.is_recurring !== false,
      previewNextRun: null,
      chat_id: currentDetailSchedule.chat_id != null ? String(currentDetailSchedule.chat_id) : '',
      message_thread_id: currentDetailSchedule.message_thread_id != null ? String(currentDetailSchedule.message_thread_id) : '',
      prompt: currentDetailSchedule.prompt || '',
      agent_type: currentDetailSchedule.agent_type || '',
      agent_model: currentDetailSchedule.agent_model || null,
      project_id: currentDetailSchedule.project_id != null ? String(currentDetailSchedule.project_id) : '',
    };
    unsavedFields.clear();
    editingField = null;
    promptExpanded = false;
    modelResetHintVisible = false;
  }

  renderDetailDOM();
}

function renderDetailDOM() {
  const s = currentDetailSchedule;
  const container = el('schedule-detail-inner');
  if (!container || !s) return;

  const st = deriveScheduleStatus(s);
  const stClass = st === '已暫停' ? 'paused' : st === '上次失敗' ? 'failed' : st === '已結束' ? 'done' : 'active';

  const tz = TAIWAN_TIMEZONE;
  const displayCron = unsavedFields.has('rule') ? currentDraft.cron : s.cron;
  const displayRecurring = unsavedFields.has('rule') ? currentDraft.is_recurring : s.is_recurring;
  const rule = scheduleRuleText({ cron: displayCron, is_recurring: displayRecurring });
  const isMono = displayRecurring && rule === displayCron;
  const ruleHtml = isMono ? `<code>${escapeHtml(rule)}</code>` : escapeHtml(rule);

  const displayNextRun = (unsavedFields.has('rule') && currentDraft.previewNextRun) ? currentDraft.previewNextRun : s.next_run;
  let nextText = '—';
  if (st === '已暫停') nextText = '已暫停';
  else if (st === '已結束' || !displayNextRun) nextText = '—';
  else nextText = scheduleTimeText(displayNextRun, tz);

  let lastRunText = '尚未執行';
  if (s.last_run_at) {
    const formatted = scheduleTimeText(s.last_run_at, tz);
    let resLabel = '';
    if (s.last_result === 'ok') resLabel = ' · 成功';
    else if (s.last_result === 'failed') resLabel = ' · 失敗';
    else if (s.last_result === 'skipped') resLabel = ' · 略過';
    lastRunText = formatted + resLabel;
  }

  const isPaused = !!s.paused_at;
  const isDone = s.status === 'done';

  container.innerHTML = `
    <div class="schedule-detail-rule" id="schedule-detail-rule">排程 · ${ruleHtml}</div>
    <div class="schedule-detail-header-row">
      <h2 class="schedule-detail-title" id="schedule-detail-title">${escapeHtml(currentDraft.title || s.title || '')}</h2>
      <div class="schedule-detail-actions">
        ${!isDone ? `<button type="button" id="schedule-action-pause" class="schedule-btn-action">${isPaused ? '恢復' : '暫停'}</button>` : ''}
        <button type="button" id="schedule-action-delete" class="schedule-btn-danger">刪除…</button>
      </div>
    </div>
    <div class="schedule-detail-meta">
      <span>狀態 <b id="schedule-detail-status" class="status-${stClass}">${st}</b></span>
      <span>下次執行 <b id="schedule-detail-next-run">${escapeHtml(nextText)}</b></span>
      <span>上次執行 <b id="schedule-detail-last-run">${escapeHtml(lastRunText)}</b></span>
    </div>
    <div id="schedule-action-error" class="schedule-alert-box" hidden></div>
    ${s.last_result === 'failed' && s.last_error ? `<div role="alert" class="schedule-alert-box" id="schedule-last-error">${escapeHtml(s.last_error)}</div>` : ''}

    <div class="schedule-card" id="schedule-fields-card">
      <div class="schedule-card-row" id="schedule-field-title"></div>
      <div class="schedule-card-row" id="schedule-field-sphere"></div>
      <div class="schedule-card-row" id="schedule-field-kind"></div>
      <div class="schedule-card-row" id="schedule-field-rule"></div>
      <div class="schedule-card-row" id="schedule-field-chat"></div>
      <div class="schedule-card-row" id="schedule-field-thread"></div>
      <div class="schedule-card-row" id="schedule-field-prompt"></div>
      ${currentDraft.kind === 'agent' ? `
        <div class="schedule-card-row" id="schedule-field-agent"></div>
        <div class="schedule-card-row" id="schedule-field-model"></div>
        <div class="schedule-card-row" id="schedule-field-project"></div>
      ` : ''}
    </div>

    <p id="schedule-save-error" class="schedule-alert-box" hidden></p>
    <div class="schedule-save-bar" id="schedule-save-bar" hidden>
      <span id="schedule-save-count">0 項未儲存。儲存後下次執行就會套用，不需重啟。</span>
      <div class="schedule-save-actions">
        <button type="button" class="schedule-btn-discard" id="schedule-btn-discard">捨棄</button>
        <button type="button" class="schedule-btn-save" id="schedule-btn-save">儲存</button>
      </div>
    </div>
  `;

  renderFieldRows();

  // Bind actions
  const pauseBtn = el('schedule-action-pause');
  if (pauseBtn) pauseBtn.addEventListener('click', handleTogglePause);
  const deleteBtn = el('schedule-action-delete');
  if (deleteBtn) deleteBtn.addEventListener('click', handleDeleteSchedule);

  el('schedule-btn-discard').addEventListener('click', discardEdits);
  el('schedule-btn-save').addEventListener('click', saveEdits);

  updateSaveBar();
}

function renderFieldRows() {
  renderTitleRow();
  renderSphereRow();
  renderKindRow();
  renderRuleRow();
  renderChatRow();
  renderThreadRow();
  renderPromptRow();
  if (currentDraft.kind === 'agent') {
    renderAgentRow();
    renderModelRow();
    renderProjectRow();
  }
}

function renderCardRow({
  field,
  rowId,
  label,
  displayHtml,
  editorHtml,
  valueClass = '',
  onEditOpen,
  onConfirm,
  extraRowHtml = '',
  onRender,
  editable = true,
}) {
  const row = el(rowId);
  if (!row) return;
  const isEditing = editingField === field;
  const isChanged = unsavedFields.has(field);

  if (!isEditing) {
    const valClass = valueClass ? ` ${valueClass}` : '';
    row.innerHTML = `
      <div class="schedule-card-row-head">
        <span class="schedule-field-label">${label}</span>
        <span class="schedule-field-value${valClass}">${displayHtml}${isChanged ? '<span class="schedule-unsaved-badge">未儲存</span>' : ''}</span>
        ${editable ? '<button type="button" class="schedule-btn-edit">修改</button>' : ''}
      </div>
      ${extraRowHtml}
      <p class="field-error" hidden></p>
    `;
    if (editable) {
      row.querySelector('.schedule-btn-edit').addEventListener('click', () => {
        editingField = field;
        renderFieldRows();
      });
    }
    if (onRender) onRender(row);
  } else {
    row.innerHTML = `
      <div class="schedule-card-row-head">
        <span class="schedule-field-label">${label}</span>
        <span class="schedule-field-value">${displayHtml}${isChanged ? '<span class="schedule-unsaved-badge">未儲存</span>' : ''}</span>
      </div>
      <div class="schedule-editor">
        ${editorHtml}
        <div class="schedule-editor-actions">
          <button type="button" class="schedule-btn-cancel">取消</button>
          <button type="button" class="schedule-btn-confirm">確定</button>
        </div>
      </div>
    `;
    row.querySelector('.schedule-btn-cancel').addEventListener('click', () => {
      editingField = null;
      renderFieldRows();
    });
    row.querySelector('.schedule-btn-confirm').addEventListener('click', async () => {
      if (onConfirm) await onConfirm(row);
      editingField = null;
      if (field === 'kind') {
        renderDetailDOM();
      } else {
        renderFieldRows();
        updateSaveBar();
      }
    });
    if (onEditOpen) onEditOpen(row);
  }
}

function renderTitleRow() {
  const val = currentDraft.title || '';
  renderCardRow({
    field: 'title',
    rowId: 'schedule-field-title',
    label: '標題',
    displayHtml: escapeHtml(val),
    editorHtml: `
      <input type="text" class="schedule-input" id="input-schedule-title" value="${escapeHtml(val)}">
      <p class="field-error" hidden></p>
    `,
    onEditOpen: (row) => {
      const input = row.querySelector('#input-schedule-title');
      if (input) input.focus();
    },
    onConfirm: (row) => {
      const input = row.querySelector('#input-schedule-title');
      const newVal = input.value;
      currentDraft.title = newVal;
      if (newVal !== (currentDetailSchedule.title || '')) unsavedFields.add('title');
      else unsavedFields.delete('title');
    },
  });
}

function renderSphereRow() {
  const val = currentDraft.sphere || 'personal';
  const displayVal = val === 'work' ? '工作' : '個人';
  let selectedSphere = val;

  renderCardRow({
    field: 'sphere',
    rowId: 'schedule-field-sphere',
    label: '類型',
    displayHtml: displayVal,
    editorHtml: `
      <div role="radiogroup" aria-label="類型" class="schedule-radiogroup">
        <button type="button" role="radio" aria-checked="${val === 'personal'}" class="schedule-radio-btn" data-val="personal">個人</button>
        <button type="button" role="radio" aria-checked="${val === 'work'}" class="schedule-radio-btn" data-val="work">工作</button>
      </div>
    `,
    onEditOpen: (row) => {
      const btns = row.querySelectorAll('.schedule-radio-btn');
      btns.forEach(b => b.addEventListener('click', () => {
        selectedSphere = b.dataset.val;
        btns.forEach(other => other.setAttribute('aria-checked', other.dataset.val === selectedSphere ? 'true' : 'false'));
      }));
    },
    onConfirm: () => {
      currentDraft.sphere = selectedSphere;
      if (selectedSphere !== (currentDetailSchedule.sphere || 'personal')) unsavedFields.add('sphere');
      else unsavedFields.delete('sphere');
    },
  });
}

function renderKindRow() {
  const val = currentDraft.kind || 'static';
  const displayVal = val === 'agent' ? 'Agent' : '提醒';
  let selectedKind = val;

  renderCardRow({
    field: 'kind',
    rowId: 'schedule-field-kind',
    label: '執行方式',
    displayHtml: displayVal,
    editorHtml: `
      <div role="radiogroup" aria-label="執行方式" class="schedule-radiogroup">
        <button type="button" role="radio" aria-checked="${val === 'static'}" class="schedule-radio-btn" data-val="static">提醒</button>
        <button type="button" role="radio" aria-checked="${val === 'agent'}" class="schedule-radio-btn" data-val="agent">Agent</button>
      </div>
    `,
    onEditOpen: (row) => {
      const btns = row.querySelectorAll('.schedule-radio-btn');
      btns.forEach(b => b.addEventListener('click', () => {
        selectedKind = b.dataset.val;
        btns.forEach(other => other.setAttribute('aria-checked', other.dataset.val === selectedKind ? 'true' : 'false'));
      }));
    },
    onConfirm: () => {
      currentDraft.kind = selectedKind;
      if (selectedKind === 'agent') {
        if (!currentDraft.agent_type) {
          currentDraft.agent_type = (configCache && configCache.brain && configCache.brain.agent) || 'claude-code';
        }
        if (currentDraft.agent_model === undefined) {
          currentDraft.agent_model = null;
        }
        if (currentDraft.project_id === undefined) {
          currentDraft.project_id = '';
        }
      }
      const orig = currentDetailSchedule.kind || 'static';
      if (selectedKind !== orig) unsavedFields.add('kind');
      else unsavedFields.delete('kind');
    },
  });
}

let currentRulePreviewNextRun = null;
let currentRulePreviewError = null;

function renderRuleRow() {
  const displayCron = currentDraft.cron || '';
  const displayRecurring = currentDraft.is_recurring !== false;
  const rule = scheduleRuleText({ cron: displayCron, is_recurring: displayRecurring });
  const isMono = displayRecurring && rule === displayCron;
  const displayHtml = isMono ? `<code>${escapeHtml(rule)}</code>` : escapeHtml(rule);

  let editorInstance = null;

  renderCardRow({
    field: 'rule',
    rowId: 'schedule-field-rule',
    label: '重複',
    displayHtml,
    editable: currentDetailSchedule && currentDetailSchedule.status !== 'done',
    editorHtml: `
      <div class="schedule-rule-editor" id="detail-rule-editor"></div>
      <div class="schedule-rule-editor-preview" id="detail-rule-preview"></div>
      <p class="field-error" id="detail-rule-error" hidden></p>
    `,
    onEditOpen: (row) => {
      const box = row.querySelector('#detail-rule-editor');
      const previewEl = row.querySelector('#detail-rule-preview');
      const errorEl = row.querySelector('#detail-rule-error');
      const confirmBtn = row.querySelector('.schedule-btn-confirm');

      function updatePreview(loading, nextRun, error) {
        if (loading) {
          currentRulePreviewError = '計算中';
          if (confirmBtn) confirmBtn.disabled = true;
          if (previewEl) previewEl.textContent = '計算下次執行時間中…';
          if (errorEl) { errorEl.hidden = true; errorEl.textContent = ''; }
        } else if (error) {
          currentRulePreviewError = error;
          if (confirmBtn) confirmBtn.disabled = true;
          if (previewEl) previewEl.textContent = '';
          if (errorEl) { errorEl.hidden = false; errorEl.textContent = error; }
        } else {
          currentRulePreviewError = null;
          if (confirmBtn) confirmBtn.disabled = false;
          if (errorEl) { errorEl.hidden = true; errorEl.textContent = ''; }
          if (previewEl) {
            const tz = TAIWAN_TIMEZONE;
            previewEl.textContent = nextRun ? `下次執行：${scheduleTimeText(nextRun, tz)}` : '';
          }
        }
      }

      editorInstance = renderScheduleRuleEditor(box, {
        prefix: 'sc',
        cron: currentDraft.cron,
        is_recurring: currentDraft.is_recurring,
        onPreviewStart: () => {
          updatePreview(true, null, null);
        },
        onPreviewSuccess: (data) => {
          currentRulePreviewNextRun = data.next_run;
          updatePreview(false, data.next_run, null);
        },
        onPreviewError: (errMsg) => {
          currentRulePreviewNextRun = null;
          updatePreview(false, null, errMsg);
        },
      });

      editorInstance.triggerPreview();
    },
    onConfirm: () => {
      if (currentRulePreviewError || !editorInstance) return;
      try {
        const newCron = editorInstance.getCron();
        const newRecurring = editorInstance.isRecurring();
        currentDraft.cron = newCron;
        currentDraft.is_recurring = newRecurring;
        if (currentRulePreviewNextRun) {
          currentDraft.previewNextRun = currentRulePreviewNextRun;
        }
        const origCron = currentDetailSchedule.cron || '';
        const origRecurring = currentDetailSchedule.is_recurring !== false;
        if (newCron !== origCron || newRecurring !== origRecurring) {
          unsavedFields.add('rule');
        } else {
          unsavedFields.delete('rule');
        }
      } catch (err) {
        // rule syntax error
      }
    },
  });
}

function renderChatRow() {
  const val = currentDraft.chat_id || '';
  const chatOptions = getChatOptions(currentDetailSchedule ? currentDetailSchedule.chat_id : null);
  const found = chatOptions.find(o => o.value === val);
  const displayVal = found ? found.label : (val || '（未設定）');
  let selectedChat = val;

  renderCardRow({
    field: 'chat_id',
    rowId: 'schedule-field-chat',
    label: '聊天',
    displayHtml: escapeHtml(displayVal),
    editorHtml: `
      <div role="radiogroup" aria-label="聊天" class="schedule-radiogroup">
        ${chatOptions.map(o => `
          <button type="button" role="radio" aria-checked="${o.value === val}" class="schedule-radio-btn" data-val="${escapeHtml(o.value)}">${escapeHtml(o.label)}</button>
        `).join('')}
      </div>
      <p class="field-error" hidden></p>
    `,
    onEditOpen: (row) => {
      const btns = row.querySelectorAll('.schedule-radio-btn');
      btns.forEach(b => b.addEventListener('click', () => {
        selectedChat = b.dataset.val;
        btns.forEach(other => other.setAttribute('aria-checked', other.dataset.val === selectedChat ? 'true' : 'false'));
      }));
    },
    onConfirm: () => {
      currentDraft.chat_id = selectedChat;
      const orig = currentDetailSchedule.chat_id != null ? String(currentDetailSchedule.chat_id) : '';
      if (selectedChat !== orig) unsavedFields.add('chat_id');
      else unsavedFields.delete('chat_id');
    },
  });
}

function renderThreadRow() {
  const val = currentDraft.message_thread_id || '';
  const displayVal = val ? val : '主話題';

  renderCardRow({
    field: 'message_thread_id',
    rowId: 'schedule-field-thread',
    label: '話題',
    displayHtml: escapeHtml(displayVal),
    editorHtml: `
      <input type="text" class="schedule-input" id="input-schedule-thread" value="${escapeHtml(val)}" placeholder="留空為主話題">
    `,
    onEditOpen: (row) => {
      const input = row.querySelector('#input-schedule-thread');
      if (input) input.focus();
    },
    onConfirm: (row) => {
      const input = row.querySelector('#input-schedule-thread');
      const newVal = input.value.trim();
      currentDraft.message_thread_id = newVal;
      const orig = currentDetailSchedule.message_thread_id != null ? String(currentDetailSchedule.message_thread_id) : '';
      if (newVal !== orig) unsavedFields.add('message_thread_id');
      else unsavedFields.delete('message_thread_id');
    },
  });
}

function renderPromptRow() {
  const val = currentDraft.prompt || '';
  const canCollapse = val.length > 80;
  const isCollapsed = canCollapse && !promptExpanded;
  const displayHtml = escapeHtml(val);
  const extraRowHtml = canCollapse
    ? `<button type="button" class="schedule-btn-expand" id="schedule-prompt-toggle">${promptExpanded ? '收合' : '展開全文'}</button>`
    : '';

  renderCardRow({
    field: 'prompt',
    rowId: 'schedule-field-prompt',
    label: 'Prompt',
    displayHtml,
    extraRowHtml,
    valueClass: `mono ${isCollapsed ? 'collapsed' : ''}`.trim(),
    onRender: (row) => {
      const toggle = row.querySelector('#schedule-prompt-toggle');
      if (toggle) {
        toggle.addEventListener('click', () => {
          promptExpanded = !promptExpanded;
          renderPromptRow();
        });
      }
    },
    editorHtml: `
      <textarea rows="8" class="schedule-textarea" id="input-schedule-prompt">${escapeHtml(val)}</textarea>
      <p class="field-error" hidden></p>
    `,
    onEditOpen: (row) => {
      const ta = row.querySelector('#input-schedule-prompt');
      if (ta) ta.focus();
    },
    onConfirm: (row) => {
      const textarea = row.querySelector('#input-schedule-prompt');
      const newVal = textarea.value;
      currentDraft.prompt = newVal;
      if (newVal !== (currentDetailSchedule.prompt || '')) unsavedFields.add('prompt');
      else unsavedFields.delete('prompt');
    },
  });
}

function renderAgentRow() {
  const val = currentDraft.agent_type || '';
  const agentOptions = getAgentOptions();

  renderCardRow({
    field: 'agent_type',
    rowId: 'schedule-field-agent',
    label: 'Agent',
    displayHtml: escapeHtml(val),
    editorHtml: `
      <select class="schedule-select" id="select-schedule-agent">
        ${agentOptions.map(a => `<option value="${escapeHtml(a)}" ${a === val ? 'selected' : ''}>${escapeHtml(a)}</option>`).join('')}
      </select>
    `,
    onConfirm: async (row) => {
      const sel = row.querySelector('#select-schedule-agent');
      const newAgent = sel.value;
      const prevAgent = currentDraft.agent_type;
      currentDraft.agent_type = newAgent;
      if (newAgent !== (currentDetailSchedule.agent_type || '')) unsavedFields.add('agent_type');
      else unsavedFields.delete('agent_type');
      await handleAgentChangeForModel(newAgent, prevAgent);
    },
  });
}

function renderModelRow() {
  const val = currentDraft.agent_model;
  const followLabel = getAgentFollowModelLabel(currentDraft.agent_type);
  const displayVal = val ? val : followLabel;

  renderCardRow({
    field: 'agent_model',
    rowId: 'schedule-field-model',
    label: '模型',
    displayHtml: `<span class="mono">${escapeHtml(displayVal)}</span>`,
    extraRowHtml: `<div id="schedule-model-reset-hint" ${modelResetHintVisible ? '' : 'hidden'}>模型已改回跟隨 Agent 預設</div>`,
    editorHtml: `
      <select class="schedule-select" id="select-schedule-model"></select>
    `,
    onEditOpen: (row) => {
      const sel = row.querySelector('#select-schedule-model');
      if (sel) {
        populateScheduleDetailModelSelect(sel, currentDraft.agent_type, currentDraft.agent_model);
      }
    },
    onConfirm: (row) => {
      const sel = row.querySelector('#select-schedule-model');
      const selectedModel = sel.value || null;
      currentDraft.agent_model = selectedModel;
      const orig = currentDetailSchedule.agent_model || null;
      if (selectedModel !== orig) unsavedFields.add('agent_model');
      else unsavedFields.delete('agent_model');
    },
  });
}

function renderProjectRow() {
  const val = currentDraft.project_id || '';
  const options = getProjectOptions();
  const found = options.find(o => o.value === val);
  const displayVal = found ? found.label : (val ? val : '（無）');

  renderCardRow({
    field: 'project_id',
    rowId: 'schedule-field-project',
    label: '專案',
    displayHtml: escapeHtml(displayVal),
    editorHtml: `
      <select class="schedule-select" id="select-schedule-project">
        ${options.map(o => `<option value="${escapeHtml(o.value)}" ${o.value === val ? 'selected' : ''}>${escapeHtml(o.label)}</option>`).join('')}
      </select>
    `,
    onConfirm: (row) => {
      const sel = row.querySelector('#select-schedule-project');
      const selectedProject = sel.value;
      currentDraft.project_id = selectedProject;
      const orig = currentDetailSchedule.project_id != null ? String(currentDetailSchedule.project_id) : '';
      if (selectedProject !== orig) unsavedFields.add('project_id');
      else unsavedFields.delete('project_id');
    },
  });
}

function clearFieldErrors() {
  const errs = document.querySelectorAll('#schedule-fields-card .field-error');
  errs.forEach(e => {
    e.hidden = true;
    e.textContent = '';
  });
}

function showFieldError(rowId, msg) {
  const row = el(rowId);
  if (!row) return;
  const err = row.querySelector('.field-error');
  if (err) {
    err.hidden = false;
    err.textContent = msg;
  }
}

function discardEdits() {
  if (!currentDetailSchedule) return;
  clearFieldErrors();
  currentDraft = {
    title: currentDetailSchedule.title || '',
    sphere: currentDetailSchedule.sphere || 'personal',
    kind: currentDetailSchedule.kind || 'static',
    cron: currentDetailSchedule.cron || '',
    is_recurring: currentDetailSchedule.is_recurring !== false,
    previewNextRun: null,
    chat_id: currentDetailSchedule.chat_id != null ? String(currentDetailSchedule.chat_id) : '',
    message_thread_id: currentDetailSchedule.message_thread_id != null ? String(currentDetailSchedule.message_thread_id) : '',
    prompt: currentDetailSchedule.prompt || '',
    agent_type: currentDetailSchedule.agent_type || '',
    agent_model: currentDetailSchedule.agent_model || null,
    project_id: currentDetailSchedule.project_id != null ? String(currentDetailSchedule.project_id) : '',
  };
  unsavedFields.clear();
  editingField = null;
  modelResetHintVisible = false;
  renderDetailDOM();
}

function validateEdits() {
  clearFieldErrors();
  let valid = true;
  const saveErr = el('schedule-save-error');
  if (saveErr) saveErr.hidden = true;

  if (editingField === 'rule' && currentRulePreviewError) {
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = '排程規則有誤，無法儲存';
    }
    return false;
  }

  if (!currentDraft.title || !currentDraft.title.trim()) {
    valid = false;
    showFieldError('schedule-field-title', '標題不可為空');
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = '標題不能空白';
    }
    return false;
  }

  if (!currentDraft.prompt || !currentDraft.prompt.trim()) {
    valid = false;
    showFieldError('schedule-field-prompt', 'Prompt 不可為空');
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = 'Prompt 不能空白';
    }
    return false;
  }

  if (!currentDraft.chat_id || !currentDraft.chat_id.trim()) {
    valid = false;
    showFieldError('schedule-field-chat', '聊天不可為空');
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = '聊天不能空白';
    }
    return false;
  }

  return valid;
}

async function saveEdits() {
  if (!currentDetailSchedule) return;
  if (!validateEdits()) return;

  const s = currentDetailSchedule;
  const saveBtn = el('schedule-btn-save');
  const discardBtn = el('schedule-btn-discard');
  const saveErr = el('schedule-save-error');

  const payload = {
    title: currentDraft.title.trim(),
    sphere: currentDraft.sphere,
    chat_id: currentDraft.chat_id.trim(),
    message_thread_id: currentDraft.message_thread_id ? currentDraft.message_thread_id.trim() : null,
    prompt: currentDraft.prompt,
  };

  if (unsavedFields.has('rule')) {
    payload.cron = currentDraft.cron;
    payload.is_recurring = currentDraft.is_recurring;
  }

  if (currentDraft.kind === 'agent') {
    payload.agent = {
      agent_type: currentDraft.agent_type,
      agent_model: currentDraft.agent_model ? currentDraft.agent_model.trim() : null,
      project_id: currentDraft.project_id ? currentDraft.project_id.trim() : null,
    };
  }

  if (saveBtn) saveBtn.disabled = true;
  if (discardBtn) discardBtn.disabled = true;

  let res;
  try {
    res = await fetch('/api/schedules/' + encodeURIComponent(s.id), {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
  } catch (err) {
    if (saveBtn) saveBtn.disabled = false;
    if (discardBtn) discardBtn.disabled = false;
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = '儲存失敗';
    }
    return;
  }

  let body = {};
  try { body = await res.json(); } catch (_) {}

  if (saveBtn) saveBtn.disabled = false;
  if (discardBtn) discardBtn.disabled = false;

  if (!res.ok || !body.ok) {
    if (saveErr) {
      saveErr.hidden = false;
      saveErr.textContent = body.error || '儲存失敗';
    }
    return;
  }

  currentDetailSchedule.title = payload.title;
  currentDetailSchedule.sphere = payload.sphere;
  currentDetailSchedule.chat_id = payload.chat_id;
  currentDetailSchedule.message_thread_id = payload.message_thread_id;
  currentDetailSchedule.prompt = payload.prompt;
  currentDetailSchedule.kind = currentDraft.kind;
  if (payload.agent) {
    currentDetailSchedule.agent_type = payload.agent.agent_type;
    currentDetailSchedule.agent_model = payload.agent.agent_model;
    currentDetailSchedule.project_id = payload.agent.project_id;
  } else {
    currentDetailSchedule.agent_type = null;
    currentDetailSchedule.agent_model = null;
    currentDetailSchedule.project_id = null;
  }
  if (payload.cron !== undefined) {
    currentDetailSchedule.cron = payload.cron;
    currentDetailSchedule.is_recurring = payload.is_recurring;
    if (currentDraft.previewNextRun) {
      currentDetailSchedule.next_run = currentDraft.previewNextRun;
    }
  }

  const found = schedulesList.find(item => item.id === s.id);
  if (found) {
    found.title = payload.title;
    found.sphere = payload.sphere;
    found.chat_id = payload.chat_id;
    found.message_thread_id = payload.message_thread_id;
    found.prompt = payload.prompt;
    found.kind = currentDraft.kind;
    if (payload.agent) {
      found.agent_type = payload.agent.agent_type;
      found.agent_model = payload.agent.agent_model;
      found.project_id = payload.agent.project_id;
    } else {
      found.agent_type = null;
      found.agent_model = null;
      found.project_id = null;
    }
    if (payload.cron !== undefined) {
      found.cron = payload.cron;
      found.is_recurring = payload.is_recurring;
      if (currentDraft.previewNextRun) {
        found.next_run = currentDraft.previewNextRun;
      }
    }
  }

  currentDraft.previewNextRun = null;
  unsavedFields.clear();
  editingField = null;
  renderScheduleItems();
  renderDetailDOM();
}

async function handleTogglePause() {
  const s = currentDetailSchedule;
  if (!s || s.status === 'done') return;

  const isPaused = !!s.paused_at;
  const action = isPaused ? 'resume' : 'pause';
  const announcement = isPaused ? '已恢復' : '已暫停';

  const errEl = el('schedule-action-error');
  if (errEl) {
    errEl.hidden = true;
    errEl.textContent = '';
  }

  let res;
  try {
    res = await fetch(`/api/schedules/${encodeURIComponent(s.id)}/${action}`, { method: 'POST' });
  } catch (err) {
    if (errEl) {
      errEl.hidden = false;
      errEl.textContent = '操作失敗';
    }
    return;
  }

  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok || !body.ok) {
    if (errEl) {
      let msg = body.error || '操作失敗';
      if (msg.includes('這個一次性排程的時間已過，請先修改時間')) {
        msg = msg + ' 請先在「重複」修改時間。';
      }
      errEl.hidden = false;
      errEl.textContent = msg;
    }
    return;
  }

  const statusEl = el('schedule-action-status');
  if (statusEl) statusEl.textContent = announcement;

  await refreshSchedules({ preserveDraft: true, keepSelection: true });
}

async function handleDeleteSchedule() {
  const s = currentDetailSchedule;
  if (!s) return;

  const canPause = !s.paused_at && s.status !== 'done';
  openConfirmDialog({
    title: `刪除排程「${s.title}」？`,
    body: '刪除後不會再執行，也無法復原。只想暫時停掉的話，可以改用「暫停」。',
    confirmLabel: '確定',
    cancelLabel: '先不要',
    danger: true,
    alternative: canPause ? { label: '改為暫停', action: () => handleTogglePause() } : null,
    onConfirm: async () => {
      let res;
      try {
        res = await fetch('/api/schedules/' + encodeURIComponent(s.id), { method: 'DELETE' });
      } catch (_) {}
      if (!res || (res.status !== 404 && !res.ok)) {
        let b = {};
        try { b = await res.json(); } catch (_) {}
        const errEl = el('schedule-action-error');
        if (errEl) {
          errEl.hidden = false;
          errEl.textContent = b.error || '刪除失敗';
        }
        return;
      }

      const statusEl = el('schedule-action-status');
      if (statusEl) statusEl.textContent = '已刪除';

      const filtered = getFilteredSchedules();
      const idx = filtered.findIndex(item => item.id === s.id);
      const listIdx = schedulesList.findIndex(item => item.id === s.id);
      if (listIdx !== -1) schedulesList.splice(listIdx, 1);

      renderScheduleFilters();
      renderScheduleItems();

      const nextFiltered = getFilteredSchedules();
      let nextId = null;
      if (nextFiltered.length > 0) {
        if (idx !== -1 && idx < nextFiltered.length) nextId = nextFiltered[idx].id;
        else nextId = nextFiltered[nextFiltered.length - 1].id;
      }
      selectSchedule(nextId);
    }
  });
}
