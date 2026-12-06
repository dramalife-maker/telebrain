## 1. 手機前端

- [x] 1.1 落實 `mini-app-ui`「Mini App todos tab」的修改（design「Decisions」）。驗證：`scripts/test-mini.cjs` 涵蓋「Edit sheet has no due time field」、改日期時 PATCH 帶新日期、清空日期送 null；既有待辦情境照舊通過。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Changed 一句白話（例：手機待辦編輯只選到期日，和桌面一致）；`make build` 通過，`scripts/test-mini.cjs` 全綠（含 MINI_TZ=America/Los_Angeles）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在手機打開一個待辦，編輯面板只有到期日。（擁有者已驗收 2026-12-06）
