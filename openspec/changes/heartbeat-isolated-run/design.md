## Context

- 現行：`Brain.RunHeartbeat`（services/brain/heartbeat.go:17-69）在主對話 slot 上 `session.Prompt`，主對話忙碌回 `Busy`；回覆經 `takeReply`，`IsSilentReply` 判斷不送，否則 `deliverHeartbeat` 送到主對話。
- 短命執行路徑：排程任務（services/scheduler/agent.go:23-84）每次開新 session、帶 MCP（短命工具組、run token），跑完關閉；run kind 由 domain.WithRunKind 記錄。
- 提示：domain/heartbeat/checklist.go `BuildPrompt`、prompt.go `BuildPresetPrompt`（預設檢查事實＋清單）。
- 用量日誌：ai-run-log 已記 kind=heartbeat。

## Decisions

### 執行方式

- 每次心跳 tick 開一個新的短命 session：agent／模型／effort 與協調者（brain.agent）相同、cwd 為協調者的工作目錄（與排程任務相同的 home 規則）、帶 MCP，工具組為排程任務的短命工具組（ShortLivedTools）再加 `heartbeat_list`、`heartbeat_add`、`heartbeat_remove`（擁有者 2026-12-11 選 A）；不開寫記憶、改待辦；提示沿用 `BuildPresetPrompt`／`BuildPrompt`，前面加一句「這是心跳檢查，不是對話；沒有要提醒的事就只回 HEARTBEAT_OK」。
- 逾時沿用心跳現行逾時；逾時或失敗只記 log（「Heartbeat failures are logged only」不變）。
- run kind 維持 `heartbeat`。
- 不再呼叫主對話 slot，也不再因主對話忙碌跳過。

### 送出

- 回覆判斷與送出沿用現行（`IsSilentReply`、Rich Message、檔案、`deliverHeartbeat` 的送出與失敗處理），目的地仍為 home destination。
- 短命 session 內 agent 若自己呼叫 send_message，同排程任務的排隊回覆規則處理，不重複送。

### 背景提醒紀錄

- 心跳成功送出後，把送出的文字（截到 1,000 字）加入主對話的「背景提醒紀錄」佇列（記憶體內，最多 5 則，超過丟最舊）。
- 主對話下一次處理使用者訊息時，在使用者訊息前附上 `[背景提醒紀錄｜以下是你稍早以心跳送給使用者的提醒，僅供上下文]` 與各則內容，然後清空佇列；不額外跑回合。
- 重啟後佇列清空（可接受）。

### 不重疊

- 上一次心跳執行尚未結束時，新的 tick 直接跳過並記 log（outcome Busy）。

## Implementation Contract

- **行為**：見 spec。
- **驗收**：
  - services/brain／heartbeat 單元測試：心跳不使用主對話 session（主對話 session 未收到 prompt）；開新 session 並關閉；HEARTBEAT_OK 不送、其他送到 home；主對話忙碌時心跳照跑；上一次未完成時跳過；送出後下一則使用者訊息附上紀錄且只附一次；佇列上限 5、截斷 1,000 字。
  - 契約測試（`GOWORK=off`）中心跳相關案例照新行為更新。
  - 上線後以 ai-run-log 比較 kind=heartbeat 的 cache_read 與改前（12-10～12-11 平均每次約 24 萬）。