// 台灣時間：控制台與手機版共用。系統所有時間一律是台灣時間，沒有時區設定。
/** 控制台所有時間一律是台灣時間。 */
const TAIWAN_TIMEZONE = 'Asia/Taipei';

// scheduleTimeText 把 API 的時間文字（含或不含時區）換成 timezone 的「YYYY-MM-DD HH:MM」；timezone 讀不懂時用本機時區，讀不懂的文字原樣回傳。
function scheduleTimeText(timeText, timezone) {
  if (!timeText) return '';
  const str = String(timeText).trim();
  if (!str) return '';
  const hasZone = /(?:Z|[+-]\d{2}:?\d{2})$/i.test(str);
  const iso = hasZone ? str.replace(' ', 'T') : (str.includes('T') ? str + 'Z' : str.replace(' ', 'T') + 'Z');
  const d = new Date(iso);
  if (isNaN(d.getTime())) return str;
  const opts = {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  };
  let dtf;
  if (timezone) {
    try {
      dtf = new Intl.DateTimeFormat('en-US', { ...opts, timeZone: timezone });
    } catch (_) {}
  }
  if (!dtf) {
    dtf = new Intl.DateTimeFormat('en-US', opts);
  }
  const parts = Object.fromEntries(dtf.formatToParts(d).map(p => [p.type, p.value]));
  return `${parts.year}-${parts.month}-${parts.day} ${parts.hour}:${parts.minute}`;
}

