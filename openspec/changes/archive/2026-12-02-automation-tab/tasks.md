## 1. 後端

- [x] 1.1 落實 MODIFIED Requirement「Active agent work API」：`GET /api/followups` 加 `status` 篩選與 `status`、`agent_type`、`project`、`result_summary` 欄位（專案名稱以 join 或一次查詢取得，避免 N+1）；不帶參數時回應相容。驗證：單元測試涵蓋三種狀態、未知狀態 400、欄位內容；契約測試更新既有 followups 案例並加 `status=done`。
- [x] 1.2 外部同步卡片需要的「缺參數待辦數」：若現有 API（`/api/todo-sync/status` 等）沒有，於既有狀態 API 加每個連接器的缺參數待辦數與缺少的參數名稱。驗證：單元測試。

## 2. 前端

- [x] 2.1 [after: 1.1, 1.2, connector-editor-redesign] 落實 Requirement「Automation tool groups schedules, followups and external sync」：依 `source/automation.html` 改導覽與自動化分頁（左側子選單＋狀態摘要＋說明）；排程搬入並加篩選；追蹤事項唯讀清單；外部同步從設定頁搬來（含同步間隔、預設連接器、立即同步、新增，卡片內容），設定頁移除該區；`?view=schedule` 相容。總覽「進行中工作」不變。驗證：test-views 涵蓋規格四個情境、子選單摘要數字、即時事件更新各區；調整既有排程與外部同步情境的選擇器（不放寬斷言）。

## 3. 規格盤點

- [x] 3.1 盤點 `settings-web-ui`、`todo-sync-connectors`、`schedule-console` 裡描述外部同步在設定頁或排程分頁名稱的 requirement，加 MODIFIED delta；寫前先 grep 確認 capability。驗證：`spectra validate automation-tab`。

## 4. 整體驗證

- [x] 4.1 [after: 2.1, 3.1] `make build`、`make test`、`make linter`、`make wire` 通過；`scripts/test-views.cjs` 通過；`make contract-test` 全綠。
