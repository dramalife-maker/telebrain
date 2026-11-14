## Why

排程建立後，控制台詳情頁無法修改時間、重複規則與執行方式（提醒／Agent），只能回 Telegram 請大腦修改，額外花費大腦 token；一次性排程時間已過時，恢復失敗也只能這樣解決。`schedule-nl-create` 已提供規則編輯器與不經大腦的 `POST /api/schedules/preview`，可直接沿用。

## What Changes

- `PUT /api/schedules/{id}` 新增可選的 `cron` 與 `is_recurring`（須同時提供），以 MCP `schedule_edit` 相同規則驗證並從現在重算 `next_run`；暫停狀態不變；已結束的排程不可編輯。
- `PUT` 以是否帶 `agent` 決定 `kind`：帶則為 `agent`，不帶則為 `static` 並清除 agent、模型與專案。
- 詳情頁新增「執行方式」（提醒／Agent）與「重複」兩列，沿用先讀後改與儲存列；「重複」使用新增排程卡片的規則編輯器，修改後以 preview 顯示下次執行，預覽錯誤時不可儲存。
- 規則編輯器從 `src/static/js/schedule/create.js` 抽成共用的 `src/static/js/schedule/rule-editor.js`，新增卡片與詳情共用。
- 一次性排程恢復失敗的提示改為 `請先在「重複」修改時間。`。

## Non-Goals (optional)

- 不改 MCP `schedule_edit` 的行為。
- 不允許編輯已結束排程的規則或欄位。
- 規則編輯器的形狀與 cron 對應沿用 `schedule-nl-create`，不新增形狀。
- 不提供手動「立即執行」。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `schedule-management`: 設定 API 可修改排程的規則與執行方式。
- `schedule-console`: 詳情頁新增執行方式與重複欄位，並更新恢復失敗的提示文字。

## Impact

- Affected specs: `schedule-management`、`schedule-console`
- Affected code:
  - Modified: src/settings/handlers.rs（`update_schedule`、`UpdateScheduleRequest`）
  - Modified: src/settings/tests.rs
  - Modified: src/mcp/tools.rs（`schedule_edit` 的規則驗證抽為共用函式時）
  - Modified: src/schedule_create.rs（加入規則編輯共用驗證）
  - New: src/static/js/schedule/rule-editor.js
  - Modified: src/static/js/schedule/create.js、src/static/js/schedule/detail.js、src/static/index.html、src/static/css/pages.css
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/frontend.md、docs/design/implementation-gap.md
- 前置：須在 `schedule-nl-create` 完成並封存後實作（沿用其 `rule-editor` 來源、preview 接口與 `src/schedule_create.rs`）。
