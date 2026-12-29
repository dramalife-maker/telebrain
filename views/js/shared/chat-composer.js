// 跟 AI agent 對話的輸入框：一條圓角長條（.chat-composer）裡有 textarea（.chat-composer-input）與按鈕列
// （.chat-composer-actions）。一行時文字與按鈕同列；多於一行時 data-multiline="true"，文字佔滿一列、按鈕換到下一列。
// 長高上限與樣式在 pages.css、mini.css 的 .chat-composer*；這裡只管行為，不讀頁面狀態、不呼叫 API。

// 單行時 textarea 的高度：行高加上下內距。
function chatComposerLineHeight(input) {
  const style = getComputedStyle(input);
  const line = parseFloat(style.lineHeight);
  return (Number.isFinite(line) ? line : parseFloat(style.fontSize) * 1.5) + parseFloat(style.paddingTop) + parseFloat(style.paddingBottom);
}

// chatComposerSync 依內容設定 data-multiline 與 textarea 高度；沒有排版（隱藏）時不動。
function chatComposerSync(bar) {
  const input = bar.querySelector('.chat-composer-input');
  if (!input || bar.offsetWidth === 0) return;
  // 先用一列的版面量：換行與折行都算多行，多行版面變寬後不會回頭判成一行
  delete bar.dataset.multiline;
  input.style.height = 'auto';
  if (input.scrollHeight > chatComposerLineHeight(input) + 1) bar.dataset.multiline = 'true';
  input.style.height = 'auto';
  input.style.height = input.scrollHeight + 'px';
}

// setupChatComposer 接上自動長高與鍵盤：Enter 呼叫 onSubmit、Shift+Enter 換行；輸入法組字中的 Enter 不送；
// 空白內容與 isDisabled() 為真時不送。beforeKey(event) 回 true 代表事件已被別處（例如指令選單）處理。
// 程式寫入 textarea.value（包含清空）也會重算高度。
function setupChatComposer(bar, { onSubmit, isDisabled = () => false, beforeKey = () => false }) {
  const input = bar.querySelector('.chat-composer-input');
  const valueProperty = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value');
  Object.defineProperty(input, 'value', {
    configurable: true,
    get() { return valueProperty.get.call(this); },
    set(next) {
      valueProperty.set.call(this, next);
      chatComposerSync(bar);
    },
  });
  input.addEventListener('input', () => chatComposerSync(bar));
  input.addEventListener('keydown', event => {
    if (event.isComposing || event.keyCode === 229) return;
    if (beforeKey(event)) return;
    if (event.key !== 'Enter' || event.shiftKey) return;
    event.preventDefault();
    if (input.disabled || isDisabled() || input.value.trim() === '') return;
    onSubmit();
  });
  if (typeof ResizeObserver === 'function') {
    let width = bar.offsetWidth;
    new ResizeObserver(() => {
      if (bar.offsetWidth === width) return;
      width = bar.offsetWidth;
      chatComposerSync(bar);
    }).observe(bar);
  }
  chatComposerSync(bar);
}

// createChatComposer 做出輸入框的節點；按鈕由呼叫端放進 actions，之後再呼叫 setupChatComposer。
function createChatComposer({ inputId, label = '', placeholder = '', maxLength = 0 }) {
  const bar = makeEl('div', 'chat-composer');
  const input = makeEl('textarea', 'chat-composer-input');
  input.id = inputId;
  input.rows = 1;
  input.placeholder = placeholder;
  if (label) input.setAttribute('aria-label', label);
  if (maxLength > 0) input.maxLength = maxLength;
  const actions = makeEl('div', 'chat-composer-actions');
  bar.append(input, actions);
  return { bar, input, actions };
}
