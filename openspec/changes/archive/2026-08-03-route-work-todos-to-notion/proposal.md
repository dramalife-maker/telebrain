## Why

目前 telebrain 的 `todos` 表（`src/telebrain/db/schema.sql`）沒有任何分類欄位，個人提醒與公司/工作事務混在同一份清單裡。使用者希望工作類代辦改記錄到公司使用的 Notion（透過既有的 `notion-reporter` MCP server 的 `create_task`），讓 telebrain 自己的 todo 表只保留個人提醒用途。

使用者已在 Claude Code 以 user scope 掛好 `notion-reporter`（`~/.claude.json` 頂層 `mcpServers`），不應再被迫於 telebrain 專案 `config.yaml` 重複填入同一組 URL／Token。

## What Changes

- 在大腦（`src/telebrain/brain.py`）啟動 ACP session 時，額外掛載 `notion-reporter` 這個外部 MCP server，沿用 `src/telebrain/agents/acp.py` 既有支援多個 `McpServerRef` 的機制（`mcp_servers` 參數），不需新增底層串接邏輯。
- **憑證來源**：優先從 Claude Code user scope（`~/.claude.json` 頂層 `mcpServers.notion-reporter`，或 `CLAUDE_CONFIG_DIR` 重定位後的同等路徑）解析 HTTP URL 與 Bearer token，組成 `McpServerRef` 明確傳入 ACP。專案 `config.yaml` 的 `notion_reporter` 區塊保留為可選覆寫，未填時不影響啟動。
- 更新 `brain.py` 的工具白名單，加入 `notion-reporter` 的 `create_task`（工作代辦寫入）以及必要的唯讀查詢工具（`query_tasks`、`query_tasks_by_status`、`get_status_options`、`list_projects`）。
- 更新 `_briefing()` 的提示文案，明確告知大腦分流準則：**工作/公司事務 → 呼叫 `notion-reporter` 的 `create_task`；個人提醒 → 沿用既有 `todo_add`**，由大腦依語意自行判斷，不要求使用者手動下指令或加標籤。
- 不修改 `todos` 資料表 schema，不新增分類欄位或新的 slash command。

## Non-Goals (optional)

（見 design.md Goals / Non-Goals）

## Capabilities

### New Capabilities

- `work-todo-routing`: 定義大腦如何依語意將工作類代辦分流到 `notion-reporter` 的 `create_task`，個人提醒則沿用既有 telebrain `todo_add`，並涵蓋 `notion-reporter` MCP server 的憑證解析、掛載與白名單設定。

### Modified Capabilities

(none)

## Impact

- Affected specs: `work-todo-routing`（新增）
- Affected code:
  - Modified: `src/telebrain/brain.py`（白名單、`_briefing()` 文案、掛載第二個 `McpServerRef`）
  - Modified: `src/telebrain/__main__.py`（啟動時解析並注入 `notion_mcp`）
  - Modified: `src/telebrain/config.py`／`config.example.yaml`（可選專案覆寫；註解標明以 Claude Code user MCP 為主）
  - New: Claude Code user MCP 憑證解析模組（讀取 `~/.claude.json`／`CLAUDE_CONFIG_DIR` 下的 `mcpServers.notion-reporter`）
  - Unchanged: `src/telebrain/agents/acp.py` 既有多 `McpServerRef` 機制
