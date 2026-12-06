// 手機 Mini App 區：監聽狀態（取自 GET /api/status 的 miniapp）與 Cloudflare Tunnel 步驟。
// 步驟的指令隨畫面上的連接埠與對外網址更新；步驟列用 brain-setup.js 的 brainStepList（含複製按鈕）。
let miniAppStatus = null;

function miniAppStatusText(status) {
  if (!status || !status.enabled) return '未啟用';
  if (status.running) return '執行中（' + status.address + '）';
  if (status.error) return '啟動失敗：' + status.error;
  return '啟動中…';
}

// miniAppSteps 是 Tunnel 的設定步驟；port 是本機連接埠，publicUrl 是畫面上的對外網址（可能還沒填）。
function miniAppSteps(port, publicUrl) {
  let hostname = '<子網域>';
  try {
    hostname = new URL(publicUrl).hostname || hostname;
  } catch (_) {
    // 還沒填或填的不是網址：指令裡保留 <子網域> 讓使用者自己換
  }
  return [
    { text: '登入 Cloudflare', command: 'cloudflared tunnel login' },
    { text: '建立 Tunnel', command: 'cloudflared tunnel create telebrain' },
    { text: '把網域指到這個 Tunnel', command: 'cloudflared tunnel route dns telebrain ' + hostname },
    { text: '在 cloudflared 設定檔（config.yml）的 ingress 把網域轉到本機', command: 'service: http://127.0.0.1:' + (port || '<連接埠>') },
    { text: '安裝成服務', command: 'cloudflared service install' },
  ];
}

function renderMiniAppSection() {
  setText('miniapp-status', miniAppStatusText(miniAppStatus));
  el('miniapp-steps').replaceChildren(brainStepList(miniAppSteps(val('f-miniapp.port').trim(), val('f-miniapp.public_url').trim())));
}

// renderMiniAppStatus 記下目前的監聽狀態（status 為 null 代表未知）並重畫。
function renderMiniAppStatus(status) {
  miniAppStatus = status || null;
  renderMiniAppSection();
}

for (const id of ['f-miniapp.port', 'f-miniapp.public_url']) el(id).addEventListener('input', renderMiniAppSection);
