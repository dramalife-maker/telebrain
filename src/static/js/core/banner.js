function showBanner(kind, text) {
  banner.className = kind;
  banner.textContent = text;
}
function clearBanner() { banner.className = ''; banner.textContent = ''; }
