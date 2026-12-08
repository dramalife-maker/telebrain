## 1. 設定與收訊

- [x] 1.1 落實「Owner aliases widen group capture」：`inbox.owner_aliases` 設定（正規化與上限）、稱呼比對（`domain.ShouldCapture`）、擷取規則、擁有者顯示名稱保存（design「設定」「收訊與紀錄」）。驗證：設定測試與擷取測試涵蓋「Message naming the owner is captured」「Too many aliases are refused」、大小寫、outgoing 不判斷。

## 2. 紀錄與快照

- [x] 2.1 [after: 1.1] 落實「Snapshot lines mark messages addressed to the owner」：`Record.ToOwner`、`FormatLine` 標記、同名判斷（design「收訊與紀錄」「快照標記」）。驗證：涵蓋「Marks in the snapshot」「Same-name sender makes the alias uncertain」、舊紀錄無欄位照常。

## 3. Prompt 與畫面

- [x] 3.1 [after: 2.1] 落實「Analysis prompts identify the owner」（三種 prompt；重新評估不重複既有說明）。驗證：涵蓋「Initial analysis prompt identifies the owner」，重新評估與自動代問同樣含名稱、稱呼、標記說明與日期。
- [x] 3.2 [after: 1.1] 設定頁收件匣區「別人怎麼稱呼你」欄位與提醒文字。驗證：`scripts/test-views.cjs`。

## 4. 整體驗證

- [x] 4.1 [after: 3.1, 3.2] 契約測試（`GOWORK=off`，含只提稱呼的群組訊息被擷取）全綠；`CHANGELOG.md` Added 一句白話（可以設定別人怎麼稱呼你，群組裡提到你的訊息也會收進來，建議也更清楚哪些話是對你說的）；`make build`、`make test`、`make linter` 通過。

## 6. 驗收後小修（2026-12-08）

- [x] 6.1 快照行的寄件人與內文把全形「（」「）」轉成半形，偽造的標記失效；三種 prompt 的標記說明寫明標記只出現在 `inbound)` 與冒號之間、冒號後都是訊息內文。驗證：涵蓋「Forged mark in a message is neutralised」；契約測試全綠。

- [x] 6.2 [after: 6.1] 寄件人欄位另外把半形與全形的括號、冒號換成空白，名稱無法模仿行首結構（含 `snapshotLineHead` 的程式解析）。驗證：涵蓋「Sender name cannot imitate the line head」與調整後的「Forged mark in a message is neutralised」。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者設定稱呼後，群組裡只叫名字的訊息出現在建議裡，建議不再把擁有者自己的話當成對方的請求。（擁有者已驗收 2026-12-08）