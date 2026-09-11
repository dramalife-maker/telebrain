## Context

Telegram agent bot 的訊息接收路徑：`src/chat/telegram.rs` 的 `TelegramAdapter::handle_message` 把 `teloxide::types::Message` 轉成平台無關的 `IncomingMessage`（`src/chat/mod.rs`），送進 `src/main.rs` 的 `route()`，最終不論是主聊天還是 topic/thread 都會呼叫 `Brain::handle()`（`src/brain.rs`）。

`handle_message` 目前在最前面就檢查 `msg.text().is_none()`，非文字訊息（含 document、photo、sticker、service message）一律丟棄，白名單（chat / sender / thread）檢查反而在這之後才做。

Session 的工作目錄（cwd）只有 `Brain::ensure_slot`（及 `switch_agent`／`switch_project` 這兩個等效路徑）知道：綁定 project 時是 `project.path`，否則是 `Brain::workdir`（預設空目錄）。這個 cwd 目前只是一個區域變數，傳給 `backend.open_session()` 後就不再保留，`SessionSlot`（`src/sessions.rs`）本身沒有存放 cwd 的欄位。

Teloxide 0.17 / teloxide-core 0.13 提供的下載 API：`Message::document() -> Option<&Document>`（`Document.file.id: FileId`、`Document.file_name: Option<String>`），下載流程為 `bot.get_file(file_id).await?` 取得 `File{ path, .. }`，再 `bot.download_file(&file.path, &mut dst).await?`（`teloxide_core::net::Download` trait）。

## Goals / Non-Goals

**Goals:**

- 白名單內的使用者對 bot 傳送 Telegram document 時，bot 會下載該檔案並讓 agent 在這輪 prompt 的文字裡看到一行檔案路徑提示。
- 主聊天與所有 thread/topic 都適用同一套行為（因為都走同一個 `Brain::handle()`）。
- 下載動作發生在既有白名單檢查（chat / sender / thread）之後，不對非白名單來源的檔案做任何網路 I/O。

**Non-Goals:**

- 不支援 photo（貼圖／圖片），維持現有丟棄行為。
- 不解析、不預覽、不摘要檔案內容——agent 只會被告知路徑，要不要開檔是 agent 自己的事。
- 不額外限制檔案大小，沿用 Telegram Bot API 對 bot 下載檔案原生的 20MB 上限。
- 不做 `.brain/temp` 的清理／過期／容量限制機制。
- 不做同名檔案以外的衝突處理（用 `message_id` 前綴後理論上不會撞名）。

## Decisions

### SessionSlot 攜帶 cwd，`SessionRegistry::put` 簽章加一個參數

`SessionSlot`（`src/sessions.rs`）新增 `pub cwd: String` 欄位；`SessionRegistry::put(&self, chat_id, thread_id, session, cwd: String) -> Arc<SessionSlot>` 多收一個 `cwd` 參數並存進新建的 slot。

三個現有呼叫點（`Brain::switch_agent`、`Brain::switch_project`、`Brain::ensure_slot`，皆位於 `src/brain.rs`）在呼叫 `backend.open_session()` / `resume_session()` 之前都已經算出本地變數 `cwd`；改動只是在傳給 `open_session` 前多 `clone()` 一份，呼叫 `registry.put(...)` 時一併帶入。

備選方案是讓 `Brain::handle()` 重新查一次 `store.get_session` + `store.get_project` 來推導 cwd——否決，因為那是 `ensure_slot` 已經做過的查詢，重複一次徒增資料庫往返，且兩處推導邏輯分岔後容易長期不同步。

### `IncomingMessage` 用「待下載附件」欄位承載附件，不用結構化的已下載內容

`src/chat/mod.rs` 新增：

```rust
pub struct PendingAttachment {
    pub file_name: String,
    pub downloader: Arc<dyn AttachmentDownloader>,
}

#[async_trait]
pub trait AttachmentDownloader: Send + Sync {
    async fn download_to(&self, dest: &Path) -> anyhow::Result<()>;
}
```

`IncomingMessage` 新增 `pub attachment: Option<PendingAttachment>`。

`TelegramAdapter::handle_message`（`src/chat/telegram.rs`）在白名單三項檢查（chat / sender / thread）都通過後，若 `msg.document()` 存在，才建構：

```rust
struct TelegramAttachmentDownloader { bot: Bot, file_id: FileId }

#[async_trait]
impl AttachmentDownloader for TelegramAttachmentDownloader {
    async fn download_to(&self, dest: &Path) -> anyhow::Result<()> {
        let file = self.bot.get_file(self.file_id.clone()).await?;
        let mut out = tokio::fs::File::create(dest).await?;
        self.bot.download_file(&file.path, &mut out).await?;
        Ok(())
    }
}
```

`file_name` 取 `doc.file_name.clone()`；`None` 時 fallback 用 `doc.file.unique_id.clone()`（沒有副檔名，但保證非空、可用於檔名）。

這樣設計讓「下載」這個 Telegram 專屬動作留在 adapter 裡（core 不需要認識 `teloxide::Bot`），同時讓「什麼時候下載、存去哪裡」留給知道 cwd 的 `Brain::handle()` 決定，不需要讓 adapter 知道 project/cwd 概念。備選方案是 adapter 直接下載到暫存路徑，再讓 `IncomingMessage` 帶一個已下載的 `PathBuf`——否決，因為那樣白名單檢查若之後被重排就可能在使用者不知情下對非白名單來源也先下載了檔案，型別上也看不出這個先後依賴；用回呼延後下載動作，讓「先白名單、後下載」這個順序被迫維持。

### `handle_message` 的丟棄條件從「非文字」改成「無文字且無 document」

`src/chat/telegram.rs::handle_message` 目前開頭 `if msg.text().is_none() { return }`，改成：

```rust
if msg.text().is_none() && msg.document().is_none() {
    return;
}
```

白名單三項檢查（chat / sender / thread）維持在原本的相對位置——也就是在這個新的丟棄條件之後、在組 `IncomingMessage`／建構 `PendingAttachment` 之前。sticker、service message、photo 等其他非文字類型不受影響，一樣在這個檢查被丟棄。

### 附件路徑提示的組裝與注入位置

`Brain::handle()`（`src/brain.rs`）目前：

```rust
let slot = self.ensure_slot(chat_id, thread_id, None, None, false).await?;
let text = format!("{}{}", tag(msg), msg.text);
self.run_prompt(&slot, chat_id, thread_id, &text).await;
```

改成在 `ensure_slot` 之後、組 `text` 之前，新增一個 `resolve_attachment_note(&slot, msg) -> String` 步骤：

- 若 `msg.attachment` 為 `None`，回傳空字串（行為與現在完全一致）。
- 若為 `Some(attachment)`：
  1. 目標路徑 `<slot.cwd>/.brain/temp/<msg.message_id>_<attachment.file_name>`（`message_id` 前綴避免同名衝突）。
  2. `tokio::fs::create_dir_all` 建立 `.brain/temp`（若不存在）。
  3. 呼叫 `attachment.downloader.download_to(&dest)`。
  4. 成功 → 回傳 `format!("[使用者上傳了檔案：.brain\temp\{msg_id}_{file_name}]\n")`（固定用這個相對於 cwd 的字串樣式，不需要用 `Path::strip_prefix` 反推，因為路徑本來就是我們自己按這個規則組出來的）。
  5.失敗（`create_dir_all` 或 `download_to` 回傳 `Err`）→ `tracing::warn!` 記下 chat_id/thread_id/錯誤內容，回傳 `"[附件下載失敗，agent 看不到這份檔案]\n"`，不中止整輪流程。

最終 `text = format!("{}{}{}", tag(msg), attachment_note, msg.text)`。若訊息本身有 caption 文字（`msg.text` 非空），會接在附件提示後面；若只有附件沒有 caption，`msg.text` 為空字串，提示行後面就沒有內容。

## Implementation Contract

**行為（可觀察）：**
- 白名單內的使用者對 bot 傳送 document：agent 這輪收到的 prompt 文字最前面（`tag(msg)` 之後）多一行 `[使用者上傳了檔案：.brain\temp\<message_id>_<檔名>]`；實體檔案落在 `<該 session 的 cwd>\.brain\temp\<message_id>_<檔名>`。
- 白名單外來源（chat 不在白名單、sender 不在白名單、thread 不在允許清單）傳 document：訊息整個被丟棄，不下載、不留下任何 `.brain/temp` 檔案，行為與現有純文字白名單擋下邏輯一致（都是 `tracing::warn!` + return）。
- 傳 photo：行為不變，被丟棄。
- 下載失敗（Bot API 錯誤、`create_dir_all`/寫檔失敗）：prompt 文字改成 `[附件下載失敗，agent 看不到這份檔案]`，該輪 prompt 仍正常送出、正常跑完，不因為附件失敗而整輪中止。

**介面：**
- `src/chat/mod.rs`：新增 `PendingAttachment` struct、`AttachmentDownloader` trait；`IncomingMessage` 新增欄位 `attachment: Option<PendingAttachment>`。
- `src/sessions.rs`：`SessionSlot` 新增欄位 `cwd: String`；`SessionRegistry::put` 簽章新增參數 `cwd: String`。
- `src/chat/telegram.rs`：`handle_message` 判斷條件调整；新增 `TelegramAttachmentDownloader` 實作 `AttachmentDownloader`。
- `src/brain.rs`：`handle()` 新增 `resolve_attachment_note` 步驟；`switch_agent`／`switch_project`／`ensure_slot` 三處呼叫 `registry.put` 時補上 `cwd` 引數。

**驗收：**
- 單元測試（`src/chat/telegram.rs` 既有 `handle_message_tests` mod 風格）：帶 `document`、無 `text` 的訊息會產生 `IncomingMessage`（不再被早期丟棄）。
- 單元測試：sender 不在白名單時，即使訊息帶 document，也不會建構 `PendingAttachment`／不會呼叫 downloader（可用一個呼叫即 panic 的假 `AttachmentDownloader` 驗證從未被呼叫）。
- 單元測試（`src/brain.rs`）：`handle()` 收到帶 `attachment` 的 `IncomingMessage`，送進 `slot.session.prompt()` 的文字包含 `.brain\temp\<message_id>_<file_name>` 這行。
- 單元測試（`src/brain.rs`）：`downloader.download_to` 回傳 `Err` 時，送進 prompt 的文字包含 `[附件下載失敗，agent 看不到這份檔案]`，且 `run_prompt` 仍照常執行完（有送出/編輯訊息）。
- 手動驗證：對 bot（主聊天與至少一個 topic）各傳一次 PDF，確認 `<cwd>/.brain/temp/` 下出現對應檔案，agent 回覆內容能反映它知道檔案路徑。

**Scope 邊界：** 只處理 `document`；不處理 `photo`／`sticker`／其他媒體型別；不解析檔案內容；不做 `.brain/temp` 清理或檔案大小限制（除 Bot API 原生 20MB）。

## Risks / Trade-offs

- [Risk] `SessionSlot`／`SessionRegistry::put` 簽章變更影響三個呼叫點，容易漏改 → Mitigation：Rust 編譯器會在每個呼叫點因為少一個參數直接報錯，無法漏改而不自知。
- [Risk] Telegram document 理論上可能沒有 `file_name`（極少見但 API 允許 `None`）→ Mitigation：fallback 用 `file.unique_id` 當檔名，保證非空。
- [Risk] `.brain/temp` 沒有清理機制，長期使用會累積檔案 → Mitigation：明確列為 Non-Goal，先驗證核心功能，之後有實際需求再開新 change 補清理。
- [Risk] 下載是同步等待的網路 I/O，大檔案（接近 20MB）會拖長這輪 prompt 的啟動時間 → Mitigation：可接受，使用者主動上傳檔案本就預期要等一下；不做背景非同步下載以維持「附件確定下載完才組 prompt」的簡單語意，避免 agent 看到路徑但檔案還沒寫完的競態。
