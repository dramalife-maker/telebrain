<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. Schema 與 Store（TDD）

- [x] 1.1 先寫失敗測試：`sessions` 列可寫入／覆寫 `summary`，且無關的 `upsert_session` 保留既有 `summary`（對應 design「在 `sessions` 表新增可空 `summary` 欄位，由 Store 讀寫」與 requirement「Sessions are persisted in a dedicated table, not the task-oriented runs table」）。驗證：`cargo test` 內 Store／sessions 相關測試先紅。
- [x] 1.2 實作 `sessions.summary` 欄位、`SessionRecord.summary`、`set_session_summary`、以及 upsert 保留 summary；既有 DB 啟動時補欄（requirement「Existing databases gain a sessions.summary column on open」；延續 design「在 `sessions` 表新增可空 `summary` 欄位，由 Store 讀寫」）。驗證：1.1 測試轉綠；補欄測試通過。

## 2. 關閉前摘要（TDD）

- [x] 2.1 先寫失敗測試：一般對話在 TTL 到期替換與 `/reset` 關閉前會先對活著的 session 做摘要 turn 並寫入 `summary`；task topic 不摘要（design「關閉前摘要只掛在 TTL 到期與 `/reset` 兩條一般對話路徑」；requirements「Main-chat session is summarized before TTL or reset close」「User can force-reload the brain session via slash command」）。驗證：對應 Brain mock-session 測試先紅。
- [x] 2.2 實作共用關閉前摘要流程（design「摘要長度與超時用程式常數（本 change 不新增 config 欄位）」與「關閉前摘要只掛在 TTL 到期與 `/reset` 兩條一般對話路徑」），掛上 TTL 與 `/reset` 一般對話路徑。驗證：2.1 測試轉綠。
- [x] 2.3 先寫再實作：摘要失敗／超時／空白不擋關閉且不清舊 summary；摘要 turn 若寫入 send_message relay 則丟棄（design「摘要失敗採軟失敗；並排空意外的 relay」；requirement「Summary failures do not block close or clear prior summary」）。驗證：失敗與 relay 丟棄測試通過。

## 3. 新 session 注入（TDD）

- [x] 3.1 先寫失敗測試：一般對話 `is_new` 時注入順序為 system prompts → briefing → 非空 `summary`；resume 成功不注入；空 summary 不送額外 turn（design「新 session 注入順序：system prompts → briefing → summary」；requirement「Fresh main-chat sessions receive the stored summary after briefing」）。驗證：注入順序 mock 測試先紅後綠。

## 4. 文件

- [x] 4.1 更新 README「現況」：一般對話在 TTL／`/reset` 關閉前會寫可覆寫摘要並於新 session 注入；明確寫仍不記錄每一則訊息。驗證：人工對照 README 段落與本 change Non-Goals 一致。
