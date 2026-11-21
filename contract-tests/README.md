# telebrain 契約測試

Go 寫的黑箱測試：只透過 HTTP、MCP、假 Telegram Bot API 與假 agent 驅動編譯好的 telebrain 執行檔，不依賴實作語言。Rust 版與之後的 Go 版跑同一套。

## 執行

1. 建置受測執行檔（Windows 上 `acp_shim.exe` 必須與 `telebrain.exe` 在同一個 `target/<profile>/` 目錄）：

   ```powershell
   $env:CARGO_TARGET_DIR = "E:\cargo-targets\tb-contract"
   cargo build --bins
   ```

2. 指定執行檔並執行：

   ```powershell
   cd contract-tests
   $env:TELEBRAIN_BIN = "E:\cargo-targets\tb-contract\debug\telebrain.exe"
   go test ./...
   ```

未設定 `TELEBRAIN_BIN` 時，需要執行檔的測試以訊息 `TELEBRAIN_BIN is not set` 失敗。

### 驗證 Go 版（`go-rewrite` 分支）

`contract-tests` 是獨立的 Go module，不在根目錄的 `go.work` 內；在有 `go.work` 的分支執行時必須關閉工作區模式（`make contract-test` 已代為設定）：

```powershell
make build
cd contract-tests
$env:GOWORK = "off"
$env:TELEBRAIN_BIN = "<repo>\telebrain.exe"
go test ./...
```

受測執行檔必須讀取 `TELEBRAIN_TELEGRAM_API_URL` 並把 Telegram Bot API 的根網址換成它（由 change `telegram-api-url-override` 提供）。執行檔內找不到這個名稱時，測試拒絕啟動它，避免連到真正的 Telegram。

## 隔離

- 每個測試啟動自己的執行檔，使用 `t.TempDir()` 內的空資料庫與工作目錄，結束時終止行程並刪除目錄。
- MCP port 每次向 OS 取空閒 port；設定模式 URL 從執行檔輸出讀取。
- 行程環境移除 `TELEBRAIN_*`、代理與使用者目錄變數，`APPDATA`、`HOME` 指向暫存目錄。
- 只連 loopback：假 Bot API 與 MCP 都綁 `127.0.0.1`。

## 結構

| 路徑 | 內容 |
|---|---|
| `harness/` | 啟動器（`Start`）、控制台 API 與 SSE 客戶端、假 Bot API（`FakeBot`）、假 agent 控制（`FakeAgent`）、讀取記憶與 session 紀錄的輔助（`state.go`） |
| `cmd/fakeagent/` | ACP（stdio JSON-RPC）假 agent；依腳本回覆文字或呼叫 `session/new` 傳入的 MCP server |
| `internal/mcpclient/` | MCP Streamable HTTP 客戶端 |
| `internal/agentscript/` | 假 agent 腳本與紀錄格式 |
| `*_test.go`（根目錄） | 情境；每個測試以註解與 `verifies` 標出對應的 `openspec/specs` capability 與 Requirement |

### 情境批次

| 批次 | 檔案 | 涵蓋 |
|---|---|---|
| 第一批 | `startup_test.go`、`hostguard_test.go`、`todos_api_test.go`、`mcp_todos_test.go`、`events_test.go`、`telegram_test.go` | 啟動、Host 防護、待辦 API、MCP 待辦工具、事件、Telegram 往返與允許名單 |
| 第二批 | `commands_test.go`、`memory_test.go`、`summary_test.go` | 斜線指令僅限管理員、`/help`、`/reset`、長期記憶（`/remember`、MCP 記憶工具、大小限制、範圍、新 session 注入）、重置摘要 |
| 第三批 | `session_persistence_test.go`、`agent_switch_test.go`、`memory_notify_test.go` | 重啟後被動 resume、resume 失敗改開新 session、`/agent` 切換與摘要、新增／更新記憶通知主聊天 |
| 第四批 | `close_topic_test.go`、`project_system_test.go`、`task_routing_test.go` | `/close`、`/project` 切換與專案 system prompt、`/system`、`/task` 專案抽取與 `--agent` |

第二到四批用到的選項與輔助：`harness.Options` 的 `OtherUserIDs`（聊天室允許的非管理員）、`ExtraChatIDs`（多個允許聊天）、`AgentNames`（多個 enabled agent，第一個是 `brain.agent`）、`Projects`（啟用專案，空 `Path` 時在實例目錄下建暫存路徑）、`MutateConfig`（例如設定 home thread）、`SetupOnly`；`FakeBot.SendTextInThread`（話題內訊息）、`ListRequestsNamed`／`WaitRequestNamed`（forum topic 建立／關閉）；`FakeAgent.ListSessions`（含 `Cwd`）／`ListPromptedSessions`／`ListResumes`／`ListCancels`／`ClearLog`；腳本欄位 `resume_fail`（拒絕 `session/resume`）、`delay_ms`（延遲動作以模擬忙碌回合）；`Instance.Restart`、`ListMemories`／`AddMemory`／`ListSavedSessions`（含 `ProjectName`）／`AddProject`／`ListProjects`。

尚未涵蓋：TTL 到期摘要（`session_reset_after_hours` 最小 1 小時，黑箱測不了）；`task-project-routing` 的專案 writable 閘門與 resume 時重推 cwd／agent。

## 假 agent 腳本

腳本是規則清單；第一條 `match`（子字串，空字串＝全部）符合 prompt 的規則提供該回合的動作：`reply` 串流文字，`call` 呼叫 MCP 工具，`delay_ms` 先等待再執行後續動作，`fail` 以該文字為訊息讓這個回合以 JSON-RPC 錯誤結束（用來模擬摘要失敗）。沒有任何動作的規則讓回合以 `end_turn` 結束且不回文字。`call.args` 內字串的 `{{chat_id}}` 換成 prompt 開頭 `[chat_id=N …]` 標籤中的 chat id。每個 session（含 `cwd`）與 prompt、工具結果、cancel 寫入 JSONL 紀錄，供 `FakeAgent.ListPrompts()`、`ListToolResults()`、`ListSessions()`、`ListCancels()` 讀取。

```go
inst.Agent.SetScript(t, harness.Script{Rules: []harness.Rule{{
    Match: "ping",
    Actions: []harness.Action{
        {Call: &harness.Call{Tool: "send_message", Args: map[string]any{"chat_id": "{{chat_id}}", "text": "pong"}}},
    },
}}})
```

## 單元測試

`go test ./harness/ ./internal/...` 不需要 `TELEBRAIN_BIN`：涵蓋假 agent、假 Bot API 與 SSE 解析。
