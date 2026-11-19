## 1. 共用加入邏輯

- [x] 1.1 落實 design「共用的建議加入待辦函式」：把 `accept_inbox_advice`（`src/settings/handlers.rs`）的狀態檢查、`latest_owned_inbound`、`InboxActions::add`、`todo_ref` 寫入抽成 `InboxActions` 方法，回傳 Added／AlreadyAdded／Processing／InvalidState／NoSource／NotFound／Failed 結局；handler 只做逾時與狀態碼轉換。驗證：`src/inbox/actions.rs` 新增各結局單元測試（含 sink 失敗不寫 `todo_ref`、已加入回 AlreadyAdded）；`src/settings/tests.rs` 既有 advice accept 測試不改斷言仍通過。

## 2. ChatAdapter 按鈕能力

- [x] 2.1 落實 design「帶按鈕的 ChatAdapter 方法」：`src/chat/mod.rs` 新增 `send_with_buttons`、`edit_with_buttons`（預設實作忽略按鈕、呼叫 `send`／`edit`）；`src/chat/telegram.rs` 實作附 `InlineKeyboardMarkup`，空按鈕列送空鍵盤以移除按鈕。驗證：telegram.rs 新增鍵盤組裝純函式測試（文字、callback data、空列表）；其他 ChatAdapter 實作不需修改即可編譯。
- [x] 2.2 落實 design「callback data 與路由」與「按下後的鍵盤與回覆」：`route_callback_data` 新增 `advice:add:<id>`／`advice:done:<id>` 分支與 `set_advice_handler`；依結局表回覆 callback 並編輯鍵盤（`format_todo_ref` 顯示 ref）；`src/main.rs` 以 1.1 的共用函式註冊處理器。驗證：新增路由測試（`advice:add:70` 進建議處理器、`inbox:` 與 ask 路由不受影響）與結局→回覆／鍵盤對應的純函式測試。 [after: 1.1, 2.1]

## 3. 通知送出與編輯附鍵盤

- [x] 3.1 落實 Requirement「Add to todos from the Telegram Advice notification」與 design「送出與編輯時依狀態附鍵盤」：新增依建議狀態產生按鈕列的函式；`Brain::try_deliver_inbox_advice` 改用 `send_with_buttons`；`AdviceRunner::edit_home_notice` 改用 `edit_with_buttons` 並傳當下狀態的按鈕列（resolved 為空）。驗證：以記錄按鈕的假 ChatAdapter 新增測試 `delivered_notice_has_add_button`、`updated_notice_keeps_add_button`、`resolved_notice_drops_buttons`、`added_notice_shows_status_button`；新測試修改前須失敗；既有 Advice 測試全過。 [after: 2.1]

## 4. 整體驗證

- [x] 4.1 執行 `cargo fmt --check`、`cargo clippy --all-targets`（不新增警告）、`cargo test --lib`、`node scripts/test-control-panel.cjs`，回報實際數字。 [after: 2.2, 3.1]
