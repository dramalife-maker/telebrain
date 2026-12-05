// 橫幅每換一次內容就換一個編號
let bannerSerial = 0;
// showBanner 回傳這一則的編號。
function showBanner(kind, text) {
  banner.className = kind;
  banner.textContent = text;
  return ++bannerSerial;
}
function clearBanner() { banner.className = ''; banner.textContent = ''; bannerSerial++; }
// isShownBanner 回報 serial 那一則是否還在畫面上。
function isShownBanner(serial) { return serial === bannerSerial; }
