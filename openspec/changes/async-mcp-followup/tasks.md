<!--
Each task description MUST state behavior/contract + verification target.
-->

## 1. 資料模型與 CRUD

- [x] 1.1 依 Decision「獨立 followups 表與 runner，不寫入 schedules」與 Requirement「Followups are stored separately from schedules」：在 schema 新增 followups 表（含 title、prompt、chat_id、message_thread_id、agent_type、agent_model、project、next_run、interval_seconds、attempt_count、status、result_summary、brain_notified 等），並提供 store CRUD／due 查詢。驗證：遷移後空庫可建列；單元測試斷言 followup 列不會被 list_schedules／schedule_list 路徑讀到。
- [x] 1.2 依 Decision「固定預設間隔 300 秒；未完成則自動再排；最多 24 次」：實作 `advance_incomplete`（attempt++、next_run=now+interval）與 `abandon_at_limit`（attempt 達 24 → abandoned）。驗證：單元測試覆蓋 attempt 0→1 的 next_run 約 +300s，以及第 24 次轉 abandoned。

## 2. MCP 工具

- [x] 2.1 依 Decision「MCP followup_add followup_list followup_cancel followup_complete」與 Requirement「Brain can create cancel and list followups via MCP」：註冊三個管理工具（add／list／cancel），預設 interval 300、下限 60、未知 agent_type 拒絕；納入 TOOL_NAMES／brain 權限白名單。驗證：工具測試涵蓋成功建列、未知 agent 錯誤、cancel 後不再 due、list 不含 schedules。
- [x] 2.2 依 Requirement「Completing a followup notifies the resident brain with the final result only」：實作 `followup_complete`（僅 active → done + 存 result_summary + 觸發最終回報／brain notify 佇列）。驗證：工具測試對 active 成功、對未知／非 active 回錯誤且不改其他列；完成不寫入 `memories`。

## 3. Runner 與 hybrid 執行

- [x] 3.1 依 Decision「Followup agent 執行語意對齊排程 agent、但資料來源不同」與 Requirement「Due followups run a fresh short-lived agent」：實作 due followup 開全新 catalog agent、bypass、prompt 自足（含 followup id）。驗證：mock session 測試斷言開 session 參數含正確 agent_type／prompt，且不呼叫 brain session lock 僅因 next_run 未到。
- [x] 3.2 依 Decision「獨立 followups 表與 runner，不寫入 schedules」與修改後 Requirement「User MCP strategy is always hybrid」：followup 開 session 的 mcp_servers 只附加 telebrain 內建 MCP（與排程 hybrid 相同策略）。驗證：測試斷言 mcp_servers 長度與 name 對齊 telebrain 引用，且不含從 user MCP 檔複製的伺服器。
- [x] 3.3 依 Requirement「Incomplete attempts reschedule until limit then abandon」：runner 在未 complete 時 advance；達 24 次 abandoned 並 Telegram 失敗通知。驗證：整合／單元測試模擬兩次未 complete 的 next_run 推進，以及滿限 abandoned + 失敗通知被送出。

## 4. Brain silent notify 與 briefing

- [x] 4.1 依 Decision「完成時 R1：對原 chat_id thread_id silent prompt（含 task topic）」：實作 notify_followup_result（idle 立即送；busy／未 live 持久化 pending；drain 後 brain_notified=1），適用 main-chat 與 task topic。驗證：測試涵蓋 idle 立即注入、busy 後補送、task topic 有收到、不經 memories。
- [x] 4.2 依 Decision「Briefing 引導交辦後建 followup 並結束回合」與修改後 Requirement「Brain briefing template is stored and assembled from settings」：更新內建預設 briefing，區分 `schedule_add` 與 `followup_add`，並指示交辦後建 followup 後結束回合、禁止同回合長 loop 輪詢。驗證：既有／新增 briefing 字串測試斷言含 `schedule_add`、`followup_add` 與結束回合指引；`defaults.brain_briefing` 同源。

## 5. 掛載與煙測

- [x] 5.1 在 app wiring 掛上 followup runner（可與 scheduler 共用 poll 迴圈，但只 tick `followups`）。驗證：`cargo test` 相關模組通過；手動或範例路徑確認 process 啟動後 due 列會被撿起。
- [ ] 5.2 手動煙測：交辦非阻塞 MCP → `followup_add` → 結束回合可繼續聊 → 約 5 分後 Telegram 進度 → `followup_complete` 後原 session 知悉最終結果。驗證：依 Implementation Contract 的手動斷言紀錄於任務完成說明。
