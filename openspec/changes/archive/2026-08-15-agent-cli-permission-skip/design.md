## Context

telebrain 以 ACP spawn 各家 CLI（`claude-agent-acp`、`agent acp`、`kiro-cli acp`、codex）。`/bypass` 與排程的 bypass 只影響 `PermissionGate`／`permissions.decide()`。Agent 行程若未帶跳過授權旗標，仍會在 CLI／ACP 端擋工具與 MCP。產品對照（其他 gateway）已確認各家旗標；telebrain 目前沒有 antigravity profile。

## Goals / Non-Goals

**Goals:**

- 四個既有 profile 在 spawn 時注入正確跳過授權 argv
- Claude／Cursor 隨 session 的 skip 旗標（全域 bypass 或排程固定 true）
- Codex／Kiro 一律注入（不看 bypass）
- 與既有 PermissionGate bypass 並存；schedule-management 所稱 bypass-permission execution arguments 由此落地

**Non-Goals:**

- 不新增 antigravity／gemini profile
- 不因 `/bypass` 切換而強制重啟已開 session（既有行程仍靠 PermissionGate）
- 不改 SessionMode（ask／plan）語意；不把 bypass 做成第三種 mode
- 不改 MCP allowlist、專案 writable DENY 規則
- 不把旗標寫進使用者 `config.yaml` 的固定 args（由 runtime 注入，避免與 bypass off 衝突）

## Decisions

### Profile 擁有跳過授權 argv

在 `AgentProfile::spawn_args`（或等價輔助）依 `skip_agent_permissions: bool` 與 profile 規則追加旗標。`AcpBackend::start` 把 `OpenSessionOptions.skip_agent_permissions` 傳入。base config args 已含相同旗標時不重複追加。

對照表：

| Profile | 條件 | argv |
|---------|------|------|
| `claude-code` | skip true | `--permission-mode` `bypassPermissions` |
| `cursor` | skip true | `--force`（插在 command 後、base args 前 → `agent --force acp`） |
| `kiro` | 一律 | `--trust-all-tools`（接在 base 後 → `kiro-cli acp --trust-all-tools`） |
| `codex` | 一律 | `--yolo`（接在 base 後） |

### OpenSessionOptions.skip_agent_permissions

- brain／worker 開 session：`(bypass_source)()`
- 排程 `kind=agent`：固定 `true`
- resume 與 open 同一套 opts

### Bypass 切換與已開 session

`/bypass on|off` 仍即時影響 PermissionGate。CLI 旗標只在下次 spawn／resume 生效。關閉 bypass 後若舊行程仍帶 `--force`，使用者需 `/reset` 或等 TTL 換新 session；design 接受此落差，不自動殺行程。

### 與 PermissionGate 的關係

- skip CLI 旗標：減少／消除 agent 端 permission ask
- PermissionGate：若 ask 仍進來，bypass 時非 MCP 仍自動 ALLOW；MCP kind 規則不變
- DENY（未註冊路徑、唯讀專案等）仍生效

## Implementation Contract

**行為**

- bypass on 或排程 agent：Claude／Cursor 新 session argv 含上表旗標
- bypass off：Claude／Cursor 不含該旗標；Codex／Kiro 仍含
- 單元：各 profile `spawn_args` 對照表；重複旗標不雙寫
- 整合：brain／scheduler 開 session 時 `skip_agent_permissions` 正確

**介面**

- `OpenSessionOptions.skip_agent_permissions: bool`
- `AgentProfile::spawn_args(..., skip_agent_permissions: bool)`

**失敗模式**

- 未知 profile 仍在 `get_profile` 失敗（不變）
- 錯誤旗標導致 agent 起不來：屬設定／CLI 版本問題，log spawn 完整 command 已有

**驗收方式**

- profile 單元測試鎖對照表
- acp／brain／scheduler 測試或斷言 opts／argv 含預期片段
- 手動：Cursor worker + bypass on，MCP／工具不再卡在 Cursor 端授權

**範圍邊界**

- In：四 profile、opts 配線、測試
- Out：antigravity、UI 權限模式、改 config.example 預設 args

## Risks / Trade-offs

- [風險] Cursor `--force` 位置若 CLI 只認 subcommand 後 → 單元鎖 `agent --force acp`；若實機失敗再改插入點
- [風險] Codex／Kiro 一律跳過 → 與產品對照一致；telebrain DENY 仍擋 PermissionGate 有收到的 ask
- [風險] bypass off 後舊 `--force` session → 需 reset；README 可補一句（實作任務可含簡短 README）

## Migration Plan

無 schema。回退：拿掉 opts 欄位與 profile 注入。

## Open Questions

（無）
