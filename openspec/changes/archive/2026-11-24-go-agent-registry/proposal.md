## Why

Go 版目前只認得 claude-code 一個 agent：`services/agent` 的 `ProfileFor` 用 if 判斷名稱，`Profile` 介面只有資料（旗標、mode id、resume 方法名），連線後的動作（mode 的套用、resume、model 與 effort 的套用、authenticate）寫死在 ACP 後端的握手流程裡，裝不下 cursor 與 agy 的差異。Rust 版用 trait 多型取代 if 判斷，Go 版需要等價但更容易擴充的拆法：每個 agent 一個檔案、由一張註冊表以名字取得後端，上層完全不判斷是哪個 agent。另外 Windows 上目前只殺主行程，agent 的子行程會殘留。

## What Changes

- 新增註冊表 `services/agent/registry.go`：以 agent 的 profile 名稱登記「後端建構函式」與預設啟動指令，不使用 `init()` 自行註冊；`Resolver` 只靠註冊表取得後端。
- ACP 後端與 Profile 搬進 `services/agent/acp/` 套件；`Profile` 介面擴成行為方法：啟動參數、`Authenticate`、`ApplyMode`、`Resume`、`ApplyModelEffort`，這些方法透過很小的 `RPC` 介面對 agent 說話，可用假的 RPC 單獨測試。握手流程只呼叫這些方法，不判斷 profile 名稱。
- 每個 agent 一個檔案：claude-code（既有行為不變）、cursor（bypass 時加 `--force`、連線後 `authenticate("cursor_login")`、mode id 為 `agent`、resume 用 `session/load`）、agy（bypass 時加 `--dangerously-skip-permissions`、mode id 為 `agent`、resume 用 `session/load`、model 與 effort 用 config option）。cursor 與 agy 都能當大腦（ACP，可注入 MCP 與權限閘門）。
- agy 預設啟動指令由 Rust 的 `agy-acp` 改為 `agy` 加參數 `acp`（本機驗證 `agy acp` 為存在的子指令，`agy-acp` 不存在）。
- 預設指令與參數只有一個來源：`domain/settings` 的 `ProfileDefaults`；`Profile` 不再各自帶預設。
- codex 與 kiro 在註冊表中暫不登記，被選用時回覆「尚未支援」；codex 由 `go-codex-headless` 登記，kiro 不搬。
- Windows 行程終止：agent 行程以新的行程群組、不開視窗啟動；強制結束時終止整棵行程樹（`taskkill /F /T`）；非 Windows 以行程群組終止。`Close` 的寬限逾時與 `kill` 都走這個路徑。
- API、資料庫與契約測試不變。

## Non-Goals

- 不新增非 ACP 的後端，codex 的 headless 後端屬於 `go-codex-headless`。
- 不搬 kiro。
- 不做模型清單（CLI 解析、`/api/models`、`agent_models` 重整），另開 change。
- 不修改既有 claude-code 的行為與契約測試。
- 不新增契約測試；cursor 與 agy 用假 RPC 與假 ACP agent 做單元與整合測試，真實 CLI 的檢查列為手動冒煙清單。

## Capabilities

### New Capabilities

- `go-agent-backends`: Go 版 agent 後端的註冊與選用、ACP Profile 的行為（claude-code、cursor、agy）、預設啟動指令，以及 agent 行程的終止方式。

### Modified Capabilities

(無。Rust 版的 agent profile 規格描述 Rust 行為，維持不變。)

## Impact

- 後端程式：`services/agent/`（拆出 `acp/` 套件、新增 `registry.go`、改寫 `resolver.go`、行程終止的 `process_windows.go` 與 `process_other.go`）
- 設定領域：`domain/settings/repository.go` 的 `ProfileDefaults`（agy 預設改變）
- 呼叫端：`services/brain`、`cmd/server` 的 wire 組裝（以註冊表建立 `Resolver`）
- 測試：`services/agent` 的後端、Profile、行程終止測試；既有契約測試維持全綠
- 文件：`AGENTS.md` 的 agent 說明
