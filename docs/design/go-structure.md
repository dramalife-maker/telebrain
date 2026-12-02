# telebrain Go 版資料夾結構

telebrain 的資料夾結構與分層規則。結構比照內部參考專案（Clean Architecture + DDD + CQRS，Fiber、GORM、Google Wire、cobra、Go Workspace）；程式風格依 `golang-style-guide` skill。系統的整體架構見 [architecture.md](./architecture.md)，行為以 `openspec/specs/` 與 `contract-tests/` 為準。

## 1. 頂層

```
main.go                 cobra root：註冊子命令與 --tray、--console 旗標
cmd/
  server/               主程式入口：cmd.go（子命令）、app.go（啟動與收工）、init.go、wire.go → wire_gen.go
  rdbms/                SQLite schema 建立與欄位遷移子命令
environment/            執行設定載入（啟動旗標、SQLite app_settings 的 key-value 列 → Config struct，key 的型別與預設在 domain/settings/registry.go）
routers/                路由定義：console.go（控制台與 /api/*）、mcp.go（MCP 端點）
controllers/<feature>/  HTTP handler（＋ dto/），只做解析、驗證、呼叫 application、回應
application/<feature>/  CQRS：command/、query/、dto/、mapper/、unit_test/{command,query}/
services/<feature>/     長駐或對外整合：Telegram、大腦、agent、MCP、排程、心跳、收件匣 runtime、同步引擎、事件中心
domain/<feature>/       Repository 介面與純領域邏輯（型別方法）
entity/                 Value Object 與列舉（無框架依賴）
database/models/        GORM 模型
pkg/                    共用模組（go.work 第二個 module，名稱 pkg）：error、sse、rdbms 等
views/                  內嵌的控制台前端（以 embed 提供）
contract-tests/         黑箱契約測試（只經外部介面驅動編譯好的執行檔）
Makefile                init、linter、build、wire、test
.golangci.yml           linter 設定（比照參考專案）
go.work                 . 與 ./pkg
```

## 2. 元件對應

各元件與目錄的對應見 [architecture.md](./architecture.md) 的「模組地圖」。

## 3. 分層規則

1. HTTP 流：`routers → controllers → application/command|query → domain 介面 → database/models`。controller 不直接存取 DB。
2. 長駐流程（Telegram dispatcher、排程、收件匣 tick、同步、事件中心）放 `services/`，寫入一律呼叫 `application` 的 command，不另寫 SQL。
3. 純領域邏輯寫成 `domain/` 或 `entity/` 型別的方法（例如建議狀態轉移、參數取值順序），測試放同目錄。
4. 對外 API 錯誤用 `pkg/error` 的 typed error（`errorpkg.ErrXxx`、`.WithError(err)` 包裝底層錯誤）；新增錯誤碼後執行 `go generate`。
5. 交易只包需要原子寫入的部分；交易內不呼叫外部服務（Telegram、agent、外部 MCP）。
6. 依賴以 Wire 組裝；新增 handler、service 時同步更新 `cmd/server/wire.go` 並執行 `make wire`。
7. CQRS 檔名：查詢用 `get_`／`list_` 前綴，不用 `find_`；跨功能共用的放 `application/common/`。
8. slog 欄位用 snake_case，ID 類用複數（`todos_id`、`advices_id`）。

### 3.1 版本與 HTTP 慣例

- Go 1.27.1；HTTP 框架為 Fiber v3（`github.com/gofiber/fiber/v3`）。
- controller 一律透過 `controllers/handler` 的泛型包裝：有 request body 用 `handler.BodyHandler[T]`（解碼失敗回 400），只有回應用 `handler.ResponseHandler[R]`。
- 錯誤統一由 `controllers/middleware.ErrorHandler` 輸出，handler 只回傳 error。
- request 與 response 都用命名 struct（共用的放各 controller 的 `dto/`，單一用途可在函式內宣告）；不使用 `fiber.Map` 或 `map[string]any` 組 JSON。
- 資料庫遷移依 `cmd/rdbms`：每個版本一個 migration（含 `DependsOn`），以 `make`／`migrate` 子命令產生與執行，模板在 `pkg/migration`。
- Makefile 的 `GOLANGCI_LINT`、`WIRE` 變數預設取 PATH 上的工具，需要時以參數覆寫；工具版本需支援 Go 1.27.1。

## 4. 相容性約束

實作必須讓 `contract-tests/` 不經修改就通過，因此以下對外行為維持不變：

- 單一 HTTP listener，綁 `127.0.0.1`，port 為 `mcp.port`；MCP 端點與控制台共用。
- 所有 `/api/*`、`/settings/api/*` 的路徑、JSON 欄位與狀態碼。
- 能開啟舊 Rust 版建立的資料庫並以 migration 升級；升級是單向的，升級後的資料庫不能再給舊 Rust 版開。從舊版轉換時，使用複製出來的資料庫。
- `.brain/` 目錄與收件匣 JSONL 格式。
- `TELEBRAIN_TELEGRAM_API_URL` 等測試替換點。

## 5. 桌面殼

桌面殼使用 **Wails v3**，與 HTTP 服務在同一個行程：

- 先啟動 HTTP 服務，Wails `WebviewWindow`（WebView2）載入 `http://127.0.0.1:<port>/`；`cmd/server` 也可不帶 GUI 單獨執行（預設的前景模式）。
- 系統匣使用 Wails `SystemTray`（`--tray`）：左鍵開視窗，右鍵選單提供開啟視窗、在瀏覽器開啟、登入時自動啟動與結束。
- 關閉視窗只隱藏到系統匣、不停止服務；結束時正常關閉 HTTP 服務與背景任務（設逾時）。
- 單一實例：再次啟動時叫回既有視窗。
- 進入 setup 模式時自動開啟並聚焦設定視窗。
- 桌面建置使用 `-ldflags "-H windowsgui"`；安裝程式需檢查並補裝 WebView2。
- 安裝檔與版本號來源於實作桌面殼時決定（候選：Inno Setup 搭配根目錄 `VERSION`）。

## 6. 其他約定

- SQLite driver：使用純 Go 實作（不需 CGO），搭配 GORM。
