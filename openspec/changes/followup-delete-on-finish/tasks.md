## 1. 實作

- [x] 1.1 落實修改後的「Brain can create cancel and list followups via MCP」與「Completing a followup notifies the resident brain with the final result only」（design「Decisions」）。驗證：repository 與 services/brain 測試涵蓋「followup_cancel stops further runs」「Complete while brain is idle injects immediately」「Complete while brain is busy queues then drains」「Failed delivery keeps the followup」。
- [x] 1.2 [after: 1.1] 落實「Abandoned followups are deleted and old finished rows are cleaned once」：一次性清理 migration與放棄即刪除（design「Decisions」「一次性清理 migration」）。驗證：migration 測試涵蓋「Cleanup keeps undelivered results」與 design 列的案例，只用暫存 DB。
- [x] 1.3 [after: 1.2] 部署前把要刪的 id 交擁有者確認（pm2 不得在確認前部署到正式環境）。2026-12-09 擁有者確認 #1、#2 可刪；之後新增的 followup 依同一刪除條件處理。

## 2. 整體驗證

- [x] 2.1 [after: 1.2] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Changed 一句白話（followup 完成或取消後就從清單移除）；`make build`、`make test`、`make linter` 通過。

## 3. 擁有者驗收

- [ ] 3.1 [after: 2.1] 擁有者看到 followup 完成或取消後，`followup_list` 不再列出它，且完成結果仍有回報到對話。