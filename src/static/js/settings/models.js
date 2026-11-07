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
function invalidateModelCache(profile) {
  delete modelCache[profile];
}
function modelCatalogCard(profile) {
  return document.querySelector('.model-catalog-card[data-model-profile="' + profile + '"]');
}
function renderModelCatalogTable(card, models) {
  const listEl = card.querySelector('.model-catalog-list');
  const emptyEl = card.querySelector('.model-catalog-empty');
  const errEl = card.querySelector('.model-catalog-error');
  errEl.hidden = true;
  errEl.textContent = '';
  if (!models || models.length === 0) {
    listEl.innerHTML = '';
    emptyEl.hidden = false;
    emptyEl.textContent = '目前沒有模型';
    return;
  }
  emptyEl.hidden = true;
  const profile = card.getAttribute('data-model-profile');
  let html = '<table class="model-catalog-table"><thead><tr>' +
    '<th>Model ID</th><th>Label</th><th>來源</th><th>啟用</th></tr></thead><tbody>';
  for (const m of models) {
    const rowClass = m.enabled ? '' : ' class="model-row-disabled"';
    html += '<tr' + rowClass + '>' +
      '<td>' + escapeHtml(m.id) + '</td>' +
      '<td>' + escapeHtml(m.label || m.id) + '</td>' +
      '<td><span class="source-badge">' + escapeHtml(m.source) + '</span></td>' +
      '<td><input type="checkbox" data-toggle-model="' + escapeHtml(m.id) + '"' +
      (m.enabled ? ' checked' : '') + '></td></tr>';
  }
  html += '</tbody></table>';
  listEl.innerHTML = html;
  for (const cb of listEl.querySelectorAll('input[data-toggle-model]')) {
    cb.setAttribute('aria-label', '啟用 ' + profile + ' 模型 ' + cb.getAttribute('data-toggle-model'));
    cb.addEventListener('change', () => toggleModelCatalogModel(profile, cb));
  }
}
function showModelCatalogError(card, message) {
  const errEl = card.querySelector('.model-catalog-error');
  errEl.hidden = false;
  errEl.textContent = message;
}
async function loadModelCatalogCard(profile, refresh) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  if (card.dataset.loaded === '1' && !refresh) return;
  const emptyEl = card.querySelector('.model-catalog-empty');
  emptyEl.hidden = false;
  emptyEl.textContent = refresh ? '刷新中…' : (profile === 'claude-code' ? '載入中…' : emptyEl.textContent);
  let url = '/api/models?profile=' + encodeURIComponent(profile);
  if (refresh) url += '&refresh=1';
  try {
    const res = await fetch(url);
    const data = await res.json();
    if (!data.ok) {
      showModelCatalogError(card, data.error || data.notice || '載入失敗');
      return;
    }
    if (data.notice) showModelCatalogError(card, data.notice);
    modelCache[profile] = data.models;
    renderModelCatalogTable(card, data.models);
    card.dataset.loaded = '1';
  } catch (e) {
    showModelCatalogError(card, '載入失敗');
  }
}
async function refreshModelCatalog(profile, btn) {
  const card = modelCatalogCard(profile);
  if (!card) return;
  const prevText = btn.textContent;
  btn.disabled=true;
  btn.textContent = '刷新中…';
  await loadModelCatalogCard(profile, true);
  btn.disabled = false;
  btn.textContent = prevText;
}
async function toggleModelCatalogModel(profile, checkbox) {
  const modelId = checkbox.getAttribute('data-toggle-model');
  const enabled = checkbox.checked;
  const prev = !enabled;
  const row = checkbox.closest('tr');
  try {
    const res = await fetch('/api/models/toggle', {
      method: 'PUT',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ profile, model_id: modelId, enabled }),
    });
    const data = await res.json();
    if (!res.ok || !data.ok) {
      checkbox.checked = prev;
      showModelCatalogError(modelCatalogCard(profile), data.error || '更新失敗');
      return;
    }
    invalidateModelCache(profile);
    if (modelCache[profile]) {
      for (const m of modelCache[profile]) {
        if (m.id === modelId) m.enabled = enabled;
      }
    }
    if (row) row.classList.toggle('model-row-disabled', !enabled);
    const errEl = modelCatalogCard(profile).querySelector('.model-catalog-error');
    errEl.hidden = true;
    errEl.textContent = '';
  } catch (e) {
    checkbox.checked = prev;
    showModelCatalogError(modelCatalogCard(profile), '更新失敗');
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

