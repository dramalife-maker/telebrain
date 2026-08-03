## Context

telebrain 的大腦（`src/telebrain/brain.py`）透過 ACP session 呼叫 MCP 工具，掛載本地 `self._mcp`，並可額外掛載外部 `McpServerRef`。大腦只允許呼叫執行個體白名單內的工具（`_gate`）。

`todos` 資料表沒有分類欄位，也沒有計劃新增。

`notion-reporter` 是既有外部 MCP server（HTTP + Bearer）。使用者通常已在 Claude Code 以 `--scope user` 設定於 `~/.claude.json` 頂層 `mcpServers`。先前設計要求在 telebrain `config.yaml` 再填一次 URL／Token；對話結論改為：預設復用 Claude Code user MCP，專案 config 僅作可選覆寫。

即便 `claude-agent-acp` 底層可能載入 user MCP，telebrain 仍必須（1）明確把 `McpServerRef` 傳入 ACP `mcp_servers`、（2）把對應工具加入白名單、（3）在 briefing 寫入分流準則——否則 `_gate` 會拒絕呼叫。

## Goals / Non-Goals

**Goals:**

- 讓大腦能同時存取本地 todo 工具與 `notion-reporter` 的工作任務工具。
- 由大腦依語意判斷工作／個人，分別呼叫 `create_task`／`todo_add`。
- 預設從 Claude Code user scope 解析 `notion-reporter` 連線資訊；專案 `config.yaml` 可不填。找不到可用憑證時維持未啟用、正常啟動。

**Non-Goals:**

- 不修改 `todos` 資料表 schema。
- 不新增確定性 slash command 或標籤語法。
- 不遷移既有 todo 資料到 Notion。
- 不實作或修改 `notion-reporter` server 本身。
- 不處理專案指派自動推斷（缺 project 時由大腦詢問或先 `list_projects`）。
- 不依賴「ACP session 會自動繼承 Claude Code user MCP」作為唯一掛載手段；仍以明確傳入 `mcp_servers` 為準。
- 不解析 Claude Code 的 project／local scope MCP（僅頂層 user `mcpServers`），也不執行 `headersHelper`、不安裝 OAuth 流程。

## Decisions

### 掛載方式：沿用既有多 McpServerRef 機制

`open_session`／`resume_session`／`_start` 已接受 `mcp_servers: Sequence[McpServerRef]`。啟用時傳入 `[self._mcp, self._notion_mcp]`，不修改 `acp.py`。

替代方案：依賴 agent 環境自動載入 user MCP、只開白名單——被否決，因為大腦 cwd 是空目錄、agent 不一定是 Claude Code，且明確傳入較可測試。

### 憑證解析：Claude Code user MCP 為主、專案 config 可選覆寫

解析順序（先命中且完整者勝出）：

1. **專案覆寫**：`config.notion_reporter` 的 `url` 與 `token` 皆非空白 → 使用該值。
2. **Claude Code user MCP**：從 Claude JSON 讀取頂層 `mcpServers["notion-reporter"]`；成功則組成 `McpServerRef`。
3. 否則 → 未啟用（`None`）。

Claude JSON 路徑候選（依序，使用第一個存在且可讀的檔案；測試可注入路徑以略過檔案探索）：

1. 若環境變數 `CLAUDE_CONFIG_DIR` 已設定：`Path(CLAUDE_CONFIG_DIR).expanduser() / ".claude.json"`
2. 若 `CLAUDE_CONFIG_DIR` 已設定且其最後一節目錄名為 `.claude`：`Path(CLAUDE_CONFIG_DIR).expanduser().parent / ".claude.json"`
3. `Path.home() / ".claude.json"`

條目必須滿足：

- `type` 為 `http` 或 `streamable-http`
- `url` 經 strip 後非空
- `headers.Authorization`（header 名稱大小寫不敏感）經 strip 後可取出 Bearer token：允許前綴 `Bearer `（大小寫不敏感），其餘字串為 token 且 strip 後非空

不符合任一條件、檔案不存在、或 JSON 無法解析 → 該來源視為 unresolved，不拋錯（損壞 JSON 記一則 warning）。

stdio／僅有 `headersHelper`／僅 OAuth、無靜態 Bearer → unresolved（見 Non-Goals）。

替代方案：僅依賴專案 config——被否決（使用者拒絕重複設定）。替代方案：完全移除專案 config——被否決（CI／無 Claude Code 的部署仍需要覆寫通道）。

### 白名單範圍：僅開放 create_task 與唯讀查詢工具

啟用時白名單新增：`create_task`、`query_tasks`、`query_tasks_by_status`、`get_status_options`、`list_projects`。  
`update_task`、`get_task` 等其餘工具維持封鎖。

### 分流判斷準則寫入 `_briefing()`

僅在已啟用時加入：工作／公司情境 → `create_task`；個人提醒 → `todo_add`；無法判斷先問使用者。

## Implementation Contract

**行為：** Telegram 工作類代辦 → `notion-reporter.create_task`；個人提醒 → `todo_add`。憑證無法解析時行為與變更前一致。

**介面／資料形狀：**
- `McpServerRef(name="notion-reporter", url=..., token=...)` 明確傳入 ACP。
- 解析函式（建議名 `resolve_notion_reporter_ref`）輸入：可選的專案 `NotionReporterConfig`、可選的 Claude JSON 路徑（測試注入）；輸出：`McpServerRef | None`。
- Claude JSON 條目：頂層 `mcpServers["notion-reporter"]`，形狀如 Decision 所述。
- 白名單：`mcp__notion-reporter__{create_task,query_tasks,query_tasks_by_status,get_status_options,list_projects}`。

**失敗模式：**
- 無專案覆寫且 Claude JSON 不存在／無該 server／型別不符／缺 Authorization：回傳 `None`，啟動成功。
- Claude JSON 損壞（非法 JSON）：記錄警告、回傳 `None`，不阻擋啟動。
- MCP 連線失敗：沿用 ACP 既有錯誤處理。
- 白名單外工具：`_gate` 拒絕並寫稽核訊息。

**驗收標準：**
- 假 Claude JSON 含完整 `notion-reporter` HTTP 條目、專案未覆寫 → `mcp_servers` 長度 2、白名單含五工具、briefing 含分流文案。
- 兩者皆無 → `mcp_servers` 長度 1、白名單無 notion、briefing 無 notion 文案。
- 專案覆寫與 Claude JSON 同時存在 → 使用專案 url／token。
- 手動對話三情境（工作／個人／模糊）仍適用。

**範圍邊界（in）：** 憑證解析、明確掛載、白名單、briefing、可選專案覆寫。  
**範圍邊界（out）：** `headersHelper`、OAuth、stdio MCP、project／local scope、`todos` schema、資料遷移、`notion-reporter` server 開發。

## Risks / Trade-offs

- [大腦誤判分類] → briefing 準則＋不確定時先問。
- [讀取家目錄設定檔／token 進入行程記憶體] → 僅讀命名 server；不把完整 Claude JSON 或 token 寫入 log。
- [Claude JSON 格式演進導致解析失敗] → 失敗時降級為未啟用並記警告；專案覆寫作備援。
- [CLAUDE_CONFIG_DIR 路徑慣例歧義] → 以候選路徑＋檔案存在解析；單元測試覆蓋預設路徑與注入路徑。
- [notion-reporter 不可用時請求失敗] → 沿用 ACP／對話錯誤回報，不加額外重試。

## Open Questions

- （已決）憑證以 Claude Code user MCP 為主、專案 config 可選覆寫。
- `create_task` 是否要求 project：若 tool schema 必填，briefing 已引導 `list_projects` 或詢問使用者。
