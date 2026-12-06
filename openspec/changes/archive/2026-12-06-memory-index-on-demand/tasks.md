## 1. 資料與領域

- [x] 1.1 依 design「新欄位（dev:dba 已審）」用 `ensureColumns` 新增 migration（四個可為空欄位與 CHECK，不回填），同步遷移結構斷言與 `docs/design/` 內記憶表描述（schema.sql 是第一版結構，不改）。驗證：`cmd/rdbms/migrate` 測試（暫存資料庫）涵蓋四欄存在、舊列為 NULL、CHECK 拒絕 61 字標題與 `2026-02-30`、跑兩次無變化。
- [x] 1.2 [after: 1.1] 落實「Memories carry title, tag, expiry and source」與 design「顯示標題與「已過期」」「相似與相關（同一個演算法）」：`domain/memory` 的 `Memory` 加四欄、`DisplayTitle`、`Expired(today)`、驗證（標題 60、標籤 30、有效期格式）、`Similar`；repository 讀寫新欄位、過期過濾用綁定的台灣今天、`UpdateFields` 支援「省略不變、空字串清除」。驗證：單元測試涵蓋「Display title falls back to content」「Expiry is inclusive of its day」「Malformed expiry is rejected」、Similar 分數與排序、清除欄位。

## 2. 助手端

- [x] 2.1 [after: 1.2] 落實「New main-chat sessions receive the memory list after briefing」（design「注入標題索引」）。驗證：brain 單元測試涵蓋「Titled memories are injected as titles only」「Untitled memories are injected in full」「Expired memories are not injected」、依標籤分組與排序；既有注入契約測試改寫後全綠。
- [x] 2.2 [after: 1.2] 落實「Brain can manage memories via MCP tools」「Brain can read and search memories on demand」「Memory add reports similar memories」「Expired memories are hidden from the brain」（design「memory_get 與 memory_search」「memory_add／memory_update 參數」）：兩個新工具加入 allowlist 與權限標題；工具描述要求 `title` 一句話寫清楚重點。驗證：MCP 單元測試涵蓋「memory_get returns full content with related titles」「memory_get hides another thread's memory」「memory_search matches content and filters by tag」「Similar expired memory is reported on add」「Unrelated memories are not reported」「Expired memory is readable by id only」「memory_update changes title, tag and expiry only」；契約測試（`GOWORK=off`）涵蓋新工具的範圍限制。

## 3. 控制台

- [x] 3.1 [after: 1.2] 落實「Console memory section groups by tag and edits all fields」的 API 部分（design「HTTP API 與控制台」）：`/api/memories` 新欄位、`PUT` 省略／清除語意、`GET /api/memories/tags`。驗證：controller 測試涵蓋「Clearing a tag through the API」、驗證錯誤訊息、tags 去重排序。
- [x] 3.2 [after: 3.1] 落實「Console memory section groups by tag and edits all fields」的畫面部分，版面照 `dist/proto/memo.html` 記憶管理頁。驗證：`scripts/test-views.cjs` 涵蓋「Memory list groups by tag with expired collapsed」「Owner extends an expiry in place」、搜尋框篩選、來源連結只在建議存在時出現；既有記憶情境通過。

## 4. 文件與整體驗證

- [x] 4.1 [after: 2.1, 2.2, 3.2] `AGENTS.md` 記憶段落改寫（標題索引、按需讀、有效期、舊 session 拿不到新工具）；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter`、`make wire` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者在**新開的主聊天 session** 請助手記一件事（帶專案與有效期），再問相關細節，助手會用 `memory_get`／`memory_search` 找到；控制台記憶區塊看到依標籤分組並能延期。（擁有者已驗收 2026-12-06）
