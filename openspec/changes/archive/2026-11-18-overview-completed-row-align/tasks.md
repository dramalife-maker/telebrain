## 1. 對齊

- [x] 1.1 讓總覽「已完成」列的勾選框與標題、完成時間垂直置中對齊，間距與一般待辦列一致（優先重用一般列的結構或 class）。驗證：scripts/test-control-panel.cjs 新增一條測試，展開已完成群組後斷言勾選框與標題的垂直中心差距不超過 2px，且勾選框左緣與一般待辦列勾選框左緣相同（修改前應失敗）；`node scripts/test-control-panel.cjs` 連跑兩次 exit 0；附 1440px 截圖（repo 外）。