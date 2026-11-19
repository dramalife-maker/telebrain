//! 溝通軟體的抽象介面。核心不該知道 Telegram 存在。
//!
//! 對應 Python 版 `chat/base.py`。介面上的平台差異：
//!   * 訊息長度上限各平台不同，所以 `max_message_length` 是 adapter 的方法
//!   * `open_thread` 只承諾回傳一個能拿來定址的 id，不承諾底層形式
//!   * `close_thread` 允許實作成 no-op

mod format;
pub mod rich_message;
pub mod telegram;

use std::path::Path;
use std::sync::Arc;

use async_trait::async_trait;
use futures::stream::BoxStream;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum MessageFormat {
    Plain,
    /// 歷史別名；送訊時與 `RichMessage` 相同（走 `sendRichMessage`）。
    Markdown,
    Html,
    /// `text` 為 Telegram Rich Markdown 字串，或 `Vec<InputRichBlock>` 的 JSON 陣列
    ///（trim 後以 `[` 開頭時走 blocks）。
    RichMessage,
}

impl MessageFormat {
    /// relay／排程等字串標籤 → 送訊格式；`"markdown"` 視為 `RichMessage`。
    pub fn from_label(label: &str) -> Self {
        match label {
            "html" => Self::Html,
            "richMessage" | "markdown" => Self::RichMessage,
            _ => Self::Plain,
        }
    }

    /// 是否走 `sendRichMessage`（含歷史 `Markdown` 別名）。
    pub fn uses_rich_message(self) -> bool {
        matches!(self, Self::RichMessage | Self::Markdown)
    }
}

/// 把附件寫到指定路徑；平台細節留在 adapter 實作。
#[async_trait]
pub trait AttachmentDownloader: Send + Sync {
    async fn download_to(&self, dest: &Path) -> anyhow::Result<()>;
}

/// 白名單通過後、尚未寫入磁碟的附件。
#[derive(Clone)]
pub struct PendingAttachment {
    pub file_name: String,
    /// 平台來源識別（Telegram 為 `file_id`）。
    pub source_id: String,
    pub downloader: Arc<dyn AttachmentDownloader>,
}

impl std::fmt::Debug for PendingAttachment {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("PendingAttachment")
            .field("file_name", &self.file_name)
            .field("source_id", &self.source_id)
            .finish_non_exhaustive()
    }
}

/// 使用者送進來的一則訊息。
#[derive(Debug, Clone)]
pub struct IncomingMessage {
    /// 對話所在的容器（Telegram 的 chat_id / Slack 的 channel）。
    pub conversation_id: String,
    pub message_id: String,
    pub sender_id: String,
    pub text: String,
    /// 屬於哪個 thread/topic。`None` 代表在主對話（Telegram 的 General）。
    pub thread_id: Option<String>,
    pub reply_to_message_id: Option<String>,
    /// 訊息裡有沒有 @ 機器人。平台不支援判斷則固定 false。
    pub mentioned: bool,
    /// 對話容器是不是群組（相對私聊）。平台不支援判斷則固定 false。
    pub is_group: bool,
    /// 待下載的 document；`None` 表示純文字訊息。
    pub attachment: Option<PendingAttachment>,
}

/// 給使用者按的選項。權限確認就是靠這個。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Choice {
    pub id: String,
    pub label: String,
}

#[derive(Debug, thiserror::Error)]
pub enum ChatError {
    #[error("{0}")]
    Other(#[from] anyhow::Error),
}

/// 一顆 inline 按鈕。沒有按鈕的平台忽略它。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ChatButton {
    pub text: String,
    pub callback_data: String,
}

/// 一個聊天平台的最小能力集合。
#[async_trait]
pub trait ChatAdapter: Send + Sync {
    fn max_message_length(&self) -> usize;

    /// 連上平台並開始收訊息。每個平台都要連線，所以這是介面的一部分。
    async fn start(&self) -> Result<(), ChatError>;

    /// 斷線收工。
    async fn stop(&self) -> Result<(), ChatError>;

    /// 檢查對話容器是否可用；不可用則回錯誤。
    ///
    /// Telegram：確認可開 topic。平台無可查則 no-op。
    async fn preflight(&self, conversation_id: &str) -> Result<(), ChatError>;

    /// 持續吐出收到的訊息。白名單由 adapter 負責。
    fn listen(&self) -> BoxStream<'static, IncomingMessage>;

    /// 送一則訊息，回傳 message_id 供之後編輯。
    async fn send(
        &self,
        conversation_id: &str,
        text: &str,
        thread_id: Option<&str>,
        reply_to_message_id: Option<&str>,
        format: MessageFormat,
    ) -> Result<String, ChatError>;

    /// 就地改寫已送出的訊息。不發通知，用於進度更新。
    async fn edit(
        &self,
        conversation_id: &str,
        message_id: &str,
        text: &str,
        format: MessageFormat,
    ) -> Result<(), ChatError>;

    /// 送出帶 inline 按鈕的訊息。預設忽略按鈕，沿用 `send`。
    async fn send_with_buttons(
        &self,
        conversation_id: &str,
        text: &str,
        thread_id: Option<&str>,
        reply_to_message_id: Option<&str>,
        format: MessageFormat,
        buttons: &[Vec<ChatButton>],
    ) -> Result<String, ChatError> {
        let _ = buttons;
        self.send(
            conversation_id,
            text,
            thread_id,
            reply_to_message_id,
            format,
        )
        .await
    }

    /// 就地改寫訊息與 inline 按鈕。預設忽略按鈕，沿用 `edit`。
    /// 空的 `buttons` 在有實作的平台上表示移除按鈕。
    async fn edit_with_buttons(
        &self,
        conversation_id: &str,
        message_id: &str,
        text: &str,
        format: MessageFormat,
        buttons: &[Vec<ChatButton>],
    ) -> Result<(), ChatError> {
        let _ = buttons;
        self.edit(conversation_id, message_id, text, format).await
    }

    /// 刪除已送出的訊息。
    ///
    /// Rich message 無法用 `edit` 從純文字佔位訊息就地升級，呼叫端改走
    /// 刪除佔位訊息＋`send` 新 rich message。
    async fn delete_message(
        &self,
        conversation_id: &str,
        message_id: &str,
    ) -> Result<(), ChatError>;

    /// 送一個本機檔案（Telegram document），回傳 message_id。
    async fn send_file(
        &self,
        conversation_id: &str,
        path: &str,
        thread_id: Option<&str>,
        caption: Option<&str>,
    ) -> Result<String, ChatError>;

    /// 開一個新的 thread/topic，回傳之後定址用的 id。
    async fn open_thread(&self, conversation_id: &str, title: &str) -> Result<String, ChatError>;

    /// 收起 thread。Telegram：超群 closeForumTopic；私聊 deleteForumTopic。
    /// 平台不支援就實作成 no-op。
    async fn close_thread(&self, conversation_id: &str, thread_id: &str) -> Result<(), ChatError>;

    /// 問一個選擇題並等到使用者按下去，回傳被選中的 `Choice.id`。
    ///
    /// 逾時回 `None`，呼叫端要把 `None` 當成拒絕。
    async fn ask(
        &self,
        conversation_id: &str,
        question: &str,
        choices: &[Choice],
        thread_id: Option<&str>,
        timeout_seconds: f64,
    ) -> Result<Option<String>, ChatError>;
}
