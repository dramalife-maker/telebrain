## Why

Telegram 按鈕（inline keyboard callback）沒有檢查按的人：主場若是群組，任何看得到訊息的成員都能按收件匣候選的加入／略過、建議的加入待辦，以及 ask 選項。callback 資料只帶編號，用客戶端可以送出任意建議編號，把不是這則通知的建議加入待辦；失敗時回給按鈕者的錯誤文字可能含資料庫或外部服務的原始錯誤。

## What Changes

- 所有 callback（收件匣候選、建議、ask 選項）處理前，按的人必須在該訊息所屬聊天的允許名單內（與一般訊息相同的 `allowed_users_by_chat` 規則）；不符合時只回「你沒有權限操作這個按鈕」，不執行任何動作。
- 建議 callback 另外要求：按鈕所在訊息的 chat 與 message id 必須等於該建議的 `home_chat_id` 與通知 `sent_message_id`；不符時回「這個按鈕已失效」，不執行。
- 回給按鈕者的失敗文字改為固定的通用句子（例如「加入待辦失敗，請到控制台查看」），原始錯誤只寫 log。

## Non-Goals

- 不改按鈕外觀與既有成功流程。
- 不改控制台 HTTP API 的授權（已有本機 Host 與同源檢查）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`：建議按鈕檢查按的人與所在訊息。

## Impact

- 後端：src/chat/telegram.rs（handle_callback 授權、錯誤文字）、src/inbox/actions.rs 或 src/main.rs（建議 callback 傳入 chat 與 message id 比對）、相關測試。