## Why

Go 版目前只支援 `/help`、`/reset`、`/remember`、`/agent`，其他斜線指令回「Go 版尚未支援」。`/task`、`/project`、`/system`、`/close` 是開工作 topic、切專案與設定提示詞的入口，Rust 版沒有契約測試保護。Go 版搬這些指令前，先在 main 補上情境並在 Rust 版跑綠。

## What Changes

- 第四批契約測試，對應以下 Requirement：
  - `close-topic-command`：全部三條（`/close` 關閉 topic、拒絕 General 與主場、忙碌時先取消回合）。
  - `switch-project`：全部五條（切換、`none` 清除、保留 agent、名稱錯誤不改 session、重建 session 收到兩層系統提示詞）。
  - `session-system-prompt`：全部四條（專案預設提示詞、thread 提示詞、設定時立即送到 live session、新 session 收到兩層）。
  - `task-project-routing`：「/task extracts a matching project and a condensed title from free text」、「Unmatched or failed extraction falls back to pre-existing /task behavior」、「A matched project determines the new session's working directory and is persisted」、「/task auto-executes the original description in the newly opened session」、「/task can select which agent executes the new topic's session」、「An invalid or disabled --agent name is rejected without opening a topic」。
- 擴充假 Bot API 與 harness：建立與關閉 forum topic、設定已啟用的專案；假 agent 可依腳本回應 `/task` 的專案與標題擷取，並記錄 session 的工作目錄。

## Non-Goals

- 排程、收件匣、同步、附件、主動建議討論：之後的批次。
- `task-project-routing` 中依專案 writable 旗標閘門權限、resume 時重新推導 cwd／agent 的 Requirement：涉及權限閘門與重啟細節，之後另補。
- 修改 Rust 程式。若發現 Rust 行為與 spec 不符，記錄並回報。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-tests`：新增第四批情境。

## Impact

- Affected specs: contract-tests
- Affected code（main 分支）:
  - New: contract-tests/ 下的第四批測試檔
  - Modified: contract-tests/ 的 harness、假 Bot API、假 agent、README.md
  - Removed: none
