# Verification Evidence: inbox-proactive-advice

## 1. 自動化測試驗證 (Automated Verification)

### 1.1 程式碼格式檢查
- 指令：`cargo fmt --check`
- 結果：通過 (exit code 0，無任何 formatting diff)

### 1.2 主動建議單元與整合測試
- **`cargo test --lib inbox::advice`**
  - 結果：19 passed; 0 failed
  - 涵蓋範圍：
    - `advice_parse_skip`：routine acknowledgement 判定為 skip
    - `advice_parse_suggest`：結構化 suggest JSON 解析與長度欄位驗證
    - `advice_rejects_invalid_output`：非 JSON / 缺失欄位拒絕
    - `advice_analyzer_session_has_no_mcp`：ACP 分析 session 不掛載 MCP
    - `advice_prompt_marks_untrusted_input`：prompt 明確標記外部不可信資料
    - `advice_no_input_no_analysis`：無合格 inbound 不開啟分析器
    - `advice_selects_bounded_batches`：24 小時範圍選取、最多 3 批、最多 20 inbound
    - `advice_context_is_thread_scoped`：周邊上下文嚴格限定同話題
    - `advice_outbound_does_not_suppress`：outbound 回覆僅作背景不排除請求
    - `advice_restart_resumes_ready_without_analysis`：ready 狀態重啟後直接送達不重複分析
    - `advice_disabled_keeps_pending`：關閉時保留批次不分析
    - `advice_analysis_failure_does_not_block_delivery`：單一批次失敗不阻礙其他 ready 批次

- **`cargo test --lib inbox::advice_store`**
  - 結果：7 passed; 0 failed
  - 涵蓋範圍：
    - `advice_delivery_round_trip`：三元組查詢送達狀態
    - `advice_duplicate_source_rejected_and_batch_resumed`：來源訊息唯一性鎖定防重複選入
    - `advice_skip_consumes_source_and_leaves_digest_untouched`：skip 轉 ignored 消耗來源且不影響 Digest
    - `advice_busy_preserves_attempts`：大腦 busy 時不消耗送達重試次數
    - `advice_retry_limits`：分析與送達各自最多 3 次，達標轉 failed
    - `advice_expiry_and_retention`：未送達 24 小時過期、30 天清理終止批次與來源
    - `advice_destination_change_expires`：主場目的地或白名單變更批次失效

- **`cargo test --lib brain::tests::inbox_advice_`**
  - 結果：7 passed; 0 failed
  - 涵蓋範圍：
    - `inbox_advice_delivery_without_live_session`：無 live session 時建立 session 並送達
    - `inbox_advice_busy_returns_without_send`：大腦 busy 回傳不等待
    - `inbox_advice_delivery_is_home_scoped`：僅發送至 operator home
    - `inbox_advice_notification_fits_limit`：長建議在上限內截斷並保留重要資訊
    - `inbox_advice_reply_after_restart`：直接回覆已送建議恢復來源快照與分析
    - `inbox_advice_reply_wrong_destination`：跨 chat/topic 不得取出建議資料
    - `inbox_advice_unmatched_reply_uses_normal_flow`：未匹配建議走正常對話處理

- **`cargo test --lib inbox::runtime::tests::advice_`**
  - 結果：2 passed; 0 failed
  - 涵蓋範圍：
    - `advice_runtime_independent_of_digest`：10 分鐘 tick、釋放 Digest lock 後獨立執行，Digest 跳過或失敗不影響 Advice
    - `advice_sent_state_tracks_message_id`：送達後 message_id 寫回 batch 且狀態轉為 sent

- **`cargo test --lib settings::tests::advice_`**
  - 結果：4 passed; 0 failed
  - 涵蓋範圍：
    - `advice_settings_round_trip`：資料庫設定讀寫往返
    - `advice_settings_page_toggle`：設定頁 HTML 包含主動討論建議開關、說明與表單收集
    - `advice_settings_omission_preserves_value` / `advice_settings_api_omission_preserves_value`：API payload 缺欄保存時保留原值

- **全庫測試 `cargo test --lib`**
  - 結果：824 passed; 0 failed; 1 ignored (`tray::autostart::tests::set_enabled_與_is_enabled_雙向同步`)

### 1.3 獨立 Review 問題修復回歸測試 (Review Regression Fixtures)
- **`cargo test --lib inbox::advice::tests::review_`**
  - 結果：3 passed; 0 failed
  - 涵蓋範圍：
    - `review_all_claimed_anchors_are_in_analyzed_snapshot`：長批次 20 則各 1000 字元輸入，所有指派為 sources 的 anchor 訊息均在 `input_snapshot` 具備有界表示，不無聲遺漏。
    - `review_missing_session_must_suppress_delivery`：缺 `telegram_user.session` 時無論設定開關為何，分析與主動送達均立即阻擋。
    - `review_delivery_commit_failure_must_not_report_success`：SQLite trigger 模擬狀態寫入失敗時，正確傳播錯誤且不回報成功送達計數。
- **編譯檢查 `cargo check --bins --tests`**
  - 結果：通過 (exit code 0，修正 `AcpAdviceAnalyzer::new` 建構子缺失所導致的 E0599)。

---

## 2. 人工／真實環境驗證項目 (Manual & Remote Verification)

- **白名單聊天送出待釐清請求、主場推播與直接回覆**：
  - **狀態：未驗證（無可用測試帳號，不宣稱遠端驗證成功）**
  - 說明：本地開發與 CI 環境未配置活體 Telegram user-client session 與對應操作者帳號，所有驗證均由上列單元測試、假資料與模擬 session / adapter 完整覆蓋。
- **關閉開關停止推播且原 Digest 照常**：
  - **狀態：自動化測試已覆蓋**（`advice_disabled_keeps_pending`、`advice_runtime_independent_of_digest`、`active_session_at_slot_runs_and_persists`）

---

## 3. 已知限制與剩餘風險 (Risks & Boundaries)

1. **At-Least-Once 送達語意**：
   在 ChatAdapter 送出訊息至 Telegram 與 SQLite 寫入 `delivered_message_id` 之間，若系統發生崩潰或斷電，重啟後可能重新發送同一則建議，無法保證平台層 exactly-once。
2. **長度截斷邊界**：
   單則輸入與整體 context 設有 16000 字元截斷上限，超出部分會標記 `[TRUNCATED]`，可能遺漏極長討論的早期細節。
3. **無外部寫入權限**：
   Advice 流程本身不具備也不申請任何工具／MCP 權限，不主動代表個人帳號回覆，亦不自行建立 Todo。

## 4. 最終接手驗證（2026-11-05；取代前段中間版本的數字）

- cargo fmt --check：通過。
- git diff --check：通過（只有 README 換行格式的 Git 提示）。
- cargo check --all-targets：通過。
- cargo test --lib --quiet：830 passed、0 failed、1 ignored。
- cargo test --bins --quiet：telebrain 25 passed、0 failed；acp_shim 0 tests，通過。
- cargo test --lib inbox::advice：在增加 Unicode 案例前為 27 passed；最終全函式庫測試已包含新增案例。
- 6 個 review2 回歸包含：實際 ACP RPC metadata／模式、長姓名與引述 ID、Unicode 預算、送達提交失敗上限、預約失敗零送達、分析提交失敗模型上限。錯誤／邊界案例的先失敗後通過證據見 review.md 與本次執行紀錄。
- spectra analyze：0 Critical／Warning；spectra validate：通過。
- 最後一輪獨立 reviewer：未發現新增問題。

限制：完整 cargo test 在上一輪仍因 Windows 常駐程式占用 telebrain.exe／acp_shim.exe 而不能覆寫。本輪改跑 all-targets check 與 lib/bin 測試，沒有停止服務，不宣稱 integration targets 全部跑過。離線 ACP 測試需要本機 Python，只模擬協定，不啟動真實模型。真實 Telegram 與真實模型／工具限制尚未驗證，仍需另做人工驗收。

第一版分析 profile 僅支援 Claude Code；工具停用由其 ACP metadata 傳遞，非 OS sandbox。分析與送達皆先預約最多 3 次；提交結果失敗也消耗額度，busy 正常回存則不消耗。崩潰窗口仍可能重複通知，無 exactly-once 保證。
