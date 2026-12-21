<tl;dr>

- **何時要想起這則：** 動到非同步啟動流程（任務開始到 agent session 建立），或測試在某狀態後立即呼叫停止、取消，或測試用 sleep 等待時序時。
- **不要做：**
  - 以「狀態欄位顯示 running」當作 session 已就緒。
  - 以「連跑 N 次都過」當作修好的證據。
  - 用 sleep 等待時序。
- **要做：**
  - 等可觀察的事件（例如 worker 收到 prompt）之後才執行下一步。
  - 用注入的固定延遲（如 `SessionNewDelayMs`）重現時序；有等待時通過，拿掉等待時必定失敗。
- **意圖：** 擁有者的規則是偶發失敗要用決定性情境驗證。
- **自問：** 這個測試的前置條件是事件已發生，還是只是狀態欄位變了？

</tl;dr>

## 使用者為何希望這樣改（意圖）

擁有者的規則是：偶發失敗要用決定性情境驗證，不以重跑次數當證據。

## 問題描述

契約測試 `Test_Studios_StopCancelsTheTaskAndRecordsIt` 單獨跑時約一半失敗。

## 原因

任務狀態變為 running 時，worker 的 agent session 還沒開好。測試此時按下停止，session 尚不存在，因此不會送出 `session/cancel`。

## 解法

- 停止前先等 worker 收到 prompt（`5971f19e`）。
- 假 agent 以 `SessionNewDelayMs` 固定延遲 3 秒，製造這個時序（`ee99f94e`）。有等待就通過，拿掉等待就必定失敗。

## 避免方法

- 不以「連跑 N 次都過」當作修好的證據。
- 狀態欄位顯示 running，不代表 session 已開好。
- 等待要等可觀察的事件，不用 sleep。

## 相關檔案

- `contract-tests/studio_test.go`
- `contract-tests/cmd/fakeagent/main.go`
- `contract-tests/internal/agentscript/script.go`
