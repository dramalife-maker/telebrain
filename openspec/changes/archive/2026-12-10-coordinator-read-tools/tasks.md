## 1. 實作

- [x] 1.1 落實「Coordinator can read one todo in full」（design「`mytodo_get`」）。驗證：情境「Todo with content, params and linked advice」「Unknown todo」的單元測試，含錯前綴與空欄位省略。
- [x] 1.2 落實「Coordinator can read one inbox advice without source messages」（design「`inbox_advice_get`」）。驗證：情境「Advice with AI result」「Advice without AI result」的單元測試，斷言輸入快照文字不出現。
- [x] 1.3 [after: 1.1, 1.2] 落實「Read tools are offered to the coordinator but not to coworker groups」（design「工具清單」）。驗證：情境「Coworker session cannot read todos」與常駐／短暫清單測試。

## 2. 整體驗證

- [x] 2.1 [after: 1.3] 契約測試（`GOWORK=off`）全綠；`make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Added 一句白話（AI 可以讀單一待辦的內文和收件匣建議的整理內容，不含原始訊息）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者開新 session 請協調者讀 T-56 與它連到的建議，協調者能直接交辦而不需複製貼上。 2026-12-10 擁有者指示封存。