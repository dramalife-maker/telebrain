## Why

擁有者逐頁目視控制台時提出兩處樣式不一致：設定側欄的搜尋列與情境頁的搜尋框風格不同；收件匣清單上方的摘要時間擠在一行不好讀。

## What Changes

- 設定側欄上方拿掉現有「搜尋設定」標籤列（`.settings-list-heading` 內的 label 與輸入框），改用與情境頁清單相同的搜尋框元件與樣式（同 class、尺寸、placeholder 寫法、放大鏡或無標籤的呈現方式），搜尋行為不變。
- 收件匣清單上方的摘要時間（`#inbox-digest-line`）分成兩行：第一行「上次摘要 …」，第二行「下一次 …」；只有其中一項時只顯示該行。

## Non-Goals

- 不改設定搜尋的比對邏輯與結果呈現。
- 不改摘要排程或摘要內容。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: views/index.html, views/css/pages.css, views/js/settings/（設定側欄搜尋）, views/js/inbox/list.js（摘要行）, scripts/test-views.cjs, CHANGELOG.md
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes

