## Why

回覆草稿常常多出擁有者不該填的空格。例：草稿已經問對方「規格文件大約什麼時候會完成？」，後面又寫 `[請填入預計完成日期]`，那個日期是對方要回答的。有空格的草稿不能送出，自動詢問也會被擋（code=placeholder）。

提示只說「訊息沒給的資訊不要猜，寫成空格」，沒說是誰該提供。背景分析改用 haiku 後更常照字面做。

## What Changes

- 空格只用在擁有者該提供的資訊；問對方的事只寫問句，不加空格。
- 初次分析、單則重新評估、話題群組重新評估與建議討論附註都改。

用 5 則虛構訊息、haiku、各 3 次比較新舊規則（2026-12-16）：該問對方的 3 則，多餘空格從 5/9 降到 0/9；該擁有者提供的 2 則，空格仍在（舊 6/6、新 5/6，少的那次沒有編造資訊）。

## Non-Goals

- 不換分析用的模型。
- 不加程式端的空格偵測或自動刪除；送出與自動詢問對空格的檢查不變。
- 不改已產生的草稿。

## Impact

- Affected specs: inbox-proactive-advice、inbox-advice-thread（各 MODIFIED 一條）
- Affected code: `domain/inbox/advice_analysis.go`（`draftPlaceholderRule`）、`domain/inbox/advice_discussion.go`（`DiscussionNote`）
