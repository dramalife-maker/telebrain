const contextStore = {
  memories: [], projects: [], sessions: [],
  // advice 是收件匣目前列得出的建議，供記憶的來源連結判斷
  advice: [],
  errors: { memories: '', projects: '', sessions: '', advice: '' },
  query: '',
};
const contextResources = {
  memories: { url: '/api/memories', list: 'memories', unavailable: () => MEMORY_UNAVAILABLE, failure: '無法載入記憶' },
  projects: { url: '/api/projects', list: 'projects', unavailable: () => PROJECT_UNAVAILABLE, failure: '無法載入專案' },
  sessions: { url: '/api/sessions', list: 'sessions', unavailable: () => '服務未就緒，無法瀏覽 session', failure: '無法載入 session' },
  advice: { url: '/api/inbox', list: 'advice', unavailable: () => '收件匣未就緒', failure: '無法載入收件匣' },
};
let contextAddingProject = false;
let contextLoadToken = 0;
let contextSelectSerial = 0;
let contextChatCache = null;

function ctxEl(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}

// icon 是 decorateButton 的選項（label 以第一個參數為準）；不給就是文字按鈕。
function ctxButton(label, className, icon) {
  const button = ctxEl('button', className, label);
  button.type = 'button';
  if (icon) decorateButton(button, { ...icon, label });
  return button;
}

async function ctxRequest(url, method, body) {
  const options = { method };
  if (body !== undefined) {
    options.headers = { 'content-type': 'application/json' };
    options.body = JSON.stringify(body);
  }
  let res;
  try { res = await fetch(url, options); } catch (_) { throw new Error('無法連線，請確認服務仍在運行後再試'); }
  const json = await res.json().catch(() => ({}));
  return { res, json };
}

async function ctxSend(url, method, body, fallback) {
  const { res, json } = await ctxRequest(url, method, body);
  if (!res.ok || !json.ok) throw new Error(json.error || fallback);
  return json;
}

function ctxSetError(container, message) {
  const old = container.querySelector(':scope > .ctx-error');
  if (old) old.remove();
  if (!message) return;
  const box = ctxEl('p', 'ctx-error', message);
  box.setAttribute('role', 'alert');
  container.appendChild(box);
}

async function loadContextResource(kind, reset) {
  const spec = contextResources[kind];
  try {
    const { res, json } = await ctxRequest(spec.url, 'GET');
    if (res.status === 503 || !res.ok || !json.ok) {
      contextStore.errors[kind] = json.error || (res.status === 503 ? spec.unavailable() : spec.failure);
      if (reset) contextStore[kind] = [];
    } else {
      contextStore.errors[kind] = '';
      contextStore[kind] = json[spec.list] || [];
    }
  } catch (err) {
    contextStore.errors[kind] = err.message;
    if (reset) contextStore[kind] = [];
  }
  contextChatCache = null;
}

function contextIsGlobal(memory) {
  return memory.chat_id == null || memory.chat_id === '';
}

// 允許的聊天（設定標籤）與有記憶或對話紀錄的聊天的聯集，依名稱排序。
function contextChats() {
  if (contextChatCache) return contextChatCache;
  const chats = new Map();
  const ensure = id => {
    const key = String(id);
    if (!chats.has(key)) chats.set(key, { id: key, name: key, memories: 0, sessions: 0 });
    return chats.get(key);
  };
  const allowed = (savedConfig && savedConfig.chat && savedConfig.chat.allowed) || {};
  for (const [id, access] of Object.entries(allowed)) {
    const label = access && typeof access.label === 'string' ? access.label.trim() : '';
    const chat = ensure(id);
    if (label) chat.name = label;
  }
  for (const memory of contextStore.memories) if (!contextIsGlobal(memory)) ensure(memory.chat_id).memories++;
  for (const session of contextStore.sessions) if (session.chat_id != null && session.chat_id !== '') ensure(session.chat_id).sessions++;
  const sortKey = chat => chat.name.toLowerCase();
  contextChatCache = [...chats.values()].sort((a, b) => (sortKey(a) < sortKey(b) ? -1 : sortKey(a) > sortKey(b) ? 1 : 0));
  return contextChatCache;
}

function contextChatName(chatId) {
  const chat = contextChats().find(item => item.id === String(chatId));
  return chat ? chat.name : String(chatId);
}

function contextProject(key) {
  const match = /^project-(\d+)$/.exec(key);
  return match ? contextStore.projects.find(project => String(project.id) === match[1]) || null : null;
}

function contextChat(key) {
  return key.startsWith('chat-') ? contextChats().find(chat => chat.id === key.slice(5)) || null : null;
}

function contextExists(key) {
  if (key === 'memories' || key === 'sessions' || key === 'global') return true;
  return !!(contextProject(key) || contextChat(key));
}

function contextInfo(key) {
  if (key === 'memories') return { kind: '總覽', title: '所有記憶', sub: '依情境標示，點標籤可以跳到該情境。' };
  if (key === 'sessions') return { kind: '總覽', title: '所有對話紀錄', sub: '' };
  if (key === 'global') return { kind: '全域', title: '全域', sub: withAssistantName('不分專案和聊天，{assistant}一律記得的事。') };
  const project = contextProject(key);
  if (project) return { kind: '專案', title: project.name || '(未命名)', sub: project.path || '', project };
  const chat = contextChat(key);
  return { kind: '聊天', title: chat.name, sub: 'Chat ID ' + chat.id + ' · 這個聊天的記憶與對話紀錄。', chat };
}

function contextItem(key, name, options = {}) {
  const button = ctxButton('', 'context-item');
  button.dataset.context = key;
  button.appendChild(ctxEl('span', 'context-name', name));
  if (options.writable) button.appendChild(ctxEl('span', 'context-badge context-badge-writable', '可寫'));
  if (options.off) button.appendChild(ctxEl('span', 'context-badge context-badge-off', '停用'));
  if (options.meta) button.appendChild(ctxEl('span', 'context-meta', options.meta));
  if (options.stacked) button.classList.add('context-item-stacked');
  return button;
}

function markContextSelection() {
  for (const button of document.querySelectorAll('#context-groups .context-item')) {
    if (!contextAddingProject && button.dataset.context === dataSection) button.setAttribute('aria-current', 'true');
    else button.removeAttribute('aria-current');
  }
}

function renderContextList() {
  const root = el('context-groups');
  const query = contextStore.query.trim();
  const needle = query.toLowerCase();
  const matches = name => !needle || name.toLowerCase().includes(needle);
  const memoryCount = contextStore.memories.length;
  const globalCount = contextStore.memories.filter(contextIsGlobal).length;
  const projects = contextStore.projects.filter(project => matches(project.name || ''));
  const chats = contextChats().filter(chat => matches(chat.name));
  const groups = [
    { key: 'overview', title: '總覽', items: [
      contextItem('memories', '所有記憶', { meta: String(memoryCount) }),
      contextItem('sessions', '所有對話紀錄', { meta: String(contextStore.sessions.length) }),
    ] },
    { key: 'global', title: '全域', items: [contextItem('global', '全域記憶', { meta: String(globalCount) })] },
    { key: 'projects', title: '專案', canAdd: true,
      items: projects.map(project => contextItem('project-' + project.id, project.name || '(未命名)', { writable: !!project.writable, off: project.enabled === false })),
      empty: contextStore.errors.projects || '還沒有專案。按上面的新增鈕建立第一個工作目錄。' },
    { key: 'chats', title: '聊天',
      items: chats.map(chat => contextItem('chat-' + chat.id, chat.name, { stacked: true, meta: chat.memories + ' 則記憶 · ' + chat.sessions + ' 段對話' })),
      empty: '尚無聊天。' },
  ];
  root.replaceChildren();
  for (const group of groups) {
    const section = ctxEl('div', 'context-group');
    section.dataset.group = group.key;
    section.setAttribute('role', 'group');
    section.setAttribute('aria-label', group.title);
    const title = ctxEl('div', 'context-group-title');
    title.appendChild(ctxEl('span', 'context-group-name', group.title));
    if (group.canAdd) {
      const add = ctxButton('新增', 'context-add', { icon: 'plus' });
      add.dataset.tipAlign = 'end';
      add.id = 'context-add-project';
      title.appendChild(add);
    }
    section.appendChild(title);
    for (const item of group.items) section.appendChild(item);
    if (group.empty !== undefined && group.items.length === 0) {
      const text = query && !(group.key === 'projects' && contextStore.errors.projects) ? '沒有符合「' + query + '」的項目。' : group.empty;
      section.appendChild(ctxEl('p', 'context-empty', text));
    }
    root.appendChild(section);
  }
  markContextSelection();
}

function buildContextHeader(info) {
  const header = ctxEl('header', 'ctx-header');
  const text = ctxEl('div', 'ctx-header-text');
  text.appendChild(ctxEl('span', 'ctx-kind', info.kind));
  const title = ctxEl('h2', null, info.title);
  title.id = 'context-title';
  title.tabIndex = -1;
  text.appendChild(title);
  const sub = ctxEl('span', info.project ? 'ctx-sub ctx-mono' : 'ctx-sub', info.sub);
  sub.id = 'context-sub';
  sub.hidden = !info.sub;
  text.appendChild(sub);
  header.appendChild(text);
  if (info.project) {
    const remove = ctxButton('刪除專案…', 'secondary', { icon: 'trash', tone: 'danger', withText: true });
    remove.id = 'context-delete-project';
    remove.addEventListener('click', () => confirmDeleteProject(info.project));
    header.appendChild(remove);
  }
  return header;
}

function renderContextDetail() {
  const content = el('context-detail-content');
  el('context-new-project').hidden = !contextAddingProject;
  content.hidden = contextAddingProject;
  content.replaceChildren();
  if (contextAddingProject) return;
  const info = contextInfo(dataSection);
  content.appendChild(buildContextHeader(info));
  if (info.project) content.appendChild(buildProjectSection(info.project));
  if (dataSection === 'memories' || dataSection === 'global' || info.chat) content.appendChild(buildMemorySection(dataSection));
  if (dataSection === 'sessions' || info.chat) content.appendChild(buildSessionSection(dataSection));
  focusPendingMemory();
}

function renderContextPage() {
  if (!contextExists(dataSection)) {
    dataSection = 'memories';
    contextAddingProject = false;
    writeView();
  }
  renderContextList();
  renderContextDetail();
}

function focusContextTitle() {
  const title = el('context-title');
  if (title) title.focus();
}

function selectContext(key) {
  contextSelectSerial++;
  contextAddingProject = false;
  dataSection = key;
  markContextSelection();
  renderContextDetail();
  writeView();
}

function showDataSection(name) {
  const requested = resolveView('data', name).section;
  const wantFirstProject = requested === 'project-first';
  dataSection = wantFirstProject ? 'memories' : requested;
  contextAddingProject = false;
  resetMemoryUi();
  el('context-detail').dataset.ready = 'false';
  const token = ++contextLoadToken;
  const selectSerial = contextSelectSerial;
  withToolLoading('data', () => Promise.all(Object.keys(contextResources).map(kind => loadContextResource(kind, true)))).then(() => {
    if (token !== contextLoadToken || activeTool !== 'data') return;
    let section = dataSection;
    if (selectSerial === contextSelectSerial) {
      section = requested;
      if (wantFirstProject) section = contextStore.projects.length ? 'project-' + contextStore.projects[0].id : 'memories';
    }
    dataSection = contextExists(section) ? section : 'memories';
    renderContextPage();
    el('context-detail').dataset.ready = 'true';
    writeView();
  }).catch(err => toolLoadFailure('data', err));
  writeView();
}

el('context-search').addEventListener('input', event => {
  contextStore.query = event.target.value;
  renderContextList();
});
el('context-groups').addEventListener('click', event => {
  if (event.target.closest('#context-add-project')) {
    const addBtn = event.target.closest('#context-add-project');
    openNewProjectForm();
    if (typeof drilldownOpen === 'function') drilldownOpen('data', addBtn);
    return;
  }
  const item = event.target.closest('.context-item');
  if (item) {
    selectContext(item.dataset.context);
    if (typeof drilldownOpen === 'function') drilldownOpen('data', item);
  }
});
