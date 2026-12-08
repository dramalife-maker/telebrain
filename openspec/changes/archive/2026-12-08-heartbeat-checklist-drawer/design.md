## Context

- 現況：views/index.html:319-322 心跳區塊內是 `<textarea id="heartbeat-checklist">` 與「儲存自訂項目」按鈕；views/js/schedule/automation.js:177-210 讀取（只在沒有未儲存修改時覆蓋）與儲存。
- 既有抽屜：`#agent-drawer-overlay`／`#agent-drawer`（views/index.html:1067-1085、views/js/settings/agent-drawer.js），右側滑出、陰影、頭部關閉鈕、底部未儲存／儲存。

## Decisions

- 新增獨立的 `#heartbeat-drawer-overlay`，套用與 agent 抽屜相同的 CSS（抽出共用 class，例如 `.side-drawer`，或直接共用既有 class）；不重用 agent 抽屜的 DOM，兩者狀態互不干擾。
- 摘要列放在原文字框位置；項目數以非空白行計算。
- 抽屜開啟時載入最新內容；未儲存修改的判斷與「沒有修改才覆蓋」沿用現有邏輯（改為抽屜內的文字框）。
- 儲存成功：關閉抽屜、更新摘要、在摘要列顯示「已儲存」；失敗：抽屜不關，顯示錯誤。
- 焦點：開啟時聚焦文字框，關閉後回到「編輯…」按鈕；Esc 關閉。
- 原有提示文字（自訂項目每次心跳都會交給助手判斷…）移到抽屜內文字框上方。

### 圖示優先（擁有者要求）

- 「編輯」用圖示按鈕 `btn-icon`＋`#i-pencil`，`aria-label`／`data-tip`「編輯自訂項目」，不顯示文字。
- 抽屜關閉用 `dialog-close-icon btn-icon`＋`#i-x`（同 agent 抽屜）。
- 儲存用 `btn-icon-text`＋`#i-save`＋「儲存」（同 agent 抽屜底部）。
- 新按鈕一律先用既有圖示與 `btn-icon`／`btn-icon-text` 樣式，不新增純文字按鈕。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：`scripts/test-views.cjs` 涵蓋開啟、編輯、未儲存標記、儲存後摘要更新、未儲存時關閉要確認、Esc 與焦點回復。