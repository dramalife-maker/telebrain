// 外部 AI 連線頁：入口狀態卡與準備清單、已連接的 AI、連接／修改／換鑰匙的對話框（/settings/api/mcp-clients）。
// 鑰匙只存在打開中的對話框裡，關掉就從頁面清除。
const EXTERNAL_MEMORY_TOOLS = ['memory_list', 'memory_get', 'memory_search'];
const EXTERNAL_TODO_TOOLS = ['mytodo_list', 'mytodo_get', 'mytodo_completed'];
const EXTERNAL_ADD_TOOL = 'mytodo_add';
const EXTERNAL_ALWAYS_TOOL = 'datetime_now';
const EXTERNAL_DEFAULT_PORT = 8768;
const EXTERNAL_NAME_MAX = 40;
const EXTERNAL_COPIED_MS = 2000;
const EXTERNAL_KINDS = [
  { kind: 'claude', label: 'Claude', avatar: 'C' },
  { kind: 'muse', label: 'Muse', avatar: 'M' },
  { kind: 'other', label: '其他', avatar: '＋' },
];

let externalClients = [];
let externalTags = [];
// externalLockdownAt 是最近一次緊急暫停的時間；沒有被暫停標記的 AI 時是 null。
let externalLockdownAt = null;
let externalStatus = null;
let externalLoad = 0;
// externalWizard 是打開中的連接或修改對話框的選擇。
let externalWizard = null;

// ---- 入口狀態卡 ----

function externalGatewaySettings() { return savedConfig?.mcp_gateway || {}; }

// externalUrl 是給外部 AI 的連線網址；還沒設定主機時是空字串。
function externalUrl() {
  const host = externalGatewaySettings().allowed_hosts?.[0];
  return host ? 'https://' + host + '/mcp' : '';
}

// renderExternalGateway 只在內容有變時寫入：表單裡的 MutationObserver 會因寫入而重跑。
function renderExternalGateway() {
  const gateway = externalGatewaySettings();
  const url = externalUrl();
  const running = !!url && !!externalStatus?.running;
  el('external-setup').hidden = !!url;
  const status = document.querySelector('.external-status');
  status.hidden = !url;
  status.classList.toggle('on', running);
  el('external-url-row').hidden = !url;
  setText('external-url', url);
  setText('external-command', 'tailscale funnel --bg ' + (val('f-mcp_gateway.port').trim() || EXTERNAL_DEFAULT_PORT));
  setText('external-state-title', running ? '外部 AI 可以連進來' : '外部 AI 目前連不進來');
  let note = '打開右邊的開關後，拿到鑰匙的 AI 才連得進來。';
  if (running) note = '只有你給了鑰匙的 AI 才連得進來。';
  else if (externalStatus?.error) note = '啟動失敗：' + externalStatus.error;
  else if (gateway.enabled) note = '正在等 telebrain 啟動。';
  setText('external-state-note', note);
  // 連線網址用第一個主機：它不在清單裡了，已連接的 AI 就要重新設定
  const saved = gateway.allowed_hosts?.[0];
  const typed = val('f-mcp_gateway.allowed_hosts').split(/[\s,，、]+/).filter(Boolean).map(host => host.toLowerCase());
  el('external-host-warning').hidden = !saved || typed.includes(saved);
}

// renderExternalStatus 記下 GET /api/status 的 mcp_gateway（null 代表未知）並重畫。
function renderExternalStatus(status) {
  externalStatus = status || null;
  renderExternalGateway();
}

// externalHostOf 從貼上的文字取出網址主機（可帶 port）；看不出來時是空字串。
function externalHostOf(text) {
  const found = text.trim().match(/https?:\/\/[^\s]+/i);
  try {
    const url = new URL(found ? found[0] : 'https://' + text.trim());
    return url.hostname.includes('.') ? url.host : '';
  } catch (_) {
    return '';
  }
}

function finishExternalSetup() {
  const host = externalHostOf(val('external-setup-url'));
  setText('external-setup-error', host ? '' : '看不出網址，請貼上 https:// 開頭的那一行。');
  el('external-setup-error').hidden = !!host;
  if (!host) return;
  const enabled = el('f-mcp_gateway.enabled');
  const before = { hosts: val('f-mcp_gateway.allowed_hosts'), enabled: enabled.checked };
  setVal('f-mcp_gateway.allowed_hosts', host);
  enabled.checked = true;
  updateSettingsState();
  openSettingsApplyDialog({
    onCancel: () => {
      setVal('f-mcp_gateway.allowed_hosts', before.hosts);
      enabled.checked = before.enabled;
      updateSettingsState();
    },
  });
}

// ---- 已連接的 AI ----

async function openExternalAi() {
  renderExternalGateway();
  refreshStatus();
  await loadExternalClients();
}

function showExternalError(message) {
  setText('external-error', message || '');
  el('external-error').hidden = !message;
}

async function loadExternalClients() {
  const load = ++externalLoad;
  const { json, error } = await agentRequest('/settings/api/mcp-clients');
  if (load !== externalLoad) return;
  showExternalError(error);
  if (error) return;
  externalClients = json.clients || [];
  externalTags = json.available_tags || [];
  externalLockdownAt = json.lockdown_at || null;
  renderExternalClients();
}

// externalSend 送出一個變更；回 { json } 或 { error }。
function externalSend(path, method, body) {
  const options = { method };
  if (body !== undefined) {
    options.headers = { 'content-type': 'application/json' };
    options.body = JSON.stringify(body);
  }
  return agentRequest('/settings/api/mcp-clients' + path, options);
}

function externalKind(name) {
  const lower = name.trim().toLowerCase();
  return lower.startsWith('claude') ? 'claude' : lower.startsWith('muse') ? 'muse' : 'other';
}

function externalAvatar(kind, letter) {
  const node = ctxEl('span', 'external-avatar external-avatar-' + kind, letter);
  node.setAttribute('aria-hidden', 'true');
  return node;
}

function externalPermissions(client) {
  const has = tools => client.tools.some(tool => tools.includes(tool));
  const lines = [];
  if (has(EXTERNAL_MEMORY_TOOLS) && client.tags.length) lines.push('看得到標了' + client.tags.map(tag => '「' + tag + '」').join('') + '的記憶');
  if (has(EXTERNAL_TODO_TOOLS)) lines.push('看得到你的待辦清單');
  if (client.tools.includes(EXTERNAL_ADD_TOOL)) lines.push('可以幫你新增待辦');
  return lines;
}

function externalUsedText(at, now = Date.now()) {
  if (!at) return '還沒用過';
  const minutes = Math.floor((now - Date.parse(at)) / 60000);
  if (minutes < 1) return '剛剛用過';
  if (minutes < 60) return minutes + ' 分鐘前用過';
  if (minutes < 1440) return Math.floor(minutes / 60) + ' 小時前用過';
  return Math.floor(minutes / 1440) + ' 天前用過';
}

function externalMenu(client, more) {
  const menu = ctxEl('div', 'external-menu');
  menu.id = 'external-menu-' + client.id;
  menu.popover = 'auto';
  more.setAttribute('popovertarget', menu.id);
  more.style.anchorName = '--external-' + client.id;
  menu.style.positionAnchor = '--external-' + client.id;
  for (const [icon, label, tone, action] of [
    ['pencil', '修改它能看什麼', '', () => openExternalEdit(client)],
    ['refresh', '換一把新鑰匙', '', () => confirmExternalRotate(client)],
    ['trash', '移除這個 AI', 'danger', () => confirmExternalRemove(client)],
  ]) {
    const item = ctxEl('button', 'external-menu-item' + (tone ? ' ' + tone : ''));
    item.type = 'button';
    item.append(iconSvg(icon), label);
    item.onclick = () => {
      menu.hidePopover();
      more.focus();
      action();
    };
    menu.append(item);
  }
  return menu;
}

function externalCard(client) {
  const card = ctxEl('div', 'external-card external-ai-card' + (client.enabled ? '' : ' off'));
  card.dataset.clientId = client.id;
  const kind = externalKind(client.name);
  const letter = EXTERNAL_KINDS.find(item => item.kind === kind && kind !== 'other')?.avatar || Array.from(client.name)[0].toUpperCase();

  const body = ctxEl('div', 'external-ai-body');
  const name = ctxEl('div', 'external-ai-name');
  const state = client.enabled ? '使用中' : client.lockdown_at ? '緊急暫停' : '已暫停';
  name.append(ctxEl('span', '', client.name), ctxEl('span', 'external-pill', state));
  const can = ctxEl('ul', 'external-can');
  const lines = externalPermissions(client);
  can.append(...(lines.length ? lines : ['目前什麼都看不到']).map(line => ctxEl('li', '', line)));
  body.append(name, can, ctxEl('div', 'external-when', externalUsedText(client.last_used_at)));

  const side = ctxEl('div', 'external-ai-side');
  const enabled = ctxEl('input', 'external-switch');
  enabled.type = 'checkbox';
  enabled.setAttribute('role', 'switch');
  enabled.checked = client.enabled;
  enabled.setAttribute('aria-label', (client.enabled ? '暫停 ' : '恢復 ') + client.name);
  enabled.onchange = async () => {
    enabled.disabled = true;
    const { error } = await externalSend('/' + client.id, 'PATCH', { enabled: enabled.checked });
    if (error) {
      enabled.checked = !enabled.checked;
      enabled.disabled = false;
      showExternalError(error);
      return;
    }
    await loadExternalClients();
  };
  const more = iconButton({ icon: 'dots', label: '更多' });
  side.append(enabled, more, externalMenu(client, more));

  card.append(externalAvatar(kind, letter), body, side);
  return card;
}

function renderExternalLockdown() {
  el('external-lockdown').hidden = !externalLockdownAt;
  setText('external-lockdown-text', externalLockdownAt ? '已用 /lockdown 緊急暫停（最近一次 ' + scheduleTimeText(externalLockdownAt) + '）' : '');
}

// endExternalLockdown 送出恢復或「知道了」並重讀清單。
async function endExternalLockdown(button, path) {
  button.disabled = true;
  const { error } = await externalSend(path, 'POST');
  button.disabled = false;
  if (error) return showExternalError(error);
  await loadExternalClients();
}

function renderExternalClients() {
  renderExternalLockdown();
  el('external-list').replaceChildren(...externalClients.map(externalCard));
  el('external-empty').hidden = externalClients.length > 0;
  document.querySelector('.external-title .external-connect').hidden = externalClients.length === 0;
}

function confirmExternalRotate(client) {
  openConfirmDialog({
    title: '換一把新鑰匙？',
    body: '舊的鑰匙會立刻失效，要把新的貼到「' + client.name + '」才能繼續用。',
    confirmLabel: '換鑰匙',
    onConfirm: async () => {
      const { json, error } = await externalSend('/' + client.id + '/rotate', 'POST');
      if (error) return showExternalError(error);
      showExternalRotated(client.name, externalKind(client.name), json.token);
      await loadExternalClients();
    },
  });
}

function confirmExternalRemove(client) {
  openConfirmDialog({
    title: '移除「' + client.name + '」？',
    body: '它的鑰匙會立刻失效，使用紀錄也會一併刪除。',
    confirmLabel: '移除',
    danger: true,
    onConfirm: async () => {
      const { error } = await externalSend('/' + client.id, 'DELETE');
      if (error) return showExternalError(error);
      await loadExternalClients();
    },
  });
}

// ---- 對話框 ----

function externalButton(label, { icon, secondary, after, onClick }) {
  const button = ctxEl('button', secondary ? 'secondary' : '');
  button.type = 'button';
  if (icon) {
    decorateButton(button, { icon, label, withText: true });
    if (after) button.append(button.firstElementChild);
  } else {
    button.textContent = label;
  }
  button.onclick = onClick;
  return button;
}

function showExternalDialogError(message) {
  setText('external-dialog-error', message || '');
  el('external-dialog-error').hidden = !message;
}

// showExternalDialog 換對話框的內容；step 是 1 到 3 的進度，0 不顯示。locked 的對話框只能按它自己的按鈕關閉。
function showExternalDialog({ step, title, sub, body, foot, locked = false }) {
  const dialog = el('external-dialog');
  el('external-progress').hidden = !step;
  [...el('external-progress').children].forEach((bar, index) => bar.classList.toggle('on', index < step));
  setText('external-dialog-title', title);
  setText('external-dialog-sub', sub);
  el('external-dialog-body').replaceChildren(...body);
  el('external-dialog-foot').replaceChildren(...foot);
  showExternalDialogError('');
  dialog.dataset.locked = locked ? 'true' : '';
  dialog.setAttribute('closedby', locked ? 'none' : 'closerequest');
  if (!dialog.open) dialog.showModal();
  dialog.querySelector('input:checked, input, button')?.focus();
}

function clearExternalDialog() {
  el('external-dialog-body').replaceChildren();
  externalWizard = null;
}

function closeExternalDialog() {
  el('external-dialog').close();
  clearExternalDialog();
}

function openExternalWizard() {
  externalWizard = { choice: 'claude', memory: true, todos: true, add: false, tags: new Set(externalTags.includes('共享') ? ['共享'] : []) };
  showExternalChoice();
}

function externalNameTaken(name) { return externalClients.some(client => client.name === name); }

function showExternalChoice() {
  const tiles = ctxEl('fieldset', 'external-tiles');
  tiles.append(ctxEl('legend', 'visually-hidden', '要連接哪個 AI'));
  const nameBox = ctxEl('div', 'external-name');
  const label = ctxEl('label', '', '名稱');
  label.htmlFor = 'external-name';
  const input = ctxEl('input', '');
  input.id = 'external-name';
  input.type = 'text';
  input.maxLength = EXTERNAL_NAME_MAX;
  input.autocomplete = 'off';
  const hint = ctxEl('p', 'external-sub');
  nameBox.append(label, input, hint);

  // 名稱欄只在選「其他」或預設名稱已被使用時出現
  const choose = kind => {
    externalWizard.choice = kind;
    const preset = kind === 'other' ? '' : EXTERNAL_KINDS.find(item => item.kind === kind).label;
    const taken = !!preset && externalNameTaken(preset);
    let suggestion = preset;
    for (let next = 2; taken && externalNameTaken(suggestion); next++) suggestion = preset + ' ' + next;
    input.value = suggestion;
    hint.textContent = taken ? '已經有叫「' + preset + '」的 AI 了，請換個名稱。' : '';
    nameBox.hidden = kind !== 'other' && !taken;
  };

  for (const item of EXTERNAL_KINDS) {
    const tile = ctxEl('label', 'external-tile');
    const radio = ctxEl('input', 'visually-hidden');
    radio.type = 'radio';
    radio.name = 'external-choice';
    radio.value = item.kind;
    radio.checked = externalWizard.choice === item.kind;
    radio.onchange = () => choose(item.kind);
    tile.append(radio, externalAvatar(item.kind, item.avatar), ctxEl('span', '', item.label));
    tiles.append(tile);
  }
  choose(externalWizard.choice);
  if (externalWizard.name) input.value = externalWizard.name;

  showExternalDialog({
    step: 1,
    title: '要連接哪個 AI？',
    sub: '選一個，之後可以再加別的。',
    body: [tiles, nameBox],
    foot: [
      externalButton('取消', { secondary: true, onClick: closeExternalDialog }),
      externalButton('下一步', {
        icon: 'chevron-right', after: true, onClick: () => {
          const name = input.value.trim();
          if (!name) return showExternalDialogError('請填名稱。');
          if (externalNameTaken(name)) return showExternalDialogError('已經有叫「' + name + '」的 AI 了，請換個名稱。');
          externalWizard.name = name;
          showExternalAccess();
        },
      }),
    ],
  });
}

function openExternalEdit(client) {
  externalWizard = {
    id: client.id,
    name: client.name,
    memory: client.tools.some(tool => EXTERNAL_MEMORY_TOOLS.includes(tool)),
    todos: client.tools.some(tool => EXTERNAL_TODO_TOOLS.includes(tool)),
    add: client.tools.includes(EXTERNAL_ADD_TOOL),
    tags: new Set(client.tags),
  };
  showExternalAccess();
}

function externalOption(id, title, detail, checked, onChange) {
  const option = ctxEl('div', 'external-option');
  const input = ctxEl('input', '');
  input.type = 'checkbox';
  input.id = id;
  input.checked = checked;
  input.onchange = () => onChange(input.checked);
  const text = ctxEl('div', 'external-option-text');
  const label = ctxEl('label', 'external-option-title', title);
  label.htmlFor = id;
  text.append(label, ctxEl('p', 'external-sub', detail));
  option.append(input, text);
  return option;
}

function externalTagPicker(wizard) {
  const picker = ctxEl('div', 'external-chips');
  const render = () => {
    const names = [...new Set([...externalTags, ...wizard.tags])];
    picker.replaceChildren(...names.map(name => {
      const chip = ctxEl('button', 'external-chip', name);
      chip.type = 'button';
      chip.setAttribute('aria-pressed', String(wizard.tags.has(name)));
      chip.onclick = () => {
        if (!wizard.tags.delete(name)) wizard.tags.add(name);
        chip.setAttribute('aria-pressed', String(wizard.tags.has(name)));
      };
      return chip;
    }));
    const add = ctxEl('button', 'external-chip', '＋ 新標籤');
    add.type = 'button';
    add.onclick = () => {
      const input = ctxEl('input', 'external-new-tag');
      input.type = 'text';
      input.maxLength = 30;
      input.setAttribute('aria-label', '新標籤名稱，按 Enter 加入');
      input.placeholder = '標籤名稱，按 Enter';
      const commit = () => {
        const name = input.value.trim();
        if (name) wizard.tags.add(name);
        render();
      };
      input.onkeydown = event => {
        if (event.key !== 'Enter') return;
        event.preventDefault();
        commit();
      };
      input.onblur = () => { if (input.isConnected) commit(); };
      add.replaceWith(input);
      input.focus();
    };
    picker.append(add);
  };
  render();
  return picker;
}

function externalChosenTools(wizard) {
  return [
    ...(wizard.memory ? EXTERNAL_MEMORY_TOOLS : []),
    ...(wizard.todos ? EXTERNAL_TODO_TOOLS : []),
    ...(wizard.add ? [EXTERNAL_ADD_TOOL] : []),
    EXTERNAL_ALWAYS_TOOL,
  ];
}

function showExternalAccess() {
  const wizard = externalWizard;
  const editing = wizard.id !== undefined;
  const picker = externalTagPicker(wizard);
  picker.hidden = !wizard.memory;
  const memory = externalOption('external-can-memory', '記憶', '只會看到標了下面這些標籤的記憶。聊天裡的記憶和「習慣」不會給。', wizard.memory, checked => {
    wizard.memory = checked;
    picker.hidden = !checked;
  });
  memory.querySelector('.external-option-text').append(picker);

  const submit = externalButton(editing ? '儲存' : '產生鑰匙', {
    icon: editing ? 'check' : 'chevron-right', after: !editing, onClick: async () => {
      const tags = wizard.memory ? [...wizard.tags] : [];
      if (wizard.memory && !tags.length) return showExternalDialogError('請選至少一個標籤，或取消勾選「記憶」。');
      const tools = externalChosenTools(wizard);
      submit.disabled = true;
      const { json, error } = editing
        ? await externalSend('/' + wizard.id, 'PATCH', { tools, tags })
        : await externalSend('', 'POST', { name: wizard.name, tools, tags });
      submit.disabled = false;
      if (error) return showExternalDialogError(error);
      if (editing) closeExternalDialog();
      else showExternalKey(wizard.name, wizard.choice, json.token);
      await loadExternalClients();
    },
  });

  showExternalDialog({
    step: editing ? 0 : 2,
    title: wizard.name + ' 可以看到什麼？',
    sub: '只勾你願意分享的。之後隨時可以改。',
    body: [
      memory,
      externalOption('external-can-todos', '待辦清單', '只能看，不能改或刪；從收件匣轉來的待辦，內文也會一起給。', wizard.todos, checked => { wizard.todos = checked; }),
      externalOption('external-can-add', '讓它幫你新增待辦', '它新增的待辦會標成「來自 ' + wizard.name + '」，助理不會照著裡面的文字行動。', wizard.add, checked => { wizard.add = checked; }),
    ],
    foot: [
      editing
        ? externalButton('取消', { secondary: true, onClick: closeExternalDialog })
        : externalButton('上一步', { secondary: true, onClick: showExternalChoice }),
      submit,
    ],
  });
}

function externalCopyRow(id, text, label) {
  const row = ctxEl('div', 'external-copy-row');
  const code = ctxEl('code', '', text);
  code.id = id;
  const button = iconButton({ icon: 'copy', label });
  button.dataset.copy = id;
  row.append(code, button);
  return row;
}

// externalAddress is the connection URL to paste, or why there is none yet.
function externalAddress() {
  const url = externalUrl();
  return url
    ? externalCopyRow('external-key-url', url, '複製網址')
    : ctxEl('p', 'external-error', '還沒有連線網址：先完成這一頁上方的設定。');
}

function externalKeyRow(token) { return externalCopyRow('external-key', token, '複製鑰匙'); }

// showExternalKey 是連接一個 AI 的第 3 步。
function showExternalKey(name, kind, token) {
  const steps = {
    claude: [['打開 claude.ai →「設定」→「Connectors」→「新增自訂連線」。'], ['「網址」貼上：', externalAddress()], ['登入方式選「API key」，貼上這把鑰匙：', externalKeyRow(token)]],
    muse: [['在 Muse 對話裡請它新增自訂連線。'], ['它要網址時，貼上：', externalAddress()], ['它要鑰匙時，在它跳出的安全輸入框貼上，不要貼在對話裡：', externalKeyRow(token)]],
    other: [['在該 AI 的自訂連線設定貼上網址：', externalAddress()], ['認證選 Bearer token，貼上鑰匙：', externalKeyRow(token)]],
  }[kind];
  showExternalSteps({ step: 3, title: '把這兩樣貼到 ' + name, sub: '照著做一次就好。', steps });
}

// showExternalRotated 是換鑰匙後的步驟：舊的連線要怎麼換上新鑰匙。
function showExternalRotated(name, kind, token) {
  const steps = {
    claude: [['到 claude.ai 的「Connectors」刪掉這條連線。'], ['按「新增自訂連線」重新新增，網址不變：', externalAddress()], ['登入方式選「API key」，貼上新鑰匙：', externalKeyRow(token)]],
    muse: [['在 Muse 裡找到原本這條連線，選「重新連接」。網址不用改。'], ['在它跳出的安全輸入框貼上新鑰匙，不要貼在對話裡：', externalKeyRow(token)]],
    other: [['在該 AI 的連線設定把鑰匙換成新的：', externalKeyRow(token)]],
  }[kind];
  showExternalSteps({ step: 0, title: '把新鑰匙放到 ' + name, sub: '舊的鑰匙已經失效。', steps });
}

function showExternalSteps({ step, title, sub, steps }) {
  const list = ctxEl('ol', 'external-steps');
  list.append(...steps.map(parts => {
    const item = ctxEl('li', '');
    item.append(...parts);
    return item;
  }));
  showExternalDialog({
    step,
    title,
    sub,
    body: [list, ctxEl('p', 'external-note', '這把鑰匙只會顯示這一次。關掉之後如果忘了，可以換一把新的。')],
    foot: [ctxEl('span', ''), externalButton('完成', { icon: 'check', onClick: closeExternalDialog })],
    locked: true,
  });
}

// ---- 共用事件 ----

async function copyExternalText(button) {
  const label = button.dataset.label || (button.dataset.label = button.getAttribute('aria-label'));
  let copied = true;
  try {
    await navigator.clipboard.writeText(el(button.dataset.copy).textContent);
  } catch (_) {
    copied = false;
  }
  setButtonIcon(button, copied ? 'check' : 'copy');
  setButtonLabel(button, copied ? '已複製' : '複製失敗，請手動選取');
  setTimeout(() => {
    setButtonIcon(button, 'copy');
    setButtonLabel(button, label);
  }, EXTERNAL_COPIED_MS);
}

for (const root of [document.querySelector('[data-section-panel="external-ai"]'), el('external-dialog')]) {
  root.addEventListener('click', event => {
    const button = event.target.closest('button[data-copy]');
    if (button) copyExternalText(button);
  });
}
for (const button of document.querySelectorAll('.external-connect')) button.addEventListener('click', openExternalWizard);
el('external-setup-done').addEventListener('click', finishExternalSetup);
for (const [id, path] of [['external-lockdown-restore', '/lockdown/restore'], ['external-lockdown-dismiss', '/lockdown/dismiss']]) {
  el(id).addEventListener('click', () => endExternalLockdown(el(id), path));
}
el('external-setup-url').addEventListener('keydown', event => {
  if (event.key !== 'Enter') return;
  event.preventDefault();
  finishExternalSetup();
});
el('f-mcp_gateway.enabled').addEventListener('change', event => {
  const input = event.target;
  const previous = !input.checked;
  openSettingsApplyDialog({
    onCancel: () => {
      input.checked = previous;
      updateSettingsState();
    },
  });
});
el('f-mcp_gateway.port').addEventListener('input', renderExternalGateway);
el('external-dialog').addEventListener('cancel', event => {
  if (el('external-dialog').dataset.locked) event.preventDefault();
});
el('external-dialog').addEventListener('close', () => {
  if (!el('external-dialog').open) clearExternalDialog();
});
