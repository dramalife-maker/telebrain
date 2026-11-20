## 1. 資料遷移與預設資料

- [x] 1.1 落實 Requirement「Data migrations and seed parity」：對照 Rust 版 `src/db/store.rs` 的 `seed_models`、`migrate_inbox_whitelist_from_legacy`、`ensure_todos_allow_doing`，在 Go 版啟動與 `cmd/rdbms` 中加入相同步驟（冪等、todos 重建單一交易）。驗證：table-driven 測試涵蓋三個 scenario 與重複執行不變；另以 Rust 版建立的舊格式暫存資料庫（不得使用正式 telebrain.db）讓 Go 版開啟並比對結果。

## 2. 設定儲存驗證

- [x] 2.1 落實 Requirement「Settings save validation parity」：對照 Rust 版 `src/config.rs` 的 `validate_for_save` 與 `src/settings/handlers.rs` 的 PUT 處理，Go 版逐欄驗證，回應狀態碼與欄位錯誤形狀一致，失敗不儲存。驗證：controller／application 測試涵蓋每一條驗證規則；挑三種無效輸入分別對 Rust 與 Go 執行檔送出，比對回應一致。

## 3. 整體驗證

- [x] 3.1 [after: 1.1, 2.1] `make test`、`make linter` 通過；`contract-tests/` 以 Go 執行檔連跑兩次，4 個目標測試仍通過；以 Rust 執行檔跑一次仍全綠。回報實際結果。
