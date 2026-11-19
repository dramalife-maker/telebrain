## Problem

主動建議去重上線後（211db6a），對方在同話題追加訊息時，只會就地編輯原本的主場通知。Telegram 編輯訊息不會推播，operator 不知道建議內容已因對方的新訊息而改變。

## Root Cause

再判斷結果為 update 時，`AdviceRunner` 只呼叫 `edit_home_notice` 就地改寫原通知；沒有任何會觸發推播的新訊息。

## Proposed Solution

- 再判斷結果為 update，且本次觸發訊息中至少有一則是對方的 inbound 時，在原通知編輯完成後，於同一主場 chat／thread 另送一則短訊，以 Telegram 回覆（reply_to）原通知：`建議 #<id> 有新進展：<新 summary，截至 200 字>`。
- 只由 operator 自己的 outbound 觸發的 update、resolved、separate、再判斷失敗都不送。
- 短訊以 `record_discussion_message` 記為該建議的 brain 討論訊息（via telegram，帶 telegram_message_id），因此直接回覆這則短訊也會接回該建議的討論。
- 送出失敗只記 log，不重試，不回滾已存的再判斷結果。

## Non-Goals

- 改變原通知的編輯方式或內容格式。
- 控制台的提醒。
- Telegram 建議通知上的「加入待辦」按鈕（另案 `advice-telegram-todo-button`）。

## Success Criteria

- 對方追加訊息造成 update 時，主場收到一則回覆原通知的「有新進展」短訊；只有 operator 回覆造成的 update 不送。
- 回覆該短訊會接回同一則建議的討論。
- 短訊送出失敗時 update 結果仍保留，且只記一次 log。
- `cargo test --lib` 新增案例通過。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - Modified: src/inbox/advice.rs, src/inbox/advice_thread.rs
  - New: none
  - Removed: none
