## Why

擁有者回報：收件匣主動建議的私聊來源顯示成「Chat 998298415（名稱暫時無法取得）」（建議 #136）。Go 版的使用者帳號連線只從 Telegram 更新附帶的 users／chats 取名稱（`services/userclient/mapping.go` 的 `entityNames`）；私聊訊息常以短更新（updateShortMessage）送達，轉成一般訊息後沒有附帶使用者資料，`ChatTitle` 與寄件人名稱因此是空的。主動建議送出前只補話題名稱（`withTopicTitle`），不像摘要會向使用者帳號連線的最近對話列表補查聊天名稱（`services/inbox/names.go` 的 `HubTitles`）。Rust 版的 grammers 有自己的對象快取，沒有這個問題。

另外，「user client observed a message」這筆 log 的 `thread_id`、`chat_title` 直接記 `*string`／`*int32`，印出的是指標位址而不是值。

## What Changes

- 使用者帳號連線觀察到的訊息，在更新本身沒有附帶對象資料時，私聊的聊天名稱與寄件人名稱改從連線已知的名稱補上（例如先前更新看過的使用者、最近對話列表、gotd 的 peer 儲存或以 access hash 查詢）；找不到時維持空值，不阻擋收訊。
- 主動建議送出通知前，聊天名稱缺少時先向使用者帳號連線補查並寫回該筆建議（與話題名稱相同的 `SetSourceTitles`），查不到才顯示 id 加「名稱暫時無法取得」。
- log「user client observed a message」的 `thread_id`、`chat_title` 記實際值，nil 記為空。
- 已送出的舊建議（例如 #136）不回頭補名稱。

## Impact

- 影響程式：`services/userclient/`（mapping、接收、名稱快取）、`services/userclient/service.go`（log）、`services/inbox/advice.go`（送出前補聊天名稱）、`cmd/server` 的 provider 與 Wire。
- 影響規格：`go-user-client`、`inbox-proactive-advice`。
- 不改資料庫結構。
