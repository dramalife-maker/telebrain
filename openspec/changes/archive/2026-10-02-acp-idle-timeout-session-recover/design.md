## Context

`acp-process-supervision` 已對 ACP 初始化與單次 `prompt` 設固定 timeout，逾時 `abort` 背景 task 並清 process tree。`AcpSession::prompt` 對完成 oneshot 使用牆鐘 600 秒；`Brain::run_prompt` 遇 `AgentError::Timeout` 只顯示錯誤、不重開 registry 中的 slot。長 coding turn 常被誤殺，且死後必須重啟 process 或手動 `/reset`。

## Goals / Non-Goals

**Goals:**

- 單次 prompt 改為 idle 逾時：有 ACP 活動則重置計時；真靜止超過上限才 Timeout 並終止 process。
- 互動大腦逾時後自動關閉並重開該 `(chat_id, thread_id)` session，下一則訊息可繼續，無需重啟 process。
- 逾時錯誤文案反映「無活動」語意。

**Non-Goals:**

- 不引入第二道絕對牆鐘上限（例如「總長最多 N 小時」）；若日後需要另開 change。
- 不把 idle 秒數做成使用者可調設定（本次沿用常數 600；語意改 idle）。
- 不修改初始化握手 60 秒牆鐘逾時。
- 不為排程／followup 另做「死後重開」——它們本來就每次新開或短命 session。
- 不修改 `agent-client-protocol` / `claude-agent-acp` 上游；卡在無 sessionUpdate 的工具內仍靠 idle 觸發 abort。
- 不改變 `/reset` 手動重載與主對話關閉前摘要契約（逾時自動重開路徑刻意略過摘要）。

## Decisions

### Prompt 逾時改為 idle，活動訊號含全部 session 通知與 permission 請求

**Supersedes**: acp-timeout-process-cleanup / 兩段式 timeout：60 秒握手 / 10 分鐘單次執行（僅「單次 prompt 執行」那段的牆鐘語意；握手 60 秒不變）

在 `AcpSession`／背景 ACP task 之間共享「上次活動時刻」。每次收到 ACP `SessionNotification`（不論是否轉成 `AgentEvent`）以及每次 permission 請求進入處理時，更新該時刻。`prompt` 等待完成時以 idle 上限（600 秒，**估計值**，與舊牆鐘常數同數字、語意改為 idle）為準：距上次活動超過上限且尚未 `Finished` → `AgentError::Timeout` 並 `abort`。完成 oneshot 在 idle 內送達則正常回傳。

**拒絕方案：** 只把牆鐘調到 30–60 分鐘——長任務仍可能誤殺，短卡死則拖更久。僅對 `AgentEvent` 重置——未翻譯的 update 會造成假 idle。

### 互動 Brain 逾時後略過摘要並重開 slot

`Brain::run_prompt` 在辨識到本輪為 `AgentError::Timeout`、完成佔位錯誤回覆並釋放 prompt lock 後，對該 key 執行 close（等同拿掉 registry slot 並 `session.close`／abort）再開新 session（沿用既有 `ensure_slot` 綁定／briefing 路徑）。不呼叫關閉前摘要：連線已死，摘要必失敗且只拖時間。使用者可見錯誤仍含 Timeout 文案；不要求錯誤內必寫「已重開」，但下一則一般訊息必須能在新 session 上處理。

**拒絕方案：** 只改文件叫使用者打 `/reset`——無法滿足「不必重啟就能恢復」。在 Timeout 當下原地替換 `slot.session` 而不走 close／ensure——易漏 briefing／綁定與 event sink 接線。

### `AgentError::Timeout` Display 改為「無活動」

將 Display／使用者可見字串中的「無回應」改為「無活動」，與 idle 語意一致。排程與 `schedule_execute` 既有「逾時／已清理」回報路徑繼續吃同一個 variant，無需另分支。

## Implementation Contract

**行為：**

- 單次 ACP prompt：idle ≥ 600 秒無活動 → Timeout + 終止該次 agent process tree；期間若有 session 通知或 permission 請求則重置 idle。
- 牆鐘超過 600 秒但活動持續 → 不得因舊牆鐘規則 Timeout。
- 初始化握手：仍 ≤ 60 秒牆鐘。
- 互動 `run_prompt` Timeout 後：該 key 舊 session 不留在 registry；後續一般訊息使用新開 session，無需重啟 telebrain、無需先 `/reset`。
- `/reset` 行為不變。

**介面／形狀：**

- Idle 上限常數與既有 prompt timeout 注入點對齊（測試可縮短）；正式預設 600 秒 idle。
- `AgentError::Timeout { phase, secs }` 保留；`secs` 為 idle 上限秒數；Display 含「無活動」。

**失敗模式：**

- Idle Timeout → 既有 Timeout 錯誤回覆路徑 + process 清理；Brain 另做 slot 重開，重開失敗記 error log，使用者仍看得到 Timeout 錯誤（下一則訊息可再走 ensure）。
- 工具長時間無任何 ACP 通知 → idle 仍會 Timeout（可接受；屬上游沉默）。

**驗收：**

- 單元：假背景 task 定期「活動」訊號 + 短 idle → 牆鐘超過 idle 仍成功；無活動 → 在 idle 內 Timeout 且 abort。
- 單元／整合：Brain stub session 回 Timeout → 錯誤回覆後 registry 為新 session（或舊 session 已不在），再 `prompt` 不走已死連線。
- 既有 init／Windows process-tree 測試維持通過。

**範圍：**

- 內：`src/agents/acp.rs` idle 等待、`src/agents/base.rs` Display、`src/brain.rs` 逾時重開、對應測試與 spec delta。
- 外：可調設定、絕對牆鐘上限、上游 ACP adapter、排程／followup 專用復原邏輯、`/reset`／摘要契約變更。

## Risks / Trade-offs

- [長工具無 sessionUpdate 仍會 idle Timeout] → 接受；與「殺真卡死」同一機制；必要時另追上游或加絕對上限 change。
- [使用者在 permission 對話停超過 idle] → 會 Timeout 並重開；600 秒通常夠用；之後若要「等待 permission 時暫停 idle」另議。
- [600 秒 idle 為估計] → 上線後用誤殺 vs 真卡死比例校準；本次不做成設定項。
- [自動重開略過摘要] → 脈絡可能斷；使用者已知逾時失敗，可用 `/reset` 或依賴既有 summary 欄位注入。
