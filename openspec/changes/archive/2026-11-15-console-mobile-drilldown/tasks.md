## 1. 共用模組與 CSS

- [x] 1.1 實作修改後「List-detail layout」的共用部分（設計「共用控制模組」「隱藏欄」）：新增 `src/static/js/shell/drilldown.js`（`drilldownOpen`、`drilldownBack`、`isDrilldownViewport`、`popstate` 與 `matchMedia` 處理），`index.html` 依設計的位置載入；`pages.css` 新增 640px 以下的單欄顯示規則（799px 的堆疊斷點不動）。驗證：`scripts/test-control-panel.cjs` 以排程頁測試 Phone drills into an item 與 Back returns to the list（返回鈕與 `page.goBack()` 各一）、700 寬 Medium window stacks、1440 寬雙欄。

## 2. 各工具掛勾

- [x] 2.1 [after: 1.1] 排程與收件匣：詳情頂端加返回鈕（設計「返回鈕」）、使用者主動選取時呼叫 `drilldownOpen`、網址還原與輪詢不呼叫。驗證：測試 390 寬兩工具的返回文字（`← 排程`、`← 收件匣`）、網址帶選取直接開詳情、輪詢不新增瀏覽紀錄。
- [x] 2.2 [after: 2.1] 設定與情境：同上掛勾與返回鈕。驗證：測試 `← 設定`、`← 情境`、焦點回到原項目、隱藏欄不在焦點順序、從 390 調到 1440 保留選取。

## 3. 文件與驗收

- [x] 3.1 [after: 2.2] `docs/design/console.md` 移除 §1 的手機版待辦並描述點進去／返回規則、`docs/design/frontend.md` 加入 `shell/drilldown.js`；既有測試期望值除「390 寬清單在詳情上方」類斷言（改 700 寬或點進去斷言）外不變；`node scripts/test-control-panel.cjs` 與 `cargo test` 通過；390／900／1024／1440 截圖存 repo 外、無文件層級水平溢位。

