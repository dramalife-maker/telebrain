## 1. 新批次選取：併入目標與未送出批次佔住

- [x] 1.1 在 `src/inbox/advice_store.rs` 新增查詢：給定 chat 與正規化 thread key 與 tick 時間，回傳「併入目標」（sent、未 dismissed、未 resolved、`reeval_watermark` 非空、`sent_at` 在 24 小時內、取最新 `sent_at`），以及該話題是否有 `pending_analysis`／`ready` 批次。行為：符合 design「併入目標：同話題最新一則 24 小時內送出的未結案建議」與「未送出批次佔住話題」。驗證：新增單元測試涵蓋 30 小時前送出、已 dismissed、已 resolved 皆不算併入目標，兩則合格時取較新者。
- [x] 1.2 修改 `select_advice_batches` 落實「新批次選取規則」與 Requirement「Bounded analysis of captured text」：話題有未送出批次時不建批；有併入目標時只接受 `message_id <= watermark` 的未指派 inbound；其他話題輸出不變。驗證：新增測試 `follow_up_inbound_joins_open_suggestion`、`unsent_batch_holds_its_topic`、`stale_open_suggestion_does_not_absorb_new_input`，既有 `advice_selects_bounded_batches`、`advice_context_is_thread_scoped`、`advice_outbound_does_not_suppress` 仍通過。 [after: 1.1]

## 2. 再判斷：inbound 觸發與 separate

- [x] 2.1 擴充再判斷觸發（Requirement「Re-evaluation of sent Advice after operator replies」，design「inbound 觸發再判斷，結果決定所有權」）：併入目標由大於 watermark 的非空 inbound 或 outbound 觸發；非併入目標只由 outbound 觸發；`build_reeval_input` 的觸發段落包含觸發的 inbound 與 outbound 並優先保留。驗證：新增測試 `inbound_does_not_trigger_non_target_suggestion`，以及併入目標收到 inbound 時 analyzer 被呼叫一次的測試。 [after: 1.2]
- [x] 2.2 `build_reeval_prompt` 改為描述「來源話題有新訊息（operator 回覆或對方追加）」並列出 `resolved`／`update`／`separate` 判準；`parse_reeval_output` 新增 `ReevalOutcome::Separate`，`separate` 帶非空欄位時視為無效輸出。驗證：新增 parser 單元測試涵蓋合法 separate、帶 summary 的 separate 被拒、未知 decision 被拒。
- [x] 2.3 所有權寫入：`commit_reeval_update`／`commit_reeval_resolved` 於同一交易對觸發 inbound 執行 `INSERT OR IGNORE INTO inbox_advice_inputs`（歸屬該建議）；dismiss 勝出時不寫入。新增 separate 提交：只前進 watermark、重設嘗試次數，不改 result 與通知、不寫所有權。耗盡路徑維持不寫所有權。驗證：新增測試 `follow_up_inbound_updates_merge_target`（update 後 inbound 歸屬該建議、通知被編輯、下一 tick 不建新批）、`unrelated_follow_up_is_released`（separate 後下一 tick 該 inbound 成新批）；`dismissal_during_reevaluation_keeps_previous_content` 增加「無所有權寫入」斷言。 [after: 2.1, 2.2]
- [x] 2.4 改寫既有測試 `inbound_only_stays_eligible_for_a_normal_batch`：依新規格，建議非併入目標（例如送出超過 24 小時）時 inbound 才進一般批次；併入目標情境由 2.3 測試涵蓋。`reeval_failures_stop_after_three_until_a_newer_outbound` 增加耗盡後 inbound 被釋放成新批的斷言。驗證：`cargo test --lib inbox::advice` 通過。 [after: 2.3]

## 3. 初次分析：未結案建議清單與 duplicate

- [x] 3.1 在 `src/inbox/advice_store.rs` 新增查詢：回傳最多 10 則 `ready` 或「sent、未 dismissed／resolved、`sent_at` 在 7 天內」建議（依建立時間新到舊），含 id、來源標題、`result_json` 的 summary。驗證：單元測試涵蓋 7 天外、dismissed、resolved 被排除與上限 10。
- [x] 3.2 落實 design「跨話題語意去重：`duplicate` 決策」與 Requirement「Structured suggestions from isolated analysis」：`build_advice_prompt` 接收清單，以 `<OPEN_SUGGESTIONS>` 區塊（摘要截 200 字、標為參考資料；清單空則省略）附上，並說明 duplicate 判準；`AdviceDecision` 新增 `Duplicate`，`AdviceAnalysisResult` 新增選填 `duplicate_of`；`parse_and_validate_advice` 接收允許的 id 集合，duplicate 需 id 在集合內且其餘欄位為空。驗證：新增測試 `advice_prompt_lists_open_suggestions`、`advice_prompt_omits_empty_open_list`、`duplicate_outside_list_is_invalid`；既有 `advice_parse_skip`、`advice_parse_suggest`、`advice_rejects_invalid_output`、`advice_prompt_marks_untrusted_input` 依新簽名更新後通過。 [after: 3.1]
- [x] 3.3 `AdviceRunner::tick` 分析階段：每次分析前載入清單並傳入 prompt 與驗證；`duplicate` 結果走 `record_analysis_skip`（ignored）並以 tracing 記錄 batch id 與 duplicate_of，不送達。驗證：新增測試 `same_matter_in_another_topic_is_duplicate`（ignored、deliverer 未被呼叫）。確認所有讀取 ignored 批次 `result_json` 的程式不受影響（`grep -n "ignored" src/inbox src/settings`）。 [after: 3.2, 2.4]

## 4. 整體驗證

- [x] 4.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib` 全數通過，並以 `node scripts/test-control-panel.cjs` 確認控制台測試未退步。記錄各指令結果。 [after: 3.3]

## 5. 驗收修正：分析介面

- [x] 5.1 `AdviceAnalyzer::analyze` 接收原始快照與未結案清單，由實作呼叫 `build_advice_prompt`。`AcpAdviceAnalyzer` 不再以 prompt 字首判斷是否包裝。驗證：`advice_acp_prompt_wraps_snapshot_once` 確認送給 ACP 的 `session/prompt` 只含一次 prompt 開頭與一次 `<UNTRUSTED_INBOX_MESSAGES>`。
