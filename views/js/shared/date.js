// 日期計算與台灣時區的今天：控制台與手機版共用，不讀頁面狀態。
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
// monthGridWeeks 是月曆的列數：1 號所在週到月底所在週（週日起），4 到 6。
function monthGridWeeks(monthDate) {
  const lead = new Date(monthDate.getFullYear(), monthDate.getMonth(), 1).getDay();
  const days = new Date(monthDate.getFullYear(), monthDate.getMonth() + 1, 0).getDate();
  return Math.ceil((lead + days) / 7);
}
function monthRange(monthDate) {
  const start = monthGridStart(monthDate);
  const end = new Date(start.getFullYear(), start.getMonth(), start.getDate() + monthGridWeeks(monthDate) * 7 - 1);
  return { from: ymd(start), to: ymd(end) };
}
function weekMonday(baseDate) {
  const d = new Date(baseDate.getFullYear(), baseDate.getMonth(), baseDate.getDate());
  const day = d.getDay();
  const diff = day === 0 ? 6 : day - 1;
  d.setDate(d.getDate() - diff);
  return d;
}
function weekDays(baseDate) {
  const mon = weekMonday(baseDate);
  const days = [];
  for (let i = 0; i < 7; i++) {
    days.push(new Date(mon.getFullYear(), mon.getMonth(), mon.getDate() + i));
  }
  return days;
}

// 台灣時區的今天（YYYY-MM-DD）。
function memoryToday() {
  return new Intl.DateTimeFormat('en-CA', { timeZone: TAIWAN_TIMEZONE, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date());
}

// M/D；不是今年的帶年份。
function memoryDayLabel(day) {
  const [year, month, date] = day.split('-').map(Number);
  const short = month + '/' + date;
  return String(year) === memoryToday().slice(0, 4) ? short : year + '/' + short;
}

// 從 current 與今天較晚的那天往後加；加月時日期不超出該月月底。
function memoryExtended(current, days, months) {
  const today = memoryToday();
  const base = parseYmd(current > today ? current : today);
  if (!months) return ymd(new Date(base.getFullYear(), base.getMonth(), base.getDate() + days));
  const last = new Date(base.getFullYear(), base.getMonth() + months + 1, 0).getDate();
  return ymd(new Date(base.getFullYear(), base.getMonth() + months, Math.min(base.getDate(), last)));
}
