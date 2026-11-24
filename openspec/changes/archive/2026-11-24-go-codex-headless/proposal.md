## Why

codex 沒有可用的 ACP 入口（本機的 `codex --help` 沒有 `acp` 子指令，Rust 版的預設 `codex` 加空參數會啟動互動式 CLI），官方支援的非互動入口是 `codex exec --json`。app-pm 專案以同樣的方式整合 codex。Go 版要支援 codex，需要一個不同於 ACP 的後端：每則訊息啟動一次行程、解析 JSONL 事件、以 thread id 續接。

## What Changes

- 新增 `services/agent/codex/` 後端，實作既有的 `domain.Backend` 與 `domain.Session`：每次 `Prompt` 啟動一次 `codex exec --json`（續接時為 `codex exec resume <thread_id> --json`），prompt 放在最後一個 argv，stdin 立即關閉，不經 shell。
- 固定旗標：`--skip-git-repo-check`、`--dangerously-bypass-approvals-and-sandbox`；新 session 加 `-C <工作目錄>`，續接時以行程工作目錄代替 `-C`；有 model 加 `-m`，有 effort 加 `-c model_reasoning_effort=<值>`。
- JSONL 事件轉換：`thread.started` 取得 thread id；`agent_message` 的完成事件整段轉成文字事件（多段之間以空行分隔）；`reasoning` 轉成思考事件；`command_execution`、`file_change`、`mcp_tool_call`、`web_search` 轉成工具事件；`turn.completed` 結束一回合且停止原因為 `end_turn`；`turn.failed` 與串流中斷（正常結束卻沒有 `turn.completed`）回錯誤。
- MCP 注入：有 `OpenOptions.MCPServers` 時，每次啟動以 `-c mcp_servers.<名稱>.url=<網址>` 與 `-c mcp_servers.<名稱>.bearer_token_env_var=<環境變數名>` 注入，token 只放在子行程的環境變數，不出現在命令列。已在本機用 `codex mcp get` 驗證這組覆寫會被識別為 streamable HTTP 且帶 bearer token。
- 權限：一律 bypass，程式無法逐個工具允許或拒絕；`OpenOptions.Gate` 不適用於 codex。這個安全取捨記錄在規格中。
- session id 延後取得：`Open` 時還沒有 thread id，第一回合結束後才有。大腦在每回合結束後若發現 session id 改變就重新寫入紀錄；紀錄的 session id 為空時不嘗試續接。
- 在註冊表登記 `codex`，並把 `domain/settings` 的 codex 預設維持為 `codex` 加空參數。
- 取消時終止整棵行程樹（沿用 `go-agent-registry` 的終止方式），不清除已存的 thread id。

## Non-Goals

- 不用 ACP 或 `codex app-server` 長連線；不做行程池或預熱。
- 不解析 `usage`、不做 token 級的串流增量（codex 的回覆是整段到達）。
- 不提供逐工具的權限裁決。
- 不新增契約測試；真實 codex 的檢查列為手動冒煙清單。
- 不處理超長 prompt 超過 Windows 命令列上限的情況（列為已知限制）。

## Capabilities

### New Capabilities

- `go-codex-backend`: Go 版 codex 後端的啟動方式、JSONL 事件轉換、session 續接、MCP 注入、權限取捨與取消行為。

### Modified Capabilities

(無。)

## Impact

- 後端程式：`services/agent/codex/`（新增）、`services/agent/registry.go`（登記 codex）
- 大腦：`services/brain/`（回合結束後更新 session id、空 id 不續接）、`application/session/command/upsert_session.go`（允許寫入空的 session id）
- 設定領域：`domain/settings` 的 codex 預設不變，補測試
- 測試：假 `codex` 可執行檔（測試二進位自我重新執行）、後端與事件轉換測試
- 文件：`AGENTS.md`
- 相依：需先完成 `go-sessions-schema` 與 `go-agent-registry`
