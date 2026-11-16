## 1. 移除頁面標題

- [x] 1.1 總覽與行事曆的 `h1` 改為視覺隱藏（`.visually-hidden`）、移除兩頁的 `.page-description`，頁面上方不留空白。驗證：`scripts/test-control-panel.cjs` 新增測試斷言兩頁 `h1` 仍在文件中且視覺隱藏、`.page-description` 不存在；既有測試若斷言這兩個標題可見或說明文字存在，依 proposal 改寫，其他期望不變；`node scripts/test-control-panel.cjs` 全過；1440 與 390 截圖（repo 外）確認頂端直接是週列／月曆、無水平溢位。
