## 1. 設定與持久狀態

- [x] 1.1 先寫失敗測試，再實作「最小啟用設定」與 Explicit opt-in with compatible settings persistence 的資料層：在 src/config.rs、src/db/schema.sql、src/db/settings.rs 及 src/db/store.rs 的既有遷移入口加入預設 false 的 advice_enabled、預設 0 的 SQLite 欄位和兩表冪等建立；缺欄保存保留原值。驗證 advice_settings_round_trip、advice_settings_omission_preserves_value、advice_schema_migration_is_idempotent。
- [x] 1.2 先寫失敗測試，再在 src/inbox/advice_store.rs 實作「SQLite 保存批次及來源去重」及 Durable batch ownership and independent state：批次與來源所有權交易寫入、無 topic 唯一鍵、固定輸入快照、結果原子保存、依送達三元組查詢；分析／送達狀態不改 Digest 或待辦。驗證 cargo test inbox::advice_store，涵蓋重複選入、重啟載入、skip 消耗來源與 Digest 資料不變。
- [x] 1.3 先寫失敗測試，再在 src/inbox/advice_store.rs 實作 Bounded retries and expiry 的到期查詢與狀態轉換：分析和送達各最多 3 次、10 分鐘重試、busy 不計次、超過 24 小時未送失效、目的地變更或來源移出白名單失效、30 天清理終止批次與來源。驗證 advice_retry_limits、advice_busy_preserves_attempts、advice_expiry_and_retention、advice_destination_change_expires。

## 2. Inbox 建議分析

- [x] 2.1 先寫失敗測試，再在 src/inbox/advice.rs 實作「Inbox Advice 獨立流程與有限批次」及 Bounded analysis of captured text：選取最近 24 小時未分配文字、每 tick 最多 3 批、每批最多 20 新 inbound 與 20 同話題上下文、16000 Unicode 字元截斷標記，outbound 僅作背景且不排除已回覆請求；空批不開分析器。驗證 advice_selects_bounded_batches、advice_context_is_thread_scoped、advice_no_input_no_analysis、advice_outbound_does_not_suppress。
- [x] 2.2 先寫失敗測試，再實作「結構化建議與唯讀分析」及 Structured suggestions from isolated analysis：定義 skip／suggest JSON 解析與長度驗證、缺資訊問題、無 MCP／拒絕工具權限／backend 可用禁工具控制、標明外部不可信資料；純分析 ACP session 用完即關。驗證 advice_parse_skip、advice_parse_suggest、advice_rejects_invalid_output、advice_analyzer_session_has_no_mcp、advice_prompt_marks_untrusted_input；不以真實模型輸出作單元測試門檻。
- [x] 2.3 先寫失敗測試，再實作 AdviceRunner::tick(now)：先保存批次再分析，ready 後只重試送達，分析失敗後可恢復且不阻斷其他 ready 批次；啟用和有效 session gate 於每 tick 檢查。驗證 advice_restart_resumes_ready_without_analysis、advice_disabled_keeps_pending、advice_analysis_failure_does_not_block_delivery；對應 Durable batch ownership and independent state、Bounded retries and expiry。

## 3. 主場通知與討論接續

- [x] 3.1 先寫失敗測試，再在 src/brain.rs 實作「主場送達與回覆定位」的 try_deliver_inbox_advice 與 Serialized delivery to the operator home：沿用 session 建立及鎖，busy 回傳而不等待；格式化一則有建議編號、來源、問題與草稿的有界通知，用 ChatAdapter::send 取 message_id，不執行第二輪模型推論。驗證 inbox_advice_delivery_without_live_session、inbox_advice_busy_returns_without_send、inbox_advice_delivery_is_home_scoped、inbox_advice_notification_fits_limit。
- [x] 3.2 先寫失敗測試，再於 Brain::handle 實作 Direct replies restore discussion context：以 conversation_id／thread_id／reply_to_message_id 完全匹配已送建議，將保存快照與分析作外部參考加入使用者本輪 prompt；未匹配走既有處理，重啟可復原且不同目的地不可取資料。驗證 inbox_advice_reply_after_restart、inbox_advice_reply_wrong_destination、inbox_advice_unmatched_reply_uses_normal_flow；不從 Inbox 原文觸發外部寫入。

## 4. 接線與使用者設定

- [x] 4.1 在 src/inbox/mod.rs 匯出 Advice，在 src/inbox/runtime.rs 接入固定 10 分鐘 tick 且釋放 Digest lock 後才執行，在 src/main.rs 只組依賴與啟動，將 Delivered ID 回存 batches；不新增背景排程框架，不改 Digest 視窗推進或 Heartbeat／Followup。先以 advice_runtime_independent_of_digest 與 advice_sent_state_tracks_message_id 失敗測試確認行為，再接線通過；對應「Inbox Advice 獨立流程與有限批次」「主場送達與回覆定位」。
- [x] 4.2 先在 src/settings/tests.rs 寫測試，再於 src/settings/handlers.rs、src/settings/page.html 加入單一 Inbox 開關與說明，完整保存／缺欄 payload 均保留相容行為；不新增頻率、來源或自主分階面板。驗證 advice_settings_page_toggle、advice_settings_api_omission_preserves_value；對應「最小啟用設定」與 Explicit opt-in with compatible settings persistence。

## 5. 驗證與交付

- [x] 5.1 在 README.md 說明開啟與套用、10 分鐘批次、24 小時範圍、最多 3 批、來源上下文限制、回覆建議接續、獨立於待辦狀態與送達後崩潰重複風險；執行 cargo fmt --check、cargo test inbox::advice、cargo test inbox::advice_store 及 cargo test，將結果與未跑項記入 verification.md。人工在白名單測試聊天送出待釐清請求，確認主場建議、直接回覆、關閉停止推播與原 Digest 照常；無可用測試帳號時明確標未驗證，不宣稱遠端驗證成功。

## 6. 第二輪審查修正

- [x] 6.1 純分析 ACP 限制透過真正的 session/new metadata 傳遞，在獨立的 src/inbox/advice_agent.rs 封裝 Claude 分析 profile，不靠無效 CLI 旗標，不修改其他 agent 的預設權限。以離線假 ACP server 擷取實際請求，驗證 tools=[]、disallowedTools=[*]、settingSources=[]、無 MCP 與 default mode；不支援的 profile 明確拒用。
- [x] 6.2 以實際序列化長度決定批次來源，保留有界 anchor 內容，來源身分不由文字 substring 推測。以長姓名、引用其他訊息 ID、Unicode／極長欄位測試確認來源內容與所有權一致且輸入不超過 16000 字元。
- [x] 6.3 每次分析與外部送達前先持久保留 attempt，保存 sent 失敗也不超過 3 次；busy 不計次，保存預約失敗時禁止送訊息，耗盡錯誤留 log。以 SQLite trigger 和 4 次 tick 重現、busy 回歸測試驗證，更新設計／spec／README／verification，執行完整可行檢查並再次獨立 review。
