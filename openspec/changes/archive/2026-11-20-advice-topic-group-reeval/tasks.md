## 1. 話題群組與選批

- [x] 1.1 落實 MODIFIED「Bounded analysis of captured text」：`src/inbox/advice_store.rs` 以話題群組查詢（sent、未略過、未結案、watermark 非空、24 小時內，最新 5 則）取代 merge target 查詢；`select_advice_batches` 在群組非空時不從該話題建批（不論 message id），未送出批次佔住規則不變。驗證：`src/inbox/advice.rs` 新增 `topic_group_holds_unassigned_inbound_regardless_of_id`、`topic_group_limits_to_five_newest`，既有 `follow_up_inbound_joins_open_suggestion`、`unsent_batch_holds_its_topic`、`stale_open_suggestion_does_not_absorb_new_input` 依新語意調整前提後通過（修改前新測試須失敗）。

## 2. 群組再判斷

- [x] 2.1 [after: 1.1] 落實 MODIFIED「Re-evaluation of sent Advice after operator replies」與「Inbound-only re-evaluation cannot resolve」的判斷部分：新增群組再判斷的觸發收集（未指派非空 inbound 與比最低 watermark 新的 outbound，inbound 最多 20 則、最舊優先）、輸入組裝（成員結果截 1500 字、觸發紀錄全保留、單則 1000 字、總長 16000）、prompt（接續訊息必須歸屬、不確定歸最相關、null 僅限明確新事項；依觸發說明允許的 decision）、輸出解析與驗證（assignments 必須剛好涵蓋每個觸發 inbound、成員 id 合法、update 格式、無 outbound 時 resolved 無效）。驗證：新增 parser 與 prompt 測試涵蓋合法輸出、漏 id、重複 id、非成員 id、無 outbound 時 resolved 被拒、prompt 含接續訊息規則。
- [x] 2.2 [after: 2.1] 落實同兩條 Requirement 的提交部分與「Counterpart follow-up update notifies the operator」：單一交易內寫入歸屬、null 歸屬建立 pending_analysis 批次並取得所有權（快照依選批規則）、update／resolved、所有成員 watermark 前進；任一成員執行中被略過或結案則整筆作廢；三次失敗後所有成員 watermark 前進並把觸發 inbound 放進新批次；update 且有 inbound 歸屬該成員時送「有新進展」短訊，通知編輯沿用現有規則（含 Telegram 按鈕鍵盤）；不在任何群組、超過 24 小時的建議維持只由 outbound 觸發的單則再判斷（resolved／update）；每 tick 再判斷總數最多 3。驗證：新增 `follow_up_returns_to_older_suggestion`（#96／#97 情境）、`new_matter_opens_batch_immediately`、`dismissal_during_group_reeval_discards_all`、`group_reeval_failures_release_into_new_batch`、`stale_suggestion_follows_operator_replies_only`；既有再判斷、短訊、按鈕測試依新語意更新期望後通過（不得放寬與新語意無關的斷言）。

## 3. 整體驗證

- [x] 3.1 [after: 2.2] 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`，回報實際數字。
