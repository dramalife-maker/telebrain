// 有限的 Markdown：用 DOM 節點組出結果，原文一律當文字放進 textContent，所以任何 HTML 都只會顯示成文字。
// 支援粗體、斜體、項目與編號清單、行內與區塊程式碼、引言、連結（只有 http: 與 https:，新分頁開、
// rel="noopener noreferrer"）；標題、表格、圖片照原文顯示。

const MARKDOWN_INLINE = /`([^`\n]+)`|\[([^\]\n]+)\]\(([^)\s]+)\)|\*\*([^\n]+?)\*\*|__([^\n]+?)__|\*([^*\s\n](?:[^*\n]*?[^*\s\n])?)\*|(?<![\p{L}\p{N}_])_([^_\s\n](?:[^_\n]*?[^_\s\n])?)_(?![\p{L}\p{N}_])/u;
const MARKDOWN_BULLET = /^\s*[-*+]\s+(.*)$/;
const MARKDOWN_NUMBER = /^\s*(\d{1,9})[.)]\s+(.*)$/;
const MARKDOWN_FENCE = /^\s*```/;
const MARKDOWN_QUOTE = /^\s*>\s?(.*)$/;

// markdownInline 把一行內的標記換成節點加到 parent。
function markdownInline(parent, text) {
  let rest = text;
  while (rest) {
    const match = MARKDOWN_INLINE.exec(rest);
    if (!match) {
      parent.appendChild(document.createTextNode(rest));
      return;
    }
    if (match.index > 0) parent.appendChild(document.createTextNode(rest.slice(0, match.index)));
    const [whole, code, linkText, linkUrl, bold, boldAlt, italic, italicAlt] = match;
    if (code !== undefined) {
      const node = document.createElement('code');
      node.textContent = code;
      parent.appendChild(node);
    } else if (linkText !== undefined) {
      if (/^https?:\/\/[^\s]+$/i.test(linkUrl)) {
        const link = document.createElement('a');
        link.href = linkUrl;
        link.target = '_blank';
        link.rel = 'noopener noreferrer';
        markdownInline(link, linkText);
        parent.appendChild(link);
      } else {
        parent.appendChild(document.createTextNode(whole));
      }
    } else if (bold !== undefined || boldAlt !== undefined) {
      const node = document.createElement('strong');
      markdownInline(node, bold !== undefined ? bold : boldAlt);
      parent.appendChild(node);
    } else {
      const node = document.createElement('em');
      markdownInline(node, italic !== undefined ? italic : italicAlt);
      parent.appendChild(node);
    }
    rest = rest.slice(match.index + whole.length);
  }
}

// markdownLines 把幾行文字加到 parent，行與行之間換行。
function markdownLines(parent, lines) {
  lines.forEach((line, index) => {
    if (index > 0) parent.appendChild(document.createElement('br'));
    markdownInline(parent, line);
  });
}

// renderMarkdown 回傳一個 div.md，內含 text 轉出的段落、清單、引言與程式碼區塊。
function renderMarkdown(text) {
  const root = document.createElement('div');
  root.className = 'md';
  const lines = String(text == null ? '' : text).replace(/\r\n?/g, '\n').split('\n');
  let index = 0;
  while (index < lines.length) {
    const line = lines[index];
    if (!line.trim()) {
      index++;
      continue;
    }
    if (MARKDOWN_FENCE.test(line)) {
      const body = [];
      index++;
      while (index < lines.length && !MARKDOWN_FENCE.test(lines[index])) body.push(lines[index++]);
      index++;
      const pre = document.createElement('pre');
      const code = document.createElement('code');
      code.textContent = body.join('\n');
      pre.appendChild(code);
      root.appendChild(pre);
      continue;
    }
    if (MARKDOWN_QUOTE.test(line)) {
      const body = [];
      while (index < lines.length && MARKDOWN_QUOTE.test(lines[index])) body.push(MARKDOWN_QUOTE.exec(lines[index++])[1]);
      const quote = document.createElement('blockquote');
      markdownLines(quote, body);
      root.appendChild(quote);
      continue;
    }
    if (MARKDOWN_BULLET.test(line) || MARKDOWN_NUMBER.test(line)) {
      const numbered = !MARKDOWN_BULLET.test(line);
      const pattern = numbered ? MARKDOWN_NUMBER : MARKDOWN_BULLET;
      const list = document.createElement(numbered ? 'ol' : 'ul');
      if (numbered) {
        const start = Number(MARKDOWN_NUMBER.exec(line)[1]);
        if (start !== 1) list.start = start;
      }
      while (index < lines.length && pattern.test(lines[index])) {
        const match = pattern.exec(lines[index++]);
        const item = document.createElement('li');
        markdownInline(item, numbered ? match[2] : match[1]);
        list.appendChild(item);
      }
      root.appendChild(list);
      continue;
    }
    const body = [];
    while (index < lines.length && lines[index].trim() && !MARKDOWN_FENCE.test(lines[index]) && !MARKDOWN_QUOTE.test(lines[index])
      && !MARKDOWN_BULLET.test(lines[index]) && !MARKDOWN_NUMBER.test(lines[index])) body.push(lines[index++]);
    const paragraph = document.createElement('p');
    markdownLines(paragraph, body);
    root.appendChild(paragraph);
  }
  return root;
}
