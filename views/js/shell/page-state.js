const TOOL_DISPLAY_NAMES = {
  overview: '總覽',
  calendar: '行事曆',
  inbox: '收件匣',
  schedule: '自動化',
  data: '情境',
  usage: '用量',
  studios: '工作室',
  settings: '設定',
};

const toolLoadingTimers = {};
const toolLoadingGeneration = {};
const toolRetryCallbacks = {};

function getToolDisplayName(tool) {
  return TOOL_DISPLAY_NAMES[tool] || tool;
}

function getToolStateContainer(tool) {
  return document.getElementById('tool-state-' + tool);
}

function showToolLoading(tool) {
  const container = getToolStateContainer(tool);
  if (!container) return;
  let loading = container.querySelector('.tool-loading');
  if (!loading) {
    loading = document.createElement('div');
    loading.className = 'tool-loading';
    loading.setAttribute('role', 'status');

    const progress = document.createElement('progress');
    progress.setAttribute('aria-label', '載入中');

    const text = document.createElement('span');
    text.className = 'tool-loading-text';
    text.textContent = '載入中…';

    loading.appendChild(progress);
    loading.appendChild(text);
    container.prepend(loading);
  }
}

function hideToolLoading(tool) {
  const container = getToolStateContainer(tool);
  if (!container) return;
  const loading = container.querySelector('.tool-loading');
  if (loading) loading.remove();
}

// 同一個 tool 只讓最新一次載入關掉指示器與計時器。
async function withToolLoading(tool, loadFn) {
  const generation = (toolLoadingGeneration[tool] || 0) + 1;
  toolLoadingGeneration[tool] = generation;
  if (toolLoadingTimers[tool]) {
    clearTimeout(toolLoadingTimers[tool]);
    delete toolLoadingTimers[tool];
  }
  const timer = setTimeout(() => {
    if (toolLoadingGeneration[tool] !== generation) return;
    showToolLoading(tool);
  }, 300);
  toolLoadingTimers[tool] = timer;

  try {
    const result = await loadFn();
    if (toolLoadingGeneration[tool] !== generation) return result;
    clearTimeout(timer);
    delete toolLoadingTimers[tool];
    hideToolLoading(tool);
    clearToolError(tool);
    return result;
  } catch (err) {
    if (toolLoadingGeneration[tool] !== generation) return;
    clearTimeout(timer);
    delete toolLoadingTimers[tool];
    hideToolLoading(tool);
    throw err;
  }
}

function showToolError(tool, reason, retryFn) {
  if (retryFn) {
    toolRetryCallbacks[tool] = retryFn;
  }
  const container = getToolStateContainer(tool);
  if (!container) return;
  clearToolError(tool);

  const block = document.createElement('div');
  block.className = 'tool-error-block';
  block.setAttribute('role', 'alert');

  const text = document.createElement('span');
  text.className = 'tool-error-text';
  let reasonText = '';
  if (reason) {
    if (typeof reason === 'string') reasonText = reason;
    else if (reason.message) reasonText = reason.message;
    else if (reason.error) reasonText = reason.error;
  }
  if (!reasonText) reasonText = '請確認服務仍在運行';
  text.textContent = '無法載入' + getToolDisplayName(tool) + '：' + reasonText;

  const retryBtn = document.createElement('button');
  retryBtn.type = 'button';
  retryBtn.className = 'tool-error-retry';
  decorateButton(retryBtn, { icon: 'refresh', label: '重試' });
  retryBtn.dataset.tipAlign = 'end';
  retryBtn.addEventListener('click', () => {
    const cb = toolRetryCallbacks[tool];
    if (cb) cb();
  });

  block.appendChild(text);
  block.appendChild(retryBtn);
  container.appendChild(block);
}

function clearToolError(tool) {
  const container = getToolStateContainer(tool);
  if (!container) return;
  const oldAlerts = container.querySelectorAll('.tool-error-block');
  for (const alert of oldAlerts) {
    alert.remove();
  }
}
