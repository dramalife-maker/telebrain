// 建議的種類與記憶草稿預填：控制台與手機版共用，不讀頁面狀態。
function isInformationalAdvice(advice) {
  return advice.kind === 'fyi';
}

function adviceKindLabel(kind) {
  return kind === 'fyi' ? '知會' : '待辦';
}

// 建議（或相關卡片）的顯示標題：標題，沒有就是摘要。
function adviceHeading(advice) {
  return advice.title || advice.summary || '';
}

// 採用提議後的顯示標題：提議帶標題就用它；原本以摘要當標題的建議跟著新摘要。
function adoptedAdviceTitle(advice, proposal) {
  if (proposal.title) return proposal.title;
  if (proposal.summary && (!advice.title || advice.title === advice.summary)) return proposal.summary;
  return advice.title;
}

// 沒有 memo 時以顯示標題（前 60 字）當標題、摘要加事實當內容預填。
function memoDraftOf(advice) {
  const memo = advice.memo;
  if (memo) return { title: memo.title || '', content: memo.content || '', tag: memo.tag || '', expires_at: memo.expires_at || '' };
  const facts = Array.isArray(advice.facts) ? advice.facts : [advice.facts];
  return {
    title: Array.from(adviceHeading(advice)).slice(0, 60).join(''),
    content: [advice.summary, ...facts].filter(Boolean).join('\n'),
    tag: advice.memo_tag || '',
    expires_at: '',
  };
}
