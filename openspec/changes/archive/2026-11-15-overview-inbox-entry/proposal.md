## Why

`docs/design/console.md` 定案總覽右側欄放「收件匣入口與 agent 進行中」，目前右側欄只有 agent 進行中。收件匣頁與 `GET /api/inbox` 已上線，總覽應該一眼看到有多少待處理並能一鍵前往。

## What Changes

- 總覽右側欄最上方新增「收件匣」區塊（在 agent 進行中之上）：標題 `收件匣`；摘要行 `<n> 個待確認 · <m> 則建議`（只計未過期）；右側連結 `<pending> →` 前往收件匣頁。
- 待處理為 0 時摘要行改為 `都處理完了`，連結仍可前往。
- 收件匣未啟用時不顯示此區塊；讀取失敗時顯示 `無法載入收件匣`，不影響總覽其他區塊。
- 資料與導覽徽章共用同一次 `GET /api/inbox` 輪詢結果，不另發請求。

## Non-Goals (optional)

- 在總覽直接處理候選或建議（加入、略過）。
- 列出個別候選或建議的標題。
- 後端修改。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `daily-planning`: 總覽右側欄新增收件匣入口。

## Impact

- Affected specs: `daily-planning`
- Affected code:
  - Modified: src/static/index.html（`#overview-aside` 新增區塊）
  - Modified: src/static/js/shell/status.js（輪詢結果分享給總覽）、src/static/js/planning/overview.js
  - Modified: src/static/css/pages.css
  - Modified: scripts/test-control-panel.cjs
  - Modified: docs/design/implementation-gap.md

