## Why

控制台共用的 `button:hover` 把背景改成深灰 `#3F3F46`，但沒有改文字顏色。自訂成淺底深字、又沒有自己 hover 樣式的按鈕，hover 時變成深灰底配深色字，對比只有 1.0 到 1.7，幾乎看不見。

## What Changes

- 實測 hover 對比不足的按鈕：`#inbox-advice-copy`、`#inbox-advice-dismiss`、`#inbox-cand-dismiss`（1.7）、`.week-day`（1.0）、`#overview-undated-toggle`（1.35）；`#inbox-expired-dismiss-all` 也走同一條共用樣式。修正後 hover 時文字與背景對比至少 4.5。
- 淺底的次要按鈕 hover 改用與 `button.secondary:hover` 一致的淺色背景並保留原文字色；若某按鈕刻意用深色 hover，文字必須同時設為白色。
- 新增回歸測試：在各頁面與收件匣建議、候選、展開的已過期組等狀態下，逐一 hover 可見且未停用的按鈕，斷言文字與背景對比不低於 4.5。

## Non-Goals

- 不改共用 `button:hover` 這條全域規則本身的顏色，也不重做按鈕設計。
- 不處理 focus、active、disabled 狀態的樣式。

## Impact

- Affected specs: none
- Affected code: src/static/css/pages.css、scripts/test-control-panel.cjs