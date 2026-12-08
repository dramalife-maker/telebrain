## 1. 規則與 prompt

- [x] 1.1 落實「Re-evaluation states when a matter is closed」與「Inbound-only re-evaluation cannot resolve」的 prompt 與解析部分（design「Decisions」三級允許決定、prompt 共同新增）。驗證：domain 測試涵蓋兩種 prompt 的 outbound 說明、今天日期、判斷標準、三級允許決定文字，以及不允許時 `resolved`／`todo` 被拒。

## 2. 服務

- [x] 2.1 [after: 1.1] 服務算出每個成員的允許等級（沿用 `chatSignals` 方式判斷送出後擁有者是否發言過，自動代問不算），並落實「Owner commitment becomes a todo」的套用（交易後建立待辦、`SetTodoRef`、主場話題回覆、已有待辦當 unchanged、失敗不重試）。驗證：服務測試（假 agent、暫存 DB）涵蓋「Owner answer closes the matter」「Counterpart thanks after an owner reply closes the matter」「Counterpart cannot close the matter」「Owner commitment becomes a todo」「Commitment on an Advice already in todos changes nothing」「Counterpart cannot create a todo」。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` 白話記一句（Changed：你回答了對方、或你回過之後對方道謝，建議會自動結案；你答應會做的事會自動轉成待辦）；`make build`、`make test`、`make linter`、`make wire` 通過。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 擁有者觀察：回答對方後建議結案、對方道謝後結案、答應會做時出現「已轉待辦」通知與待辦。（擁有者已驗收 2026-12-08）