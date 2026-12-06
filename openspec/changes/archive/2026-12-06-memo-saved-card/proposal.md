## Why

擁有者 2026-12-06 實測：在待辦卡按「記下來」後再打開，紫色記憶草稿仍在、按鈕列仍有「記下來」，只多一行「已記下：#xx」，看起來像沒存到，相似記憶裡甚至出現「取代 #xx（剛存的那筆）」。擁有者確認原型 `dist/proto/memo-saved.html`：記下後改顯示綠色「已記下」卡。

## What Changes

- 建議已有記憶（`memories` 非空）時：
  - 每筆顯示一張綠色「✓ 已記下 #id」卡，內容是實際存進去的標題、內容、標籤、有效期。桌面版右上加「在情境頁查看」，手機版不放。
  - 紫色草稿卡與「新增／取代」選項不顯示，按鈕列不再有「記下來」。
  - 最後一張綠卡右下有小按鈕「＋ 再記一筆」，按下展開以草稿（或摘要）預填的表單，送出後多一張綠卡。
- 相似記憶清單排除這張建議自己存過的記憶。
- 已記下卡的內容取自既有的記憶 API（桌面 `/api/memories`、手機 `/mini/api/memories`），後端不改。
- 桌面版與手機版都改。

## Non-Goals

- 後端 API 或資料表變更。
- 編輯已存的記憶（到情境頁改）。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `inbox-console`: 「Advice memo draft and save」改為記下後顯示已記下卡。

手機版行為直接改在尚未封存的手機畫面變更（openspec/changes/mini-app-ui）的 spec 文字裡。

## Impact

- Affected specs: inbox-console；openspec/changes/mini-app-ui/specs/mini-app-ui/spec.md（文字更新）
- Affected code: views/js/inbox/memo.js, views/js/inbox/detail.js, views/css/pages.css, views/mini/inbox.js（與相關 CSS）, scripts/test-views.cjs, scripts/test-mini.cjs, CHANGELOG.md
