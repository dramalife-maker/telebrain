## Summary

把控制台前端從單一 `src/settings/page.html` 拆到 `src/static/`（`index.html`、`css/`、`js/` 依工具分資料夾），由 `rust-embed` 提供，並把 Rust 測試改成逐檔斷言。畫面與行為不變。

## Motivation

`page.html` 目前 3,244 行（`wc -l` 量測），同時放 CSS、HTML、JS，後續還有 `console-overview-calendar`、`console-inbox` 等多個頁面變更要改同一個檔案。現在每次改前端都要重編 Rust，沒有檔案邊界，測試也只能對整包字串做比對。

## Proposed Solution

- `src/static/` 放 `index.html`、`css/`、`js/`；`js/` 依工具分 `core`、`shell`、`planning`、`schedule`、`data`、`settings`，`js/app.js` 最後載入。
- 維持原生 JS 與 classic script：全域作用域、`<script>` 順序即依賴，不用 `async`、`defer`、`type="module"`、`import`、`export`。
- `GET /` 與 `GET /settings` 回傳 `index.html`，新增 `GET /static/{*path}`。debug 建置從磁碟讀檔，改完重新整理即生效；release 建置嵌入執行檔。
- 測試分兩階段：先用暫時的合併字串搬檔，全部通過後再逐批改成逐檔斷言，最後刪除合併字串。
- 新增 `docs/design/frontend.md` 說明結構與規則。

## Non-Goals (optional)

範圍排除與取捨記錄在 `design.md`。

## Alternatives Considered (optional)

改用 React、ES modules、`include_str!`、`include_dir` 都已考慮，取捨記錄在 `design.md`。

## Impact

- Affected specs: `settings-web-ui`
- Affected code:
  - Modified: Cargo.toml
  - Modified: Cargo.lock
  - Modified: build.rs
  - Modified: CLAUDE.md
  - Modified: docs/design/console.md
  - Modified: docs/design/implementation-gap.md
  - Modified: src/settings/mod.rs
  - Modified: src/settings/handlers.rs
  - Modified: src/settings/tests.rs
  - Modified: scripts/test-control-panel.cjs
  - New: src/static/index.html
  - New: src/static/css/
  - New: src/static/js/
  - New: docs/design/frontend.md
  - Removed: src/settings/page.html
