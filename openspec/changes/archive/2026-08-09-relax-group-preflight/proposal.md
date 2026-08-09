## Why

`chat.group_id` 開機 `preflight` 目前硬性要求該 chat 為已開 Topics 的 forum，否則拒絕啟動。當 operator 把 `group_id` 設成私聊（或未開 Topics 的 chat）並搭配 `home_thread_id` 當主場時，MCP／Telegram 已就緒仍會因 preflight 整支掛掉。

## What Changes

- 非 forum 的 `group_id`：preflight **通過**並記錄警告（`/task` 無法在此開 topic），不阻擋啟動。
- 已是 forum 的 `group_id`：維持現有硬檢查（管理員 + Manage Topics）。
- 更新 README／example 說明 `group_id` 可為非 forum，但 `/task` 仍需要 forum。

## Capabilities

### New Capabilities

- `group-id-preflight`: `group_id` 開機 preflight 對 forum／非 forum 的契約

### Modified Capabilities

- （無既有 capability 以 requirement 名義鎖定此行為；行為原先僅在 README／程式註解）

## Impact

- Affected specs: `group-id-preflight`（新）
- Affected code:
  - Modified: `src/chat/telegram.rs`, `README.md`, `config.example.yaml`
  - New: （無）
  - Removed: （無）

