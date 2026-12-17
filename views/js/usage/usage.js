// 用量工具（URL `view=usage`，section 是期間 today｜7d｜30d）：GET /api/usage 的卡片、依用途表格、後端與模型、趨勢長條圖。
// 只在切到這個分頁或切換期間時讀，不自動重新整理。

let usageRange = '7d';
let usageRequest = 0;

const USAGE_EMPTY_RANGE = '這段期間沒有 AI 呼叫';
const USAGE_NOT_RECORDED = '升級後開始記錄，之後的 AI 呼叫會顯示在這裡';

// usageCount 是大數字的簡寫：1.2M、45K，千以下原樣。
function usageCount(value) {
  if (value < 1e3) return String(value);
  const thousands = Math.round(value / 1e2) / 10;
  if (thousands < 1000) return thousands + 'K';
  return (Math.round(value / 1e5) / 10) + 'M';
}

// usageTokensText：tokens_total 是 null 寫「未回報」；有值又有未回報的回合時附「（n 次未回報）」。
function usageTokensText(total, unreported) {
  if (total == null) return '未回報';
  return usageCount(total) + (unreported > 0 ? `（${unreported} 次未回報）` : '');
}

// usageSeconds 是平均耗時的秒數，一位小數；沒有成功的回合寫「—」。
function usageSeconds(ms) {
  return ms == null ? '—' : (ms / 1000).toFixed(1) + ' 秒';
}

function usageMonthDay(text) {
  const match = /^\d{4}-(\d{2})-(\d{2})/.exec(text || '');
  return match ? `${Number(match[1])}/${Number(match[2])}` : '';
}

function renderUsageRanges() {
  for (const button of document.querySelectorAll('#usage-ranges [data-usage-range]')) {
    button.setAttribute('aria-selected', button.dataset.usageRange === usageRange ? 'true' : 'false');
  }
}

// showUsageRange 切到 range 並重新讀。
function showUsageRange(range) {
  usageRange = ['today', '7d', '30d'].includes(range) ? range : '7d';
  renderUsageRanges();
  withToolLoading('usage', () => refreshUsage()).catch(err => toolLoadFailure('usage', err));
}

async function refreshUsage() {
  const request = ++usageRequest;
  const res = await fetch('/api/usage?range=' + encodeURIComponent(usageRange));
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (request !== usageRequest) return;
  if (!res.ok) throw new Error(body.error || '無法載入 AI 用量');
  renderUsage(body);
}

function usageCell(row, text) {
  const cell = document.createElement('td');
  cell.textContent = text;
  row.appendChild(cell);
  return cell;
}

function renderUsage(usage) {
  const totals = usage.totals || {};
  const empty = el('usage-empty');
  const footnote = el('usage-footnote');
  const hasRuns = (totals.runs || 0) > 0;
  el('usage-body').hidden = !hasRuns;
  empty.hidden = hasRuns;
  empty.textContent = usage.first_recorded_at ? USAGE_EMPTY_RANGE : USAGE_NOT_RECORDED;
  footnote.hidden = !usage.first_recorded_at;
  footnote.textContent = usage.first_recorded_at
    ? `從 ${usageMonthDay(usage.first_recorded_at)} 開始記錄，保留 90 天；沒回報 token 的後端不估算。`
    : '';
  if (!hasRuns) return;

  const tokens = totals.tokens || {};
  const reported = totals.runs - (totals.unreported_runs || 0);
  el('usage-runs').textContent = usageCount(totals.runs);
  el('usage-failed').textContent = `失敗 ${totals.failed || 0} 次`;
  el('usage-tokens').textContent = reported > 0 ? usageCount(tokens.total || 0) : '未回報';
  const cacheRead = el('usage-cache-read');
  cacheRead.hidden = !(reported > 0 && tokens.cache_read > 0);
  cacheRead.textContent = cacheRead.hidden ? '' : `其中快取讀取 ${usageCount(tokens.cache_read)}`;
  el('usage-unreported').textContent = totals.unreported_runs > 0 ? `另有 ${totals.unreported_runs} 次未回報` : '';
  el('usage-tools').textContent = usageCount(totals.tool_calls || 0);
  el('usage-duration').textContent = usageSeconds(totals.avg_duration_ms);

  const sources = el('usage-sources');
  sources.replaceChildren();
  for (const source of usage.by_source || []) {
    const row = document.createElement('tr');
    const name = document.createElement('th');
    name.scope = 'row';
    name.textContent = source.label;
    row.appendChild(name);
    usageCell(row, String(source.runs));
    usageCell(row, String(source.failed));
    usageCell(row, usageTokensText(source.tokens_total, source.unreported_runs)).classList.toggle('usage-unreported', source.tokens_total == null);
    usageCell(row, String(source.tool_calls));
    usageCell(row, usageSeconds(source.avg_duration_ms));
    sources.appendChild(row);
  }

  const backends = el('usage-backends');
  backends.replaceChildren();
  for (const backend of usage.by_backend || []) {
    const item = document.createElement('li');
    const name = document.createElement('b');
    name.textContent = `${backend.agent} · ${backend.model}`;
    const detail = document.createElement('span');
    detail.textContent = `${backend.runs} 次 · ${usageTokensText(backend.tokens_total, backend.unreported_runs)} · ${usageSeconds(backend.avg_duration_ms)}`;
    item.append(name, detail);
    backends.appendChild(item);
  }

  renderUsageChart(usage.series || []);
}

// 每格一條，高度是呼叫次數；滑過或聚焦時的提示寫次數與 token。
function renderUsageChart(series) {
  const chart = el('usage-chart');
  chart.replaceChildren();
  const peak = Math.max(1, ...series.map(point => point.runs));
  for (const point of series) {
    const label = usageRange === 'today' ? point.bucket : usageMonthDay(point.bucket);
    const text = `${label}：${point.runs} 次，token ${usageTokensText(point.tokens_total, point.unreported_runs)}`;
    const column = document.createElement('div');
    column.className = 'usage-bar';
    column.setAttribute('role', 'listitem');
    column.tabIndex = 0;
    column.title = text;
    column.setAttribute('aria-label', text);
    const fill = document.createElement('span');
    fill.className = 'usage-bar-fill';
    fill.style.height = (point.runs / peak * 100) + '%';
    const caption = document.createElement('small');
    caption.textContent = label;
    caption.setAttribute('aria-hidden', 'true');
    column.append(fill, caption);
    chart.appendChild(column);
  }
  thinUsageLabels();
  // 放不下時停在最新那端；只捲圖自己
  chart.scrollLeft = chart.scrollWidth;
}

// thinUsageLabels 讓長條下的日期不重疊：放不下時從最新那格往回每隔幾格顯示一個。隱藏的標籤仍佔版面，每條長條的日期在提示與 aria-label。
function thinUsageLabels() {
  const captions = [...el('usage-chart').querySelectorAll('small')];
  if (captions.length < 2) return;
  const pitch = captions[1].parentElement.offsetLeft - captions[0].parentElement.offsetLeft;
  if (pitch <= 0) return; // 圖沒有版面
  const step = Math.ceil((Math.max(...captions.map(caption => caption.offsetWidth)) + 4) / pitch);
  captions.forEach((caption, index) => { caption.style.visibility = (captions.length - 1 - index) % step ? 'hidden' : ''; });
}

// 圖的寬度改變或重新顯示時重排標籤
new ResizeObserver(thinUsageLabels).observe(el('usage-chart'));

for (const button of document.querySelectorAll('#usage-ranges [data-usage-range]')) {
  button.addEventListener('click', () => {
    showUsageRange(button.dataset.usageRange);
    writeView();
  });
}
