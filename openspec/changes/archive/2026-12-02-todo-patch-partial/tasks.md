## 1. 實作（dev:dba 2026-12-02 審查過）

- [x] 1.1 落實 Requirement「Todo updates write only the fields they change」：
  - Transaction：`pkg/rdbms/open.go` 的 DSN 已是 `_txlock=immediate`（glebarez/sqlite，WAL，busy_timeout 5000），所以照 `todo_type.go` 用 `repository.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {...})` 即可取得寫入鎖；交易內所有讀寫一律用 `tx`（用池連線會自己卡自己）。不要另加 mutex 或單一連線。
  - 結構：`domain/todo` 的 `Repository` 新增「在 tx 內讀、呼叫純函式 callback、只寫 callback 回傳的欄位」的方法（例如 `Update(ctx, id, func(current Todo) (Patch, error))`），取代 `Get`＋`Replace` 的組合；`Patch` 每欄 optional。`update_todo.go` 的衍生規則放進 callback（純運算，不可在 callback 內查 DB）。類型存在改靠 `type_id` FK＋既有 `translateForeignKey(..., ErrTypeNotFound)`，不在 callback 內查。
  - `SetTodoStatus` 也改走同一個方法（目前用交易外 `Get` 的舊 status 算開始時間）。
  - SQL 組法：`sets []string` 只 append 字面常數片段（如 `"title = ?"`），值放 `args []any`，`strings.Join` 組合；語句維持以 `UPDATE todos SET` 開頭（`observe.go` 的 `tableOfWrite` 靠它發 todos 事件）。禁止 `Updates(map[string]any)`、`Sprintf`／字串串接放入請求值、`clause.Expr` 或 `Where` 用非常數字串。
  - `todo_type.go:119`（刪類型時清 `type_id`）是單一語句，已確認不需改。
  
  驗證（暫存檔資料庫 `t.TempDir()`，不用 `:memory:`；本機 `-race` 不可用，不列入）：
  - 交錯：在 A 的 callback（讀之後、寫之前）用 channel 暫停，啟動 B（改 status）；確認 B 在 A 放行前未完成；放行後兩者成功，最終 title 與 status 兩欄都保留。
  - 只帶 title 時其他欄位與 params 不變。
  - title 含 `'`、`--`、`;` 原樣存回、其他欄位不變。
  - 部分更新後 observer 仍收到 `todos` 事件。
  - 既有驗證錯誤訊息不變；類型不存在仍回「找不到這個類型」。
  - 未知欄位被忽略：放在 controller 層測（確認 JSON 解碼未開 `DisallowUnknownFields`）。
- [x] 1.2 路由順序測試：用真的 `routers.Console` 路由驗證 `GET /api/todos/completed` 回完成清單、`GET /api/todos/abc` 回 400。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `make build`、`make test`、`make linter`、`make wire` 通過；`gofmt -l`、`go vet` 乾淨；契約測試一輪全綠（`GOWORK=off`）。
