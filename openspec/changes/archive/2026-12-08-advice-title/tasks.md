## 1. 結果與驗證

- [x] 1.1 落實「Advice has a short title」的結果格式、prompt 與驗證（初次分析、重新評估、提案；design「Decisions」）。驗證：domain 測試涵蓋「Long title is cut」、suggest 缺 title 失敗、skip／duplicate 有 title 失敗、重新評估與提案的 title 規則。

## 2. 儲存與 API

- [x] 2.1 [after: 1.1] 重新評估套用時空白 title 沿用原值；API 回傳顯示標題。驗證：暫存 DB 測試涵蓋「Update without a title keeps the title」「Old Advice without a title shows its summary」。

## 3. 通知與畫面

- [x] 3.1 [after: 2.1] Telegram 通知第一行帶標題；電腦版與 Mini App 清單、詳細頁標題、記憶草稿預設標題改用 title，內文留 summary。驗證：格式測試與 `scripts/test-views.cjs`、`scripts/test-mini.cjs` 涵蓋「New Advice shows its title」。

## 4. 整體驗證

- [x] 4.1 [after: 3.1] 契約測試（`GOWORK=off`）全綠；`CHANGELOG.md` Changed 一句白話（主動建議多了一行短標題，摘要放在內文）；`make build`、`make test`、`make linter` 通過。

## 5. 擁有者驗收

- [x] 5.1 [after: 4.1] 擁有者看到新建議有短標題，重新評估更新後標題沒有變長。（擁有者已驗收 2026-12-08）