(() => {
  const card = el('schedule-create-card');
  const open = el('schedule-create-open');
  const container = el('schedule-create-container');
  let sentence = '';
  let controller = null;
  let previewTimer = null;
  let draft = null;

  function esc(value) { return String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
  function close() { if (controller) controller.abort(); controller = null; card.hidden = true; open.setAttribute('aria-expanded', 'false'); }
  function openCard() { card.hidden = false; open.setAttribute('aria-expanded', 'true'); renderSentence(); el('sc-sentence').focus(); }
  function showError(message) {
    let node = card.querySelector('.schedule-create-error');
    if (!node) { node = document.createElement('div'); node.className = 'schedule-create-error'; node.setAttribute('role', 'alert'); card.prepend(node); }
    node.textContent = message;
  }
  function clearError() { card.querySelector('.schedule-create-error')?.remove(); }
  function renderSentence(waiting = false) {
    card.innerHTML = `<strong id="schedule-create-title" class="schedule-create-title">新增排程</strong><p class="schedule-create-description">用一句話描述，大腦會整理成排程，建立前讓你確認。</p><textarea id="sc-sentence" placeholder="例如：每週一早上 9 點提醒我寫週報。可以多寫一點細節，例如要整理哪些內容、用什麼格式回報。"></textarea><div id="sc-error"></div><div class="schedule-create-footer"><span class="schedule-create-hint">Ctrl+Enter 送出 · Esc 關閉</span><div class="schedule-create-actions"><button type="button" id="sc-cancel">取消</button><button type="button" id="sc-submit" class="primary" ${waiting || !sentence.trim() ? 'disabled' : ''}>交給大腦整理</button></div></div>`;
    const input = el('sc-sentence'); input.value = sentence;
    input.addEventListener('input', () => { sentence = input.value; el('sc-submit').disabled = !sentence.trim(); });
    el('sc-cancel').addEventListener('click', close);
    el('sc-submit').addEventListener('click', submitDraft);
    if (waiting) { input.disabled = true; el('sc-submit').remove(); el('sc-cancel').focus(); }
  }
  async function submitDraft() {
    sentence = el('sc-sentence').value;
    if (!sentence.trim()) return;
    controller = new AbortController();
    renderSentence(true);
    const hint = card.querySelector('.schedule-create-hint');
    hint.innerHTML = `<span class="spin" aria-hidden="true">◌</span> 大腦正在整理「${esc(sentence)}」… 可以先去處理其他項目。`;
    try {
      const response = await fetch('/api/schedules/draft', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({sentence}), signal: controller.signal });
      const data = await response.json();
      if (!response.ok || !data.ok) { renderSentence(); el('sc-sentence').value = sentence; showError(data.error || '大腦整理失敗'); return; }
      draft = data.draft; renderConfirmation();
    } catch (error) {
      if (error.name !== 'AbortError') { renderSentence(); el('sc-sentence').value = sentence; showError(error.message || '大腦整理失敗'); }
    } finally { controller = null; }
  }
  function parseRule(value, recurring) {
    if (!recurring) { const m = value.match(/^(\d{4}-\d\d-\d\d) (\d\d:\d\d)$/); return m ? {type:'once',date:m[1],times:[m[2]]} : null; }
    const p = value.trim().split(/\s+/); if (p.length !== 5) return null;
    const [minute,hours,dom,month,dow] = p;
    if (!/^\d{1,2}$/.test(minute) || !/^\d{1,2}(,\d{1,2})*$/.test(hours)) return null;
    const times = hours.split(',').map(h => `${h.padStart(2,'0')}:${minute.padStart(2,'0')}`);
    if (month === '*' && dom === '*' && dow === '*') return {type:'daily',times};
    if (month === '*' && dom === '*' && dow === '1-5') return {type:'weekdays',times};
    if (month === '*' && dom === '*' && /^\d(,\d)*$/.test(dow)) return {type:'weekly',days:dow.split(','),times};
    if (month === '*' && /^\d+$/.test(dom) && dow === '*' && Number(dom)>=1 && Number(dom)<=31) return {type:'monthly',day:dom,times};
    return null;
  }
  function renderConfirmation() {
    const allowed = savedConfig?.chat?.allowed || {};
    const chats = Object.entries(allowed);
    const agents = Object.entries(savedConfig?.agents || {}).filter(([,a]) => a.enabled !== false).map(([name]) => name);
    const rule = parseRule(draft.cron, draft.is_recurring);
    const kind = draft.kind === 'agent' ? 'agent' : 'static';
    card.innerHTML = `<strong id="schedule-create-title" class="schedule-create-title">確認這個排程</strong><div class="schedule-create-fields">
      <label for="sc-title">標題</label><input id="sc-title" value="${esc(draft.title)}">
      <label>執行方式</label><div class="schedule-create-group"><button type="button" data-kind="static" aria-pressed="${kind==='static'}">提醒</button><button type="button" data-kind="agent" aria-pressed="${kind==='agent'}">Agent</button></div>
      <label id="sc-agent-label" for="sc-agent">Agent</label><select id="sc-agent">${agents.map(a=>`<option value="${esc(a)}">${esc(a)}</option>`).join('')}</select>
      <label>重複</label><div id="sc-rule" class="schedule-create-rule"></div>
      <label>下次執行</label><span id="sc-next">${esc(scheduleTimeText(draft.next_run, getScheduleTimezone()) || '計算中…')}</span>
      <label>傳到</label><div class="schedule-create-group" id="sc-chats">${chats.map(([id,c])=>`<button type="button" data-chat="${esc(id)}" aria-pressed="${id===draft.chat_id}">${esc(c.label || id)}</button>`).join('')}</div>
      <label for="sc-prompt" id="sc-prompt-label">${kind==='static'?'送出文字':'交給 Agent 的指令'}</label><textarea id="sc-prompt">${esc(draft.prompt)}</textarea>
    </div><div id="sc-preview-error" class="schedule-create-rule-error" hidden></div><div id="sc-create-error"></div><div class="schedule-create-footer"><span class="schedule-create-hint">編輯後會更新下次執行時間</span><div class="schedule-create-actions"><button type="button" id="sc-redescribe">重新描述</button><button type="button" id="sc-create" class="primary">建立排程</button></div></div>`;
    el('sc-agent').value = draft.agent_type || savedConfig?.brain?.agent || agents[0] || '';
    const ruleBox = el('sc-rule');
    if (!rule) { ruleBox.innerHTML = `<label>進階 cron <input id="sc-cron" value="${esc(draft.cron)}"></label>`; }
    else {
      const times = rule.times.length ? rule.times : ['09:00'];
      ruleBox.innerHTML = `<select id="sc-repeat"><option value="once">一次</option><option value="daily">每天</option><option value="weekdays">週一至五</option><option value="weekly">每週幾</option><option value="monthly">每月幾日</option></select><div id="sc-once-fields"><input id="sc-date" type="date" value="${rule.date || ''}"><input id="sc-once-time" type="time" value="${times[0]}"></div><div id="sc-days">${['日','一','二','三','四','五','六'].map((d,i)=>`<label><input type="checkbox" value="${i}" ${rule.type==='weekly'&&rule.days.includes(String(i))?'checked':''}>${d}</label>`).join('')}</div><input id="sc-day" type="number" min="1" max="31" value="${rule.day || 1}"><div id="sc-times">${times.map(t=>`<input type="time" class="sc-time" value="${t}">`).join('')}</div><button type="button" id="sc-add-time">＋ 時間</button>`;
      el('sc-repeat').value = rule.type;
      function syncRuleVisibility() {
        const mode = el('sc-repeat').value;
        el('sc-once-fields').hidden = mode !== 'once';
        el('sc-days').hidden = mode !== 'weekly';
        el('sc-day').hidden = mode !== 'monthly';
        el('sc-times').hidden = mode === 'once';
        el('sc-add-time').hidden = mode === 'once';
      }
      syncRuleVisibility();
      el('sc-repeat').addEventListener('change', () => { syncRuleVisibility(); schedulePreview(); });
      el('sc-add-time').addEventListener('click',()=>{ const input=document.createElement('input'); input.type='time'; input.className='sc-time'; input.value='12:00'; el('sc-times').append(input); input.addEventListener('input',schedulePreview); });
      ruleBox.querySelectorAll('input').forEach(control=>control.addEventListener('input',schedulePreview));
    }
    card.querySelectorAll('[data-kind]').forEach(button => button.addEventListener('click', () => { draft.kind = button.dataset.kind; card.querySelectorAll('[data-kind]').forEach(b=>b.setAttribute('aria-pressed',String(b===button))); el('sc-agent-label').hidden = draft.kind==='static'; el('sc-agent').hidden = draft.kind==='static'; el('sc-prompt-label').textContent = draft.kind==='static'?'送出文字':'交給 Agent 的指令'; }));
    card.querySelectorAll('[data-chat]').forEach(button=>button.addEventListener('click',()=>{ draft.chat_id=button.dataset.chat; card.querySelectorAll('[data-chat]').forEach(b=>b.setAttribute('aria-pressed',String(b===button))); }));
    el('sc-redescribe').addEventListener('click',()=>renderSentence());
    el('sc-create').addEventListener('click', createSchedule);
    const ruleInputs = card.querySelectorAll('#sc-rule input,#sc-rule select'); ruleInputs.forEach(control=>control.addEventListener('input',schedulePreview));
    el('sc-agent-label').hidden = kind === 'static';
    el('sc-agent').hidden = kind === 'static';
    schedulePreview();
  }
  function ruleToCron() {
    if (el('sc-cron')) return el('sc-cron').value;
    const type=el('sc-repeat')?.value || 'once';
    if (type==='once') return `${el('sc-date').value} ${el('sc-once-time').value}`;
    const times=[...card.querySelectorAll('.sc-time')].map(x=>x.value).filter(Boolean);
    const mins=new Set(times.map(t=>t.slice(3))); if (mins.size>1) throw new Error('多個時間的分鐘必須相同');
    const minute=[...mins][0] || '00'; const hours=times.map(t=>String(Number(t.slice(0,2)))).join(',');
    if (type==='daily') return `${Number(minute)} ${hours} * * *`;
    if (type==='weekdays') return `${Number(minute)} ${hours} * * 1-5`;
    if (type==='monthly') return `${Number(minute)} ${hours} ${el('sc-day').value} * *`;
    let days=[...card.querySelectorAll('#sc-days input:checked')].map(x=>x.value);
    if (!days.length) { days=['1']; const monday=card.querySelector('#sc-days input[value="1"]'); if(monday)monday.checked=true; }
    return `${Number(minute)} ${hours} * * ${days.join(',')}`;
  }
  function schedulePreview() {
    clearTimeout(previewTimer); previewTimer=setTimeout(async()=>{
      let cron; try { cron=ruleToCron(); } catch(error) { el('sc-preview-error').textContent=error.message; el('sc-preview-error').hidden=false; el('sc-create').disabled=true; return; }
      const recurring=el('sc-repeat')?.value !== 'once';
      if (el('sc-repeat')?.value === 'once') draft.is_recurring=false; else if (el('sc-repeat')) draft.is_recurring=true;
      el('sc-preview-error').hidden=true; el('sc-create').disabled=true;
      try { const response=await fetch('/api/schedules/preview',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({cron,is_recurring:recurring})}); const data=await response.json(); if (!response.ok || !data.ok) throw new Error(data.error || '預覽失敗'); draft.cron=cron; el('sc-next').textContent=scheduleTimeText(data.next_run, getScheduleTimezone()); el('sc-create').disabled=false; }
      catch(error) { el('sc-preview-error').textContent=error.message; el('sc-preview-error').hidden=false; }
    },300);
  }
  async function createSchedule() {
    let cron; try { cron=ruleToCron(); } catch(error) { showError(error.message); return; }
    const kind=draft.kind;
    const body={title:el('sc-title').value.trim(),kind,prompt:el('sc-prompt').value,cron,is_recurring:el('sc-repeat')?.value!=='once',sphere:draft.sphere,chat_id:draft.chat_id,message_thread_id:draft.message_thread_id||null,agent_model:null};
    if (kind === 'agent') { body.agent_type=el('sc-agent').value; body.project=draft.project; }
    const button=el('sc-create'); button.disabled=true;
    try { const response=await fetch('/api/schedules',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}); const data=await response.json(); if(!response.ok||!data.ok) throw new Error(data.error||'建立失敗'); card.hidden=true; if(typeof openScheduleDetail==='function') openScheduleDetail(data.schedule.id); el('schedule-create-toast').hidden=false; setTimeout(()=>el('schedule-create-toast').hidden=true,1800); }
    catch(error) { showError(error.message||'建立失敗'); button.disabled=false; }
  }
  open.addEventListener('click',openCard);
  document.addEventListener('keydown',event=>{ if(card.hidden)return; if(event.key==='Escape'){ close(); } else if(event.key==='Enter'&&event.ctrlKey&&el('sc-submit')) { event.preventDefault(); if(!el('sc-submit').disabled) submitDraft(); } });
})();
