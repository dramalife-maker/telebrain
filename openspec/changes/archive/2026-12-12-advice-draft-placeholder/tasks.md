## 1. 實作

- [x] 1.1 三個分析 prompt 共用 `draftPlaceholderRule`，討論附註加中文規則（proposal「What Changes」）。驗證：情境「Draft prompts ask for placeholders」「Note asks for placeholders」。

## 2. 整體驗證

- [x] 2.1 [after: 1.1] `make build`、`make test`、`make linter` 通過；`CHANGELOG.md` Changed 一句白話。 2026-12-12 pm2 合併 PR #4 時驗收（build、test、契約全過）。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 觀察幾天新的建議：缺資訊的草稿出現 `[請填入…]`，不再自己編日期或數字。 2026-12-12 擁有者指示封存，觀察項目未逐項確認。
