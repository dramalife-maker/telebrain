## 1. 已完成待辦 API

- [x] 1.1 符合「Completed todo API」：新增 `GET /api/todos/completed?from=&to=`，依 scheduler.timezone 將 completed_at 換算為本地日期篩選、回傳 completed_date／completed_time、排除已取消與無 completed_at、範圍與日期驗證 400、無 store 503、同源檢查。驗證：src/settings/tests.rs 涵蓋 scenario（修改前失敗），`cargo test` 全過、`cargo fmt --check`、`cargo clippy` 無新 warning。

## 2. 總覽顯示

- [x] 2.1 [after: 1.1] 符合「Completed todos on Overview」：總覽當天清單下方加預設收合的 `已完成 N` 群組（刪除線標題＋完成時間，0 筆不顯示）、取消勾選改回 open、在總覽打勾後移入群組並保留復原提示、週條顯示 `✓ N`。驗證：scripts/test-control-panel.cjs 新增測試涵蓋 scenario（mock API，修改前失敗），既有測試與 hover 對比測試全過，`node scripts/test-control-panel.cjs` 連跑兩次 exit 0。