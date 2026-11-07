function parseAliasList(text) {
  return text.split(',').map(s => s.trim()).filter(Boolean);
}

function setProjectUnavailable(message) {
  el('project-notice').hidden = false;
  el('project-notice').textContent = message || '服務未就緒，無法管理專案';
  el('project-editor').hidden = true;
}

function setProjectAvailable() {
  el('project-notice').hidden = true;
  el('project-notice').textContent = '';
  el('project-editor').hidden = false;
}

function renderProjectList(projects) {
  el('project-list-empty').hidden = projects.length !== 0;
  const list = el('project-list');
  list.innerHTML = '';
  for (const row of projects) {
    const wrap = document.createElement('div');
    wrap.className = 'project-item';
    wrap.dataset.id = String(row.id);
    wrap.innerHTML =
      '<div class="project-summary">' +
        '<div class="project-summary-main">' +
          '<span class="project-name" data-f="name-label"></span>' +
          '<span class="project-path" data-f="path-label"></span>' +
        '</div>' +
        '<div class="project-summary-side">' +
          '<span class="badge badge-off" data-f="off-badge" hidden>停用</span>' +
          '<span class="badge" data-f="writable-badge" hidden>可寫</span>' +
          '<span class="item-actions">' +
            '<button type="button" class="secondary small" data-act="toggle">編輯</button>' +
            '<button type="button" class="secondary small danger" data-act="delete">刪除</button>' +
          '</span>' +
        '</div>' +
      '</div>' +
      '<div class="project-detail item-row" hidden>' +
        '<div class="project-detail-head">' +
          '<span class="item-actions">' +
            '<button type="button" class="small" data-act="save">儲存</button>' +
          '</span>' +
        '</div>' +
        '<div class="row"><label>名稱</label><input data-f="name" type="text"></div>' +
        '<div class="row"><label>路徑</label><input data-f="path" type="text"></div>' +
        '<div class="row"><label>說明</label><input data-f="description" type="text"></div>' +
        '<div class="row"><label>Aliases</label><input data-f="aliases" type="text"></div>' +
        '<div class="row"><label>System prompt</label><textarea data-f="system"></textarea></div>' +
        '<div class="scope-row">' +
          '<label><input data-f="writable" type="checkbox"> 可寫</label>' +
          '<label><input data-f="enabled" type="checkbox"> 啟用</label>' +
        '</div>' +
      '</div>';
    wrap.querySelector('[data-f=name-label]').textContent = row.name || '(未命名)';
    wrap.querySelector('[data-f=path-label]').textContent = row.path || '';
    wrap.querySelector('[data-f=off-badge]').hidden = row.enabled !== false;
    wrap.querySelector('[data-f=writable-badge]').hidden = !row.writable;
    wrap.querySelector('[data-f=name]').value = row.name || '';
    wrap.querySelector('[data-f=path]').value = row.path || '';
    wrap.querySelector('[data-f=description]').value = row.description || '';
    wrap.querySelector('[data-f=aliases]').value = (row.aliases || []).join(', ');
    wrap.querySelector('[data-f=system]').value = row.system_prompt || '';
    wrap.querySelector('[data-f=writable]').checked = !!row.writable;
    wrap.querySelector('[data-f=enabled]').checked = row.enabled !== false;
    const detail = wrap.querySelector('.project-detail');
    wrap.querySelector('[data-act=toggle]').onclick = () => { detail.hidden = !detail.hidden; };
    wrap.querySelector('[data-act=save]').onclick = () => saveProject(row.id, wrap);
    wrap.querySelector('[data-act=delete]').onclick = () => deleteProject(row.id, row.name);
    list.appendChild(wrap);
  }
}

async function refreshProjects() {
  const res = await fetch('/api/projects');
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (res.status === 503) {
    setProjectUnavailable(body.error || '服務未就緒，無法管理專案');
    return;
  }
  if (!res.ok || !body.ok) {
    setProjectUnavailable(body.error || '無法載入專案');
    return;
  }
  setProjectAvailable();
  renderProjectList(body.projects || []);
}

async function addProject() {
  const err = el('project-form-error');
  err.hidden = true;
  err.textContent = '';
  const payload = {
    name: el('project-new-name').value.trim(),
    path: el('project-new-path').value.trim(),
    description: el('project-new-description').value,
    aliases: parseAliasList(el('project-new-aliases').value),
    system_prompt: el('project-new-system').value,
    writable: el('project-new-writable').checked,
    enabled: el('project-new-enabled').checked,
  };
  const res = await fetch('/api/projects', {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    err.textContent = json.error || '新增失敗';
    err.hidden = false;
    return;
  }
  el('project-new-name').value = '';
  el('project-new-path').value = '';
  el('project-new-description').value = '';
  el('project-new-aliases').value = '';
  el('project-new-system').value = '';
  el('project-new-writable').checked = false;
  el('project-new-enabled').checked = true;
  await refreshProjects();
}

async function saveProject(id, wrap) {
  const payload = {
    name: wrap.querySelector('[data-f=name]').value.trim(),
    path: wrap.querySelector('[data-f=path]').value.trim(),
    description: wrap.querySelector('[data-f=description]').value,
    aliases: parseAliasList(wrap.querySelector('[data-f=aliases]').value),
    system_prompt: wrap.querySelector('[data-f=system]').value,
    writable: wrap.querySelector('[data-f=writable]').checked,
    enabled: wrap.querySelector('[data-f=enabled]').checked,
  };
  const res = await fetch('/api/projects/' + id, {
    method: 'PUT',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify(payload),
  });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    alert(json.error || '儲存失敗');
    return;
  }
  await refreshProjects();
}

async function deleteProject(id, name) {
  if (!confirm('確定刪除專案「' + (name || '#' + id) + '」？')) return;
  const res = await fetch('/api/projects/' + id, { method: 'DELETE' });
  const json = await res.json().catch(() => ({}));
  if (!res.ok || !json.ok) {
    alert(json.error || '刪除失敗');
    return;
  }
  await refreshProjects();
}

el('project-add').addEventListener('click', () => addProject());
