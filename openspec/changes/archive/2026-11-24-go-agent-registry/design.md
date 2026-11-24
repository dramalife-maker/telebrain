## Context

目前 Go 版的 agent 相關程式集中在 `services/agent`：

- `ProfileFor(name)` 以 if 判斷回傳 `ClaudeCodeProfile`，其餘名稱回「尚未支援」。
- `Profile` 介面只有資料型的方法：`Name`、`SpawnArgs`、`ModeID`、`ResumeMethod`、`DefaultCommand`、`DefaultArgs`。
- ACP 後端的 `handshake` 依序做 `initialize`、`session/new` 或 `ResumeMethod()` 指定的方法、`session/set_mode`（用 `ModeID`）、再以 config option 設定 `model` 與 `effort`。連線後的動作寫死在握手裡，沒有 authenticate，也沒辦法用 config option 取代 `session/set_mode`。
- 預設指令與參數有兩份：`domain/settings.ProfileDefaults`（儲存設定時會把預設寫進資料庫）與各 Profile 的 `DefaultCommand`／`DefaultArgs`。
- 行程啟動只做「不開視窗」（`hideWindow`）；`Close` 在寬限逾時後呼叫 `Process.Kill`，握手失敗時呼叫 `kill`，兩者都只終止主行程。
- 測試用的假 ACP agent 是以測試二進位自己重新執行實作的（`fake_agent_test.go`），可記錄收到的請求。

Rust 版的 cursor、agy 行為（`src/agents/profiles/`）：cursor 在 bypass 時把 `--force` 放在參數最前面、連線後送 `authenticate("cursor_login")`、mode id 為 `agent`、resume 用 `session/load`；agy 在 bypass 時附加 `--dangerously-skip-permissions`、mode id 為 `agent`、resume 用 `session/load`、model 與 effort 用 config option。codex 在 Rust 是 ACP profile，但 Go 版已決定改走 headless，由 `go-codex-headless` 處理。

參考 app-pm 專案的拆法：每個 agent 一個套件、用名字取得實作；其殺行程使用 `taskkill /F /T`，啟動時設 `CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW`。

## Goals / Non-Goals

**Goals:**

- 新增 agent 只需新增一個檔案與註冊表的一行，上層（resolver、brain）不判斷 agent 名稱。
- cursor 與 agy 能以 ACP 當大腦或工作者，行為與 Rust 版對應 profile 一致（agy 預設指令除外）。
- 預設指令與參數只有一個來源。
- Windows 與非 Windows 都能終止整棵 agent 行程樹。

**Non-Goals:**

- 不新增非 ACP 後端與 codex、不搬 kiro。
- 不做模型清單與 `agent_models` 重整。
- 不改既有 claude-code 的行為、API、資料庫與契約測試。
- 不為 cursor 或 agy 新增契約測試；真實 CLI 的檢查列為手動冒煙清單。

## Decisions

### 註冊表登記後端建構函式而非 init 自註冊

`services/agent/registry.go` 明列所有支援的 profile：名稱對應一個建構函式 `func(command string, args []string) domain.Backend`。`Resolver` 以名稱查表，查不到就回「尚未支援」的錯誤。替代方案：每個檔案用 `init()` 自行註冊（app-pm 的做法）——放棄，因為有隱含副作用、必須 import 才會登記、測試容易漏；在 `backend.go` 裡判斷 profile 名稱——放棄，等於把 Rust 的 if 判斷搬過來。新增 agent 要改註冊表一行，成本可接受，也符合這個專案用 Wire 明確組裝的風格。

### ACP 後端與 Profile 搬進 acp 套件

現有的 `Backend`、`connection`、`Profile` 與三個 agent 的 Profile 檔案放進 `services/agent/acp/`，`services/agent` 只留 `Resolver` 與註冊表。這一步先做成純搬移（行為不變、測試全綠），再改介面。替代方案：全部留在 `services/agent`——放棄，之後 codex 的後端套件會與 ACP 檔案混在同一層，不易看出分界。

### Profile 擴成行為方法並以小 RPC 介面對 agent 說話

`Profile` 介面改為：`Name`、`SpawnArgs(base, mode)`、`Authenticate(ctx, rpc)`、`ApplyMode(ctx, rpc, sessionID, mode)`、`Resume(ctx, rpc, sessionID, params)`、`ApplyModelEffort(ctx, rpc, sessionID, model, effort)`。`rpc` 是只有「呼叫方法並取得結果」的小介面，後端的連線實作它，測試用假實作。握手固定順序：`initialize` → `Authenticate` → 開新或 `Resume` → `ApplyMode` → `ApplyModelEffort`。預設行為（沒有 authenticate、用 `session/set_mode`、用 config option 設 model 與 effort）以共用的小函式提供，各 Profile 只覆寫與預設不同的部分。替代方案：Profile 直接拿到 `connection`——放棄，無法不啟動行程就測試。

### 預設指令與參數只留 domain/settings 的 ProfileDefaults

`Profile` 介面不再有 `DefaultCommand`／`DefaultArgs`；`Resolver` 在設定的指令或參數為空時使用 `settingsdomain.ProfileDefaults`。理由：儲存設定時會把預設寫進資料庫，domain 層不能依賴 services 層，所以來源只能放在 domain。agy 的預設改為 `agy` 加 `acp`（本機驗證 `agy acp` 是存在的子指令、`agy-acp` 不存在）。

### 每個 agent 一個檔案

`services/agent/acp/` 下 `claude_code.go`、`cursor.go`、`agy.go` 各實作一個 Profile，彼此不 import。差異只留在各自檔案：cursor 的 `--force` 置前與去重、`authenticate("cursor_login")`、mode id `agent`、`session/load`；agy 的 `--dangerously-skip-permissions` 附加、mode id `agent`、`session/load`；claude-code 維持現狀。

### 以行程群組啟動並終止整棵行程樹

`process_windows.go` 以 `CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW` 啟動，強制結束用 `taskkill /F /T /PID <pid>`；`process_other.go` 設定獨立行程群組（`Setpgid`），強制結束對群組送 `SIGKILL`。`Close` 的寬限逾時後與握手失敗的 `kill` 都呼叫同一個終止函式。替代方案：只殺主行程（現狀）——放棄，agent 的子行程（例如 npm 啟動的 node）會殘留。

## Implementation Contract

**Behavior**

- 使用者看到的行為：設定 cursor 或 agy 的 agent 後可以當大腦或工作者使用；claude-code 行為不變；codex 與 kiro 被選用時回「尚未支援」。
- agent 行程結束時不留下子行程，Windows 上不彈出視窗。

**Interface / data shape**

- `registry`：以 `settingsdomain.ProfileName` 為鍵，值為建構函式 `func(command string, args []string) domain.Backend`；對外提供查詢函式，查不到回含 profile 名稱的錯誤。
- `acp.Profile`：`Name() ProfileName`、`SpawnArgs(base []string, mode Mode) []string`、`Authenticate(ctx, RPC) error`、`ApplyMode(ctx, RPC, sessionID string, mode Mode) error`、`Resume(ctx, RPC, sessionID string, params SessionParams) error`、`ApplyModelEffort(ctx, RPC, sessionID string, model, effort *string) error`；`RPC` 為 `Call(ctx, method string, params any, result any) error`。
- 預設：`claude-code` → `claude-agent-acp`、`--allowedTools mcp__*`；`cursor` → `agent`、`acp`；`agy` → `agy`、`acp`；`codex` → `codex`、無參數；`kiro` → `kiro-cli`、`acp`（codex 與 kiro 只存在於 `ProfileDefaults`，不在註冊表）。
- 啟動參數：cursor bypass → `["--force"] + base`（base 已有 `--force` 不重複）；agy bypass → `base + ["--dangerously-skip-permissions"]`（已有則不重複）；claude-code 同現狀。

**Failure modes**

- 註冊表查不到：`Resolver` 回錯誤（含 profile 名稱），不啟動行程。
- `Authenticate` 失敗：握手失敗，後端終止行程並回傳錯誤（沿用既有的握手失敗處理與初始化逾時）。
- 行程樹終止失敗（例如行程已不存在）：忽略「找不到行程」的錯誤，其餘錯誤記錄日誌，不阻擋 `Close` 返回。

**Acceptance criteria**

- 規格 `go-agent-backends` 的每個 scenario 都有 Go 測試：註冊表與 resolver 測試、各 Profile 以假 RPC 的測試、握手順序測試、行程樹終止測試（假 agent 啟動子行程）。
- 既有 `services/agent` 與 `services/brain` 測試在搬移後維持通過；`make test`、`make linter`、`make wire` 全過；Go 契約測試連跑兩次全綠且不修改契約測試。
- 手動冒煙清單（見 tasks）由擁有者執行。

**Scope boundaries**

- 在範圍內：註冊表、acp 套件搬移、Profile 介面與三個 Profile、預設單一來源、行程樹終止、`AGENTS.md` 說明。
- 不在範圍內：codex、kiro、模型清單、契約測試新增、前端。

## Risks / Trade-offs

- [搬移套件牽動許多 import] → 先做純搬移並在每一步跑全部測試，再改介面。
- [cursor 的 workspace trust 在 ACP 模式下是否需要額外設定未知] → `agent acp --help` 沒有任何選項，Rust 版未傳 `--trust`；列入手動冒煙清單，若實測被擋再另行處理。
- [agy 預設改為 `agy acp` 與 Rust 不同] → 資料庫中沒有 agy 的 agent，不影響現有資料；已用本機 CLI 驗證子指令存在。
- [`taskkill` 在行程已結束時回錯誤] → 忽略「找不到行程」，其餘記錄日誌。
- [非 Windows 的行程群組在本機無法驗證] → 測試以平台條件編譯，Windows 上跑 Windows 路徑，另一路徑以編譯與單元測試涵蓋。

## Migration Plan

純程式碼變更，沒有資料庫或設定格式遷移。agy 的預設指令只影響之後新存、且未填指令的 agy agent。回滾為還原 commit。

## Open Questions

- cursor 的 `agent acp` 是否需要 workspace trust 才能在新目錄工作（手動冒煙時確認）。
