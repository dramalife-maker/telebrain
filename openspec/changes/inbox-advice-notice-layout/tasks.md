## 1. 排版

- [x] 1.1 Telegram client 能以 HTML 送出與編輯帶按鈕的訊息，純文字方法的請求內容不變；以 `services/telegram` 的測試驗證 `parse_mode` 與既有請求（設計「通知以 HTML 送出，在 domain 組字並跳脫」）。
- [x] 1.2 一般、知會、追蹤與已結束的通知依 spec 版型輸出 HTML，動態文字都跳脫，超長時只截內文並保留標題、來源與頁尾；以 `domain/inbox` 的版型、跳脫、截斷測試驗證（需求 Telegram Advice notification layout、Telegram notification labels informational Advice、Advice has a short title；設計「回覆草稿用等寬區塊」）。
- [x] 1.3 [after: 1.1, 1.2] 送出與每一條編輯通知的路徑都用 HTML 方法；以 `services/inbox` 測試驗證送出、重新評估、採用提議、結案都走 HTML。

## 2. 按鈕

- [x] 2.1 [after: 1.3] 三種類型各自顯示 spec 表列的按鈕，重新評估把一般改成追蹤時，編輯後的文字與按鈕同為追蹤；以 `services/inbox` 鍵盤測試驗證（需求 Telegram notification buttons follow the kind、Add to todos from the Telegram Advice notification）。
- [x] 2.2 [after: 2.1] 擁有者按「記下來」會存成記憶、知會卡離開清單、鍵盤換成 `已記下 M-<id>`；其他人按不寫入；沒有草稿、已結束、筆數滿各有回覆；以 `services/inbox` 按鈕測試與 `make wire` 後的建置驗證（需求 Save a memo from the Telegram Advice notification）。
- [x] 2.3 [after: 2.1] 從通知按「催」會送出催促草稿並保留通知按鈕，按「結案」會以已處理略過並移除按鈕；以 `services/inbox` 測試驗證（需求 Nudge draft needs the owner's confirmation、Wait and close from a tracking reminder）。
- [x] 2.4 [after: 2.1] 切換類型後已送出的通知改成新類型的文字與按鈕，未送出的不動；以 `application/inbox/command` 與 `services/inbox` 測試驗證。

## 3. 收尾

- [x] 3.1 [after: 2.2, 2.3, 2.4] 契約測試改用新的通知標記並全過；以 `contract-tests`（`GOWORK=off`）的收件匣建議測試驗證。
- [x] 3.2 [after: 3.1] `docs/subsystems/inbox-advice.md` 與 `CHANGELOG.md` 描述新的排版與按鈕；以內容檢視驗證，並跑 `make test`、`make linter`、`make linter-new`。
- [ ] 3.3 [after: 3.2] 擁有者在正式環境收到一般、知會、追蹤的通知，確認排版、草稿點一下可複製、「記下來」與「催」的結果。
