# telebrain 系統架構

本文描述 telebrain 的整體架構：行程組成、模組職責、背景任務、資料與主要流程。各功能的需求細節以 `openspec/specs/` 為準；程式碼的資料夾結構與分層規則見 [go-structure.md](./go-structure.md)；控制台前端的檔案結構與載入規則見 [frontend.md](./frontend.md)，控制台畫面設計見 [console.md](./console.md)。

## 1. 概覽

- 單一 Go 執行檔、單一 SQLite 檔（預設 `telebrain.db`，WAL 模式，純 Go 驅動，不需 CGO）。所有功能在同一個行程內，以 goroutine 背景任務並行執行。
- 對外只開一個 HTTP listener，固定綁 `127.0.0.1`，port 為設定的 `mcp.port`（預設 8765）。同一個 Fiber 應用同時提供：
  - 大腦使用的 MCP 端點（Streamable HTTP，需 token）。
  - 控制台頁面、`/api/*`、`/settings/api/*` 與 `/api/events`（SSE）。
- 手機 Mini App 開啟時（`miniapp.enabled`，預設關閉）另有第二個 HTTP listener，只綁 `127.0.0.1:<miniapp.port>`（預設 8767），由 Cloudflare Tunnel 接到公開的 HTTPS 網址；它只提供 Mini App 的靜態檔（`views/mini/`、`views/js/shared/`）與 `/mini/api/*` 白名單 API，其餘路徑一律 404（見第 7 節）。
- 執行模式：設定完整時為 running；設定缺漏、無效或啟動失敗時退回 setup 模式，只提供設定頁（`services/supervisor`）。預設在前景執行；Windows 的系統匣版（`make build-desktop`）不帶旗標或以 `--tray` 啟動系統匣常駐模式，資料庫預設在執行檔旁，視窗由 Wails v3（WebView2）承載同一個 HTTP 介面。
- 資料目錄（與資料庫同層）：`.brain/`（`HEARTBEAT.md`、收件匣 JSONL、分類器與待辦 sink 的 agent 工作目錄、暫存檔）、`logs/`（系統匣模式的每日日誌，保留 7 天）。

## 2. 外部介面

| 介面 | 方向 | 模組 | 用途 | 可否替換（測試） |
|---|---|---|---|---|
| Telegram Bot API | 雙向 | `services/telegram/` | 與操作者對話、主場通知、inline 按鈕 | 可，環境變數 `TELEBRAIN_TELEGRAM_API_URL` 覆寫 API 位址 |
| Telegram 個人帳號（MTProto） | 收 | `services/userclient/`（gotd/td） | 收件匣：收白名單聊天的訊息；過大文件與話題名稱的查詢 | 可，`TELEBRAIN_INBOX_TEST_FEED_URL` 以測試 feed 取代 |
| Agent CLI（ACP over stdio；codex 為 `codex exec --json`） | 雙向 | `services/agent/` | 大腦與派工 agent（claude-code、codex、cursor、agy） | 可，`providers` 資料表（設定的 AI Provider）的 command／args 指向假 agent |
| 外部 MCP 服務 | 送 | `services/todosync/`、`services/inbox/` | 待辦推送 | 可，連接器 URL 可設定 |
| 瀏覽器／WebView2 | 收 | `controllers/`、`views/` | 控制台 | 可，直接打 HTTP |

## 3. 模組地圖

| 目錄 | 職責 |
|---|---|
| `main.go`、`cmd/server/` | cobra 入口；組裝所有元件（Wire）、啟動與收掉背景任務；Windows 系統匣（`tray_windows.go`） |
| `cmd/rdbms/` | 資料庫遷移（`migrate/`）與建立遷移檔（`make/`） |
| `environment/` | 啟動旗標、資料庫路徑、日誌目錄與測試用環境變數 |
| `services/supervisor/` | setup／running 模式切換、啟動 Telegram、使用者帳號接收、收件匣與待辦同步 |
| `services/telegram/`、`services/conversation/` | Bot API client（收發、編輯、按鈕、檔案、預檢）、dispatcher、授權；對話服務把訊息交給大腦並處理斜線指令 |
| `services/brain/` | 大腦協調者：把主聊天訊息交給 agent session、轉送回覆、建議討論、briefing、權限閘 |
| `services/agent/` | ACP 客戶端與各 CLI profile（`acp/`）、codex（`codex/`）、session 開啟與恢復、逾時與行程樹清理 |
| `services/mcp/` | 本機 MCP server 與工具（待辦、排程、followup、記憶、專案、收件匣、送訊息、日期時間、心跳）；回覆 relay；短命 agent 的 run token |
| `services/scheduler/`、`services/scheduledraft/` | 到期排程以 agent 執行；自然語言排程草稿 |
| `services/heartbeat/` | 定時喚醒 agent（每次開獨立的短命 session），依 `.brain/HEARTBEAT.md` 清單檢查並回報主對話 |
| `services/userclient/` | 個人帳號登入、session 保存、長期接收與重連、活連線（文件抓取、話題名稱） |
| `services/inbox/` | 收件匣：收訊閘門與 JSONL、名稱解析、摘要、主動建議（選批、分析、再判斷、通知、討論串）、待辦 sink |
| `services/todosync/` | 待辦外部同步：連接器、範本渲染與參數、同步引擎、AI 建議設定 |
| `services/events/`、`services/downloads/`、`services/desktop/` | 事件中心（SSE）、下載暫存清理、系統匣視窗與日誌 |
| `controllers/`、`routers/` | 控制台 HTTP：路由、同源防護、各 API |
| `application/<feature>/` | CQRS 的 command／query；controller 與 service 都經它寫入 |
| `domain/<feature>/` | Repository 介面與純領域規則 |
| `database/` | GORM 模型與 repository 實作 |
| `pkg/` | 共用模組（go.work 第二個 module）：`error`、`rdbms`、`migration`、`taipei` |
| `views/` | 控制台前端（原生 JS，無打包，以 embed 提供），見 frontend.md |
| `contract-tests/` | 黑箱契約測試（只經 HTTP、MCP、假 Telegram 與假 agent 驅動編譯好的執行檔） |

## 4. 執行期

### 4.1 啟動順序（running 模式）

1. 開啟 SQLite（執行 `cmd/rdbms/migrate` 的遷移；事件中心建立時以 `rdbms.Observe` 註冊資料表寫入觀察）、載入設定。
2. 建立 Telegram client、使用者帳號 hub、MCP 工具與 relay、大腦、主動建議 runner（依賴由 Wire 組裝，見 `cmd/server/wire.go`）。
3. 綁定 HTTP listener，合併 MCP 與控制台路由後開始服務；`miniapp.enabled` 時再啟動 Mini App 的 listener（啟動失敗只寫進狀態與日誌，不影響其他部分）並設定 bot 的選單按鈕。
4. 大腦就緒後註冊 Telegram callback 處理器（收件匣按鈕、建議按鈕），啟動背景任務。

### 4.2 背景任務

| 任務 | 週期 | 做什麼 |
|---|---|---|
| HTTP server | 常駐 | MCP、控制台、SSE |
| Mini App server | 常駐（`miniapp.enabled` 時，隨套用設定啟停） | 手機 Mini App 的頁面與 `/mini/api/*`（`services/supervisor/miniapp.go`） |
| Telegram dispatcher | 常駐 | 收 Bot 訊息與 callback，分派到大腦或對應 session |
| 排程器 | 每 `scheduler.poll_interval_seconds`（預設 30 秒） | 找到期排程並以 agent 執行 |
| 心跳 | 依設定的分鐘間隔與活動時段 | 開短命 session 跑一次檢查 |
| 收件匣 runtime | 每 30 秒檢查 | 依 `inbox.digest_times`（預設 12:30、20:00）跑摘要；每 10 分鐘跑主動建議 tick |
| 個人帳號接收 | 常駐（登入後） | 把白名單訊息寫入 `.brain/inbox/chats/<chat_id>.jsonl` |
| 待辦同步 | 每 1–24 小時（預設 3） | 把待辦推送到外部 MCP |
| 下載暫存清理 | 每 24 小時 | 刪除過期的 Telegram 下載檔 |
| 事件中心 | 常駐 | 合併資料表異動（200ms）推送 SSE；有事件串連線時每秒比對執行狀態（不含運行秒數）、`/api/brain` 回應與最新紀錄檔大小／修改時間 |

## 5. 資料

### 5.1 SQLite 資料表（依領域）

| 領域 | 資料表 |
|---|---|
| 設定 | `app_settings`（key-value：一個設定 key 一列，狀態旗標以 `state.` 開頭）、`chat_allowed`、`providers`、`agents`、`agent_models`、`inbox_whitelist` |
| 對話 | `sessions`、`audit_log`、`doc_downloads` |
| 待辦 | `todos`、`todo_types` |
| 外部同步 | `todo_connectors`、`todo_sync_settings`、`todo_sync_links`、`todo_sync_runs`、`todo_connector_param_option_fetches`、`todo_connector_param_options` |
| 排程 | `schedules`、`followups` |
| 心跳 | `heartbeat_notices`（每個 `(subject, kind)` 最近一次提醒的時間）、`heartbeat_deliveries`（每則送出的心跳訊息，數每天上限） |
| 記憶與專案 | `memories`、`projects`、`project_proposals` |
| 收件匣 | `inbox_candidates`、`inbox_advice_batches`、`inbox_advice_inputs`、`inbox_advice_messages` |

資料表由 `cmd/rdbms/migrate/files/` 的遷移檔建立與演進（每個檔案一個版本，於啟動時依序、在交易內執行），GORM 模型在 `database/models/`。

### 5.2 檔案

- `.brain/inbox/chats/*.jsonl`：收件匣原始紀錄（每行一則訊息，含方向、話題、時間）。摘要與主動建議都從這裡讀最近 24 小時。
- `.brain/HEARTBEAT.md`：心跳清單。
- `logs/telebrain.log.<日期>`、`logs/acp-stderr.log.<日期>`。

## 6. 主要流程

### 6.1 與大腦對話

1. Telegram dispatcher 收到允許名單內的訊息，交給大腦。
2. 大腦取得（或恢復）該聊天的 agent session，附上 briefing 與必要的外部參考（例如回覆主動建議時的建議內容），送給 agent CLI。
3. agent 透過本機 MCP 呼叫工具（新增待辦、建排程、送訊息…）；`send_message`／`send_file` 先進 relay，回合結束時由大腦送出。
4. 長回合期間，佔位訊息顯示即時狀態；`/task` 等指令開新 topic 派工。

### 6.2 收件匣摘要候選

1. 個人帳號接收寫入 JSONL。
2. 到摘要時間，讀時段內紀錄，排除已回覆、已處理、已被主動建議呈現的訊息，由分類 agent（無工具）判斷是否為請求或任務。
3. 寫入 `inbox_candidates`，主場送「Inbox 待確認」清單（進 todo／略過按鈕）。
4. 加入待辦時寫入本機待辦，或交給設定的外部 MCP 目的地。

### 6.3 主動建議生命週期

1. **選批**（每 10 分鐘，最多 3 批）：同話題最近 24 小時未指派的 inbound 組成批次；話題有未送出批次或話題群組時不另開。
2. **分析**：獨立、無工具的 agent session 判斷 skip／suggest／duplicate（附近期未結案清單作為不可信參考）。
3. **送達**：主場通知附「加入待辦」按鈕；之後的回覆可接回建議討論。
4. **話題群組再判斷**：同話題 24 小時內最多 5 則未結案建議組成群組；新 inbound 與 operator 回覆一起交給模型，決定每則訊息歸屬與每則建議 unchanged／update／resolved；新事項立即另開批次。只有對方訊息時不得結案；對方訊息造成的更新會送「有新進展」短訊。
5. **結束**：resolved（operator 處理完）、dismissed（略過，可還原，大腦也可依要求略過）、expired（未送出超過 24 小時）。終止狀態保留 30 天。

狀態欄位：`inbox_advice_batches.status` 為 pending_analysis → ready → sent（或 ignored／failed／expired），另有 `dismissed_at`、`resolved_at`、`reeval_watermark`、`todo_ref`（最近連結的待辦，只供顯示）；建議與待辦的一對多連結在 `inbox_advice_todos`。

### 6.4 待辦與外部同步

1. 待辦來自大腦（MCP）、控制台、收件匣；類型決定使用哪個連接器（無類型用預設連接器）。
2. 同步引擎依連接器範本（含 `{{param.x}}` 參數）渲染參數並呼叫外部 MCP 工具；必填參數缺值時不推送，記「缺少參數」。
3. `todo_sync_links` 記外部編號與上次推送內容雜湊，內容未變不重推。

### 6.5 控制台

- 所有 API 經 `controllers/middleware` 的同源防護（同源與 loopback Host 檢查）。
- 前端以 `/api/events` 接收「哪類資料變了」，再用既有 API 重抓；斷線時每 30 秒輪詢保底。

## 7. 安全邊界

- HTTP 只綁 loopback，API 檢查同源與 Host。
- Mini App listener 是唯一可能被公開網址連到的入口：預設關閉；`Host` 必須是 `miniapp.public_url` 的主機（否則 421）；只有擁有者的 Telegram 帳號能取得通行證（`initData` 簽章、5 分鐘內、`user.id` 等於 `chat.admin_id`），通行證 1 小時、只存雜湊在記憶體、續期最多從登入起 8 小時；`/mini/api/*` 只有白名單內的控制台路由（`routers/miniapp.go`），設定、MCP、Agent、排程、記憶寫入與自我更新都不存在於該 listener；請求有頻率限制、5xx 內容遮蔽與存取日誌。
- Telegram：只處理允許名單內使用者的訊息與按鈕；建議按鈕需與通知訊息相符。
- 收件匣內容視為不可信：分類、分析、再判斷都在無工具、拒絕權限的獨立 session 執行，輸入以不可信區塊包住。
- 大腦讀檔限制在已啟用的專案目錄內（權限閘）。
- 密鑰（Bot token、MCP token、連接器 token）只存在 SQLite，API 不回傳。

## 8. 可測性

- 單元測試與程式碼同目錄：`make test`（根模組與 `pkg`）。
- 契約測試：`contract-tests/` 以編譯好的執行檔為黑箱，建置與執行方式見該目錄的 README。
- 前端回歸：`scripts/test-views.cjs`（Playwright，模擬後端 API，只測前端）。
- 測試用的替換點：Telegram Bot API 位址（`TELEBRAIN_TELEGRAM_API_URL`）、假的 agent CLI（經 AI Provider 的指令設定指定）、假的外部 MCP 服務（連接器 URL）、收件匣測試 feed（`TELEBRAIN_INBOX_TEST_FEED_URL`）、時間相關觸發（`TELEBRAIN_TEST_TICK_TRIGGERS=1` 時提供手動觸發路由）。
- 情境來源：`openspec/specs/` 的 WHEN／THEN 場景。