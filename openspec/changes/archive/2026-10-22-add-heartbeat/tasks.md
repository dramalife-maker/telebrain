## 1. 設定與 SQLite（設定存 SQLite，欄位進 app_settings）

- [x] 1.1 實作 app_settings stores heartbeat settings：`src/config.rs` 新增 `HeartbeatConfig`（enabled 預設 false、interval_minutes 預設 30、active_hours 可省略）與 `ActiveHours`（`parse`／`contains`，起點含終點不含、起點大於終點為跨夜、起訖相同無效）；`Config.heartbeat` 帶 `#[serde(default)]`，驗證間隔 ≥ 1。驗證：`active_hours` 邊界表（08:00-23:00 與 22:00-06:00 各邊界時刻）、起訖相同被拒的單元測試通過。
- [x] 1.2 [after: 1.1] `src/db/schema.sql`、`src/db/store.rs`（`ensure_column`）、`src/db/settings.rs` 讀寫三個 heartbeat 欄位，空白 `active_hours` 存 NULL。驗證：新庫有三欄、舊庫開啟後補欄且其他設定不變、round-trip（enabled／15／`08:00-23:00`）、空字串存 NULL、interval 0 存檔被拒的測試通過。
- [x] 1.3 [after: 1.2] 實作 Saving from the settings page preserves heartbeat values：設定 API 存檔時，payload 沒有 `heartbeat` 鍵則保留資料庫既有值。驗證：`src/settings/tests.rs` 新增案例——先存 enabled／15，再送不含 `heartbeat` 的 JSON，讀回仍為 enabled／15。

## 2. 設定頁（設定頁加入心跳區塊）

- [x] 2.1 [after: 1.3] 設定頁加入心跳區塊，實作 Settings page edits heartbeat settings：`src/settings/page.html` 新增心跳區塊（啟用勾選、間隔分鐘、時段文字），載入顯示已存值、存檔隨整份設定送出；非法時段沿用既有欄位錯誤顯示且不寫入。驗證：`src/settings/tests.rs` 測試——存檔後 `heartbeat_enabled` 為 true；`25:00-26:00` 回傳欄位錯誤且資料庫未變；手動開啟 `/settings` 確認三個欄位顯示已存值。

## 3. 心跳核心邏輯（純函式）

- [x] 3.1 HEARTBEAT.md 作為清單與開關：新增 `src/heartbeat.rs` 與 `is_empty_checklist`，並實作 HEARTBEAT.md gates and drives each heartbeat 的組 prompt（固定前言＋檔案全文，指示嚴格照清單做、沒事只回 `HEARTBEAT_OK`）。驗證：空檔判斷表（不存在、純空白、標題加空清單項目、標題加 `- [ ] check mail`）與「prompt 含 `- check the deploy status`」的單元測試通過。
- [x] 3.2 [after: 3.1] 實作 HEARTBEAT_OK 靜默規則（HEARTBEAT_OK replies are suppressed）的 `is_silent_reply`：移除所有 `HEARTBEAT_OK` 後 trim，剩餘 ≤ 300 個 Unicode 字元且原文含該字樣則靜默；無文字無檔案靜默；帶檔案不靜默。驗證：門檻表（300 字元靜默、301 字元送出、400 字元無字樣送出、空回覆靜默、帶檔案送出）單元測試通過。

## 4. Brain 單輪入口

- [x] 4.1 [after: 3.2] Brain 提供心跳專用單輪入口，並落實「撞忙跳過；無存活 session 時走 ensure_slot」：`src/brain.rs` 新增 `run_heartbeat(text) -> HeartbeatOutcome`（`Skipped(Busy)`／`Silent`／`Delivered`／`Failed`），實作 Heartbeat skips when the main session is busy 與 Heartbeat shares and creates the main session——先 `is_busy` 判斷、否則走 `ensure_slot` 取得 slot，持 `slot.lock` 跑一輪 `session.prompt`，用 `take_reply` 取回覆，靜默則不送，否則 `chat.send` 並送檔。驗證：沿用 `brain.rs` 既有 fake backend 測試風格——slot 被占用時回 `Skipped(Busy)` 且未呼叫 prompt；registry 無條目時執行後 registry 有主對話條目；之後同 key 的 `handle` 不再開新 session。
- [x] 4.2 [after: 4.1] 實作 Heartbeat turns send no placeholder message 與 Heartbeat failures are logged only：`run_heartbeat` 不送佔位訊息、不啟動 live-status；`ensure_slot`／prompt／送出失敗只記 log 回 `Failed`；prompt 逾時走 `recover_after_prompt_timeout`。驗證：fake chat 記錄的測試——靜默輪次 chat 收到 0 則訊息；agent 回錯誤時 chat 收到 0 則訊息；逾時後 registry 內為新 session。

## 5. 迴圈與接線（心跳作為獨立模組，不併入 scheduler）

- [x] 5.1 [after: 4.2, 1.2] 實作 Heartbeat fires on a configured interval and targets the main conversation 與 Heartbeat respects active hours：`src/heartbeat.rs` 的 `run_forever` 以 `tokio::time::interval`（`MissedTickBehavior::Skip`）每次 tick 重讀設定；disabled、時段外、`HEARTBEAT.md` 為空時不呼叫 agent；目標取觸發對象固定為主對話（`hello_destination()`）。驗證：以可注入時鐘與 fake Brain 入口的測試——disabled 不呼叫、`03:00` 且時段 `08:00-23:00` 不呼叫、啟用且檔案有內容時以 `hello_destination()` 的 key 呼叫一次。
- [x] 5.2 [after: 5.1] `src/main.rs` 在 scheduler 旁以 `tokio::spawn` 啟動心跳迴圈並納入關機流程，不修改 `src/scheduler.rs`。驗證：`cargo build` 通過；啟動 bot 後在 `HEARTBEAT.md` 寫入一項清單、啟用心跳並把間隔設為 1 分鐘，log 出現心跳輪次，回 `HEARTBEAT_OK` 時聊天室無新訊息。

## 6. 文件與驗證

- [x] 6.1 [after: 5.2, 2.1] 更新 `CHANGELOG.md` Unreleased 與 `README.md`（心跳用途、`HEARTBEAT.md` 位置與格式、設定欄位、`HEARTBEAT_OK` 約定）。驗證：內容審閱——README 能讓新使用者照步驟啟用心跳。
- [x] 6.2 [after: 6.1] 全量驗證。驗證：`cargo test` 全綠、`cargo clippy` 無新增警告、`spectra validate add-heartbeat` 通過。

## 7. 聊天管理清單（以窄口 MCP 工具管理 HEARTBEAT.md）

- [x] 7.1 實作 heartbeat_list returns numbered checklist items、heartbeat_add appends one checklist item、heartbeat_remove deletes one checklist item：`src/heartbeat.rs` 提供對 `HEARTBEAT.md` 的清單解析與改寫純函式（只動 `- ` 項目、保留其他行、寫暫存檔再 rename、新檔含 `# Heartbeat` 標題）。驗證：單元測試涵蓋——編號依檔案順序且略過標題與空項目；新增的輸入正規化表（前後空白、換行壓成空白、純空白被拒）；重複不加；檔案不存在時建立；依編號與依完全相符文字移除；找不到回錯誤且檔案不變。
- [x] 7.2 [after: 7.1] 實作 Heartbeat tools are registered and permitted：`src/mcp/tools.rs` 以選用的 `with_heartbeat_file(path)` 注入路徑（未設定時三個工具回錯誤文字、不碰檔案），註冊 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove` 並加入 `TOOL_NAMES` 與 `permission_titles` 白名單；`src/main.rs` 以 brain workdir 根目錄的 `HEARTBEAT.md` 注入。驗證：`src/mcp/tools.rs` 測試——三個工具端到端流程（add → list → remove）、未設定路徑回錯誤、`permission_titles("telebrain", "heartbeat_add")` 含對應 title；`TOOL_NAMES` 長度斷言同步更新。
- [x] 7.3 [after: 7.2] 預設 briefing 以語意而非關鍵字引導，實作 Default briefing explains when to use heartbeat tools：`src/brain.rs` 的 `default_brain_briefing_template` 新增使用時機說明（持續留意用 `heartbeat_add`、固定時間點用 `schedule_add`、停止追蹤用 `heartbeat_remove`、改完回報變動那一條），不放關鍵字清單；同步更新受影響的既有 briefing 測試。驗證：新增測試——預設組裝文字同時含 `heartbeat_add`、`heartbeat_remove`、`schedule_add`；儲存自訂 briefing 時不含預設說明；`cargo test` 中 briefing 相關測試全綠。
- [x] 7.4 [after: 7.3] 更新 `CHANGELOG.md` 與 `README.md`（三個心跳工具、briefing 說明，並註明 brain 仍無通用檔案工具）。驗證：內容審閱——README 的工具清單含三個新工具，且「brain 不讀檔、不改檔」說明未被改動。
- [x] 7.5 [after: 7.4] 實機驗證與全量驗證。驗證：`cargo test` 全綠、`cargo clippy` 無新增警告、`spectra validate add-heartbeat` 通過；啟動 bot 後在主對話說「幫我盯著部署有沒有失敗」，agent 呼叫 `heartbeat_add` 且 `HEARTBEAT.md` 出現對應一行；說「不用盯了」後該行被移除。
