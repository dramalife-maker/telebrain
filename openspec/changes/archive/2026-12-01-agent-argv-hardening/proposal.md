## Why

2026-12-01 五號實測：`proc.ResolveCommand` 優先選 `.cmd`（npm 全域安裝的 codex、kiro 都是），經 cmd.exe 執行時 Go 不跳脫參數（BatBadBut）。codex 的 `-m`、`-c model_reasoning_effort=…`，kiro 的 `--model`、`--effort` 直接放進命令列；`model="x&echo>injected"` 時指令真的執行。

模型名稱的來源不只操作者：大腦可用 MCP `schedule_add`、`schedule_edit`、`followup_add` 填 `agent_model`（只 TrimSpace），排程與 followup 執行時帶進命令列。大腦被提示注入時，就能繞過權限閘門在本機執行指令。這在今天的改動之前就存在。

codex 的 `-C <專案路徑>` 有同樣風險（讀碼推論，未實測）。prompt 已由 `codex-untrusted-sandbox` 1.5 改走 stdin。

## What Changes

- 啟動層一道總閘：`proc` 解析出的執行檔是 `.cmd`／`.bat` 時，每個參數都必須只含安全字元，有任何一個不符就拒絕啟動並回錯誤（fail-closed），不經 cmd.exe 執行。
- 模型名稱與 effort 的輸入檢查：只收英數與 `. _ : / - [ ]`（長度上限 128），不合就拒絕。適用設定 API 存 agent、MCP `schedule_add`／`schedule_edit`／`followup_add`、控制台排程表單。既有資料不合時，執行當下由總閘拒絕並照該作業原本的方式記錄失敗。
- codex 拿掉 `-C`，只靠行程的工作目錄（`command.Dir`）；先確認 codex 在沒有 `-C` 時以行程工作目錄為準。

## Non-Goals

- 改用 `.exe` 直接啟動 node 腳本、或自行實作 cmd.exe 跳脫。
- 改 Provider 基本參數的編輯方式（由總閘涵蓋）。

## Impact

- 影響規格：`go-agent-backends`。
- 影響程式：`services/proc`（或 `ResolveCommand` 所在處）、`services/agent/codex`、`services/agent/acp`（kiro）、`services/mcp`（排程與 followup 工具）、設定 API、`views/` 排程表單錯誤訊息、測試。
