## 1. 待辦列與快速新增

- [x] 1.1 符合「Todo row details」與「Quick add todo」：總覽與行事曆的待辦列顯示顯示標題（title 為空時用 content）、類型標籤、`M/D 開始`（含時間）與內文標示，不改變位置與排序；快速新增第一行送 title、其餘送 content，行內輸入框送 title。驗證：scripts/test-control-panel.cjs 新增測試涵蓋兩個 requirement 的 scenario（mock API 斷言請求內容與列文字），`node scripts/test-control-panel.cjs` 全過。

## 2. 編輯對話框

- [x] 2.1 [after: 1.1] 符合「Todo editor dialog」：點標題開啟 `編輯待辦` modal（標題、內文、類型、開始與期限的日期與選填時間、唯讀來源與完成時間），只送改動欄位、清除送 null、無改動不送請求、標題空白與只有時間沒有日期時阻擋、API 錯誤保留輸入、取消或 Escape 有改動時先問 `放棄修改？`、焦點進出正確、狀態控制不開啟編輯。驗證：scripts/test-control-panel.cjs 新增測試涵蓋全部 scenario，`node scripts/test-control-panel.cjs` 全過。