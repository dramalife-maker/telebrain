## 1. 資料與設定

- [x] 1.1 落實 design「token 與 client 資料」：migration `1797300000_create_mcp_gateway_tables.go`（`DependsOn: 1797200000`，登記在 `version.go`，DDL 同步 `schema.sql`）建五張表；`domain/mcpclient` 定義 `Client`、`Repository`、`NewToken`／`HashOf`（`telebrain-ext-` 前綴、SHA-256、6 碼 hint），repository 實作含刪除 client 的單一交易。驗證：migration 測試在暫存資料庫建表並驗證各 CHECK（bearer 無 token、雜湊非 64 碼 hex、enabled=2、outcome 不在清單皆被拒）與 `remove` 情境「Remove clears the client's records」；token 單元測試（同 token 雜湊一致、兩次 `NewToken` 不同）。
- [x] 1.2 落實 design「設定 key」與需求「Gateway listener is separate and off by default」的設定部分：`mcp_gateway.enabled`、`mcp_gateway.port`（預設 8768）、`mcp_gateway.allowed_hosts` 進 `domain/settings` registry 與驗證，`mcp.token` 不得以 `telebrain-ext-` 開頭；設定頁實驗功能區顯示三項（圖示優先慣例）。驗證：情境「Invalid gateway settings are rejected」表格測試；設定頁內容由工人 content review，擁有者外觀驗收見 4.1。

## 2. 外部工具與入口

- [x] 2.1 [after: 1.1] 落實 design「外部工具組」與需求「Each client sees only its whitelisted tools」：`services/mcp/external.go` 的 `ExternalTools()`、依 client 建 server（工具取交集、記憶沿用 `coworkerMemories` 與 client 標籤）。驗證：情境「Stored names outside the cap are not offered」「Memory scope of a client」「No tags reads nothing」。
- [x] 2.2 [after: 2.1] 落實 design「外部工具失敗標 isError」與需求「External tool failures are marked as errors」：只在外部 server 把「錯誤：」開頭的結果標 `isError`。驗證：情境「Failed external call is an error result」，另加一筆主 MCP 同一失敗仍為 `isError: false` 的測試。
- [x] 2.3 [after: 2.1] 落實 design「mytodo_add 冪等」與需求「External mytodo_add is narrow and idempotent」：外部 `mytodo_add` schema、單一交易查 key／建待辦／寫 key、`application/todo` 新增來源種類 `external_mcp`。驗證：情境「Same key twice creates one todo」「Same key with different content is refused」「Extra arguments are dropped」。
- [x] 2.4 [after: 1.1] 落實 design「Gateway 檢查順序」與需求「Gateway checks path, host, token, rate and size」：`services/mcpgateway` 的 Gateway（路徑、Host、Origin 只記錄、token 每次查庫並更新 `last_used_at`、每 client 60 秒 60 次、64 KiB）。驗證：情境「Gateway responses by request」表格測試、「Disabling takes effect on the next request」「Rate limit per client」。
- [x] 2.5 [after: 2.1, 2.4] 落實 design「呼叫稽核與清理」與需求「Calls are audited and old records purged」：每次 `tools/call` 寫 `mcp_client_calls`（ok／tool_error／protocol_error／denied，不存參數與回傳）、90 天／30 天清理。驗證：情境「Call is recorded without arguments」「Old records are purged」，另測呼叫不在工具組的名稱記為 `denied`。
- [x] 2.6 [after: 1.2, 2.4] 落實 design「外部入口是獨立 listener」與需求「Gateway listener is separate and off by default」的啟動部分：supervisor 依設定起停 `127.0.0.1:<port>` 的 `net/http` server、起不來只記錄，wire 接線（`make wire`）。驗證：情境「Disabled gateway does not listen」「Enabled gateway serves only its own port」。

## 3. 外部待辦、控制台管理與文件

- [x] 3.1 [after: 2.3] 落實 design「外部待辦是不可信資料」與需求「External todos are untrusted to the brain」：主 MCP 的 `mytodo_list`、`mytodo_completed` 加 `[外部:<名稱>]` 前綴並消毒標題，`mytodo_get` 內文包 `untrusted.Block("external_todo", …)`，client 已刪除顯示 `#<id>`。驗證：情境「Brain reads an external todo」，另測非外部待辦的輸出不變。
- [x] 3.2 [after: 1.1, 1.2] 落實 design「控制台發放與撤銷」與需求「Clients are managed from the console」：`/settings/api/mcp-clients` 的列出／建立／編輯／換 token／刪除 API（設定頁 UI 在 3.9）。驗證：controller 測試涵蓋情境「Token is shown once」「Unknown tool is refused」「Rotating revokes the old token」「Remove clears the client's records」與欄位驗證；`make test-views`（若有）通過；UI 由工人 content review，擁有者外觀驗收見 4.1。
- [x] 3.3 [after: 2.6, 3.1, 3.2] 文件：`AGENTS.md` 外部入口一節（工具上限、token、資料表、清理）；`README.md` 開啟步驟（Funnel 指令 `tailscale funnel --bg 8768`、`allowed_hosts`、在設定頁發 token、claude.ai 加連線、只公開 8768）；`CHANGELOG.md` Added 一句白話。驗證：工人 content review，文件不含任何人名或真實 tailnet 網址。
- [x] 3.4 [after: 3.3, 3.9] 整體驗證：`make build`、`make test`、`make linter` 通過；契約測試（`GOWORK=off`）全綠；全部測試只用暫存資料庫。驗證：指令輸出摘要附在回報。

- [x] 3.5 [after: 3.1, 2.6] 補 pm2 驗收提出的兩點：主 MCP 的待辦確認卡（`mytodo_add`／`update`／`start`／`complete`／`cancel`）對外部待辦加 `[外部:<名稱>]` 前綴並消毒標題；外部入口 listener 同時連線上限 256。驗證：情境「Brain completes an external todo」；listener 測試確認連線上限設定（以 `netutil.LimitListener` 或等效機制，第 257 條連線在前 256 條釋放前不被服務）。
- [x] 3.6 [after: 3.5] 外部入口被拒絕的回應（404／421／401／429／413）帶 `Connection: close` 並在回應後關閉連線，listener 閒置逾時改 15 秒。驗證：情境「Refused request closes its connection」（測試確認回應標頭與連線已關閉），另測成功的 `initialize` 不帶 `Connection: close`。
- [x] 3.7 [after: 2.1] 落實 design「收件匣來源的待辦不給外部」與需求「Inbox-derived todos are hidden from external clients」。驗證：情境「Advice todo is invisible outside」（含 `inbox_candidate` 來源與只有建議連結兩種）。
- [x] 3.8 [after: 2.6] 落實 design「外部入口狀態」與需求「Gateway status is reported」：supervisor 記錄狀態、`/api/status` 回傳。驗證：情境「Listen failure is visible」與運作中、關閉兩種狀態的 controller 測試。
- [x] 3.9 [after: 3.2, 3.7, 3.8] 依 design「控制台發放與撤銷」與 Design Source（v2 原型）做「外部 AI 連線」頁：AI 分類下新頁、狀態卡三種狀態與準備清單、AI 卡片與「⋯」選單、三步連接對話框（依 AI 的貼上步驟）、`available_tags`；移除 1.2 在實驗功能區的三個設定欄位。驗證：情境「Choices map to tools」「Setup checklist saves the host」的前端測試（`make test-views`）；工人對照 `.spectra/design-cache/external-mcp-gateway/` 截圖做 content review；擁有者外觀驗收見 4.1。
- [x] 3.10 參考 openab-sb 補三項：421／401 拒絕的 warn 紀錄每 60 秒最多 20 行加摘要（design「Gateway 檢查順序」）；外部 `initialize` 回 `instructions`（design「連線說明（initialize instructions）」、需求「External server explains itself on initialize」）；換鑰匙對話框依 AI 給步驟、進階設定改網址主機時提醒（需求「Key steps are worded for each AI」）。驗證：情境「Refusal logging is capped」「Initialize carries instructions」「Rotating Muse's key」；`CHANGELOG.md` 不另加條目（併入既有外部 AI 連線那句）。

## 4. 擁有者驗收

- [ ] 4.1 [after: 3.4] 擁有者在設定頁「外部 AI 連線」照準備清單設定、連接一個 AI、複製鑰匙、暫停、換鑰匙、移除，外觀與 v2 原型相符。驗證：擁有者確認。
- [ ] 4.2 [after: 3.4] 擁有者設定 Funnel、發 claude 的 token、在 claude.ai 加連線；用手機行動網路開 `https://<host>/` 與 `/api/status` 皆 404；Claude（含 Duet）列得出白名單工具、列不出 `send_message`，讀得到標「共享」的記憶。驗證：擁有者確認，log 出現 `external mcp request` 與 client 名稱；有無 Origin header 的紀錄一併回報。
