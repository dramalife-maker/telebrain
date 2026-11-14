## 1. 資料與回覆鏈

- [x] 1.1 實作「Advice discussion membership and recording」的資料層（設計「討論記錄表」「提議與已回答」的欄位）：`src/db/schema.sql`／`src/db/store.rs` 新增 `inbox_advice_messages` 與 `inbox_advice_batches.proposal_json`、`answers_json`（`ensure_column`）；新增 `src/inbox/advice_thread.rs`（記錄、依 telegram_message_id 查是否已記錄、列出討論、`resolve_advice_for_reply`）。驗證：`cargo test` 涵蓋遷移冪等、回覆鏈判定（建議訊息、討論訊息、無關訊息）。
- [x] 1.2 [after: 1.1] 大腦端記錄與回覆鏈（設計「回覆鏈判定」「大腦回答接上回覆鏈」）：`src/brain.rs` 的 `resolve_advice_note` 改用 `resolve_advice_for_reply`、記錄使用者訊息（不重複）、prompt 加入已回答問題與待處理提議；討論訊息的佔位以 reply_to 送出，完成後記錄大腦回答與最終訊息 id。驗證：brain 測試涵蓋 Reply chain continues、Unrelated message、rich message 另送時記錄新 id、出錯時記錄錯誤文字；既有 brain 測試期望值不變。

## 2. 草稿提議

- [x] 2.1 [after: 1.1] 實作「Brain proposes drafts and answers」的 MCP 工具：`src/mcp/tools.rs` 新增 `inbox_advice_propose`、`inbox_advice_adopt_draft`，狀態寫在 `proposal_json`／`answers_json`／`result_json.reply_draft`。驗證：MCP 測試涵蓋 Propose then adopt（工具路徑）、Invalid question index、非 sent 建議、兩欄位皆缺、無提議時 adopt；兩個工具加入 `TOOL_NAMES`，若有既有測試檢查工具數量，依新增兩個工具更新期望（規格變更所致）。

## 3. 設定 API

- [x] 3.1 [after: 1.2, 2.1] 實作「Advice thread API」（設計「讀取接口」）與提議接口：`GET /api/inbox/advice/{id}/thread`、`POST .../proposal/adopt`、`/discard`。驗證：`src/settings/tests.rs` 涵蓋 Thread after a proposal、404、adopt 後 `GET /api/inbox` 的 `reply_draft` 同步、無提議回 400。
- [x] 3.2 [after: 3.1] 實作「Send a discussion message from the panel」（設計「網頁送出」）：`SettingsState` 注入發送與 `inbox_tx` 排隊 handle（`src/main.rs`；設定模式 `None` 回 503），回覆目標選擇、`（控制台）` 前綴、記錄與合成訊息。驗證：以假 chat 與假通道測試 Message from the panel（送出文字、reply_to、合成訊息內容）、Send failure（不記錄不排隊）、長度驗證、404／400／503，並以 brain 測試確認合成訊息不重複記錄。

## 4. 文件與驗收

- [x] 4.1 [after: 3.2] `docs/design/implementation-gap.md` 收件匣討論面板一列更新為後端完成（面板待 `inbox-advice-thread-console`）；`cargo test`、`cargo clippy --all-targets`、`cargo fmt --check` 通過；不得重啟 telebrain、不得對真實後端呼叫送出接口或 MCP 工具（上線驗證由 PM 執行）。
