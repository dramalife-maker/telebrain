## Why

契約測試 `Test_Heartbeat_MissingFile_Skips` 偶發回 `skipped/heartbeat_unavailable`。原因是啟動順序：問候訊息（harness 以它判斷就緒）先送出，心跳 `Handle.Attach` 才執行（`services/conversation/heartbeat.go`）。這段空窗內的 tick 會被當成沒有心跳；正式環境在這段空窗觸發的心跳也會被跳過。紀錄見 `.claude/docs/problems/go-heartbeat-tick-attach-race.md`。

## What Changes

- 心跳必須在送出啟動問候之前附掛完成。如果調整啟動順序不可行，就讓 tick 等附掛完成，最多等到該次啟動結束為止。
- 增加決定性測試：注入延遲附掛，證明問候之後立刻打 tick 仍會得到心跳本身的結果。

## Impact

- 影響規格：`go-heartbeat-followups`。
- 影響程式：`services/conversation`（啟動順序）、必要時 `services/heartbeat`、`controllers/testticks`；`contract-tests/` 只在需要決定性契約情境時補。
