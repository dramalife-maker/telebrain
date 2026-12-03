## Why

擁有者回報：自動化 → 排程列表上方的狀態篩選（全部、啟用中、已暫停、上次失敗、已結束）在一般寬度下排成兩排。擁有者看過三種原型後選了「縮短文字」。

## What Changes

- 排程篩選的顯示文字縮短為 `全部`、`啟用`、`暫停`、`失敗`、`結束`，數字以淡色顯示在名稱後，整列不換行。
- 每個篩選的無障礙名稱仍是完整名稱加數字（例如 `上次失敗 1`）。
- 排程按鈕上的狀態標籤、空清單文字（`沒有「已暫停」的排程。`）維持完整名稱。

## Non-Goals

- 不改追蹤事項的篩選（只有三個且已是一排）。
- 不改篩選邏輯與狀態判定。

## Capabilities

### New Capabilities

（無）

### Modified Capabilities

- `schedule-console`: 「Schedule list with status filters」的篩選顯示文字改為短名稱，數字淡色，整列一排，無障礙名稱保留完整名稱。

## Impact

- 影響程式：views/js/schedule/list.js（篩選按鈕文字與 aria-label）、views/css/pages.css（篩選列不換行、數字淡色、間距）、scripts/test-views.cjs（既有斷言改為新文字）。
