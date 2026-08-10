## 1. Schema

- [x] 1.1 依決策「Schema：`chat_id`/`message_thread_id` 為 nullable，比照 `schedules` 表 pattern」，在 `src/db/schema.sql` 的 `memories` `CREATE TABLE` 定義新增 nullable `chat_id`、`message_thread_id` 兩欄，實現「Memory entries carry a chat/thread scope」：`chat_id IS NULL` 為全域、有值時與 `message_thread_id` 成對代表 thread-scoped。驗證：`cargo test` 全數通過，且以 `sqlite3` 開啟測試 DB 確認 `memories` 表包含這兩個新欄位。

## 2. userdata.rs — 資料層 CRUD 與上限

- [x] 2.1 修改 `UserDataStore::add_memory` 簽名，新增 `chat_id: Option<&str>`、`thread_id: Option<&str>` 參數並寫入對應欄位，實現「Memory entries carry a chat/thread scope」中「Global entry has NULL scope columns」與「Thread-scoped entry stores the writing chat and thread」兩個 scenario。驗證：`userdata.rs` 單元測試分別以 `(None, None)` 與 `(Some("c1"), Some("t1"))` 呼叫，斷言寫入列的 `chat_id`/`message_thread_id` 符合預期。
- [x] 2.2 依決策「上限：由 50 調整為 100，且改為 per-scope 計數」，將 `MEMORY_MAX_COUNT` 常數由 50 改為 100，並把 `add_memory` 內的計數查詢改為依目標 scope 過濾（全域用 `chat_id IS NULL`，thread-scoped 用 `chat_id = ? AND message_thread_id = ?`），實現「Memory writes enforce size limits」。驗證：新增單元測試涵蓋「全域滿 100 筆時拒絕全域新增，但某 thread 未滿時仍可新增該 thread 的記憶」（對應 spec 的 Example 表格四個案例）。
- [x] 2.3 修改 `UserDataStore::list_memories` 簽名，新增 `chat_id: Option<&str>`、`thread_id: Option<&str>` 參數，SQL 過濾為「全域 OR 完全相符當前 chat/thread」，並在 `MemoryRow` 新增欄位標示該列是否為全域。驗證：單元測試以三筆記憶（全域、`(c1,t1)`、`(c1,t2)`）呼叫 `list_memories(Some("c1"), Some("t1"))`，斷言只回傳全域與 `(c1,t1)` 兩筆，且全域那筆的標示欄位為 true。
- [x] 2.4 修改 `UserDataStore::remove_memory`，改為依「目標記憶實際 scope 是否在呼叫端可見範圍內」判斷是否刪除（slash 呼叫端傳入呼叫當下的 chat/thread 作為可見範圍；MCP 呼叫端傳入呼叫當下的 chat/thread 作為精確比對條件），實現「User can manage memories via /remember」中的 Remove 相關 scenario 與「Brain can manage memories via MCP tools」中 memory_remove 的 scope 限制。驗證：單元測試涵蓋「刪除全域 id 成功（slash 可見範圍）」「刪除其他 thread 的 id 失敗，回傳與未知 id 相同錯誤」兩個案例。

## 3. mcp/tools.rs — MCP 工具層

- [x] 3.1 依決策「MCP 寫入/刪除範圍收斂為「僅當前呼叫 scope」，全域升降級只走 slash」，修改 `memory_add` 工具，一律以呼叫當下 session 的 `chat_id`/`thread_id` 呼叫 `UserDataStore::add_memory`，不接受由呼叫端指定全域，實現「Brain can manage memories via MCP tools」的「memory_add persists a thread-scoped row」scenario。驗證：`mcp/tools.rs` 單元測試以固定 `chat_id`/`thread_id` 呼叫 `memory_add`，斷言寫入列的 scope 欄位與呼叫端一致，且沒有任何路徑能寫入 NULL scope。
- [x] 3.2 修改 `memory_list` 工具，帶入呼叫當下 `chat_id`/`thread_id` 過濾，實現「Brain can manage memories via MCP tools」的「memory_list returns global and own-scope entries」scenario。驗證：單元測試比照 2.3 的資料佈局，斷言 `memory_list` 回傳內容與 `list_memories` 過濾結果一致。
- [x] 3.3 修改 `memory_remove` 工具，帶入呼叫當下 `chat_id`/`thread_id` 做精確比對，刪除全域或其他 thread 的 id 時回傳與未知 id 相同的錯誤字串，實現「memory_remove cannot delete a global entry」與「memory_remove cannot delete another thread's entry」兩個 scenario。驗證：單元測試分別對全域 id 與其他 thread 的 id 呼叫 `memory_remove`，斷言回傳「找不到」錯誤且 DB 列未被刪除。
- [x] 3.4 修改 `notify_memory_added`，依新記憶是否為全域分流通知對象：全域維持廣播所有 live main-chat session；thread-scoped 只通知 `chat_id`/`message_thread_id` 完全相符且本身 live 的 main-chat session，實現「Successful add notifies a live main-chat session when present」的四個 scenario（global 廣播、thread-scoped 只通知相符 session、無相符 live session 時不通知任何人、topic 不通知）。驗證：`mcp/tools.rs` 或 `brain.rs` 的 mock 測試分別覆蓋這四個案例，斷言收到 prompt 的 session 集合正確。

## 4. commands.rs — Slash 指令層

- [x] 4.1 修改 `/remember add` 的參數解析，新增 `--global` flag：無 flag 時以指令發送當下的 chat/thread 寫入，帶 `--global` 時寫入全域（`chat_id`/`message_thread_id` 皆為 NULL），實現「User can manage memories via /remember」的「Add without flag is thread-scoped」與「Add with --global is global」兩個 scenario。驗證：`commands.rs` 單元測試分別測試 `/remember add 文字` 與 `/remember add --global 文字`，斷言寫入列的 scope 欄位符合預期。
- [x] 4.2 修改 `/remember list` 的輸出格式，帶入指令發送當下的 chat/thread 呼叫 `list_memories`，並在全域項目前標示（例如 `[全域]`），實現「List shows global and own-scope ids only」scenario。驗證：單元測試比照 2.3 的資料佈局，斷言 `/remember list` 的回覆文字包含全域與當前 thread 的項目、不包含其他 thread 的項目，且全域項目有標示。
- [x] 4.3 依決策「slash `/remember remove` 不做 scope 保護，能看到就能刪」，修改 `/remember remove` 呼叫端，改為傳入「指令發送當下的 chat/thread」作為可見範圍判斷依據，實現「Remove within visible scope」與「Remove outside visible scope is rejected like unknown id」兩個 scenario。驗證：單元測試分別對「當前 thread 自己的 id」「全域 id」「其他 thread 的 id」呼叫 `/remember remove`，斷言前兩者成功、第三者回傳與未知 id 相同的錯誤訊息。
- [x] 4.4 更新 `/help` 與 `/start` 的說明文字，補上 `/remember add --global` 的用法說明，實現「User can manage memories via /remember」對 help 文字的要求。驗證：檢視 `/help` 輸出文字，人工確認包含 `--global` 說明。

## 5. brain.rs — Session 注入與通知串接

- [x] 5.1 依決策「讀取路徑（list／注入／live 通知）統一過濾規則：全域 + 呼叫當下 scope」，修改 `inject_memories` 簽名，新增 `chat_id: &str`、`thread_id: Option<&str>` 參數並傳入 `list_memories` 做過濾，三處呼叫點（`is_new` 一般對話開場的三處 call site）改傳入呼叫當下的 chat_id/thread_id，實現「New main-chat sessions receive the memory list after briefing」的「New main-chat session is injected with global and own-scope memories」與「New main-chat session does not receive another thread's memory」兩個 scenario。驗證：brain mock 測試比照 2.3 的資料佈局，對兩個不同 `(chat_id, thread_id)` 開新 main-chat session，斷言各自收到的注入內容只含全域與自己 scope 的記憶。
- [x] 5.2 確認 task topic（非 main-chat key）開新 session 時仍不呼叫 `inject_memories`，維持「Task topics skip memory injection」scenario 不變。驗證：既有 brain mock 測試（task topic 不注入）在改動後依然通過，不需新增案例。

## 6. 文件

- [x] 6.1 更新 `README.md` 中 `/remember` 的說明段落，補充全域 vs thread-scoped 的行為差異與 `--global` flag 用法，供操作者查閱。驗證：人工檢視 README 對應段落內容與新行為一致。
