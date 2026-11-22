## Why

契約測試整套一次跑完要約 900 秒，其中八個心跳測試合計約 620 秒，兩個主動建議測試約 140 秒。原因是這些測試只能等背景計時器自然觸發：心跳間隔最少 1 分鐘，正向情境要等一輪（約 61 秒），負向情境要等約 85 秒才能確定「沒發生」。等計時器既慢，也不是決定性的驗證。

## What Changes

- 新環境變數 `TELEBRAIN_TEST_TICK_TRIGGERS`：值為 `1` 時，啟用只供測試使用的同源 HTTP 路由，可以同步觸發心跳與主動建議各一次 tick，等 tick 完成才回應，並回傳該次 tick 的結果（例如已執行、略過及其原因）。
- 未設定時，路由不存在（404），背景計時器行為不變。
- 路由受既有的同源與 host 檢查保護，不出現在設定頁，也不寫入資料庫；啟用時記一次警告。
- 新增 `contract-test-hooks` Requirement 記錄這個替換點。
- 第十批心跳測試與第九批兩個慢的主動建議測試，改用觸發路由決定性驅動：正向情境觸發後立刻斷言，負向情境觸發後根據回傳結果斷言已略過。

## Non-Goals

- 改變正式環境的心跳或主動建議排程。
- 平行執行測試。
- Go 版的對應路由（隨 Go 心跳與主動建議規格一起做）。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `contract-test-hooks`：新增測試用 tick 觸發路由。
- `contract-tests`：心跳與主動建議的慢測試改用觸發路由。

## Impact

- Affected specs: contract-test-hooks、contract-tests
- Affected code（main 分支）:
  - Modified: `src/heartbeat.rs`（抽出可單次呼叫的 tick）、`src/inbox/advice.rs`（同上）、`src/settings/handlers.rs` 或路由註冊處、`src/main.rs`（環境變數）、contract-tests/ 的心跳與 advice 測試與 harness、README.md
  - Removed: none
