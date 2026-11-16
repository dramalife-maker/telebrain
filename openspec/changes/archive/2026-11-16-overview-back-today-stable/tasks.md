## 1. 回到今天不造成位移

- [x] 1.1 「回到今天」選今天時改為 `visibility: hidden`（保留空間、不可聚焦），選其他日時可見。驗證：`scripts/test-control-panel.cjs` 新增測試斷言選今天與選其他日時「完整月曆 →」x 座標相同、選今天時按鈕 `visibility: hidden` 且 Tab 不會停在它、選其他日時按下可回到今天；既有測試若斷言此按鈕 `hidden` 屬性，改為斷言 `visibility`（行為等價改寫），其他期望不變；`node scripts/test-control-panel.cjs` 全過。
