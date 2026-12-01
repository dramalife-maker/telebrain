## Why

擁有者 2026-12-01 決定移除 Kiro：它不支援收件匣的任何不可信回合，維護成本（ACP profile、閘門特例、模型清單、教學、測試）沒有對應的使用者。

## What Changes

- 程式移除 `kiro` profile：ACP `KiroProfile`、registry 登記、`settings` 的 profile 列舉與預設指令、模型清單 `KnownProfiles` 與種子、閘門對 Kiro MCP 工具標題與空 kind 的特例、設定精靈與 AI Provider 分頁的 Kiro 分頁與教學（`BRAIN_GUIDES`）、README／AGENTS.md 說明、相關單元與契約測試（`contract-tests/kiro_brain_test.go` 等）。
- 新 migration 清掉 Kiro 資料（擁有者選 A，會改真實資料）：
  - 原本指到 Kiro Agent 的大腦設定（`app_settings.brain_agent`）、排程（`schedules.agent_type`）、追蹤事項（`followups.agent_type`）改指替代 Agent，每一筆改動寫進 `audit_log`。
  - 刪除 Kiro 的 `sessions`、`agent_models`（profile = kiro）、用 Kiro Provider 的 `agents`，最後刪除 kind = kiro 的 `providers`。
  - `providers.kind` 的 CHECK 拿掉 `kiro`。
- 替代 Agent：名稱為 `claude-code` 的 Agent；沒有就取預設 Claude Code Provider（kind = claude-code、id 最小）上名稱排序第一的 Agent；都沒有就在該 Provider 上建立 `claude-code` Agent。
- 讀到未知 profile（例如舊匯出的 `kiro`）時照既有規則回「unknown variant」錯誤。

## Non-Goals

- repo 的 `.kiro/` 資料夾（Spectra 給 Kiro IDE 的開發工具設定）不屬於產品，不在本提案範圍；擁有者 2026-12-01 另外自行刪除（commit 7f8dd560）。
- 封存規格（`openspec/changes/archive/`）與 learning notes 不改。

## Impact

- 影響規格：`kiro-acp-brain`、`kiro-acp-worker`、`go-draft-suggest-kiro`（移除 Kiro 專屬 requirement）、`settings-sqlite-store`（migration）、`go-agent-backends`，以及其他把 Kiro 列為支援項目的主規格。
- 影響程式：`services/agent/acp`、`services/agent/registry.go`、`domain/settings`、`domain/modelcatalog`、`cmd/rdbms/migrate`、`views/`、`scripts/test-views.cjs`、`contract-tests/`、文件。
