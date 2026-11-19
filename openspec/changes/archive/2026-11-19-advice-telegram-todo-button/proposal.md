## Why

主動建議的「加入待辦」目前只在控制台（3d70858）。operator 多半在 Telegram 看到建議通知，要記成待辦還得切到控制台，使用者要求在 Telegram 通知上直接提供按鈕。

## What Changes

- 主場建議通知送出時附一顆 inline 按鈕 `加入待辦`；按下後走與 `POST /api/inbox/advice/{id}/accept` 相同的流程（取該建議擁有的最新 inbound 來源、同一待辦目的地與內容模板、寫入 `todo_ref`）。
- 成功後按鈕換成不可再加入的狀態按鈕 `已加入待辦 <ref>`；失敗時以 callback 提示錯誤並保留按鈕。
- 通知被再判斷編輯時，依建議狀態重新附上鍵盤：未加入且未結案為 `加入待辦`、已加入為狀態按鈕、已結案則無按鈕。
- 建議加入待辦的判斷與執行抽成共用函式，HTTP API 與 Telegram callback 共用。
- `ChatAdapter` 新增可帶按鈕的送出與編輯方法，預設實作忽略按鈕，Telegram 實作附上 inline keyboard。

## Non-Goals

- 通知上的「略過」按鈕。
- 控制台加入待辦後同步更新 Telegram 按鈕（之後按下 Telegram 按鈕時才換成狀態按鈕）。
- 「有新進展」短訊上的按鈕（`advice-progress-ping`）。
- 已送出的舊通知回補按鈕（下次被編輯時才依狀態附上）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-proactive-advice`：主場建議通知附加入待辦按鈕，編輯時依狀態維持鍵盤。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - Modified: src/chat/mod.rs, src/chat/telegram.rs, src/brain.rs, src/inbox/advice.rs, src/inbox/actions.rs, src/settings/handlers.rs, src/main.rs, src/settings/tests.rs
  - New: none
  - Removed: none
- 排程：與 `advice-progress-ping` 同改 `src/inbox/advice.rs`，須在其 commit 後實作。
