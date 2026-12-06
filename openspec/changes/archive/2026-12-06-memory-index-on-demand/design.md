## Context

- `memories(id, content, chat_id, message_thread_id, created_at, updated_at)`；repository 在 `database/repository/memory.go`，領域在 `domain/memory/memory.go`（`MaxChars = 1200`、`MaxCount = 100`、`FormatList`）。
- 新 main-chat session 由 `services/brain/brain.go` `injectMemories` 送一則靜默提示：`memoryInjectPrefix + memory.FormatList(memories)`，內容為每筆全文。
- MCP 工具在 `services/mcp/memory_tools.go`：`memory_add` 只寫呼叫者自己的範圍（`AccessOwn`），`memory_list` 列全域加自己範圍。新增或更新會透過 `MemoryNotifier` 通知 live main-chat session（行為不變）。
- 控制台記憶 UI 在情境頁（`views/js/data/memory.js`），依範圍（全域／聊天）分區，`/api/memories` 由 `controllers/memory` 提供（`AccessAny`）。
- 預設 briefing（`domain/settings/default_briefing.txt`）提到 memory_* 工具；擁有者可能用自訂 briefing，所以工具用法提示放在注入前綴，不依賴 briefing。
- 已知限制：Claude Code resume 沿用 transcript 裡舊的 MCP 工具 schema，舊 session 看不到新工具與新參數；驗收用新 session。

## Goals / Non-Goals

**Goals:** 新 session 只帶標題索引；需要時按需讀；記憶有標題、標籤、有效期、來源；寫入時給查重線索；讀取時附相關；控制台能管理新欄位。

**Non-Goals:** 向量／圖譜／手動連結／取代歷史；改 `/remember`；回填舊標題；收件匣「記下來」（屬 `inbox-advice-memo`）。

## Decisions

### 新欄位（dev:dba 已審）

用 `ensureColumns` 在同一個 `db.Transaction` 內加欄（參考 `1796450000_update_advice_resolved_by.go`），重跑安全：

```go
{"memories", "title", "TEXT CHECK (title IS NULL OR length(title) BETWEEN 1 AND 60)"},
{"memories", "tag", "TEXT CHECK (tag IS NULL OR length(tag) BETWEEN 1 AND 30)"},
{"memories", "expires_at", "TEXT CHECK (expires_at IS NULL OR (length(expires_at) = 10 AND date(expires_at) IS expires_at))"}, // 'YYYY-MM-DD'，台灣時區，含當天
{"memories", "source_advice_id", "INTEGER"}, // 來源建議 id；本變更只存取，不寫入
```

- 四欄皆可為 NULL，不回填。`ADD COLUMN` 不需重建表；CHECK 只是資料庫端的最後防線，使用者看到的錯誤由 domain 驗證產生。schema.sql 是第一版結構，不改。
- 過期過濾在 SQL：`(expires_at IS NULL OR expires_at >= ?)`，`?` 由 Go 綁定台灣時區的今天，不用 `date('now')`（UTC）。
- 關鍵字比對在 Go（`strings.Contains(strings.ToLower(...))`）：SQLite 的 `LIKE` 只對 ASCII 不分大小寫；控制台搜尋框用同一規則。
- `source_advice_id` 不加外鍵：建議會被保留期清理刪除，記憶要留下；顯示時找不到建議就不顯示連結。
- 資料量為數百列，不加索引。
- 驗證規則（domain）：`title` trim 後最多 60 字，空字串視為 NULL；`tag` trim 後最多 30 字，空字串視為 NULL；`expires_at` 必須是合法 `YYYY-MM-DD`，否則拒絕。

### 顯示標題與「已過期」

- 顯示標題 `DisplayTitle()`：有 `title` 用 `title`，否則取 `content` 前 30 字（超過加「…」）。
- 已過期：`expires_at` 不為 NULL 且早於「今天（台灣時區）」。`expires_at` 當天仍有效。

### 注入標題索引

`injectMemories` 改送：

```
以下是使用者長期記憶的標題索引（全域與本聊天）。標題就是規則時直接遵守；需要細節時用 memory_get 讀內容、memory_search 搜尋。
[ProjectX]
#231 ProjectX v2.3 部署時間（到 2026-12-12）
#198 ProjectX 測試環境網址
[未分類]
#3 稱呼我老闆，回覆用繁體中文
#12 [全域] 週報每週五下午交給…（全文）
```

- 依 `tag` 分組；有標籤的組依標籤字典序，`[未分類]` 最後；組內依 id。
- 有 `title` 的記憶只送 `#id 標題`；**沒有 `title` 的舊記憶送全文**（保留現行行為，偏好類舊記憶不會因截斷而失效）。全域記憶保留 `[全域]` 標示。
- 已過期的記憶不送；可見的記憶全部過期時不送這則提示。
- `FormatList` 保留給 `/remember list` 使用，不改。

### memory_get 與 memory_search

- `memory_get(ids: int[] 最多 10, chat_id, thread_id)`：可見範圍內（全域加自己範圍）的記憶，每筆回 id、標題、標籤、有效期、是否已過期、全文；之後列「相關：」最多 3 筆其他可見且未過期的記憶標題。不可見或不存在的 id 回「找不到長期記憶 #id」。
- `memory_search(keyword, tag?, chat_id, thread_id)`：可見且未過期的記憶中，`title` 或 `content` 包含 `keyword`（Go 端大小寫不敏感的子字串比對，trim 後不可為空）且（有給 `tag` 時）標籤相同者，最多 20 筆，每筆一行 `#id [標籤] 標題`；沒有結果回「沒有符合的記憶」。
- 兩者都是唯讀，加入工具 allowlist 與權限標題。

### 相似與相關（同一個演算法）

`Similar(target, candidates, limit)`：對每筆可見的其他記憶算分數：同標籤（兩邊都非空且相同）+2；兩者顯示標題的「字元二元組」交集數（去重、忽略空白與標點）每個 +1。分數 ≥ 2 的依分數高到低、id 大到小取前 `limit` 筆。

- `memory_add` 成功訊息：`已新增長期記憶 #N。` 之後若有相似（包含已過期的，方便取代）附「相似：#17 標題（已過期）…；同一件事請用 memory_update 更新舊的那筆並刪除重複」。
- `memory_get` 的「相關」：同演算法但排除已過期。
- 控制台的相似清單（`inbox-advice-memo` 用）走同一個函式，由 API 提供。

### memory_add／memory_update 參數

- `memory_add` 新增選填 `title`、`tag`、`expires_at`；未給 `title` 時存 NULL（顯示時截字）。
- `memory_update` 新增選填 `title`、`tag`、`expires_at`；`content` 改為選填，至少要給一個欄位；給空字串表示清除該欄位（`content` 不可清除）。存取規則不變（`AccessOwn`）。
- `memory_list` 只列未過期，每筆一行 `#id [標籤] 顯示標題`（無標題舊記憶顯示前 30 字＋…，全文用 `memory_get`）。

### HTTP API 與控制台

- `GET /api/memories` 每筆多 `title`、`display_title`、`tag`、`expires_at`、`expired`、`source_advice_id`；`POST`／`PUT` 接受 `title`、`tag`、`expires_at`（`PUT` 欄位省略表示不變、空字串表示清除）。驗證錯誤沿用 400 `{ok:false,error}`：「標題最多 60 字」「標籤最多 30 字」「有效期格式錯誤」。
- 新增 `GET /api/memories/tags`：回傳已使用的標籤（去重、字典序），給標籤輸入框建議。
- 情境頁記憶區塊：依標籤分組（`（無標籤）`最後），每列顯示 `#id`、顯示標題、範圍標示、有效期（「永久」或「到 M/D」）、來源連結（`source_advice_id` 有值且建議存在時「建議 #id」，點了開收件匣該建議）、編輯與刪除；編輯就地展開標題、標籤（附建議清單）、內容、有效期（附「+1 週」「+1 月」「永久」快捷）；上方搜尋框在前端以同樣的子字串規則篩選；已過期的收在底部可展開的「已過期 · n」區。版面參考 `dist/proto/memo.html` 的記憶管理頁。

## Implementation Contract

**行為**：見 spec delta 的六個需求。

**介面／資料**：四個新欄位；`memory_get`、`memory_search` 兩個新工具；`memory_add`／`memory_update` 新參數；`/api/memories` 新欄位與 `/api/memories/tags`。

**失敗模式**：驗證失敗回傳錯誤文字且不寫入；讀取失敗時 `injectMemories` 照現行只記 warning 不送注入。

**驗收**：migration 測試（暫存 DB：欄位存在、跑兩次不變、舊列欄位為 NULL）；domain 單元測試（DisplayTitle、過期判斷含當天、Similar 分數與排序、驗證規則）；MCP 工具單元測試；brain 注入單元測試（分組、無標題送全文、過期不送、全過期不送）；controller 測試；`scripts/test-views.cjs`；契約測試（`GOWORK=off`）。

**範圍**：在內——上述；不在內——收件匣卡片、`/remember`、Telegram。

## Risks / Trade-offs

- [助手沒想到要查內容] → 注入前綴明寫用法；標題要寫得像規則（工具描述要求 `title` 一句話講清楚重點）。
- [舊 session 拿不到新工具] → 驗收與擁有者實測都用新開的 session；舊 session 照樣能用舊工具。
- [二元組相似度對很短的標題不準] → 只當提示，判斷交給助手與擁有者。
- [過期記憶仍佔 100 筆上限] → 控制台已過期區可一眼清理；不自動刪除。

## Migration Plan

- 新 migration 只加四個可為空欄位，可重跑；執行前照例自動備份。回滾：欄位保留無害，程式回退即可。
