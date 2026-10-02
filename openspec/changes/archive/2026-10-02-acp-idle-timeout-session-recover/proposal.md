## Problem

互動大腦在單次 prompt 超過固定 10 分鐘牆鐘上限時會回報「執行逾時（…超過 600 秒無回應）」，即使 agent 仍在串流／改程式。逾時後 ACP 背景連線已被 abort，但該 `(chat_id, thread_id)` 的 session 仍留在 registry，後續訊息必須重啟整個 telebrain 才能恢復。改程式類任務常超過 10 分鐘牆鐘，因此頻繁誤殺。

## Root Cause

1. `AcpSession::prompt` 對完成 oneshot 使用固定 `tokio::time::timeout(600s)`，不依 ACP 活動重置；錯誤文案「無回應」與實際「整輪尚未 Finished」不符。該常數當初以排程爬資料（約 1–2 分鐘）為基準，不適合長 coding turn。
2. 逾時分支只 `abort` 背景 task 並回 `AgentError::Timeout`；`Brain::run_prompt` 顯示錯誤後不重開 session，留下已死的 `AcpSession`。

## Proposed Solution

- **Idle 逾時（B）**：單次 prompt 改為「距上次可觀測活動超過 idle 上限」才判 Timeout。活動包含收到的 ACP session 通知（含未轉成 `AgentEvent` 的 update）與 permission 請求。初始化握手仍維持固定 60 秒牆鐘。Idle 上限沿用現有 600 秒常數（語意改為 idle；**估計值**，之後可用實際誤殺／真卡死比例校準）。錯誤文案改為反映「無活動」而非「無回應」。
- **逾時後自動重開（A）**：`Brain` 在互動 `run_prompt` 路徑遇到 `AgentError::Timeout` 並完成錯誤回覆後，對該 `(chat_id, thread_id)` 關閉舊 slot 並開新 session（略過關閉前摘要；死連線無法摘要）。使用者不必重啟 process，也不必先打 `/reset`。排程／followup 等「每次新開 session」路徑不另做 registry 復原。

## Non-Goals

（範圍排除與拒絕方案寫在 design.md。）

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `acp-process-supervision`：單次 prompt 由固定牆鐘逾時改為 idle 逾時；逾時錯誤語意與活動重置規則。
- `brain-session-reload`：互動 prompt 逾時後系統自動重開該 chat/thread 的大腦 session（無需 `/reset` 或重啟 process）。

## Success Criteria

- 持續有 ACP 活動的長 coding turn（牆鐘 > 600 秒）不被砍，直到 idle 真正超過上限。
- Idle 超過上限時仍回 `AgentError::Timeout` 並終止底層 process tree（既有 Windows 清理行為不變）。
- 互動大腦逾時錯誤顯示後，同一 chat/thread 下一則一般訊息可在新 session 上正常處理，無需重啟 telebrain。
- `/reset` 手動重載行為維持可用。

## Impact

- Affected specs: `acp-process-supervision`, `brain-session-reload`
- Affected code:
  - Modified: `src/agents/acp.rs`, `src/agents/base.rs`（逾時 Display 文案若需調整）, `src/brain.rs`
  - New: （以既有單元／整合測試擴充為主；若需獨立整合檔再補）
  - Removed: （無）
