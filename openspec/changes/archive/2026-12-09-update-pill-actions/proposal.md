## Why

擁有者 2026-12-09 回報：頂端「有新版 vX」膠囊按下會跳到「設定 › 更新」，要再按一次才下載；下載完「重新啟動並更新」也一樣跳頁。希望按膠囊就原地執行。

## What Changes

- 「有新版 vX」：按下不跳頁，直接開始下載（同設定頁的 `POST /settings/api/update/download`），膠囊接著顯示「下載中 N%」。
- 「下載中 N%」：按下不做事（不跳頁），tooltip「下載中，完成後按一下重新啟動」。
- 「重新啟動並更新」：按下不跳頁，直接重新啟動（同設定頁的 `POST /settings/api/update/restart`），膠囊顯示「重新啟動中…」並停用。
- 動作失敗：膠囊短暫顯示「更新失敗」，tooltip 為錯誤原因，3 秒後回到原狀態，可再按重試。
- 「設定 › 更新」頁不變（看完整說明、略過、自動檢查仍在那裡）。

## Non-Goals

- 更新流程（下載、驗證、重啟、回滾）本身。
- 重新啟動前的確認（擁有者要求直接重啟）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `desktop-self-update`：修改「Update notice in the console」（移除「按膠囊開設定頁」的規定與情境）；新增「Top bar pill acts in place」。

## Impact

- Affected specs: desktop-self-update
- Affected code: views/js/shell/nav.js（膠囊點擊）、views/js/shell/status.js（狀態文字、失敗顯示）、可能抽出 views/js/settings/updates.js 的請求函式共用
- 測試：scripts/test-views.cjs