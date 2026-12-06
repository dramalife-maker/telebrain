// 通行證與 API：通行證只放在這個檔案的變數，不寫進網址、cookie 或瀏覽器儲存空間。
const MINI_REFRESH_MARGIN_MS = 10 * 60 * 1000;
const MINI_REFRESH_CHECK_MS = 30 * 1000;
const MINI_FATAL_TEXT = '請關閉後重新打開 Mini App';
const MINI_RATE_LIMITED_TEXT = '操作太頻繁，稍後再試';

const miniSession = { token: '', expiresAt: 0, ended: false };
let miniRefreshPromise = null;
let miniRefreshTimer = null;

// MiniApiError 是 API 回的錯誤：message 是可以直接顯示的文字，status 是 HTTP 狀態（網路失敗為 0）。
class MiniApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

function miniEl(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}

function miniWebApp() {
  return (window.Telegram && window.Telegram.WebApp) || null;
}

function miniSessionTokenText(body) {
  return body && body.ok && body.token ? body : null;
}

function miniAdoptToken(body) {
  miniSession.token = body.token;
  miniSession.expiresAt = Date.parse(body.expires_at) || 0;
}

// miniStartSession 用 Telegram 的 initData 換通行證；失敗回 false。
async function miniStartSession(initData) {
  try {
    const response = await fetch('/mini/api/session', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ init_data: initData }),
    });
    const body = miniSessionTokenText(await response.json().catch(() => null));
    if (!response.ok || !body) return false;
    miniAdoptToken(body);
  } catch (_) {
    return false;
  }
  clearInterval(miniRefreshTimer);
  miniRefreshTimer = setInterval(miniEnsureFresh, MINI_REFRESH_CHECK_MS);
  return true;
}

// miniRefresh 換一張新通行證；舊的立刻作廢。401（登入超過 8 小時）或失敗回 false 並結束這次工作階段。
function miniRefresh() {
  if (miniRefreshPromise) return miniRefreshPromise;
  miniRefreshPromise = (async () => {
    try {
      const response = await fetch('/mini/api/session/refresh', { method: 'POST', headers: { Authorization: 'Bearer ' + miniSession.token } });
      const body = miniSessionTokenText(await response.json().catch(() => null));
      if (response.ok && body) {
        miniAdoptToken(body);
        return true;
      }
      if (response.status !== 401) return false;
    } catch (_) {
      return false;
    }
    miniEndSession();
    return false;
  })().finally(() => { miniRefreshPromise = null; });
  return miniRefreshPromise;
}

// miniEnsureFresh 在通行證剩不到 10 分鐘時續期。
async function miniEnsureFresh() {
  if (miniSession.ended || !miniSession.token) return;
  if (miniSession.expiresAt - Date.now() < MINI_REFRESH_MARGIN_MS) await miniRefresh();
}

function miniEndSession() {
  miniSession.ended = true;
  miniSession.token = '';
  clearInterval(miniRefreshTimer);
  miniShowFatal('驗證失敗', MINI_FATAL_TEXT);
}

async function miniFetch(path, options = {}) {
  if (miniSession.ended) throw new MiniApiError(MINI_FATAL_TEXT, 401);
  await miniEnsureFresh();
  const send = () => fetch(path, { ...options, headers: { ...(options.headers || {}), Authorization: 'Bearer ' + miniSession.token } });
  let response;
  try {
    response = await send();
    if (response.status === 401 && !miniSession.ended && await miniRefresh()) response = await send();
  } catch (_) {
    throw new MiniApiError('網路錯誤，請稍後再試', 0);
  }
  if (response.status === 401) {
    if (!miniSession.ended) miniEndSession();
    throw new MiniApiError(MINI_FATAL_TEXT, 401);
  }
  return response;
}

// miniApi 呼叫白名單 API（path 不含 /mini/api）並回傳解開的 JSON；失敗丟 MiniApiError。
async function miniApi(method, path, body) {
  const options = { method };
  if (body !== undefined) {
    options.headers = { 'Content-Type': 'application/json' };
    options.body = JSON.stringify(body);
  }
  const response = await miniFetch('/mini/api' + path, options);
  const data = await response.json().catch(() => ({}));
  if (!response.ok || data.ok === false) {
    // Telegram 要求暫緩的 429 有自己的說明；其餘的 429 是這裡的頻率限制
    if (response.status === 429 && !String(data.error || '').startsWith('Telegram')) throw new MiniApiError(MINI_RATE_LIMITED_TEXT, 429);
    throw new MiniApiError(data.error || '操作失敗（HTTP ' + response.status + '）', response.status);
  }
  return data;
}

// miniBlobUrl 以通行證取圖並回傳 blob: 網址；用完要 URL.revokeObjectURL。
async function miniBlobUrl(path) {
  const response = await miniFetch('/mini/api' + path);
  if (!response.ok) throw new MiniApiError('無法讀取圖片', response.status);
  return URL.createObjectURL(await response.blob());
}
