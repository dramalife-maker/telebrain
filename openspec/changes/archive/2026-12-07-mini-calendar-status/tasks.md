## 0. 前置

- [x] 0.1 確認 `advice-send` 已提交（兩者都改 views/mini）；未提交不開工。

## 1. 手機前端

- [x] 1.1 [after: 0.1] 落實 `mini-app-ui`「Mini App calendar tab」的修改（design「Decisions」），版面照 `dist/proto/mini-calendar-status.html` A。驗證：`scripts/test-mini.cjs` 涵蓋「Todos show their status labels」「Future todos show not started or in progress」，既有行事曆情境照舊通過（預設與 MINI_TZ=America/Los_Angeles）。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Added 一句白話（例：手機行事曆的待辦右邊顯示狀態：未開始／進行中／已完成／逾期）；`make build` 通過，`scripts/test-mini.cjs` 全綠。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在手機行事曆看到各待辦右邊的狀態標籤，深淺色各看一次。（擁有者已驗收 2026-12-07）
