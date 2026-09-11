## 1. Session cwd 基礎設施（對應設計決策「SessionSlot 攜帶 cwd，`SessionRegistry::put` 簽章加一個參數」）

- [x] 1.1 `src/sessions.rs` 的 `SessionSlot` 新增 `pub cwd: String` 欄位，`SessionRegistry::put` 簽章新增 `cwd: String` 參數並存進新建的 slot；`src/brain.rs` 的 `switch_agent`、`switch_project`、`ensure_slot` 三處呼叫 `registry.put` 前都補上對應 cwd 引數。驗證：`cargo build` 通過，既有 `sessions.rs`／`brain.rs` 測試全數維持綠燈。
- [x] 1.2 新增測試證明 `ensure_slot` 建出的 slot，其 `cwd` 欄位在「綁定 project」與「未綁定 project（用 `workdir`）」兩種情境下分別等於 project 路徑與 workdir。驗證：`cargo test` 中新測試（放在 `src/brain.rs` 的 `#[cfg(test)] mod tests`）通過。

## 2. Chat adapter 介面：接收 document 並延後下載（對應設計決策「`IncomingMessage` 用「待下載附件」欄位承載附件，不用結構化的已下載內容」與「`handle_message` 的丟棄條件從「非文字」改成「無文字且無 document」」）

- [x] 2.1 `src/chat/mod.rs` 新增 `PendingAttachment` struct 與 `AttachmentDownloader` trait（`async fn download_to(&self, dest: &Path) -> anyhow::Result<()>`），`IncomingMessage` 新增 `attachment: Option<PendingAttachment>` 欄位。驗證：`cargo build` 通過。
- [x] 2.2 `src/chat/telegram.rs::handle_message` 的丟棄條件從 `msg.text().is_none()` 改為 `msg.text().is_none() && msg.document().is_none()`；chat / sender / thread 白名單三項檢查全數通過後，才依 `msg.document()` 建構 `TelegramAttachmentDownloader`（實作 `AttachmentDownloader`，內部呼叫 `bot.get_file` + `bot.download_file`）並填入 `IncomingMessage.attachment`；`file_name` 取 `doc.file_name`，為 `None` 時 fallback 用 `doc.file.unique_id`。驗證：新測試（`handle_message_tests` mod）證明帶 `document`、無 `text` 的訊息不再被早期丟棄，能產生 `IncomingMessage`。
- [x] 2.3 白名單外來源（chat 不在白名單、sender 不在白名單、或 thread 不在允許清單）傳送帶 document 的訊息時，訊息在建構 `PendingAttachment` 之前就被丟棄。驗證：新測試以一個「呼叫即 panic」的假 `AttachmentDownloader` 或以計數旗標證明白名單擋下時 downloader 從未被建構／呼叫。

## 3. Brain 端下載與 prompt 注入（對應設計決策「附件路徑提示的組裝與注入位置」）

- [x] 3.1 `src/brain.rs::handle()` 在 `ensure_slot` 之後、組 `text` 之前新增 `resolve_attachment_note(&slot, msg) -> String`：當 `msg.attachment` 為 `Some` 時，於 `<slot.cwd>/.brain/temp/` 下（先 `create_dir_all`）以 `<message_id>_<file_name>` 為檔名呼叫 `downloader.download_to`；成功時回傳 `"[使用者上傳了檔案：.brain\temp\<message_id>_<file_name>]\n"`；`text` 最終組成 `tag(msg) + attachment_note + msg.text`。驗證：新測試證明 `handle()` 對帶 `attachment` 的 `IncomingMessage`，送進 `slot.session.prompt()` 的文字包含 `.brain\temp\<message_id>_<file_name>` 這一行。
- [x] 3.2 下載失敗（`create_dir_all` 或 `download_to` 回傳 `Err`）時，`resolve_attachment_note` 記一筆 `tracing::warn!`（含 chat_id/thread_id/錯誤內容）並回傳 `"[附件下載失敗，agent 看不到這份檔案]\n"`，不中止整輪 `run_prompt`。驗證：新測試以一個固定回傳 `Err` 的假 `AttachmentDownloader`，證明送進 prompt 的文字含失敗提示字串，且該輪仍正常送出/編輯占位訊息（`run_prompt` 完整跑完，不 early return）。
- [x] 3.3 `msg.attachment` 為 `None` 時（既有的純文字訊息），`resolve_attachment_note` 回傳空字串，`text` 組成與變更前完全相同。驗證：既有涵蓋 `Brain::handle()` 純文字流程的測試（如 `tag_一般對話省略_thread`／`tag_帶上_thread_id` 相關測試）維持通過，不需修改斷言內容。

## 4. Document Attachment Ingestion / Document Storage Location and Naming / Attachment Notice in Agent Prompt 全流程驗證與收尾

- [x] 4.1 執行完整測試套件確認上述改動未破壞現有行為，涵蓋 spec 的 Document Attachment Ingestion、Document Storage Location and Naming、Attachment Notice in Agent Prompt 三項需求。驗證：`cargo test` 全數通過（0 failed）。
- [x] 4.2 手動驗證：對已設定白名單的主聊天與至少一個 topic/thread 各傳一次真實 PDF 檔案，確認 `<session cwd>/.brain/temp/` 下出現對應 `<message_id>_<檔名>` 檔案，且 agent 回覆內容能反映它知道該檔案路徑；另對非白名單帳號重複一次，確認完全無下載、無 `.brain/temp` 檔案產生。驗證：手動操作並記錄觀察結果（截圖或訊息紀錄）。
