## 1. Idle prompt 逾時

- [x] 1.1 依 Decision「Prompt 逾時改為 idle，活動訊號含全部 session 通知與 permission 請求」與 Requirement「A single prompt execution has a bounded timeout」：`AcpSession::prompt` 改為 idle 等待（預設 600 秒；測試可注入更短值）；每次 ACP `SessionNotification` 與 permission 請求更新上次活動時刻；無活動達上限才回 `AgentError::Timeout` 並 abort；持續活動時牆鐘超過 idle 上限仍不得 Timeout。驗證：擴充 `src/agents/acp.rs` 測試——無活動短 idle → Timeout 且背景 task 結束；週期性活動超過 idle 牆鐘仍成功；完成在 idle 內送達仍成功（既有 `prompt_succeeds_when_reply_arrives_before_timeout` 語意保留）。
- [x] 1.2 依 Decision「`AgentError::Timeout` Display 改為「無活動」」與 Scenario「Timeout error text describes idle inactivity」：`AgentError::Timeout` Display 改為「無活動」；同步排程／followup 等自行組字的逾時訊息（若仍寫「無回應」）；更新斷言舊文案的測試（含 `login_hint` 用的示範字串）。驗證：`cargo test` 過濾 `timeout_display`／相關 followup／scheduler 字串測試通過，使用者可見逾時字串含「無活動」、不含「無回應」。

## 2. 互動大腦逾時後重開

- [x] 2.1 依 Decision「互動 Brain 逾時後略過摘要並重開 slot」與 Requirement「Interactive brain reopens the session after a prompt timeout」：`Brain::run_prompt` 在本輪為 prompt-execution Timeout、完成錯誤回覆並釋放 lock 後，關閉該 key 舊 session 並開新 session（沿用 ensure／綁定／briefing；不跑關閉前摘要）。驗證：`src/brain.rs` 測試——stub session 回 Timeout → 佔位錯誤含逾時文案；之後 registry 上該 key 為新 session（或舊已移除且再 handle 可開新）；不呼叫 continuation-summary prompt。

## 3. 回歸

- [x] 3.1 確認初始化 60 秒牆鐘、Windows process-tree 清理、`/reset`／主對話摘要、排程 Timeout 回報路徑不受破壞。驗證：`cargo test` 涵蓋 `agents::acp`、`agents::base`、brain reload／reset 相關、既有 `acp_init_timeout`／`acp_shim_job`（若環境允許）相關測試通過。
