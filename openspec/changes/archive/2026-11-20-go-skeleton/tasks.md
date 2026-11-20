## 1. 專案骨架

- [x] 1.1 落實 Requirement「Project layout and tooling」：先讀 `docs/design/go-structure.md`、`docs/design/architecture.md`、`golang-style-guide` 與參考專案（路徑向 pm1 詢問，不寫進 repo）的 `CLAUDE.md`、`Makefile`、`.golangci.yml`、`cmd/server/wire.go`；建立 go.work（`.`、`./pkg`）、根模組、`pkg` 模組、`main.go`（cobra）、`cmd/server`（Wire）、`cmd/rdbms`、`environment`、`pkg/error`（typed error 與 `go generate`）、Makefile、`.golangci.yml`。Rust 原始碼不動。驗證：`make build`、`make wire`、`make linter`、`make test` 全部成功。

## 2. 資料庫與設定

- [x] 2.1 [after: 1.1] 落實 Requirement「Command line and database compatibility」：`--console <db>`；純 Go SQLite driver＋GORM；依 Rust 版 `src/db/schema.sql` 與 `src/db/store.rs` 的欄位遷移建立相同資料表與欄位（`cmd/rdbms` 與啟動時自動執行）；`database/models` 與 `domain`／`application/settings` 的設定讀寫。驗證：單元測試涵蓋空檔建立 schema、重複開啟冪等；手動以 Rust 版建立並設定過的暫存資料庫（不得使用正式 telebrain.db）讓 Go 版開啟並讀回設定。
- [x] 2.2 [after: 2.1] 落實 Requirement「Setup mode and settings API」：setup 模式在空閒 port 提供設定 API 並印出 `http://127.0.0.1:<port>/?view=settings`；`GET`／`PUT /settings/api/config`、`POST /settings/api/apply` 與 Rust 版回應形狀一致（對照 `src/settings/handlers.rs`）；apply 成功切到 running。驗證：controller／application 單元測試，以及契約測試 `Test_Startup_ReachesRunning_FromEmptyDatabase` 對 Go 執行檔通過。

## 3. running 模式

- [x] 3.1 [after: 2.2] 落實 Requirement「Running mode status and Telegram connection」與「Same-origin and loopback guard」：running 模式在 `127.0.0.1:<mcp.port>` 提供 `GET /api/status`；Telegram 最小連線（`getMe`、更新輪詢、`TELEBRAIN_TELEGRAM_API_URL`）；所有路由套用同源與 Host 檢查（對照 Rust 版 `same_origin_guard`）。驗證：契約測試 `Test_Instances_AreIsolated_RunningTogether`、`Test_HostGuard_RejectsRequest_ForeignHost_Table`、`Test_HostGuard_AcceptsRequest_LoopbackHost_Table` 對 Go 執行檔通過。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] 執行 `make linter`、`make test`；在 `contract-tests/` 以 `TELEBRAIN_BIN` 指向 Go 執行檔連跑兩次 `go test ./...`，回報哪些測試通過（至少上述四個）、哪些未通過（預期為尚未搬移的子系統）；另以 Rust 執行檔跑一次確認契約測試本身仍全綠。
