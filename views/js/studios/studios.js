// 工作室工具（URL `view=studios`，section 是 W-<n>）：左欄工作室清單與新增表單，右欄指派任務、最新一次指派的
// 窗口與 worker 卡片、回報歷史。資料來自 GET /api/studios 與 GET /api/studios/{id}，收到即時事件 `studios` 後重讀；
// 不顯示 AI 的即時輸出。

let studiosList = [];
let selectedStudioId = null;
let studioDetailData = null;
let studiosRequest = 0;
let studioDetailRequest = 0;
const studioOpenReports = new Set();
let studioClock = null;
let studioProviders = [];
let studioProjects = [];
let studioFormTarget = null;
let studioReferencesLoaded = false;

const STUDIO_STATE_LABELS = { idle: '閒置', working: '工作中', stuck: '卡住' };
const STUDIO_SESSION_LABELS = { idle: '等待中', running: '執行中', blocked: '卡住', done: '完成', failed: '失敗', stopped: '已停止' };
const STUDIO_EVENT_LABELS = {
  assigned: '已指派', started: '開始', progress: '進度', blocked: '卡住', done: '完成', failed: '失敗',
  interrupted: '中斷', stopped: '已停止', report: '回報',
};
const STUDIO_ROLE_LABELS = { window: '窗口', worker: 'worker' };

function studioRef(id) {
  return formatEntityRef('studio', id);
}

// studioDuration 是毫秒數的「N 分 M 秒」寫法，一小時以上寫「H 小時 M 分」。
function studioDuration(ms) {
  const seconds = Math.max(0, Math.floor(ms / 1000));
  if (seconds < 60) return `${seconds} 秒`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes} 分 ${seconds % 60} 秒`;
  return `${Math.floor(minutes / 60)} 小時 ${minutes % 60} 分`;
}

function studioSessionElapsed(session) {
  const start = Date.parse(session.started_at);
  const end = session.ended_at ? Date.parse(session.ended_at) : Date.now();
  return studioDuration(end - start);
}

function studioTimeText(text) {
  return typeof scheduleTimeText === 'function' ? scheduleTimeText(text) : text;
}

// showStudios 切到工作室工具並選取 section 指的工作室。
function showStudios(section) {
  const match = /^W-(\d+)$/i.exec(section || '');
  selectedStudioId = match ? Number(match[1]) : null;
  closeStudioForm();
  withToolLoading('studios', async () => {
    await loadStudioReferences();
    await refreshStudios();
  }).catch(err => toolLoadFailure('studios', err));
  startStudioClock();
}

function startStudioClock() {
  if (studioClock) return;
  studioClock = setInterval(() => {
    if (activeTool !== 'studios') {
      clearInterval(studioClock);
      studioClock = null;
      return;
    }
    for (const node of document.querySelectorAll('#studio-sessions [data-started]')) {
      const running = node.dataset.running === 'true';
      if (running) node.textContent = studioDuration(Date.now() - Date.parse(node.dataset.started));
    }
  }, 15000);
}

async function studioRequestJSON(url, options) {
  const res = await fetch(url, options);
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok) {
    const failure = new Error(body.error || `HTTP ${res.status}`);
    failure.status = res.status;
    throw failure;
  }
  return body;
}

// refreshStudios 讀清單；沒有選取的工作室時選第一個，選取的工作室已不存在時也是。
async function refreshStudios() {
  const request = ++studiosRequest;
  const body = await studioRequestJSON('/api/studios');
  if (request !== studiosRequest) return;
  studiosList = body.studios || [];
  if (!studiosList.some(row => row.id === selectedStudioId)) selectedStudioId = studiosList.length ? studiosList[0].id : null;
  renderStudiosList();
  await refreshStudioDetail();
  writeView();
}

async function refreshStudioDetail() {
  if (selectedStudioId == null) {
    studioDetailData = null;
    renderStudioDetail();
    return;
  }
  const request = ++studioDetailRequest;
  const id = selectedStudioId;
  const body = await studioRequestJSON('/api/studios/' + id);
  if (request !== studioDetailRequest || id !== selectedStudioId) return;
  studioDetailData = body;
  renderStudioDetail();
}

// 即時事件 studios：只在工作室工具開著時重讀，指派輸入框與展開中的回報不被洗掉。
function refreshVisibleStudios() {
  if (activeTool !== 'studios') return;
  refreshStudios().catch(err => toolLoadFailure('studios', err));
}

function renderStudiosList() {
  const list = el('studios-items');
  list.replaceChildren();
  el('studios-empty').hidden = studiosList.length > 0;
  for (const row of studiosList) {
    const item = document.createElement('li');
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'studio-item';
    button.dataset.studio = String(row.id);
    button.setAttribute('aria-current', row.id === selectedStudioId ? 'true' : 'false');
    const name = document.createElement('span');
    name.className = 'studio-item-name';
    name.textContent = `${studioRef(row.id)} ${row.name}`;
    const state = document.createElement('span');
    state.className = 'studio-state';
    state.dataset.state = row.state;
    state.textContent = STUDIO_STATE_LABELS[row.state] || row.state;
    button.append(name, state);
    const meta = document.createElement('span');
    meta.className = 'studio-item-meta';
    meta.textContent = row.running_sessions > 0 ? `執行中 ${row.running_sessions} 個` : '沒有執行中的 session';
    button.appendChild(meta);
    if (row.needs_decision > 0) {
      const badge = document.createElement('span');
      badge.className = 'studio-badge';
      badge.textContent = '需要你決定';
      badge.title = `${row.needs_decision} 則回報等你決定`;
      button.appendChild(badge);
    }
    button.addEventListener('click', () => selectStudio(row.id));
    item.appendChild(button);
    list.appendChild(item);
  }
}

function selectStudio(id) {
  if (id === selectedStudioId) return;
  selectedStudioId = id;
  studioOpenReports.clear();
  el('studio-task').value = '';
  setStudioAssignError('');
  renderStudiosList();
  refreshStudioDetail().catch(err => toolLoadFailure('studios', err));
  writeView();
}

function renderStudioDetail() {
  const body = el('studio-body');
  const empty = el('studio-empty');
  const data = studioDetailData;
  body.hidden = !data;
  empty.hidden = !!data;
  empty.textContent = studiosList.length ? '選一個工作室' : '還沒有工作室。按「新增工作室」開一個，再把任務交給它。';
  if (!data) return;
  const row = data.studio;
  el('studio-title').textContent = `${studioRef(row.id)} ${row.name}`;
  const state = el('studio-state');
  state.dataset.state = row.state;
  state.textContent = STUDIO_STATE_LABELS[row.state] || row.state;
  const purpose = el('studio-purpose');
  const model = [row.window_model, row.window_effort].filter(Boolean).join(' · ');
  purpose.textContent = [row.purpose, model ? `窗口 ${model}` : ''].filter(Boolean).join('　');
  purpose.hidden = !purpose.textContent;
  const providerName = row.provider_id == null ? null : studioProviderName(row.provider_id);
  const projectNames = (row.project_ids || []).map(id => {
    const project = studioProjects.find(entry => entry.id === id);
    return project ? (project.writable ? `${project.name}（可寫）` : project.name) : `專案 #${id}`;
  });
  el('studio-setup').textContent = `AI Provider：${providerName || '未選擇'}　專案：${projectNames.length ? projectNames.join('、') : '沒有'}`;
  const notice = el('studio-provider-notice');
  notice.hidden = !!providerName || (row.provider_id != null && !studioReferencesLoaded);
  notice.textContent = row.provider_id == null ? '請先選擇 AI Provider（按「編輯」），選好才能指派。' : 'AI Provider 不存在或不是 claude-code，請按「編輯」重新選擇。';

  const windowSession = (data.sessions || []).find(session => session.role === 'window');
  const busy = !!windowSession && windowSession.running;
  el('studio-assign-submit').disabled = busy;
  el('studio-assign-hint').textContent = busy ? '這個工作室已有任務在跑；等它結束或先停止它。' : '';

  renderStudioSessions(data.sessions || []);
  renderStudioReports(data.reports || []);
}

function renderStudioSessions(sessions) {
  const list = el('studio-sessions');
  list.replaceChildren();
  el('studio-sessions-empty').hidden = sessions.length > 0;
  for (const session of sessions) {
    const item = document.createElement('li');
    item.className = 'studio-session';
    item.dataset.session = String(session.id);
    item.dataset.role = session.role;
    item.dataset.status = session.status;
    const head = document.createElement('div');
    head.className = 'studio-session-head';
    const title = document.createElement('b');
    title.textContent = `${STUDIO_ROLE_LABELS[session.role] || session.role}`;
    const status = document.createElement('span');
    status.className = 'studio-session-status';
    status.textContent = STUDIO_SESSION_LABELS[session.status] || session.status;
    head.append(title, status);
    const task = document.createElement('p');
    task.className = 'studio-session-task';
    task.textContent = session.task;
    const last = document.createElement('p');
    last.className = 'studio-session-last';
    if (session.last_event) {
      last.textContent = `${STUDIO_EVENT_LABELS[session.last_event.kind] || session.last_event.kind}：${session.last_event.summary}`;
    } else {
      last.textContent = '還沒有事件';
    }
    const foot = document.createElement('div');
    foot.className = 'studio-session-foot';
    const elapsed = document.createElement('span');
    elapsed.className = 'studio-session-elapsed';
    elapsed.dataset.started = session.started_at;
    elapsed.dataset.running = session.running ? 'true' : 'false';
    elapsed.textContent = studioSessionElapsed(session);
    const label = document.createElement('span');
    label.textContent = session.running ? '已跑' : '共跑';
    foot.append(label, elapsed);
    if (session.running) {
      const stop = iconButton({ icon: 'stop', label: '停止', tone: 'danger', withText: true });
      stop.classList.add('secondary', 'studio-stop');
      stop.addEventListener('click', () => confirmStopStudioSession(session));
      foot.appendChild(stop);
    }
    item.append(head, task, last, foot);
    list.appendChild(item);
  }
}

function confirmStopStudioSession(session) {
  const what = session.role === 'window' ? '窗口（它的 worker 會一起停）' : 'worker';
  openConfirmDialog({
    title: `停止這個${session.role === 'window' ? '窗口' : ' worker'}？`,
    body: `會立刻中斷${what}正在做的事，已做的部分不會回復。`,
    confirmLabel: '停止',
    cancelLabel: '先不要',
    danger: true,
    onConfirm: () => stopStudioSession(session.id),
  });
}

async function stopStudioSession(id) {
  try {
    await studioRequestJSON(`/api/studio-sessions/${id}/stop`, { method: 'POST' });
  } catch (err) {
    showBanner('error', `停止失敗：${err.message}`);
  }
  await refreshStudioDetail().catch(err => toolLoadFailure('studios', err));
}

function renderStudioReports(reports) {
  const list = el('studio-reports');
  list.replaceChildren();
  el('studio-reports-empty').hidden = reports.length > 0;
  for (const report of reports) {
    const item = document.createElement('li');
    const details = document.createElement('details');
    details.className = 'studio-report';
    details.dataset.report = String(report.id);
    details.dataset.read = report.read_at ? 'true' : 'false';
    details.open = studioOpenReports.has(report.id);
    const summary = document.createElement('summary');
    const when = document.createElement('time');
    when.textContent = studioTimeText(report.created_at);
    const conclusion = document.createElement('span');
    conclusion.className = 'studio-report-conclusion';
    conclusion.textContent = report.conclusion;
    summary.append(when, conclusion);
    if (report.needs_decision) {
      const flag = document.createElement('span');
      flag.className = 'studio-badge';
      flag.textContent = report.read_at ? '需要你決定' : '需要你決定（未讀）';
      summary.appendChild(flag);
    }
    details.appendChild(summary);
    details.appendChild(studioReportBody(report));
    details.addEventListener('toggle', () => onStudioReportToggle(report, details));
    item.appendChild(details);
    list.appendChild(item);
  }
}

function studioReportBody(report) {
  const box = document.createElement('div');
  box.className = 'studio-report-body';
  const body = report.report;
  if (!body) {
    const p = document.createElement('p');
    p.textContent = '這則回報的內容讀不出來。';
    box.appendChild(p);
    return box;
  }
  const lines = [['摘要', body.summary]];
  if (body.blocker) lines.push(['卡在哪', body.blocker]);
  if (body.needs_decision) lines.push(['需要你決定', '是，請在主對話回覆它。']);
  for (const [label, text] of lines) {
    const p = document.createElement('p');
    const strong = document.createElement('b');
    strong.textContent = label;
    p.append(strong, '：' + text);
    box.appendChild(p);
  }
  if (body.evidence && body.evidence.length) {
    const evidence = document.createElement('ul');
    evidence.className = 'studio-report-evidence';
    for (const text of body.evidence) {
      const li = document.createElement('li');
      li.textContent = text;
      evidence.appendChild(li);
    }
    box.appendChild(evidence);
  }
  return box;
}

// 打開回報就記下已讀，徽章隨資料重讀熄滅；展開狀態留在 studioOpenReports，重畫後不收起。
function onStudioReportToggle(report, details) {
  if (details.open) studioOpenReports.add(report.id);
  else studioOpenReports.delete(report.id);
  if (!details.open || details.dataset.read === 'true') return;
  details.dataset.read = 'true';
  studioRequestJSON(`/api/studios/${selectedStudioId}/reports/${report.id}/read`, { method: 'POST' })
    .then(() => refreshStudios())
    .catch(err => showBanner('error', `標記已讀失敗：${err.message}`));
}

function setStudioAssignError(text) {
  const error = el('studio-assign-error');
  error.hidden = !text;
  error.textContent = text;
}

async function submitStudioAssign(event) {
  event.preventDefault();
  const task = el('studio-task').value.trim();
  if (!task) {
    setStudioAssignError('請寫下要交給工作室的任務。');
    return;
  }
  const button = el('studio-assign-submit');
  button.disabled = true;
  setStudioAssignError('');
  try {
    await studioRequestJSON(`/api/studios/${selectedStudioId}/assign`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ task }),
    });
    el('studio-task').value = '';
    studioOpenReports.clear();
  } catch (err) {
    setStudioAssignError(err.message);
  }
  await refreshStudios().catch(err => toolLoadFailure('studios', err));
}

// 設定裡 claude-code 類的 AI Provider 與專案清單；表單、詳情的名稱都由它查。讀不到就留上一份。
async function loadStudioReferences() {
  const [config, projects] = await Promise.all([
    studioRequestJSON('/settings/api/config').catch(() => null),
    studioRequestJSON('/api/projects').catch(() => null),
  ]);
  if (config && config.config) {
    studioProviders = (config.config.providers || []).filter(provider => provider.kind === 'claude-code');
    studioReferencesLoaded = true;
  }
  if (projects) studioProjects = projects.projects || [];
}

function studioProviderName(id) {
  const provider = studioProviders.find(entry => entry.id === id);
  return provider ? provider.name : null;
}

// 新增與編輯共用同一份表單；編輯時名稱不能改，送出用 PATCH。窗口模型取自模型目錄裡 claude-code 已啟用的模型，
// 強度是自由輸入，空白就用全域設定。
async function openStudioForm(row) {
  studioFormTarget = row || null;
  const form = el('studio-form');
  form.hidden = false;
  el('studio-form-error').hidden = true;
  el('studio-form-title').textContent = row ? `編輯 ${studioRef(row.id)} ${row.name}` : '新增工作室';
  const name = el('studio-form-name');
  name.value = row ? row.name : '';
  name.disabled = !!row;
  el('studio-form-purpose').value = row ? row.purpose : '';
  el('studio-form-effort').value = row ? row.window_effort : '';
  setButtonLabel(el('studio-form-submit'), row ? '儲存' : '新增');
  setButtonIcon(el('studio-form-submit'), row ? 'save' : 'plus');
  el('studio-form-provider').replaceChildren(new Option('請選擇', ''));
  el('studio-form-projects').replaceChildren();
  el('studio-form-model').replaceChildren(new Option('（全域設定）', ''));

  await loadStudioReferences();
  const provider = el('studio-form-provider');
  provider.replaceChildren(new Option('請選擇', ''));
  for (const entry of studioProviders) provider.appendChild(new Option(entry.name, String(entry.id)));
  if (row && row.provider_id != null && studioProviders.some(entry => entry.id === row.provider_id)) provider.value = String(row.provider_id);
  else if (studioProviders.length === 1) provider.value = String(studioProviders[0].id);
  el('studio-form-provider-hint').hidden = studioProviders.length > 0;
  el('studio-form-submit').disabled = studioProviders.length === 0;

  const chosen = new Set(row ? row.project_ids : []);
  const box = el('studio-form-projects');
  box.replaceChildren();
  el('studio-form-projects-empty').hidden = studioProjects.length > 0;
  for (const project of studioProjects) {
    const label = document.createElement('label');
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.value = String(project.id);
    input.checked = chosen.has(project.id);
    label.append(input, project.writable ? `${project.name}（可寫）` : project.name);
    box.appendChild(label);
  }

  const select = el('studio-form-model');
  select.replaceChildren(new Option('（全域設定）', ''));
  try {
    const body = await studioRequestJSON('/api/models?profile=claude-code');
    for (const model of (body.models || []).filter(entry => entry.enabled)) select.appendChild(new Option(model.label || model.id, model.id));
  } catch (_) {
    // 讀不到清單時只能用全域設定
  }
  if (row && row.window_model && ![...select.options].some(option => option.value === row.window_model)) select.appendChild(new Option(row.window_model, row.window_model));
  select.value = row ? row.window_model : '';
  (row ? el('studio-form-purpose') : name).focus();
}

function closeStudioForm() {
  const form = el('studio-form');
  if (!form) return;
  form.hidden = true;
  form.reset();
  studioFormTarget = null;
}

async function submitStudioForm(event) {
  event.preventDefault();
  const error = el('studio-form-error');
  error.hidden = true;
  const providerValue = el('studio-form-provider').value;
  if (!providerValue) {
    error.textContent = '請選擇 AI Provider。';
    error.hidden = false;
    return;
  }
  const fields = {
    purpose: el('studio-form-purpose').value, provider_id: Number(providerValue),
    project_ids: [...document.querySelectorAll('#studio-form-projects input:checked')].map(input => Number(input.value)),
    window_model: el('studio-form-model').value, window_effort: el('studio-form-effort').value.trim(),
  };
  const editing = studioFormTarget;
  try {
    const body = await studioRequestJSON(editing ? '/api/studios/' + editing.id : '/api/studios', {
      method: editing ? 'PATCH' : 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(editing ? fields : { name: el('studio-form-name').value, ...fields }),
    });
    closeStudioForm();
    selectedStudioId = body.studio.id;
    if (!editing) studioOpenReports.clear();
    await refreshStudios();
  } catch (err) {
    error.textContent = err.message;
    error.hidden = false;
  }
}

el('studio-new-open').addEventListener('click', () => openStudioForm(null));
el('studio-edit').addEventListener('click', () => { if (studioDetailData) openStudioForm(studioDetailData.studio); });
el('studio-form-cancel').addEventListener('click', () => closeStudioForm());
el('studio-form').addEventListener('submit', submitStudioForm);
el('studio-assign').addEventListener('submit', submitStudioAssign);