## Why

使用者在建議 #50 的討論面板送出訊息後，大腦已回答（`GET /api/inbox/advice/50/thread` 有 role=brain 的訊息、`busy=false`），但「大腦思考中，可以先去處理其他項目」一直不消失。原因：`src/static/js/inbox/thread.js` 把 `POST .../messages` 回傳的 `message_id`（Telegram 訊息 id，數值很大）存成 `lastSentMessageId`，再用討論訊息的資料庫 `id` 與它比較（`m.id > lastSentMessageId`），兩種編號不可比，條件永遠不成立。

## What Changes

- 送出前記下目前討論中最大的訊息資料庫 `id`（沒有訊息則為 0）作為基準；思考中顯示到出現 `role=brain` 且 `id` 大於該基準的訊息，或接口回 `busy: false` 且已有這樣的訊息為止；不再使用回傳的 Telegram `message_id` 做比較。
- `scripts/test-control-panel.cjs` 新增測試：mock 的 `POST .../messages` 回傳很大的 `message_id`（例如 98765），接著 thread 回傳一則 `id` 較小但比送出前最大 id 大的 brain 訊息，斷言思考中提示消失；另一條斷言在 brain 訊息出現前提示保持顯示。

## Non-Goals (optional)

- 不改後端、討論 API 或其他面板行為。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/js/inbox/thread.js、scripts/test-control-panel.cjs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
