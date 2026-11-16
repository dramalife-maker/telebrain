## 1. 收緊檔名樣式判定

- [x] 1.1 `glob_escapes` 對子字串 `..`、`{`、`}`、絕對路徑開頭一律判定越界。驗證：`cargo test` 新增 proposal 列出的樣式案例（先確認修改前 `{..,x}/secret` 案例失敗）；既有 brain 測試期望不變；`cargo fmt --check` 與 `cargo clippy --all-targets` 無新增問題。
