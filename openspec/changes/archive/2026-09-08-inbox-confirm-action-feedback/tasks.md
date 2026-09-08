## 1. 結局型別與回饋純函式

- [x] 1.1 在 `src/chat/telegram.rs` 定義 `InboxActionResult`（`Added { todo_id: i64 }`、`Dismissed`、`AlreadyProcessed`、`NotFound`、`Failed { reason: String }`），完成「動作結局以 `InboxActionResult` 列舉表達」的決策。驗證：`cargo build` 通過且該列舉為 `pub`，可從 `src/main.rs` 引用。
- [x] 1.2 依「回饋文字與顯示方式」實作把 `InboxActionResult` 轉成 callback 回答文字與是否彈窗的純函式：`Added { todo_id: 12 }` 得 `已加入待辦 #12`（toast）、`Dismissed` 得 `已略過`（toast）、`AlreadyProcessed` 得 `這則已處理過`（toast）、`NotFound` 得 `找不到這則訊息`（toast）、`Failed { reason }` 得 `處理失敗：<reason>`（彈窗）；超過 200 字元以字元數截斷並補 `…`。驗證：新增單元測試逐一斷言五種結局的文字與彈窗旗標，另一個測試用超長 reason 斷言截斷後長度為 200 且結尾是 `…`。
- [x] 1.3 依「已處理的候選以狀態按鈕就地取代，不移除列」實作把 `InboxActionResult` 轉成狀態按鈕文字的純函式：`Added { todo_id: 12 }` 得 `✅ 已加入待辦 #12`、`Dismissed` 得 `⏭ 已略過`、`AlreadyProcessed` 得 `✔ 已處理過`、`NotFound` 與 `Failed` 得 `None`。驗證：新增單元測試斷言五種結局的回傳值。

## 2. Callback 解析與鍵盤重建

- [x] 2.1 讓 `inbox:done:<chat_id>:<thread_key>:<message_id>` 被 `parse_inbox_callback_data` 解析成新的 `InboxCallbackAction::Done`，且 `route_callback_data` 把它導向 Inbox 分支而不是 `ask` 分支。驗證：新增單元測試斷言 `parse_inbox_callback_data("inbox:done:-100123:42:9001")` 的動作為 `Done`、欄位為 `(-100123, Some("42"), 9001)`，並斷言該字串經 `route_callback_data` 落在 Inbox 分支。
- [x] 2.2 依「以 `callback_data` 比對定位要改的鍵盤列」實作鍵盤重建純函式：輸入既有 `InlineKeyboardMarkup`、被按下的 `callback_data` 與狀態按鈕文字，輸出只把含相符按鈕的那一列換成單顆 `inbox:done:…` 按鈕的新 markup，其餘列原封不動；沒有任何列相符時回傳 `None`。驗證：新增單元測試用兩列候選（`9001`、`9002`）按下 `inbox:dismiss:-100123:42:9001`，斷言第一列剩一顆且 callback data 為 `inbox:done:-100123:42:9001`、第二列兩顆按鈕不變；另一個測試以不存在的 callback data 斷言回傳 `None`。

## 3. Handler 介面改為非同步並帶出 todo id

- [x] 3.1 依「Inbox callback handler 改為回傳結果的非同步閉包」把 `inbox_handler` 的型別改為 `Arc<dyn Fn(InboxCallback) -> InboxActionFuture + Send + Sync>`（`InboxActionFuture` 為輸出 `InboxActionResult` 的 boxed future），`set_inbox_handler` 簽章同步調整。驗證：`cargo build` 通過，`src/main.rs` 的註冊點改用回傳 future 的閉包後編譯無誤。
- [x] 3.2 讓 `confirm_add` 的 `add_todo` 參數型別變為 `impl FnMut(&str) -> Result<i64, String>`，成功時把本地 todo id 帶回呼叫端。驗證：`src/inbox/confirm.rs` 既有測試改用回傳 id 的閉包後通過，並在 `add_writes_structured_mytodo_and_marks_captured` 斷言取回的 id 等於閉包給的值；`duplicate_callback_is_idempotent` 仍斷言第二次為 `AlreadyProcessed` 且閉包只被呼叫一次。
- [x] 3.3 在 `src/main.rs` 的 inbox handler 內把處理結果對應成 `InboxActionResult`：`find_record` 找不到列或 `mark_status` 回 `NotFound` 時給 `NotFound`、`MarkOutcome::AlreadyProcessed` 給 `AlreadyProcessed`、add 成功給 `Added { todo_id }`、dismiss 成功給 `Dismissed`、任何錯誤給 `Failed { reason }`；`Done` 動作不做任何寫入直接回 `AlreadyProcessed`。驗證：`cargo build` 通過，並以 `cargo clippy --all-targets -- -D warnings` 確認無未使用變體或未處理分支的警告。

## 4. 串接回饋到 Telegram 介面

- [x] 4.1 讓 `handle_callback` 對 Inbox 分支改為先 await handler 拿到結局、再以該結局的文字與彈窗旗標回答 callback query，`ask` 與無法辨識的 callback 維持立即無文字回答；未註冊 handler 時維持無文字回答。驗證：`cargo build` 通過，並人工在 Telegram 按下「進 todo」確認出現帶 todo 編號的 toast。
- [x] 4.2 讓 `Added`、`Dismissed`、`AlreadyProcessed` 三種結局在回答之後以 `edit_message_reply_markup` 送出重建後的鍵盤，`NotFound` 與 `Failed` 不編輯；`message is not modified` 錯誤以 debug log 吞掉，其他編輯錯誤寫 warn log 且不再補送第二次回答。驗證：人工在 Telegram 連按同一顆按鈕兩次，確認第一次列變成狀態按鈕、第二次得到 `這則已處理過` 且沒有錯誤訊息外洩到聊天室。
- [x] 4.3 確認「Inbox confirmation callbacks are independent of ask timeouts」的既有行為未被破壞：inbox callback 仍不觸碰 `pending`，add 仍寫本地 mytodo 並標 `captured`，dismiss 仍只標 `dismissed`，兩者都不呼叫 Notion `create_task`。驗證：`cargo test` 全綠，特別是 `ask_and_inbox_callbacks_do_not_cross_consume` 與 `src/chat/telegram.rs` 內的 add／dismiss callback 測試。

