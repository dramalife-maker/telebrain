## Context

- 「已回答」來自建議的 `answers_json`，以題號為鍵。thread API 會回傳，前端用它在題目旁顯示「✓ 已回答」與答案（桌面版是 detail.js 的 `updateAdviceDetailAnswers`，手機版是對應的畫面）。
- 代問按鈕由 `views/js/inbox/send.js` 與 `views/mini/send.js` 加在每一題旁邊。
- 自動詢問的符合條件（`advice-auto-ask` design 第 4 條）目前只要求「至少一題非空白的待釐清問題」。

## Decisions

- 前端畫代問按鈕時，先查該題在答案資料裡有沒有非空白的答案，有就不畫。答案稍後才載入，或之後才變成已回答時，要重畫或移除該題的按鈕（與「✓ 已回答」標記同一個時機）。
- 自動詢問的第 4 條改成：至少一題非空白、而且沒有答案的待釐清問題。所有題目都已回答就不符合條件。
- 同步修改 `openspec/changes/advice-auto-ask` 的 design 第 4 條與 spec「Eligibility for an automatic question」的文字，並加一個 Scenario「All questions answered, no automatic question」。

## Implementation Contract

- **行為**：
  - 已回答的題目不顯示代問。
  - 全部題目都已回答時不自動詢問。
- **驗收**：
  - `scripts/test-views.cjs` 與 `scripts/test-mini.cjs` 涵蓋「Answered question has no ask button」，含答案晚到時按鈕會被移除。
  - 自動詢問服務測試涵蓋「全部已回答不問」與「部分已回答仍可問」。
- **範圍**：只有顯示條件與自動詢問的符合條件。
