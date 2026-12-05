## Why

收件匣常收到同事 @ 擁有者同步的資訊（不是待辦），擁有者希望助手記得。現行記憶在新 session 開始時整包注入，每個範圍上限 100 筆，同步資訊一多就撐大每次對話的上下文。擁有者 2026-12-05 以 grill-me 決定（Q1–Q13）：記憶改為「標題索引常駐、內容按需讀」，加上標題、專案標籤、有效期，寫入時提示相似記憶（查重），讀取時附相關記憶。本變更是記憶本身的改造；收件匣「記下來」另開 `inbox-advice-memo`，依賴本變更。

## What Changes

- `memories` 新增 `title`、`tag`、`expires_at`、`source_advice_id` 四個可為空的欄位；舊記憶不回填。
- 新 main-chat session 的記憶注入改成**標題索引**：依標籤分組，每筆一行 `#id 標題`（有有效期附日期）；沒有標題的舊記憶照舊注入全文。已過期的記憶不注入。注入前綴說明用 `memory_get`／`memory_search` 讀內容。
- 新 MCP 工具 `memory_get`（依 id 讀全文，附相關記憶標題）與 `memory_search`（關鍵字比對標題與內容，可篩標籤，只回 id 與標題）。
- `memory_add`／`memory_update` 新增選填參數 `title`、`tag`、`expires_at`；`memory_add` 成功時附上相似記憶（最多 3 筆），供助手判斷是否改用 `memory_update`。
- 已過期的記憶不出現在 `memory_list`、`memory_search`；`memory_get` 仍讀得到並標示已過期；過期不刪除，仍佔筆數上限。
- `GET/POST/PUT /api/memories` 帶出與接受新欄位；控制台情境頁的記憶區塊依標籤分組、可就地編輯標題／內容／標籤／有效期、有搜尋框、已過期的另外摺疊。
- `/remember` 指令不變。

## Non-Goals

- 不做向量搜尋、知識圖譜、手動連結（`[[#id]]`）、取代歷史鏈。
- 不改 `/remember`（之後另開規格移除）。
- 不回填舊記憶的標題。
- 收件匣卡片的「記下來」、`kind`、memo 草稿屬於 `inbox-advice-memo`；本變更只先加 `source_advice_id` 欄位與 API 欄位。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `explicit-long-term-memory`: 「New main-chat sessions receive the memory list after briefing」改為注入標題索引；新增「Memories carry title, tag, expiry and source」「Brain can read and search memories on demand」「Memory add reports similar memories」「Expired memories are hidden from the brain」「Console memory section groups by tag and edits all fields」。

## Impact

- Affected specs: explicit-long-term-memory
- Affected code: cmd/rdbms/migrate/files（新 migration）, domain/memory/memory.go, database/repository（memories）, application/memory/command, application/memory/query, services/mcp/memory_tools.go, services/mcp/server.go, services/brain/brain.go, controllers/memory, views/js/data/memory.js, scripts/test-views.cjs, contract-tests/memory_test.go, AGENTS.md, CHANGELOG.md
