## Why

telebrain 要從 Rust 改寫成 Go（`go-rewrite` 分支）。改寫必須逐子系統進行，並以 `contract-tests/` 驗證行為與 Rust 版一致。第一步需要一個符合 `docs/design/go-structure.md` 的 Go 專案骨架：能以與 Rust 版相同的方式啟動、從空資料庫進入 setup 模式、經設定 API 完成設定後進入 running，讓啟動與同源防護相關的契約測試先在 Go 版通過，後續子系統才有地方落腳。

## What Changes

- 依 `docs/design/go-structure.md` 建立 Go Workspace（根模組 `telebrain` 與 `pkg` 模組）、cobra 入口、`cmd/server`（Wire 組裝）、`cmd/rdbms`、`environment`、`routers`、`controllers`、`application`、`domain`、`entity`、`database/models`、`pkg/error`、`Makefile`（init、linter、build、wire、test）、`.golangci.yml`。
- 命令列相容 Rust 版：`telebrain --console <db>` 以前景模式啟動並使用指定的 SQLite 檔。
- 資料庫：以純 Go 的 SQLite driver 搭配 GORM 開啟，套用與 Rust 版相同的 schema（沿用 `src/db/schema.sql` 的資料表與欄位），既有 Rust 版資料庫可直接開啟。
- setup 模式：資料庫沒有完整設定時，在 `127.0.0.1` 的空閒 port 提供設定 API，並在輸出印出 `http://127.0.0.1:<port>/?view=settings`；提供 `GET`／`PUT /settings/api/config`、`POST /settings/api/apply`（回應形狀與 Rust 版一致，token 以遮罩回傳）。
- running 模式：套用設定後在 `127.0.0.1:<mcp.port>` 提供 `GET /api/status`（`ok`、`mode`、`version`、`uptime_seconds`），並啟動 Telegram Bot 的最小連線（`getMe` 驗證 token、取得更新的輪詢迴圈；支援 `TELEBRAIN_TELEGRAM_API_URL`）。
- 所有路由套用與 Rust 版相同的同源與 loopback Host 檢查。

## Non-Goals

- 大腦、agent、MCP 工具、待辦、收件匣、排程、事件推送等子系統（後續 change）。
- 控制台前端內嵌與畫面。
- 桌面殼與 Windows 系統匣。
- 讓其餘契約測試通過。

## Capabilities

### New Capabilities

- `go-runtime-skeleton`：Go 版的專案骨架、啟動模式、設定 API、狀態 API 與同源防護。

### Modified Capabilities

（無）

## Impact

- Affected specs: go-runtime-skeleton（新，僅在 go-rewrite 分支）
- Affected code（go-rewrite 分支）:
  - New: go.work, go.mod, main.go, cmd/server/, cmd/rdbms/, environment/, routers/, controllers/, application/, domain/, entity/, database/models/, pkg/（含 pkg/error）, Makefile, .golangci.yml
  - Modified: none（Rust 程式碼保留在分支中作為對照，不刪除）
  - Removed: none
