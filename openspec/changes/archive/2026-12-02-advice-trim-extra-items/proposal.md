## Why

2026-12-02 09:31 正式 log：`inbox advice analysis failed batch=169 facts 超過 5 項上限（目前 6 項）`。模型多給一條 fact，`domain/inbox/advice_analysis.go` 的 `Validate` 就讓整批分析失敗，這批訊息沒有產生主動建議。擁有者 2026-12-02 決定：超過上限時保留前 5 項並記警告，不讓整批失敗；提示詞更明確寫出上限。

## What Changes

- 分析結果的 `facts` 或 `questions` 超過 `MaxArrayItems`（5）時，保留前 5 項、丟棄其餘，記一筆警告（含 batch id、欄位名、原本項數，不含內容），再照常驗證其他規則（總字數上限、決策必填欄位等）。
- 分析提示詞明確寫出 facts 與 questions 各最多 5 項。
- 其他驗證失敗照舊讓該批失敗。

## Non-Goals

- 提高上限、截斷超過總字數上限的結果。

## Impact

- 影響規格：`inbox-proactive-advice`。
- 影響程式：`domain/inbox/advice_analysis.go`（及其測試）、組提示詞的地方（`services/inbox` 或 `domain/inbox`）。
