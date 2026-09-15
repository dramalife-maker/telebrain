<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. 失敗測試（TDD）

- [x] 1.1 先寫失敗測試：Bot API 下載錯誤含 `file is too big` 且注入的 `OversizedDocumentFetch` 成功時，agent prompt 為成功上傳提示且 dest 被寫入；無 fetch 或 fetch 失敗時為既有失敗提示且該輪 prompt 仍送出（Oversized Bot API downloads fall back to the user-client document fetch；Attachment Notice in Agent Prompt；decision「Brain 在 resolve_attachment_note 接 fallback」）。驗證：Brain mock-session 測試先紅。
- [x] 1.2 先寫失敗測試：非過大的 Bot API 下載錯誤不呼叫 fetch（decision「只在 Bot API 檔案過大時 fallback」）。驗證：對應測試先紅。
- [x] 1.3 先寫失敗測試：群組 `chat_id` 對應 `PeerId::from_bot_api_dialog_id(chat_id)`；私聊對應 bot user id 而非 `conversation_id`（decision「群組用同一 bot API dialog id；私聊改抓 bot peer」）。驗證：peer 映射單元測試先紅。

## 2. ReceiveHub Client 與 fetch 實作

- [x] 2.1 實作「重用收訊迴圈的 Client，登錄在 ReceiveHub」與 Live receive Client is published for oversized document fetch：connect 成功後 set_client；迴圈結束／drop 時 clear；無 session 不 publish。驗證：hub 單元測試證明 set 後看得到、clear 後看不到。
- [x] 2.2 實作 `OversizedDocumentFetch`：用已發布 Client 做 `get_messages_by_id` + `download_media`；`TelegramAdapter` `get_me` 記住 bot user id 供私聊 peer。驗證：1.3 轉綠；無 Client 時 fetch 回 Err。

## 3. Brain 接線

- [x] 3.1 `BrainOptions` 帶可選 fetch；`resolve_attachment_note` 在過大錯誤時呼叫，成功走既有 `record_doc_download` 與成功提示。驗證：1.1、1.2 轉綠；既有小檔下載測試維持綠燈。
- [x] 3.2 `main` 組裝：把 ReceiveHub fetch 與 bot user id 接到 Brain。驗證：`cargo test --lib brain` 與 `cargo test --lib telegram_user` 通過。
