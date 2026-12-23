## Why

擁有者 2026-12-22 要把前端重複的邏輯抽成共用元件。這份 change 是他選的五項裡的請求工具與抽屜外殼（另三項在 `frontend-shared-helpers`）：控制台有六個各自寫的 JSON 請求包裝，錯誤訊息的取法各不相同；記憶、Agent、心跳三個右側抽屜各自寫了一樣的開關、Escape、inert 維持與放棄修改確認，放棄修改的文字也不一致。

## What Changes

- 新增 `views/js/core/request.js` 的 `requestJSON(url, { method, body, headers, fallback })`：本文以 JSON 送出；回應不是 2xx 或本文 `ok` 是 `false` 時丟 `RequestError`（`status` 連不上時是 0、`body` 是讀到的本文），訊息取 `errors[0].message` 或 `error`，都沒有時是「fallback（HTTP 狀態）」，連不上時是 `無法連線，請確認服務仍在運行後再試`。
- `updateRequest`、`agentRequest`／`externalSend`、`todoTypeRequest`、`ctxSend`（`ctxRequest` 拿掉）、`studioRequestJSON`（拿掉）、`requestHeartbeatChecklist` 改用它；待辦的改狀態、新增、改類型、恢復自動更新，收起下一步清單、重開建議討論與建立排程也改用它。其餘回應要特別處理的請求（代發、首次設定、外部同步、收件匣的略過與復原等）不動。
- 新增 `views/js/shell/drawer.js`：`setupDrawer(name, { isOpen, isBusy, isDirty, close })` 接上遮罩、關閉鈕、Escape、未儲存確認、離開頁面提醒與 `.shell` 的 inert，回傳 `show`、`hide(focus)`、`requestClose`；`confirmDiscardChanges(onDiscard, title)` 是放棄修改的共用確認（內文 `關閉後這次的修改不會保留。`、按鈕 `放棄`／`繼續編輯`、紅色）。記憶、Agent、心跳抽屜改用 `setupDrawer`；外部同步對話框與待辦編輯框改用 `confirmDiscardChanges`，標題照舊。
- 使用者看得到的差別：Agent 抽屜的放棄確認標題改成 `放棄未儲存的修改？`（同另兩個抽屜）；外部同步的放棄確認內文不再重複標題；待辦編輯框的放棄確認內文改成 `關閉後這次的修改不會保留。`，確認鈕變紅；伺服器沒給訊息的失敗多帶 HTTP 狀態。

## Non-Goals

- 手機版的 `miniApi`（帶通行證，另一套錯誤處理）。
- 分頁列、複製按鈕、時間格式、確認框搬家。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

（無）

## Impact

- `views/js/core/request.js`（新）、`views/js/shell/drawer.js`（新）、`views/index.html`。
- `views/js/shell/{status,checklist}.js`、`views/js/settings/{agent-home,agent-drawer,external-ai,todo-types,todo-sync}.js`、`views/js/data/{nav,projects,memory}.js`、`views/js/studios/studios.js`、`views/js/schedule/{automation,create}.js`、`views/js/planning/todos.js`、`views/js/inbox/thread.js`。
- 測試：`scripts/test-views.cjs`（Agent 抽屜與外部同步的放棄確認文字）。
- 文件：`docs/design/frontend.md`。
