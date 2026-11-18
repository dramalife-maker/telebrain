## 1. 標題與 id 間距

- [x] 1.1 讓行事曆選定日明細與未排日期的待辦列，標題與 id（及類型、開始標籤）之間的水平間距與總覽待辦列相同。驗證：scripts/test-control-panel.cjs 新增測試，在行事曆選定日明細量測標題右緣到 id 左緣的距離，斷言大於 0 且與總覽同一筆待辦的間距相差不超過 1px（修改前應失敗）；既有測試全過；`node scripts/test-control-panel.cjs` 連跑兩次 exit 0；附行事曆 1440px 截圖（repo 外）。