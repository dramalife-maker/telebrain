## Problem

2026-11-09 07:00 與 09:20 兩個 cursor agent 排程（「今日新聞」、「每日晨報」）都記錄 `failed：agent 沒有呼叫 send_message`。cursor session 紀錄中每個工具呼叫（Shell、Read、MCP、子代理）都回 `Hook blocked with message: --: eval: line 1: syntax error near unexpected token '('`，共 90 次；2026-11-06 的同排程為 0 次。

## Root Cause

cursor-agent 把 `~/.cursor/hooks.json` 的 hook 指令包成 PowerShell 腳本，再交給 shell 執行器；執行器的 shell 取 `process.env.SHELL`，且環境有 `MSYSTEM` 或 `SHELL` 含 `bash` 時判定為 Git Bash。telebrain 在 psmux 中執行，psmux 伺服器從 Git Bash 啟動，pane 雖是 pwsh 仍繼承 `MSYSTEM=MINGW64`、`SHELL=C:\Program Files\Git\bin\bash.exe`、`EXEPATH=C:\Program Files\Git\bin`（2026-11-09 19:54 在 pane 內實測），這些變數經 telebrain → `acp_shim` 傳給 agent CLI，PowerShell 腳本被 bash 解析而失敗，hook 失敗即擋下工具。

已於 2026-11-09 19:55 在 pane 內清除三個變數後重啟作為暫時處置；任何從 Git Bash 衍生的啟動方式都會再觸發。

## Proposed Solution

Windows 上 `acp_shim` 啟動 agent CLI 前，從子程序環境移除 `MSYSTEM`、`EXEPATH` 與 `SHELL`，讓所有 ACP agent 在與 Tauri 桌面版相同的 Windows 環境下執行，不論 telebrain 從哪個 shell 啟動。其他環境變數原樣傳遞；非 Windows 不變。

## Non-Goals (optional)

- 不修改 `~/.cursor/hooks.json` 或 Orca 的 hook。
- 不改 `list_models` 等短命探測呼叫（`no_window_command`），它們不執行 agent 工具與 hook。
- 不在 telebrain 主行程清除自身環境變數。
- 不依 agent profile 區分：所有經 `acp_shim` 的 agent 一律移除。

## Success Criteria

- 以 `MSYSTEM`、`EXEPATH`、`SHELL` 已設定的環境執行 `acp_shim`，它啟動的子程序讀不到這三個變數，其他變數（例如自訂的 `TELEBRAIN_SHIM_PROBE`）仍在；由 `tests/acp_shim_env.rs` 驗證。
- 既有 `tests/acp_shim_job.rs`、`tests/acp_shim_stderr_log.rs` 與 `cargo test` 全數通過。
- 在帶有 Git Bash 變數的 pane 中重啟 telebrain 後，對一個 cursor agent 排程執行一次「立即執行」，cursor session 紀錄中沒有 `Hook blocked`，排程 `last_result` 為 `ok`。

## Impact

- Affected specs: `acp-process-supervision`
- Affected code:
  - Modified: src/bin/acp_shim.rs
  - New: tests/acp_shim_env.rs
