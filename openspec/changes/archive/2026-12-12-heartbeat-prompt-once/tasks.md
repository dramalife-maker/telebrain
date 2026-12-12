## 1. 實作

- [x] 1.1 run 的開場說一次心跳是什麼與出口，三種心跳 prompt 不再重說；一般提醒的事實包 `<facts>`、加格式（proposal「What Changes」）。驗證：情境「Heartbeat run says what it is once」「Two findings make one message」「Findings are data in a facts block」「File with content is embedded in the prompt」。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter`、契約測試通過；`CHANGELOG.md` Changed 一句白話。 2026-12-12 pm2 合併 PR #4 時驗收（build、test、契約全過）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 觀察幾天心跳提醒：第一行就是最要緊的事、整則不超過 10 行，沒事時照樣不發訊息。 2026-12-12 擁有者指示封存，觀察項目未逐項確認。
