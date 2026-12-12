## 1. 實作

- [x] 1.1 收件匣 prompt 統一用 owner、略過規則改英文、update 規則共用（proposal「What Changes」）。驗證：domain/inbox 既有 prompt 測試照新字句更新後通過。
- [x] 1.2 排程草稿 prompt 說明一次性時間與自足的 agent 指令。驗證：情境「One-time schedule puts its time in cron」「Agent instruction stands alone」。
- [x] 1.3 排程觸發 prompt 的格式規則只講一次並加上第一行與長度。驗證：情境「Scheduled run prompt states its format once」。

## 2. 整體驗證

- [x] 2.1 [after: 1.1, 1.2, 1.3] `make build`、`make test`、`make linter`、契約測試通過；`CHANGELOG.md` Changed 一句白話。 2026-12-12 pm2 合併 PR #4 時驗收（build、test、契約全過）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 用一句話建一次性排程，確認時間正確；觀察幾天排程結果的第一行是結論。 2026-12-12 擁有者指示封存，觀察項目未逐項確認。
