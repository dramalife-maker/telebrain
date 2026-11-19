## 1. 有新進展短訊

- [x] 1.1 落實 Requirement「Counterpart follow-up update notifies the operator」：`AdviceRunner` 的再判斷 update 分支，在 `edit_home_notice` 之後，若本次觸發訊息含 inbound，經 `self.chat` 的 `send`（reply_to 為建議的 `sent_message_id`、home chat／thread、`MessageFormat::Plain`）送出 `建議 #<id> 有新進展：<summary 截 200 字>`，成功時以 `record_discussion_message`（`src/inbox/advice_thread.rs`）記為 brain、via telegram、帶回傳的 message id；失敗只記一次 log。驗證：`src/inbox/advice.rs` 測試新增 `counterpart_follow_up_sends_progress_reply`（斷言 reply_to 與文字、討論紀錄寫入）、`operator_only_update_sends_no_progress`、`progress_send_failure_keeps_update`、`resolved_and_separate_send_no_progress`，以及以 `resolve_advice_for_reply` 驗證回覆短訊會對應回原建議的 `reply_to_progress_message_resolves_advice`；新測試修改前須失敗；既有 Advice 測試全過。

## 2. 整體驗證

- [x] 2.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`，回報實際數字。 [after: 1.1]
