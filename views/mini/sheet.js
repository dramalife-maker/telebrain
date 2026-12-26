// 疊層（詳情頁、下方面板）、Telegram BackButton、提示列、觸覺回饋與致命訊息。
const MINI_TOAST_MS = 4000;

// miniLayers 是開著的疊層，最後一個在最上面；BackButton 關最上面那個。
const miniLayers = [];
let miniToastTimer = null;
let miniUndo = null;

function miniSyncBackButton() {
  const back = miniWebApp() && miniWebApp().BackButton;
  if (!back) return;
  if (miniLayers.length > 0) back.show();
  else back.hide();
}

function miniPushLayer(close) {
  miniLayers.push(close);
  miniSyncBackButton();
}

function miniDropLayer(close) {
  const index = miniLayers.lastIndexOf(close);
  if (index >= 0) miniLayers.splice(index, 1);
  miniSyncBackButton();
}

function miniBack() {
  const close = miniLayers[miniLayers.length - 1];
  if (close) close();
}

function miniHaptic() {
  const haptic = miniWebApp() && miniWebApp().HapticFeedback;
  if (haptic) haptic.notificationOccurred('success');
}

function miniHideToast() {
  clearTimeout(miniToastTimer);
  miniUndo = null;
  document.getElementById('mini-toast').hidden = true;
}

// miniToast 顯示提示列；undo 給了就帶「復原」，按下後執行（失敗時改顯示錯誤）。
function miniToast(text, undo, isError) {
  const toast = document.getElementById('mini-toast');
  document.getElementById('mini-toast-text').textContent = text;
  const button = document.getElementById('mini-toast-undo');
  button.hidden = !undo;
  toast.classList.toggle('err', !!isError);
  toast.hidden = false;
  miniUndo = undo || null;
  clearTimeout(miniToastTimer);
  miniToastTimer = setTimeout(miniHideToast, MINI_TOAST_MS);
}

function miniError(error) {
  miniToast(error && error.message ? error.message : String(error), null, true);
}

async function miniRunUndo() {
  const undo = miniUndo;
  miniHideToast();
  if (!undo) return;
  try {
    await undo();
  } catch (error) {
    miniError(error);
  }
}

function miniShowFatal(title, text) {
  document.getElementById('mini-fatal-title').textContent = title || '';
  document.getElementById('mini-fatal-text').textContent = text;
  document.getElementById('mini-fatal').hidden = false;
}

let miniSheetClose = null;
let miniSheetOnClose = null;

// miniOpenSheet 在畫面下方開面板；內容是 body 節點。回傳關閉函式。
function miniOpenSheet(title, body, onClose) {
  if (miniSheetClose) miniSheetClose();
  document.getElementById('mini-sheet-title').textContent = title;
  document.getElementById('mini-sheet-body').replaceChildren(body);
  document.getElementById('mini-scrim').hidden = false;
  document.getElementById('mini-sheet').hidden = false;
  miniSheetOnClose = onClose || null;
  const close = () => {
    miniDropLayer(close);
    document.getElementById('mini-scrim').hidden = true;
    document.getElementById('mini-sheet').hidden = true;
    document.getElementById('mini-sheet-body').replaceChildren();
    const done = miniSheetOnClose;
    miniSheetClose = null;
    miniSheetOnClose = null;
    if (done) done();
  };
  miniSheetClose = close;
  miniPushLayer(close);
  return close;
}

function miniCloseSheet() {
  if (miniSheetClose) miniSheetClose();
}

// miniField 是面板裡的一個欄位：標籤加輸入元件。
function miniField(label, control) {
  const wrap = makeEl('label', 'f');
  wrap.append(makeEl('span', null, label), control);
  return wrap;
}

function miniButton(text, className, onClick) {
  const button = makeEl('button', className, text);
  button.type = 'button';
  if (onClick) button.addEventListener('click', onClick);
  return button;
}

// miniTabBadge 在頁籤上顯示數量；0 不顯示。
function miniTabBadge(name, count) {
  const tab = document.querySelector('.tabs [data-tab="' + name + '"]');
  let badge = tab.querySelector('.badge');
  if (!count) {
    if (badge) badge.remove();
    return;
  }
  if (!badge) {
    badge = makeEl('span', 'badge');
    tab.appendChild(badge);
  }
  badge.textContent = String(count);
}

// miniConfirm 用 Telegram 的確認框；沒有時用瀏覽器的 confirm。
function miniConfirm(text) {
  const webApp = miniWebApp();
  if (webApp && typeof webApp.showConfirm === 'function') return new Promise(resolve => webApp.showConfirm(text, resolve));
  return Promise.resolve(window.confirm(text));
}
