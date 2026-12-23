function el(id) { return document.getElementById(id); }
function setText(id, text) {
  const node = el(id);
  if (node.textContent !== text) node.textContent = text;
}
// setMessage 把 text 寫進 id 的節點，空白時藏起來；節點不存在時不動作。錯誤與提示列用它。
function setMessage(id, text) {
  const node = el(id);
  if (!node) return;
  node.hidden = !text;
  if (node.textContent !== (text || '')) node.textContent = text || '';
}
function val(id) { return el(id).value; }
function setVal(id, value) { el(id).value = value == null ? '' : String(value); }

function num(id) { return Number(val(id)); }
function optStr(id) {
  const v = val(id).trim();
  return v === '' ? null : v;
}
function optNum(id) {
  const v = val(id).trim();
  if (v === '') return null;
  const n = Number(v);
  return Number.isNaN(n) ? null : n;
}

function parseIdList(text) {
  if (!text.trim()) return [];
  return text.split(',').map(s => Number(s.trim())).filter(n => !Number.isNaN(n));
}

function parseThreadList(text) {
  if (!text.trim()) return null;
  const list = [];
  for (const seg of text.split(',')) {
    const t = seg.trim();
    if (t === '') continue;
    if (t === 'null') {
      list.push(null);
    } else if (/^-?\d+$/.test(t)) {
      list.push(Number(t));
    } else {
      list.push(t);
    }
  }
  return list;
}

function formatThreadList(value) {
  if (!value || !value.length) return '';
  return value.map(v => (v === null ? 'null' : String(v))).join(', ');
}

function escapeHtml(text) {
  return String(text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}
