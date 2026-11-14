## Why

`inbox-advice-thread-api` 記錄了建議討論並提供讀取、送出與草稿提議接口，但控制台收件匣的建議詳情還沒有討論面板。`docs/design/console.md` 定案建議詳情右側為「與 Telegram 同一串的討論面板」：固定高度、訊息內捲、輸入框在底部、依日期分段；大腦提議的新草稿以綠色標出改動，可採用或保留原本。

## What Changes

- 建議詳情右側新增討論面板「和大腦討論 #<id>」：標題下註明「與 Telegram 的「建議 #<id>」同一串，兩邊同步」與訊息數；訊息區固定高度、內部捲動、依日期分段，使用者與大腦訊息分兩側，來源為控制台或 Telegram 時標明；沒有訊息時顯示說明文字。
- 底部輸入框（自動長高到上限）與 `送出`；Enter 送出、Shift+Enter 換行，使用中文等輸入法選字時按 Enter 不送出。送出後顯示「大腦思考中，可以先去處理其他項目」直到大腦回答出現。
- 面板開著時隨全站輪詢讀取討論；有新訊息時若原本在底部就捲到最新。
- 有待處理的草稿提議時，在回覆草稿上方顯示「大腦提議的新草稿 · 綠色是改動處」，新增或改動的文字以綠色標示，提供 `採用新草稿` 與 `保留原本`。
- 待釐清問題已有答案時，在問題後標示 `✓ 已回答` 並顯示答案。

## Non-Goals (optional)

- 後端修改（接口由 `inbox-advice-thread-api` 提供）。
- 編輯或刪除討論訊息。
- 手機版點進去／返回；窄螢幕時面板堆疊在詳情下方。
- 獨立的網頁聊天室。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-console`: 建議詳情新增討論面板、草稿提議與已回答標示。

## Impact

- Affected specs: `inbox-console`
- Affected code:
  - New: src/static/js/inbox/thread.js
  - Modified: src/static/js/inbox/detail.js（建議詳情版面、提議區、已回答標示）
  - Modified: src/static/index.html、src/static/css/pages.css、src/static/js/app.js（輪詢掛勾）
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/frontend.md、docs/design/implementation-gap.md
- 前置：須在 `inbox-advice-thread-api` 封存後實作。
