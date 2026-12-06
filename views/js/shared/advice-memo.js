// 建議的種類與記憶草稿預填：控制台與手機版共用，不讀頁面狀態。
function isInformationalAdvice(advice) {
  return advice.kind === 'fyi';
}

function adviceKindLabel(kind) {
  return kind === 'fyi' ? '知會' : '待辦';
}

// 沒有 memo 時以摘要（前 60 字）當標題、摘要加事實當內容預填。
function memoDraftOf(advice) {
  const memo = advice.memo;
  if (memo) return { title: memo.title || '', content: memo.content || '', tag: memo.tag || '', expires_at: memo.expires_at || '' };
  const facts = Array.isArray(advice.facts) ? advice.facts : [advice.facts];
  return {
    title: Array.from(advice.summary || '').slice(0, 60).join(''),
    content: [advice.summary, ...facts].filter(Boolean).join('\n'),
    tag: advice.memo_tag || '',
    expires_at: '',
  };
}
