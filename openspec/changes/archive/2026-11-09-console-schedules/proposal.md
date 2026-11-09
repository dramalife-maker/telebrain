## Why

排程頁目前是一張 `ID / Cron / status` 原始欄位的表格，加上只能從「詳情」按鈕開的抽屜表單；`schedule-lifecycle` 已經提供暫停、恢復、刪除與上次執行結果的接口，但網頁上還看不到也用不到。`docs/design/console.md` 定案的排程頁是「清單 → 詳情」雙欄、依狀態篩選、重複規則白話化、詳情先讀後改，這個變更把它做出來。

## What Changes

- 排程頁改為「清單 → 詳情」雙欄：左欄依狀態篩選（全部／啟用中／已暫停／上次失敗／已結束），每列顯示標題、白話規則與下次執行、狀態標記；右欄為選定排程的詳情。
- 重複規則以白話顯示（例：`0 7 * * 1-5` → `週一至五 07:00`），無法轉換時原樣以等寬字顯示 cron；所有時間以 `scheduler.timezone` 顯示。
- 詳情上方顯示狀態、下次執行、上次執行與結果；上次失敗時以紅底區塊（`role="alert"`）顯示 `last_error`。
- 詳情欄位改為先讀後改：標題、類型（個人／工作）、聊天、話題、Prompt；agent 排程另有 Agent、模型、專案。改動累積在儲存列「N 項未儲存。儲存後下次執行就會套用，不需重啟。」，儲存送 `PUT /api/schedules/{id}`，失敗保留輸入並在原處顯示錯誤。
- 模型下拉第一項為「跟隨 Agent 預設（xxx）」，其餘只列該 Agent profile 已啟用的模型；換 Agent 時不相容的模型改回跟隨並提示。
- 暫停／恢復按鈕；刪除按鈕開共用確認框「刪除排程「X」？」，提供「改為暫停」替代。一次性排程時間已過而恢復失敗時，提示到 Telegram 請大腦改時間。
- 網址 `?view=schedule&section=<id>` 記錄選定的排程；行事曆與總覽點排程改為切到排程頁並選定該排程。
- **BREAKING（介面）**：移除排程抽屜（`#schedule-drawer`、`src/static/js/schedule/drawer.js`）。

## Non-Goals (optional)

- 不改後端：所有接口已由 `schedule-lifecycle` 與既有 `PUT /api/schedules/{id}` 提供。
- 不在網頁改時間或重複規則（網頁 PUT 不支援），仍由 Telegram 請大腦修改。
- 不做「＋ 新增排程」右下角按鈕與一句話建立流程（屬後續 `schedule-nl-create`）。
- 不做手機版「點進去／返回」；窄螢幕沿用雙欄堆疊。
- 不做手動「立即執行」按鈕。

## Capabilities

### New Capabilities

- `schedule-console`: 控制台排程頁的清單篩選、白話規則、詳情先讀後改、模型跟隨 Agent、暫停／恢復／刪除與網址選定。

### Modified Capabilities

- `daily-planning`: 行事曆點排程改為開排程頁詳情，不再開抽屜。
- `control-panel-usability`: 移除排程抽屜的鍵盤與 inert 需求（抽屜不再存在）。
- `control-console-shell`: 模型下拉等寬字需求的適用範圍由排程抽屜改為排程詳情。

## Impact

- Affected specs: `schedule-console`（新）、`daily-planning`、`control-panel-usability`、`control-console-shell`
- Affected code:
  - src/static/index.html（排程頁結構、移除抽屜標記）
  - src/static/js/schedule/list.js（清單與篩選）
  - src/static/js/schedule/detail.js（新：詳情、先讀後改、儲存、暫停／恢復／刪除）
  - src/static/js/schedule/rule.js（新：白話規則與時間格式）
  - src/static/js/schedule/drawer.js（移除）
  - src/static/js/shell/url.js、src/static/js/shell/nav.js（排程 section）
  - src/static/js/planning/calendar.js、src/static/js/planning/overview.js（點排程導向排程頁）
  - src/static/css/pages.css（排程頁樣式、移除抽屜樣式）
  - scripts/test-control-panel.cjs（排程頁測試，取代抽屜測試）
  - docs/design/frontend.md、docs/design/implementation-gap.md
