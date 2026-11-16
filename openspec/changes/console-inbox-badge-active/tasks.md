## 1. 選取狀態徽章顏色

- [x] 1.1 收件匣分頁選取時徽章改為白字、`rgba(255, 255, 255, 0.2)` 底，未選取不變。驗證：`scripts/test-control-panel.cjs` 新增測試斷言選取時徽章 computed `color` 為 `rgb(255, 255, 255)`、未選取時為原本的顏色；既有測試期望不變；`node scripts/test-control-panel.cjs` 全過；選取與未選取各一張 1440 截圖存 repo 外。
