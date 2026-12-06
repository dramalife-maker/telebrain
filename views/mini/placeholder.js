// 佔位頁：把 Telegram 給的 initData 換成通行證，顯示驗證結果。通行證只留在這個變數，不寫進網址或瀏覽器儲存空間。
(function () {
  const status = document.getElementById('status');
  const webApp = window.Telegram && window.Telegram.WebApp;
  if (!webApp || !webApp.initData) {
    status.textContent = '請從 Telegram 開啟';
    return;
  }
  webApp.ready();
  fetch('/mini/api/session', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ init_data: webApp.initData }),
  }).then(function (response) {
    return response.ok ? response.json() : null;
  }).then(function (body) {
    status.textContent = body && body.token ? '驗證成功' : '驗證失敗';
  }).catch(function () {
    status.textContent = '無法連線';
  });
})();
