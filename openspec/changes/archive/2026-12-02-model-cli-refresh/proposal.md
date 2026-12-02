## Why

2026-12-02 Codex 使用者回報：設定頁模型清單按「刷新目錄」出現「CLI 刷新失敗：尚未支援從 CLI 取得模型清單」。主規格 `profile-model-catalog` 要求 cursor、codex、agy 能從 CLI 刷新模型清單（Rust 版有實作：codex `codex debug models`、cursor `agent --list-models`、agy `agy models`），但 Go 版沒有實作：`application/modelcatalog/modelcatalog.go` 的 `ListModels` 對非 claude-code 的 profile 一律回固定的 `CLIRefreshUnavailable`。

## What Changes

- 為 cursor、codex、agy 實作 CLI 模型清單讀取（依各 profile 所用 Provider 的實際指令與環境變數啟動，經既有的 agent 啟動路徑與參數安全檢查），解析成 `{id, label}` 清單。
- `GET /api/models?profile=<p>&refresh=1`、以及快取為空時，執行一次刷新：成功就依主規格的 upsert-and-prune 規則更新 `source = cli` 列（保留既有 `enabled`、新 id 預設啟用、消失的 id 刪除）；失敗保留快取，`notice` 說明失敗原因（白話、不含機密）。
- 刷新有逾時；同一 profile 同時只跑一次刷新。
- 移除 `CLIRefreshUnavailable` 固定訊息。

## Non-Goals

- Claude Code 的模型清單（維持內建種子）。
- 依模型清單驗證 agent 的 model 欄位。

## Impact

- 影響規格：`profile-model-catalog`。
- 影響程式：`application/modelcatalog`、`services/agent`（各 profile 的模型清單讀取）、`domain/modelcatalog`／repository（cli 列 upsert-and-prune，若尚未有）、`controllers/models`、測試與契約測試。
