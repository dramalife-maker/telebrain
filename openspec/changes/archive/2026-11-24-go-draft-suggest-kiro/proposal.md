## Why

`contract-tests-batch11` 中，一句話建排程草稿、AI 建議 connector 設定與 kiro 當大腦的測試在 Go 版失敗：Go 沒有 `/api/schedules/draft`、`/api/todo-connectors/suggest`，kiro 目前回「尚未支援」。

## What Changes

- `/api/schedules/draft`：以 agent 擷取一句話成排程草稿，不寫入；草稿進行中時再次請求回衝突（`schedule-management`「Schedule draft from a sentence」）。
- `/api/todo-connectors/suggest`：讀外部 MCP 伺服器工具清單，以臨時 agent session（無 MCP、拒絕所有權限）產生建議設定並驗證（`todo-sync-connectors`「AI-suggested connector settings」）。
- kiro：在 `go-agent-registry` 的註冊表登記 kiro profile，可當常駐大腦並提供 MCP；權限閘門接受 kiro 的 MCP 工具標題與空 kind（`kiro-acp-brain` 相關 Requirement）。
- 草稿與建議回合的輸入來自操作者或外部工具清單：建議回合處理外部伺服器回傳的不可信內容，比照 `go-inbox-advice` 的 `RequireGated` 規則，只在宣告尊重權限閘門的後端執行。
- 路徑、JSON、狀態碼與文字比照 Rust 版。

## Non-Goals

- Windows 上 kiro CLI 指令解析（需真實 CLI）。
- 排程範本（使用者決定不做）。

## Capabilities

### New Capabilities

- `go-draft-suggest-kiro`：Go 版排程草稿、AI 建議 connector 設定與 kiro 大腦需與 Rust 版一致。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-draft-suggest-kiro（新）
- Affected code（go-rewrite 分支）:
  - New: 草稿與建議的 application command、controllers、kiro profile 與測試
  - Modified: services/agent（註冊表、閘門標題）、routers/、cmd/server/wire.go、AGENTS.md
  - Removed: none
