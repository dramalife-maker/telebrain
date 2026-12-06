// 按鈕圖示。圖示集是 index.html 的 <symbol id="i-…">。只有圖示的按鈕以 aria-label 為名稱、data-tip 為提示；
// 圖示加文字的按鈕文字放在 .btn-label。這兩種按鈕改文字、圖示、顏色必須用 setButtonLabel、setButtonIcon、setButtonTone。
const SVG_NS = 'http://www.w3.org/2000/svg';
const BUTTON_TONES = ['danger', 'success', 'accent'];

function iconSvg(icon) {
  const svg = document.createElementNS(SVG_NS, 'svg');
  svg.setAttribute('class', 'icon');
  svg.setAttribute('aria-hidden', 'true');
  svg.setAttribute('focusable', 'false');
  const use = document.createElementNS(SVG_NS, 'use');
  use.setAttribute('href', '#i-' + icon);
  svg.appendChild(use);
  return svg;
}

// decorateButton 把既有按鈕換成圖示按鈕。tone 是 BUTTON_TONES 之一，不給為中性色；withText 在圖示旁顯示 label。
// 圖示集沒有 icon 時按鈕只顯示 label。
function decorateButton(button, { icon, label, tone, withText = false }) {
  setButtonTone(button, tone);
  if (!document.getElementById('i-' + icon)) {
    console.warn('沒有這個圖示：' + icon);
    button.textContent = label;
    return button;
  }
  if (withText) {
    const text = document.createElement('span');
    text.className = 'btn-label';
    text.textContent = label;
    button.classList.add('btn-icon-text');
    button.replaceChildren(iconSvg(icon), text);
    return button;
  }
  button.classList.add('btn-icon');
  button.replaceChildren(iconSvg(icon));
  setButtonLabel(button, label);
  return button;
}

function iconButton(options) {
  const button = document.createElement('button');
  button.type = 'button';
  return decorateButton(button, options);
}

// 值沒變時不寫入：表單裡的 MutationObserver 會因寫入而重跑。
function setButtonLabel(button, label) {
  if (button.classList.contains('btn-icon')) {
    if (button.getAttribute('aria-label') !== label) button.setAttribute('aria-label', label);
    if (button.dataset.tip !== label) button.dataset.tip = label;
    return;
  }
  const target = button.querySelector(':scope > .btn-label') || button;
  if (target.textContent !== label) target.textContent = label;
}

function setButtonIcon(button, icon) {
  const use = button.querySelector(':scope > svg.icon use');
  if (use && use.getAttribute('href') !== '#i-' + icon) use.setAttribute('href', '#i-' + icon);
}

function setButtonTone(button, tone) {
  for (const name of BUTTON_TONES) button.classList.toggle('tone-' + name, name === tone);
}
