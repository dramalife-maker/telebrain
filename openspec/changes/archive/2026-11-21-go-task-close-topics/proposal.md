## Why

`contract-tests-batch4` 在 Go 版失敗的 16 個測試中，有 9 個屬於 `/task` 與 `/close`，另有 `Test_SystemPrompt_FreshSessionReceivesLayers` 經 `/task` 開 topic，也在這一份轉綠：Go 版不會建立、關閉或刪除 forum topic，也不支援從自由文字擷取專案並開新工作 topic。這一份接在 `go-project-system-prompt` 之後。

## What Changes

- Telegram 介面補上 forum topic 的建立、關閉與刪除（比照 Rust 版 `src/chat/telegram.rs` 使用的 Bot API 方法）。
- `/task`：從自由文字擷取相符專案與精簡標題，擷取失敗或不相符時退回原本行為；以專案路徑為新 session 的工作目錄並保存；在新 topic 自動執行原始描述；`--agent` 選擇執行的 agent，名稱錯誤或停用時不開 topic。
- `/close`：關閉目前 topic（私人聊天刪除 topic、群組關閉 topic），拒絕 General 與主場，忙碌時先取消回合再關閉，之後的訊息開新 session。
- 行為與文字比照 Rust 版 `src/commands.rs`、`src/brain.rs`。

- 專案 writable 權限閘門：綁定專案的 session 依 writable 旗標決定權限（唯讀專案拒絕寫入並寫 audit log），比照 Rust 版 `src/permissions.rs`。`/task` 會直接在專案目錄開 session，閘門必須同時上線。

## Non-Goals

- resume 時重新推導 cwd／agent、`/project list/add/writable/remove`（等第六批契約測試）。
- codex 後端仍一律 bypass，不受專案閘門約束（使用者已定案）。

## Capabilities

### New Capabilities

- `go-task-close-topics`：Go 版 `/task`、`/close` 與 forum topic 操作需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-task-close-topics（新）
- Affected code（go-rewrite 分支）:
  - New: `/task`、`/close` 指令處理與測試
  - Modified: services/telegram/、services/brain/、services/conversation/
  - Removed: none
