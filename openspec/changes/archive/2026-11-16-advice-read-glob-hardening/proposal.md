## Why

自動安全檢查指出 `src/brain.rs` 的 `glob_escapes` 只把完整等於 `..` 的路徑片段視為越界；含大括號展開的檔名樣式（例如 `{..,x}/secret`、`{../other}/*`）在 glob 展開後可跳出專案資料夾，卻不會被判定越界，使建議討論輪次的唯讀範圍可被繞過。

## What Changes

- `glob_escapes` 改為保守判定：樣式中出現子字串 `..`、或含 `{`、`}` 任一字元、或以 `/`、`\`、磁碟代號開頭，即視為越界（`ask_paths` 回 `None`，請求被拒絕並寫稽核）。
- 新增測試：`{..,x}/secret`、`{../other}/*`、`a/..b`（子字串）、`**/*.{ts,js}`（含大括號，保守拒絕）皆判定越界；`src/**/*.ts`、`*.md` 仍不越界。

## Non-Goals (optional)

- 不改其他權限判斷、一般對話行為或路徑前綴比較。

## Impact

- Affected specs: none
- Affected code:
  - New: (none)
  - Modified: src/brain.rs
  - Removed: (none)
- Compatibility: no capability-level observable behavior changes
