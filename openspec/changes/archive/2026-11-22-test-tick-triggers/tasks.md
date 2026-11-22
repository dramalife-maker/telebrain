## 1. Rust 觸發路由

- [x] 1.1 落實 Requirement「Test tick triggers」：把 `src/heartbeat.rs` 與 `src/inbox/advice.rs` 的單次 tick 抽成可直接呼叫、回傳結果的函式（背景計時器改呼叫同一個函式）；啟動時讀 `TELEBRAIN_TEST_TICK_TRIGGERS`，為 `1` 才註冊兩條同源路由（路徑與回應格式寫進 `contract-tests/README.md`），否則 404；啟用時記一次警告。驗證：Rust 測試涵蓋未設定時 404、設定時觸發心跳回傳已執行／略過原因、觸發 advice 回傳結果、背景計時器仍走同一函式；`cargo fmt --check`、`cargo clippy` 無新增警告。

## 2. 改寫慢測試

- [x] 2.1 [after: 1.1] 落實 Requirement「Timer-driven scenarios use tick triggers」：第十批八個心跳測試與第九批 `Test_Inbox_Advice_SkipAndMalformedNotDelivered`、`Test_Inbox_Advice_DisabledStaysQuiet` 改用觸發路由；harness 啟動受測執行檔時設定 `TELEBRAIN_TEST_TICK_TRIGGERS=1`；負向情境依回傳的略過結果斷言，不再等計時器。驗證：上述測試對 Rust 執行檔通過，每個測試的耗時不含任何計時器等待；整套 `go test ./...` 對 Rust 跑一次全綠並回報總耗時與改寫前後對照。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] Rust 第一到十批連跑兩次全綠；gofmt／vet 乾淨；確認未設定變數時正式行為不變；README 更新。
