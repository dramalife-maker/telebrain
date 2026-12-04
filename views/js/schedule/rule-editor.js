function parseScheduleRule(value, recurring) {
  if (!recurring) {
    const m = String(value || '').match(/^(\d{4}-\d\d-\d\d) (\d\d:\d\d)$/);
    return m ? { type: 'once', date: m[1], times: [m[2]] } : null;
  }
  const p = String(value || '').trim().split(/\s+/);
  if (p.length !== 5) return null;
  const [minute, hours, dom, month, dow] = p;
  if (!/^\d{1,2}$/.test(minute) || !/^\d{1,2}(,\d{1,2})*$/.test(hours)) return null;
  const times = hours.split(',').map(h => `${h.padStart(2, '0')}:${minute.padStart(2, '0')}`);
  if (month === '*' && dom === '*' && dow === '*') return { type: 'daily', times };
  if (month === '*' && dom === '*' && dow === '1-5') return { type: 'weekdays', times };
  if (month === '*' && dom === '*' && /^\d(,\d)*$/.test(dow)) return { type: 'weekly', days: dow.split(','), times };
  if (month === '*' && /^\d+$/.test(dom) && dow === '*' && Number(dom) >= 1 && Number(dom) <= 31) return { type: 'monthly', day: dom, times };
  return null;
}

function ruleEditorToCron(container, prefix = 'sc') {
  const cronInput = container.querySelector(`#${prefix}-cron`) || container.querySelector('.rule-cron-input');
  if (cronInput) return cronInput.value;
  const repeatSelect = container.querySelector(`#${prefix}-repeat`) || container.querySelector('.rule-repeat-select');
  const type = repeatSelect?.value || 'once';
  if (type === 'once') {
    const dateInput = container.querySelector(`#${prefix}-date`) || container.querySelector('.rule-date-input');
    const timeInput = container.querySelector(`#${prefix}-once-time`) || container.querySelector('.rule-once-time-input');
    return `${dateInput?.value || ''} ${timeInput?.value || ''}`;
  }
  const timeInputs = [...container.querySelectorAll(`.${prefix}-time, .sc-time`)].map(x => x.value).filter(Boolean);
  const mins = new Set(timeInputs.map(t => t.slice(3)));
  if (mins.size > 1) throw new Error('多個時間的分鐘必須相同');
  const minute = [...mins][0] || '00';
  const hours = timeInputs.map(t => String(Number(t.slice(0, 2)))).join(',');
  if (type === 'daily') return `${Number(minute)} ${hours} * * *`;
  if (type === 'weekdays') return `${Number(minute)} ${hours} * * 1-5`;
  if (type === 'monthly') {
    const dayInput = container.querySelector(`#${prefix}-day`) || container.querySelector('.rule-day-input');
    return `${Number(minute)} ${hours} ${dayInput?.value || 1} * *`;
  }
  let days = [...container.querySelectorAll(`#${prefix}-days input:checked, .rule-days input:checked`)].map(x => x.value);
  if (!days.length) {
    days = ['1'];
    const monday = container.querySelector(`#${prefix}-days input[value="1"], .rule-days input[value="1"]`);
    if (monday) monday.checked = true;
  }
  return `${Number(minute)} ${hours} * * ${days.join(',')}`;
}

function renderScheduleRuleEditor(container, options = {}) {
  const prefix = options.prefix || 'sc';
  const cron = options.cron || '0 9 * * 1';
  const recurring = options.is_recurring !== undefined ? options.is_recurring : true;
  const rule = parseScheduleRule(cron, recurring);

  function esc(value) {
    return String(value ?? '').replace(/[&<>"']/g, c => ({
      '&': '&amp;',
      '<': '&lt;',
      '>': '&gt;',
      '"': '&quot;',
      "'": '&#39;',
    }[c]));
  }

  if (!rule) {
    container.innerHTML = `<label>進階 cron <input id="${prefix}-cron" class="rule-cron-input" value="${esc(cron)}"></label>`;
  } else {
    const times = rule.times && rule.times.length ? rule.times : ['09:00'];
    container.innerHTML = `
      <select id="${prefix}-repeat" class="rule-repeat-select">
        <option value="once">一次</option>
        <option value="daily">每天</option>
        <option value="weekdays">週一至五</option>
        <option value="weekly">每週幾</option>
        <option value="monthly">每月幾日</option>
      </select>
      <div id="${prefix}-once-fields" class="rule-once-fields">
        <input id="${prefix}-date" class="rule-date-input" type="date" value="${rule.date || ''}">
        <input id="${prefix}-once-time" class="rule-once-time-input" type="time" value="${times[0]}">
      </div>
      <div id="${prefix}-days" class="rule-days">
        ${['日', '一', '二', '三', '四', '五', '六'].map((d, i) => `
          <label><input type="checkbox" value="${i}" ${rule.type === 'weekly' && rule.days && rule.days.includes(String(i)) ? 'checked' : ''}>${d}</label>
        `).join('')}
      </div>
      <input id="${prefix}-day" class="rule-day-input" type="number" min="1" max="31" value="${rule.day || 1}">
      <div id="${prefix}-times" class="rule-times">
        ${times.map(t => `<input type="time" class="${prefix}-time sc-time" value="${t}">`).join('')}
      </div>
      <button type="button" id="${prefix}-add-time" class="rule-add-time"></button>
    `;

    const repeatSelect = container.querySelector(`#${prefix}-repeat`);
    if (repeatSelect) repeatSelect.value = rule.type;

    function syncRuleVisibility() {
      const mode = repeatSelect ? repeatSelect.value : 'once';
      const onceFields = container.querySelector(`#${prefix}-once-fields`);
      const daysEl = container.querySelector(`#${prefix}-days`);
      const dayEl = container.querySelector(`#${prefix}-day`);
      const timesEl = container.querySelector(`#${prefix}-times`);
      const addTimeBtn = container.querySelector(`#${prefix}-add-time`);
      if (onceFields) onceFields.hidden = mode !== 'once';
      if (daysEl) daysEl.hidden = mode !== 'weekly';
      if (dayEl) dayEl.hidden = mode !== 'monthly';
      if (timesEl) timesEl.hidden = mode === 'once';
      if (addTimeBtn) addTimeBtn.hidden = mode === 'once';
    }
    syncRuleVisibility();

    if (repeatSelect) {
      repeatSelect.addEventListener('change', () => {
        syncRuleVisibility();
        triggerPreview();
      });
    }

    const addTimeBtn = container.querySelector(`#${prefix}-add-time`);
    if (addTimeBtn) {
      decorateButton(addTimeBtn, { icon: 'plus', label: '新增時間' });
      addTimeBtn.addEventListener('click', () => {
        const input = document.createElement('input');
        input.type = 'time';
        input.className = `${prefix}-time sc-time`;
        input.value = '12:00';
        const timesEl = container.querySelector(`#${prefix}-times`);
        if (timesEl) timesEl.append(input);
        input.addEventListener('input', triggerPreview);
        triggerPreview();
      });
    }
  }

  let previewTimer = null;
  function triggerPreview() {
    clearTimeout(previewTimer);
    if (options.onPreviewStart) options.onPreviewStart();
    previewTimer = setTimeout(async () => {
      let computedCron;
      try {
        computedCron = ruleEditorToCron(container, prefix);
      } catch (err) {
        if (options.onPreviewError) options.onPreviewError(err.message);
        return;
      }
      const repeatSelect = container.querySelector(`#${prefix}-repeat`);
      const isRecurring = repeatSelect ? repeatSelect.value !== 'once' : recurring;
      try {
        const res = await fetch('/api/schedules/preview', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ cron: computedCron, is_recurring: isRecurring }),
        });
        const data = await res.json();
        if (!res.ok || !data.ok) throw new Error(data.error || '預覽失敗');
        if (options.onPreviewSuccess) {
          options.onPreviewSuccess({ cron: computedCron, is_recurring: isRecurring, next_run: data.next_run });
        }
      } catch (err) {
        if (options.onPreviewError) options.onPreviewError(err.message || '預覽失敗');
      }
    }, 300);
  }

  container.querySelectorAll('input, select').forEach(control => {
    control.addEventListener('input', triggerPreview);
  });

  return {
    getCron: () => ruleEditorToCron(container, prefix),
    isRecurring: () => {
      const repeatSelect = container.querySelector(`#${prefix}-repeat`);
      return repeatSelect ? repeatSelect.value !== 'once' : recurring;
    },
    triggerPreview,
    cancelPreview: () => clearTimeout(previewTimer),
  };
}

window.parseScheduleRule = parseScheduleRule;
window.parseRule = parseScheduleRule;
window.ruleEditorToCron = ruleEditorToCron;
window.ruleToCron = ruleEditorToCron;
window.renderScheduleRuleEditor = renderScheduleRuleEditor;
