## Context

`telegram-document-upload`（已 archive）的 `Brain::resolve_attachment_note`（`src/brain.rs`）在下載 Telegram document 成功後，把檔案寫到 `<slot.cwd>/.brain/temp/<message_id>_<file_name>`，然後就結束了——沒有任何記錄、沒有回收路徑。相關型別：`PendingAttachment { file_name: String, downloader: Arc<dyn AttachmentDownloader> }`（`src/chat/mod.rs`），Telegram adapter 端的具體實作 `TelegramAttachmentDownloader { bot: Bot, file_id: FileId }`（`src/chat/telegram.rs`）把 Telegram 的 `file_id` 封裝在 downloader 內部，`PendingAttachment` 本身沒有欄位可以讓 `brain.rs` 讀到這個 id。

本專案已有兩個可直接沿用的既有模式：

1. **保留期設定**：`InboxConfig`（`src/config.rs`）已有 `raw_retention_days`／`summary_retention_days`，經 `src/db/settings.rs::assemble()` 從 `app_settings` 資料表組出 `Config`；對應的 SQLite 欄位透過 `src/db/store.rs::apply_schema()` 裡的 `ensure_column(pool, "app_settings", <column>, <decl>)` 做既有庫的 additive migration。
2. **背景清理迴圈**：`src/inbox/runtime.rs::run_forever(store, data_dir, poll, deps)` 是「迴圈內每輪呼叫 `crate::db::settings::load(store.pool()).await` 重讀最新設定 → 執行一次 tick（含 `run_retention`）→ `tokio::time::sleep(poll).await`」的固定寫法，由 `main.rs` 的 `App::run()`（約在 `scheduler_handle`／`inbox_handle` 旁）`tokio::spawn` 起來。

`src/db/schema.sql` 裡新表一律用 `CREATE TABLE IF NOT EXISTS`（新裝的資料庫直接吃到新表，不需要額外遷移）；既有表新增欄位才需要 `ensure_column`。

## Goals / Non-Goals

**Goals:**

- 每次 Telegram document 下載成功時，在 `doc_downloads` 留一筆可查詢的記錄（含 Telegram `file_id`，供未來復原用）。
- 背景定期把超過保留期、還沒清過的下載檔案從磁碟刪除，同時保留 DB 記錄本身。
- 保留期可透過既有的設定讀寫路徑（DB `app_settings` 欄位）調整，預設 168 小時（7 天）。

**Non-Goals:**

- 不做讀取 `tg_file_id` 重新下載檔案的功能（不做 MCP tool、不做指令）。
- 不刪除 `doc_downloads` 的 DB row，只刪實體檔案並標記 `deleted`。
- 不在 Settings Web UI 加對應表單欄位。
- 不支援依 chat／依磁碟用量等其他清理策略，只做「超過固定保留期即刪」。

## Decisions

### doc_downloads 表結構

在 `src/db/schema.sql` 新增（沿用 `schedules`／`followups` 的宣告風格）：

    CREATE TABLE IF NOT EXISTS doc_downloads (
        id             INTEGER PRIMARY KEY,
        chat_id        TEXT    NOT NULL,
        thread_id      TEXT,
        message_id     TEXT    NOT NULL,
        file_name      TEXT    NOT NULL,
        absolute_path  TEXT    NOT NULL,
        tg_file_id     TEXT    NOT NULL,
        downloaded_at  TEXT    NOT NULL DEFAULT (datetime('now')),
        deleted        INTEGER NOT NULL DEFAULT 0,
        deleted_at     TEXT
    );

    CREATE INDEX IF NOT EXISTS idx_doc_downloads_pending
        ON doc_downloads (downloaded_at) WHERE deleted = 0;

用 `CREATE TABLE IF NOT EXISTS` 即可，不需要 `ensure_column` 遷移路徑——這是全新的表，既有資料庫本來就沒有它，第一次啟動時 `apply_schema()` 執行 `SCHEMA_SQL` 會直接建出來。

### PendingAttachment 新增 source_id，讓 core 能拿到 Telegram file_id

`src/chat/mod.rs` 的 `PendingAttachment` 新增一個平台無關命名的欄位：

    pub struct PendingAttachment {
        pub file_name: String,
        pub source_id: String,
        pub downloader: Arc<dyn AttachmentDownloader>,
    }

`src/chat/telegram.rs::handle_message` 建構 `PendingAttachment` 時多填一個 `source_id: doc.file.id.0.clone()`（`FileId` 是 `pub struct FileId(pub String)`，`.0` 直接拿字串）。`AttachmentDownloader` trait 本身不用改——下載邏輯不需要知道這個 id，這個欄位純粹是給 `brain.rs` 做記錄用。

否決方案：讓 `AttachmentDownloader` trait 新增一個 `fn source_id(&self) -> &str` 方法，把 id 留在 downloader 內部——多一層間接、多一個要在假 downloader（測試用）實作的方法，卻沒有換來任何好處，`PendingAttachment` 直接加欄位更直接。

### 下載成功後寫入 doc_downloads：位置與失敗處理

`src/brain.rs::resolve_attachment_note` 的成功分支（`Ok(())` 之後、回傳提示字串之前）新增一次 `self.store.record_doc_download(...)` 呼叫，新增在 `src/db/store.rs`，風格比照 `upsert_session`，簽章為：

    pub async fn record_doc_download(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        message_id: &str,
        file_name: &str,
        absolute_path: &str,
        tg_file_id: &str,
    ) -> sqlx::Result<()>

若這個 DB 寫入失敗，只記 `tracing::warn!`，**不影響**已經回傳給使用者的「下載成功」提示——檔案確實下載成功了，記錄失敗只代表這筆之後不會被自動清理，不該讓 agent 誤以為使用者的檔案沒送到。

### 保留期設定：brain.doc_download_retention_hours

比照 `session_reset_after_hours` 放在 `BrainConfig`（`src/config.rs`），而不是新開一個 config 區塊：

    #[serde(default = "default_doc_download_retention_hours")]
    pub doc_download_retention_hours: u64,

預設值 `168`（7 天 × 24 小時）。`src/db/schema.sql` 的 `app_settings` 表新增欄位（既有表，需要 additive migration）：

    ensure_column(
        pool,
        "app_settings",
        "brain_doc_download_retention_hours",
        "INTEGER NOT NULL DEFAULT 168",
    )
    .await?;

`src/db/settings.rs` 的 `AppSettingsRow`／`assemble()`／`save()` 三處都比照 `brain_session_reset_after_hours` 的既有映射方式補上這個欄位。

放在 `BrainConfig` 而不是新開一個「doc download」設定區塊：這個保留期只服務 `.brain/temp` 底下的附件，語意上跟 brain session 的生命週期（`session_reset_after_hours` 也在同一個結構）比較接近，不需要為單一數字新開一層設定分組。

### 背景清理迴圈

新檔 `src/doc_downloads.rs`：

    /// 每 poll 執行一次，讀最新設定取得保留期，清掉逾期未刪的下載記錄。
    pub async fn run_forever(store: Arc<Store>, poll: Duration) {
        loop {
            if let Ok(crate::db::settings::LoadOutcome::Loaded(cfg)) =
                crate::db::settings::load(store.pool()).await
            {
                let cutoff = Utc::now()
                    - chrono::Duration::hours(cfg.brain.doc_download_retention_hours as i64);
                if let Err(err) = cleanup_expired(&store, cutoff).await {
                    tracing::warn!(error = %err, "doc_downloads 清理失敗");
                }
            }
            tokio::time::sleep(poll).await;
        }
    }

    /// 查出 deleted = 0 且 downloaded_at < cutoff 的記錄，逐筆刪檔並標記。
    /// 檔案已不存在也視為成功（冪等）。
    async fn cleanup_expired(store: &Store, cutoff: DateTime<Utc>) -> sqlx::Result<()> { ... }

`main.rs::App::run()` 在既有 `scheduler_handle`／`inbox_handle` 旁新增一個 `tokio::spawn`：

    let doc_downloads_handle = tokio::spawn({
        let store = self.store.clone();
        async move { telebrain::doc_downloads::run_forever(store, Duration::from_secs(86_400)).await }
    });

固定 24 小時輪詢一次，寫死在呼叫端，不做成設定——比對照 `poll_interval_seconds` 那種給使用者調的排程間隔，這裡的「多久掃一次」跟使用者體感無關（保留期才是使用者關心的參數），沒有理由開放調整。

`cleanup_expired` 對每筆到期記錄：`tokio::fs::remove_file(&absolute_path)`；回傳 `Ok(())` 或 `Err(NotFound)` 都視為「檔案已經不在了」，兩種情況都執行 `UPDATE doc_downloads SET deleted = 1, deleted_at = datetime('now') WHERE id = ?`；其他 I/O 錯誤（例如權限問題）記錄 warning 並跳過這筆，留到下一輪再試。

## Implementation Contract

**行為（可觀察）：**
- 每次 Telegram document 成功下載到 `.brain/temp` 後，`doc_downloads` 表多一筆對應記錄（`deleted = 0`）。
- 背景迴圈每 24 小時跑一次；`downloaded_at` 早於「現在減保留期（預設 168 小時）」且 `deleted = 0` 的記錄，其 `absolute_path` 指向的檔案會被刪除，該記錄更新為 `deleted = 1` 並填入 `deleted_at`；DB row 本身永遠不會被刪除。
- 保留期可透過 `app_settings.brain_doc_download_retention_hours`（經既有設定載入路徑映射到 `Config.brain.doc_download_retention_hours`）調整；改變後下一輪清理迴圈會用新值。
- 下載記錄寫入失敗不影響該輪使用者收到的「上傳成功」提示；只記 log。
- 清理時檔案已不存在（例如已被手動刪除、或 project 目錄整個被移除）視為清理成功，記錄照樣標記 `deleted = 1`，不會每輪重複嘗試、也不會拋錯中止其他記錄的清理。

**介面：**
- `src/db/schema.sql`：新增 `doc_downloads` 表與 `idx_doc_downloads_pending` 索引；`app_settings` 新增欄位 `brain_doc_download_retention_hours`。
- `src/db/store.rs`：新增 `Store::record_doc_download(...)`；新增內部查詢／更新輔助（供 `doc_downloads.rs` 清理用，例如 `Store::list_expired_doc_downloads(cutoff)`、`Store::mark_doc_download_deleted(id)`）。
- `src/db/settings.rs`：`AppSettingsRow`、`assemble()`、`save()` 三處新增 `brain_doc_download_retention_hours` 映射。
- `src/config.rs`：`BrainConfig` 新增欄位 `doc_download_retention_hours: u64`，預設 168。
- `src/chat/mod.rs`：`PendingAttachment` 新增欄位 `source_id: String`。
- `src/chat/telegram.rs`：建構 `PendingAttachment` 時填入 `source_id`。
- `src/brain.rs`：`resolve_attachment_note` 成功分支呼叫 `record_doc_download`。
- `src/doc_downloads.rs`（新檔）：`pub async fn run_forever(store: Arc<Store>, poll: Duration)`。
- `src/main.rs`：`App::run()` 新增一個 `tokio::spawn` 起 `doc_downloads::run_forever`，`poll = Duration::from_secs(86_400)`。

**驗收：**
- 單元測試（`src/db/store.rs` 或新檔測試 mod）：`record_doc_download` 寫入一筆後可查回；`cleanup_expired`／等效輔助函式對「已到期＋檔案存在」「已到期＋檔案已不存在」「未到期」三種記錄分別驗證：前兩者刪檔（或確認檔案不存在）並標記 `deleted=1`，後者維持 `deleted=0` 不動。
- 單元測試：`assemble()`／`save()` 往返 `brain_doc_download_retention_hours` 保留設定值（比照既有 `session_reset_after_hours` 往返測試風格）。
- 單元測試：`Brain::handle()` 對帶 `attachment` 的 `IncomingMessage`，下載成功後 `doc_downloads` 出現對應記錄（可用記憶體 SQLite 或既有測試用 `temp_store()`）。
- 手動驗證：對 bot 傳一個 document，確認 `doc_downloads` 表出現一筆 `deleted=0` 記錄；手動把 `downloaded_at` 改到保留期之前（或暫時把設定改成極短保留期）觸發一次清理迴圈，確認檔案被刪、記錄變 `deleted=1` 但 row 還在。

**Scope 邊界：** 只做記錄與刪檔清理；不做重新下載功能；不刪 DB row；不加 Settings UI 表單欄位；清理掃描頻率固定 24 小時、不做成可調設定。

## Risks / Trade-offs

- [Risk] 新增 `doc_downloads` 記錄與實際刪檔之間如果 crash，可能留下「row 已標記 deleted 但檔案其實還在」或反過來「檔案刪了但 row 沒更新」的不一致 → Mitigation：先刪檔再更新 row（本設計採用的順序），最壞情況是 crash 導致某筆記錄下一輪重試（`remove_file` 對已刪除的檔案回傳 `NotFound` 一樣視為成功），不會有檔案洩漏或重複刪除的問題。
- [Risk] `PendingAttachment` 新增欄位是對已 shipped 型別的破壞性變更（所有建構點都要補欄位）→ Mitigation：目前只有 `src/chat/telegram.rs` 一個建構點與 `src/brain.rs` 測試裡的假 fixture，範圍小，編譯器會在每個缺欄位的地方直接報錯。
- [Risk] 24 小時輪詢意味著超過保留期後最多再晚 24 小時才真正被清掉 → Mitigation：可接受，保留期本身設得夠寬鬆（預設 7 天），晚一天清掉不影響任何功能正確性。
- [Risk] 保留期設定值被改成極端小的數字（例如 0）可能讓剛下載完、還沒被 agent 讀取的檔案就被清掉 → Mitigation：不在這次做防呆／下限檢查，維持跟 `session_reset_after_hours` 一樣「相信操作者輸入」的既有慣例；真的有需要時可在之後的 change 補設定值驗證。
