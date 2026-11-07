function showUserClientLoginBanner(res) {
  if (res.step === 'need_code') { el('uc-code-step').hidden = false; el('uc-password-step').hidden = true; el('f-uc.code').focus(); }
  if (res.step === 'need_password') { el('uc-code-step').hidden = true; el('uc-password-step').hidden = false; el('f-uc.password').focus(); }
  if (res.step === 'authorized') { el('uc-code-step').hidden = true; el('uc-password-step').hidden = true; }
  if (res.ok === false || res.step === 'error') {
    showBanner('error', res.error || res.message || res.step || JSON.stringify(res));
    return;
  }
  if (res.step === 'authorized') {
    showBanner('info', '已登入。要開始收訊請按「套用並重啟」。');
    el('apply').focus();
    return;
  }
  showBanner('info', res.error || res.message || res.step || JSON.stringify(res));
}

async function refreshUserClientStatus() {
  const elStatus = el('user-client-status');
  if (!elStatus) return;
  try {
    const res = await fetch('/settings/api/user-client/status').then(r => r.json());
    window.__inboxUserClientConfigured = !!res.user_client_configured;
    const connected = !!res.connected;
    if (!connected) {
      elStatus.textContent = res.user_client_configured ? '狀態：需重新登入' : '狀態：尚未連線';
    } else {
      const active = !!res.receive_active;
      const last = res.last_update_at ? String(res.last_update_at) : '尚無';
      const stalls = Number(res.stall_reconnect_count) || 0;
      elStatus.textContent = active
        ? `狀態：已連線 · 收訊中 · 最近 update ${last} · stall 重連 ${stalls}`
        : `狀態：已連線 · 收訊未啟動 · stall 重連 ${stalls}`;
    }
    const btn = el('inbox-refresh-dialogs');
    if (btn) btn.disabled = !connected;
    const hint = el('inbox-dialogs-hint');
    if (hint) {
      hint.textContent = connected
        ? '顯示最近 10 筆、略過已在白名單者；加入後寫入對應白名單欄位。'
        : '需先連線 Telegram 個人帳號。已連線時顯示最近 10 筆，並略過已在白名單者。';
    }
  } catch (e) {
    elStatus.textContent = '狀態：無法讀取';
  }
}

function whitelistRowsEl(kind) {
  return el(kind === 'group' ? 'group-whitelist-rows' : 'dm-whitelist-rows');
}

function addWhitelistRow(kind, chatId, label) {
  const row = document.createElement('div');
  row.className = 'item-row';
  row.innerHTML =
    '<div class="item-head"><button type="button" class="secondary small danger remove-row">刪除</button></div>' +
    '<div class="row"><label>Chat ID</label><input data-f="chat-id" type="text"></div>' +
    '<div class="row"><label>名稱</label><input data-f="label" type="text"></div>';
  row.querySelector('[data-f=chat-id]').value = chatId == null || chatId === '' ? '' : String(chatId);
  row.querySelector('[data-f=label]').value = label || '';
  row.querySelector('.remove-row').onclick = () => {
    row.remove();
    refreshInboxDialogs();
  };
  whitelistRowsEl(kind).appendChild(row);
}

function collectWhitelist(kind) {
  const out = [];
  for (const row of whitelistRowsEl(kind).querySelectorAll('.item-row')) {
    const idRaw = row.querySelector('[data-f=chat-id]').value.trim();
    if (!idRaw) continue;
    const chat_id = Number(idRaw);
    if (!Number.isFinite(chat_id)) continue;
    const label = row.querySelector('[data-f=label]').value.trim();
    const entry = { chat_id };
    if (label) entry.label = label;
    out.push(entry);
  }
  return out;
}

function fillWhitelist(kind, entries) {
  const box = whitelistRowsEl(kind);
  box.innerHTML = '';
  if (!entries || !entries.length) {
    addWhitelistRow(kind, '', '');
    return;
  }
  for (const entry of entries) {
    const chatId = entry && entry.chat_id != null ? entry.chat_id : entry;
    const label = entry && typeof entry === 'object' ? (entry.label || '') : '';
    addWhitelistRow(kind, chatId, label);
  }
}

function whitelistIdSet(kind) {
  return new Set(
    collectWhitelist(kind).map(e => String(e.chat_id))
  );
}

async function refreshInboxDialogs() {
  const box = el('inbox-recent-dialogs');
  if (!box) return;
  box.innerHTML = '';
  const res = await fetch('/settings/api/inbox/recent-dialogs').then(r => r.json()).catch(() => null);
  if (!res || !res.ok) {
    box.textContent = '無法載入最近對話。';
    return;
  }
  if (!res.connected) {
    box.textContent = '未連線，無法挑選。';
    return;
  }
  const dm = whitelistIdSet('dm');
  const group = whitelistIdSet('group');
  const dialogs = (res.dialogs || []).filter(d => {
    const id = String(d.chat_id);
    return d.is_group ? !group.has(id) : !dm.has(id);
  }).slice(0, 10);
  if (!dialogs.length) {
    box.textContent = '（尚無可加入的對話）';
    return;
  }
  for (const d of dialogs) {
    const row = document.createElement('div');
    row.className = 'row';
    const kind = d.is_group ? 'group' : 'dm';
    row.innerHTML = '<label></label><button type="button" class="secondary small"></button>';
    const addBtn = row.querySelector('button');
    addBtn.dataset.chatId = d.chat_id;
    addBtn.dataset.kind = kind;
    addBtn.textContent = '加入 ' + (d.title || d.chat_id) + ' (' + d.chat_id + ')';
    addBtn.onclick = () => addWhitelistId(kind, d.chat_id, d.title);
    box.appendChild(row);
  }
}

function addWhitelistId(kind, chatId, title) {
  const id = String(chatId);
  if (whitelistIdSet(kind).has(id)) {
    refreshInboxDialogs();
    return;
  }
  const box = whitelistRowsEl(kind);
  const emptyRows = [...box.querySelectorAll('.item-row')].filter(r => !r.querySelector('[data-f=chat-id]').value.trim());
  if (emptyRows.length) {
    const row = emptyRows[0];
    row.querySelector('[data-f=chat-id]').value = id;
    row.querySelector('[data-f=label]').value = title || '';
  } else {
    addWhitelistRow(kind, chatId, title || '');
  }
  refreshInboxDialogs();
}

el('add-dm-whitelist') && (el('add-dm-whitelist').onclick = () => addWhitelistRow('dm', '', ''));
el('add-group-whitelist') && (el('add-group-whitelist').onclick = () => addWhitelistRow('group', '', ''));

el('uc-start') && (el('uc-start').onclick = async () => {
  const body = {
    api_id: num('f-uc.api_id'),
    api_hash: val('f-uc.api_hash').trim(),
    phone: val('f-uc.phone').trim(),
  };
  const res = await fetch('/settings/api/user-client/start', {
    method: 'POST', headers: {'content-type': 'application/json'}, body: JSON.stringify(body),
  }).then(r => r.json());
  showUserClientLoginBanner(res);
  refreshUserClientStatus();
});
el('uc-code') && (el('uc-code').onclick = async () => {
  const res = await fetch('/settings/api/user-client/code', {
    method: 'POST', headers: {'content-type': 'application/json'},
    body: JSON.stringify({ code: val('f-uc.code').trim() }),
  }).then(r => r.json());
  showUserClientLoginBanner(res);
  refreshUserClientStatus();
});
el('uc-password') && (el('uc-password').onclick = async () => {
  const res = await fetch('/settings/api/user-client/password', {
    method: 'POST', headers: {'content-type': 'application/json'},
    body: JSON.stringify({ password: val('f-uc.password') }),
  }).then(r => r.json());
  showUserClientLoginBanner(res);
  refreshUserClientStatus();
});
el('inbox-refresh-dialogs') && (el('inbox-refresh-dialogs').onclick = () => refreshInboxDialogs());

