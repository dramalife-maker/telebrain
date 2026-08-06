## Why

排程 `kind=agent` 開 ACP session 時目前不注入 telebrain 自己的 MCP，worker 看不到 `mytodo_*`／`schedule_*` 等工具。本機 spike（`scripts/spike_mcp_add_vs_replace.py`）確認：Cursor／Claude ACP 對 `mcp_servers` 是**附加（merge）**——只傳 `[telebrain]` 時，user-scope（含 Cursor 的 stdio MCP）仍在。因此 hybrid 定為：**不阻止 agent 自載自家 user scope**，並**附加 telebrain 內建 MCP**；不必再 resolve／重塞整包 user HTTP MCP。

## What Changes

- 排程 `kind=agent` 開 session 時傳入 telebrain 的 `McpServerRef`（與常駐 brain 使用的本地 MCP 同一套 url／token／name）。
- 固定 hybrid：依賴 agent 自載 user-scope；telebrain 只負責附加自己的 MCP，不做「把 user mcp.json 整包轉成 inject 清單」。
- 依 spike：傳非空 `mcp_servers=[telebrain]` 不會清掉 user-scope；空清單與省略在本機 Cursor／Claude 路徑仍可見 user MCP（不以此為理由去 resolve 使用者 HTTP）。

## Non-Goals

- 不實作 Cursor／Claude user-scope 全量 HTTP resolver（不再把 notion-reporter 等使用者 MCP 當 inject 來源）。
- 不改 Brain 既有掛載／白名單（Brain 已有 telebrain + 可選 notion-reporter）。
- 不注入 stdio 形 MCP（仍靠 agent 自載）。
- 不把 telebrain MCP 以外的 server 強塞進排程 session。

## Capabilities

### New Capabilities

- `hybrid-user-mcp`: 排程／worker session 採 hybrid——保留 agent user-scope 自載，並附加 telebrain 內建 MCP。

### Modified Capabilities

- `schedule-management`: `kind=agent` 觸發開 session 時 SHALL 把 telebrain MCP 傳入 `mcp_servers`。
- `acp-agent-profiles`: session 開啟路徑消費「telebrain inject + 不阻擋自載」的 hybrid 契約（呼叫端不解析使用者 mcp 檔）。

## Impact

- Affected specs: `hybrid-user-mcp`（新）、`schedule-management`、`acp-agent-profiles`
- Affected code:
  - Modified: `src/telebrain/scheduler.py`（`open_session` 傳入 telebrain `McpServerRef`）
  - Modified: `src/telebrain/__main__.py`（把既有 MCP 連線資訊傳入 `Scheduler`）
  - Modified: `tests/test_scheduler.py`（斷言 `open_session` 收到 telebrain）
  - Reference: `scripts/spike_mcp_add_vs_replace.py`（spike，非必提交）
