## 1. 改為進行中時自動填開始時間

- [x] 1.1 符合「Todo planned start」：在共用資料層的狀態變更中，狀態變成 doing 且 start_at 為空時填入 scheduler.timezone 的當下時間（YYYY-MM-DD HH:MM，時間來源可注入以便測試），已有值不動、離開 doing 不清除、自動值不受開始不晚於期限限制；控制台 PATCH（含同時改欄位與狀態的請求）、mytodo_start、mytodo_update 都經過這條路徑。驗證：資料層與 API／MCP 測試涵蓋全部 scenario（新 scenario 修改前失敗），`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning、`node scripts/test-control-panel.cjs` 全過。