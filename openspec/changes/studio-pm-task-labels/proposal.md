## Why

擁有者 2026-12-22 要調整工作室 PM 聊天：PM 講到某個 worker 的任務時，要像 Claude Duet 標出訊息在講哪件任務那樣，一眼看出是哪件任務。現在 PM 訊息下面掛整張任務卡片（標題、狀態、一行摘要），跟 PM 自己的文字重複，訊息又長。擁有者選了拿掉卡片、只留標籤；只改 PM 聊天，任務頁不動。

## What Changes

- PM 訊息帶的任務（`studio_say` 的 `task_ids`）不再顯示成文字下方的卡片，改成文字上方的任務標籤：回覆箭頭 ↪、任務狀態圖示、任務標題；完成未看的藍點也在標籤上；按了打開任務頁；刪掉的任務顯示 `這件任務已刪除`、不能按。
- 一則訊息講好幾件任務時一件一行。連續幾則同一角色講同一組任務時，只有第一則有標籤；中間插進別的訊息就重新標。
- 擁有者按選項回答的訊息（本來就帶那件任務的編號）在泡泡上方也有同樣的標籤。
- 等擁有者回答的選項按鈕改放在帶這件任務的最新一則 PM 訊息的文字下面，前面一行 `等你：<問題>`。
- PM 的開場提示與 `studio_say` 的 `task_ids` 說明改成：講到某件任務時一定要帶它的編號；worker 問擁有者時給 PM 的通知改說按鈕在帶這件任務的訊息下方。
- 不改 API、不改資料庫、不加 migration。

## Non-Goals

- 任務頁、任務面板的樣子。
- 系統訊息與協調者訊息的標籤。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `studios`：PM 聊天以任務標籤取代任務卡片。

## Impact

- `views/js/studios/studios.js`、`views/css/pages.css`。
- `domain/studio/prompts.go`、`services/mcp/studio.go`（提示文字）。
- 測試：`scripts/test-views.cjs`、`domain/studio/report_test.go`。
- 文件：`docs/subsystems/studios.md`、`CHANGELOG.md`。
