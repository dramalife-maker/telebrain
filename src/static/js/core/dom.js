function el(id) { return document.getElementById(id); }
function setText(id, text) {
  const node = el(id);
  if (node.textContent !== text) node.textContent = text;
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
  return text.split(',').map(s => {
    const t = s.trim();
    if (t === '' || t === 'null') return null;
    const n = Number(t);
    return Number.isNaN(n) ? null : n;
  });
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
