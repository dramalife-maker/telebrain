## Why

擁有者 2026-12-11 發現建議的回覆草稿常已包含待釐清問題，而自動詢問另外重寫一句問句，兩者重複。擁有者決定（grill-me 定案）：自動詢問改為直接送出建議分析產生的回覆草稿，對方回覆後由重新評估更新草稿再送；並加嚴格規則防護，且自動送過的建議不得被自動結案隱藏。

## What Changes

- 自動詢問不再另外重寫問句，改送該建議目前的 `reply_draft`，前綴改為「（助理代回）」。
- 草稿檢查（NFKC 正規化後）：1–500 字；至少含一個「？」；允許換行、英文與短數字；擋網址、`@` 帳號與 email、連續 5 位以上數字（可夾空白或 `-`）、金額（貨幣符號或幣別字樣緊鄰數字）。不通過則不送、記錄 rejected 並立即通知擁有者一次。
- 資格：需有非空且含「？」的草稿（取代「有未回答的待釐清問題」）；同一內容只試一次，草稿內容有變才再試；每張建議最多 3 次。
- 自動送過的建議不被重新評估自動結案；對方結束對話時只停止再送並標示「對方已回覆，等你確認」。
- 介面字樣「已代問 n/3」「助理代問」改為「已代回 n/3」「助理代回」；迴圈防護辨識舊、新兩種前綴。
- 通知維持每小時彙整。

## Non-Goals

- 手動「送出」「代問」、分析產生草稿的方式。
- 開關、白名單、每日 50 次與每聊天每小時 6 次等上限。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `advice-auto-ask`：修改「Eligibility for an automatic question」「Automatic question is sent with limits」「Automatic questions are visible on the Advice」；移除「Question is rewritten in isolation and strictly checked」；新增「Reply draft is strictly checked before an automatic send」「Advice with automatic sends is not auto-resolved」。

## Impact

- Affected specs: advice-auto-ask
- Affected code: services/inbox/autoask.go（ask 改送草稿、移除 Writer 呼叫）、domain/inbox/advice_autoask.go（前綴）、domain/inbox/advice_autoask_question.go（新草稿檢查）、domain/inbox（資格、自動結案判斷）、services/inbox/advice_reeval.go／advice_close.go（不自動結案）、views/js、views/mini（字樣與「對方已回覆，等你確認」標示）
- 測試：domain/inbox、services/inbox、test-views、test-mini、contract-tests