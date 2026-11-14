## 1. 導覽與骨架

- [x] 1.1 實作修改後的「Top navigation bar」與「Selected inbox item in the URL」的路由：`index.html` 導覽在行事曆與排程之間加 `收件匣`（`data-tool="inbox"`）與徽章元素、新增 `#view-inbox` 雙欄面板；`resolveView`／`writeView` 支援 `inbox` 與 `candidate-<id>|advice-<id>` section（設計「網址與輪詢」）；`refreshShell` 呼叫 `GET /api/inbox` 以 `updateInboxBadge` 更新徽章。驗證：`scripts/test-control-panel.cjs` 涵蓋 Inbox badge（3、0 與 `enabled: false` 不顯示）、導覽順序、既有導覽測試改為六項的期望（此為規格變更，允許調整）。

## 2. 清單與詳情

- [x] 2.1 [after: 1.1] 實作「Inbox list」：新增 `src/static/js/inbox/list.js`（摘要行、待確認／建議分組、原生 `details` 的已過期分組（設計「已過期用原生 details」）、列樣式依 design 的 Design Source、都處理完了、未啟用狀態、載入失敗）。驗證：測試涵蓋 Expired items are collapsed、Nothing left、未啟用、未知 section 選第一筆。
- [x] 2.2 [after: 2.1] 實作「Candidate detail and add to todos」：新增 `src/static/js/inbox/detail.js` 的候選詳情與加入待辦（設計「處理中狀態」）。驗證：測試涵蓋 Add while browsing、Sink failure、504 補充文字、400 重新載入、成功後選下一筆。
- [x] 2.3 [after: 2.2] 實作「Advice detail」：建議詳情各段、草稿占位標示與數量（設計「草稿占位標示」，以文字節點組裝）、複製草稿（設計「複製草稿」）。驗證：測試涵蓋 Placeholders are counted、Clipboard denied、複製成功、草稿含 `<b>` 時以文字顯示。

## 3. 略過與復原

- [x] 3.1 [after: 2.3] 實作「Dismiss and restore inbox items」：`showTodoToast` 改為全站共用並在焦點位於提示內時暫停倒數（設計「復原提示共用」），候選與建議的略過與復原。驗證：測試涵蓋 Undo a dismiss、Focus keeps the notice、建議略過與復原；總覽既有復原提示測試期望值不變且通過。

## 4. 文件與驗收

- [x] 4.1 [after: 3.1] `docs/design/frontend.md` 加入 `inbox/` 檔案與載入順序；`docs/design/implementation-gap.md` 收件匣節標示頁面完成、討論面板待 `inbox-advice-thread`；`node scripts/test-control-panel.cjs` 與 `cargo test` 通過；以真實後端只讀開啟收件匣頁（不得按加入、略過或復原），1440／1024／390 截圖存 repo 外並確認無文件層級水平溢位。
