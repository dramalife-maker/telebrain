// makeEl 建一個元素：className 與 text 都可省略；text 是 null 或 undefined 時不寫入文字。控制台與手機版共用。
function makeEl(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text != null) node.textContent = text;
  return node;
}
