## Why

使用者升級 telebrain 後無從得知這次改了什麼。專案已有寫給使用者看的中文 `CHANGELOG.md`（每次上版由 package-release 流程更新），但只存在 repo 裡，控制台看不到。使用者要求在前端提供版本更新紀錄。

## What Changes

- 後端在編譯時內嵌 `CHANGELOG.md`，提供 `GET /api/changelog`，回傳目前版本與解析後的各版紀錄（版本、日期、分類與條目），不含 `Unreleased` 段。
- 控制台右下角的版本標示（`v0.9.0 · 已運行 …`）改為可點擊的按鈕，點擊開啟「更新紀錄」對話框。
- 對話框列出所有版本，目前版本（找不到時為最新一版）預設展開，其餘收合；分類名稱顯示為中文（新增、變更、修正、移除、安全、即將移除）。
- 版本更新後，這個瀏覽器尚未看過目前版本的紀錄時，版本標示顯示小紅點；開啟對話框一次後消失（記錄在 localStorage）。

## Non-Goals

- 從網路抓取 GitHub Release 或其他遠端紀錄。
- 編輯更新紀錄的介面。
- Telegram 端通知新版本。
- 自動彈出對話框。

## Capabilities

### New Capabilities

- `console-changelog`：更新紀錄 API、版本標示入口、對話框與新版提示。

### Modified Capabilities

（無）

## Impact

- Affected specs: console-changelog（新）
- Affected code:
  - Modified: src/settings/handlers.rs, src/settings/tests.rs, src/lib.rs, src/static/index.html, src/static/css/shell.css, src/static/js/shell/status.js, scripts/test-control-panel.cjs, docs/design/frontend.md
  - New: src/changelog.rs, src/static/js/shell/changelog.js
  - Removed: none
- 需要重新建置與重啟；之後每次上版更新 `CHANGELOG.md`，重新建置後內容自動跟著更新。
