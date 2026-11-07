function ymd(date) {
  const y = date.getFullYear();
  const m = String(date.getMonth() + 1).padStart(2, '0');
  const d = String(date.getDate()).padStart(2, '0');
  return y + '-' + m + '-' + d;
}
function parseYmd(text) {
  const [y, m, d] = String(text || '').split('-').map(Number);
  if (!y || !m || !d) return null;
  return new Date(y, m - 1, d);
}
function shiftMonth(base, delta) {
  return new Date(base.getFullYear(), base.getMonth() + delta, 1);
}
function monthGridStart(monthDate) {
  const first = new Date(monthDate.getFullYear(), monthDate.getMonth(), 1);
  return new Date(first.getFullYear(), first.getMonth(), first.getDate() - first.getDay());
}
function monthRange(monthDate) {
  const start = monthGridStart(monthDate);
  const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + 41);
  return { from: ymd(start), to: ymd(end) };
}
