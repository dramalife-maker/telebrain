## Why

Go 改寫已通過第一到十一批全部契約測試，go-rewrite 分支已合進 main。使用者決定直接移除 Rust 實作，以 Go 版作為唯一的實作。

## What Changes

- 刪除 Rust 實作與建置設定：`src/`、`build.rs`、`Cargo.toml`、`Cargo.lock`、`tauri.conf.json`、`examples/*.rs`、`tests/*.rs`。
- 刪除只服務 Rust 的腳本與設定：
  - `scripts/package.ps1`（Tauri 打包）
  - `scripts/pm2-dev.cmd` 與 `ecosystem.config.cjs`（以 cargo 啟動）
  - 其他只呼叫 cargo 的腳本，逐一確認後再刪。
- `.githooks/pre-commit`：`cargo fmt --check` 改為 Go 的格式檢查（`gofmt -l`）。
- `.gitignore`：移除 Rust 專屬項目（`target/`、`**/*.rs.bk`、`Cargo.lock` 規則、`gen/`），保留 Go 與共用項目。
- 文件：
  - `README.md`、`CLAUDE.md`、`AGENTS.md`、`docs/` 中描述 Rust 建置、執行、架構的段落，改寫為 Go 的對應內容，或者刪除。
  - `docs/design/architecture.md` 改寫為 Go 版架構，或標註為歷史文件。
- `contract-tests/README.md`：建置受測執行檔的說明改成 Go（用 go.work 建置、跑測試時設 `GOWORK=off`），移除 cargo 與 `acp_shim.exe` 的步驟；harness 若有只為 Rust 存在的分支，一併檢查。
- `scripts/test-control-panel.cjs` 若只測 Rust 版控制台，就和 Go 的 `scripts/test-views.cjs` 合併或刪除。

## Non-Goals

- 安裝程式、WebView2、版本號來源（另開規格）。
- 改寫 `openspec/specs` 裡指向 Rust 程式碼的 `@trace` 註記（屬歷史紀錄，保留）。
- 刪除使用者的本機資料檔（`telebrain.db`、`*.session`、`logs/`、`.brain/` 等，原本就未納入版控）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

（無）

## Impact

- Affected specs: none
- Affected code（main 分支）:
  - Removed: `src/`、`build.rs`、`Cargo.toml`、`Cargo.lock`、`tauri.conf.json`、`examples/*.rs`、`tests/*.rs`、Rust 專屬腳本
  - Modified: `.githooks/pre-commit`、`.gitignore`、`README.md`、`CLAUDE.md`、`AGENTS.md`、`docs/`、`contract-tests/README.md`
