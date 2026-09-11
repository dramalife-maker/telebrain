## Why

`telegram-document-upload`（已 archive）讓 agent bot 把使用者上傳的 Telegram document 下載到 `<session cwd>/.brain/temp/`，但當初明確把清理機制列為 Non-Goal——檔案下載後永遠留在磁碟上，沒有任何回收路徑，長期使用會讓 `.brain/temp` 無限累積。需要記錄每次下載並定期清掉逾期未用的檔案。

## What Changes

- 新增 `doc_downloads` SQLite 表，記錄每一筆下載：`chat_id`、`thread_id`、`message_id`、`file_name`、`absolute_path`、`tg_file_id`（Telegram 穩定的 `file_id`，供未來若要重新下載時換發新的下載連結；不存完整 download URL，因為那種 URL 內嵌 bot token 且僅保證約 1 小時有效）、`downloaded_at`、`deleted`、`deleted_at`。
- `PendingAttachment`（`src/chat/mod.rs`）新增 `source_id: String` 欄位；Telegram adapter 在建構時填入 document 的 `file_id`，讓 `Brain::resolve_attachment_note` 下載成功後能把這個 id 連同下載資訊一起寫進 `doc_downloads`。
- 新增可調設定 `brain.doc_download_retention_hours`（比照既有 `brain.session_reset_after_hours`／`inbox.raw_retention_days` 的模式：`config.rs` 欄位 + `app_settings` 資料表欄位 + `src/db/settings.rs` 讀寫映射），預設 168 小時（7 天）。
- 新增背景清理迴圈（比照 `src/inbox/runtime.rs::run_forever` 的「迴圈內每輪重讀設定」模式），固定每 24 小時掃一次 `doc_downloads`：對 `deleted=0` 且 `downloaded_at` 超過保留期的記錄，刪除 `absolute_path` 指向的實體檔案（檔案已不存在也視為成功），一律標記 `deleted=1`、填入 `deleted_at`。

## Non-Goals (optional)

- 不做「重新下載」的實際功能——不消費 `tg_file_id` 去呼叫 Telegram API 把檔案抓回來，`tg_file_id` 這次只負責存起來。
- 不刪除 `doc_downloads` 的 DB row 本身——只刪實體檔案並標記 `deleted`，row 保留作為未來查 `tg_file_id` 的依據。
- 不在 Settings Web UI 加對應的表單欄位，保留期只能透過既有的設定讀寫路徑（DB／匯入）調整。
- 不做保留天數之外的清理策略（例如依磁碟用量、依 chat 分別設定）。

## Capabilities

### New Capabilities

- `doc-download-cleanup`：記錄 Telegram document 下載歷程，並依保留期定期清掉逾期的本地檔案（保留 DB 記錄）。

### Modified Capabilities

(none)

## Impact

- Affected code:
  - New: src/doc_downloads.rs
  - Modified: src/chat/mod.rs
  - Modified: src/chat/telegram.rs
  - Modified: src/brain.rs
  - Modified: src/config.rs
  - Modified: src/db/schema.sql
  - Modified: src/db/store.rs
  - Modified: src/db/settings.rs
  - Modified: src/main.rs
