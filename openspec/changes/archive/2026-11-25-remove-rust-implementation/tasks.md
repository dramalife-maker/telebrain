## 1. 盤點

- [x] 1.1 在 main（已合入 go-rewrite）列出所有只屬於 Rust 的追蹤檔案，以及文件、腳本、hook、設定中提到 cargo、Rust、Tauri、`src/` 路徑的地方，分成「刪除」「改寫成 Go」「保留（歷史紀錄）」三類，寫在回報開頭。不確定的項目列出來，不要自行刪除。驗證：清單涵蓋 `git ls-files` 中所有 `.rs`、`Cargo.*`、`tauri.conf.json`，以及 `rg -l "cargo|Cargo|tauri|\\.rs\\b"` 在追蹤檔案中的結果。

## 2. 移除與改寫

- [x] 2.1 [after: 1.1] 刪除「刪除」類檔案；`.githooks/pre-commit` 改用 `gofmt -l`（有輸出就失敗）；`.gitignore` 移除 Rust 專屬項目。驗證：`git ls-files` 不再有 `.rs`、`Cargo.toml`、`Cargo.lock`、`tauri.conf.json`、`build.rs`；pre-commit hook 對未格式化的 Go 檔會擋下、格式化後放行。
- [x] 2.2 [after: 1.1] 改寫「改寫成 Go」類文件：`README.md`、`CLAUDE.md`、`AGENTS.md`、`docs/`、`contract-tests/README.md` 的建置、執行、架構說明改成 Go 版（執行：`go run . telebrain.db`、`--tray`；建置：`make build`、`make build-desktop`；契約測試：go.work 建置、跑測試時 `GOWORK=off`）。驗證：上述文件中不再出現 Rust 的建置或執行指令；文件不含本機絕對路徑。

## 3. 整體驗證

- [x] 3.1 [after: 2.1, 2.2] `make build`、`make test`、`make linter`、`make wire` 通過；從 `git archive HEAD` 匯出後以 go.work 建置成功；以 Go 執行檔跑契約測試第一到十一批連跑兩次全綠；`contract-tests/` 只改 README（若 harness 有改需說明原因）；`gofmt -l`、`go vet` 乾淨。
