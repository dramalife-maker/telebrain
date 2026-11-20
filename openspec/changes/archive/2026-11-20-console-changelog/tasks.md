## 1. 後端

- [x] 1.1 落實 Requirement「Changelog API」：新增 `src/changelog.rs`（`include_str!` 內嵌 `CHANGELOG.md`、解析版本／日期／分類／條目、略過 Unreleased 與首段說明、分類名稱轉中文、續行合併），在 `src/lib.rs` 掛模組；`src/settings/handlers.rs` 新增 `GET /api/changelog`（同源檢查、`current_version` 取執行檔版本）。驗證：changelog.rs 單元測試涵蓋兩個 scenario、無日期版本、未知分類名稱保留、空分類；`src/settings/tests.rs` 新增端點回傳形狀與同源檢查測試（修改前失敗）。

## 2. 前端

- [x] 2.1 [after: 1.1] 落實 Requirement「Changelog dialog from the version indicator」與「Unseen update indicator」：先讀 `docs/design/frontend.md`；`#runtime-info` 改為可點擊按鈕（移除 `pointer-events: none`，保持位置與外觀），新增 `src/static/js/shell/changelog.js`（載入 API、對話框、目前版本展開其餘收合、反引號轉行內程式碼且全部以文字插入、失敗訊息、Esc 與關閉鈕、焦點返回、localStorage 紅點）；`status.js` 更新版本文字時同步紅點狀態；`index.html` 依載入順序加入腳本；更新 `docs/design/frontend.md`。驗證：`scripts/test-control-panel.cjs` 新增「開啟對話框且目前版本展開」「`<b>` 以文字顯示、反引號為 code」「載入失敗訊息」「升級後顯示紅點、開啟後消失且重新整理仍消失」案例（修改前失敗）；附 1440px 與 390px 截圖（repo 外）。

## 3. 整體驗證

- [x] 3.1 [after: 2.1] 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`（連跑兩次），回報實際數字。
