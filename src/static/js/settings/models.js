const modelCache = {};
async function fetchModels(profile) {
  if (modelCache[profile]) return modelCache[profile];
  try {
    const res = await fetch('/api/models?profile=' + encodeURIComponent(profile));
    const data = await res.json();
    if (data.ok && data.models) { modelCache[profile] = data.models; return data.models; }
  } catch (e) {}
  return null;
}
function modelCatalogCard(profile) {
  return document.querySelector('.model-catalog-card[data-model-profile="' + profile + '"]');
}
function showModelCatalogError(card, message) {
  const errEl = card.querySelector('.model-catalog-error');
  errEl.hidden = false;
  errEl.textContent = message;
}
function updateModelCatalogCounts(profile) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  const models = modelCache[profile] || [];
  const total = models.length;
  const enabledCount = models.filter(m => m.enabled).length;
  const tabBtn = document.querySelector(`[data-model-profile-tab="${profile}"]`);
  if (tabBtn) {
    const countEl = tabBtn.querySelector('.models-tab-count');
    if (countEl) countEl.textContent = card.dataset.loaded === '1' ? String(enabledCount) : '';
  }
  const summaryEl = card.querySelector('.model-summary');
  if (summaryEl) {
    if (card.dataset.loaded === '1') {
      summaryEl.textContent = `${profile} 已啟用 ${enabledCount} / ${total}`;
    } else {
      summaryEl.textContent = `${profile} 尚未載入`;
    }
  }
}
function renderModelCatalogCard(profile) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  const listEl = card.querySelector('.model-catalog-list');
  const emptyEl = card.querySelector('.model-catalog-empty');
  const showAllBtn = card.querySelector('.model-show-all');
  const searchInput = card.querySelector('.model-search');

  const models = modelCache[profile] || [];
  updateModelCatalogCounts(profile);

  if (card.dataset.loaded !== '1') {
    listEl.innerHTML = '';
    emptyEl.hidden = false;
    emptyEl.textContent = profile === 'claude-code' ? '載入中…' : '尚未載入，按刷新查看目前快取';
    return;
  }

  if (models.length === 0) {
    listEl.innerHTML = '';
    emptyEl.hidden = false;
    emptyEl.textContent = '目前沒有模型';
    return;
  }

  const showAll = showAllBtn?.getAttribute('aria-pressed') === 'true';
  const query = (searchInput?.value || '').trim().toLowerCase();

  const filtered = models.filter(m => {
    if (!showAll && !query && !m.enabled) return false;
    if (query) {
      const matchId = m.id.toLowerCase().includes(query);
      const matchLabel = (m.label || '').toLowerCase().includes(query);
      if (!matchId && !matchLabel) return false;
    }
    return true;
  });

  if (filtered.length === 0) {
    listEl.innerHTML = '';
    emptyEl.hidden = false;
    if (query) {
      emptyEl.textContent = '沒有符合「' + query + '」的模型。';
    } else if (!showAll) {
      emptyEl.textContent = '沒有已啟用的模型，按「顯示全部」查看所有模型。';
    } else {
      emptyEl.textContent = '目前沒有模型';
    }
    return;
  }

  emptyEl.hidden = true;
  let html = '';
  for (const m of filtered) {
    const disabledClass = m.enabled ? '' : ' model-row-disabled';
    html += '<label class="model-item-row' + disabledClass + '">' +
      '<input type="checkbox" data-toggle-model="' + escapeHtml(m.id) + '"' + (m.enabled ? ' checked' : '') +
      ' aria-label="啟用 ' + profile + ' 模型 ' + escapeHtml(m.id) + '">' +
      '<span class="model-id">' + escapeHtml(m.id) + '</span>' +
      (m.label && m.label !== m.id ? '<span class="model-label">' + escapeHtml(m.label) + '</span>' : '') +
      (m.source ? '<span class="source-badge">' + escapeHtml(m.source) + '</span>' : '') +
      (!m.enabled ? '<span class="model-disabled-badge">已停用</span>' : '') +
      '<span class="model-flash" hidden>已生效</span>' +
      '</label>';
  }
  listEl.innerHTML = html;

  for (const cb of listEl.querySelectorAll('input[data-toggle-model]')) {
    cb.addEventListener('change', () => toggleModelCatalogModel(profile, cb));
  }
}
async function loadModelCatalogCard(profile, refresh) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  if (card.dataset.loaded === '1' && !refresh) return;
  const emptyEl = card.querySelector('.model-catalog-empty');
  if (!modelCache[profile] || modelCache[profile].length === 0) {
    emptyEl.hidden = false;
    emptyEl.textContent = refresh ? '刷新中…' : (profile === 'claude-code' ? '載入中…' : emptyEl.textContent);
  }
  let url = '/api/models?profile=' + encodeURIComponent(profile);
  if (refresh) url += '&refresh=1';
  try {
    const res = await fetch(url);
    const data = await res.json();
    if (!data.ok) {
      showModelCatalogError(card, data.error || data.notice || '載入失敗');
      return;
    }
    const errEl = card.querySelector('.model-catalog-error');
    if (errEl) {
      errEl.hidden = true;
      errEl.textContent = '';
    }
    if (data.notice) showModelCatalogError(card, data.notice);
    modelCache[profile] = data.models || [];
    card.dataset.loaded = '1';
    renderModelCatalogCard(profile);
  } catch (e) {
    showModelCatalogError(card, '載入失敗');
  }
}
async function refreshModelCatalog(profile, btn) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  const prevText = btn.textContent;
  btn.setAttribute('disabled', 'disabled');
  btn.textContent = '刷新中…';
  await loadModelCatalogCard(profile, true);
  btn.removeAttribute('disabled');
  btn.textContent = prevText;
}
async function toggleModelCatalogModel(profile, checkbox) {
  const modelId = checkbox.getAttribute('data-toggle-model');
  const enabled = checkbox.checked;
  const prev = !enabled;
  const row = checkbox.closest('.model-item-row');
  const card = modelCatalogCard(profile);
  try {
    const res = await fetch('/api/models/toggle', {
      method: 'PUT',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ profile, model_id: modelId, enabled }),
    });
    const data = await res.json();
    if (!res.ok || !data.ok) {
      checkbox.checked = prev;
      showModelCatalogError(card, data.error || '更新失敗');
      return;
    }
    if (modelCache[profile]) {
      for (const m of modelCache[profile]) {
        if (m.id === modelId) m.enabled = enabled;
      }
    }
    if (row) {
      row.classList.toggle('model-row-disabled', !enabled);
      let badge = row.querySelector('.model-disabled-badge');
      if (!enabled) {
        if (!badge) {
          badge = document.createElement('span');
          badge.className = 'model-disabled-badge';
          badge.textContent = '已停用';
          row.insertBefore(badge, row.querySelector('.model-flash'));
        }
      } else if (badge) {
        badge.remove();
      }
      const flash = row.querySelector('.model-flash');
      if (flash) {
        flash.hidden = false;
        setTimeout(() => { flash.hidden = true; }, 1600);
      }
    }
    updateModelCatalogCounts(profile);
    const errEl = card.querySelector('.model-catalog-error');
    errEl.hidden = true;
    errEl.textContent = '';
  } catch (e) {
    checkbox.checked = prev;
    showModelCatalogError(card, '更新失敗');
  }
}

function selectModelProfileTab(profile) {
  for (const tab of document.querySelectorAll('[data-model-profile-tab]')) {
    const p = tab.getAttribute('data-model-profile-tab');
    const selected = p === profile;
    tab.setAttribute('aria-selected', selected ? 'true' : 'false');
    tab.classList.toggle('active', selected);
  }
  for (const card of document.querySelectorAll('.model-catalog-card')) {
    const p = card.getAttribute('data-model-profile');
    card.hidden = p !== profile;
  }
}

for (const tab of document.querySelectorAll('[data-model-profile-tab]')) {
  tab.addEventListener('click', () => {
    selectModelProfileTab(tab.getAttribute('data-model-profile-tab'));
  });
}

for (const card of document.querySelectorAll('.model-catalog-card')) {
  const showAllBtn = card.querySelector('.model-show-all');
  if (showAllBtn) {
    showAllBtn.addEventListener('click', () => {
      const pressed = showAllBtn.getAttribute('aria-pressed') === 'true';
      showAllBtn.setAttribute('aria-pressed', pressed ? 'false' : 'true');
      showAllBtn.classList.toggle('active', !pressed);
      showAllBtn.textContent = pressed ? '顯示全部' : '只看啟用';
      const profile = card.getAttribute('data-model-profile');
      renderModelCatalogCard(profile);
    });
  }
  const searchInput = card.querySelector('.model-search');
  if (searchInput) {
    searchInput.addEventListener('input', () => {
      const profile = card.getAttribute('data-model-profile');
      renderModelCatalogCard(profile);
    });
  }
}

for (const btn of document.querySelectorAll('[data-refresh-profile]')) {
  btn.addEventListener('click', () => refreshModelCatalog(btn.getAttribute('data-refresh-profile'), btn));
}

function populateModelSelect(sel, profile, currentValue) {
  sel.replaceChildren(new Option('（預設）', ''));
  if (currentValue) sel.appendChild(new Option(currentValue, currentValue, true, true));
  const request = String((Number(sel.dataset.request) || 0) + 1);
  sel.dataset.request = request;
  fetchModels(profile).then(models => {
    if (sel.dataset.request !== request) return;
    const selected = sel.value;
    sel.innerHTML = '<option value="">（預設）</option>';
    if (models) {
      for (const m of models.filter(m => m.enabled)) {
        const opt = document.createElement('option');
        opt.value = m.id; opt.textContent = m.label || m.id;
        sel.appendChild(opt);
      }
    }
    if (selected) {
      const exists = Array.from(sel.options).some(o => o.value === selected);
      if (!exists) { const opt = document.createElement('option'); opt.value = selected; opt.textContent = selected; sel.appendChild(opt); }
      sel.value = selected;
    }
  });
}
