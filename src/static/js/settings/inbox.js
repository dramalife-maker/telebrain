function showUserClientLoginBanner(res) {
  if (res.step === 'need_code') { el('uc-code-step').hidden = false; el('uc-password-step').hidden = true; el('f-uc.code').focus(); }
  if (res.step === 'need_password') { el('uc-code-step').hidden = true; el('uc-password-step').hidden = false; el('f-uc.password').focus(); }
  if (res.step === 'authorized') {
    el('uc-code-step').hidden = true;
    el('uc-password-step').hidden = true;
    if (el('user-client-steps')) el('user-client-steps').hidden = true;
    refreshUserClientStatus();
  }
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
    const valEl = el('user-client-account-value');
    const btnEl = el('user-client-account-btn');
    if (!connected) {
      const needsRelogin = !!res.user_client_configured;
      elStatus.textContent = needsRelogin ? '狀態：需重新登入' : '狀態：尚未連線';
      if (valEl) valEl.textContent = needsRelogin ? '需要重新登入' : '未設定';
      if (btnEl) btnEl.textContent = needsRelogin ? '重新登入' : '登入';
    } else {
      const active = !!res.receive_active;
      const last = res.last_update_at ? String(res.last_update_at) : '尚無';
      const stalls = Number(res.stall_reconnect_count) || 0;
      elStatus.textContent = active
        ? `狀態：已連線 · 收訊中 · 最近 update ${last} · stall 重連 ${stalls}`
        : `狀態：已連線 · 收訊未啟動 · stall 重連 ${stalls}`;
      if (valEl) valEl.textContent = '已連線';
      if (btnEl) btnEl.textContent = '重新登入';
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

let currentWhitelistTab = 'dm';

function updateWhitelistCounts() {
  const dmCount = el('dm-whitelist-rows') ? el('dm-whitelist-rows').querySelectorAll('.item-row').length : 0;
  const grpCount = el('group-whitelist-rows') ? el('group-whitelist-rows').querySelectorAll('.item-row').length : 0;
  if (el('wl-dm-count')) el('wl-dm-count').textContent = dmCount;
  if (el('wl-grp-count')) el('wl-grp-count').textContent = grpCount;
  if (el('dm-whitelist-empty')) el('dm-whitelist-empty').style.display = dmCount === 0 ? 'block' : 'none';
  if (el('group-whitelist-empty')) el('group-whitelist-empty').style.display = grpCount === 0 ? 'block' : 'none';
}

function initWhitelistTabs() {
  const tabDm = el('tab-wl-dm');
  const tabGrp = el('tab-wl-grp');
  if (!tabDm || !tabGrp) return;
  tabDm.onclick = () => {
    currentWhitelistTab = 'dm';
    tabDm.setAttribute('aria-selected', 'true');
    tabDm.classList.add('active');
    tabGrp.setAttribute('aria-selected', 'false');
    tabGrp.classList.remove('active');
    if (el('dm-whitelist-panel')) el('dm-whitelist-panel').hidden = false;
    if (el('group-whitelist-panel')) el('group-whitelist-panel').hidden = true;
    refreshInboxDialogs();
  };
  tabGrp.onclick = () => {
    currentWhitelistTab = 'group';
    tabGrp.setAttribute('aria-selected', 'true');
    tabGrp.classList.add('active');
    tabDm.setAttribute('aria-selected', 'false');
    tabDm.classList.remove('active');
    if (el('dm-whitelist-panel')) el('dm-whitelist-panel').hidden = true;
    if (el('group-whitelist-panel')) el('group-whitelist-panel').hidden = false;
    refreshInboxDialogs();
  };
}

function whitelistRowsEl(kind) {
  return el(kind === 'group' ? 'group-whitelist-rows' : 'dm-whitelist-rows');
}

function addWhitelistRow(kind, chatId, label, isNew, expanded, atStart) {
  const row = document.createElement('div');
  row.className = 'item-row whitelist-item';
  const hasId = chatId != null && chatId !== '';
  if (expanded === undefined) expanded = !hasId;

  row.innerHTML =
    '<div class="whitelist-summary"' + (expanded ? ' hidden' : '') + '>' +
      '<div class="whitelist-info">' +
        '<span class="whitelist-name">' + escapeHtml(label || chatId || '未命名') + '</span>' +
        '<span class="whitelist-id">' + escapeHtml(hasId ? String(chatId) : '') + '</span>' +
      '</div>' +
      (isNew ? '<span class="badge-new">新加入</span>' : '') +
      '<div class="whitelist-actions">' +
        '<button type="button" class="secondary small edit-row" aria-label="編輯 ' + escapeHtml(label || chatId || '') + '">編輯</button>' +
        '<button type="button" class="secondary small remove-row" aria-label="從白名單移除 ' + escapeHtml(label || chatId || '') + '">移除</button>' +
      '</div>' +
    '</div>' +
    '<div class="whitelist-editor"' + (expanded ? '' : ' hidden') + '>' +
      '<div class="item-head">' +
        '<button type="button" class="secondary small edit-done">收合</button>' +
        '<button type="button" class="secondary small danger remove-row" aria-label="從白名單移除 ' + escapeHtml(label || chatId || '') + '">移除</button>' +
      '</div>' +
      '<div class="row"><label>Chat ID</label><input data-f="chat-id" type="text" placeholder="Chat ID" ' + (hasId ? 'readonly' : '') + ' aria-label="Chat ID"></div>' +
      '<div class="row"><label>名稱</label><input data-f="label" type="text" placeholder="名稱" aria-label="名稱"></div>' +
    '</div>';

  const chatInput = row.querySelector('[data-f=chat-id]');
  const labelInput = row.querySelector('[data-f=label]');
  chatInput.value = hasId ? String(chatId) : '';
  labelInput.value = label || '';

  const summary = row.querySelector('.whitelist-summary');
  const editor = row.querySelector('.whitelist-editor');
  const editBtn = row.querySelector('.edit-row');
  const doneBtn = row.querySelector('.edit-done');

  editBtn.onclick = () => {
    summary.hidden = true;
    editor.hidden = false;
    labelInput.focus();
  };
  doneBtn.onclick = () => {
    editor.hidden = true;
    summary.hidden = false;
    editBtn.focus();
  };

  const updateInline = () => {
    const c = chatInput.value.trim();
    const l = labelInput.value.trim();
    row.querySelector('.whitelist-name').textContent = l || c || '未命名';
    row.querySelector('.whitelist-id').textContent = c;
    if (typeof updateSettingsState === 'function') updateSettingsState();
  };
  chatInput.addEventListener('input', updateInline);
  labelInput.addEventListener('input', updateInline);

  const handleRemove = () => {
    const idVal = chatInput.value.trim();
    const labelVal = labelInput.value.trim();
    const displayName = labelVal || idVal || '此對話';
    if (typeof openConfirmDialog === 'function') {
      openConfirmDialog({
        title: `從白名單移除『${displayName}』？`,
        body: '儲存後才會真正移除。移除後，該對話已存的訊息會在保留天數到期後刪除。',
        confirmLabel: '移除',
        danger: true,
        onConfirm: () => {
          row.remove();
          updateWhitelistCounts();
          refreshInboxDialogs();
          if (typeof updateSettingsState === 'function') updateSettingsState();
        },
      });
    } else {
      row.remove();
      updateWhitelistCounts();
      refreshInboxDialogs();
      if (typeof updateSettingsState === 'function') updateSettingsState();
    }
  };

  for (const btn of row.querySelectorAll('.remove-row')) {
    btn.onclick = handleRemove;
  }

  const box = whitelistRowsEl(kind);
  if (atStart) box.prepend(row);
  else box.appendChild(row);
  updateWhitelistCounts();
  if (atStart && expanded) chatInput.focus();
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
    updateWhitelistCounts();
    return;
  }
  for (const entry of entries) {
    const chatId = entry && entry.chat_id != null ? entry.chat_id : entry;
    const label = entry && typeof entry === 'object' ? (entry.label || '') : '';
    addWhitelistRow(kind, chatId, label);
  }
  updateWhitelistCounts();
}

function whitelistIdSet(kind) {
  return new Set(
    collectWhitelist(kind).map(e => String(e.chat_id))
  );
}

async function refreshInboxDialogs() {
  const box = el('inbox-recent-dialogs');
  if (!box) return;
  if (typeof settingsSection !== 'undefined' && settingsSection !== 'whitelist') return;
  const request = String((Number(box.dataset.request) || 0) + 1);
  box.dataset.request = request;
  box.innerHTML = '';
  const res = await fetch('/settings/api/inbox/recent-dialogs').then(r => r.json()).catch(() => null);
  if (box.dataset.request !== request) return;
  if (!res || !res.ok) {
    box.innerHTML = '<p class="hint" style="margin: 16px;">無法載入最近對話。</p>';
    return;
  }
  if (!res.connected) {
    const hint = el('inbox-dialogs-hint');
    if (hint) hint.textContent = '需先連線 Telegram 個人帳號。已連線時顯示最近 10 筆，並略過已在白名單者。';
    const btn = el('inbox-refresh-dialogs');
    if (btn) btn.disabled = !res.connected;
    box.innerHTML = '<p class="hint" style="margin: 16px;">未連線，無法挑選。</p>';
    return;
  }
  const dm = whitelistIdSet('dm');
  const group = whitelistIdSet('group');
  const dialogs = (res.dialogs || []).filter(d => {
    if (currentWhitelistTab === 'group') {
      if (!d.is_group) return false;
    } else {
      if (d.is_group) return false;
    }
    const id = String(d.chat_id);
    return d.is_group ? !group.has(id) : !dm.has(id);
  }).slice(0, 10);
  box.innerHTML = '';
  if (!dialogs.length) {
    box.innerHTML = '<p class="hint" style="margin: 16px;">（最近的對話都已在白名單裡）</p>';
    return;
  }
  for (const d of dialogs) {
    const row = document.createElement('div');
    row.className = 'recent-dialog-row';
    const kind = d.is_group ? 'group' : 'dm';
    row.innerHTML =
      '<span class="recent-dialog-info">' +
        '<span class="recent-dialog-title">' + escapeHtml(d.title || d.chat_id) + '</span>' +
        '<span class="recent-dialog-kind">' + (d.is_group ? '群組' : '私訊') + ' · ' + escapeHtml(d.chat_id) + '</span>' +
      '</span>' +
      '<button type="button" class="secondary small" aria-label="加入白名單 ' + escapeHtml(d.title || d.chat_id) + '">加入 ' + escapeHtml(d.title || d.chat_id) + '</button>';
    const addBtn = row.querySelector('button');
    addBtn.dataset.chatId = d.chat_id;
    addBtn.dataset.kind = kind;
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
    row.querySelector('.whitelist-name').textContent = title || id;
    row.querySelector('.whitelist-id').textContent = id;
    const summary = row.querySelector('.whitelist-summary');
    const editor = row.querySelector('.whitelist-editor');
    if (summary) summary.hidden = false;
    if (editor) editor.hidden = true;
    if (!row.querySelector('.badge-new')) {
      const badge = document.createElement('span');
      badge.className = 'badge-new';
      badge.textContent = '新加入';
      const actions = row.querySelector('.whitelist-actions');
      if (actions && summary) summary.insertBefore(badge, actions);
      else (summary || row).appendChild(badge);
    }
  } else {
    addWhitelistRow(kind, chatId, title || '', true);
  }
  updateWhitelistCounts();
  refreshInboxDialogs();
  if (typeof updateSettingsState === 'function') updateSettingsState();
}

el('add-dm-whitelist') && (el('add-dm-whitelist').onclick = () => addWhitelistRow('dm', '', '', false, true, true));
el('add-group-whitelist') && (el('add-group-whitelist').onclick = () => addWhitelistRow('group', '', '', false, true, true));
el('go-whitelist') && (el('go-whitelist').onclick = () => showSection('whitelist'));
initWhitelistTabs();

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
el('user-client-account-btn') && (el('user-client-account-btn').onclick = () => {
  if (el('user-client-steps')) el('user-client-steps').hidden = false;
});
el('uc-cancel') && (el('uc-cancel').onclick = () => {
  if (el('user-client-steps')) el('user-client-steps').hidden = true;
});

