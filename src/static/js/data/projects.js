const PROJECT_UNAVAILABLE = '服務未就緒，無法管理專案';
const projectFields = [
  { key: 'name', label: '名稱', control: 'input', empty: '（未設定）', note: '改名後，先前的對話紀錄仍記在舊名稱下' },
  { key: 'path', label: '路徑', control: 'input', mono: true, empty: '（未設定）' },
  { key: 'description', label: '說明', control: 'textarea', rows: 2, empty: '（未設定）' },
  { key: 'aliases', label: '別名', control: 'input', empty: '（無）', placeholder: '用逗號分隔' },
  { key: 'system_prompt', label: 'System prompt', control: 'textarea', rows: 5, mono: true, empty: '（未設定）' },
];

function parseAliasList(text) {
  return text.split(',').map(s => s.trim()).filter(Boolean);
}

function projectFieldText(project, field) {
  if (field.key === 'aliases') return (project.aliases || []).join(', ');
  return project[field.key] || '';
}

function projectFieldPatch(field, input) {
  const raw = input.value;
  if (field.key === 'aliases') return { aliases: parseAliasList(raw) };
  if (field.key === 'name' || field.key === 'path') return { [field.key]: raw.trim() };
  return { [field.key]: raw };
}

const PROJECT_CONFLICT = '專案權限已在別處變更，已重新載入，請再試一次';

class ProjectConflict extends Error {}

async function fetchProject(id) {
  const { res, json } = await ctxRequest('/api/projects', 'GET');
  if (!res.ok || !json.ok) throw new Error(json.error || '無法確認專案目前的設定，請稍後再試');
  const fresh = (json.projects || []).find(item => item.id === id);
  if (!fresh) throw new Error('找不到這個專案，可能已在別處刪除');
  return fresh;
}

// PUT 一律帶完整專案欄位（漏帶 writable／enabled 會被後端重設為預設值），未修改的欄位取伺服器目前值。
// patch 不含 writable 時，伺服器的 writable 與畫面快取不同即拋出 ProjectConflict，不送出。
async function putProject(project, patch) {
  const fresh = await fetchProject(project.id);
  if (!('writable' in patch) && !!fresh.writable !== !!project.writable) throw new ProjectConflict(PROJECT_CONFLICT);
  const payload = {
    name: fresh.name,
    path: fresh.path,
    writable: !!fresh.writable,
    enabled: fresh.enabled !== false,
    description: fresh.description || '',
    aliases: fresh.aliases || [],
    system_prompt: fresh.system_prompt || '',
    ...patch,
  };
  await ctxSend('/api/projects/' + project.id, 'PUT', payload, '儲存失敗');
  Object.assign(project, payload, { system_prompt: payload.system_prompt.trim() ? payload.system_prompt : null });
}

async function handleProjectConflict() {
  await loadContextResource('projects', false);
  renderContextPage();
  const section = el('context-project');
  if (section) ctxSetError(section, PROJECT_CONFLICT);
  focusContextTitle();
}

function setCtxStatus(node, text) {
  if (node.textContent !== text) node.textContent = text;
}

function writableConfirm(name, path, onConfirm) {
  openConfirmDialog({
    title: '允許 agent 修改『' + name + '』？',
    body: 'agent 將能在 ' + path + ' 裡新增、修改、刪除檔案並執行指令。建議只對有版本控制的專案開啟。',
    confirmLabel: '開啟可寫',
    danger: true,
    onConfirm,
  });
}

function buildProjectRow(project, field) {
  const row = ctxEl('div', 'ctx-row');
  row.dataset.field = field.key;
  const main = ctxEl('div', 'ctx-row-main');
  main.appendChild(ctxEl('span', 'ctx-label', field.label));
  const value = ctxEl('span', field.mono ? 'ctx-value ctx-mono' : 'ctx-value');
  const status = ctxEl('span', 'ctx-status');
  status.setAttribute('role', 'status');
  const edit = ctxButton('修改', 'secondary small ctx-edit');
  edit.setAttribute('aria-label', '修改' + field.label);
  main.append(value, status, edit);
  row.appendChild(main);

  const editor = ctxEl('div', 'ctx-editor');
  editor.hidden = true;
  const input = ctxEl(field.control === 'textarea' ? 'textarea' : 'input', 'ctx-input');
  if (field.control === 'textarea') input.rows = field.rows || 3;
  else input.type = 'text';
  if (field.mono) input.classList.add('ctx-mono');
  if (field.placeholder) input.placeholder = field.placeholder;
  input.setAttribute('data-ctx-input', '');
  input.setAttribute('aria-label', field.label);
  editor.appendChild(input);
  if (field.note) editor.appendChild(ctxEl('p', 'ctx-note', field.note));
  const actions = ctxEl('div', 'ctx-editor-actions');
  const cancel = ctxButton('取消', 'secondary ctx-cancel');
  const save = ctxButton('儲存', 'ctx-save');
  actions.append(cancel, save);
  editor.appendChild(actions);
  row.appendChild(editor);

  const showValue = () => {
    const text = projectFieldText(project, field);
    value.textContent = text || field.empty;
    value.classList.toggle('ctx-value-empty', !text);
  };
  const close = () => {
    editor.hidden = true;
    edit.hidden = false;
    ctxSetError(editor, '');
  };
  showValue();
  edit.addEventListener('click', () => {
    input.value = projectFieldText(project, field);
    setCtxStatus(status, '');
    editor.hidden = false;
    edit.hidden = true;
    input.focus();
  });
  cancel.addEventListener('click', () => {
    close();
    edit.focus();
  });
  const submit = async () => {
    const patch = projectFieldPatch(field, input);
    const next = field.key === 'aliases' ? patch.aliases.join(', ') : patch[field.key];
    if (next === projectFieldText(project, field)) {
      close();
      edit.focus();
      return;
    }
    ctxSetError(editor, '');
    save.disabled = true;
    try {
      await putProject(project, patch);
    } catch (err) {
      if (err instanceof ProjectConflict) {
        await handleProjectConflict();
        return;
      }
      save.disabled = false;
      ctxSetError(editor, err.message);
      return;
    }
    save.disabled = false;
    showValue();
    close();
    setCtxStatus(status, '已生效');
    edit.focus();
    afterProjectChange(project);
  };
  save.addEventListener('click', submit);
  input.addEventListener('keydown', event => {
    if (event.key === 'Escape') {
      event.preventDefault();
      cancel.click();
    } else if (event.key === 'Enter' && field.control === 'input') {
      event.preventDefault();
      submit();
    }
  });
  return row;
}

// 專案欄位變更後同步左欄標記與標題區。
function afterProjectChange(project) {
  renderContextList();
  const title = el('context-title');
  if (title && contextProject(dataSection) === project) {
    title.textContent = project.name || '(未命名)';
    const sub = el('context-sub');
    sub.textContent = project.path || '';
    sub.hidden = !project.path;
  }
}

function buildEnabledCard(project) {
  const card = ctxEl('div', 'ctx-card ctx-enabled');
  const label = ctxEl('label', 'ctx-enabled-label');
  const box = ctxEl('input');
  box.type = 'checkbox';
  box.id = 'context-project-enabled';
  box.checked = project.enabled !== false;
  label.append(box, ctxEl('span', null, '啟用'), ctxEl('span', 'ctx-hint', '— 停用後 agent 不會選到這個專案'));
  const status = ctxEl('span', 'ctx-status');
  status.id = 'context-project-enabled-status';
  status.setAttribute('role', 'status');
  card.append(label, status);
  box.addEventListener('change', async () => {
    const wanted = box.checked;
    setCtxStatus(status, '');
    ctxSetError(card, '');
    box.disabled = true;
    try {
      await putProject(project, { enabled: wanted });
    } catch (err) {
      if (err instanceof ProjectConflict) {
        await handleProjectConflict();
        return;
      }
      box.checked = !wanted;
      box.disabled = false;
      ctxSetError(card, err.message);
      box.focus();
      return;
    }
    box.disabled = false;
    box.focus();
    setCtxStatus(status, '已生效');
    afterProjectChange(project);
  });
  return card;
}

function buildWritableCard(project) {
  const card = ctxEl('div', 'ctx-card ctx-risk');
  card.id = 'context-writable';
  const text = ctxEl('div', 'ctx-risk-text');
  const title = ctxEl('span', 'ctx-risk-title');
  const status = ctxEl('span', 'ctx-status');
  status.id = 'context-writable-status';
  status.setAttribute('role', 'status');
  text.append(title, ctxEl('span', 'ctx-hint', '開啟後，agent 可以在這個資料夾裡新增、修改、刪除檔案，也能執行指令。只對你信任且有版本控制的專案開啟。'), status);
  const toggle = ctxButton('', 'secondary ctx-writable-toggle');
  toggle.id = 'context-writable-toggle';
  card.append(text, toggle);
  const render = () => {
    card.dataset.writable = project.writable ? 'true' : 'false';
    title.textContent = '可寫 · ' + (project.writable ? '已開啟' : '關閉');
    toggle.textContent = project.writable ? '關閉可寫' : '開啟可寫…';
  };
  render();
  const apply = async writable => {
    setCtxStatus(status, '');
    ctxSetError(card, '');
    toggle.disabled = true;
    try {
      await putProject(project, { writable });
    } catch (err) {
      toggle.disabled = false;
      toggle.focus();
      ctxSetError(card, err.message);
      return;
    }
    toggle.disabled = false;
    toggle.focus();
    render();
    setCtxStatus(status, '已生效');
    afterProjectChange(project);
  };
  toggle.addEventListener('click', () => {
    if (project.writable) apply(false);
    else writableConfirm(project.name, project.path, () => apply(true));
  });
  return card;
}

function buildProjectSection(project) {
  const section = ctxEl('section', 'ctx-section');
  section.id = 'context-project';
  section.setAttribute('aria-label', '專案設定');
  const title = ctxEl('h3', 'ctx-section-title', '專案設定');
  title.appendChild(ctxEl('span', 'ctx-live', '立即生效'));
  section.append(title, buildEnabledCard(project), buildWritableCard(project));
  const rows = ctxEl('div', 'ctx-rows');
  for (const field of projectFields) rows.appendChild(buildProjectRow(project, field));
  section.appendChild(rows);
  return section;
}

function confirmDeleteProject(project) {
  openConfirmDialog({
    title: '刪除專案『' + (project.name || '#' + project.id) + '』？',
    body: '只會從 telebrain 移除這個專案的設定，不會刪除資料夾裡的檔案。無法復原。',
    confirmLabel: '刪除',
    danger: true,
    onConfirm: () => deleteProject(project),
  });
}

async function deleteProject(project) {
  try {
    await ctxSend('/api/projects/' + project.id, 'DELETE', undefined, '刪除失敗');
  } catch (err) {
    ctxSetError(el('context-project'), err.message);
    return;
  }
  await loadContextResource('projects', false);
  selectContext('memories');
  renderContextList();
  focusContextTitle();
}

function openNewProjectForm() {
  contextAddingProject = true;
  markContextSelection();
  renderContextDetail();
  el('project-form-error').hidden = true;
  el('project-new-name').focus();
}

function closeNewProjectForm() {
  contextAddingProject = false;
  markContextSelection();
  renderContextDetail();
  const add = el('context-add-project');
  if (add) add.focus();
}

function resetNewProjectForm() {
  el('project-new-name').value = '';
  el('project-new-path').value = '';
  el('project-new-description').value = '';
  el('project-new-aliases').value = '';
  el('project-new-system').value = '';
  el('project-new-writable').checked = false;
  el('project-new-enabled').checked = true;
}

async function submitNewProject(payload) {
  const err = el('project-form-error');
  err.hidden = true;
  err.textContent = '';
  el('project-add').disabled = true;
  let created;
  try {
    created = await ctxSend('/api/projects', 'POST', payload, '新增失敗');
  } catch (error) {
    el('project-add').disabled = false;
    err.textContent = error.message;
    err.hidden = false;
    return;
  }
  el('project-add').disabled = false;
  resetNewProjectForm();
  await loadContextResource('projects', false);
  contextAddingProject = false;
  renderContextList();
  selectContext(contextProject('project-' + created.id) ? 'project-' + created.id : 'memories');
  focusContextTitle();
}

function addProject() {
  const payload = {
    name: el('project-new-name').value.trim(),
    path: el('project-new-path').value.trim(),
    description: el('project-new-description').value,
    aliases: parseAliasList(el('project-new-aliases').value),
    system_prompt: el('project-new-system').value,
    writable: el('project-new-writable').checked,
    enabled: el('project-new-enabled').checked,
  };
  if (!payload.writable) {
    submitNewProject(payload);
    return;
  }
  if (!payload.name || !payload.path) {
    el('project-form-error').textContent = '請先填寫名稱與路徑';
    el('project-form-error').hidden = false;
    return;
  }
  writableConfirm(payload.name, payload.path, () => submitNewProject(payload));
}

el('project-add').addEventListener('click', addProject);
el('project-new-cancel').addEventListener('click', closeNewProjectForm);
