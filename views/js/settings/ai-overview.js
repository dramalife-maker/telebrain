// 設定的「AI 總覽」與大腦頁的開場說明對話框。
// 總覽的資料來自表單（Provider 清單、Agent 列、大腦欄位）與 providers.js 的安裝偵測；本檔不儲存任何設定。

// 清單在表單內，每次重建都會觸發表單的 MutationObserver；內容沒變時不能重建。
let aiOverviewSignature = '';

function renderAiOverview() {
  const providers = providerList();
  setText('ai-providers-count', providers.length + ' 個');
  const list = el('ai-providers-list');
  const signature = JSON.stringify(providers.map(provider => [provider.id, provider.name, providerInfo(provider.kind)?.installed ?? null]));
  if (signature !== aiOverviewSignature) {
    aiOverviewSignature = signature;
    renderAiProviderItems(list, providers);
  }
  setText('ai-agents-count', el('agent-rows').querySelectorAll('.item-row').length + ' 個');
  setText('ai-brain-agent', val('f-brain.agent') || '未設定');
  const model = el('f-brain.model').selectedOptions[0]?.textContent || '預設';
  setText('ai-brain-detail', '模型：' + (val('f-brain.model') ? model : '預設') + '・稱呼：' + (val('f-brain.operator_salutation') || '未設定'));
}

function renderAiProviderItems(list, providers) {
  list.replaceChildren();
  for (const provider of providers) {
    const info = providerInfo(provider.kind);
    const item = document.createElement('li');
    item.dataset.providerId = String(provider.id);
    const name = document.createElement('span');
    name.className = 'ai-provider-name';
    name.textContent = provider.name;
    const badge = document.createElement('span');
    badge.className = 'ai-install-badge';
    badge.dataset.installed = info ? String(info.installed) : '';
    badge.textContent = info ? (info.installed ? '已安裝' : '未安裝') : '檢查中';
    item.append(name, badge);
    list.appendChild(item);
  }
}

// 進入 AI 總覽時重新偵測各 Provider 的安裝狀態。
async function openAiOverview() {
  renderAiOverview();
  await detectProviders();
  if (settingsSection === 'ai-overview') renderAiOverview();
}

for (const link of document.querySelectorAll('[data-goto-section]')) {
  link.addEventListener('click', () => showSection(link.dataset.gotoSection));
}

function setBrainBriefingDialog(open) {
  el('brain-briefing-overlay').hidden = !open;
  if (open) el('f-brain.briefing').focus();
  else el('brain-briefing-open').focus();
}

el('brain-briefing-open').addEventListener('click', () => setBrainBriefingDialog(true));
el('brain-briefing-close').addEventListener('click', () => setBrainBriefingDialog(false));
el('brain-briefing-overlay').addEventListener('keydown', event => {
  if (event.key === 'Escape') {
    event.preventDefault();
    setBrainBriefingDialog(false);
  }
});
