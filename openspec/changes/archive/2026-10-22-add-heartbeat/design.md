## Context

telebrain 的排程（`src/scheduler.rs`）每次觸發都 `open_session` 開全新 session，不接續、強制 bypass，且一定產出結果。主對話的 session 存在 `SessionRegistry`（key 為 `(chat_id, thread_id)`，純記憶體），`SessionSlot.lock` 在一輪 prompt 進行期間被持有；`Brain::ensure_slot` 會先查記憶體、再用 `sessions` 表的 `acp_session_id` resume、最後才開新 session，並處理 `session_reset_after_hours` 到期的重開。

`Brain::run_prompt`（使用者訊息走的路徑）一開始就送佔位訊息並以 live-status 持續編輯，結束後改寫成回覆。這條路徑無法「沒事就靜默」，因此心跳需要自己的單輪執行入口。

設定存於 SQLite `app_settings` 單列（`id = 1`），由 `db/settings.rs` 組成記憶體 `Config`。設定頁（`settings/page.html`）存檔時從表單欄位重新組出整份 JSON，不在表單中的欄位會被 `serde(default)` 補成預設值。

## Goals / Non-Goals

**Goals:**

- 週期性喚醒主對話 agent，讀 `HEARTBEAT.md` 自行判斷，有事才通知，沒事靜默。
- 心跳與使用者共用同一個主對話 session。
- 不影響既有 scheduler 與使用者對話的行為。

**Non-Goals:**

- 多 chat 心跳、per-chat 開關或間隔。
- 清除 `HEARTBEAT_OK` 輪次的上下文。
- 修改 scheduler。
- 強制 bypass 權限。

## Decisions

### 心跳作為獨立模組，不併入 scheduler

新增 `src/heartbeat.rs`，自有 `run_forever` 迴圈，於 `main.rs` 與 scheduler 並列啟動。Scheduler 的契約是「全新 session、bypass、一定通知」，心跳要的是相反的三件事；併入會讓 scheduler 長出分支。迴圈用 `tokio::time::interval`，`MissedTickBehavior::Skip`，每次醒來重新讀設定判斷 `enabled`、時段，因此改設定不需重啟迴圈。

### 觸發對象固定為主對話

目標取 `config.chat.hello_destination()`，與 digest 相同；不新增目標欄位。沿用 `Brain::is_main_chat` 對「主對話」的定義。

### 撞忙跳過；無存活 session 時走 ensure_slot

心跳入口先以 `Brain::is_busy` 判斷，忙碌就整輪跳過、不排隊。否則呼叫 `ensure_slot`：記憶體有就用；沒有則依 `sessions` 表 resume，resume 失敗或無紀錄才開新，並登記進 `SessionRegistry`。心跳開出的 session 因此就是之後使用者訊息接續的主 session。`session_reset_after_hours` 到期時 `ensure_slot` 的既有摘要與重開行為照舊，心跳不另行處理。

### Brain 提供心跳專用單輪入口

在 `Brain` 新增 `run_heartbeat(text) -> HeartbeatOutcome`，持有 `slot.lock` 跑一輪 `session.prompt`，沿用 `take_reply` 取得回覆，但**不送佔位訊息、不啟動 live-status**。回覆判定為靜默時不送任何訊息；否則以 `chat.send` 送到主對話（含 `resolved.files` 的送檔流程）。這與 `run_prompt` 共用 `take_reply`、檔案送出等片段，但控制流程不同，不改動 `run_prompt`。

### HEARTBEAT_OK 靜默規則

回覆文字移除所有 `HEARTBEAT_OK` 字樣後去除前後空白，剩餘字元數 ≤ 300 且原文含該字樣 → 靜默。回覆為空（`take_reply` 回傳 `NO_REPLY_FALLBACK`，即 agent 沒有產出文字且無檔案）同樣靜默。回覆帶有檔案時一律不靜默。門檻 300 以 Unicode 字元（`chars().count()`）計。

### HEARTBEAT.md 作為清單與開關

路徑為 brain workdir 根目錄的 `HEARTBEAT.md`，由 Rust 端讀取並內嵌進固定 prompt（需要先讀才能判斷是否為空）。以下視為空並跳過整輪：檔案不存在、讀取失敗、只有空白、或每一行都是 Markdown 標題（`#` 開頭）、空白行、空的清單項目（`-`、`*`、`- [ ]` 後無文字）。Prompt 指示 agent 嚴格照清單做、沒事只回 `HEARTBEAT_OK`。

### 設定存 SQLite，欄位進 app_settings

`app_settings` 新增 `heartbeat_enabled`（預設 0）、`heartbeat_interval_minutes`（預設 30）、`heartbeat_active_hours`（nullable TEXT，`HH:MM-HH:MM`），以 `ensure_column` 遷移。`Config` 新增 `heartbeat: HeartbeatConfig`（`#[serde(default)]`）。驗證：間隔 ≥ 1；時段格式不合法或起訖相同則載入失敗。時段以 `scheduler.timezone` 解讀；起點含、終點不含；起點大於終點代表跨夜。

### 設定頁加入心跳區塊

此項調整原先「v1 不做設定 UI」的範圍。設定頁存檔從表單重組整份 JSON，沒有表單欄位的 heartbeat 會被重置為預設值（停用）；而在沒有 UI 的情況下使用者也沒有任何管道開啟心跳。因此加入最小的心跳區塊：啟用勾選、間隔（分鐘）、時段（文字）。不做其他 UI（例如 `HEARTBEAT.md` 編輯器）。

### 以窄口 MCP 工具管理 HEARTBEAT.md

主對話 brain 只有 MCP 工具、沒有檔案工具（見 README 與預設 briefing），因此聊天無法直接編輯 `HEARTBEAT.md`。新增 `heartbeat_list`／`heartbeat_add`／`heartbeat_remove` 三個 MCP 工具，由 Rust 端讀寫該檔，只動 `- ` 清單項目，其餘行（標題、註解）原樣保留。`Tools` 以選用的建構器方法 `with_heartbeat_file(path)` 注入檔案路徑（預設 `None`，此時三個工具回傳錯誤文字），避免變動既有的 `Tools::new` 簽名與其呼叫點。寫入採「寫暫存檔再 rename」。

### 預設 briefing 以語意而非關鍵字引導

預設 briefing 新增一段說明：沒有固定時間點、需要持續留意或定期自查的事，即使使用者沒提到心跳，也用 `heartbeat_add`；有固定時間點的事用 `schedule_add`；要停止追蹤用 `heartbeat_remove`；改完回報變動的那一條。不使用關鍵字清單。已儲存自訂 briefing 的資料庫不受影響（仍使用其儲存值）。

## Implementation Contract

**Behavior**

- `heartbeat_list`：回傳 `HEARTBEAT.md` 中所有 `- ` 清單項目，每項附從 1 起算的編號；沒有項目時回傳「目前沒有心跳清單項目」類的明確文字。
- `heartbeat_add(text)`：`text` 去除前後空白並把換行壓成空白；空字串回錯誤；與既有項目完全相同則不重複加並回報已存在；否則在檔尾追加 `- <text>`。檔案不存在時先建立，內容為標題 `# Heartbeat` 加該項目。
- `heartbeat_remove(item)`：`item` 為編號或與某項目完全相符的文字；找不到回錯誤；成功回報被移除的那一條。
- 只有以 `- ` 開頭、且 `- ` 之後有文字的行算清單項目；標題、註解、空白行、空清單項目不計入編號，也不被修改。
- 三個工具名加入 `TOOL_NAMES` 與 `permission_titles` 白名單。
- 預設 briefing 含上述使用時機說明；不含關鍵字清單。

- `enabled = false`、不在時段內、`HEARTBEAT.md` 為空、主對話 session 忙碌：該次 tick 不呼叫 agent、不送任何訊息，只記 debug log。
- 其餘情況：對主對話執行一輪，prompt 為固定前言加 `HEARTBEAT.md` 全文。回覆依「HEARTBEAT_OK 靜默規則」決定是否送出。
- 送出的心跳回覆格式與一般回覆相同（含 rich message 與檔案）；不送佔位訊息。
- Agent 出錯、逾時、`ensure_slot` 失敗：只記 error log，不通知使用者、不重試；逾時沿用 `recover_after_prompt_timeout` 重開 session。

**Interface / data shape**

- `HeartbeatConfig { enabled: bool, interval_minutes: u64, active_hours: Option<ActiveHours> }`，JSON 與 SQLite 欄位如「設定存 SQLite」所述；`active_hours` 在 JSON 中為字串或省略。
- `Brain::run_heartbeat(&self, text: &str) -> HeartbeatOutcome`，`HeartbeatOutcome` 至少區分 `Skipped(Busy)`、`Silent`、`Delivered`、`Failed`。
- 純函式（可單元測試）：`is_empty_checklist(&str) -> bool`、`is_silent_reply(&ResolvedReply) -> bool`、`ActiveHours::contains(NaiveTime) -> bool`、`parse_active_hours(&str)`。

**Failure modes**

- `active_hours` 字串不合法：設定載入／存檔以驗證錯誤失敗，不啟動心跳。
- `HEARTBEAT.md` 存在但讀取失敗：視為空，記 warn log。

**Acceptance criteria**

- 單元測試涵蓋：撞忙跳過、無 session 時開啟並登記進 `SessionRegistry`、空檔判斷（不存在／空白／只有標題與空清單）、`HEARTBEAT_OK` 門檻邊界（300 與 301 字元）、時段（含跨夜與邊界時刻）、`enabled = false`。
- 設定 round-trip 與舊資料庫遷移測試；設定頁存檔後 heartbeat 值不被重置。
- `cargo test` 與 `cargo clippy` 無新增警告。

**Scope boundaries**

- In scope：`heartbeat` 模組、`Brain::run_heartbeat`、設定欄位與遷移、設定頁心跳區塊、`main.rs` 接線、三個 `heartbeat_*` MCP 工具、預設 briefing 說明、文件與 CHANGELOG。
- Out of scope：scheduler 變更、多 chat 心跳、`HEARTBEAT.md` 編輯 UI、清除 `HEARTBEAT_OK` 輪次上下文、Telegram slash 指令、給 brain 任何通用檔案讀寫工具、修改 README 中「brain 不讀檔不改檔」的說明。

## Risks / Trade-offs

- [`HEARTBEAT_OK` 輪次累積在主 session 上下文，每日約 48 輪] → v1 接受；受既有 `session_reset_after_hours` 重開與摘要機制限制上限，之後再評估主動剪枝。
- [心跳輪次與使用者訊息搶同一個 `slot.lock`] → 心跳撞忙即跳過，使用者訊息不會被心跳延遲；反向則心跳最多晚一個週期。
- [無人值守時 agent 觸發需要使用者授權的工具] → 沿用主對話原本的 permission gate，行為與使用者親自傳訊相同，不放寬權限。
- [`enabled` 預設 false，升級後不會自動開啟] → 這是預期行為；使用者在設定頁啟用。
- [設定頁存檔重組 JSON 可能再度遺漏新欄位] → 以「存檔後 heartbeat 值不變」測試守住。

## Migration Plan

1. 啟動時 `ensure_column` 為既有資料庫補上三個 heartbeat 欄位，預設 `enabled = 0`，無資料遷移。
2. 回滾：舊版二進位忽略多餘欄位，不影響載入；`HEARTBEAT.md` 為使用者檔案，無需清理。
