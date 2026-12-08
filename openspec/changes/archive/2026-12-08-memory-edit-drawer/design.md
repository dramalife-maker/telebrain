## Context

- 現況：views/js/data/memory.js `buildMemoryDraft`（新增，就地卡片）與 `buildMemoryEditorCard`（編輯，就地卡片）；卡片按鈕 `ctxButton('編輯','ctx-memory-edit',{icon:'pencil'})`、刪除 `ctx-memory-delete`。
- 既有抽屜：agent 抽屜（views/index.html:1067-1085）、心跳自訂項目抽屜（heartbeat-checklist-drawer，已有共用樣式的話沿用）。

## Decisions

- 新增 `#memory-drawer-overlay`（DOM 獨立），樣式沿用既有抽屜共用 class。
- 欄位元件沿用 `buildMemoryFields`、快捷鈕、習慣範圍與新增範圍邏輯，只是改放到抽屜裡；`memoryUi.editingId`／`memoryUi.draft` 改為抽屜狀態。
- 圖示優先：
  - 卡片編輯：`btn-icon`＋`#i-pencil`，aria-label／data-tip「編輯記憶」。
  - 抽屜關閉：`dialog-close-icon btn-icon`＋`#i-x`。
  - 儲存：`btn-icon-text`＋`#i-save`＋「儲存」。
  - 刪除：`btn-icon-text tone-danger`＋`#i-trash`＋「刪除」，按下先確認。
  - 新增按鈕維持現有 `#i-plus` 圖示。
- 字數：內容旁 `N / 1200`，超過時變紅並停用儲存。
- 儲存成功：關閉抽屜、重新載入清單並把焦點放回該卡片的編輯鈕（新增則回新增鈕）；失敗：不關、顯示錯誤。
- 未儲存確認：「放棄未儲存的修改？」。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：`scripts/test-views.cjs` 涵蓋編輯開抽屜並儲存、新增用同一抽屜、未儲存關閉要確認、刪除確認、字數超過停用儲存、焦點回復；既有記憶頁測試改為走抽屜。