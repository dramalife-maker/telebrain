## 1. 請求工具

- [x] 1.1 `core/request.js` 的 `requestJSON` 與 `RequestError`。
- [x] 1.2 六個請求包裝改用它；待辦、下一步清單、建議討論與建立排程的一般請求改用它。驗證：`scripts/test-views.cjs` 全部通過。

## 2. 抽屜外殼

- [x] 2.1 `shell/drawer.js` 的 `setupDrawer` 與 `confirmDiscardChanges`；記憶、Agent、心跳抽屜改用 `setupDrawer`，外部同步與待辦編輯改用 `confirmDiscardChanges`。驗證：`agent home: closing the drawer with unsaved changes asks first`、`escape with unsaved connector changes asks before closing` 與記憶、心跳抽屜的案例。

## 3. 文件與檢查

- [x] 3.1 `docs/design/frontend.md`。
- [x] 3.2 `make test`、`make linter`、`node scripts/test-views.cjs`（`TZ=Asia/Taipei`）。
