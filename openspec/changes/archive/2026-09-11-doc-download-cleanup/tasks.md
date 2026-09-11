## 1. Schema 與保留期設定（對應設計決策「doc_downloads 表結構」與「保留期設定：brain.doc_download_retention_hours」）

- [x] 1.1 `src/db/schema.sql` 新增 `doc_downloads` 表（`id`/`chat_id`/`thread_id`/`message_id`/`file_name`/`absolute_path`/`tg_file_id`/`downloaded_at`/`deleted`/`deleted_at`）與 `idx_doc_downloads_pending` 索引。驗證：`cargo build` 通過，新裝資料庫啟動後 `sqlite3 telebrain.db ".schema doc_downloads"` 能看到該表。
- [x] 1.2 `src/db/store.rs::apply_schema()` 新增 `ensure_column(pool, "app_settings", "brain_doc_download_retention_hours", "INTEGER NOT NULL DEFAULT 168")`；`src/config.rs` 的 `BrainConfig` 新增欄位 `doc_download_retention_hours: u64`（預設 168，比照 `default_session_reset_after_hours` 寫法）；`src/db/settings.rs` 的 `AppSettingsRow`、`assemble()`、`save()` 三處補上這個欄位的映射。驗證：`cargo build` 通過，既有 `settings.rs` 測試維持綠燈。
- [x] 1.3 新增測試證明 `assemble()`／`save()` 對 `brain.doc_download_retention_hours` 的往返正確（設成非預設值存回讀出仍相同），涵蓋 spec 的 Configurable Retention Period 需求「Default retention applies when unset」。驗證：`cargo test` 中新測試通過。

## 2. Chat adapter 介面：附件攜帶 Telegram file_id（對應設計決策「PendingAttachment 新增 source_id，讓 core 能拿到 Telegram file_id」）

- [x] 2.1 `src/chat/mod.rs` 的 `PendingAttachment` 新增欄位 `source_id: String`。驗證：`cargo build` 通過。
- [x] 2.2 `src/chat/telegram.rs::handle_message` 建構 `PendingAttachment` 時填入 `source_id: doc.file.id.0.clone()`。驗證：既有 `handle_message_tests` 補上對 `incoming.attachment.unwrap().source_id` 等於該筆假訊息 `file_id` 的斷言。
- [x] 2.3 `src/brain.rs` 測試 mod 裡建構 `PendingAttachment` 的既有 fixture（`OkAttachmentDownloader`／`FailAttachmentDownloader` 測試案例）補上 `source_id` 欄位，維持可編譯。驗證：`cargo test` 全數通過，不因缺欄位編譯失敗。

## 3. 下載成功寫入 doc_downloads（對應設計決策「下載成功後寫入 doc_downloads：位置與失敗處理」，涵蓋 spec 的 Download Recording 需求）

- [x] 3.1 `src/db/store.rs` 新增 `Store::record_doc_download(&self, chat_id, thread_id, message_id, file_name, absolute_path, tg_file_id) -> sqlx::Result<()>`，寫入一筆 `doc_downloads`（`deleted` 預設 0）。驗證：新測試以 `temp_store()` 呼叫後直接 `SELECT` 該筆記錄，欄位值與傳入參數一致。
- [x] 3.2 `src/brain.rs::resolve_attachment_note` 在下載成功（`Ok(())`）分支呼叫 `record_doc_download`；寫入失敗時只 `tracing::warn!`，仍回傳原本的「上傳成功」提示行，不改變回傳值。驗證：新測試涵蓋 Download Recording 的兩個 scenario——「Successful download is recorded」（下載成功後 `doc_downloads` 出現對應記錄）與「Recording failure does not affect the upload notice」（把 `record_doc_download` 換成一定失敗的假實作時，送進 prompt 的文字仍是成功提示，不是失敗提示）。

## 4. 背景清理迴圈（對應設計決策「背景清理迴圈」，涵蓋 spec 的 Retention-Based Cleanup 與 Idempotent Missing-File Handling 需求）

- [x] 4.1 `src/db/store.rs` 新增查詢／更新輔助：`Store::list_expired_doc_downloads(&self, cutoff: DateTime<Utc>) -> sqlx::Result<Vec<DocDownloadRecord>>`（查 `deleted=0` 且 `downloaded_at < cutoff`）與 `Store::mark_doc_download_deleted(&self, id: i64) -> sqlx::Result<()>`（設 `deleted=1`、`deleted_at=datetime('now')`）。驗證：新測試分別驗證查詢只回傳到期且未刪除的記錄、標記後再查詢會被排除在外。
- [x] 4.2 新增 `src/doc_downloads.rs`，實作 `cleanup_expired(store: &Store, cutoff: DateTime<Utc>) -> sqlx::Result<()>`：對每筆到期記錄呼叫 `tokio::fs::remove_file`，成功或回傳 `NotFound` 都呼叫 `mark_doc_download_deleted`，其他錯誤記錄 warning 並跳過；`pub async fn run_forever(store: Arc<Store>, poll: Duration)` 迴圈內讀取 `crate::db::settings::load` 取得的 `cfg.brain.doc_download_retention_hours` 算出 cutoff 並呼叫 `cleanup_expired`，跑完 `tokio::time::sleep(poll).await`。驗證：新測試分別覆蓋 spec 的三個 scenario——「Expired entry is cleaned up」（到期且檔案存在：刪檔並標記）、「File already missing from disk」（到期但檔案已不存在：一樣標記成功，不報錯）、「Non-expired entry is left untouched」（未到期：`deleted` 維持 0、檔案不動）。
- [x] 4.3 `src/main.rs::App::run()` 在既有 `scheduler_handle`／`inbox_handle` 旁新增 `tokio::spawn` 啟動 `doc_downloads::run_forever(store.clone(), Duration::from_secs(86_400))`。驗證：`cargo build` 通過；啟動應用程式後可在 log 看到清理迴圈的首輪執行（無到期記錄時安靜跳過，不報錯）。
- [x] 4.4 新增測試證明「保留期設定變更後，下一輪清理使用新值」，涵蓋 spec 的 Configurable Retention Period 需求「Changed retention takes effect on next sweep」：分別用兩個不同的 `doc_download_retention_hours` 值呼叫 `cleanup_expired`（或其依賴的 cutoff 計算函式），驗證同一筆記錄在較短保留期下被判定到期、在較長保留期下不被判定到期。

## 5. 收尾驗證

- [x] 5.1 執行完整測試套件，確認上述改動未破壞既有行為，且涵蓋 doc-download-cleanup 的 Download Recording、Retention-Based Cleanup、Idempotent Missing-File Handling、Configurable Retention Period 四項需求。驗證：`cargo test` 全數通過（0 failed）。
- [x] 5.2 手動驗證：對已設定白名單的聊天傳一次真實 document，確認 `doc_downloads` 表出現一筆 `deleted=0` 記錄；把該筆 `downloaded_at` 手動改到保留期之前（或暫時把 `brain_doc_download_retention_hours` 改成極短值）後等下一輪清理迴圈跑完，確認實體檔案被刪除、該筆記錄變成 `deleted=1` 且 `deleted_at` 有值，但 row 仍存在於 `doc_downloads` 表中。驗證：手動操作並記錄觀察結果（SQL 查詢輸出或截圖）。
