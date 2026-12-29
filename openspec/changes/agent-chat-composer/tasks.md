## 1. 共用元件

- [x] 1.1 「Agent chat inputs share one composer」「Enter sends and Shift+Enter adds a line」：在 `views/js/shared/` 新增對話輸入框的共用 JS（自動長高、一行／多行切換、Enter 送出與 Shift+Enter 換行、選字中不送、空白不送），`views/index.html` 與 `views/mini/index.html` 依 `docs/design/frontend.md` 第 2 節的順序載入；`frontend.md` 共用元件表與檔案樹各加一列。驗證：`views/frontend_rules_test.go` 通過（載入順序與共用元件表）。
- [x] 1.2 [after: 1.1] 「Composer is one bar that grows with its text」：`views/css/pages.css` 與 `views/mini/mini.css` 各加同名的一組樣式（圓角長條、一行一列／多行兩列、長高上限、送出鈕圓角方形 accent 底），移掉 `studio-compose`、`inbox-thread-footer` 等舊的輸入框樣式中被取代的部分。驗證：1440 與 390 兩種寬度的截圖。

## 2. 套用

- [x] 2.1 [after: 1.2] 工作室跟 PM 說、任務頁跟 worker 說（含停止鈕）改用共用元件，拿掉 `studios.js` 自己的 `studioSubmitOnEnter`。驗證：`UI_TEST_FILTER=studios npm run test-views` 加「一行同列、Shift+Enter 兩行按鈕到下面、送出後回一列、80 行在框內捲動、無水平溢出」情境（1440、390）。
- [x] 2.2 [after: 1.2] 收件匣建議討論改用共用元件，指令選單照舊。驗證：test-views 加「Enter 送出 `改短一點`、Shift+Enter 不送」情境。
- [x] 2.3 [after: 1.2] Mini App 建議討論的 `<input>` 改 `<textarea>` 並用共用元件，指令選單照舊。驗證：`npm run test-mini` 加「選字中的 Enter 不送（keyCode 229）、Shift+Enter 換行、Enter 送出」情境。

## 3. 收尾

- [x] 3.1 [after: 2.1, 2.2, 2.3] `make test`、`make linter`、`npm run test-views`、`npm run test-mini` 全過；`CHANGELOG.md` Unreleased 加一條使用者看得懂的 Changed。
- [ ] 3.2 [after: 3.1] 擁有者部署後實際試四個輸入框：一行、Shift+Enter 換行、送出，跟參考圖一致。
