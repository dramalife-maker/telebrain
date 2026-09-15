## Context

`TelegramAttachmentDownloader` 只走 Bot API `get_file` + `download_file`。超過約 20MB 時 Telegram 回 `Bad Request: file is too big`，`Brain::resolve_attachment_note` 寫失敗提示。日誌已在群組 topic 與私聊 topic 重現。

grammers 0.10 的 `Client` 可 `clone`（共用 `SenderPool`）。收訊迴圈的 `GrammersUpdateSource` 已持有一顆授權 Client，並列對話清單也是 clone 後並行呼叫。同一 session 檔不能再開第二個 Client。

`PeerId::from_bot_api_dialog_id` 可把 Bot API `chat_id` 轉成 grammers peer。超群／頻道對 bot 與 user 是同一個 dialog id。私聊 Bot API 的 `conversation_id` 是對方 user id（操作者自己）；user client 看到的對話 peer 是 **bot 帳號**，不是那個 user id。

## Goals / Non-Goals

**Goals:**

- Bot API 因檔案過大失敗時，用收訊迴圈那顆 Client 把同一則 document 寫到既有 `<cwd>/.brain/temp/<message_id>_<name>`
- 成功走既有成功提示與 `doc_downloads` 記錄
- 無 Client、peer 解析失敗、MTProto 失敗：既有失敗提示，該輪 prompt 繼續
- 主對話與 topic 同一條路徑（都在 `resolve_attachment_note`）

**Non-Goals:**

- 所有 Bot API 下載錯誤都改走 MTProto（只針對檔案過大）
- photo／sticker／其他媒體
- 第二個 grammers session 或 local Bot API server
- 新 config 鍵、新檔案大小上限
- 改 inbox digest／capture 去存檔
- 改失敗提示文案（A 方案）

## Decisions

### 只在 Bot API 檔案過大時 fallback

`download_to` 的錯誤字串（不分大小寫）含 `file is too big` 才呼叫 fallback。其他錯誤維持現況。

備選：任何 `get_file` 失敗都 fallback。否決——網路／權限錯誤不該再打 MTProto，會把根因藏起來。

### 重用收訊迴圈的 Client，登錄在 ReceiveHub

`ReceiveHub` 增加可選的活 `Client`：`GrammersUpdateSource::connect` 成功後 `set_client(Some(clone))`；收訊迴圈結束或 source drop 時 `set_client(None)`。下載走這顆 clone，與 `stream_updates` 並行（與現有 dialog listing 相同）。

備選：下載時另 `Client::new`。否決——同一 session 檔雙開會互踢。

### Brain 在 resolve_attachment_note 接 fallback

抽出 `OversizedDocumentFetch` trait（`fetch_to(chat_id, is_group, message_id, dest)`）。`BrainOptions` 多一個 `Option<Arc<dyn OversizedDocumentFetch>>`。`resolve_attachment_note`：Bot API 成功→既有成功路徑；過大且 fetch 成功→同一成功路徑；否則失敗提示。

Bot 的 `TelegramAttachmentDownloader` 不認識 grammers。測試注入 mock fetch，不連真 MTProto。

備選：把 fallback 塞進 `TelegramAttachmentDownloader`。否決——adapter 不該依賴 receive hub；Brain 已知道 dest 與 IncomingMessage 的 chat／thread／group 旗標。

### 群組用同一 bot API dialog id；私聊改抓 bot peer

`is_group == true`：`PeerId::from_bot_api_dialog_id(chat_id)`。`is_group == false`：`PeerId::from_bot_api_dialog_id(bot_user_id)`（`TelegramAdapter` 既有 `get_me` 補存 bot user id）。

`PeerRef`：session `peer_ref` 有快取用快取，否則 `to_ambient_ref`。`get_messages_by_id` 取該則，`media()` 為 document 時 `download_media` 寫入 dest。沒有 media 或訊息不存在視為 fallback 失敗。

## Implementation Contract

**Behavior**

- 白名單內上傳小檔：行為不變（只走 Bot API）。
- 上傳超過 Bot API 上限、user client 收訊中：檔案出現在 session cwd 的 `.brain/temp`，agent 看到成功提示。
- 同上但沒有 user client／收訊未就緒／MTProto 失敗：agent 看到既有失敗提示，該輪繼續。
- 使用者看不到額外「改走 MTProto」訊息。

**Interface / data shape**

- `OversizedDocumentFetch::fetch_to(chat_id: i64, is_group: bool, message_id: i32, dest: &Path)`
- `ReceiveHub` 可 set／get 活 `Client`
- `TelegramAdapter` 在 `get_me` 時記住 bot user id，供私聊 peer
- 目的地路徑與 `sessions.summary` 無關；沿用現有 dest 規則與 `record_doc_download`

**Failure modes**

- Bot API 非過大錯誤 → 不 fallback
- 過大但無 Client → 失敗提示
- peer／message／media 解析失敗或 `download_media` 錯 → 失敗提示並 warn log
- `create_dir_all` 失敗 → 仍在 fallback 之前就失敗（現況）

**Acceptance criteria**

- Brain mock：downloader 回過大、fetch 成功 → prompt 含成功提示、呼叫 fetch 一次
- Brain mock：過大、無 fetch 或 fetch 失敗 → 失敗提示
- Brain mock：其他下載錯誤 → 不呼叫 fetch
- 單元：群組 chat_id 映射到 channel／supergroup PeerId；私聊映射到 bot user PeerId
- ReceiveHub：set_client 後 fetch 看得到 Client；clear 後看不到
- 既有小檔下載與白名單測試維持綠燈

**Scope boundaries**

- In：過大失敗的 MTProto fallback、Client 登錄、私聊／群組 peer 映射、同一 dest／記錄路徑
- Out：任意錯誤 fallback、photo、第二 session、新設定、改失敗文案

## Risks / Trade-offs

- [大檔下載拖長該輪 prompt] → 可接受；使用者主動傳大檔。不另開背景下載。
- [私聊 message_id 與 user-client 視角不一致] → Telegram 1:1 同一串 id；若實測不符，失敗提示＋log peer／ids，不猜其他 chat。
- [session 無該群 access hash] → `to_ambient_ref` 再試；仍失敗就軟失敗。操作者日常已在該群收訊時通常有快取。
- [收訊重連瞬間 Client 為空] → 視為無 Client，失敗提示。

## Migration Plan

- 無需 schema。有 user-client session 且收訊活著即生效。
- 回滾：拿掉 fallback 呼叫與 hub 上的 Client 欄位。

## Open Questions

（無）觸發條件、Client 共用、私聊 peer 已收斂。
