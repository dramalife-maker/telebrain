# telebrain 契約測試

Go 寫的黑箱測試：只透過 HTTP、MCP、假 Telegram Bot API 與假 agent 驅動編譯好的 telebrain 執行檔，測試本身不依賴實作細節。

## 執行

`contract-tests` 是獨立的 Go module，不在根目錄的 `go.work` 內。兩個步驟的 workspace 設定相反：

- **建置受測執行檔**：使用 `go.work`（主模組要靠它找到 `pkg/` 模組），不可設 `GOWORK=off`。從**根目錄 `.`** 建置（不是 `./cmd/server`）。
- **跑測試**：必須關閉工作區模式（`GOWORK=off`）。

一行完成（`make contract-test` 先建置，再以 `GOWORK=off` 並指定 `TELEBRAIN_BIN` 執行）：

```powershell
make contract-test
```

或分步執行：

```powershell
make build                      # 在根目錄產生 telebrain.exe（Linux／macOS 為 telebrain）
cd contract-tests
$env:GOWORK = "off"
$env:TELEBRAIN_BIN = "<repo 根目錄>\telebrain.exe"
go test -count=1 ./...
Remove-Item Env:GOWORK, Env:TELEBRAIN_BIN   # 同一個視窗之後還要 make build 時，GOWORK=off 會讓建置失敗
```

要驗證某個 commit 的乾淨建置，可 `git archive` 匯出後在匯出目錄以 `go build -o telebrain.exe .` 建置（匯出內含 `go.work`），再把 `TELEBRAIN_BIN` 指向它。

未設定 `TELEBRAIN_BIN` 時，需要執行檔的測試以訊息 `TELEBRAIN_BIN is not set` 失敗。

harness 以執行檔同一套純 Go SQLite（`harness.RunSQL`／`ExecSQL`）讀寫受測資料庫，不需要 `sqlite3` 指令列工具。CI 的 `contract` job 在 Linux 上建置執行檔後跑 `make contract-run`。

受測執行檔必須讀取 `TELEBRAIN_TELEGRAM_API_URL` 並把 Telegram Bot API 的根網址換成它。執行檔內找不到這個名稱時，測試拒絕啟動它，避免連到真正的 Telegram。
### 測試用 tick 觸發（`TELEBRAIN_TEST_TICK_TRIGGERS`）

契約測試 harness 會設定 `TELEBRAIN_TEST_TICK_TRIGGERS=1`。此時執行檔註冊兩條同源 POST 路由，同步跑完一輪背景 tick 後才回應（與計時器同一函式）。未設定或非 `1` 時兩條路徑皆 404；啟用時啟動日誌記一次警告。不出現在設定頁／API／資料庫。

| 方法／路徑 | 用途 |
|---|---|
| `POST /test/tick/heartbeat` | 執行一次心跳 tick |
| `POST /test/tick/advice` | 執行一次主動建議 tick |

心跳回應 JSON 例：

```json
{ "status": "ran", "outcome": "silent" }
{ "status": "skipped", "reason": "disabled" }
{ "status": "skipped", "reason": "outside_active_hours" }
{ "status": "skipped", "reason": "empty_checklist" }
```

`outcome` 另有 `delivered`／`failed`／`busy`。建議回應例：`{"status":"ran","batches":1}` 或 `{"status":"skipped","reason":"advice_disabled"}`。

### 收件匣測試 feed（`TELEBRAIN_INBOX_TEST_FEED_URL`）

收件匣契約測試（第八批起）不連 MTProto：設定 `TELEBRAIN_INBOX_TEST_FEED_URL` 為假 feed 的基底（僅 `http`／`https`；須綁 loopback）後，收訊改長輪詢該基底。未設定時行為不變。此變數不出現在設定頁、API 回應或資料庫。

協定（路徑相對 feed 基底；欄位對齊 `domain/userclient` 的 `Observed`／`Operator`）：

| 方法／路徑 | 用途 |
|---|---|
| `GET /v1/operator` | 回傳操作者身分 |
| `GET /v1/updates?offset=<int>&timeout=<secs>` | 長輪詢觀測訊息；`offset` 由客戶端記住上次的 `next_offset` |

`GET /v1/operator` 回應 JSON：

```json
{ "user_id": 42, "username": "alice" }
```

`username` 可省略或為 `null`。客戶端會用它補上群組訊息文字裡的 `@username` → `mentions_operator`。

`GET /v1/updates` 回應 JSON：

```json
{
  "messages": [
    {
      "message_id": 1,
      "chat_id": -100777,
      "is_group": true,
      "outgoing": false,
      "from": "同事",
      "date": "2026-11-22T03:00:00+08:00",
      "chat_title": "工作群",
      "thread_id": null,
      "thread_title": null,
      "text": "明天開會",
      "media_kind": null,
      "media_file_name": null,
      "reply_to": null,
      "mentions_operator": true,
      "replies_to_operator": false
    }
  ],
  "next_offset": 1
}
```

`messages` 可為空陣列（長輪詢逾時仍回 200）。feed 模式下沒有 live user client：最近對話清單與過大文件 MTProto 路徑回報不可用。

## 隔離

- 每個測試啟動自己的執行檔，使用 `t.TempDir()` 內的空資料庫與工作目錄，結束時終止行程並刪除目錄。
- MCP port 每次向 OS 取空閒 port；設定模式 URL 從執行檔輸出讀取。
- 行程環境移除 `TELEBRAIN_*`、代理與使用者目錄變數，`APPDATA`、`HOME` 指向暫存目錄。
- 只連 loopback：假 Bot API 與 MCP 都綁 `127.0.0.1`。
- 提醒時段（`heartbeat.active_hours`）預設留空，也就是全天送提醒；要測時段外的行為就在測試裡自己設時段。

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
| 第五批 | `schedule_data_test.go`、`schedule_exec_test.go` | 排程建立驗證、下次執行／預覽、摘要與刪除篩選、`schedule_execute` 靜態／agent 執行、暫停恢復與 once 生命週期 |
| 第六批 | `permission_gate_test.go`、`resume_rederive_test.go`、`project_catalog_test.go` | 專案 writable 閘門（read／edit／execute、MCP 白名單）、resume 重推 cwd／agent／model、`/api/projects` CRUD、`/project list/add/writable/remove` |
| 第七批 | `document_test.go`、`todo_connectors_test.go`、`todo_sync_test.go`、`batch7_helpers_test.go` | Telegram 文件上傳與通知、`.brain/temp` 紀錄與保留設定、todo connector CRUD／參數／`{{param.x}}`、todo sync 推送與缺參數暫停；harness：`FakeBot` getFile／檔案下載、`FakeMCP`（僅綁 127.0.0.1） |
| 第八批 | `inbox_capture_test.go`、`inbox_digest_test.go`、`inbox_api_test.go`、`batch8_helpers_test.go` | 收件匣擷取（假 feed、白名單／mention、JSONL、標籤、媒體 metadata、FYR 前綴）、digest（MCP 立即觸發、確認回呼、排程讀寫、分類器嚴格解析）、`/api/inbox` 列表與 accept／dismiss／restore；harness：`FakeInboxFeed`、`EnableInbox*`、`Classifier*Rule` |
| 第九批 | `inbox_advice_test.go`、`inbox_advice_thread_test.go`、`inbox_todo_destination_test.go`、`batch9_helpers_test.go` | 主動建議（opt-in、suggest／skip／malformed、來源標籤、語言／untrusted prompt、操作者結案、inbound-only 不得結案、對方追問 progress ping、topic group 吸收 follow-up、Telegram 加入待辦與按鈕授權）、建議討論（thread API、propose／adopt、面板訊息、brain dismiss、討論輪次專案唯讀閘門）、待辦（目的地設定已移除、一律寫 mytodo 並帶 id 標記）；harness：`EnableInboxAdvice`、`Advice*Rule`／`Reeval*Rule`／`GroupReeval*Rule`、`ObservedOutgoing`、`SendTextReply`、`PermissionAskPathRule` |
| 第十批 | `heartbeat_test.go`、`heartbeat_tools_test.go`、`followup_test.go`、`datetime_test.go`、`project_tools_test.go`、`send_file_test.go`、`batch10_helpers_test.go` | 心跳（啟用／停用、活躍時段、HEARTBEAT.md 閘門、HEARTBEAT_OK 靜默、實質回覆、忙碌略過、共用主 session、失敗只記日誌）、心跳清單工具（list／add／remove、預設 briefing）、followup（add／list／cancel、重啟保留、到期短命 agent、complete 通知大腦、未完成改期、busy 後 drain）、datetime_now／convert／add、project_list／propose、send_file 專案內送達／專案外拒絕；harness：`EnableHeartbeat`、`ActiveHoursAround`／`Excluding`／`Contains`、`WriteHeartbeatMD`、`ForceFollowupDue`、`ListSentDocuments`／`WaitSentDocument`、`Heartbeat*Rule`／`Followup*Rule` |
| 第十一批 | `console_api_batch11_test.go`、`schedule_draft_suggest_test.go`、`batch11_helpers_test.go`、`mytodo_prefix_test.go`、`remove_kiro_upgrade_test.go`、`model_cli_refresh_test.go` | 月曆／followups API、changelog、模型清單與 toggle（含用假 codex 的 `debug models` 從 CLI 刷新）、`/api/brain`、check-port、一句話排程草稿、connector suggest、mytodo 前綴、移除 Kiro 的升級；harness：`AgentProfile`、`SeedCLIModels`、`ExecSQL`、`ScheduleDraft*Rule`、`ConnectorSuggest*Rule` |

設定 API 不寫 `inbox.user_client_configured`（狀態旗標 `state.inbox_user_client_configured` 由帳號登入寫入）：`harness.EnableInbox*` 仍把它放進設定，harness 在存檔後用 `Instance.SetUserClientConfigured` 直接寫資料庫；`remove_kiro_upgrade_test.go` 與 `app_settings_kv_test.go` 先把 `app_settings` 還原成舊的寬表再重啟，驗證遷移。

第二到十一批用到的選項與輔助：`harness.Options` 的 `OtherUserIDs`、`ExtraChatIDs`、`AgentNames`、`AgentProfile`、`Projects`、`MutateConfig`、`InboxFeed`（`TELEBRAIN_INBOX_TEST_FEED_URL`）、`SetupOnly`；`FakeBot.SendTextInThread`／`SendDocument`／`SendForwardedText`／`SendTextReply`／`RegisterFile`／`WaitExactDelivered`／`CountExactDelivered`；`FakeAgent` session／permission／config 紀錄與腳本；`Instance.Restart`、記憶／專案／排程／audit 輔助；`harness.NewFakeMCP`；`harness.NewFakeInboxFeed`／`EnableInbox`／`EnableInboxAdvice`／`ReadChatJSONL`／`WaitChatJSONL`／`ClassifierYesRule`／`Advice*Rule`；`SeedCLIModels`（不連外網寫入 cli 模型快取）。

尚未涵蓋：TTL 到期摘要（`session_reset_after_hours` 最小 1 小時，黑箱測不了）；`schedule-management` 的 `schedule_execute`／agent 觸發逾時（預設 idle timeout 遠超過 90 秒，無法在單一測試時限內驗證）；「Panel edits the schedule rule and kind」（proposal Non-Goals）。依時間觸發的 once 觸發／暫停不觸發／過期恢復，以 `poll_interval_seconds=1` 對齊下一個整分，單一測試等待上限 90 秒。停用 persisted agent 後 resume：既有行為回 `agent "…" 已停用`（spec 要求靜默退回預設 agent）。`doc-download-cleanup` 的 Retention-Based Cleanup／Idempotent Missing-File：檔案清理輪詢固定 86400 秒且無手動觸發 API，單一測試無法在 90 秒內等到掃過，略過。超大附件 MTProto／面板編輯 connector（proposal Non-Goals）不測。第十一批略過：排程草稿 120 秒逾時；connector suggest 參數／template 邊界（以成功／未知工具／無效 template 主路徑覆蓋）。第八批略過：inbox 原始列／摘要依保留天數清除（需把系統時鐘或檔案日期推到保留窗外，無法在 90 秒內決定性驗證）；digest 排程到點自動觸發（改以 MCP `inbox_schedule_*` 讀寫＋`inbox_digest_run` 立即觸發）；MTProto 補聊天／topic 名稱、最近對話清單、過大文件（feed 模式無 live user client）；建議 `sent_at` 回填遷移。第九批略過：Advice 固定 10 分鐘 tick／重試間隔與 24h 到期／30 天 prune（以 Restart 強制下一輪 tick；耗盡三次重試需 ≥30 分鐘，略過）；Busy session 不耗 delivery 次數；「Bounded topic lookup」MTProto（proposal Non-Goals）；分析／送達「持久化 sent 狀態反覆失敗」內部 DB 故障注入；工具限制到達 adapter 的 `_meta.claudeCode.options` 細節（假 agent 不還原該 meta）；mcp_agent sink 60 秒逾時（單一測試時限邊界）；digest 候選 accept 的 in-flight 雙按（改以 advice accept／todo_ref 驗證 sink）。建議 tick 驅動方式：多數情況擷取後 `Restart`；`Test_Inbox_Advice_SkipAndMalformedNotDelivered`／`DisabledStaysQuiet` 與第十批心跳改走 `TELEBRAIN_TEST_TICK_TRIGGERS` 觸發路由（不需等間隔）。第十批略過：心跳「錯過的 tick 不補發」（需暫停行程多個週期）；失敗後「下一輪 tick 正常」（背景間隔仍 ≥1 分鐘）；`HEARTBEAT_OK` 300／301／附檔邊界；heartbeat 工具「路徑未設定」；followup×24 abandoned；task topic silent notify；overnight 以 harness 固定「現在」單元測覆蓋。讓 followup 立即到期：`ForceFollowupDue`。

## 假 agent 腳本

腳本是規則清單；第一條 `match`（子字串，空字串＝全部）符合 prompt 的規則提供該回合的動作：`reply` 串流文字，`call` 呼叫 MCP 工具，`ask` 送 `session/request_permission`（kind／title）並記錄允許／拒絕，`delay_ms` 先等待再執行後續動作，`fail` 以該文字為訊息讓這個回合以 JSON-RPC 錯誤結束（用來模擬摘要失敗）。沒有任何動作的規則讓回合以 `end_turn` 結束且不回文字。`call.args` 內字串的 `{{chat_id}}` 換成 prompt 開頭 `[chat_id=N …]` 標籤中的 chat id。每個 session（含 `cwd`）與 prompt、工具結果、permission、config、cancel 寫入 JSONL 紀錄，供 `FakeAgent.ListPrompts()`、`ListToolResults()`、`ListSessions()`、`ListPermissions()`、`ListConfigs()`、`ListCancels()` 讀取。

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
