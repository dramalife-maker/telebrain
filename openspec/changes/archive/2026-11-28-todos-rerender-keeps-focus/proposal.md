## Why

`scripts/test-views.cjs` 的待辦畫面有兩條偶發失敗，紀錄見 `.claude/docs/problems/views-todos-rerender-flaky.md`。

- 「todo context menu covers status…」已經有決定性重現：扣住改類型的 PATCH 回應，等焦點落到標題後再放行，回應觸發的清單重繪會讓焦點消失，Shift+F10 打不開右鍵選單。這是產品行為：用鍵盤操作的使用者在重繪後會失去焦點。
- 「todo editor dialog style」偶發開始日期與時間不在同一列，還沒有決定性重現。

## What Changes

- 待辦清單重繪時，重繪前有焦點的元素如果還在畫面上（同一筆待辦、同一個欄位），重繪後焦點要回到它身上。
- 為 dialog 版面偶發找出決定性重現，例如注入字型或樣式載入延遲；確認原因後再修，或記錄為測試等待條件的問題。

## Impact

- 影響規格：`daily-planning`。
- 影響程式：`views/js/planning/`（待辦清單渲染）、`scripts/test-views.cjs`。
- 不改後端。
