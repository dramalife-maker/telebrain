## Why

使用者計畫把 telebrain 從 Rust 改寫成 Go（另開分支、由工人五號負責），同時 main 仍要持續修使用者回饋。現有測試無法驗證另一種語言的實作：Rust 單元測試綁在程式內，`scripts/test-control-panel.cjs` 模擬整個後端只測前端。需要一套從外部介面驅動執行檔、與實作語言無關的黑箱契約測試，先在 Rust 版跑綠，之後同一套測試驗證 Go 版，並在 main 上作為回歸保護。架構與替換點見 `docs/design/architecture.md` 第 2、8 節。

## What Changes

- 在 main 新增 Go module `contract-tests/`，`go test ./...` 執行；以環境變數 `TELEBRAIN_BIN` 指定受測執行檔。
- 測試框架：
  - 每個測試在獨立暫存目錄啟動受測執行檔（`--console <db>`），以空資料庫進入 setup 模式，再透過 `PUT /settings/api/config` 與 `POST /settings/api/apply` 完成設定並等到 running。
  - 假 Telegram Bot API（經 `TELEBRAIN_TELEGRAM_API_URL`，見 `telegram-api-url-override`）：可注入使用者訊息與 callback、記錄 bot 送出的請求。
  - 假 agent CLI：Go 寫的 ACP（stdio JSON-RPC）程式，依測試給的腳本回覆，並可當 MCP 客戶端呼叫 telebrain 的 MCP 工具；經 `agents` 設定指向它。
  - 輔助：MCP HTTP 客戶端（帶 token）、控制台 API 客戶端、SSE 訂閱。
- 第一批情境（每個測試名稱或註解標出對應的 `openspec/specs` Requirement）：啟動與設定、控制台待辦 API、MCP 待辦工具與確認卡、即時事件、同源防護、Telegram 對話往返與允許名單。
- `contract-tests/README.md` 說明如何建置受測執行檔與執行測試。

## Non-Goals

- Go 版 telebrain 本體（之後在 Go 分支進行）。
- 收件匣、主動建議、排程、心跳、外部同步的情境（下一批）。
- 時鐘注入。
- 納入 pre-commit hook 或 CI。

## Capabilities

### New Capabilities

- `contract-tests`：黑箱契約測試套件的執行方式、替身與情境覆蓋要求。

### Modified Capabilities

（無）

## Impact

- Affected specs: contract-tests（新）
- Affected code:
  - Modified: none（Rust 程式不修改；Telegram 替換點由 `telegram-api-url-override` 提供）
  - New: contract-tests/go.mod, contract-tests/README.md, contract-tests/ 下的框架、替身與測試檔
  - Removed: none
- 相依：Telegram 相關情境需 `telegram-api-url-override` 先 commit；其餘情境可先做。
