## Why

擁有者 2026-12-02 回報：監聽對話清單只來自 `MessagesGetDialogs` 的最近 50 筆（`services/userclient/source.go` 的 `dialogLimit`），聊天多時近期的群組也可能不在清單裡。`settings-redesign` 又拿掉了手動輸入 Chat ID 的入口，這種對話因此沒辦法加入監聽。主規格 `inbox-capture`「Settings can edit whitelists manually and from recent chats」仍要求可以用 chat id 手動加入。

## What Changes

- 新增 `GET /settings/api/inbox/search-dialogs?q=`：用帳號的完整對話清單（分頁讀取，最多 1000 筆）找名稱包含關鍵字或 chat id 相同的對話，最多回 50 筆。完整清單在記憶體快取 5 分鐘，連續搜尋不會一直翻頁。
- 「監聽的對話」：
  - 搜尋框先比對畫面上已有的對話；沒有符合時，自動向帳號完整清單搜尋。
  - 搜尋也找不到時，顯示「用 Chat ID 加入」：輸入 chat id、選擇私訊或群組、可填顯示名稱，加入後立即儲存。
  - 已監聽的對話排在最上面。
- 更新 `inbox-capture` 的白名單編輯 requirement，改成上述行為。

## Non-Goals

- 不改白名單儲存格式與 `PUT /settings/api/setup/inbox`。
- 不改第一次設定精靈的選對話步驟（精靈只列最近對話）。

## Impact

- 影響規格：`inbox-capture`（MODIFIED 一條、ADDED 一條）。
- 影響程式：`services/userclient`（分頁讀對話、快取）、`application/userclient/query`、`controllers/userclient`、`routers/console.go`、`views/js/settings/inbox.js`、`views/index.html`、`views/css/pages.css`、`scripts/test-views.cjs`、契約測試。
- 依賴：排在 `connector-test-push-flow` 之後。擁有者指示：五號消化完手上的工作才派。
