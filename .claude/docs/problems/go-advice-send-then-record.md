# Go 版主動建議「先送後記」的讀取時間窗

- 狀態：已解決（go-rewrite 6403312）
- 症狀：建議送達流程是「先送 Telegram，再 `RecordDeliverySuccess` 標成 sent」。讀取路徑如果剛好落在這兩步之間，會看不到這則建議。
- 出現紀錄：
  - 第 1 次（go-mcp-tools）：`Test_Inbox_Advice_DiscussionReadGate`。使用者在兩步之間回覆，系統查不到對應的建議，回覆被當成一般訊息，唯讀閘門也就沒有套用。五號以 `AwaitDelivery` 修正讀取路徑。
  - 第 2 次（go-heartbeat-followups 驗收）：`Test_Inbox_Advice_OperatorReplyResolves` 偶發失敗，`listAdvice(...)[0]` 索引超出範圍。原因是 `GET /api/inbox` 只列 sent 狀態，測試看到通知出現就讀清單，拿到空清單。
- Rust 也是先送後記，有同樣的時間窗；使用者決定不修 Rust（即將被取代）。

## 第 1 輪（go-mcp-tools）

- 改動：討論回覆的建議查詢先 `AwaitDelivery`，也就是等 delivering 鎖釋放後再查。
- 結果：只修了討論這一條路徑，`/api/inbox` 等其他讀取路徑沒有一起盤點，所以第 2 次出現。

## 第 2 輪（go-console-apis 1.0）

- 改動：盤點所有會讀取「剛送出的建議」的路徑，例如 `GET /api/inbox`、按鈕回呼、回覆目標解析等，全部先 `AwaitDelivery`。
- 驗證：決定性測試，讓送出卡住時去讀清單或回呼，必須等到記錄完成才回應。
- 結果：
  - 清單、按鈕、accept、討論串與大腦工具都改走 `AwaitingAdvice.Get`／`ListActive`；回覆目標解析原本就會等待。
  - pm2 變異檢查：拿掉 `Get` 的等待，按鈕、accept、討論串 3 項測試會失敗；拿掉 `ListActive` 的等待，清單測試會失敗。

## 教訓

- 修時間窗時要把同一模式的所有讀取路徑一次盤點，不能只修出事的那一條。
