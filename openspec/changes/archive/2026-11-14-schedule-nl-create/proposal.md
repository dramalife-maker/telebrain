## Why

排程目前只能在 Telegram 請大腦新增；控制台排程頁可以查看、修改、暫停與刪除，卻不能新增。`docs/design/console.md` 定案排程新增是「一句話描述 → 大腦整理 → 確認後建立」，不做長表單。

## What Changes

- 排程頁右下角「＋ 新增排程」按鈕開啟卡片：輸入一句話，按「交給大腦整理」。
- 新增 `POST /api/schedules/draft`：以大腦 agent 開一個獨立、短命、不掛工具的 session 解析句子，回傳排程草稿，不寫入資料庫；同步等待，逾時 120 秒；客戶端中止時 session 一併關閉。
- 確認卡顯示草稿並可直接修改：標題、執行方式（提醒／Agent）、Agent、傳到哪個聊天、文字或指令，以及時間與重複規則（一次／每天／週一至五／每週幾／每月幾日＋時間，無法結構化時改原始 cron）。
- 新增 `POST /api/schedules/preview`：不經大腦，驗證規則並回傳下次執行時間，供確認卡在修改規則後更新。
- 新增 `POST /api/schedules`：與 MCP `schedule_add` 共用同一套驗證建立排程；聊天必須在允許清單內。建立成功後切到排程頁並選定新排程。
- MCP `schedule_add` 的驗證抽成共用函式，行為不變。

## Non-Goals (optional)

- 詳情頁修改時間與重複規則（`PUT /api/schedules/{id}` 仍不接受 `cron`），留待後續變更。
- 確認卡不提供個人／工作、話題、專案、模型欄位；建立後於詳情修改。
- 不做背景輪詢或草稿保存；重新整理頁面即放棄草稿。
- 不改大腦日常 session，也不把句子寫入對話紀錄。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `schedule-management`: 新增草稿、預覽與建立排程的設定 API，並規定 MCP 與網頁共用建立驗證。
- `schedule-console`: 新增「＋ 新增排程」卡片、等待與取消、可修改的確認卡與建立後選定。

## Impact

- Affected specs: `schedule-management`、`schedule-console`
- Affected code:
  - Modified: src/mcp/tools.rs（`schedule_add` 改用共用驗證）
  - New: src/schedule_draft.rs（草稿 prompt、輸出解析、`ScheduleDrafter` 與 ACP 實作）
  - New: src/schedule_create.rs（MCP 與網頁共用的建立驗證）
  - Modified: src/settings/handlers.rs、src/settings/state.rs、src/settings/mod.rs（三支新接口與 drafter 注入）
  - Modified: src/main.rs、src/lib.rs（建構並注入 drafter）
  - Modified: src/settings/tests.rs（接口測試）
  - New: src/static/js/schedule/create.js（新增卡片、規則編輯器、確認與建立）
  - Modified: src/static/index.html、src/static/css/pages.css、src/static/js/shell/nav.js（右下按鈕）
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/frontend.md、docs/design/implementation-gap.md
