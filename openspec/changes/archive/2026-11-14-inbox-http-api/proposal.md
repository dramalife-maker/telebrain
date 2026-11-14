## Why

收件匣的候選與建議只能在 Telegram 處理：摘要挑出的待確認候選沒有存起來（只存在 Telegram 確認訊息的按鈕裡），加入待辦與略過的邏輯寫在 `src/main.rs` 的 callback closure 內，建議也沒有讀取或略過的接口。控制台收件匣頁（後續 `console-inbox`）需要這些資料與操作。

## What Changes

- 新增 `inbox_candidates` 表：摘要送出確認清單時，逐筆寫入候選（聊天、話題、訊息 id、標題、來源、建立時間、狀態 `pending`／`captured`／`dismissed`）。
- 把加入待辦、略過、復原略過抽成共用的 `InboxActions`（`src/inbox/actions.rs`），Telegram 按鈕與設定 API 共用；處理結果同時更新原始收訊紀錄的 status 與 `inbox_candidates`。
- `inbox_advice_batches` 新增 `sent_at`（送達時間，既有 `sent` 列以 `updated_at` 回填）與 `dismissed_at`（使用者略過）。
- 新增設定 API：
  - `GET /api/inbox`：上次與下次摘要時間、待處理數、候選與已送出建議（含是否已過期）。
  - `POST /api/inbox/candidates/{id}/accept`、`/dismiss`、`/restore`。
  - `POST /api/inbox/advice/{id}/dismiss`、`/restore`。
- 已過期：候選建立或建議送達滿 7 天仍未處理，讀取時計為過期，不計入待處理數，仍可操作。

## Non-Goals (optional)

- 收件匣網頁（`console-inbox`）。
- 建議討論面板與從控制台送訊息到 Telegram（`inbox-advice-thread`）。
- 修改摘要挑選候選的邏輯、建議分析或送達流程。
- 回頭編輯 Telegram 確認訊息的文字或按鈕。
- 記錄每次摘要讀取了多少聊天。
- 過期天數設定化（固定 7 天）。

## Capabilities

### New Capabilities

- `inbox-http-api`: 收件匣候選與建議的持久化狀態、共用處理動作與設定 API。

### Modified Capabilities

（無）

## Impact

- Affected specs: `inbox-http-api`（新）
- Affected code:
  - Modified: src/db/schema.sql、src/db/store.rs（新表與欄位遷移）
  - New: src/inbox/candidate_store.rs（`inbox_candidates` 讀寫）
  - New: src/inbox/actions.rs（`InboxActions`）
  - Modified: src/inbox/mod.rs、src/inbox/confirm.rs（清除 status 供復原）、src/inbox/pipeline.rs 或 src/inbox/runtime.rs（送確認清單時寫入候選）、src/inbox/advice_store.rs（`sent_at`、`dismissed_at`、列表查詢）
  - Modified: src/main.rs（callback closure 改呼叫 `InboxActions`、注入設定 API）
  - Modified: src/settings/handlers.rs、src/settings/state.rs、src/settings/mod.rs、src/settings/tests.rs
  - Modified: docs/design/implementation-gap.md
- 資料庫遷移：新增表與兩個欄位；上線前備份 `telebrain.db`。
