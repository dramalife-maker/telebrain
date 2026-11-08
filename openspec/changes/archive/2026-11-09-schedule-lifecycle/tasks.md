## 1. 資料

- [x] 1.1 實作「暫停以 paused_at 欄位表示」與「上次執行紀錄」的欄位：`schema.sql` 與 `apply_schema` 新增 `paused_at`、`last_run_at`、`last_result`、`last_error`（`ensure_column`），`ScheduleRow`、`ScheduleSummary` 帶出這些欄位。驗證：`src/db/store.rs` 測試以舊表套用後欄位存在、既有資料不變、重跑不出錯；`cargo test --lib db` 通過。

## 2. 排程器

- [x] 2.1 實作「暫停中的排程不觸發也不顯示在行事曆」、「Calendar API」與「Schedule lifecycle status transitions」的暫停規則：`due_schedules` 排除已暫停；行事曆 API 與總覽週列只展開未暫停的排程。驗證：store 測試暫停中的到期排程不在結果中；`src/settings/tests.rs` 斷言行事曆不含暫停中的排程。[after: 1.1]
- [x] 2.2 實作「上次執行紀錄」的寫入、「Schedule run outcome is recorded」、「Schedule triggers do not persist run records or resumable sessions」與「Schedule trigger failures are reported via chat, not silently persisted」：`fire` 與 `execute_now` 依對應表寫入 `last_run_at`、`last_result`、`last_error`，通知聊天的行為不變。驗證：`src/scheduler.rs` 測試涵蓋成功、失敗（含逾時）、略過、手動執行四種情況，且失敗仍有聊天通知。[after: 1.1]
- [x] 2.3 實作「恢復時不補跑」與「Schedule pause and resume」：暫停寫 `paused_at`，恢復清除並從現在算下一次；一次性排程時間已過時恢復失敗。驗證：測試涵蓋週期性恢復後 `next_run` 在現在之後、一次性已過期恢復回錯誤且狀態不變、對已結束排程回錯誤。[after: 2.1]

## 3. API 與大腦

- [x] 3.1 實作「篩選條件」、「暫停與恢復的接口」、「刪除是真的刪除」與「Schedule deletion and status filters」：`GET` 回傳新欄位、`status` 篩選、`POST pause/resume`、`DELETE`；`PUT` 允許編輯暫停中的排程。驗證：`src/settings/tests.rs` 涵蓋五種篩選、暫停恢復的回應、刪除 200 與 404、編輯暫停中排程不會自動恢復。[after: 2.2, 2.3]
- [x] 3.2 新增 MCP 工具 `schedule_pause`、`schedule_resume` 並加入工具清單，`schedule_list`、`schedule_get` 顯示暫停與上次執行狀態；`schedule_remove` 行為不變。驗證：`src/mcp/tools.rs` 測試涵蓋暫停、恢復、清單顯示、`schedule_remove` 仍標成已結束。[after: 2.3]

## 4. 文件與驗收

- [x] 4.1 更新 `docs/design/implementation-gap.md` 的排程項目。驗證：內容審閱。[after: 3.1, 3.2]
- [x] 4.2 跑完整檢查。驗證：`cargo fmt --check`、完整 `cargo test`、`cargo clippy --all-targets`（無新增警告）、`node scripts/test-control-panel.cjs`、`git diff --check` 全數通過。[after: 4.1]
- [x] 4.3 真實驗收：停機前把 `telebrain.db`、`-wal`、`-shm` 複製到 repo 外並回報路徑（只複製不讀取），以 psmux 路徑重啟，確認 `/api/schedules` 回傳新欄位且既有排程數量不變；只建立標題含 `[驗收測試]` 的排程做暫停、恢復、刪除，驗完刪除，不改使用者既有排程。驗證：附 API 回應（不含敏感內容）與停機時間。[after: 4.2]
