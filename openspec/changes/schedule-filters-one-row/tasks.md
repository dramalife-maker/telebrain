## 1. 實作

- [x] 1.1 落實 Requirement「Schedule list with status filters」：`views/js/schedule/list.js` 的篩選按鈕顯示短名稱（全部、啟用、暫停、失敗、結束）加淡色數字（數字放在獨立的 span），`aria-label` 為完整狀態名稱加數字；內部狀態名稱、狀態標籤與空清單文字不變。`views/css/pages.css` 讓 `#schedule-list-filters` 不換行、數字淡色（選中時用淺色）、間距縮小，追蹤事項的 `#followup-filters` 外觀不變。驗證：`scripts/test-views.cjs` 既有的篩選文字斷言改為新文字並斷言 aria-label，新增情境「1874 寬時五個篩選同一排」（比對各按鈕的 offsetTop 相同）；`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [ ] 2.1 [after: 1.1] 重啟後打開自動化 → 排程，狀態篩選排成一排，文字為全部／啟用／暫停／失敗／結束加數字。
