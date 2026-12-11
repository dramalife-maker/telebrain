// 建議一鍵代發的共用邏輯：控制台與手機版共用，不讀頁面狀態，也不呼叫 API。
const ADVICE_SEND_MAX_CHARS = 4096;
const ADVICE_PLACEHOLDER_MARK = '[請填入';

// 文字裡還沒填的 [請填入…] 處數；缺右括號的也算一處。
function advicePlaceholderCount(text) {
  const value = String(text || '');
  const closed = (value.match(/\[請填入[^\]]*\]/g) || []).length;
  return Math.max(closed, value.includes(ADVICE_PLACEHOLDER_MARK) ? 1 : 0);
}

// 不能送出的原因；可以送出時是空字串。
function adviceSendProblem(text) {
  const value = String(text || '').trim();
  if (!value) return '內容不可為空';
  if (Array.from(value).length > ADVICE_SEND_MAX_CHARS) return '內容超過 ' + ADVICE_SEND_MAX_CHARS + ' 字';
  const blanks = advicePlaceholderCount(value);
  if (blanks > 0) return '有 ' + blanks + ' 處 [請填入…] 還沒填，填好才能送出';
  return '';
}

// 每次打開確認框換一個新的識別，伺服器靠它不重送。
function newAdviceSendKey() {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID();
  return 'k' + Date.now().toString(36) + Math.random().toString(36).slice(2, 10);
}

// 這一題（從 0 起算）在討論串的 answers 裡有非空白的答案；有答案的題目不顯示「代問」。
function adviceQuestionAnswered(answers, index) {
  return String((answers && answers[String(index)]) || '').trim() !== '';
}

function adviceOutboundLabel(entry) {
  return entry.origin === 'auto' ? '助理代回' : '你代發';
}

// 討論紀錄與代發紀錄依時間合併；同一時間點討論訊息排在前面。
function adviceThreadEntries(thread) {
  const entries = [];
  for (const message of thread.messages || []) entries.push({ type: 'message', at: message.created_at || '', item: message });
  for (const record of thread.outbound || []) entries.push({ type: 'outbound', at: record.created_at || '', item: record });
  return entries
    .map((entry, index) => ({ entry, index }))
    .sort((a, b) => (a.entry.at < b.entry.at ? -1 : a.entry.at > b.entry.at ? 1 : a.index - b.index))
    .map(({ entry }) => entry);
}

// 確認框的目的地說明：聊天名稱與 chat id（名稱是對方可以改的，所以一併顯示 id）、話題與被回覆那句的開頭。
function adviceSendTargetParts(send) {
  return {
    chat: send.chat_title || ('Chat ' + send.chat_id),
    chatId: String(send.chat_id),
    topic: send.thread_title || '',
    quote: send.reply_to_text || '',
  };
}

// 送出失敗時確認框顯示的文字；伺服器的訊息優先。
function adviceSendFailureText(status, body) {
  if (body && body.error) return body.error;
  return '送出失敗（HTTP ' + status + '）';
}

// 自動送過、對方已回覆而擁有者還沒處理的建議（awaiting_owner）掛的字樣。
const ADVICE_WAITING_LABEL = '對方已回覆，等你確認';

// 失敗那一則的原因行；被擋下的自動送出另有字樣。
function adviceOutboundFailure(entry) {
  const label = entry.origin === 'auto' && entry.status === 'rejected' ? '未自動送出：' : '未送出：';
  return label + (entry.error || '送出失敗');
}
