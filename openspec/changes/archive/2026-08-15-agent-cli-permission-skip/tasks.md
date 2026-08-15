## 1. Profile spawn 對照表

- [x] 1.1 擴充 `AgentProfile::spawn_args`（或等價）接受 `skip_agent_permissions`；Claude Code 在 true 時加入 `--permission-mode` `bypassPermissions`，false 時不加（design「Profile 擁有跳過授權 argv」；requirement「Profile owns agent CLI skip-permission spawn args」「Bypass spawns agent CLI with profile skip-permission flags」）。驗證：claude_code profile 單元測試。
- [x] 1.2 Cursor 在 skip true 時於 command 後、base 前插入 `--force`（`agent --force acp`）；false 不加。驗證：cursor profile 單元測試。
- [x] 1.3 Kiro 一律在 base 後追加 `--trust-all-tools`（含 skip false）。驗證：kiro profile 單元測試。
- [x] 1.4 Codex 一律追加 `--yolo`（含 skip false）。驗證：codex profile 單元測試。
- [x] 1.5 base args 已含相同旗標 token 時不重複追加（「Duplicate flags are not appended twice」）。驗證：至少一個 profile 的重複案例單元測試。

## 2. Session 配線

- [x] 2.1 `OpenSessionOptions` 增加 `skip_agent_permissions`；`AcpBackend::start` 傳入 profile `spawn_args`（design「OpenSessionOptions.skip_agent_permissions」）。驗證：編譯通過；既有 mock open 處補欄位。
- [x] 2.2 brain／worker 開／resume session 時設 `skip_agent_permissions = (bypass_source)()`。驗證：brain 測試或斷言 bypass on／off 時 opts 正確。
- [x] 2.3 排程 `kind=agent` 開 session 時固定 `skip_agent_permissions = true`（「Agent schedule opens sessions with skip enabled」）。驗證：scheduler 測試斷言 opts。
- [x] 2.4 確認 PermissionGate／`permissions.decide()` 的 bypass 與 DENY 行為不變（design「與 PermissionGate 的關係」）：CLI skip 與 Gate 並存，不改 MCP kind allowlist。驗證：既有 `permissions`／brain gate bypass 測試仍過。

## 3. 文件

- [x] 3.1 README「全域 bypass」補一句：CLI 跳過旗標在下次開／resume session 生效；bypass off 後若需拿掉 agent 端旗標請 `/reset`（design「Bypass 切換與已開 session」）。驗證：內容審查該段。
