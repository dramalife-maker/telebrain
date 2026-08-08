<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. 儲存層（TDD）

- [x] 1.1 先寫失敗測試：`memories` 可新增／列出／按 id 刪除；空字、超長、達條數上限拒絕寫入（design「用獨立 `memories` 表，不用 `sessions.summary` 也不用檔案」「上限用程式常數」；requirements「Durable memory entries are stored outside session summaries」「Memory writes enforce size limits」）。驗證：userdata 相關測試先紅。
- [x] 1.2 實作 `memories` schema 與 userdata CRUD（含常數上限）。驗證：1.1 測試轉綠。

## 2. Slash 與 MCP（TDD）

- [x] 2.1 先寫失敗測試：`/remember add|list|remove` 解析與行為；列入 help；不進大腦（design「Slash 與 MCP 雙入口；內容等價」；requirement「User can manage memories via /remember」）。驗證：commands／main 路由測試先紅後綠。
- [x] 2.2 先寫失敗測試：MCP `memory_add`／`memory_list`／`memory_remove` 與同一 store；工具名進 `TOOL_NAMES`／permission titles／briefing（requirement「Brain can manage memories via MCP tools」）。驗證：mcp tools 測試與 briefing 字串斷言通過。

## 3. Session 注入與 live 通知（TDD）

- [x] 3.1 先寫失敗測試：一般對話 `is_new` 在 briefing 後注入非空記憶清單；空清單與 task topic 不注入；resume 不因記憶存在而重注（design「新 session 注入：briefing 之後、summary（若有 A）之前或之後皆可，但須固定」；requirement「New main-chat sessions receive the memory list after briefing」）。驗證：Brain mock 測試先紅後綠。
- [x] 3.2 先寫再實作：成功 add 時若有 live 一般對話 session 則靜默通知；通知失敗不回滾 DB；remove 不重放整表（design「Live session：新增時可選推一則；刪除不重放整表」；requirement「Successful add notifies a live main-chat session when present」）。驗證：對應 mock 測試通過。

## 4. 文件

- [x] 4.1 更新 README：說明 `/remember`、MCP 記憶工具、與 A 摘要／「不記錄每則訊息」的界線。驗證：人工對照 README 與 Non-Goals 一致。
