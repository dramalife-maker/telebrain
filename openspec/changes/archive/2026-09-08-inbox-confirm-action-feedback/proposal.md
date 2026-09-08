## Why

Inbox 待確認清單按下「進 todo」或「略過」後，操作者得不到任何回饋：`handle_callback` 呼叫 `answer_callback_query` 時不帶文字（Telegram 因此不顯示 toast），接著把工作丟給 fire-and-forget 的 inbox handler，原訊息文字與 inline 鍵盤都維持原樣。操作者無法分辨「已成功寫入待辦」「這則早就處理過」還是「寫入失敗」，只能自己去翻 mytodo 或 log 確認，而且按鈕還留著會讓人反覆重按。

## What Changes

- 按鈕動作改為先執行、後回覆：inbox callback 的處理結果決定 `answer_callback_query` 的文字，操作者會看到 `已加入待辦 #<id>`、`已略過`、`這則已處理過`、`找不到這則訊息` 或 `處理失敗：<原因>`。
- 成功或已處理的動作會把該候選那一列 inline 按鈕就地換成單一顆狀態按鈕（`✅ 已加入待辦 #<id>`、`⏭ 已略過`、`✔ 已處理過`），其餘候選的按鈕不受影響。
- 狀態按鈕使用新的 `inbox:done:…` callback 動作，按到時只回報「這則已處理過」，不觸發任何寫入。
- 失敗或找不到記錄時不編輯鍵盤，讓操作者可以重試。
- `confirm_add` 的 `add_todo` callback 回傳型別由 `Result<(), String>` 改為 `Result<i64, String>`，讓成功回饋能帶出本地 todo 編號。**BREAKING**（僅專案內部 API，無對外介面變動）。
- `TelegramAdapter` 的 inbox callback handler 型別由同步 `Fn(InboxCallback)` 改為回傳 future 的形式，讓 adapter 能等到結果再回覆與編輯鍵盤。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-digest`: 確認清單的 inline 動作除了寫入 mytodo／標記狀態外，還必須把結果回報給操作者並更新該候選的按鈕狀態。

## Impact

- Affected specs: inbox-digest
- Affected code:
  - Modified:
    - src/chat/telegram.rs
    - src/inbox/confirm.rs
    - src/main.rs
  - New: (none)
  - Removed: (none)

