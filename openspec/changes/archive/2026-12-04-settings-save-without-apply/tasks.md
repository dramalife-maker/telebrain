## 1. 底部條按鈕

- [x] 1.1 落實 `settings-web-ui`「Settings save bar and pending notice」：設定頁與心跳區底部條加 `儲存`（呼叫既有只存檔流程，不開對話框、不送套用）；沒有未存變更、只剩待套用時隱藏 `儲存`、主按鈕顯示 `套用`，仍開既有重啟確認對話框且只送套用。驗證：`scripts/test-views.cjs` 新增情境涵蓋「Save without restart」「Apply pending changes later」，既有「Cancel apply」「Pending bar after reload」仍通過。

## 2. 文件與驗證

- [x] 2.1 [after: 1.1] `CHANGELOG.md` Unreleased 一句白話；`scripts/test-views.cjs` 全部通過。

## 3. 擁有者驗收

- [x] 3.1 [after: 2.1] 擁有者在 Agent 頁連續改兩次擅長，各按 `儲存`，不出現重啟對話框；最後按 `套用` 確認後重啟一次，兩次修改都生效。（擁有者已驗收 2026-12-04）

