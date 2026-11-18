## 1. 資料：已呈現來源與 todo_ref

- [x] 1.1 `inbox_advice_batches` 新增可為空 `todo_ref TEXT`（design「`todo_ref` 欄位」）：`src/db/schema.sql` 加欄位，`src/db/store.rs` 以 `ensure_column` 於啟動補上；`AdviceBatchRecord` 讀出 `todo_ref`；`src/inbox/advice_store.rs` 新增寫入函式，只在 `status = 'sent'`、未 dismissed、未 resolved、`todo_ref IS NULL` 時寫入並回傳是否成功。驗證：新增測試涵蓋舊資料庫啟動後欄位存在、寫入條件不符時回 false。
- [x] 1.2 `src/inbox/advice_store.rs` 新增「已呈現來源」查詢（design「「已呈現」的定義：ready 或 sent 建議擁有的來源」）：回傳 `status IN ('ready','sent')` 批次擁有的 `(chat_id, thread_key, message_id)` 集合（不論 dismissed／resolved），另提供「某建議擁有的最大 message_id inbound 來源」查詢。驗證：單元測試涵蓋 ignored、failed、expired、pending_analysis 批次的來源不在集合內，dismissed 與 resolved 的 sent 批次來源在集合內。

## 2. 摘要候選排除已呈現來源

- [x] 2.1 落實 Requirement「Digest selects unreplied request-like candidates」與 design「摘要端過濾：呼叫端預載集合」：`DigestPipelineDeps` 新增已呈現來源集合，`select_candidates` 在 captured／dismissed 判斷後、呼叫分類模型前略過集合內 inbound；`src/inbox/runtime.rs` 的 digest tick 與 `run_forced_digest` 呼叫前以 1.2 查詢載入集合。驗證：`src/inbox/candidates.rs` 新增測試 `message_surfaced_by_advice_is_skipped`（classifier stub 記錄呼叫次數為 0）與 `message_ignored_by_advice_stays_eligible`；既有 `unreplied_task_becomes_a_candidate`、`operator_reply_suppresses_candidacy`、`reply_in_another_topic_does_not_suppress`、`previously_dismissed_item_is_not_proposed_again` 仍通過。 [after: 1.2]

## 3. HTTP API

- [x] 3.1 落實 Requirement「Inbox listing API」與 design「列表端過濾：涵蓋歷史重複」：`GET /api/inbox` 的 pending 候選排除已呈現來源、`pending_count` 不計；建議項目輸出 `todo_ref`（未加入為 null）。驗證：`src/settings/tests.rs` 新增測試 `inbox_list_hides_candidate_surfaced_by_advice`、`inbox_list_includes_advice_todo_ref`，既有 `GET /api/inbox` 測試仍通過。 [after: 1.1, 1.2]
- [x] 3.2 落實 Requirement「Inbox action API」與 design「建議加入待辦：沿用候選流程」：新增路由 `POST /api/inbox/advice/{id}/accept`，取建議擁有的最大 message_id inbound 來源呼叫 `InboxActions::add`，成功後以 1.1 函式寫入 `todo_ref`；錯誤碼比照 `accept_inbox_candidate`（409／502／504／404／503），並在建議非 sent、已 dismissed／resolved、已有 `todo_ref`、無 inbound 來源時回 400。驗證：新增測試 `advice_accept_adds_latest_source_and_persists_ref`、`advice_accept_twice_is_400`、`advice_accept_sink_failure_keeps_null_ref`、`advice_accept_unknown_is_404`，並更新路由清單測試（含 `/api/inbox/advice/1/accept`）。 [after: 3.1]

## 4. 控制台

- [x] 4.1 落實 Requirement「Advice detail」：`src/static/js/inbox/detail.js` 的建議詳情在 `todo_ref` 為 null 時顯示 `加入待辦`，互動比照候選（`加入中…`、提示文字、502／504 紅框、400 重新載入），成功後顯示 `已加入待辦 <ref>` 且建議留在列表；`todo_ref` 非 null 時只顯示 `已加入待辦 <ref>`；ref 以文字插入。驗證：`scripts/test-control-panel.cjs` 新增案例涵蓋成功、已加入、502 失敗三種情境。 [after: 3.2]

## 5. 整體驗證

- [x] 5.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs` 全數通過並記錄結果。只用測試建立的暫存資料庫與 fixture 驗證，不讀取、不複製正式 `telebrain.db`。 [after: 2.1, 4.1]
