## Why

使用者在設定頁以頁面回饋指出：收件匣白名單、大腦分組的 `h2` 與頁面標題重複，並要求聊天、系統分組一併移除。

## What Changes

- 移除設定頁四個分組面板開頭的 `h2`：`聊天`、`收件匣白名單`、`大腦`、`系統`（`src/static/index.html` 的 `data-section-panel` 區塊）。左欄分組名稱與頁面標題仍標示目前分組。
- 首次設定卡片內的 `h2`（例如「貼上 Bot token」）不變。

## Non-Goals (optional)

- 不改其他分組（收件匣規則、Agent、模型、日誌）的標題結構。
- 不改設定頁左欄、儲存列或其他版面。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/static/index.html
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
