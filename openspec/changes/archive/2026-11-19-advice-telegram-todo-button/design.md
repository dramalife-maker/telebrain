## Context

- 主場建議通知由 `Brain::try_deliver_inbox_advice` 經 `ChatAdapter::send` 以純文字送出，沒有按鈕；再判斷由 `AdviceRunner::edit_home_notice` 經 `ChatAdapter::edit` 就地改寫。
- `ChatAdapter` 沒有「送出帶按鈕訊息」的通用方法；摘要確認清單由 `TelegramAdapter::send_confirm_list` 直接用 teloxide 送 inline keyboard，按鈕 `callback_data` 為 `inbox:add|dismiss|done:<chat>:<thread>:<msg>`，由 `handle_callback` → `route_callback_data` 分流到 `set_inbox_handler` 註冊的處理器（`src/main.rs`）。
- 建議加入待辦的邏輯目前寫在 `accept_inbox_advice`（`src/settings/handlers.rs`）：狀態檢查、`latest_owned_inbound`、`InboxActions::add`、寫入 `todo_ref`、120 秒逾時。
- Telegram `editMessageText` 不帶 `reply_markup` 時會移除既有 inline keyboard。

## Goals / Non-Goals

**Goals:** Telegram 通知可一鍵加入待辦；按鈕在通知被編輯後仍與建議狀態一致；HTTP 與 Telegram 共用同一套加入邏輯。

**Non-Goals:** 見 proposal。

## Decisions

### 共用的建議加入待辦函式

把 `accept_inbox_advice` 中的狀態檢查、來源查詢、`InboxActions::add` 呼叫與 `todo_ref` 寫入抽成 `InboxActions` 的方法（回傳結構化結局：Added{ref}／AlreadyAdded{ref}／Processing／InvalidState／NoSource／NotFound／Failed{reason}）。HTTP handler 只負責逾時與把結局轉成既有狀態碼，行為不變。

### 帶按鈕的 ChatAdapter 方法

`ChatAdapter` 新增 `send_with_buttons` 與 `edit_with_buttons`，參數多一個按鈕列（每顆含文字與 callback data；空列表表示移除鍵盤）。預設實作分別呼叫 `send`／`edit` 並忽略按鈕，使其他 6 個實作（測試替身等）不必修改。`TelegramAdapter` 實作為附上 `InlineKeyboardMarkup`；`edit_with_buttons` 傳空列表時送空鍵盤以移除按鈕。

替代方案「Brain 直接持有 TelegramAdapter」會讓大腦綁死單一平台，捨棄。

### callback data 與路由

- 加入：`advice:add:<advice_id>`；狀態按鈕：`advice:done:<advice_id>`（按下不做事，只回覆目前狀態）。長度遠低於 Telegram 64 bytes 上限。
- `route_callback_data` 新增 `advice:` 分支，交給新的 `set_advice_handler` 註冊之處理器；`src/main.rs` 以 `InboxActions` 的共用函式實作。未註冊處理器時回覆「收件匣未在執行中」。

### 按下後的鍵盤與回覆

| 結局 | callback 回覆 | 鍵盤 |
|---|---|---|
| Added{ref} | `已加入待辦 <ref>` | 換成單顆 `已加入待辦 <ref>`（`advice:done:<id>`） |
| AlreadyAdded{ref}（例如控制台已加入） | `已加入待辦 <ref>` | 換成狀態按鈕 |
| Processing | `正在加入，請稍候` | 不變 |
| InvalidState（已結案／已略過）／NoSource／NotFound | 對應的錯誤文字 | 移除鍵盤 |
| Failed{reason} | `加入失敗：<reason>`（截至 callback 上限） | 不變 |

ref 為純數字時顯示 `#<ref>`，沿用 `format_todo_ref`。

### 送出與編輯時依狀態附鍵盤

以單一函式依建議狀態產生按鈕列：未 dismissed、未 resolved、`todo_ref` 為 null → `[加入待辦]`；`todo_ref` 非 null → `[已加入待辦 <ref>]`；resolved → 空列表。`try_deliver_inbox_advice` 改用 `send_with_buttons`；`edit_home_notice` 改用 `edit_with_buttons`，傳入當下狀態的按鈕列（resolved 編輯傳空列表）。

## Implementation Contract

**In scope：** 上述共用函式、ChatAdapter 新方法與 Telegram 實作、callback 路由與處理器、送出／編輯時附鍵盤。

**驗收（`cargo test --lib`）：**
- `accept_inbox_advice` 既有測試不改斷言仍通過（行為不變）。
- 共用函式各結局有單元測試（含已加入、已結案、無來源、sink 失敗不寫 `todo_ref`）。
- `parse`／`route` callback 測試：`advice:add:70` 路由到建議處理器，`inbox:` 與 ask 路由不受影響。
- 送出時按鈕列為 `[加入待辦]`；update 編輯時保留；resolved 編輯時為空；已加入時為狀態按鈕（以記錄按鈕的假 ChatAdapter 斷言）。
- Telegram 鍵盤組裝的純函式測試（按鈕文字、callback data、空列表移除）。

**Out of scope：** 略過按鈕、控制台同步 Telegram 鍵盤、舊通知回補、短訊按鈕。

## Risks / Trade-offs

- [控制台加入後 Telegram 仍顯示 `加入待辦`] → 按下時回 AlreadyAdded 並換成狀態按鈕；之後的通知編輯也會依狀態更新。
- [Telegram 編輯失敗導致鍵盤與狀態不一致] → 沿用既有「編輯失敗只記 log」；下次編輯會依狀態重設。
- [ChatAdapter 預設實作靜默忽略按鈕] → 只有 Telegram 有通知按鈕需求；其他實作行為與現在相同。

## Migration Plan

無資料庫變更。重啟後新送出的通知帶按鈕。回滾：還原程式，舊按鈕的 callback 會被當成未識別而忽略。

## Open Questions

無。
