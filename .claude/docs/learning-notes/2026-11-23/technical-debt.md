<tl;dr>
**何時要想起這則：** 契約測試的 harness 直接寫入受測執行檔的資料庫（`ExecSQL`、`ForceFollowupDue` 這類輔助）。
**不要做：**
- 在 harness 寫死某一版實作的欄位格式（例如 Rust 的無時區時間文字）。
- 為了讓 harness 的寫入通過，放寬 Go 的 schema CHECK。
**要做：**
- harness 先讀該列現在的格式，再寫入同一時刻（Go：`+08:00`；Rust：UTC 文字）。
- 判斷時間的斷言用兩種格式都認得的 helper（`harness.IsFollowupEpoch`）。
- 要改 harness，先問 pm1 是否破例；改完在 main 用 Rust 執行檔跑過，commit 後再讓 go-rewrite merge main。
**意圖：** 契約測試只驗證行為；兩版的資料庫可以有不同的內部格式，Go 的嚴格 schema 不為測試讓步。
</tl;dr>

## 使用者為何希望這樣改（意圖）

Go 版所有時間都存 `+08:00`，CHECK 會擋掉無時區文字，這是刻意的資料品質規則。

## 問題描述

`ForceFollowupDue` 寫死 `next_run='1970-01-01 00:00:00'`，Go 的 CHECK 拒絕這個寫入，三個 Followup 契約測試在 Go 版無法通過。五號一開始加了 migration 1795392400 放寬 CHECK，還加了「無時區當 UTC」的讀取兼容；pm1 否決這個做法。

## 解決方法

main 497110a：`ForceFollowupDue` 依該列現在的格式寫入 epoch，並新增 `IsFollowupEpoch`。go-rewrite 移除 1795392400 與兼容讀取（cf62983），再 merge main（5caf3fd）。

第二次：`Test_Calendar_API_TodosSchedulesAndLimits` 用 `ExecSQL` 直接 INSERT 一筆 `next_run='2020-01-01 00:00:00'` 的排程，被 Go 的 CHECK 擋下。main b4534c6 改成先用 API 建立排程，再用 UPDATE 只改 `cron`，`next_run` 維持受測執行檔自己寫的格式。

## 避免方法

- harness 要製造異常資料時，先用 API 建立正常的列，再用 UPDATE 只改要弄壞的欄位；不要直接 INSERT 時間欄位。

新增會直接寫 DB 的 harness 輔助時，要在兩版執行檔上都跑過，不能只在 Rust 版跑綠。

## 相關檔案

- main：`contract-tests/harness/heartbeat.go`、`contract-tests/followup_test.go`
- go-rewrite：`database/repository/followup.go`
