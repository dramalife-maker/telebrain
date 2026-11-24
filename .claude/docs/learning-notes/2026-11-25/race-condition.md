<tl;dr>
**何時要想起這則：** 測試或程式在 Windows 上用「寫暫存檔再 `os.Rename` 覆寫」換掉另一個行程會讀的檔案。
**不要做：**
- 假設 rename 覆寫是原子且一定成功（Windows 上目標檔被別的行程開著時會回 `Access is denied`）。
- 偶發失敗沒有留下輸出就猜原因；也不要把整套重跑 N 次當作修好的證據。
**要做：**
- rename 失敗時短間隔重試到期限（`FakeAgent.replaceScript`：每 5 ms、最久 10 秒）。
- 用「刻意把檔案開著一段時間」的決定性測試驗證（`--hold-script-ms`、`Test_FakeAgent_ReplaceScript_WaitsForAReader`）。
- 契約測試失敗時印出合併時間序列（`harness.FormatTimeline`），偶發失敗至少留下一次真實輸出。
**意圖：** 偶發失敗要找到根因並用決定性情境證明，修正才算數。
</tl;dr>

## 使用者為何希望這樣改（意圖）

偶發失敗會讓每份驗收都要多跑、多猜；同一個測試第二次出現就必須找到根因。

## 問題描述

`Test_Task_ExtractionFallback` 偶發失敗，第一次修正（`commandReplyTextAfter`）後又出現。補上時間序列後抓到真實輸出：`replace script: rename …agent-script.json.tmp …agent-script.json: Access is denied`。第一個 `/task` 回覆後背景回合立刻開始，假 agent 正在讀腳本檔，測試同一毫秒內再呼叫 `SetScript`。

## 解決方法

main 80a2971：`replaceScript` 重試 rename；新增兩個決定性測試，拿掉重試時兩者都以同一個錯誤失敗。

## 避免方法

在 Windows 上替換可能被其他行程開著的檔案時，一律帶重試，並補一個「開著檔案」的測試。

## 相關檔案

- `contract-tests/harness/fakeagent.go`、`contract-tests/cmd/fakeagent/main.go`、`contract-tests/harness/timeline.go`
