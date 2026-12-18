/** 控制台即時事件分派：單一 EventSource、主題處理、斷線保底輪詢。 */

const LIVE_TOPICS = [
  'todos',
  'todo-sync',
  'schedules',
  'inbox',
  'advice-thread',
  'memory',
  'projects',
  'sessions',
  'settings',
  'status',
  'brain',
  'logs',
  'onboarding',
  'studios',
];

const liveHandlers = Object.create(null);
let liveSource = null;
let liveFallbackTimer = null;
let liveConnected = false;
let liveEverOpened = false;
let liveDisconnectLabel = false;

function liveFallbackMs() {
  return Number(window.__LIVE_FALLBACK_MS) > 0 ? Number(window.__LIVE_FALLBACK_MS) : 30000;
}

function onLiveEvent(topic, handler) {
  if (!liveHandlers[topic]) liveHandlers[topic] = [];
  liveHandlers[topic].push(handler);
}

function runLiveHandlers(topic) {
  const list = liveHandlers[topic] || [];
  for (let i = 0; i < list.length; i++) {
    try {
      list[i](topic);
    } catch (err) {
      console.error('[events]', topic, err);
    }
  }
}

function runAllLiveHandlers() {
  const seen = new Set();
  const topics = Object.keys(liveHandlers);
  for (let t = 0; t < topics.length; t++) {
    const list = liveHandlers[topics[t]] || [];
    for (let i = 0; i < list.length; i++) {
      const fn = list[i];
      if (seen.has(fn)) continue;
      seen.add(fn);
      try {
        fn('resync');
      } catch (err) {
        console.error('[events] resync', err);
      }
    }
  }
}

function setLiveDisconnectedUi(disconnected) {
  const runtime = typeof el === 'function' ? el('shell-runtime') : null;
  if (!runtime) return;
  if (disconnected) {
    liveDisconnectLabel = true;
    runtime.dataset.liveDown = '1';
    runtime.textContent = '連線中斷，重新連線中…';
    runtime.dataset.mode = 'offline';
  } else {
    liveDisconnectLabel = false;
    delete runtime.dataset.liveDown;
  }
}

function startLiveFallbackPoll() {
  if (liveFallbackTimer) return;
  liveFallbackTimer = setInterval(runAllLiveHandlers, liveFallbackMs());
}

function stopLiveFallbackPoll() {
  if (!liveFallbackTimer) return;
  clearInterval(liveFallbackTimer);
  liveFallbackTimer = null;
}

function handleLiveMessage(topic) {
  if (topic === 'hello') return;
  if (topic === 'resync') {
    runAllLiveHandlers();
    return;
  }
  runLiveHandlers(topic);
}

function startLiveEvents() {
  if (liveSource) return;
  liveSource = new EventSource('/api/events');
  for (let i = 0; i < LIVE_TOPICS.length; i++) {
    const topic = LIVE_TOPICS[i];
    liveSource.addEventListener(topic, function () {
      handleLiveMessage(topic);
    });
  }
  liveSource.addEventListener('hello', function () {
    handleLiveMessage('hello');
  });
  liveSource.addEventListener('resync', function () {
    handleLiveMessage('resync');
  });
  liveSource.onopen = function () {
    const reconnected = liveEverOpened && !liveConnected;
    liveConnected = true;
    liveEverOpened = true;
    stopLiveFallbackPoll();
    setLiveDisconnectedUi(false);
    if (reconnected) runAllLiveHandlers();
  };
  liveSource.onerror = function () {
    liveConnected = false;
    setLiveDisconnectedUi(true);
    startLiveFallbackPoll();
  };
}

window.__emitLiveEvent = handleLiveMessage;
window.__liveDisconnect = function () {
  if (liveSource && liveSource.onerror) liveSource.onerror(new Event('error'));
};
window.__liveReconnect = function () {
  if (liveSource) {
    liveConnected = false;
    if (liveSource.onopen) liveSource.onopen(new Event('open'));
  }
};
window.__liveFallbackActive = function () {
  return liveFallbackTimer != null;
};
