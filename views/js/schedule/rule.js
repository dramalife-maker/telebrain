function scheduleRuleText(schedule) {
  if (!schedule) return '';
  if (!schedule.is_recurring) {
    return '一次 · ' + (schedule.cron || '');
  }
  const cron = (schedule.cron || '').trim();
  const fields = cron.split(/\s+/);
  if (fields.length !== 5) return cron;
  const [minField, hourField, domField, monthField, dowField] = fields;

  if (monthField !== '*') return cron;

  const isNumberList = (str, min, max) => {
    const parts = str.split(',');
    if (!parts.length) return false;
    for (const p of parts) {
      if (!/^\d+$/.test(p)) return false;
      const n = parseInt(p, 10);
      if (n < min || n > max) return false;
    }
    return true;
  };

  if (!isNumberList(minField, 0, 59) || !isNumberList(hourField, 0, 23)) {
    return cron;
  }

  const mins = minField.split(',').map(m => m.padStart(2, '0'));
  const hours = hourField.split(',').map(h => h.padStart(2, '0'));
  const times = [];
  for (const h of hours) {
    for (const m of mins) {
      times.push(`${h}:${m}`);
    }
  }
  const timesText = times.join('、');

  if (domField === '*' && dowField === '*') {
    return '每天 ' + timesText;
  }

  if (domField === '*' && dowField !== '*') {
    if (dowField === '1-5') {
      return '週一至五 ' + timesText;
    }
    const dayNames = {
      '0': '日',
      '1': '一',
      '2': '二',
      '3': '三',
      '4': '四',
      '5': '五',
      '6': '六',
      '7': '日',
    };
    const parts = dowField.split(',');
    if (parts.every(p => Object.hasOwn(dayNames, p))) {
      const names = parts.map(p => dayNames[p]);
      return '每週' + names.join('、') + ' ' + timesText;
    }
    return cron;
  }

  if (domField !== '*' && dowField === '*') {
    if (/^\d+$/.test(domField)) {
      const d = parseInt(domField, 10);
      if (d >= 1 && d <= 31) {
        return `每月 ${d} 日 ` + timesText;
      }
    }
    return cron;
  }

  return cron;
}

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
