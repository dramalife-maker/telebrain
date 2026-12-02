// 日期／時間欄位的空白狀態標記：空白時在 <input> 設 data-empty，由 shell.css 顯示固定中文提示。
// 涵蓋 type 為 date、time、datetime-local 的欄位；用 input／change 事件、程式寫入 value、動態加入的節點三條路徑同步。
(function () {
  const SELECTOR = 'input[type="date"], input[type="time"], input[type="datetime-local"]';

  function syncDateInput(input) {
    if (input.value === '') input.setAttribute('data-empty', '');
    else input.removeAttribute('data-empty');
  }

  function syncWithin(root) {
    if (root.nodeType !== 1) return;
    if (root.matches(SELECTOR)) syncDateInput(root);
    for (const input of root.querySelectorAll(SELECTOR)) syncDateInput(input);
  }

  const valueDescriptor = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
  Object.defineProperty(HTMLInputElement.prototype, 'value', {
    configurable: true,
    enumerable: valueDescriptor.enumerable,
    get() { return valueDescriptor.get.call(this); },
    set(value) {
      valueDescriptor.set.call(this, value);
      if (this.matches(SELECTOR)) syncDateInput(this);
    },
  });

  function onFieldEvent(event) {
    if (event.target instanceof HTMLInputElement && event.target.matches(SELECTOR)) syncDateInput(event.target);
  }
  document.addEventListener('input', onFieldEvent, true);
  document.addEventListener('change', onFieldEvent, true);

  new MutationObserver(records => {
    for (const record of records) {
      for (const node of record.addedNodes) syncWithin(node);
    }
  }).observe(document.documentElement, { childList: true, subtree: true });

  syncWithin(document.documentElement);
})();
