## 1. 待辦右鍵選單

- [x] 1.1 符合「Todo context menu」：行事曆（月曆格、選定日明細、未排日期）與總覽的待辦列支援右鍵、選單鍵或 Shift+F10、長按 500ms 開啟選單（編輯、三個狀態 radio、設定類型子選單、取消待辦），沿用既有 API、復原提示與錯誤處理；選單在視窗內、方向鍵／Enter／Escape、外部點擊關閉、焦點返回；排程項目不開啟。驗證：scripts/test-control-panel.cjs 新增測試涵蓋全部 scenario（mock API，修改前失敗），既有測試與 hover 對比測試全過，`node scripts/test-control-panel.cjs` 連跑兩次 exit 0。