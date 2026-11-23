<tl;dr>
**何時要想起這則：** 先送 Telegram 訊息、再把它的 message id 寫進資料庫，而使用者可能回覆那則訊息時。
**不要做：**
- 假設使用者一定在寫入完成後才回覆。
- 用重跑契約測試來證明這類偶發失敗修好了。
**要做：**
- 送出到記錄之間持有一把鎖；查詢回覆對象前先等這把鎖（Go：`AdviceRunner.AwaitDelivery`）。
- 用卡住送出的決定性測試驗證：送出被卡住時，回覆必須等到記錄完成才查詢。
**意圖：** 回覆建議通知時一定要找到那則建議，才會套用唯讀閘門與討論流程。
</tl;dr>

## 使用者為何希望這樣改（意圖）

回覆建議通知的訊息若被當成一般訊息，大腦就不會套用討論回合的唯讀閘門。

## 問題描述

`Test_Inbox_Advice_DiscussionReadGate` 在完整契約測試第二輪偶發失敗。送達流程是先送 Telegram、再寫入 `sent` 與 message id；契約測試在這兩步之間就回覆，`ResolveReply` 查不到建議，回覆被當成一般訊息。Rust 版也是先送後記，有同樣的競態。

## 解決方法

`AdviceRunner.deliverBatch` 從送出到記錄持有 `delivering` 鎖；`Discussion.Resolve` 先呼叫 `AwaitDelivery` 再查（go-rewrite f6fef22）。測試 `Test_Discussion_ReplyWaitsForTheDeliveryInFlight` 在拿掉等待時失敗。

## 避免方法

設計「送出後才拿到 id」的流程時，先決定回覆早於記錄時怎麼處理，並補決定性測試。

## 相關檔案

- go-rewrite：`services/inbox/advice.go`、`services/inbox/discussion.go`
