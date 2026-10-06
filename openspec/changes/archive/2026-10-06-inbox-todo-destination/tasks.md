## 1. 內容模板與 ref 型別

- [x] 1.1 Todo content carries a record id marker：`mytodo_content` 在 `msg:` 行後輸出 `id: <chat_id>:<thread_key>:<message_id>`（null thread 為 `_`）。驗證：`src/inbox/confirm.rs` 單元測試涵蓋 `id: -100123:42:9001` 與 `id: 111:_:5` 兩例，並更新既有 `add_writes_structured_mytodo_and_marks_captured` 的預期內容。
- [x] 1.2 TodoSink 抽象與 ref 契約：新增 `TodoSink`（成功回傳不透明 `ref: String`、失敗回傳原因字串）與 `MytodoSink`（呼叫 `UserDataStore::add_todo`，`ref` 為編號字串）。驗證：新模組單元測試，`MytodoSink` 寫入後回傳該列編號字串。 [after: 1.1]

## 2. confirm_add 順序與回饋

- [x] 2.1 先寫目的地、成功後才標記 captured：`confirm_add` 改為檢查紀錄存在且未處理，呼叫 sink，僅在回傳 `ref` 後標記 `captured`；回傳 `ref` 而非 `i64`。Sinks return an opaque ref and failures leave the record unprocessed。驗證：單元測試——sink 失敗時 JSONL 的 `status` 仍為 `None`、sink 成功時為 `captured`、重複呼叫第二次回報 `AlreadyProcessed` 且 sink 只被呼叫一次。 [after: 1.2]
- [x] 2.2 in-flight 防重複：同一 `(chat_id, thread_id, message_id)` 的 sink 執行期間再次呼叫回報「處理中」且不啟動第二次 sink。驗證：單元測試以阻塞中的 fake sink 模擬第二次呼叫，斷言 sink 呼叫次數為 1 且結果為處理中。 [after: 2.1]
- [x] 2.3 Inbox confirmation callbacks are independent of ask timeouts 與 Digest asks confirmation via bot home before mytodo 的回饋：`InboxActionResult::Added` 改帶 `ref`、新增處理中結果；toast 與狀態按鈕文字依 spec 對照表（`已加入待辦 <ref>`、`✅ 已加入待辦 <ref>`、`處理中`），失敗為 alert 並附「可能已建立，請先檢查」；處理中與失敗保留鍵盤。驗證：`src/chat/telegram.rs` 既有 `inbox_action_answer`／`inbox_action_status_text` 測試更新並新增 ref 為 URL、處理中兩例。 [after: 2.2]

## 3. 目的地設定

- [x] 3.1 Todo destination is a single global setting defaulting to mytodo：新增 `todo_destination`、`mcp_name`、`mcp_url`、`mcp_token`、`instruction` 設定欄位，預設 `mytodo`，缺欄位的既有資料庫以預設值讀取，並拒絕 `mcp_agent` 缺 url 或缺 token 的儲存。驗證：設定測試——全新設定為 `mytodo`、`mcp_agent` 缺 url 被拒且舊值不變、缺 token 且無舊 token 被拒。
- [x] 3.2 Destination Bearer token is masked in settings 與 目的地設定存放與遮罩：設定 API 對 `mcp_token` 回傳 `SECRET_MASK`，儲存時收到 `SECRET_MASK` 保留舊 token。驗證：設定測試——讀取回傳遮罩、以遮罩儲存後 token 不變。 [after: 3.1]
- [x] 3.3 Settings 頁新增目的地區塊（類型下拉、MCP 名稱、URL、token、自訂指示），類型為 `mytodo` 時隱藏其餘欄位。驗證：沿用既有 settings 頁內容測試風格，斷言頁面含各欄位 id 並以遮罩預填 token。 [after: 3.2]

## 4. mcp_agent sink

- [x] 4.1 mcp_agent sink runs an isolated one-shot session mounting only the destination MCP 與 每次獨立一次性 session，只掛目的地 MCP：新增 `McpAgentSink`，每次以 `resolve_enabled_agent` 取 backend、開 `SessionMode::Bypass` 的新 session、`mcp_servers` 只含目的地 server、完成或失敗後必定 `close`；權限一律放行。驗證：以 fake backend 測試——掛載清單恰為目的地 server、結束後 `close` 被呼叫一次。 [after: 1.2, 3.1]
- [x] 4.2 prompt 組裝：prompt 含 `id:` 標記行、使用者自訂指示、「先以標記搜尋，有則回傳既有 ref，無才建立」與「最後輸出單獨一行 `REF: <值>`」。驗證：單元測試斷言 prompt 含標記行與指示文字、含 `REF:` 要求。 [after: 4.1]
- [x] 4.3 mcp_agent sink failure conditions 與 ref 的取得與逾時：取 transcript 最後一個非空 `REF:` 行為 ref；缺 `REF:`、值為空、整體超過 60 秒（含 session 啟動）、agent 回報錯誤皆為失敗，逾時時關閉 session，失敗訊息附「可能已建立，請先檢查」。驗證：fake backend 四種情境（`REF: 12`、`done`、`REF:`、逾時）與「最後一個 REF 行為準」一例，逾時以 `tokio::time::pause` 模擬。 [after: 4.2]

## 5. 接線與整體驗證

- [x] 5.1 防重複靠內容中的 record id 標記 的接線：`src/main.rs` 的 inbox callback handler 依設定選擇 `MytodoSink` 或 `McpAgentSink`，並把 `ref` 帶進 `InboxActionResult::Added`。驗證：`cargo build` 通過；預設設定下以既有 `add_callback_writes_mytodo_without_touching_ask_session` 測試（更新為 ref）確認行為與升級前一致。 [after: 2.3, 4.3]
- [x] 5.2 全面驗證：`cargo test` 全數通過、`cargo clippy` 無新增警告，並在 README 或 openspec 補一段目的地設定與安全前提（Bypass session 依賴白名單 chat、HTTP + Bearer 限制）的使用說明。驗證：指令輸出貼入完成回報；文件段落存在。 [after: 5.1, 3.3]
