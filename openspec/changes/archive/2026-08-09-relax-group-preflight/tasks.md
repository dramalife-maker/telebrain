## 1. check_forum_rights 放寬

- [x] 1.1 新增／調整失敗測試：Non-forum group_id passes startup preflight with a warning — `is_forum=false` 回成功（TopicsUnavailable）；Forum group_id still requires admin manage-topics rights — forum 缺權限仍 Err。驗證：紅燈。
- [x] 1.2 實作 `check_forum_rights`／`preflight`（設計決策「非 forum → Ok + warn，不是 soft-error 之後再崩」「forum 路徑維持 fail-fast」「警告是否進 hello」→ 只 log 不改 hello）使 1.1 轉綠；非 forum 時 `tracing::warn`。驗證：`cargo test` 相關測試通過。

## 2. 文件

- [x] 2.1 `README.md`／`config.example.yaml` 說明 `group_id` 可為非 forum（可搭配 `home_thread_id`），但 `/task` 仍需要 Topics forum。驗證：內容審查對齊 design Non-Goals。
