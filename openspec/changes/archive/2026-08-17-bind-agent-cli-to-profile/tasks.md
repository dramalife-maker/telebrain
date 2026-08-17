## 1. Config：profile 預設與可選 command／args

- [x] 1.1 寫失敗測試：agent 只寫 `profile: kiro`、省略 `command` 與 `args` 時，`effective_command` 為 `kiro-cli` 且 `effective_args` 為 `["acp"]`（Requirement「Profile owns default command and base args」；Decision「command 與 args 在 YAML 改為可選」）。驗證：`cargo test` 該測試失敗。
- [x] 1.2 寫失敗測試：`profile: kiro` 加顯式 `command: kiro-cli.exe` 時 effective command 為該字串、省略的 args 仍為 `["acp"]`；`profile: cursor` 寫 `args: []` 時 effective args 為空、不套用 `["acp"]`。驗證：`cargo test` 該測試失敗。
- [x] 1.3 在 `AgentProfileName` 實作 `default_command`／`default_args`（Decision「Profile 預設值掛在 AgentProfileName」），`AgentConfig.command` 可省略，並提供 `effective_command`／`effective_args`。驗證：1.1、1.2 通過；既有最小 YAML（`command: claude`）仍能解析。

## 2. Spawn 改走 effective 值

- [x] 2.1 建立 ACP backend 時改傳 `effective_command`／`effective_args`，讓省略 command 的 kiro／cursor agent 仍能當 enabled worker（Requirement「Kiro CLI can be configured as an enabled worker」「Cursor CLI can be configured as an enabled worker」）。驗證：`cargo test` 涵蓋省略欄位的 kiro／cursor 設定可得到對應 command／args；既有帶顯式 command 的測試仍通過。

## 3. 桌面 Agent 列只選 CLI profile

- [x] 3.1 寫失敗測試：`PAGE_HTML` 的 Agent 列模板含 profile `<select>`（claude-code／cursor／kiro／codex），且不含「命令」「參數」標籤（Requirement「Agent catalog selects CLI profile instead of command and args」；Decision「桌面 Agent 列隱藏命令與參數」「沒有 profile 就不能從桌面加 CLI」）。驗證：`cargo test page_html` 或新增斷言失敗。
- [x] 3.2 寫失敗測試：儲存一筆名稱 `crm-devops`、profile `kiro`、未填 command 的列時，寫出的 config 含 `profile: kiro`、`command: kiro-cli`、args 含 `acp`；同一 profile 兩筆不同名稱都保留（Decision「同一 profile 可有多個具名 agent」）。驗證：settings 儲存測試失敗。
- [x] 3.3 桌面 Agent 列拿掉命令／參數輸入；收集／儲存時寫入該 profile 預設 command 與 base args。驗證：3.1、3.2 通過。

## 4. 文件

- [x] 4.1 `config.example.yaml` 與 README 的 kiro／cursor 範例以 `profile` 為準；若仍寫 command／args 則須符合該 profile 預設（Requirement「Documentation states Kiro worker prerequisites and limits」「Documentation states Cursor worker prerequisites and limits」）。驗證：人工檢查兩份文件的範例含 `profile: kiro`／`profile: cursor`。
