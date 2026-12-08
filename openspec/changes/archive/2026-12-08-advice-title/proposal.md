## Why

擁有者 2026-12-07 回報主動建議的標題越來越長。現在沒有標題欄位，畫面與通知把 `summary`（prompt 要求「1-2 句概述」）當標題；每次重新評估判 `update` 都重寫 summary，常把前因後果累積進去。

## What Changes

- 分析結果新增 `title`：一句短語，去空白後 1–20 字。
- 初次分析的 `suggest` 必須給 title；超過 20 字截成 20 字並記警告（同 facts 截斷的作法），不算失敗。
- 重新評估的 `update`：title 可省略；省略或空白時沿用原標題；prompt 要求事情沒有轉向時沿用原標題。
- 討論提案（`inbox_advice_propose`）可帶 title。
- 標題顯示在：電腦版清單與詳細頁標題、手機 Mini App 清單與詳細頁標題、Telegram 建議通知第一行、記憶草稿預設標題。summary 留在內文。
- 舊卡片沒有 title：一律以 summary 當標題（API 回傳時補），不回填資料。

## Non-Goals

- 改變 summary 的寫法。
- 擁有者手動改標題的 UI（可經由討論提案改）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-proactive-advice`：新增「Advice has a short title」。

## Impact

- Affected specs: inbox-proactive-advice
- Affected code:
  - 結果格式與驗證：domain/inbox/advice_analysis.go（`AdviceAnalysisResult`、prompt、Validate）
  - 重新評估：domain/inbox/advice_group.go、domain/inbox/advice_reeval.go、套用時沿用標題（database/repository/inbox_advice.go）
  - 提案：services/mcp 的 `inbox_advice_propose`
  - 通知：domain/inbox/advice_format.go
  - API：application/inbox/query/list.go 回傳 `title`
  - 畫面：views/js/inbox/list.js、detail.js、memo.js、views/js/shared/advice-memo.js、views/mini/inbox.js
- 測試與文件：contract-tests、scripts/test-views.cjs、scripts/test-mini.cjs、CHANGELOG.md