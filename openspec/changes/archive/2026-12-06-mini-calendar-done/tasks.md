## 1. 手機前端

- [x] 1.1 落實 `mini-app-ui`「Mini App calendar tab」的修改（design「Decisions」）。驗證：`scripts/test-mini.cjs` 涵蓋「Done todo moves to its completion day」「Done todo without due date appears on its completion day」「Cancelled todo is hidden」、待辦頁已完成清單不受行事曆載入影響，既有「Selecting a day lists its items」照舊通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Fixed 一句白話（例：手機行事曆的已完成待辦和桌面一樣放在完成那天）；`make build` 通過，`scripts/test-mini.cjs` 與 `scripts/test-views.cjs` 全綠。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在手機行事曆看到已完成的待辦出現在完成那天並打 ✓，到期日那格不再出現。（擁有者已驗收 2026-12-06）
