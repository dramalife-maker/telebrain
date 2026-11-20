## 1. 框架

- [x] 1.1 落實 Requirement「Contract test suite execution」：建立 `contract-tests/` Go module（go.mod、README）、受測執行檔啟動器（讀 `TELEBRAIN_BIN`、暫存目錄、空資料庫、`--console`、找出 setup 模式的 HTTP 位址、經 `PUT /settings/api/config` 與 `POST /settings/api/apply` 完成設定並等待 `/api/status` 為 running、結束時停止並清理）、控制台 API 與 MCP HTTP 客戶端、SSE 訂閱輔助。先讀 `docs/design/architecture.md` 與 `src/settings/handlers.rs` 的設定 API。驗證：`TestStartupReachesRunning`（對應 settings 相關 spec）在 Rust 執行檔上通過；未設 `TELEBRAIN_BIN` 時錯誤訊息測試通過。

## 2. 替身

- [x] 2.1 [after: 1.1] 落實 Requirement「Fake external services」的假 agent：Go 寫的 ACP stdio 程式（initialize、session/new、session/prompt 與串流更新），依測試提供的腳本回覆文字或以 session/new 傳入的 MCP server 呼叫工具，記錄收到的 prompt；讓設定中的 agent 指向它（先確認哪個 profile 能使用自訂 command 與 args）。驗證：框架內單元測試以腳本驅動假 agent 並斷言記錄。
- [x] 2.2 [after: 1.1] 落實同一 Requirement 的假 Telegram Bot API：回應啟動時的請求（`getMe`、取得更新、設定指令、topic 相關等，以 Rust 版實際呼叫為準）、可注入訊息與 callback、記錄送出的請求。此任務需 `telegram-api-url-override` 已 commit 到 main；未 commit 前先完成其餘任務。驗證：假 Bot API 的單元測試。

## 3. 第一批情境

- [x] 3.1 [after: 1.1] 落實 Requirement「First scenario batch」的非 Telegram 部分：`/api/todos` 新增／列出／更新／完成；MCP `mytodo_add`／`mytodo_update`／`mytodo_complete` 回傳以確認卡第一行開頭；MCP 建立待辦後 `/api/events` 收到 `todos`；Host 不合格的請求被拒。每個測試標出對應的 spec Requirement。驗證：`go test ./...` 對 Rust 執行檔連跑兩次全過。
- [x] 3.2 [after: 2.1, 2.2] 落實同一 Requirement 的 Telegram 部分：允許名單使用者 `ping` → 假 agent 呼叫 `send_message` `pong` → 假 Bot API 收到回覆；名單外使用者被忽略。驗證：`go test ./...` 對 Rust 執行檔連跑兩次全過。

## 4. 整體驗證

- [x] 4.1 [after: 3.1, 3.2] 依 README 從零建置受測執行檔並連跑兩次 `go test ./...`，回報實際通過數、各測試對應的 Requirement 清單、執行時間；確認沒有讀寫正式 `telebrain.db`、沒有連到 loopback 以外的主機。
