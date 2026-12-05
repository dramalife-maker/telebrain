## Problem

在控制台設定頁按「儲存」或「儲存並套用」時，沒有出現在畫面上的設定（例如 `brain.doc_download_retention_hours`）會被寫回預設值（168）。原值不是預設值時，只改一個無關的開關也會被標成待套用。

## Root Cause

`views/js/settings/form.js` 的 `collect()` 只依畫面欄位重新組出整份設定送給 `PUT /settings/api/config`，畫面沒有欄位的鍵不會出現在送出的內容裡；伺服器把缺少的鍵當成預設值存回。

## Proposed Solution

`collect()` 以最近一次從伺服器讀到或儲存成功的完整設定（`savedConfig`）的深複製為底，再用畫面欄位覆蓋，讓沒有畫面欄位的鍵原樣送回。這從送出端消除缺鍵，畫面上有欄位的設定行為不變。

## Non-Goals

- 不改伺服器 `PUT` 的整份取代語意。
- 不為 `doc_download_retention_hours` 加畫面欄位。

## Success Criteria

- 載入時 `brain.doc_download_retention_hours` 為 72，只改收件匣頁籤開關後儲存，伺服器收到的值仍是 72，且不標成待套用。
- 畫面有欄位的設定照常以畫面值送出。

## Impact

- Affected specs: settings-web-ui
- Affected code:
  - Modified: views/js/settings/form.js, scripts/test-views.cjs, CHANGELOG.md
  - New: (none)
  - Removed: (none)

