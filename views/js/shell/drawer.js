// 右側抽屜（#<name>-drawer-overlay，在 .shell 外，內含 #<name>-drawer-shade 與 #<name>-drawer-close）的共用開關。
// 打開時 .shell 設為 inert；按遮罩、關閉鈕或 Escape 要求關閉：busy 時不動作，有未儲存的修改先確認放棄。

// confirmDiscardChanges 用共用確認框問要不要放棄未儲存的修改；按「放棄」呼叫 onDiscard。
function confirmDiscardChanges(onDiscard, title = '放棄未儲存的修改？') {
  openConfirmDialog({
    title,
    body: '關閉後這次的修改不會保留。',
    confirmLabel: '放棄',
    cancelLabel: '繼續編輯',
    danger: true,
    onConfirm: onDiscard,
  });
}

// setupDrawer 接上抽屜的關閉方式、離開頁面前的提醒與 inert 維持；回傳 show、hide 與 requestClose。
// isOpen、isBusy、isDirty 是抽屜目前的狀態，close 是真正關閉（呼叫 hide）的函式。
function setupDrawer(name, { isOpen, isBusy, isDirty, close }) {
  const overlay = el(name + '-drawer-overlay');
  const shell = () => document.querySelector('.shell');
  const requestClose = () => {
    if (!isOpen() || isBusy()) return;
    if (isDirty()) confirmDiscardChanges(close);
    else close();
  };
  el(name + '-drawer-close').onclick = requestClose;
  el(name + '-drawer-shade').onclick = requestClose;
  overlay.addEventListener('keydown', event => {
    if (event.key !== 'Escape' || event.isComposing) return;
    event.preventDefault();
    event.stopPropagation();
    requestClose();
  });
  // 確認框關閉時解除 .shell 的 inert；抽屜開著時必須維持。
  new MutationObserver(() => {
    if (isOpen() && el('settings-apply-overlay').hidden) shell().inert = true;
  }).observe(el('settings-apply-overlay'), { attributes: true, attributeFilter: ['hidden'] });
  window.addEventListener('beforeunload', event => {
    if (isDirty()) {
      event.preventDefault();
      event.returnValue = '';
    }
  });
  return {
    show() {
      overlay.hidden = false;
      shell().inert = true;
    },
    // focus 在下一輪才呼叫：確認框關閉時也會移動焦點，這裡必須排在它後面。
    hide(focus) {
      overlay.hidden = true;
      shell().inert = false;
      if (focus) setTimeout(focus, 0);
    },
    requestClose,
  };
}
