## Problem

設定頁「話題 ID（可選）」輸入錯誤時，存檔結果會比操作者想的寬鬆，而且沒有任何提示：

- 輸入 `12a, 34` 會存成 `[null, 34]`。
- 輸入 `34,` 會存成 `[34, null]`。

`null` 代表允許 General 主話題，所以打錯字或多打逗號，就等於多開放一個話題。

## Root Cause

`src/static/js/core/dom.js` 的 `parseThreadList` 把空白片段和無法解析的片段都轉成 `null`，與明確輸入的 `null` 無法區分。伺服器收到的是合法的 `Option<i64>` 清單，所以不會拒絕。

## Proposed Solution

- 只有字面 `null` 才代表 General，空白片段略過。
- 非整數片段保留原字串，讓編輯狀態仍判定為未儲存，並在送出前攔下。
- `persistSettings` 送出前檢查話題 ID，有錯就標在該列欄位上、切到「聊天」分類，不送 `PUT`，「套用並重啟」也不會繼續。

## Non-Goals (optional)

範圍排除記錄在 `design.md`。

## Success Criteria

- `12a, 34`、`1.5`、`NULL`、`,` 都無法儲存，錯誤顯示在該列「話題 ID」欄位下方，輸入內容保留，且沒有送出 `PUT /settings/api/config`。
- `34,` 存成 `[34]`，不含 `null`。
- `null, 42` 存成 `[null, 42]`；空白欄位省略 `thread_ids`。
- 既有的 `thread_ids: [null]` 顯示為 `null`，存檔後不變。
- `cargo test`、`cargo clippy`、`node scripts/test-control-panel.cjs` 全數通過。

## Impact

- Affected code:
  - Modified: src/static/js/core/dom.js
  - Modified: src/static/js/settings/chat.js
  - Modified: src/static/js/settings/form.js
  - Modified: src/static/js/settings/actions.js
  - Modified: scripts/test-control-panel.cjs
  - Modified: openspec/specs/settings-web-ui/spec.md
