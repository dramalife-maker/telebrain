# pm1 待派工項

工人忙碌或尚未決定開工的項目；派出後刪掉該項。

- [ ] 工作室頁的訊息看不到（2026-12-21 五號回報，已查證）：等 pm2 收完 `studio-notice-delivery` 4.1–4.3 的 commit 再派，兩者都改 `studios.js`。
  - 現況：`#banner` 在 `#view-settings` 裡，切到工作室時隱藏；`views/js/studios/studios.js` 有 10 處 `showBanner`（暫停、停止、接續、刪除、回答、重開 PM 等），成功與失敗訊息都看不到。其他工具頁沒有用 `showBanner`。
  - 做法：工作室頁有自己的狀態列（`role=status`／錯誤 `role=alert`），取代這 10 處，並收回 4.1 暫放在 `#studio-compose-error` 的錯誤。
  - 驗證：test-views 斷言各動作失敗時文字真的可見（visible），不只是元素有內容。
