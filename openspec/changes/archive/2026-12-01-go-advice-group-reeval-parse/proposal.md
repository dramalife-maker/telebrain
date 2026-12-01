## Why

正式環境的 log 從 2026-11-25 11:48 起，收件匣主動建議的群組重新評估反覆失敗，大約每 10 分鐘一次：當天 17 次，其中 5 次已用完重試次數（`exhausted=true`）。錯誤幾乎都是 `assignment.message_id 必須是整數`，少數是 `assignment 含未知 inbound id`。這個問題在大腦模型從 Haiku 4.5 換成 5.5 之前就已經存在。

失敗時沒有記下模型的原始輸出，所以無法直接判斷是哪種格式差異。可疑點如下：
- prompt 要求回傳 `message_id`，但觸發紀錄的格式寫成 `(ID: 123, inbound)`（`domain/inbox/advice_group.go` 的 `formatGroupTriggerLine`），鍵名不一致。
- 觸發紀錄同時列出 outbound，模型可能把 outbound 的 id 也放進 assignments。
- 模型可能把數字包成字串回傳。

重試用完後，`releaseInbound` 會把觸發訊息交給新批次，可能因此產生重複的建議（見 `.claude/docs/problems/advice-duplicates.md`）。

## What Changes

- 群組重新評估解析失敗時，log 記下有長度上限、清理過的模型原始輸出，方便判斷原因。
- 找出實際原因後修正：對齊 prompt 的鍵名與觸發紀錄的標示，或在不放寬安全檢查的前提下讓解析接受合理的格式差異。
- 測試以實際觀察到的輸出格式做 fixture。

## Impact

- 影響規格：`inbox-proactive-advice`。
- 影響程式：`domain/inbox/advice_group.go`、`services/inbox/advice_reeval.go`。
