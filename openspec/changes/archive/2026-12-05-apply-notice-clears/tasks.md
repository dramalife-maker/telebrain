## 1. 修正

- [x] 1.1 落實 `settings-web-ui`「Apply notice clears after the service recovers」：`runSettingsAction` 送出套用後記住該次提示；`views/js/shell/status.js` 收到狀態（輪詢或即時事件）恢復時清除該次套用提示與 `#reconnect-notice`、顯示「設定已套用」約 4 秒後清除；回到 `setup` 或錯誤時改顯示錯誤提示；提示已被其他內容取代時不清除。驗證：`scripts/test-views.cjs` 先寫失敗測試（套用後狀態恢復，提示仍在）再修正，涵蓋「Notice clears after restart」「Recovery fails」「Later notice is kept」。
- [x] 1.2 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話；`scripts/test-views.cjs` 全部通過。

## 2. 擁有者驗收

- [x] 2.1 [after: 1.2] 擁有者在設定頁按「套用」，重啟完成後提示自動消失並短暫顯示「設定已套用」。（擁有者已驗收 2026-12-05）

