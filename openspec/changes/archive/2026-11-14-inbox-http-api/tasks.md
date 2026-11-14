## 1. 資料

- [x] 1.1 實作「Digest candidates are persisted」的資料層與「Advice delivery and dismissal times」：`src/db/schema.sql` 與 `src/db/store.rs` 新增 `inbox_candidates` 表（唯一鍵 chat_id、thread_key、message_id）與 `inbox_advice_batches.sent_at`、`dismissed_at`（`ensure_column`，`sent` 列以 `updated_at` 回填一次）；新增 `src/inbox/candidate_store.rs`（upsert 不覆蓋狀態、依 id 讀取、設狀態、列出 pending）；`record_delivery_success` 寫 `sent_at`。驗證：`cargo test` 涵蓋 Repeated digest keeps status、Backfill、遷移重跑冪等。
- [x] 1.2 [after: 1.1] 摘要寫入候選（設計「候選寫入時機與內容」）：`send_confirm` 成功後對 `ConfirmList.entries` 逐筆 upsert，失敗不寫入、寫入錯誤只記 log。驗證：pipeline／runtime 測試涵蓋 Send failure 與成功寫入欄位（label、標題、文字截 500 字）。

## 2. 共用動作

- [x] 2.1 [after: 1.1] 實作「Shared inbox actions」（設計「共用處理動作」）：新增 `src/inbox/actions.rs` 的 `InboxActions`（add／dismiss／restore），`src/inbox/confirm.rs` 新增 `clear_status`；把 `src/main.rs` `set_inbox_handler` closure 的邏輯移入並改為呼叫它，Telegram 回覆不變；無候選列的舊按鈕照常更新 JSONL。驗證：單元測試涵蓋 Handled in Telegram then on the panel 的狀態同步、Restore a dismissed candidate、舊按鈕；`src/chat/telegram.rs` 與 inbox 既有測試期望值不變且通過。

## 3. 設定 API

- [x] 3.1 [after: 1.2, 2.1] 實作「Inbox listing API」（設計「讀取與過期」）：`GET /api/inbox`、`SettingsState.inbox_actions` 注入（`main.rs`；未啟用回 `enabled: false`）、`next_digest_at` 計算、7 天過期與 `pending_count`。驗證：`src/settings/tests.rs` 涵蓋 Expired items are not pending、Dismissed advice is hidden、排序新到舊、`enabled: false`。
- [x] 3.2 [after: 3.1] 實作「Inbox action API」（設計「操作接口」）：候選 accept／dismiss／restore 與建議 dismiss／restore，accept 120 秒逾時。驗證：以假 sink 的接口測試涵蓋 Sink failure、Accept while adding、Restore advice、404、400、503、逾時（注入極短逾時）回 504。

## 4. 文件與驗收

- [x] 4.1 [after: 3.2] `docs/design/implementation-gap.md` 收件匣節更新為後端已完成（頁面待 `console-inbox`）；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過；以真實後端只讀呼叫 `GET /api/inbox` 確認回應形狀（不得呼叫任何操作接口）。
