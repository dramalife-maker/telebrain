## 1. 寫入原因

- [ ] 1.1 落實修改後的「Owner decisions on Advice are recorded」（design「原因的值」「寫入」）：`DismissReason`、`Dismiss` 帶原因、`Restore` 帶回原因。驗證：情境「Dismiss records its reason」「Restore carries the reason it undoes」「Dismiss without a reason」。
- [ ] 1.2 [after: 1.1] 落實「Advice dismissal carries a reason」：`POST /api/inbox/advice/{id}/dismiss` 讀 body。驗證：情境「Dismiss as handled」「Dismiss without a body」「Unknown reason is refused」。
- [ ] 1.3 [after: 1.1] 落實修改後的「Brain dismisses advice on request」：`inbox_advice_dismiss` 加 `reason`、工具說明與討論的外部參考說明。驗證：情境「Operator says it is already handled」「Missing reason」與既有情境。

- [ ] 1.4 [after: 1.1] 落實修改後的「Add to todos from the Telegram Advice notification」：鍵盤第二列、`advice:handled:<id>`／`advice:not_needed:<id>`。驗證：情境「Mark as handled from Telegram」「Already dismissed in the console」「Updated notification of a dismissed advice」。

## 2. 每日整理

- [ ] 2.1 [after: 1.1] 落實修改後的「Daily habit proposals」（design「每日整理」）：`DecisionsSince` 排除、`decisionText`、prompt 規則。驗證：情境「Handled dismissals are not analysed」「Only handled dismissals is a quiet day」「Old dismissals are not analysed」。

## 3. 畫面

- [ ] 3.1 [after: 1.2] 落實修改後的「Dismiss and restore inbox items」：主控台兩顆按鈕與復原提示。驗證：`scripts/test-views.cjs` 涵蓋「Mark an advice as handled and undo」、候選的略過不變、「全部略過」照常。
- [ ] 3.2 [after: 1.2] 落實「Mini App dismisses Advice with a reason」：底部列兩顆按鈕。驗證：`scripts/test-mini.cjs` 涵蓋「Mark as not needed on the phone」。

## 4. 文件與整體驗證

- [ ] 4.1 [after: 1.4, 2.1, 3.1, 3.2] `AGENTS.md` habit learning 一節補「略過帶原因，每日整理只讀不需要」；`CHANGELOG.md` Changed 一句白話（建議的「略過」改成「已處理」「不需要」兩顆，只有「不需要」會被拿來學習慣）；`make build`、`make test`、`make linter`、`node scripts/test-views.cjs`、`node scripts/test-mini.cjs`、契約測試（`GOWORK=off`）全綠。

## 5. 擁有者驗收

- [ ] 5.1 [after: 4.1] 擁有者到記憶頁檢查已採用的習慣，刪改因「已處理」被誤學的條目（不寫程式）；之後用「已處理」略過的建議不再出現在當天的習慣提議理由裡。
