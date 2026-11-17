## Why

收件匣的「已過期」組會一直累積超過 7 天的候選與建議，目前只能逐筆略過，越積越多。

## What Changes

- 「已過期」組展開後，在清單上方提供 `全部略過` 按鈕。
- 按下後先以確認對話框確認，再把組內所有過期的候選與建議逐一送出既有的略過請求，並從清單移除。
- 完成後顯示共用的復原提示 `已略過 <n> 則過期項目`，`復原` 會把這批全部還原。
- 部分失敗時，失敗的項目留在組內，並顯示失敗筆數。
- 只用既有的略過／復原 API，不改後端。

## Non-Goals

- 不改過期門檻（7 天），不自動略過。
- 不提供勾選任意項目的批次操作，不影響未過期的項目。
- 不新增批次 API，不從資料庫刪除資料。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `inbox-console`：「已過期」組新增全部略過與整批復原。

## Impact

- 前端：src/static/js/inbox/list.js（與收件匣相關的 inbox JS）、src/static/css/pages.css、src/static/index.html（若需要確認對話框標記）。
- 測試：scripts/test-control-panel.cjs。