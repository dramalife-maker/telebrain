## 1. 實作

- [x] 1.1 落實 `advice-send`「Confirmation before sending」的修改（design「Decisions」前端部分）：桌面與手機已回答的題目不顯示代問，答案晚到時移除。驗證：`scripts/test-views.cjs` 與 `scripts/test-mini.cjs` 涵蓋「Answered question has no ask button」與答案晚到。
- [x] 1.2 自動詢問條件改為「至少一題未回答」，並同步更新 `openspec/changes/advice-auto-ask` 的 design 第 4 條與 spec「Eligibility for an automatic question」，加 Scenario「All questions answered, no automatic question」。驗證：服務測試涵蓋全部已回答不問、部分已回答仍可問。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2] `CHANGELOG.md` Fixed 一句白話（例：已回答的待釐清問題不再顯示「代問」）；`make build`、`make test`、`make linter` 通過，兩套畫面測試全綠。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者打開建議 #184，已回答的題目旁沒有「代問」。（擁有者已驗收 2026-12-07）
