# telebrain 系統架構

本文描述 telebrain 目前（v0.9.0 之後）的整體架構：行程組成、模組職責、背景任務、資料與主要流程。各功能的需求細節以 `openspec/specs/` 為準；控制台前端的檔案結構與載入規則見 [frontend.md](./frontend.md)，控制台畫面設計見 [console.md](./console.md)。

## 1. 概覽

- 單一 Rust 執行檔、單一 SQLite 檔（預設 `telebrain.db`，WAL 模式）。所有功能在同一個行程內，以 tokio 背景任務並行執行。
- 對外只開一個 HTTP listener，固定綁 `127.0.0.1`，port 為設定的 `mcp.port`（預設 8765）。同一個 router 同時提供：
  - 大腦使用的 MCP 端點（Streamable HTTP，需 token）。
  - 控制台頁面、`/api/*`、`/settings/api/*` 與 `/api/events`（SSE）。
- 執行模式：設定完整時為 running；設定缺漏、無效或啟動失敗時退回 setup 模式，只提供設定頁。桌面版（Windows）由 Tauri 系統匣承載同一個 HTTP 介面；前景模式以 `--console` 啟動。
- 資料目錄（與資料庫同層）：`.brain/`（`HEARTBEAT.md`、收件匣 JSONL、分類器與待辦 sink 的 agent 工作目錄、暫存檔）、`logs/`（每日日誌，保留 7 天）。

## 2. 外部介面

| 介面 | 方向 | 模組 | 用途 | 可否替換（測試） |
|---|---|---|---|---|
| Telegram Bot API | 雙向 | `chat/telegram.rs`（teloxide） | 與操作者對話、主場通知、inline 按鈕 | 目前 API URL 寫死，需新增覆寫設定 |
| Telegram 個人帳號（MTProto） | 收 | `telegram_user/`（grammers） | 收件匣：收白名單聊天的訊息 | 不替換；測試直接寫入 JSONL 紀錄 |
| Agent CLI（ACP over stdio） | 雙向 | `agents/` | 大腦與派工 agent（claude-code、codex、cursor、agy、kiro） | 可，`agents` 資料表的 command／args 指向假 agent |
| 外部 MCP 服務 | 送 | `todo_sync/client.rs`、`inbox/sink.rs` | 待辦推送、收件匣待辦目的地 | 可，連接器 URL 可設定 |
| 瀏覽器／Tauri WebView | 收 | `settings/`、`static/` | 控制台 | 可，直接打 HTTP |

## 3. 模組地圖

行數為 2026-11-20 量測（含檔內測試）。

| 目錄／檔案 | 行數 | 職責 |
|---|---|---|
| `main.rs`、`cli.rs`、`tray/` | 2.5k、0.2k、0.6k | 讀設定、組裝所有元件、啟動與收掉背景任務；setup／running 模式切換；Windows 系統匣 |
| `config.rs` | 1.3k | 執行設定的型別與驗證（實際存放在 SQLite，見 `db/settings.rs`） |
| `chat/` | 3.7k | `ChatAdapter` 介面與 Telegram 實作：收發、編輯、按鈕、callback 路由與授權、Rich Message |
| `brain.rs` | 6.4k | 大腦協調者：把主聊天訊息交給 agent session、轉送回覆、建議討論、briefing、權限閘、送達主動建議 |
| `agents/` | 2.8k | ACP 客戶端、各 CLI profile、session 開啟與恢復、逾時與行程樹清理 |
| `mcp/` | 5.5k | 本機 MCP server 與 40 個工具（待辦、排程、followup、記憶、專案、收件匣、送訊息、日期時間、心跳）；回覆 relay |
| `scheduler.rs`、`schedules.rs`、`schedule_*.rs` | 2.9k＋1.2k | 排程儲存、規則、自然語言建立草稿、範本；到期時開 agent 執行 |
| `heartbeat.rs` | 0.5k | 定時喚醒主對話 agent，依 `.brain/HEARTBEAT.md` 清單行動 |
| `followup.rs` | 0.9k | 派工後的延後追蹤，完成時通知原 session |
| `telegram_user/` | 3.4k | 個人帳號登入、session 保存、長期接收與重連 |
| `inbox/` | 15.5k | 收件匣：收訊閘門與 JSONL、名稱解析、摘要候選與確認、主動建議（選批、分析、再判斷、群組、去重、通知、討論串）、待辦 sink |
| `todo_sync/` | 3.9k | 待辦外部同步：連接器 HTTP API、範本渲染與參數、同步引擎、AI 建議設定 |
| `db/` | 7.6k | schema 與遷移（`ensure_column`）、設定存取、待辦與使用者資料、同步資料 |
| `settings/` | 15.1k | 控制台 HTTP：路由、同源防護、各 API、事件中心（SSE）、首次設定偵測 |
| `static/` | 11k | 控制台前端（原生 JS，無打包），見 frontend.md |
| 其他 | — | `projects.rs`（專案目錄）、`sessions.rs`、`permissions.rs`、`placeholder_status.rs`（長回合即時狀態）、`doc_downloads.rs`（下載暫存清理）、`changelog.rs`、`logging.rs` |

## 4. 執行期

### 4.1 啟動順序（running 模式）

1. 開啟 SQLite（套用 schema 與欄位遷移、註冊事件 update hook）、載入設定。
2. 建立 Telegram adapter、收件匣 receive hub、MCP 工具與 relay、大腦、主動建議 runner。
3. 綁定 HTTP listener，合併 MCP 與控制台路由後開始服務。
4. 大腦就緒後註冊 Telegram callback 處理器（收件匣按鈕、建議按鈕），啟動背景任務。

### 4.2 背景任務

| 任務 | 週期 | 做什麼 |
|---|---|---|
| HTTP server | 常駐 | MCP、控制台、SSE |
| Telegram dispatcher | 常駐 | 收 Bot 訊息與 callback，分派到大腦或對應 session |
| 排程器 | 每 `scheduler.poll_interval_seconds`（預設 30 秒） | 找到期排程並以 agent 執行 |
| 心跳 | 依設定的分鐘間隔與活動時段 | 喚醒主對話 agent |
| 收件匣 runtime | 每 30 秒檢查 | 依 `inbox.digest_times`（預設 12:30、20:00）跑摘要；每 10 分鐘跑主動建議 tick |
| 個人帳號接收 | 常駐（登入後） | 把白名單訊息寫入 `.brain/inbox/chats/<chat_id>.jsonl` |
| 待辦同步 | 每 1–24 小時（預設 3） | 把待辦推送到外部 MCP |
| 下載暫存清理 | 每 24 小時 | 刪除過期的 Telegram 下載檔 |
| 事件中心 | 常駐 | 合併資料表異動（200ms）與每秒比對非 DB 狀態，推送 SSE |

## 5. 資料

### 5.1 SQLite 資料表（依領域）

| 領域 | 資料表 |
|---|---|
| 設定 | `app_settings`、`chat_allowed`、`agents`、`agent_models`、`inbox_whitelist` |
| 對話 | `sessions`、`audit_log`、`doc_downloads` |
| 待辦 | `todos`、`todo_types` |
| 外部同步 | `todo_connectors`、`todo_sync_settings`、`todo_sync_links`、`todo_sync_runs` |
| 排程 | `schedules`、`followups` |
| 記憶與專案 | `memories`、`projects`、`project_proposals` |
| 收件匣 | `inbox_candidates`、`inbox_advice_batches`、`inbox_advice_inputs`、`inbox_advice_messages` |

schema 定義在 `src/db/schema.sql`；新增欄位一律在 `src/db/store.rs` 以 `ensure_column` 補上，舊資料庫啟動即升級。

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

狀態欄位：`inbox_advice_batches.status` 為 pending_analysis → ready → sent（或 ignored／failed／expired），另有 `dismissed_at`、`resolved_at`、`reeval_watermark`、`todo_ref`。

### 6.4 待辦與外部同步

1. 待辦來自大腦（MCP）、控制台、收件匣；類型決定使用哪個連接器（無類型用預設連接器）。
2. 同步引擎依連接器範本（含 `{{param.x}}` 參數）渲染參數並呼叫外部 MCP 工具；必填參數缺值時不推送，記「缺少參數」。
3. `todo_sync_links` 記外部編號與上次推送內容雜湊，內容未變不重推。

### 6.5 控制台

- 所有 API 經 `same_origin_guard`（同源與 loopback Host 檢查）。
- 前端以 `/api/events` 接收「哪類資料變了」，再用既有 API 重抓；斷線時每 30 秒輪詢保底。

## 7. 安全邊界

- HTTP 只綁 loopback，API 檢查同源與 Host。
- Telegram：只處理允許名單內使用者的訊息與按鈕；建議按鈕需與通知訊息相符。
- 收件匣內容視為不可信：分類、分析、再判斷都在無工具、拒絕權限的獨立 session 執行，輸入以不可信區塊包住。
- 大腦讀檔限制在已啟用的專案目錄內（權限閘）。
- 密鑰（Bot token、MCP token、連接器 token）只存在 SQLite，API 不回傳。

## 8. 可測性與改寫準備

- 現有測試：Rust 單元與整合測試（約 1250 個，與 Rust 綁定）；`scripts/test-control-panel.cjs`（Playwright，模擬後端 API，只測前端）。
- 改寫為其他語言前，需要一套從外部介面驅動的黑箱契約測試，對同一份情境同時驗證新舊實作。需要的替換點：
  - Telegram Bot API URL 可覆寫（目前寫死）。
  - 假的 agent CLI（ACP over stdio），經 `agents` 設定指定。
  - 假的外部 MCP 服務（連接器 URL）。
  - 收件匣以寫入 JSONL 取代個人帳號接收。
  - 時間相關行為（排程、摘要時間、24 小時視窗）需能注入時鐘或縮短週期。
- 情境來源：`openspec/specs/` 的 WHEN／THEN 場景。

## 9. 維護熱點

| 檔案 | 行數 | 問題 |
|---|---|---|
| `src/settings/tests.rs` | 9.5k | 所有 API 測試集中一檔 |
| `src/brain.rs` | 6.4k | 對話、建議討論、送達、briefing 混在一起 |
| `src/inbox/advice.rs` | 5.7k | 選批、分析、再判斷、群組、通知同檔 |
| `src/mcp/tools.rs` | 4.7k | 40 個工具同檔 |
| `src/settings/handlers.rs` | 4.4k | 所有 API 路由同檔 |
| `src/main.rs` | 2.5k | 組裝與生命週期集中 |

多個工人同時修改這些檔案時只能排隊；改寫或拆分時以上表順序評估。
