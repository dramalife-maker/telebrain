// 控制台對自家 API 的 JSON 請求。
const REQUEST_OFFLINE_TEXT = '無法連線，請確認服務仍在運行後再試';

// RequestError 是 requestJSON 丟出的錯誤：message 可直接顯示，status 是 HTTP 狀態（連不上時是 0），body 是讀到的本文。
class RequestError extends Error {
  constructor(message, status, body) {
    super(message);
    this.status = status;
    this.body = body;
  }
}

// requestJSON 送出請求並回傳 JSON 本文（讀不到本文時是 {}）；body 不是 undefined 時以 JSON 送出。
// 回應不是 2xx 或本文的 ok 是 false 時丟 RequestError，訊息取本文的 errors[0].message 或 error，
// 都沒有時是「fallback（HTTP 狀態）」；連不上伺服器時訊息是 REQUEST_OFFLINE_TEXT。
async function requestJSON(url, { method = 'GET', body, headers, fallback = '操作失敗' } = {}) {
  const options = { method, headers: { ...headers } };
  if (body !== undefined) {
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch(url, options);
  } catch (_) {
    throw new RequestError(REQUEST_OFFLINE_TEXT, 0, {});
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok || data.ok === false) {
    const message = data.errors?.[0]?.message || data.error || fallback + '（HTTP ' + res.status + '）';
    throw new RequestError(message, res.status, data);
  }
  return data;
}
