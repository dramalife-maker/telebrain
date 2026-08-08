## Context

telebrain 是單人 gateway。A（`session-reset-summary`）用 `sessions.summary` 做關閉前短期摘要；B 要的是**明確**長期事實（偏好、約束、開放約定），由使用者或大腦主動寫入，可列出／刪除，並在一般對話新 session 開場時注入。不可做逐則訊息落庫或隱式自動抽取整段聊天。

既有相近模式：`todos`（MCP `mytodo_*`）、`/system`（slash 寫入 + 可影響 live session）、`briefing`（一般對話 `is_new` 注入）。

## Goals / Non-Goals

**Goals:**

- 獨立 `memories` 表存放可覆寫條目（id + content + 時間戳）
- `/remember`：add／list／remove（admin slash，不進大腦）
- MCP：`memory_add`／`memory_list`／`memory_remove`，納入大腦工具白名單與 briefing 說明
- 一般對話新建底層 session 時注入目前全部記憶（有長度／條數上限）
- 與 `sessions.summary` 並存、語意分開

**Non-Goals:**

- 記錄每一則使用者或 agent 訊息（明確拒絕）
- 從對話隱式自動摘要成長期記憶（必須經 slash 或 `memory_add`）
- 向量檢索／RAG
- 依 chat／project／thread 分片的記憶命名空間（第一版全站單一清單，符合單人定位）
- 取代 A 的關閉前摘要
- task topic 開場注入長期記憶（與 briefing 一樣僅一般對話）
- 新增 config.yaml 鍵（條數／長度用程式常數）

## Decisions

### 用獨立 `memories` 表，不用 `sessions.summary` 也不用檔案

每列：`id INTEGER PK`、`content TEXT NOT NULL`、`created_at`／`updated_at`。CRUD 走 `userdata`（與 todos 相同 writer 側），commands 與 MCP 共用。

替代方案：塞進 `sessions.summary`。捨棄原因：summary 是每 thread 一筆可覆寫短期脈絡；長期記憶是多筆可刪條目。
替代方案：markdown 檔。捨棄原因：與現有 SQLite userdata 不一致，測試與備份路徑分裂。

### Slash 與 MCP 雙入口；內容等價

- `/remember add <文字>` → 新增一筆並回確認（含 id）
- `/remember list` → 列出 id + content
- `/remember remove <id>` → 刪除；不存在則錯誤用法／找不到
- MCP 同名語意：`memory_add`／`memory_list`／`memory_remove`

大腦說「幫我記住…」走 MCP；使用者要確定性操作走 slash。不把寫入做成「僅 slash」——否則口語約定仍進不了長期層。

### 新 session 注入：briefing 之後、summary（若有 A）之前或之後皆可，但須固定

本 change 單獨可合併時：一般對話 `is_new` 在 briefing 之後送一輪「長期記憶」區塊（記憶為空則跳過）。若 A 已落地，注入順序定為：system prompts → briefing → **memories** → summary。A 未合併前實作只做 system prompts → briefing → memories。

替代方案：把記憶拼進 briefing 字串。捨棄原因：難以單獨測試；空清單時仍污染 briefing。

### Live session：新增時可選推一則；刪除不重放整表

`memory_add` 或 `/remember add` 成功後，若一般對話有 live slot，另送一輪靜默 prompt 告知「新增長期記憶：…」（與 `/system` 立即生效類似）。`remove` 只改 DB；不重放整份清單到 live session（避免吵）。完整清單以下次新 session 注入為準；大腦可用 `memory_list`。

### 上限用程式常數

例如單條 content 最大約 500–1000 字元、總條數上限約 50–100；超出拒絕新增並回錯誤字串。本 change 不新增 config 欄位。

## Implementation Contract

**Behavior**

- 使用者／大腦可明確新增、列出、刪除長期記憶條目；資料重啟後仍在。
- 一般對話新開底層 session 時，若有記憶，會在開場序列收到記憶清單。
- 系統不因一般聊天而自動寫入記憶；不建立 message log。

**Interface / data shape**

- 表 `memories(id, content, created_at, updated_at)`
- Slash：`/remember add|list|remove`（列入 `/help`）
- MCP tool 名：`memory_add`、`memory_list`、`memory_remove`；加入 `TOOL_NAMES`／大腦白名單
- 注入內容為 telebrain 組出的固定格式清單（含 id），一輪 `prompt`，不轉發使用者

**Failure modes**

- 空 content、超過長度、超過條數、未知 id → 回錯誤字串／usage，不寫入
- live 推送失敗 → 記 log；DB 寫入仍算成功

**Acceptance criteria**

- userdata／MCP／commands 單元測試覆蓋 CRUD 與上限
- Brain mock 測試：`is_new` 一般對話注入記憶；空清單不注入；topic 不注入
- README 說明 `/remember` 與「不記錄每則訊息」

**Scope boundaries**

- In：表、slash、MCP、briefing 後注入、add 時 live 提示、白名單／README
- Out：逐則 log、RAG、自動抽取、per-chat 命名空間、A 的 summary 實作本身

## Risks / Trade-offs

- [大腦濫用 memory_add 塞垃圾] → 條數／長度上限；使用者可用 `/remember list|remove` 清理
- [與 A 的 summary 語意混淆] → 文件與 briefing 明確分開「長期記憶」vs「關閉前摘要」
- [全站單一清單在多 chat 時可能過粗] → 單人產品可接受；若痛再另 change 加 scope

## Migration Plan

- 新表 `CREATE TABLE IF NOT EXISTS memories`；無舊資料遷移
- 回滾：停用工具／指令後表可留可丟

## Open Questions

- （無阻斷項）若實作時 A 已合併，遵循 design 固定順序 system prompts → briefing → memories → summary
