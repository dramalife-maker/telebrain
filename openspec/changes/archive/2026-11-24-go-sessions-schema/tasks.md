## 1. 遷移

- [x] 1.1 新增 `agents` 遷移，落實設計決策「遷移拆成 agents 與 sessions 兩支，agents 先做」的第一支與需求 Agent profile is constrained in the database：重建 `agents` 並對 `profile` 加 CHECK（`claude-code`、`cursor`、`codex`、`agy`、`kiro`），保留既有列，已有 CHECK 時略過；登記於 `cmd/rdbms/migrate/version.go`；驗證：先寫並看到失敗再通過的 `cmd/rdbms/migrate` 測試，涵蓋五個 profile 都可寫入、`unknown` 被拒、既有 5 筆資料保留、重跑不變。
- [x] 1.2 [after: 1.1] 新增 `sessions` 遷移，落實需求 Migration preserves existing session data、需求 Session identifiers are stored as integers、需求 One main-chat session per chat、需求 Agent session id column is agent neutral、設計決策「sessions 加 id 主鍵與唯一索引」、「sessions 遷移的資料轉換規則」、「agent session id 欄位改名」與「agent 欄位改為可為 NULL 的外鍵並設為 SET NULL」：重建後欄位與外鍵如 design 的 Interface 所列，唯一索引 `(chat_id, ifnull(thread_id, 0))`；文字識別轉整數、不存在的 agent 變 NULL、重複主聊天列保留 `updated_at` 最新者、非數字識別欄位中止且舊表不變、重跑不變；相依於 `agents` 遷移與 `1795181515`；驗證：`cmd/rdbms/migrate` 測試涵蓋規格 Migration preserves existing session data 的五個 scenario，以及「`sessions` 已參照 `agents` 時重建 `agents` 不清掉 session 的 agent」的順序測試。

## 2. 儲存庫與 domain

- [x] 2.1 [after: 1.2] 改 `session.Record`／`Listing` 與 `SessionRepository`，落實設計決策「識別欄位在資料庫用 INTEGER，domain 維持文字」與需求 Session agent is a nullable reference to a configured agent：`AgentSessionID` 取代 `ACPSessionID`，`Agent` 為 `*string`；儲存庫以 `strconv` 轉換識別欄位，非十進位整數回錯誤且不寫入；列表仍依更新時間新到舊；驗證：`database/repository` 測試涵蓋整數儲存與文字讀回、非數字被拒、主聊天 NULL 唯一、同鍵 upsert 更新同一列、刪除 agent 後 session 與摘要仍在且 `agent` 為 NULL、寫入不存在的 agent 被外鍵拒絕。
- [x] 2.2 [after: 2.1] 更新 `application/session` 與 `controllers/session`，使需求 Session identifiers are stored as integers 的 API 部分成立：`GET /api/sessions` 仍以字串輸出 `chat_id`、`thread_id`，JSON 鍵仍是 `acp_session_id`，`Agent` 為 NULL 時輸出 `"agent":null`；`UpsertSession` 命令寫入時仍要求 `Agent` 非空；驗證：`application/session` 與 `controllers/session` 單元測試（含 `-1002346896729`／`1348` 的字串輸出、主聊天 `thread_id` 為 null、NULL agent 輸出 null），契約測試 `Test_` 中與 sessions 相關的項目維持通過。

## 3. 設定儲存

- [x] 3.1 [after: 1.2] 改 `SettingsRepository.Save`，落實設計決策「儲存設定時 agents 改為差異更新」與需求 Saving settings preserves unchanged agents：依名稱 upsert，刪除不在新設定的名稱，不再整表刪除重寫；驗證：`database/repository` 測試涵蓋存同樣的 agents 不改變任何 session 的 agent 與摘要、移除一個 agent 後其 session 的 `agent` 為 NULL、修改 agent 欄位後 session 仍參照該 agent。

## 4. 大腦

- [x] 4.1 [after: 2.2] 改 `services/brain`，落實設計決策「agent 為 NULL 時大腦用預設 agent 並跳過 resume」與需求 Brain falls back to the default agent when the session agent is empty：紀錄的 `Agent` 為 NULL 時用 `brain.agent` 解析、不呼叫 `Resume`、呼叫 `Open`、照常注入摘要與記憶、開完後以實際使用的 agent 名稱寫回；紀錄有 agent 時行為不變仍先 resume；驗證：`services/brain` 測試以假後端斷言 NULL 時只有 `Open` 被呼叫且介紹文字含摘要、寫回的 agent 為預設 agent 名稱，以及有 agent 時先 `Resume`。

## 5. 收尾驗證

- [x] 5.1 [after: 2.2, 3.1, 4.1] 更新 `AGENTS.md` 的資料庫說明（session 識別欄位為 INTEGER、`agent_session_id`、agent 外鍵與儲存設定為差異更新），並完整驗證；驗證：`make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠且 `contract-tests/` 無修改；在根目錄 `telebrain.db` 的暫存副本上執行 `go run . rdbms migrate`，確認 9 筆 session 與 5 筆 agent 保留且每筆 session 的 `agent` 仍指向原 agent；agent 內容 review 後回報。

## 6. 擁有者驗收

- [ ] 6.1 [after: 5.1] 擁有者備份根目錄 `telebrain.db` 後對它執行 `go run . rdbms migrate telebrain.db`；驗證：`sessions` 仍有 9 筆、`PRAGMA foreign_key_check` 無輸出、Go server 啟動後送一則訊息到既有聊天可得到回覆。
