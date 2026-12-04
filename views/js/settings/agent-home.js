// Agent 詳情裡來自「家」的部分：路徑、gitignore 提醒、可存取專案、記憶列與 skill 列。
// row.agentHome 是這列隨設定儲存的身分：id（0＝新 agent、undefined＝依名稱比對）、hasHome、projects（null＝沿用已存的）、
// savedName；info 是讀到的已儲存 agent。

function agentHomeState(name, agent, isNew) {
  return {
    id: isNew ? 0 : agent.id,
    hasHome: agent.home_dir !== undefined,
    projects: Array.isArray(agent.projects) ? new Set(agent.projects) : null,
    savedName: name,
    info: null,
  };
}

// agentRequest 回 {json}，失敗回 {error: 給使用者看的訊息}。
async function agentRequest(url, options) {
  try {
    const res = await fetch(url, options);
    const json = await res.json();
    if (!res.ok || json.ok === false) return { error: json.errors?.[0]?.message || json.error || '操作失敗' };
    return { json };
  } catch {
    return { error: '連線失敗，請稍後再試' };
  }
}

function agentNote(text) {
  const note = document.createElement('p');
  note.className = 'agent-empty';
  note.textContent = text;
  return note;
}

// agentPick 是可點開抽屜的一列。
function agentPick(title, text, aside, open) {
  const button = document.createElement('button');
  button.type = 'button';
  button.className = 'agent-pick';
  button.innerHTML = '<b></b><span></span><i></i>';
  button.querySelector('b').textContent = title;
  button.querySelector('span').textContent = text;
  button.querySelector('i').textContent = aside ? aside + ' ›' : '›';
  button.onclick = () => open(button);
  return button;
}

function agentBytes(text) {
  const bytes = new TextEncoder().encode(text).length;
  return bytes < 1024 ? `${bytes} B` : `${(bytes / 1024).toFixed(1)} KB`;
}

async function renderAgentProjects(row) {
  const box = row.querySelector('.agent-project-list');
  const { json } = await agentRequest('/api/projects');
  if (!json?.projects) {
    box.replaceChildren(agentNote('讀不到專案清單，已選的專案不變'));
    return;
  }
  const enabled = json.projects.filter(project => project.enabled !== false);
  if (enabled.length === 0) {
    box.replaceChildren(agentNote('還沒有啟用中的專案'));
    return;
  }
  const state = row.agentHome;
  box.replaceChildren(...enabled.map(project => {
    const label = document.createElement('label');
    label.className = 'agent-chip';
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.setAttribute('aria-label', project.name);
    input.checked = !!state.projects?.has(project.id);
    input.addEventListener('change', () => {
      state.projects ||= new Set();
      if (input.checked) state.projects.add(project.id);
      else state.projects.delete(project.id);
      updateSettingsState();
    });
    const access = document.createElement('small');
    access.textContent = project.writable ? '可寫' : '唯讀';
    label.append(input, document.createTextNode(project.name), access);
    return label;
  }));
}

async function loadAgentMemory(row) {
  const box = row.querySelector('.agent-memory');
  const { json } = await agentRequest(`/settings/api/agents/${row.agentHome.info.id}/memory`);
  if (typeof json?.content !== 'string') {
    box.replaceChildren(agentNote('讀取記憶失敗'));
    return;
  }
  const preview = json.content.split('\n').map(line => line.replace(/^[#>*\-\s]+/, '').trim()).filter(Boolean).slice(0, 3).join('；');
  box.replaceChildren(agentPick('MEMORY.md', preview || '還沒有內容', agentBytes(json.content),
    opener => openAgentDrawer({ kind: 'memory', row, opener })));
}

async function loadAgentSkills(row) {
  const box = row.querySelector('.agent-skill-list');
  const { json } = await agentRequest(`/settings/api/agents/${row.agentHome.info.id}/skills`);
  if (!json?.skills) {
    box.replaceChildren(agentNote('讀不到 skill 清單'));
    return;
  }
  row.querySelector('.agent-skill-add').disabled = false;
  if (json.skills.length === 0) {
    box.replaceChildren(agentNote('家裡沒有 skill'));
    return;
  }
  box.replaceChildren(...json.skills.map(skill => agentSkillRow(row, skill)));
}

// agentSkillRow 是一個 skill 的列：點列或鉛筆打開抽屜，垃圾桶確認後刪掉家裡的資料夾。
function agentSkillRow(row, skill) {
  const ref = { root: skill.root, folder: skill.folder };
  const open = opener => openAgentDrawer({ kind: 'skill', row, ref, opener });
  const pick = agentPick(skill.name, skill.description, '', open);
  pick.dataset.skill = skill.root + '/' + skill.folder;
  const edit = iconButton({ icon: 'pencil', label: '編輯' });
  edit.classList.add('agent-skill-edit');
  edit.onclick = () => open(edit);
  const remove = iconButton({ icon: 'trash', label: '刪除', tone: 'danger' });
  remove.classList.add('agent-skill-remove');
  remove.dataset.tipAlign = 'end';
  remove.onclick = () => confirmDeleteAgentSkill(skill.name, async () => {
    remove.disabled = true;
    const url = agentSkillURL({ url: `/settings/api/agents/${row.agentHome.info.id}`, ref });
    const { error } = await agentRequest(url, { method: 'DELETE' });
    if (error) {
      remove.disabled = false;
      showBanner('error', error);
      return;
    }
    await loadAgentSkills(row);
    row.querySelector('.agent-skill-add').focus();
  });
  const line = document.createElement('div');
  line.className = 'agent-skill-row';
  line.append(pick, edit, remove);
  return line;
}

// loadAgentHome 重讀一列裡來自家的部分；顯示的是已儲存的家。
async function loadAgentHome(row) {
  const state = row.agentHome;
  const warning = row.querySelector('.agent-gitignore');
  const projects = renderAgentProjects(row);
  const unavailable = (memory, skills) => {
    state.info = null;
    warning.hidden = true;
    row.querySelector('.agent-skill-add').disabled = true;
    row.querySelector('.agent-memory').replaceChildren(agentNote(memory));
    row.querySelector('.agent-skill-list').replaceChildren(agentNote(skills));
    row.syncSummary();
  };
  if (state.id === 0) {
    unavailable('儲存後才能查看與編輯記憶', '儲存後才能新增 skill');
    return projects;
  }
  const { json } = await agentRequest('/settings/api/agents');
  const info = json?.agents?.find(agent => state.id ? agent.id === state.id : agent.name === state.savedName);
  if (!info) {
    unavailable('讀不到這個 agent 的家', '讀不到這個 agent 的家');
    return projects;
  }
  state.info = info;
  row.querySelector('[data-f="home_dir"]').placeholder = info.default_home;
  warning.hidden = !info.gitignore_warning;
  row.syncSummary();
  return Promise.all([projects, loadAgentMemory(row), loadAgentSkills(row)]);
}

// 看得到的列立即讀，看不到的等 Agent 區顯示時再讀。
function showAgentHome(row) {
  row.homeStale = row.offsetParent === null;
  if (!row.homeStale) loadAgentHome(row);
}

new IntersectionObserver(entries => {
  if (!entries.some(entry => entry.isIntersecting)) return;
  const row = el('agent-rows').querySelector('.agent-item-row:not([hidden])');
  if (!row?.homeStale) return;
  row.homeStale = false;
  loadAgentHome(row);
}).observe(el('agent-rows'));

// adoptSavedAgents 在設定儲存成功後讓新 agent 取得編號；submitted 與各列必須維持一致。
async function adoptSavedAgents(submitted) {
  const rows = agentRows();
  for (const agent of Object.values(submitted.agents)) if (agent.id === 0) delete agent.id;
  for (const row of rows) {
    const state = row.agentHome;
    if (state.id === 0) state.id = undefined;
    state.savedName = row.querySelector('[data-f="name"]').value.trim();
    if (row.querySelector('[data-f="home_dir"]').value.trim()) state.hasHome = true;
  }
  const { json } = await agentRequest('/settings/api/agents');
  for (const info of json?.agents || []) {
    const agent = submitted.agents[info.name];
    if (!agent) continue;
    agent.id = info.id;
    const row = rows.find(item => item.agentHome.savedName === info.name);
    if (row) row.agentHome.id = info.id;
  }
  const current = rows.find(row => !row.hidden);
  if (current) showAgentHome(current);
}

// 欄位錯誤落在沒選中的 agent 時選它並打開欄位。
function revealAgentField(input) {
  const row = input.closest('.agent-item-row');
  if (!row) return;
  row.listItem.hidden = false;
  selectAgentRow(row);
  openAgentField(input.closest('.agent-field'));
}
