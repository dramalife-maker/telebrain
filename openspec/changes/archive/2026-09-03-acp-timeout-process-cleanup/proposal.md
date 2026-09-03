## Why

ACP agent 呼叫（cursor-agent、kiro-cli 等）目前沒有任何 timeout 保護：初始化握手（`ready_rx`）與單次 prompt 執行都會無限期等待。2026-09-02～09-03 連續發生兩起卡死事故：cursor-agent 卡了超過 8 小時完全沒被偵測到，kiro-cli 逾時後底層 process 仍殘留、需要人工手動 kill。兩次都必須人工介入才能恢復，且 Windows 上 CLI 透過 `.cmd` wrapper 或自行衍生子行程，`Child::kill()` 殺不到整棵 process tree，人工排查時還曾誤殺到正在服務中的其他 session。

## What Changes

- 新增 Windows-only Job Object wrapper binary：`#[cfg(windows)]` 下，spawn ACP CLI 前先建立具 `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` 的 Job Object、把 wrapper 自己加入、再用 `Stdio::inherit()` 透通轉發 stdin/stdout/stderr spawn 真正的 CLI；讓既有的 `Child::kill()` 在殺掉 wrapper 時，經由 Job handle 自動關閉連坐清掉整棵 process tree（含 `.cmd` 產生的 `cmd.exe` 層與 CLI 自己開的子行程）。Unix 維持原本的 process-group kill,不受影響。
- 初始化握手加上 60 秒 timeout：`acp.rs` 等待 `ready_rx` 的地方改用 `tokio::time::timeout`,逾時視為 `AgentError::Timeout`。
- 單次 prompt 執行加上 10 分鐘 timeout：`Command::Prompt` 的 `block_task().await` 改用 `tokio::time::timeout`,逾時同樣視為 `AgentError::Timeout`。
- 逾時（兩段任一觸發）一律主動終止底層 process（透過上述 Job Object wrapper 機制),不留殘留 process。
- `AgentError` 新增 `Timeout` variant,排程執行逾時走現有 `report_failure` 失敗回報路徑,行為與其他執行失敗一致。
- `schedule_execute` MCP tool 手動觸發逾時時,回傳明確錯誤訊息（含已逾時秒數、已清理 process 字樣),取代目前呼叫端自行臆測「系統可能比較忙碌」的情況。
- 逾時後**不**自動重試,結束流程,交由下次排程週期或使用者手動決定是否重試。

## Non-Goals

- 不 fork 或對外部 crate `agent-client-protocol` 送 PR——所有修正只在 telebrain 自己的 repo 內完成。
- 不實作自動重試機制（逾時視為單純失敗）。
- 不處理 Unix 平台的 process-tree 清理（crate 既有的 process-group kill 已足夠,本次只補 Windows 缺口）。
- 不調整逾時秒數以外的排程重試／退避策略（例如 cron 下次觸發時間的計算邏輯維持不變）。

## Capabilities

### New Capabilities

- `acp-process-supervision`：ACP agent 呼叫的 timeout 保護（初始化握手、單次 prompt 執行）與 Windows process-tree 終止機制（Job Object wrapper）。

### Modified Capabilities

- `schedule-management`：排程執行逾時時的失敗回報與錯誤訊息內容（`AgentError::Timeout`、`schedule_execute` 逾時回傳訊息格式）。

## Impact

- Affected specs: `acp-process-supervision`（新增）、`schedule-management`（修改)
- Affected code:
  - New: src/agents/acp_supervisor.rs, src/bin/acp_shim.rs
  - Modified: src/agents/acp.rs, src/agents/base.rs, src/scheduler.rs, src/mcp/tools.rs, Cargo.toml
