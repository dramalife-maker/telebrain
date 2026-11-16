## Why

使用者回饋：總覽頁頂端的 `總覽` 大標題多餘，上方導覽分頁已標示目前所在頁面。行事曆頁有同樣的頁面標題與說明，同理處理。

## What Changes

- 總覽（`#view-overview`）與行事曆（`#view-calendar`）的 `h1` 改為視覺隱藏（沿用既有 `.visually-hidden`），保留給讀屏軟體作為頁面主標題。
- 移除兩頁的 `.page-description`（`今天要做什麼。`、`查看待辦與排程的安排。`）。
- 隱藏後頁面上方間距調整為內容直接從原標題位置開始，不留空白。
- 若既有測試斷言這兩個標題「可見」或說明文字存在，改為斷言 `h1` 仍存在於文件中但視覺隱藏、說明文字不存在；其他測試期望不變。新增測試：兩頁 `h1` 存在且 `getBoundingClientRect` 寬高為 1px 以下或位於可視範圍外、`.page-description` 不存在。

## Non-Goals (optional)

- 不改收件匣、排程、情境、設定清單欄內的標題（屬清單欄設計）。
- 不改首次設定頁與日誌頁標題。
- 不改導覽或其他版面。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/index.html、src/static/css/pages.css、scripts/test-control-panel.cjs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
