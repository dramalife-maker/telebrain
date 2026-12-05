## 1. API

- [x] 1.1 落實 `inbox-advice-thread`「Reset an advice discussion session from the panel」的 API：repository 新增依 advice id 刪除 `inbox_advice_sessions` 紀錄；命令在該建議討論忙碌時回 409；新增 `POST /api/inbox/advice/{id}/session/reset`（同源檢查同既有 inbox API）。驗證：repository 與命令單元測試涵蓋刪除後下一則討論開新 session、忙碌時 409 且紀錄保留、未知建議 404、討論訊息與提議不受影響；契約測試（`GOWORK=off`）涵蓋「Reset while answering」「Reset keeps the thread」並全綠。

## 2. 控制台

- [x] 2.1 [after: 1.1] 討論輸入框送出 `/reset`（忽略前後空白、大小寫不分）時改呼叫重設 API、不送討論訊息，成功顯示提示（不寫入討論紀錄、`textContent` 呈現），失敗顯示錯誤。驗證：`scripts/test-views.cjs` 涵蓋「Reset then talk」中 `/reset` 不送訊息、出現提示、之後的訊息照常送出；409 時顯示錯誤。

- [x] 2.2 [after: 2.1] 擁有者 2026-12-05 要求：討論輸入框開頭打 `/` 時，輸入框上方顯示「指令」選單（參考擁有者提供的截圖樣式：標題、每列指令名與一行說明），依輸入前綴過濾；上下鍵移動、Enter／Tab 填入、Esc 或不符時關閉、滑鼠點選填入；目前只有 `/reset`（重開這則建議的討論 session），指令清單集中定義以便日後新增。驗證：`scripts/test-views.cjs` 涵蓋「Command menu」與鍵盤操作。

## 3. 文件與整體驗證

- [x] 3.1 [after: 2.2] `CHANGELOG.md` Unreleased 一句白話；`AGENTS.md` 收件匣段落記錄 `/reset`；`make build`、`make test`、`make linter` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 擁有者在 #184 的討論輸入 `/reset`，再請助理更新摘要，控制台出現含摘要的提議（同時驗收 advice-propose-fields 4.1）。（擁有者已驗收 2026-12-05）

