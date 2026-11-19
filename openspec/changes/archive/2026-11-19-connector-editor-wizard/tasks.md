## 1. 抽屜容器

- [x] 1.1 落實 design「抽屜容器」：先讀 `docs/design/frontend.md`；把 `#todo-sync-editor` 移入右側抽屜（`role="dialog"`、`aria-modal`、標題、關閉按鈕、遮罩、寬度與 720px 以下全螢幕、焦點進出與 Tab 限制、reduced-motion 無動畫），保留所有既有欄位 id；`新增連接器` 與清單的編輯按鈕改為開啟抽屜。驗證：`scripts/test-control-panel.cjs` 新增「新增開啟抽屜、焦點在名稱、頁面無內嵌編輯器」與「關閉後焦點回到觸發按鈕」案例（修改前失敗）；既有連接器相關測試只調整開啟方式後仍通過。

## 2. 步驟精靈

- [x] 2.1 落實 Requirement「Connector editor as a step wizard in a side drawer」與 design「五個步驟與欄位歸屬」「步驟導覽」：把欄位分配到 5 步、狀態 2×2 格線、步驟列（新增只能點已到過、編輯全可點）、固定底部列、第 1 步必填檢查、第 5 步摘要與 `修改` 連結。驗證：控制台新增「第 1 步必填」「新增時未到步驟停用」「編輯可跳到任一步」「摘要顯示不更新與不同步」案例（修改前失敗）。 [after: 1.1]
- [x] 2.2 落實 design「AI 填寫與錯誤導向」「關閉與未儲存變更」：AI 填寫成功跳第 2 步並把 notes／參數提示放到對應步驟；儲存 400 依錯誤歸屬跳步；有未儲存變更時關閉先確認。驗證：控制台新增「AI 填寫後在第 2 步」「佔位符錯誤跳第 2 步」「Esc 出現放棄確認且取消後仍在抽屜」案例（修改前失敗）；附 1440px 與 390px 截圖（repo 外）。 [after: 2.1]

## 3. 整體驗證

- [x] 3.1 執行 `node scripts/test-control-panel.cjs` 連跑兩次（exit 0）與 `cargo test --lib`（確認未受影響），回報實際數字與截圖路徑。 [after: 2.2]
