## 1. 略過工具

- [x] 1.1 落實 Requirement「Brain dismisses advice on request」的工具部分：`src/mcp/tools.rs` 新增 `inbox_advice_dismiss`（呼叫 `advice_store::dismiss_advice`，依 Ok／NotFound／InvalidState 回傳規格文字），加入 `TOOL_NAMES` 並更新數量測試。驗證：tools.rs 新增測試涵蓋成功後 `GET /api/inbox` 等價查詢不再列出、還原後重新列出、不存在與已略過的錯誤文字且資料不變（修改前失敗）。

## 2. 討論提示

- [x] 2.1 落實同一 Requirement 的提示部分：`src/brain.rs` 建議討論的外部參考提示加上略過指示（明確要求略過／不處理／不記待辦時呼叫 `inbox_advice_dismiss`，未成功前不得說已略過）。驗證：brain.rs 測試斷言回覆建議通知時的提示含 `inbox_advice_dismiss` 與該規則（修改前失敗）。

## 3. 整體驗證

- [x] 3.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`，回報實際數字。 [after: 1.1, 2.1]
