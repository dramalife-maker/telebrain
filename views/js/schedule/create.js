(() => {
  const card = el('schedule-create-card');
  const open = el('schedule-create-open');
  const container = el('schedule-create-container');
  let sentence = '';
  let controller = null;
  let previewTimer = null;
  let draft = null;
  let ruleEditor = null;

  function esc(value) { return String(value ?? '').replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c])); }
  function close() { if (controller) controller.abort(); controller = null; if (ruleEditor) ruleEditor.cancelPreview(); card.hidden = true; open.setAttribute('aria-expanded', 'false'); }
  function openCard() { card.hidden = false; open.setAttribute('aria-expanded', 'true'); renderSentence(); el('sc-sentence').focus(); }
  function showError(message) {
    let node = card.querySelector('.schedule-create-error');
    if (!node) { node = document.createElement('div'); node.className = 'schedule-create-error'; node.setAttribute('role', 'alert'); card.prepend(node); }
    node.textContent = message;
  }
  function clearError() { card.querySelector('.schedule-create-error')?.remove(); }
  function renderSentence(waiting = false) {
    card.innerHTML = `<strong id="schedule-create-title" class="schedule-create-title">新增排程</strong><p class="schedule-create-description">用一句話描述，<span data-assistant-name></span>會整理成排程，建立前讓你確認。</p><textarea id="sc-sentence" placeholder="例如：每週一早上 9 點提醒我寫週報。可以多寫一點細節，例如要整理哪些內容、用什麼格式回報。"></textarea><div id="sc-error"></div><div class="schedule-create-footer"><span class="schedule-create-hint">Ctrl+Enter 送出 · Esc 關閉</span><div class="schedule-create-actions"><button type="button" id="sc-cancel">取消</button><button type="button" id="sc-submit" class="primary" ${waiting || !sentence.trim() ? 'disabled' : ''}>交給<span data-assistant-name></span>整理</button></div></div>`;
    fillAssistantName(card);
    const input = el('sc-sentence'); input.value = sentence;
    decorateButton(el('sc-cancel'), { icon: 'x', label: '取消', tone: 'danger', withText: true });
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
    hint.innerHTML = `<span class="spin" aria-hidden="true">◌</span> <span><span data-assistant-name></span>正在整理「${esc(sentence)}」… 可以先去處理其他項目。</span>`;
    fillAssistantName(hint);
    try {
      const response = await fetch('/api/schedules/draft', { method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify({sentence}), signal: controller.signal });
      const data = await response.json();
      if (!response.ok || !data.ok) { renderSentence(); el('sc-sentence').value = sentence; showError(data.error || withAssistantName('{assistant}整理失敗')); return; }
      draft = data.draft; renderConfirmation();
    } catch (error) {
      if (error.name !== 'AbortError') { renderSentence(); el('sc-sentence').value = sentence; showError(error.message || withAssistantName('{assistant}整理失敗')); }
    } finally { controller = null; }
  }
  function renderConfirmation() {
    const allowed = savedConfig?.chat?.allowed || {};
    const chats = Object.entries(allowed).filter(([, c]) => c?.kind !== 'coworker');
    const agents = Object.entries(savedConfig?.agents || {}).filter(([,a]) => a.enabled !== false).map(([name]) => name);
    const kind = draft.kind === 'agent' ? 'agent' : 'static';
    card.innerHTML = `<strong id="schedule-create-title" class="schedule-create-title">確認這個排程</strong><div class="schedule-create-fields">
      <label for="sc-title">標題</label><input id="sc-title" value="${esc(draft.title)}">
      <label>執行方式</label><div class="schedule-create-group"><button type="button" data-kind="static" aria-pressed="${kind==='static'}">提醒</button><button type="button" data-kind="agent" aria-pressed="${kind==='agent'}">Agent</button></div>
      <label id="sc-agent-label" for="sc-agent">Agent</label><select id="sc-agent">${agents.map(a=>`<option value="${esc(a)}">${esc(a)}</option>`).join('')}</select>
      <label>重複</label><div id="sc-rule" class="schedule-create-rule"></div>
      <label>下次執行</label><span id="sc-next">${esc(scheduleTimeText(draft.next_run, TAIWAN_TIMEZONE) || '計算中…')}</span>
      <label>傳到</label><div class="schedule-create-group" id="sc-chats">${chats.map(([id,c])=>`<button type="button" data-chat="${esc(id)}" aria-pressed="${id===draft.chat_id}">${esc(c.label || id)}</button>`).join('')}</div>
      <label for="sc-prompt" id="sc-prompt-label">${kind==='static'?'送出文字':'交給 Agent 的指令'}</label><textarea id="sc-prompt">${esc(draft.prompt)}</textarea>
    </div><div id="sc-preview-error" class="schedule-create-rule-error" hidden></div><div id="sc-create-error"></div><div class="schedule-create-footer"><span class="schedule-create-hint">編輯後會更新下次執行時間</span><div class="schedule-create-actions"><button type="button" id="sc-redescribe">重新描述</button><button type="button" id="sc-create" class="primary">建立排程</button></div></div>`;
    el('sc-agent').value = draft.agent_type || savedConfig?.brain?.agent || agents[0] || '';
    const ruleBox = el('sc-rule');

    ruleEditor = renderScheduleRuleEditor(ruleBox, {
      cron: draft.cron,
      is_recurring: draft.is_recurring,
      prefix: 'sc',
      onPreviewStart: () => {
        el('sc-preview-error').hidden = true;
        el('sc-create').disabled = true;
      },
      onPreviewSuccess: ({ cron, is_recurring, next_run }) => {
        draft.cron = cron;
        draft.is_recurring = is_recurring;
        el('sc-next').textContent = scheduleTimeText(next_run, TAIWAN_TIMEZONE);
        el('sc-create').disabled = false;
        el('sc-preview-error').hidden = true;
      },
      onPreviewError: (errorMsg) => {
        el('sc-preview-error').textContent = errorMsg;
        el('sc-preview-error').hidden = false;
        el('sc-create').disabled = true;
      },
    });

    card.querySelectorAll('[data-kind]').forEach(button => button.addEventListener('click', () => { draft.kind = button.dataset.kind; card.querySelectorAll('[data-kind]').forEach(b=>b.setAttribute('aria-pressed',String(b===button))); el('sc-agent-label').hidden = draft.kind==='static'; el('sc-agent').hidden = draft.kind==='static'; el('sc-prompt-label').textContent = draft.kind==='static'?'送出文字':'交給 Agent 的指令'; }));
    card.querySelectorAll('[data-chat]').forEach(button=>button.addEventListener('click',()=>{ draft.chat_id=button.dataset.chat; card.querySelectorAll('[data-chat]').forEach(b=>b.setAttribute('aria-pressed',String(b===button))); }));
    el('sc-redescribe').addEventListener('click',()=>renderSentence());
    decorateButton(el('sc-create'), { icon: 'plus', label: '建立排程', withText: true });
    el('sc-create').addEventListener('click', createSchedule);
    el('sc-agent-label').hidden = kind === 'static';
    el('sc-agent').hidden = kind === 'static';
    ruleEditor.triggerPreview();
  }
  async function createSchedule() {
    let cron; try { cron = ruleEditor ? ruleEditor.getCron() : ruleEditorToCron(el('sc-rule'), 'sc'); } catch(error) { showError(error.message); return; }
    const kind = draft.kind;
    const is_recurring = ruleEditor ? ruleEditor.isRecurring() : (el('sc-repeat')?.value !== 'once');
    const body = {title:el('sc-title').value.trim(),kind,prompt:el('sc-prompt').value,cron,is_recurring,sphere:draft.sphere,chat_id:draft.chat_id,message_thread_id:draft.message_thread_id||null,agent_model:null};
    if (kind === 'agent') { body.agent_type=el('sc-agent').value; }
    const button=el('sc-create'); button.disabled=true;
    try { const response=await fetch('/api/schedules',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}); const data=await response.json(); if(!response.ok||!data.ok) throw new Error(data.error||'建立失敗'); card.hidden=true; if(typeof openScheduleDetail==='function') openScheduleDetail(data.schedule.id); el('schedule-create-toast').hidden=false; setTimeout(()=>el('schedule-create-toast').hidden=true,1800); }
    catch(error) { showError(error.message||'建立失敗'); button.disabled=false; }
  }
  open.addEventListener('click',openCard);
  document.addEventListener('keydown',event=>{ if(card.hidden)return; if(event.key==='Escape'){ close(); } else if(event.key==='Enter'&&event.ctrlKey&&el('sc-submit')) { event.preventDefault(); if(!el('sc-submit').disabled) submitDraft(); } });
})();
