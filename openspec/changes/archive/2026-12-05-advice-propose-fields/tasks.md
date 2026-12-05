## 1. 後端提議與採用

- [x] 1.1 落實 `inbox-advice-thread`「Brain proposes drafts and answers」：`inbox_advice_propose` 新增 `summary`、`facts`、`next_step`、`questions` 可選參數與說明；`questions` 與 `answers` 同時帶回錯誤；提議 JSON 記下提出時建議內容的指紋；採用只寫入提議帶的欄位到建議內容（`result_json`），帶 `questions` 時清除 `answers_json`，其餘欄位保留目前內容；`GET /api/inbox/advice/{id}/thread` 回傳的 proposal 帶各欄位與 `stale`（內容指紋已變）。驗證：單元測試涵蓋「Propose several fields」「Questions and answers together are refused」「New questions clear old answers」、只帶草稿時行為不變、內容被重新評估改過後 `stale` 為 true；契約測試（`GOWORK=off`）同步更新並全綠。
- [x] 1.2 [after: 1.1] 採用後把已送出的 Telegram 建議通知原地改為新內容（沿用重新評估更新通知的方式），不發新訊息、不跳提醒；改通知失敗只記錄、不影響採用。驗證：單元測試斷言採用後呼叫編輯通知且未呼叫送新訊息，編輯失敗時採用仍成功。
- [x] 1.3 [after: 1.1] 落實「Discussion note explains how to propose a draft」：`DiscussionNote` 加入新欄位的使用時機、一次送整份最新內容、已回答內容寫進 facts、成功前不得宣稱已更新。驗證：`Test_DiscussionNote_Format` 斷言說明含 `summary`、`facts`、`next_step`、`questions` 與規則文字。

## 2. 控制台

- [x] 2.1 [after: 1.1] 落實 `inbox-console`「Adopt a proposed draft」：提議區只列有變動的欄位、原本與新的對照，草稿保留綠色改動標示，按鈕改為「採用提議」「保留原本」，`stale` 時顯示「建議已有新進展，這份提議是在更新前提出的」；全部以 `textContent` 呈現。驗證：`scripts/test-views.cjs` 涵蓋「Adopt」（改用新按鈕名稱）、「Stale proposal is marked」、多欄位對照只顯示有變動的欄位。

## 3. 文件與整體驗證

- [x] 3.1 [after: 1.2, 1.3, 2.1] `AGENTS.md` 收件匣段落記錄提議欄位與採用規則；`CHANGELOG.md` 一句白話；`make build`、`make test`、`make linter` 通過，`scripts/test-views.cjs` 與契約測試全綠。

## 4. 擁有者驗收

- [x] 4.1 [after: 3.1] 擁有者在某則建議的討論中確認新事實或改下一步，控制台出現多欄位提議；按「採用提議」後建議內容與 Telegram 通知都更新。（擁有者已驗收 2026-12-05）

