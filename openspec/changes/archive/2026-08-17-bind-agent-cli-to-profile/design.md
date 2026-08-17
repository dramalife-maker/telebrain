## Context

桌面 Agent 列目前要填名稱、命令、參數、模型、Effort、啟用、Profile、擅長。執行時 `AcpBackend` 用 `command`／`args` spawn，`profile` 管 ACP 協定差異。兩者可任意組合，所以可以選 kiro profile 卻填 `claude`。一般使用者不知道各 CLI 的正確指令；進階使用者若手寫 YAML 仍可能要覆寫路徑。

`AgentConfig.command` 目前必填。現有檔（含 `config.example.yaml`）都顯式寫了 command／args。同一 profile 已可有多個具名 agent（例如兩筆 kiro）。

## Goals / Non-Goals

**Goals:**

- 每個已知 profile 有一份預設 command 與 base args
- YAML 省略 command／args 時用該預設；顯式值仍覆蓋
- 桌面 Agent 列不顯示命令／參數；使用者只選 CLI profile
- 同一 profile 仍可建多個具名 agent
- 既有含 command／args 的 YAML 不需遷移即可啟動

**Non-Goals:**

- 不在桌面提供自訂 command／args 後門
- 不新增沒有 profile 的 CLI（gemini、antigravity）
- 不改 ACP 協定行為、auth、mode、resume
- 不改大腦 Agent 文字欄（`brain.agent` 仍是 catalog 名稱）
- 不在桌面儲存後保留 YAML 裡的自訂 command 覆寫（UI 沒有該欄位）

## Decisions

### Profile 預設值掛在 AgentProfileName

`AgentProfileName` 提供 `default_command` 與 `default_args`：

| profile | command | args |
| --- | --- | --- |
| claude-code | claude-agent-acp | [] |
| cursor | agent | ["acp"] |
| kiro | kiro-cli | ["acp"] |
| codex | codex | [] |

放在 config 層 enum，不放進 `AgentProfile` trait。trait 繼續只管協定差異與 skip-permission spawn 旗標。Config 載入早於 backend，且 `config` 模組不該反向依賴 `agents::profiles`。

替代：把預設值放進各 profile 的 trait 方法。否決，因為會讓 `AgentConfig` 解析依賴 ACP profile 物件。

Windows 的 `resolve_command`（補 `.cmd`／`.exe`）仍套在解析後的 command 字串上。

### command 與 args 在 YAML 改為可選

`AgentConfig.command` 改為可省略（空字串或缺欄皆視為省略）。`args` 維持預設空 vec。新增 `effective_command`／`effective_args`：省略時回 profile 預設；有顯式 command 時用顯式值；顯式 command 搭配缺 args 時 args 仍用 profile 預設（避免 cursor／kiro 只寫 command 卻丢掉 `acp`）。若 YAML 寫了 `args:`（含空陣列），則用寫入值、不再套用 profile 預設 args。

序列化：桌面儲存時寫出該 profile 的預設 command／args（與現況檔案形狀相容，回退容易）。載入仍接受省略。顯式覆寫只存在於手改 YAML、且尚未從桌面再儲存時。

替代：從 schema 刪除 command／args。否決，進階使用者需要覆寫路徑（`kiro-cli.exe`、完整路徑）。

### 桌面 Agent 列隱藏命令與參數

`addAgentRow` 拿掉命令／參數輸入。`collectAgents` 不送這兩欄。儲存後由 config 層用 profile 預設補齊。Profile 下拉仍是 claude-code／cursor／kiro／codex。名稱、模型、Effort、啟用、擅長保留。

新增列時 profile 預設 claude-code，與現況相同。

### 同一 profile 可有多個具名 agent

Catalog key（名稱）與 CLI profile 分開。`kiro` 與 `crm-devops` 都可 `profile: kiro`，只是 good_at／model 不同。

### 沒有 profile 就不能從桌面加 CLI

桌面只能選四個已知 profile。註解裡的 gemini 範例若保留，必須標成尚未支援、不能從桌面加入。

## Implementation Contract

**Behavior:** 操作者在 Agent 列選 CLI profile 後，spawn 使用該 profile 的預設 command 與 base args。YAML 省略那兩欄時行為相同。YAML 顯式寫了 command（以及可選的 args）時，spawn 用覆寫值。

**Interface / data shape:**

- `AgentProfileName::default_command() -> &'static str`
- `AgentProfileName::default_args() -> &'static [&'static str]`
- `AgentConfig::effective_command() -> &str`
- `AgentConfig::effective_args() -> Vec<String>`（或等價，回傳擁有／借用的 argv）
- 建構 `AcpBackend` 時改傳 `effective_*`，不是 raw 欄位
- 桌面 Agent 列 HTML 不含「命令」「參數」標籤；含 Profile `<select>`
- JSON／YAML agent 物件：`command`、`args` 可缺

**Failure modes:** 解析後 command 仍為空（不應發生，因為 profile 必有預設）則維持現有 spawn 失敗。未知 profile 名稱仍在設定載入／`get_profile` 失敗。桌面儲存會丟掉先前手寫的 command 覆寫，不另外警告。

**Acceptance criteria:**

- config 測試：只有 `profile: kiro`、無 command／args 的 agent，`effective_command` 為 `kiro-cli`、`effective_args` 含 `acp`
- config 測試：顯式 `command: kiro-cli.exe` 時 effective command 為該字串
- `PAGE_HTML` 斷言 Agent 列模板無「命令」「參數」，有 profile 選項
- settings 儲存測試：POST 的 agent 無 command 時寫出的檔仍能載入並 spawn 用預設
- 既有最小 YAML（`command: claude`）仍能解析

**In scope:** 桌面 Agent 表單、`AgentConfig` 可選欄位與 effective 解析、profile 預設表、README／`config.example.yaml` 改以 profile 為準。

**Out of scope:** 自訂 CLI UI、新 profile、`brain.agent` 改成下拉、改 ACP 協定。

## Risks / Trade-offs

- [Risk] 桌面儲存蓋掉 YAML 自訂 command → 不在 UI 提供覆寫；文件說明進階覆寫僅手改 YAML 且不要再從桌面存檔
- [Risk] cursor／kiro 省略 args 時丢掉 `acp` → 省略 args 時改用 profile 預設 args，而不是空 vec
- [Risk] 預設 command 與本機實際 binary 名稱不符 → 沿用 `resolve_command`；進階使用者仍可用 YAML 覆寫

## Migration Plan

既有 YAML 不用改。新寫或桌面儲存的檔可省略 command／args。回退：還原程式後，省略 command 的檔會因必填欄位載入失敗；若需回退，先確保檔內仍有 command，或桌面儲存時選擇寫出預設值。

為降低回退風險：桌面第一次實作可選擇把預設 command／args 寫進檔（與現況檔案形狀相容）。若寫出預設，回退零成本。**採用寫出預設值**：`collectAgents` 不讓使用者編輯，但儲存時由後端或前端填入 profile 預設，YAML 仍含 command／args。載入時 effective 解析仍支援省略（給手寫精簡 YAML 用）。

## Open Questions

（無）
