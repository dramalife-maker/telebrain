//! Telegram 的 ChatAdapter 實作（supergroup + Topics，或私聊 topics mode）。
//!
//! Forum `group_id`：要求 bot 是管理員、有 can_manage_topics，且群組開啟 Topics。
//! 私聊：若 bot `has_topics_enabled`，可 `/task` 開 topic；否則開機 warn、啟動繼續。
//! 其他非 forum 群：開機 warn，無法開任務 topic。
//! `/close`：超群 `closeForumTopic`；私聊 `deleteForumTopic`（Bot API 不支援私聊 close）。

use std::collections::{HashMap, HashSet};
use std::sync::{Arc, OnceLock};

use async_trait::async_trait;
use futures::stream::BoxStream;
use tokio::sync::{Mutex, mpsc, oneshot};

use teloxide::Bot;
use teloxide::dispatching::{Dispatcher, UpdateFilterExt};
use teloxide::net::Download;
use teloxide::payloads::{
    AnswerCallbackQuerySetters, EditMessageReplyMarkupSetters, EditMessageTextSetters,
    SendMessageSetters,
};
use teloxide::prelude::*;
use teloxide::types::{
    ChatId, ChatMemberKind, FileId, InlineKeyboardButton, InlineKeyboardButtonKind,
    InlineKeyboardMarkup, MessageId, MessageOrigin, ParseMode, Recipient, ThreadId,
};
use teloxide::{ApiError, RequestError};

use super::{
    AttachmentDownloader, ChatAdapter, ChatButton, ChatError, Choice, IncomingMessage,
    MessageFormat, PendingAttachment,
};

pub const TELEGRAM_MESSAGE_LIMIT: usize = 4096;

/// 啟動時覆寫 Telegram Bot API 基底網址的環境變數名。
pub const TELEBRAIN_TELEGRAM_API_URL_ENV: &str = "TELEBRAIN_TELEGRAM_API_URL";

/// 解析 `TELEBRAIN_TELEGRAM_API_URL` 的值；必須是 http 或 https。
pub fn parse_telegram_api_url_override(raw: &str) -> Result<reqwest::Url, anyhow::Error> {
    let url = reqwest::Url::parse(raw)
        .map_err(|err| anyhow::anyhow!("{TELEBRAIN_TELEGRAM_API_URL_ENV} 不是合法網址（{err}）"))?;
    match url.scheme() {
        "http" | "https" => Ok(url),
        _ => anyhow::bail!("{TELEBRAIN_TELEGRAM_API_URL_ENV} 必須是 http 或 https 網址"),
    }
}

/// 讀取環境變數；未設定或空字串時回傳 `None`。
pub fn api_url_override_from_env() -> Result<Option<reqwest::Url>, anyhow::Error> {
    match std::env::var(TELEBRAIN_TELEGRAM_API_URL_ENV) {
        Err(std::env::VarError::NotPresent) => Ok(None),
        Ok(value) if value.trim().is_empty() => Ok(None),
        Ok(value) => parse_telegram_api_url_override(&value).map(Some),
        Err(err) => Err(err.into()),
    }
}

struct TelegramAttachmentDownloader {
    bot: Bot,
    file_id: FileId,
}

#[async_trait]
impl AttachmentDownloader for TelegramAttachmentDownloader {
    async fn download_to(&self, dest: &std::path::Path) -> anyhow::Result<()> {
        let file = self.bot.get_file(self.file_id.clone()).await?;
        let mut out = tokio::fs::File::create(dest).await?;
        self.bot.download_file(&file.path, &mut out).await?;
        Ok(())
    }
}

fn parse_mode_of(format: MessageFormat) -> Option<ParseMode> {
    match format {
        MessageFormat::Plain | MessageFormat::Markdown | MessageFormat::RichMessage => None,
        MessageFormat::Html => Some(ParseMode::Html),
    }
}

/// `mentions` 是訊息裡所有 @xxx 提及字串（含 @）；比對是否含機器人自己。
pub fn is_mentioned(mentions: &[String], bot_username: Option<&str>) -> bool {
    let Some(bot_username) = bot_username else {
        return false;
    };
    let target = format!("@{bot_username}").to_lowercase();
    mentions.iter().any(|m| m.to_lowercase() == target)
}

/// 去掉開頭的 @BotName（含其後空白），讓後面接的 `/指令` 能被 `looks_like_command` 認出。
///
/// 使用者常見輸入順序是「@BotName /task ...」；不剝除的話整則文字被當成
/// 一般對話（開頭不是 `/`），指令永遠解析不到。
pub fn strip_leading_mention(text: &str, bot_username: Option<&str>) -> String {
    let Some(bot_username) = bot_username else {
        return text.to_string();
    };
    let stripped = text.trim_start();
    let prefix = format!("@{bot_username}");
    // 用 get() 取前綴：非 char boundary 時回 None，不會像 byte slicing 那樣 panic。
    match stripped.get(..prefix.len()) {
        Some(head) if head.eq_ignore_ascii_case(&prefix) => {
            stripped[prefix.len()..].trim_start().to_string()
        }
        _ => text.to_string(),
    }
}

/// Forward origin 的 FYR 來源顯示名；欄位缺損時為 `未知來源`。
pub fn fyr_source(origin: &MessageOrigin) -> String {
    match origin {
        MessageOrigin::User { sender_user, .. } => {
            let name = sender_user.full_name();
            if !name.trim().is_empty() {
                name
            } else if let Some(username) = sender_user.username.as_deref() {
                let username = username.trim();
                if username.is_empty() {
                    "未知來源".to_string()
                } else {
                    format!("@{username}")
                }
            } else {
                "未知來源".to_string()
            }
        }
        MessageOrigin::HiddenUser {
            sender_user_name, ..
        } => {
            let name = sender_user_name.trim();
            if name.is_empty() {
                "未知來源".to_string()
            } else {
                name.to_string()
            }
        }
        MessageOrigin::Chat { sender_chat, .. } => chat_title_or_unknown(sender_chat),
        MessageOrigin::Channel { chat, .. } => chat_title_or_unknown(chat),
    }
}

fn chat_title_or_unknown(chat: &teloxide::types::Chat) -> String {
    match chat.title().map(str::trim) {
        Some(title) if !title.is_empty() => title.to_string(),
        _ => "未知來源".to_string(),
    }
}

/// 有 forward origin 時在原文前加上 `[FYR | 來自 …]\n`；無 origin 時原文不變。
pub fn apply_fyr_prefix(text: &str, origin: Option<&MessageOrigin>) -> String {
    match origin {
        Some(origin) => format!("[FYR | 來自 {}]\n{text}", fyr_source(origin)),
        None => text.to_string(),
    }
}

/// Telegram `message_thread_id` → sessions key。
///
/// Forum General 常省略此欄，或送 `message_thread_id=1`；兩者皆對應 `None`。
/// 對 General 送 `message_thread_id=1` 會 `BadRequest: Message thread not found`。
pub fn incoming_thread_id(message_thread_id: Option<i32>) -> Option<String> {
    match message_thread_id {
        None | Some(1) => None,
        Some(id) => Some(id.to_string()),
    }
}

/// 送 Telegram API 用的 `message_thread_id`；General（`None` / `"1"`）一律省略。
pub fn api_message_thread_id(thread_id: Option<&str>) -> Option<i32> {
    match thread_id {
        None => None,
        Some("1") => None,
        Some(s) => s.parse::<i32>().ok(),
    }
}

/// 內部 thread_id 是否落在允許集合；`allowed_thread_ids` 為 `None` 表示不限制。
pub fn is_thread_allowed(
    internal_thread_id: Option<&str>,
    allowed_thread_ids: Option<&HashSet<Option<i32>>>,
) -> bool {
    let Some(allowed) = allowed_thread_ids else {
        return true;
    };
    match internal_thread_id {
        None => allowed.contains(&None),
        Some(s) => match s.parse::<i32>() {
            Ok(id) => allowed.contains(&Some(id)),
            Err(_) => false,
        },
    }
}

/// 開機對 `group_id` 的 forum／topic 能力檢查結果。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ForumCheck {
    /// 已開 Topics 且 bot 可管理話題。
    TopicsReady,
    /// 私聊且 bot 已開 private forum topic mode；可 `/task` 開 topic。
    PrivateTopicsReady,
    /// 非 forum 且無法開任務 topic（未開私聊 topics，或非 forum 群）。
    TopicsUnavailable,
}

/// Forum 路徑：缺權限才 Err。
pub fn check_forum_rights(
    conversation_id: &str,
    is_forum: bool,
    is_administrator: bool,
    can_manage_topics: bool,
) -> Result<ForumCheck, anyhow::Error> {
    if !is_forum {
        anyhow::bail!(
            "群組 {conversation_id} 沒有開啟 Topics。群組設定裡把「話題（Topics）」打開——任務要靠它分開。"
        );
    }
    if !is_administrator {
        anyhow::bail!(
            "bot 在群組 {conversation_id} 裡不是管理員。把它設成管理員並勾選「管理話題」。"
        );
    }
    if !can_manage_topics {
        anyhow::bail!(
            "bot 在群組 {conversation_id} 裡沒有「管理話題（Manage Topics）」權限，開不了任務 topic。到群組設定 → 管理員 → 選擇 bot → 打開那個開關。"
        );
    }
    Ok(ForumCheck::TopicsReady)
}

/// 開機 `group_id` 分類：forum／私聊 topics／其餘非 forum。
pub fn classify_group_preflight(
    conversation_id: &str,
    is_forum: bool,
    is_private: bool,
    has_topics_enabled: bool,
    is_administrator: bool,
    can_manage_topics: bool,
) -> Result<ForumCheck, anyhow::Error> {
    if is_forum {
        return check_forum_rights(conversation_id, true, is_administrator, can_manage_topics);
    }
    if is_private && has_topics_enabled {
        return Ok(ForumCheck::PrivateTopicsReady);
    }
    Ok(ForumCheck::TopicsUnavailable)
}

fn is_forum(chat: &teloxide::types::ChatFullInfo) -> bool {
    use teloxide::types::{ChatFullInfoKind, ChatFullInfoPublicKind};
    match &chat.kind {
        ChatFullInfoKind::Public(public) => matches!(
            &public.kind,
            ChatFullInfoPublicKind::Supergroup(sg) if sg.is_forum
        ),
        ChatFullInfoKind::Private(_) => false,
    }
}

fn is_private_chat(chat: &teloxide::types::ChatFullInfo) -> bool {
    matches!(chat.kind, teloxide::types::ChatFullInfoKind::Private(_))
}

/// Telegram bot token 含 `:`；不可用 `Url::join("bot{token}/…")`（會被當成 scheme）。
pub(crate) fn telegram_method_url(
    api_url: reqwest::Url,
    token: &str,
    method: &str,
) -> reqwest::Url {
    let mut url = api_url;
    {
        let mut segments = url
            .path_segments_mut()
            .expect("Telegram API base URL must be a base");
        segments.push(&format!("bot{token}"));
        segments.push(method);
    }
    url
}

/// teloxide 0.13 的 `Me` 尚無此欄；用 raw getMe JSON 讀取。
async fn bot_has_topics_enabled(bot: &Bot) -> Result<bool, ChatError> {
    let url = telegram_method_url(bot.api_url(), bot.token(), "getMe");
    let resp: serde_json::Value = bot
        .client()
        .get(url)
        .send()
        .await
        .map_err(|e| ChatError::Other(e.into()))?
        .error_for_status()
        .map_err(|e| ChatError::Other(e.into()))?
        .json()
        .await
        .map_err(|e| ChatError::Other(e.into()))?;
    Ok(resp
        .get("result")
        .and_then(|r| r.get("has_topics_enabled"))
        .and_then(|v| v.as_bool())
        .unwrap_or(false))
}

fn recipient_of(conversation_id: &str) -> Result<Recipient, ChatError> {
    let id: i64 = conversation_id.parse().map_err(|e| {
        ChatError::Other(anyhow::anyhow!("不合法的 chat id {conversation_id:?}: {e}"))
    })?;
    Ok(Recipient::Id(ChatId(id)))
}

/// 私聊（正 chat_id）結束 topic 用 `deleteForumTopic`；forum 超群用 `closeForumTopic`。
fn private_chat_ends_topic_by_delete(chat_id: i64) -> bool {
    chat_id > 0
}

struct PendingAsk {
    tx: oneshot::Sender<String>,
}

/// Inbox 確認清單 inline 按鈕的動作：`inbox:add|dismiss|done:<chat_id>:<thread_key>:<message_id>`
///（`thread_key` 為 `_` 代表 DM／forum General）。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum InboxCallbackAction {
    Add,
    Dismiss,
    Done,
}

/// Inbox 確認按鈕處理結局；adapter 只依此組回答文字與鍵盤狀態。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum InboxActionResult {
    /// 目的地回傳的不透明 ref；純數字時 toast／狀態列加 `#` 前綴。
    Added {
        r#ref: String,
    },
    Dismissed,
    AlreadyProcessed,
    /// sink 仍在執行中；保留鍵盤、不重跑。
    Processing,
    NotFound,
    Failed {
        reason: String,
    },
}

/// 建議「加入待辦」的結局。HTTP 與 Telegram 按鈕共用。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum AdviceAcceptOutcome {
    Added {
        r#ref: String,
    },
    AlreadyAdded {
        r#ref: String,
    },
    Processing,
    InvalidState,
    NoSource,
    NotFound,
    /// 來源列在，但 inbox 紀錄不在。
    SourceMissing,
    Failed {
        reason: String,
    },
}

/// `set_inbox_handler` 閉包回傳、由 `handle_callback` await 的 boxed future。
pub type InboxActionFuture =
    std::pin::Pin<Box<dyn std::future::Future<Output = InboxActionResult> + Send>>;

/// `set_advice_handler` 閉包回傳、由 `handle_callback` await 的 boxed future。
pub type AdviceActionFuture =
    std::pin::Pin<Box<dyn std::future::Future<Output = AdviceCallbackReply> + Send>>;

const CALLBACK_ANSWER_CHAR_LIMIT: usize = 200;

/// 建議通知的 inline 鍵盤。`clear` 為真時回空列表，edit 用來移除按鈕。
pub fn advice_keyboard(
    advice_id: i64,
    todo_ref: Option<&str>,
    clear: bool,
) -> Vec<Vec<ChatButton>> {
    if clear {
        return Vec::new();
    }
    let (text, callback_data) = match todo_ref {
        Some(todo_ref) => (
            format!("已加入待辦 {}", format_todo_ref(todo_ref)),
            format!("advice:done:{advice_id}"),
        ),
        None => ("加入待辦".to_string(), format!("advice:add:{advice_id}")),
    };
    vec![vec![ChatButton {
        text,
        callback_data,
    }]]
}

pub fn advice_callback_reply(advice_id: i64, outcome: &AdviceAcceptOutcome) -> AdviceCallbackReply {
    match outcome {
        AdviceAcceptOutcome::Added { r#ref } | AdviceAcceptOutcome::AlreadyAdded { r#ref } => {
            AdviceCallbackReply {
                text: truncate_callback_answer(&format!("已加入待辦 {}", format_todo_ref(r#ref))),
                show_alert: false,
                keyboard: Some(advice_keyboard(advice_id, Some(r#ref), false)),
            }
        }
        AdviceAcceptOutcome::Processing => AdviceCallbackReply {
            text: "正在加入，請稍候".into(),
            show_alert: false,
            keyboard: None,
        },
        AdviceAcceptOutcome::InvalidState => AdviceCallbackReply {
            text: "狀態不符".into(),
            show_alert: false,
            keyboard: Some(Vec::new()),
        },
        AdviceAcceptOutcome::NoSource => AdviceCallbackReply {
            text: "沒有可加入的來源訊息".into(),
            show_alert: false,
            keyboard: Some(Vec::new()),
        },
        AdviceAcceptOutcome::NotFound => AdviceCallbackReply {
            text: "找不到建議".into(),
            show_alert: false,
            keyboard: Some(Vec::new()),
        },
        AdviceAcceptOutcome::SourceMissing => AdviceCallbackReply {
            text: "找不到來源訊息".into(),
            show_alert: false,
            keyboard: Some(Vec::new()),
        },
        AdviceAcceptOutcome::Failed { reason } => AdviceCallbackReply {
            text: truncate_callback_answer(&format!("加入失敗：{reason}")),
            show_alert: true,
            keyboard: None,
        },
    }
}

pub fn advice_done_reply(advice_id: i64, state: &AdvicePressState) -> AdviceCallbackReply {
    match state {
        AdvicePressState::Added { todo_ref } => advice_callback_reply(
            advice_id,
            &AdviceAcceptOutcome::AlreadyAdded {
                r#ref: todo_ref.clone(),
            },
        ),
        AdvicePressState::Open => AdviceCallbackReply {
            text: "尚未加入待辦".into(),
            show_alert: false,
            keyboard: Some(advice_keyboard(advice_id, None, false)),
        },
        AdvicePressState::Inactive => {
            advice_callback_reply(advice_id, &AdviceAcceptOutcome::InvalidState)
        }
        AdvicePressState::Missing => {
            advice_callback_reply(advice_id, &AdviceAcceptOutcome::NotFound)
        }
    }
}

fn advice_buttons_markup(buttons: &[Vec<ChatButton>]) -> InlineKeyboardMarkup {
    InlineKeyboardMarkup::new(buttons.iter().map(|row| {
        row.iter()
            .map(|button| {
                InlineKeyboardButton::callback(button.text.clone(), button.callback_data.clone())
            })
            .collect::<Vec<_>>()
    }))
}

/// 純數字 ref 顯示為 `#N`；其餘原樣（例如 URL）。
fn format_todo_ref(todo_ref: &str) -> String {
    if !todo_ref.is_empty() && todo_ref.chars().all(|c| c.is_ascii_digit()) {
        format!("#{todo_ref}")
    } else {
        todo_ref.to_string()
    }
}

/// 回答文字與是否 `show_alert`；失敗為彈窗，其餘為 toast。超過 200 字元截斷並補 `…`。
pub fn inbox_action_answer(result: &InboxActionResult) -> (String, bool) {
    let (text, show_alert) = match result {
        InboxActionResult::Added { r#ref } => {
            (format!("已加入待辦 {}", format_todo_ref(r#ref)), false)
        }
        InboxActionResult::Dismissed => ("已略過".to_string(), false),
        InboxActionResult::AlreadyProcessed => ("這則已處理過".to_string(), false),
        InboxActionResult::Processing => ("處理中".to_string(), false),
        InboxActionResult::NotFound => ("找不到這則訊息".to_string(), false),
        InboxActionResult::Failed { reason } => (format!("處理失敗：{reason}"), true),
    };
    (truncate_callback_answer(&text), show_alert)
}

/// 狀態按鈕文字；`Processing`／`NotFound`／`Failed` 為 `None`（不編輯鍵盤）。
pub fn inbox_action_status_text(result: &InboxActionResult) -> Option<String> {
    match result {
        InboxActionResult::Added { r#ref } => {
            Some(format!("✅ 已加入待辦 {}", format_todo_ref(r#ref)))
        }
        InboxActionResult::Dismissed => Some("⏭ 已略過".to_string()),
        InboxActionResult::AlreadyProcessed => Some("✔ 已處理過".to_string()),
        InboxActionResult::Processing
        | InboxActionResult::NotFound
        | InboxActionResult::Failed { .. } => None,
    }
}

/// `Done` 不編輯鍵盤；其餘結局沿用 `inbox_action_status_text`。
fn inbox_keyboard_edit_label(
    action: InboxCallbackAction,
    result: &InboxActionResult,
) -> Option<String> {
    if action == InboxCallbackAction::Done {
        return None;
    }
    inbox_action_status_text(result)
}

fn truncate_callback_answer(text: &str) -> String {
    if text.chars().count() <= CALLBACK_ANSWER_CHAR_LIMIT {
        return text.to_string();
    }
    let mut out: String = text.chars().take(CALLBACK_ANSWER_CHAR_LIMIT - 1).collect();
    out.push('…');
    out
}

fn inbox_done_callback_data(pressed: &str) -> Option<String> {
    let cb = parse_inbox_callback_data(pressed)?;
    let thread_key = cb.thread_id.as_deref().unwrap_or("_");
    Some(format!(
        "inbox:done:{}:{thread_key}:{}",
        cb.chat_id, cb.message_id
    ))
}

fn button_callback_data(button: &InlineKeyboardButton) -> Option<&str> {
    match &button.kind {
        InlineKeyboardButtonKind::CallbackData(data) => Some(data.as_str()),
        _ => None,
    }
}

/// 把 `callback_data` 相符的那一列換成單顆 `inbox:done:…` 狀態按鈕；無相符列則 `None`。
pub fn replace_matching_inbox_keyboard_row(
    markup: &InlineKeyboardMarkup,
    pressed_data: &str,
    status_text: &str,
) -> Option<InlineKeyboardMarkup> {
    let done_data = inbox_done_callback_data(pressed_data)?;
    let mut found = false;
    let mut rows = Vec::with_capacity(markup.inline_keyboard.len());
    for row in &markup.inline_keyboard {
        let matches = row
            .iter()
            .any(|button| button_callback_data(button) == Some(pressed_data));
        if matches {
            found = true;
            rows.push(vec![InlineKeyboardButton::callback(
                status_text,
                done_data.clone(),
            )]);
        } else {
            rows.push(row.clone());
        }
    }
    if found {
        Some(InlineKeyboardMarkup::new(rows))
    } else {
        None
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct InboxCallback {
    pub chat_id: i64,
    pub thread_id: Option<String>,
    pub message_id: i64,
    pub action: InboxCallbackAction,
}

/// 解析 inbox 確認按鈕的 `callback_data`；非 `inbox:` 前綴回 `None`（交給 `ask` oneshot 處理）。
pub fn parse_inbox_callback_data(data: &str) -> Option<InboxCallback> {
    let mut parts = data.splitn(5, ':');
    if parts.next()? != "inbox" {
        return None;
    }
    let action = match parts.next()? {
        "add" => InboxCallbackAction::Add,
        "dismiss" => InboxCallbackAction::Dismiss,
        "done" => InboxCallbackAction::Done,
        _ => return None,
    };
    let chat_id: i64 = parts.next()?.parse().ok()?;
    let thread_key = parts.next()?;
    let thread_id = if thread_key == "_" {
        None
    } else {
        Some(thread_key.to_string())
    };
    let message_id: i64 = parts.next()?.parse().ok()?;
    Some(InboxCallback {
        chat_id,
        thread_id,
        message_id,
        action,
    })
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AdviceCallbackAction {
    Add,
    Done,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AdviceCallback {
    pub advice_id: i64,
    pub action: AdviceCallbackAction,
    /// 按鈕所在訊息的 chat。由 `handle_callback` 從訊息填入，不是 callback data。
    pub message_chat_id: i64,
    /// 按鈕所在訊息的 id。由 `handle_callback` 從訊息填入，不是 callback data。
    pub message_id: i64,
}

/// 按下「已加入待辦」時的建議狀態。不觸發加入。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum AdvicePressState {
    Missing,
    Inactive,
    Open,
    Added { todo_ref: String },
}

/// callback 回答，以及要不要改鍵盤。`keyboard == None` 表示維持原鍵盤。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AdviceCallbackReply {
    pub text: String,
    pub show_alert: bool,
    pub keyboard: Option<Vec<Vec<ChatButton>>>,
}

/// 一則 callback 該走 inbox、advice 還是 `ask` oneshot；純函式，不碰 `pending`／網路。
#[derive(Debug)]
enum CallbackRoute {
    Inbox(InboxCallback),
    Advice(AdviceCallback),
    Ask { ask_id: String, choice_id: String },
    Unrecognized,
}

fn parse_advice_callback(data: &str) -> Option<AdviceCallback> {
    let rest = data.strip_prefix("advice:")?;
    let (action, id) = rest.split_once(':')?;
    let advice_id = id.parse().ok()?;
    let action = match action {
        "add" => AdviceCallbackAction::Add,
        "done" => AdviceCallbackAction::Done,
        _ => return None,
    };
    Some(AdviceCallback {
        advice_id,
        action,
        message_chat_id: 0,
        message_id: 0,
    })
}

/// 按的人是否在該訊息所屬聊天的允許名單。沒有訊息 chat、chat 不在名單、或使用者不在該 chat，都拒絕。
fn callback_presser_allowed(
    allowed_users_by_chat: &HashMap<i64, HashSet<i64>>,
    chat_id: Option<i64>,
    user_id: i64,
) -> bool {
    let Some(chat_id) = chat_id else {
        return false;
    };
    allowed_users_by_chat
        .get(&chat_id)
        .is_some_and(|users| users.contains(&user_id))
}

/// 允許才回傳路由。拒絕時不回傳 Ask，呼叫端不得解析 ask。
fn admit_callback(
    allowed_users_by_chat: &HashMap<i64, HashSet<i64>>,
    chat_id: Option<i64>,
    user_id: i64,
    data: &str,
) -> Result<CallbackRoute, &'static str> {
    if !callback_presser_allowed(allowed_users_by_chat, chat_id, user_id) {
        return Err("你沒有權限操作這個按鈕");
    }
    Ok(route_callback_data(data))
}

/// 給按鈕者看的失敗文字。原始原因只寫 log。
pub fn visible_callback_failure(reason: &str) -> String {
    tracing::error!(reason, "callback 動作失敗");
    "加入待辦失敗，請到控制台查看".into()
}

fn route_callback_data(data: &str) -> CallbackRoute {
    if let Some(cb) = parse_inbox_callback_data(data) {
        return CallbackRoute::Inbox(cb);
    }
    if data.starts_with("advice:") {
        return match parse_advice_callback(data) {
            Some(cb) => CallbackRoute::Advice(cb),
            None => CallbackRoute::Unrecognized,
        };
    }
    match data.split_once(':') {
        Some((a, b)) => CallbackRoute::Ask {
            ask_id: a.to_string(),
            choice_id: b.to_string(),
        },
        None => CallbackRoute::Unrecognized,
    }
}

pub struct TelegramAdapter {
    bot: Bot,
    allowed_users_by_chat: HashMap<i64, HashSet<i64>>,
    allowed_thread_ids_by_chat: HashMap<i64, HashSet<Option<i32>>>,
    bot_username: Mutex<Option<String>>,
    /// `start()` 快取；MTProto 私聊 fallback 用（Bot API `conversation_id` 是對方，不是 bot）。
    bot_user_id: std::sync::Mutex<Option<i64>>,
    inbox_tx: mpsc::UnboundedSender<IncomingMessage>,
    inbox_rx: Mutex<Option<mpsc::UnboundedReceiver<IncomingMessage>>>,
    pending: Mutex<HashMap<String, PendingAsk>>,
    /// 設定後接手 `inbox:` 前綴的 callback；未設定時該類 callback 直接丟棄（仍不動 `pending`）。
    inbox_handler: OnceLock<Arc<dyn Fn(InboxCallback) -> InboxActionFuture + Send + Sync>>,
    /// 設定後接手 `advice:` 前綴的 callback；未設定時回答收件匣未在執行中。
    advice_handler: OnceLock<Arc<dyn Fn(AdviceCallback) -> AdviceActionFuture + Send + Sync>>,
}

/// Bot API 請求總逾時；涵蓋大檔 `sendDocument` 上傳與 `download_file` 下載。
const BOT_HTTP_TIMEOUT: std::time::Duration = std::time::Duration::from_secs(300);
const BOT_HTTP_CONNECT_TIMEOUT: std::time::Duration = std::time::Duration::from_secs(10);

fn bot_http_client() -> reqwest::Client {
    reqwest::Client::builder()
        .connect_timeout(BOT_HTTP_CONNECT_TIMEOUT)
        .timeout(BOT_HTTP_TIMEOUT)
        .tcp_nodelay(true)
        .build()
        .expect("Bot API HTTP client 建構失敗")
}

impl TelegramAdapter {
    pub fn new(
        token: &str,
        allowed_users_by_chat: HashMap<i64, Vec<i64>>,
        allowed_thread_ids_by_chat: HashMap<i64, Vec<Option<i32>>>,
    ) -> Arc<Self> {
        Self::with_api_url_override(
            token,
            allowed_users_by_chat,
            allowed_thread_ids_by_chat,
            None,
        )
    }

    /// `api_url_override` 為 `Some` 時，所有 Bot API 呼叫（含 getMe、檔案、callback、編輯）改打該基底。
    pub fn with_api_url_override(
        token: &str,
        allowed_users_by_chat: HashMap<i64, Vec<i64>>,
        allowed_thread_ids_by_chat: HashMap<i64, Vec<Option<i32>>>,
        api_url_override: Option<reqwest::Url>,
    ) -> Arc<Self> {
        let mut bot = Bot::with_client(token, bot_http_client());
        if let Some(url) = api_url_override {
            let host = url.host_str().unwrap_or("").to_string();
            tracing::warn!(
                host = %host,
                "{TELEBRAIN_TELEGRAM_API_URL_ENV} 覆寫 Bot API 基底"
            );
            bot = bot.set_api_url(url);
        }
        let (inbox_tx, inbox_rx) = mpsc::unbounded_channel();
        Arc::new(Self {
            bot,
            allowed_users_by_chat: allowed_users_by_chat
                .into_iter()
                .map(|(k, v)| (k, v.into_iter().collect()))
                .collect(),
            allowed_thread_ids_by_chat: allowed_thread_ids_by_chat
                .into_iter()
                .map(|(k, v)| (k, v.into_iter().collect()))
                .collect(),
            bot_username: Mutex::new(None),
            bot_user_id: std::sync::Mutex::new(None),
            inbox_tx,
            inbox_rx: Mutex::new(Some(inbox_rx)),
            pending: Mutex::new(HashMap::new()),
            inbox_handler: OnceLock::new(),
            advice_handler: OnceLock::new(),
        })
    }

    /// `start()` 快取的 bot user id；MTProto 私聊 fallback 用。啟動前呼叫回 `None`。
    pub fn bot_user_id(&self) -> Option<i64> {
        *self.bot_user_id.lock().unwrap()
    }

    /// 取得傳送給大腦排隊的 sender 端。
    pub fn inbox_sender(&self) -> mpsc::UnboundedSender<IncomingMessage> {
        self.inbox_tx.clone()
    }

    /// 只能設定一次（開機時）；重複呼叫忽略後來的。
    pub fn set_inbox_handler(
        &self,
        handler: Arc<dyn Fn(InboxCallback) -> InboxActionFuture + Send + Sync>,
    ) {
        let _ = self.inbox_handler.set(handler);
    }

    /// 只能設定一次（開機時）；重複呼叫忽略後來的。
    pub fn set_advice_handler(
        &self,
        handler: Arc<dyn Fn(AdviceCallback) -> AdviceActionFuture + Send + Sync>,
    ) {
        let _ = self.advice_handler.set(handler);
    }

    async fn handle_message(self: &Arc<Self>, msg: Message) {
        if msg.text().is_none() && msg.document().is_none() {
            tracing::debug!(
                chat_id = msg.chat.id.0,
                "丟棄訊息：非文字訊息（service message，如改 thread 名、貼圖、置頂）"
            );
            return;
        }
        let chat_id = msg.chat.id.0;
        let Some(allowed_users) = self.allowed_users_by_chat.get(&chat_id) else {
            tracing::warn!(chat_id, "丟棄訊息：不在白名單裡");
            return;
        };
        let sender = msg.from.as_ref().map(|u| u.id.0 as i64);
        if !sender.is_some_and(|s| allowed_users.contains(&s)) {
            tracing::warn!(chat_id, ?sender, "丟棄訊息：sender 不在該 chat 的白名單裡");
            return;
        }

        let thread_id = incoming_thread_id(msg.thread_id.map(|t| t.0.0));
        if let Some(allowed_threads) = self.allowed_thread_ids_by_chat.get(&chat_id)
            && !is_thread_allowed(thread_id.as_deref(), Some(allowed_threads))
        {
            tracing::warn!(chat_id, ?thread_id, "丟棄訊息：不在允許 thread 清單裡");
            return;
        }

        let bot_username = self.bot_username.lock().await.clone();
        let mentions: Vec<String> = msg
            .parse_entities()
            .into_iter()
            .flatten()
            .filter(|e| matches!(e.kind(), teloxide::types::MessageEntityKind::Mention))
            .map(|e| e.text().to_string())
            .collect();
        let raw_text = msg.text().or(msg.caption()).unwrap_or("");
        let text = strip_leading_mention(raw_text, bot_username.as_deref());
        let text = apply_fyr_prefix(&text, msg.forward_origin());

        let attachment = msg.document().map(|doc| {
            let file_name = doc
                .file_name
                .clone()
                .unwrap_or_else(|| doc.file.unique_id.to_string());
            PendingAttachment {
                file_name,
                source_id: doc.file.id.0.clone(),
                downloader: Arc::new(TelegramAttachmentDownloader {
                    bot: self.bot.clone(),
                    file_id: doc.file.id.clone(),
                }),
            }
        });

        let incoming = IncomingMessage {
            conversation_id: chat_id.to_string(),
            message_id: msg.id.0.to_string(),
            sender_id: msg
                .from
                .as_ref()
                .map(|u| u.id.0.to_string())
                .unwrap_or_default(),
            text,
            thread_id,
            reply_to_message_id: msg.reply_to_message().map(|m| m.id.0.to_string()),
            mentioned: is_mentioned(&mentions, bot_username.as_deref()),
            is_group: !matches!(msg.chat.kind, teloxide::types::ChatKind::Private(_)),
            attachment,
        };
        let _ = self.inbox_tx.send(incoming);
    }

    async fn handle_callback(self: &Arc<Self>, query: CallbackQuery) {
        let Some(data) = query.data.clone() else {
            return;
        };
        let located = query
            .message
            .as_ref()
            .and_then(|message| message.regular_message());
        let chat_id = located.map(|message| message.chat.id.0);
        let message_id = located.map(|message| message.id.0 as i64);
        let user_id = query.from.id.0 as i64;
        let route = match admit_callback(&self.allowed_users_by_chat, chat_id, user_id, &data) {
            Ok(route) => route,
            Err(text) => {
                let _ = self
                    .bot
                    .answer_callback_query(query.id.clone())
                    .text(text)
                    .await;
                return;
            }
        };

        match route {
            CallbackRoute::Inbox(cb) => {
                // 專用 handler；絕不動 `pending`（那是 `ask` oneshot 的地盤）。
                let Some(handler) = self.inbox_handler.get() else {
                    let _ = self.bot.answer_callback_query(query.id.clone()).await;
                    return;
                };
                let result = handler(cb.clone()).await;
                let (text, show_alert) = match &result {
                    InboxActionResult::Failed { reason } => {
                        (visible_callback_failure(reason), true)
                    }
                    other => inbox_action_answer(other),
                };
                let mut answer = self.bot.answer_callback_query(query.id.clone()).text(text);
                if show_alert {
                    answer = answer.show_alert(true);
                }
                let _ = answer.await;

                let Some(status_text) = inbox_keyboard_edit_label(cb.action, &result) else {
                    return;
                };
                let Some(msg) = query.message.as_ref().and_then(|m| m.regular_message()) else {
                    return;
                };
                let Some(markup) = msg.reply_markup() else {
                    return;
                };
                let Some(new_markup) =
                    replace_matching_inbox_keyboard_row(markup, &data, &status_text)
                else {
                    return;
                };
                match self
                    .bot
                    .edit_message_reply_markup(msg.chat.id, msg.id)
                    .reply_markup(new_markup)
                    .await
                {
                    Ok(_) => {}
                    Err(RequestError::Api(ApiError::MessageNotModified)) => {
                        tracing::debug!(
                            chat_id = msg.chat.id.0,
                            message_id = msg.id.0,
                            "inbox 鍵盤編輯：內容未變"
                        );
                    }
                    Err(err) => {
                        tracing::warn!(error = %err, "inbox 鍵盤編輯失敗");
                    }
                }
            }
            CallbackRoute::Advice(cb) => {
                let (Some(message_chat_id), Some(message_id)) = (chat_id, message_id) else {
                    let _ = self
                        .bot
                        .answer_callback_query(query.id.clone())
                        .text("這個按鈕已失效")
                        .await;
                    return;
                };
                let cb = AdviceCallback {
                    message_chat_id,
                    message_id,
                    ..cb
                };
                let Some(handler) = self.advice_handler.get() else {
                    let _ = self
                        .bot
                        .answer_callback_query(query.id.clone())
                        .text("收件匣未在執行中")
                        .await;
                    return;
                };
                let reply = handler(cb).await;
                let mut answer = self
                    .bot
                    .answer_callback_query(query.id.clone())
                    .text(reply.text);
                if reply.show_alert {
                    answer = answer.show_alert(true);
                }
                let _ = answer.await;
                let Some(keyboard) = reply.keyboard else {
                    return;
                };
                let Some(msg) = query.message.as_ref().and_then(|m| m.regular_message()) else {
                    return;
                };
                match self
                    .bot
                    .edit_message_reply_markup(msg.chat.id, msg.id)
                    .reply_markup(advice_buttons_markup(&keyboard))
                    .await
                {
                    Ok(_) => {}
                    Err(RequestError::Api(ApiError::MessageNotModified)) => {}
                    Err(err) => {
                        tracing::warn!(error = %err, "advice 鍵盤編輯失敗");
                    }
                }
            }
            CallbackRoute::Ask { ask_id, choice_id } => {
                let _ = self.bot.answer_callback_query(query.id.clone()).await;
                let mut pending = self.pending.lock().await;
                if let Some(entry) = pending.remove(&ask_id) {
                    let _ = entry.tx.send(choice_id);
                }
            }
            CallbackRoute::Unrecognized => {
                let _ = self.bot.answer_callback_query(query.id.clone()).await;
            }
        }
    }

    /// Fire-and-forget 送出 inbox 確認清單：訊息文字 + 每候選一組「進 todo」「略過」
    /// inline 按鈕，`callback_data` 走 `inbox:add|dismiss:<chat_id>:<thread_key>:<message_id>`。
    /// 不註冊到 `pending`——按鈕可以放很久沒人按，不是 `ask` 的逾時語意。
    pub async fn send_confirm_list(
        &self,
        conversation_id: &str,
        thread_id: Option<&str>,
        list: &crate::inbox::pipeline::ConfirmList,
    ) -> Result<(), ChatError> {
        let mut body = list.header.clone();
        for entry in &list.entries {
            body.push('\n');
            body.push('\n');
            body.push_str(&entry.text);
        }
        let keyboard = InlineKeyboardMarkup::new(list.entries.iter().map(|e| {
            let thread_key = e.thread_id.as_deref().unwrap_or("_");
            vec![
                InlineKeyboardButton::callback(
                    "進 todo",
                    format!("inbox:add:{}:{thread_key}:{}", e.chat_id, e.message_id),
                ),
                InlineKeyboardButton::callback(
                    "略過",
                    format!("inbox:dismiss:{}:{thread_key}:{}", e.chat_id, e.message_id),
                ),
            ]
        }));
        let recipient = recipient_of(conversation_id)?;
        let mut req = self
            .bot
            .send_message(recipient, body)
            .reply_markup(keyboard);
        if let Some(tid) = api_message_thread_id(thread_id) {
            req = req.message_thread_id(ThreadId(MessageId(tid)));
        }
        req.await.map_err(|e| ChatError::Other(e.into()))?;
        Ok(())
    }
}

#[async_trait]
impl ChatAdapter for TelegramAdapter {
    fn max_message_length(&self) -> usize {
        TELEGRAM_MESSAGE_LIMIT
    }

    async fn start(&self) -> Result<(), ChatError> {
        let me = self
            .bot
            .get_me()
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        *self.bot_username.lock().await = Some(me.username().to_string());
        *self.bot_user_id.lock().unwrap() = Some(me.id.0 as i64);
        tracing::info!(
            chats = ?self.allowed_users_by_chat.keys().collect::<Vec<_>>(),
            "Telegram 開始輪詢"
        );
        Ok(())
    }

    async fn stop(&self) -> Result<(), ChatError> {
        tracing::info!("Telegram 已斷線");
        Ok(())
    }

    async fn preflight(&self, conversation_id: &str) -> Result<(), ChatError> {
        let chat_id: i64 = conversation_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 chat id: {e}")))?;
        let chat = self
            .bot
            .get_chat(ChatId(chat_id))
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        let me = self
            .bot
            .get_me()
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        let member = self
            .bot
            .get_chat_member(ChatId(chat_id), me.id)
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        let (is_administrator, can_manage_topics) = match &member.kind {
            ChatMemberKind::Owner(_) => (true, true),
            ChatMemberKind::Administrator(admin) => (true, admin.can_manage_topics),
            _ => (false, false),
        };
        let has_topics_enabled = bot_has_topics_enabled(&self.bot).await?;
        let check = classify_group_preflight(
            conversation_id,
            is_forum(&chat),
            is_private_chat(&chat),
            has_topics_enabled,
            is_administrator,
            can_manage_topics,
        )
        .map_err(ChatError::Other)?;
        match check {
            ForumCheck::TopicsReady => {
                tracing::info!(conversation_id, "群組檢查通過，開得了 topic");
            }
            ForumCheck::PrivateTopicsReady => {
                tracing::info!(
                    conversation_id,
                    "私聊 topics mode 已啟用，可在此 /task 開 topic"
                );
            }
            ForumCheck::TopicsUnavailable => {
                tracing::warn!(
                    conversation_id,
                    "group_id 無法開任務 topic（非 forum 群，或私聊未開 BotFather topics mode）；啟動繼續"
                );
            }
        }
        Ok(())
    }

    fn listen(&self) -> BoxStream<'static, IncomingMessage> {
        let rx = self
            .inbox_rx
            .try_lock()
            .expect("listen() 只能被呼叫一次")
            .take()
            .expect("listen() 只能被呼叫一次");
        Box::pin(tokio_stream::wrappers::UnboundedReceiverStream::new(rx))
    }

    async fn send(
        &self,
        conversation_id: &str,
        text: &str,
        thread_id: Option<&str>,
        reply_to_message_id: Option<&str>,
        format: MessageFormat,
    ) -> Result<String, ChatError> {
        if format.uses_rich_message() {
            let chat_id: i64 = conversation_id.parse().map_err(|e| {
                ChatError::Other(anyhow::anyhow!("不合法的 chat id {conversation_id:?}: {e}"))
            })?;
            let content = super::rich_message::resolve_rich_message_content(text)?;
            let path = match &content {
                super::rich_message::RichMessageContent::Markdown(_) => "markdown",
                super::rich_message::RichMessageContent::Blocks(_) => "blocks",
            };
            tracing::info!(chat_id, path, text = %text, "sendRichMessage 送出內容");
            return super::rich_message::send_rich_message(
                self.bot.client(),
                self.bot.api_url(),
                self.bot.token(),
                chat_id,
                api_message_thread_id(thread_id),
                reply_to_message_id.and_then(|s| s.parse::<i32>().ok()),
                content,
            )
            .await;
        }
        let recipient = recipient_of(conversation_id)?;
        let mut req = self.bot.send_message(recipient, text);
        if let Some(tid) = api_message_thread_id(thread_id) {
            req = req.message_thread_id(ThreadId(MessageId(tid)));
        }
        if let Some(parse_mode) = parse_mode_of(format) {
            req = req.parse_mode(parse_mode);
        }
        if let Some(reply_id) = reply_to_message_id.and_then(|s| s.parse::<i32>().ok()) {
            req = req.reply_parameters(teloxide::types::ReplyParameters::new(MessageId(reply_id)));
        }
        let sent = req.await.map_err(|e| ChatError::Other(e.into()))?;
        Ok(sent.id.0.to_string())
    }

    async fn edit(
        &self,
        conversation_id: &str,
        message_id: &str,
        text: &str,
        format: MessageFormat,
    ) -> Result<(), ChatError> {
        let recipient = recipient_of(conversation_id)?;
        let mid: i32 = message_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 message id: {e}")))?;
        let mut req = self.bot.edit_message_text(recipient, MessageId(mid), text);
        if let Some(parse_mode) = parse_mode_of(format) {
            req = req.parse_mode(parse_mode);
        }
        match req.await {
            Ok(_) => Ok(()),
            Err(RequestError::Api(ApiError::MessageNotModified)) => Ok(()),
            Err(e) => Err(ChatError::Other(e.into())),
        }
    }

    async fn send_with_buttons(
        &self,
        conversation_id: &str,
        text: &str,
        thread_id: Option<&str>,
        reply_to_message_id: Option<&str>,
        format: MessageFormat,
        buttons: &[Vec<ChatButton>],
    ) -> Result<String, ChatError> {
        if format.uses_rich_message() {
            return self
                .send(
                    conversation_id,
                    text,
                    thread_id,
                    reply_to_message_id,
                    format,
                )
                .await;
        }
        let recipient = recipient_of(conversation_id)?;
        let mut req = self
            .bot
            .send_message(recipient, text)
            .reply_markup(advice_buttons_markup(buttons));
        if let Some(tid) = api_message_thread_id(thread_id) {
            req = req.message_thread_id(ThreadId(MessageId(tid)));
        }
        if let Some(parse_mode) = parse_mode_of(format) {
            req = req.parse_mode(parse_mode);
        }
        if let Some(reply_id) = reply_to_message_id.and_then(|s| s.parse::<i32>().ok()) {
            req = req.reply_parameters(teloxide::types::ReplyParameters::new(MessageId(reply_id)));
        }
        let sent = req.await.map_err(|e| ChatError::Other(e.into()))?;
        Ok(sent.id.0.to_string())
    }

    async fn edit_with_buttons(
        &self,
        conversation_id: &str,
        message_id: &str,
        text: &str,
        format: MessageFormat,
        buttons: &[Vec<ChatButton>],
    ) -> Result<(), ChatError> {
        let recipient = recipient_of(conversation_id)?;
        let mid: i32 = message_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 message id: {e}")))?;
        let mut req = self
            .bot
            .edit_message_text(recipient, MessageId(mid), text)
            .reply_markup(advice_buttons_markup(buttons));
        if let Some(parse_mode) = parse_mode_of(format) {
            req = req.parse_mode(parse_mode);
        }
        match req.await {
            Ok(_) => Ok(()),
            Err(RequestError::Api(ApiError::MessageNotModified)) => Ok(()),
            Err(e) => Err(ChatError::Other(e.into())),
        }
    }

    async fn delete_message(
        &self,
        conversation_id: &str,
        message_id: &str,
    ) -> Result<(), ChatError> {
        let recipient = recipient_of(conversation_id)?;
        let mid: i32 = message_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 message id: {e}")))?;
        self.bot
            .delete_message(recipient, MessageId(mid))
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        Ok(())
    }

    async fn send_file(
        &self,
        conversation_id: &str,
        path: &str,
        thread_id: Option<&str>,
        caption: Option<&str>,
    ) -> Result<String, ChatError> {
        use teloxide::types::InputFile;

        let recipient = recipient_of(conversation_id)?;
        let document = InputFile::file(path);
        let mut req = self.bot.send_document(recipient, document);
        if let Some(tid) = api_message_thread_id(thread_id) {
            req = req.message_thread_id(ThreadId(MessageId(tid)));
        }
        if let Some(cap) = caption.filter(|s| !s.is_empty()) {
            req = req.caption(cap);
        }
        let sent = req.await.map_err(|e| ChatError::Other(e.into()))?;
        Ok(sent.id.0.to_string())
    }

    async fn open_thread(&self, conversation_id: &str, title: &str) -> Result<String, ChatError> {
        let recipient = recipient_of(conversation_id)?;
        let name: String = title.chars().take(128).collect();
        let topic = self
            .bot
            .create_forum_topic(recipient, name)
            .await
            .map_err(|e| ChatError::Other(e.into()))?;
        Ok(topic.thread_id.0.0.to_string())
    }

    async fn close_thread(&self, conversation_id: &str, thread_id: &str) -> Result<(), ChatError> {
        let recipient = recipient_of(conversation_id)?;
        let chat_id: i64 = conversation_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 chat id: {e}")))?;
        let tid: i32 = thread_id
            .parse()
            .map_err(|e| ChatError::Other(anyhow::anyhow!("不合法的 thread id: {e}")))?;
        let thread = ThreadId(MessageId(tid));
        if private_chat_ends_topic_by_delete(chat_id) {
            self.bot
                .delete_forum_topic(recipient, thread)
                .await
                .map_err(|e| ChatError::Other(e.into()))?;
        } else {
            self.bot
                .close_forum_topic(recipient, thread)
                .await
                .map_err(|e| ChatError::Other(e.into()))?;
        }
        Ok(())
    }

    async fn ask(
        &self,
        conversation_id: &str,
        question: &str,
        choices: &[Choice],
        thread_id: Option<&str>,
        timeout_seconds: f64,
    ) -> Result<Option<String>, ChatError> {
        let ask_id = uuid::Uuid::new_v4().simple().to_string()[..12].to_string();
        let keyboard = InlineKeyboardMarkup::new(choices.iter().map(|c| {
            vec![InlineKeyboardButton::callback(
                c.label.clone(),
                format!("{ask_id}:{}", c.id),
            )]
        }));

        let recipient = recipient_of(conversation_id)?;
        let mut req = self
            .bot
            .send_message(recipient, question)
            .reply_markup(keyboard);
        if let Some(tid) = api_message_thread_id(thread_id) {
            req = req.message_thread_id(ThreadId(MessageId(tid)));
        }
        req.await.map_err(|e| ChatError::Other(e.into()))?;

        let (tx, rx) = oneshot::channel();
        self.pending
            .lock()
            .await
            .insert(ask_id.clone(), PendingAsk { tx });

        let result =
            tokio::time::timeout(std::time::Duration::from_secs_f64(timeout_seconds), rx).await;
        self.pending.lock().await.remove(&ask_id);
        match result {
            Ok(Ok(choice_id)) => Ok(Some(choice_id)),
            _ => Ok(None),
        }
    }
}

/// 起 dispatcher，把收到的更新導進 `adapter` 的 inbox；持續執行直到程式結束。
pub async fn run_dispatcher(adapter: Arc<TelegramAdapter>) {
    let bot = adapter.bot.clone();
    let handler = dptree::entry()
        .branch(Update::filter_message().endpoint({
            let adapter = adapter.clone();
            move |msg: Message| {
                let adapter = adapter.clone();
                async move {
                    adapter.handle_message(msg).await;
                    respond(())
                }
            }
        }))
        .branch(Update::filter_callback_query().endpoint({
            let adapter = adapter.clone();
            move |query: CallbackQuery| {
                let adapter = adapter.clone();
                async move {
                    adapter.handle_callback(query).await;
                    respond(())
                }
            }
        }));

    Dispatcher::builder(bot, handler)
        .enable_ctrlc_handler()
        .build()
        .dispatch()
        .await;
}

#[cfg(test)]
mod tests {
    use super::*;

    mod inbox_callback_routing_tests {
        use super::*;

        #[test]
        fn done_callback_data_parses_and_routes_to_inbox() {
            let cb = parse_inbox_callback_data("inbox:done:-100123:42:9001").unwrap();
            assert_eq!(cb.action, InboxCallbackAction::Done);
            assert_eq!(cb.chat_id, -100123);
            assert_eq!(cb.thread_id.as_deref(), Some("42"));
            assert_eq!(cb.message_id, 9001);
            match route_callback_data("inbox:done:-100123:42:9001") {
                CallbackRoute::Inbox(parsed) => {
                    assert_eq!(parsed.action, InboxCallbackAction::Done);
                }
                _ => panic!("inbox:done: 應該走 Inbox 分支，不是 Ask"),
            }
        }

        #[test]
        fn inbox_action_answer_maps_each_outcome() {
            let cases = [
                (
                    InboxActionResult::Added { r#ref: "12".into() },
                    "已加入待辦 #12",
                    false,
                ),
                (
                    InboxActionResult::Added {
                        r#ref: "https://notion.example/p1".into(),
                    },
                    "已加入待辦 https://notion.example/p1",
                    false,
                ),
                (InboxActionResult::Dismissed, "已略過", false),
                (InboxActionResult::AlreadyProcessed, "這則已處理過", false),
                (InboxActionResult::Processing, "處理中", false),
                (InboxActionResult::NotFound, "找不到這則訊息", false),
                (
                    InboxActionResult::Failed {
                        reason: "disk full".into(),
                    },
                    "處理失敗：disk full",
                    true,
                ),
            ];
            for (result, expected_text, expected_alert) in cases {
                let (text, show_alert) = inbox_action_answer(&result);
                assert_eq!(text, expected_text);
                assert_eq!(show_alert, expected_alert);
            }
        }

        #[test]
        fn inbox_action_answer_truncates_long_failure_to_200_chars() {
            let reason = "x".repeat(250);
            let (text, show_alert) = inbox_action_answer(&InboxActionResult::Failed { reason });
            assert!(show_alert);
            assert_eq!(text.chars().count(), 200);
            assert!(text.ends_with('…'));
        }

        #[test]
        fn inbox_action_status_text_maps_each_outcome() {
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::Added { r#ref: "12".into() })
                    .as_deref(),
                Some("✅ 已加入待辦 #12")
            );
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::Added {
                    r#ref: "https://notion.example/p1".into()
                })
                .as_deref(),
                Some("✅ 已加入待辦 https://notion.example/p1")
            );
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::Dismissed).as_deref(),
                Some("⏭ 已略過")
            );
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::AlreadyProcessed).as_deref(),
                Some("✔ 已處理過")
            );
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::Processing),
                None
            );
            assert_eq!(inbox_action_status_text(&InboxActionResult::NotFound), None);
            assert_eq!(
                inbox_action_status_text(&InboxActionResult::Failed {
                    reason: "disk full".into()
                }),
                None
            );
        }

        #[test]
        fn done_action_does_not_request_keyboard_edit() {
            assert_eq!(
                inbox_keyboard_edit_label(
                    InboxCallbackAction::Done,
                    &InboxActionResult::AlreadyProcessed
                ),
                None
            );
        }

        #[test]
        fn processing_and_failed_keep_keyboard_unchanged() {
            // handler 僅在 `inbox_keyboard_edit_label` 有文字時才 replace 鍵盤列。
            assert_eq!(
                inbox_keyboard_edit_label(InboxCallbackAction::Add, &InboxActionResult::Processing),
                None
            );
            assert_eq!(
                inbox_keyboard_edit_label(
                    InboxCallbackAction::Add,
                    &InboxActionResult::Failed {
                        reason: "disk full".into()
                    }
                ),
                None
            );
            assert_eq!(
                inbox_keyboard_edit_label(
                    InboxCallbackAction::Dismiss,
                    &InboxActionResult::Processing
                ),
                None
            );
            assert_eq!(
                inbox_keyboard_edit_label(
                    InboxCallbackAction::Dismiss,
                    &InboxActionResult::Failed {
                        reason: "sink boom".into()
                    }
                ),
                None
            );
        }

        fn two_candidate_keyboard() -> InlineKeyboardMarkup {
            InlineKeyboardMarkup::new([
                vec![
                    InlineKeyboardButton::callback("進 todo", "inbox:add:-100123:42:9001"),
                    InlineKeyboardButton::callback("略過", "inbox:dismiss:-100123:42:9001"),
                ],
                vec![
                    InlineKeyboardButton::callback("進 todo", "inbox:add:-100123:42:9002"),
                    InlineKeyboardButton::callback("略過", "inbox:dismiss:-100123:42:9002"),
                ],
            ])
        }

        #[test]
        fn replace_matching_inbox_keyboard_row_replaces_only_pressed_row() {
            let markup = two_candidate_keyboard();
            let updated = replace_matching_inbox_keyboard_row(
                &markup,
                "inbox:dismiss:-100123:42:9001",
                "⏭ 已略過",
            )
            .unwrap();
            assert_eq!(updated.inline_keyboard.len(), 2);
            assert_eq!(updated.inline_keyboard[0].len(), 1);
            let done = &updated.inline_keyboard[0][0];
            assert_eq!(done.text, "⏭ 已略過");
            assert_eq!(
                button_callback_data(done),
                Some("inbox:done:-100123:42:9001")
            );
            assert_eq!(updated.inline_keyboard[1], markup.inline_keyboard[1]);
        }

        #[test]
        fn replace_matching_inbox_keyboard_row_returns_none_when_unmatched() {
            let markup = two_candidate_keyboard();
            assert!(
                replace_matching_inbox_keyboard_row(
                    &markup,
                    "inbox:dismiss:-100123:42:9999",
                    "⏭ 已略過"
                )
                .is_none()
            );
        }

        #[test]
        fn add_callback_data_parses_chat_thread_and_message() {
            let cb = parse_inbox_callback_data("inbox:add:-100123:42:9001").unwrap();
            assert_eq!(cb.action, InboxCallbackAction::Add);
            assert_eq!(cb.chat_id, -100123);
            assert_eq!(cb.thread_id.as_deref(), Some("42"));
            assert_eq!(cb.message_id, 9001);
        }

        #[test]
        fn dismiss_callback_data_uses_underscore_for_dm_or_general() {
            let cb = parse_inbox_callback_data("inbox:dismiss:111:_:1").unwrap();
            assert_eq!(cb.action, InboxCallbackAction::Dismiss);
            assert_eq!(cb.chat_id, 111);
            assert!(cb.thread_id.is_none());
        }

        #[test]
        fn non_inbox_prefixed_data_is_not_parsed_as_inbox_callback() {
            assert!(parse_inbox_callback_data("abc123:choice1").is_none());
        }

        #[test]
        fn advice_keyboard_add_button_uses_advice_add_callback() {
            let rows = advice_keyboard(70, None, false);
            assert_eq!(rows.len(), 1);
            assert_eq!(rows[0].len(), 1);
            assert_eq!(rows[0][0].text, "加入待辦");
            assert_eq!(rows[0][0].callback_data, "advice:add:70");
        }

        #[test]
        fn advice_keyboard_status_button_formats_numeric_ref() {
            let rows = advice_keyboard(70, Some("42"), false);
            assert_eq!(rows[0][0].text, "已加入待辦 #42");
            assert_eq!(rows[0][0].callback_data, "advice:done:70");
        }

        #[test]
        fn advice_keyboard_clear_is_empty() {
            assert!(advice_keyboard(70, None, true).is_empty());
            assert!(advice_keyboard(70, Some("42"), true).is_empty());
        }

        #[test]
        fn advice_add_callback_routes_to_advice_handler() {
            match route_callback_data("advice:add:70") {
                CallbackRoute::Advice(cb) => {
                    assert_eq!(cb.action, AdviceCallbackAction::Add);
                    assert_eq!(cb.advice_id, 70);
                }
                other => panic!("advice:add:70 應該走 Advice，got {other:?}"),
            }
            match route_callback_data("advice:done:70") {
                CallbackRoute::Advice(cb) => {
                    assert_eq!(cb.action, AdviceCallbackAction::Done);
                    assert_eq!(cb.advice_id, 70);
                }
                other => panic!("advice:done:70 應該走 Advice，got {other:?}"),
            }
            match route_callback_data("inbox:add:111:_:1") {
                CallbackRoute::Inbox(_) => {}
                other => panic!("inbox: 不該被 advice 抢走，got {other:?}"),
            }
            match route_callback_data("a1b2c3d4e5f6:yes") {
                CallbackRoute::Ask { ask_id, choice_id } => {
                    assert_eq!(ask_id, "a1b2c3d4e5f6");
                    assert_eq!(choice_id, "yes");
                }
                other => panic!("ask 路由不該變，got {other:?}"),
            }
        }

        #[test]
        fn non_allowed_presser_is_rejected_for_advice_inbox_and_ask() {
            use std::collections::{HashMap, HashSet};
            let mut allowed = HashMap::new();
            allowed.insert(-100, HashSet::from([7]));
            for data in ["advice:add:63", "inbox:add:-100:_:1", "a1b2c3d4e5f6:yes"] {
                let err = admit_callback(&allowed, Some(-100), 99, data).unwrap_err();
                assert_eq!(err, "你沒有權限操作這個按鈕");
            }
        }

        #[test]
        fn unknown_chat_presser_is_rejected() {
            use std::collections::{HashMap, HashSet};
            let mut allowed = HashMap::new();
            allowed.insert(-100, HashSet::from([7]));
            assert_eq!(
                admit_callback(&allowed, Some(-999), 7, "advice:add:63").unwrap_err(),
                "你沒有權限操作這個按鈕"
            );
            assert_eq!(
                admit_callback(&allowed, None, 7, "inbox:dismiss:1:_:2").unwrap_err(),
                "你沒有權限操作這個按鈕"
            );
        }

        #[test]
        fn allowed_presser_keeps_existing_routes() {
            use std::collections::{HashMap, HashSet};
            let mut allowed = HashMap::new();
            allowed.insert(-100, HashSet::from([7]));
            assert!(matches!(
                admit_callback(&allowed, Some(-100), 7, "advice:add:63").unwrap(),
                CallbackRoute::Advice(_)
            ));
            assert!(matches!(
                admit_callback(&allowed, Some(-100), 7, "inbox:add:-100:_:1").unwrap(),
                CallbackRoute::Inbox(_)
            ));
            match admit_callback(&allowed, Some(-100), 7, "a1b2c3d4e5f6:yes").unwrap() {
                CallbackRoute::Ask { ask_id, choice_id } => {
                    assert_eq!(ask_id, "a1b2c3d4e5f6");
                    assert_eq!(choice_id, "yes");
                }
                other => panic!("允許的使用者仍走 ask，got {other:?}"),
            }
        }

        #[test]
        fn visible_callback_failure_hides_and_logs_reason() {
            let reason = "notion token secret-db-url";
            let buf = std::sync::Arc::new(std::sync::Mutex::new(Vec::<u8>::new()));
            let writer_buf = buf.clone();
            let subscriber = tracing_subscriber::fmt()
                .with_max_level(tracing::Level::ERROR)
                .with_ansi(false)
                .without_time()
                .with_writer(move || {
                    struct W(std::sync::Arc<std::sync::Mutex<Vec<u8>>>);
                    impl std::io::Write for W {
                        fn write(&mut self, data: &[u8]) -> std::io::Result<usize> {
                            self.0.lock().unwrap().extend_from_slice(data);
                            Ok(data.len())
                        }
                        fn flush(&mut self) -> std::io::Result<()> {
                            Ok(())
                        }
                    }
                    W(writer_buf.clone())
                })
                .finish();
            let text =
                tracing::subscriber::with_default(subscriber, || visible_callback_failure(reason));
            assert_eq!(text, "加入待辦失敗，請到控制台查看");
            assert!(!text.contains("secret-db-url"));
            let logged = String::from_utf8(buf.lock().unwrap().clone()).unwrap();
            assert!(logged.contains("secret-db-url"), "{logged}");
        }

        #[test]
        fn advice_callback_reply_maps_outcomes() {
            let added =
                advice_callback_reply(70, &AdviceAcceptOutcome::Added { r#ref: "42".into() });
            assert_eq!(added.text, "已加入待辦 #42");
            assert!(!added.show_alert);
            let rows = added.keyboard.clone().expect("status keyboard");
            assert_eq!(rows[0][0].text, "已加入待辦 #42");
            assert_eq!(rows[0][0].callback_data, "advice:done:70");

            let already = advice_callback_reply(
                70,
                &AdviceAcceptOutcome::AlreadyAdded { r#ref: "42".into() },
            );
            assert_eq!(already, added);

            let processing = advice_callback_reply(70, &AdviceAcceptOutcome::Processing);
            assert_eq!(processing.text, "正在加入，請稍候");
            assert!(processing.keyboard.is_none());

            let invalid = advice_callback_reply(70, &AdviceAcceptOutcome::InvalidState);
            assert_eq!(invalid.text, "狀態不符");
            assert_eq!(invalid.keyboard.as_deref(), Some(&[][..]));

            let missing = advice_callback_reply(70, &AdviceAcceptOutcome::NoSource);
            assert_eq!(missing.text, "沒有可加入的來源訊息");
            assert_eq!(missing.keyboard.as_deref(), Some(&[][..]));

            let unknown = advice_callback_reply(70, &AdviceAcceptOutcome::NotFound);
            assert_eq!(unknown.text, "找不到建議");
            assert_eq!(unknown.keyboard.as_deref(), Some(&[][..]));

            let reason = "n".repeat(300);
            let failed = advice_callback_reply(
                70,
                &AdviceAcceptOutcome::Failed {
                    reason: reason.clone(),
                },
            );
            assert!(failed.text.starts_with("加入失敗："));
            assert!(failed.text.chars().count() <= 200);
            assert!(failed.text.ends_with('…'));
            assert!(failed.keyboard.is_none());

            let done = advice_done_reply(
                70,
                &AdvicePressState::Added {
                    todo_ref: "42".into(),
                },
            );
            assert_eq!(done.text, "已加入待辦 #42");
            assert_eq!(
                done.keyboard.as_ref().unwrap()[0][0].callback_data,
                "advice:done:70"
            );
        }

        #[test]
        fn ask_and_inbox_callbacks_do_not_cross_consume() {
            // `ask()` 產生的 callback_data 是 `{ask_id}:{choice_id}`；ask_id 是 12 hex
            // 字元，不可能撞上固定字面值 "inbox"，但這裡直接驗證路由分流，證明兩者
            // 走不同分支、互不干擾。
            match route_callback_data("inbox:add:111:_:1") {
                CallbackRoute::Inbox(_) => {}
                _ => panic!("inbox: 前綴應該走 Inbox 分支，不是 Ask"),
            }
            match route_callback_data("a1b2c3d4e5f6:yes") {
                CallbackRoute::Ask { ask_id, choice_id } => {
                    assert_eq!(ask_id, "a1b2c3d4e5f6");
                    assert_eq!(choice_id, "yes");
                }
                _ => panic!("非 inbox: 前綴應該走 Ask 分支"),
            }
        }

        #[tokio::test]
        async fn add_callback_writes_mytodo_without_touching_ask_session() {
            use crate::inbox::sink::TodoSink;
            use async_trait::async_trait;
            use std::sync::atomic::{AtomicUsize, Ordering};

            let dir = std::env::temp_dir()
                .join(format!("tb-telegram-inbox-add-{}", uuid::Uuid::new_v4()));
            let rec = crate::inbox::InboxRecord {
                message_id: 91_001
                    + (std::time::SystemTime::now()
                        .duration_since(std::time::UNIX_EPOCH)
                        .unwrap()
                        .subsec_nanos() as i64
                        % 1_000_000),
                chat_id: -100123,
                thread_id: Some("42".into()),
                direction: crate::inbox::Direction::In,
                from: Some("小美".into()),
                date: "2026-09-05T12:00:00+08:00".into(),
                chat_title: Some("客戶群".into()),
                thread_title: Some("權限".into()),
                text: Some("請改權限".into()),
                media: None,
                reply_to: None,
                status: None,
            };
            let inbox_root = dir.clone();
            crate::inbox::store::append_record(&inbox_root, &rec).unwrap();

            let cb = parse_inbox_callback_data(&format!("inbox:add:-100123:42:{}", rec.message_id))
                .unwrap();
            assert_eq!(cb.action, InboxCallbackAction::Add);

            struct CountingSink {
                calls: AtomicUsize,
            }
            #[async_trait]
            impl TodoSink for CountingSink {
                async fn add(
                    &self,
                    _rec: &crate::inbox::InboxRecord,
                    _content: &str,
                ) -> Result<String, String> {
                    self.calls.fetch_add(1, Ordering::SeqCst);
                    Ok("12".into())
                }
            }
            let sink = CountingSink {
                calls: AtomicUsize::new(0),
            };
            let (outcome, todo_ref) =
                crate::inbox::confirm::confirm_add(&inbox_root, &rec, "客戶群", "權限", &sink)
                    .await
                    .unwrap();
            assert_eq!(outcome, crate::inbox::confirm::MarkOutcome::Updated);
            assert_eq!(todo_ref.as_deref(), Some("12"));
            assert_eq!(
                sink.calls.load(Ordering::SeqCst),
                1,
                "add callback 應該寫一次本地 mytodo"
            );
            // Ask 的 pending map 完全沒被牽扯進來：這條路徑從頭到尾沒有 ask_id／oneshot。
        }

        #[test]
        fn dismiss_callback_marks_dismissed_without_creating_todo() {
            let dir = std::env::temp_dir().join(format!(
                "tb-telegram-inbox-dismiss-{}",
                uuid::Uuid::new_v4()
            ));
            let rec = crate::inbox::InboxRecord {
                message_id: 9002,
                chat_id: 111,
                thread_id: None,
                direction: crate::inbox::Direction::In,
                from: Some("小美".into()),
                date: "2026-09-05T12:00:00+08:00".into(),
                chat_title: Some("客戶群".into()),
                thread_title: None,
                text: Some("哈哈".into()),
                media: None,
                reply_to: None,
                status: None,
            };
            crate::inbox::store::append_record(&dir, &rec).unwrap();

            let cb = parse_inbox_callback_data("inbox:dismiss:111:_:9002").unwrap();
            assert_eq!(cb.action, InboxCallbackAction::Dismiss);

            let outcome = crate::inbox::confirm::confirm_dismiss(&dir, 111, None, 9002).unwrap();
            assert_eq!(outcome, crate::inbox::confirm::MarkOutcome::Updated);
        }
    }

    mod is_mentioned_tests {
        use super::*;

        #[test]
        fn 有提及機器人自己() {
            assert!(is_mentioned(&["@mybot".to_string()], Some("mybot")));
        }

        #[test]
        fn 大小寫不敏感() {
            assert!(is_mentioned(&["@MyBot".to_string()], Some("mybot")));
        }

        #[test]
        fn 沒有任何提及() {
            assert!(!is_mentioned(&[], Some("mybot")));
        }

        #[test]
        fn 提及別人不算() {
            assert!(!is_mentioned(&["@someoneelse".to_string()], Some("mybot")));
        }

        #[test]
        fn bot_username_未知時一律不算() {
            assert!(!is_mentioned(&["@mybot".to_string()], None));
        }
    }

    mod strip_leading_mention_tests {
        use super::*;

        #[test]
        fn 剝除開頭的_mention() {
            assert_eq!(
                strip_leading_mention("@mybot /task foo", Some("mybot")),
                "/task foo"
            );
        }

        #[test]
        fn 大小寫不敏感() {
            assert_eq!(
                strip_leading_mention("@MyBot /task foo", Some("mybot")),
                "/task foo"
            );
        }

        #[test]
        fn mention_前有多餘空白() {
            assert_eq!(
                strip_leading_mention("  @mybot /task foo", Some("mybot")),
                "/task foo"
            );
        }

        #[test]
        fn 沒有_mention_原樣回傳() {
            assert_eq!(
                strip_leading_mention("/task foo", Some("mybot")),
                "/task foo"
            );
        }

        #[test]
        fn 非_ascii_文字長度等於前綴時不_panic() {
            assert_eq!(
                strip_leading_mention("在10月8號早上9點提醒我", Some("power_brainx_bot")),
                "在10月8號早上9點提醒我"
            );
        }

        #[test]
        fn mention_別人不剝除() {
            assert_eq!(
                strip_leading_mention("@someoneelse /task foo", Some("mybot")),
                "@someoneelse /task foo"
            );
        }

        #[test]
        fn mention_出現在中間不剝除() {
            assert_eq!(
                strip_leading_mention("/task foo @mybot", Some("mybot")),
                "/task foo @mybot"
            );
        }

        #[test]
        fn bot_username_未知時原樣回傳() {
            assert_eq!(
                strip_leading_mention("@mybot /task foo", None),
                "@mybot /task foo"
            );
        }

        #[test]
        fn 只有_mention_沒有其他文字() {
            assert_eq!(strip_leading_mention("@mybot", Some("mybot")), "");
        }
    }

    mod fyr_prefix_tests {
        use super::*;
        use serde_json::json;

        fn origin_user(
            first_name: &str,
            last_name: Option<&str>,
            username: Option<&str>,
        ) -> MessageOrigin {
            serde_json::from_value(json!({
                "type": "user",
                "date": 1_700_000_000,
                "sender_user": {
                    "id": 1,
                    "is_bot": false,
                    "first_name": first_name,
                    "last_name": last_name,
                    "username": username,
                }
            }))
            .unwrap()
        }

        fn origin_hidden(name: &str) -> MessageOrigin {
            serde_json::from_value(json!({
                "type": "hidden_user",
                "date": 1_700_000_000,
                "sender_user_name": name,
            }))
            .unwrap()
        }

        fn origin_chat(title: Option<&str>) -> MessageOrigin {
            let mut chat = json!({"id": -1001, "type": "supergroup"});
            if let Some(title) = title {
                chat["title"] = json!(title);
            }
            serde_json::from_value(json!({
                "type": "chat",
                "date": 1_700_000_000,
                "sender_chat": chat,
            }))
            .unwrap()
        }

        fn origin_channel(title: Option<&str>) -> MessageOrigin {
            let mut chat = json!({"id": -1002, "type": "channel"});
            if let Some(title) = title {
                chat["title"] = json!(title);
            }
            serde_json::from_value(json!({
                "type": "channel",
                "date": 1_700_000_000,
                "chat": chat,
                "message_id": 1,
            }))
            .unwrap()
        }

        #[test]
        fn 來源_user_顯示名稱() {
            assert_eq!(fyr_source(&origin_user("小美", None, None)), "小美");
        }

        #[test]
        fn 來源_user_無顯示名稱時用_username() {
            assert_eq!(fyr_source(&origin_user("", None, Some("alice"))), "@alice");
        }

        #[test]
        fn 來源_hidden_user() {
            assert_eq!(fyr_source(&origin_hidden("匿名同事")), "匿名同事");
        }

        #[test]
        fn 來源_chat_title() {
            assert_eq!(fyr_source(&origin_chat(Some("工作群"))), "工作群");
        }

        #[test]
        fn 來源_channel_title() {
            assert_eq!(fyr_source(&origin_channel(Some("新聞頻道"))), "新聞頻道");
        }

        #[test]
        fn 來源缺損時為未知來源() {
            assert_eq!(fyr_source(&origin_user("", None, None)), "未知來源");
            assert_eq!(fyr_source(&origin_hidden("")), "未知來源");
            assert_eq!(fyr_source(&origin_hidden("   ")), "未知來源");
            assert_eq!(fyr_source(&origin_chat(None)), "未知來源");
            assert_eq!(fyr_source(&origin_channel(None)), "未知來源");
        }

        #[test]
        fn 有_origin_時加上_fyr_前綴() {
            let origin = origin_user("小美", None, None);
            assert_eq!(
                apply_fyr_prefix("請幫我改設定", Some(&origin)),
                "[FYR | 來自 小美]\n請幫我改設定"
            );
        }

        #[test]
        fn 無_origin_時原文不變() {
            assert_eq!(apply_fyr_prefix("普通訊息", None), "普通訊息");
        }

        #[test]
        fn 缺來源時前綴用未知來源() {
            let origin = origin_channel(None);
            assert_eq!(
                apply_fyr_prefix("內容", Some(&origin)),
                "[FYR | 來自 未知來源]\n內容"
            );
        }
    }

    mod thread_id_tests {
        use super::*;

        #[test]
        fn incoming_thread_id_none_對應_none() {
            assert_eq!(incoming_thread_id(None), None);
        }

        #[test]
        fn incoming_thread_id_1_對應_none() {
            assert_eq!(incoming_thread_id(Some(1)), None);
        }

        #[test]
        fn incoming_thread_id_其他值原樣轉字串() {
            assert_eq!(incoming_thread_id(Some(42)), Some("42".to_string()));
        }

        #[test]
        fn api_message_thread_id_none_省略() {
            assert_eq!(api_message_thread_id(None), None);
        }

        #[test]
        fn api_message_thread_id_字面_1_省略() {
            assert_eq!(api_message_thread_id(Some("1")), None);
        }

        #[test]
        fn api_message_thread_id_其他值轉整數() {
            assert_eq!(api_message_thread_id(Some("42")), Some(42));
        }
    }

    mod is_thread_allowed_tests {
        use super::*;

        #[test]
        fn 未設限時一律允許() {
            assert!(is_thread_allowed(Some("42"), None));
            assert!(is_thread_allowed(None, None));
        }

        #[test]
        fn general_在允許清單內含_none() {
            let allowed: HashSet<Option<i32>> = [None, Some(42)].into_iter().collect();
            assert!(is_thread_allowed(None, Some(&allowed)));
        }

        #[test]
        fn general_不在允許清單內時被拒() {
            let allowed: HashSet<Option<i32>> = [Some(42)].into_iter().collect();
            assert!(!is_thread_allowed(None, Some(&allowed)));
        }

        #[test]
        fn 指定_topic_在清單內() {
            let allowed: HashSet<Option<i32>> = [Some(42)].into_iter().collect();
            assert!(is_thread_allowed(Some("42"), Some(&allowed)));
        }

        #[test]
        fn 指定_topic_不在清單內() {
            let allowed: HashSet<Option<i32>> = [Some(42)].into_iter().collect();
            assert!(!is_thread_allowed(Some("99"), Some(&allowed)));
        }
    }

    mod check_forum_rights_tests {
        use super::*;

        #[test]
        fn 全部條件滿足時通過() {
            assert_eq!(
                check_forum_rights("-100", true, true, true).unwrap(),
                ForumCheck::TopicsReady
            );
        }

        #[test]
        fn forum_未開_topics_時失敗() {
            let err = check_forum_rights("-100", false, true, true).unwrap_err();
            assert!(err.to_string().contains("Topics"));
        }

        #[test]
        fn 不是管理員時失敗() {
            let err = check_forum_rights("-100", true, false, true).unwrap_err();
            assert!(err.to_string().contains("管理員"));
        }

        #[test]
        fn 沒有管理話題權限時失敗() {
            let err = check_forum_rights("-100", true, true, false).unwrap_err();
            assert!(err.to_string().contains("管理話題"));
        }
    }

    #[test]
    fn private_chat_ends_topic_by_delete_依_chat_id_正負() {
        assert!(private_chat_ends_topic_by_delete(975702961));
        assert!(!private_chat_ends_topic_by_delete(-1002346896729));
        assert!(!private_chat_ends_topic_by_delete(0));
    }

    mod classify_group_preflight_tests {
        use super::*;

        #[test]
        fn 私聊且_topics_啟用時為_private_topics_ready() {
            assert_eq!(
                classify_group_preflight("975702961", false, true, true, false, false).unwrap(),
                ForumCheck::PrivateTopicsReady
            );
        }

        #[test]
        fn 私聊未開_topics_時為_unavailable() {
            assert_eq!(
                classify_group_preflight("975702961", false, true, false, false, false).unwrap(),
                ForumCheck::TopicsUnavailable
            );
        }

        #[test]
        fn 非_forum_群為_unavailable() {
            assert_eq!(
                classify_group_preflight("-100", false, false, true, true, true).unwrap(),
                ForumCheck::TopicsUnavailable
            );
        }

        #[test]
        fn forum_權限齊全為_topics_ready() {
            assert_eq!(
                classify_group_preflight("-100", true, false, false, true, true).unwrap(),
                ForumCheck::TopicsReady
            );
        }
    }

    #[test]
    fn telegram_method_url_keeps_token_colon_in_path() {
        let url = telegram_method_url(
            reqwest::Url::parse("https://api.telegram.org").unwrap(),
            "535362388:AAF7-g0gYncWnm5IyfZlpPRqRRv6kNAGlao",
            "getMe",
        );
        assert_eq!(
            url.as_str(),
            "https://api.telegram.org/bot535362388:AAF7-g0gYncWnm5IyfZlpPRqRRv6kNAGlao/getMe"
        );
        assert_eq!(url.scheme(), "https");
    }

    mod api_url_override_tests {
        use super::*;
        use axum::{Router, body::Body, extract::Request, response::Response, routing::any};
        use std::sync::Mutex as StdMutex;
        use tokio::sync::oneshot;

        #[test]
        fn invalid_override_names_env_var() {
            let err = parse_telegram_api_url_override("ftp://example").unwrap_err();
            assert!(
                err.to_string().contains(TELEBRAIN_TELEGRAM_API_URL_ENV),
                "error must name {TELEBRAIN_TELEGRAM_API_URL_ENV}: {err}"
            );
        }

        #[test]
        fn unset_keeps_official_api_base() {
            let adapter = TelegramAdapter::with_api_url_override(
                "1:token",
                HashMap::new(),
                HashMap::new(),
                None,
            );
            assert_eq!(adapter.bot.api_url().as_str(), "https://api.telegram.org/");
        }

        #[tokio::test]
        async fn get_me_uses_override_base_url() {
            let hits: Arc<StdMutex<Vec<String>>> = Arc::new(StdMutex::new(Vec::new()));
            let hits_handler = hits.clone();
            let app = Router::new().fallback(any(move |req: Request| {
                let hits = hits_handler.clone();
                async move {
                    hits.lock().unwrap().push(req.uri().path().to_string());
                    Response::builder()
                        .header("content-type", "application/json")
                        .body(Body::from(
                            r#"{"ok":true,"result":{"id":1,"is_bot":true,"first_name":"t","username":"t_bot","can_join_groups":true,"can_read_all_group_messages":false,"supports_inline_queries":false,"has_main_web_app":false}}"#,
                        ))
                        .unwrap()
                }
            }));
            let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0))
                .await
                .unwrap();
            let addr = listener.local_addr().unwrap();
            let (shutdown_tx, shutdown_rx) = oneshot::channel::<()>();
            tokio::spawn(async move {
                axum::serve(listener, app)
                    .with_graceful_shutdown(async {
                        let _ = shutdown_rx.await;
                    })
                    .await
                    .unwrap();
            });
            let base = reqwest::Url::parse(&format!("http://{addr}")).unwrap();
            let token = "535362388:AAF7-test-token";
            let adapter = TelegramAdapter::with_api_url_override(
                token,
                HashMap::new(),
                HashMap::new(),
                Some(base.clone()),
            );
            ChatAdapter::start(adapter.as_ref()).await.unwrap();
            let _ = shutdown_tx.send(());
            let recorded = hits.lock().unwrap().clone();
            assert!(
                recorded.iter().any(|p| {
                    p.contains(&format!("bot{token}")) && p.to_ascii_lowercase().ends_with("/getme")
                }),
                "fake Bot API must receive getMe; got {recorded:?}"
            );
            assert_eq!(
                adapter.bot.api_url().origin().ascii_serialization(),
                base.origin().ascii_serialization()
            );
        }
    }

    mod handle_message_tests {
        use super::*;
        use serde_json::json;

        fn service_message(chat_id: i64) -> Message {
            serde_json::from_value(json!({
                "message_id": 2,
                "date": 1_700_000_000,
                "chat": {"id": chat_id, "type": "private"},
                "forum_topic_edited": {}
            }))
            .unwrap()
        }

        fn text_message(chat_id: i64, user_id: i64, text: &str) -> Message {
            serde_json::from_value(json!({
                "message_id": 1,
                "date": 1_700_000_000,
                "chat": {"id": chat_id, "type": "private"},
                "from": {"id": user_id, "is_bot": false, "first_name": "Test"},
                "text": text
            }))
            .unwrap()
        }

        fn forwarded_text_message(
            chat_id: i64,
            user_id: i64,
            text: &str,
            origin_first_name: &str,
        ) -> Message {
            serde_json::from_value(json!({
                "message_id": 1,
                "date": 1_700_000_000,
                "chat": {"id": chat_id, "type": "private"},
                "from": {"id": user_id, "is_bot": false, "first_name": "Test"},
                "text": text,
                "forward_origin": {
                    "type": "user",
                    "date": 1_700_000_000,
                    "sender_user": {
                        "id": 99,
                        "is_bot": false,
                        "first_name": origin_first_name,
                    }
                }
            }))
            .unwrap()
        }

        fn document_message(
            chat_id: i64,
            user_id: i64,
            file_name: Option<&str>,
            caption: Option<&str>,
            message_thread_id: Option<i32>,
        ) -> Message {
            let mut msg = json!({
                "message_id": 12345,
                "date": 1_700_000_000,
                "chat": {"id": chat_id, "type": "private"},
                "from": {"id": user_id, "is_bot": false, "first_name": "Test"},
                "document": {
                    "file_id": "BQACAgQAAxkBAAI",
                    "file_unique_id": "AgADunique123",
                    "file_name": file_name,
                    "mime_type": "application/pdf",
                    "file_size": 1024
                }
            });
            if let Some(caption) = caption {
                msg["caption"] = json!(caption);
            }
            if let Some(tid) = message_thread_id {
                msg["message_thread_id"] = json!(tid);
            }
            if file_name.is_none() {
                msg["document"].as_object_mut().unwrap().remove("file_name");
            }
            serde_json::from_value(msg).unwrap()
        }

        fn photo_message(chat_id: i64, user_id: i64) -> Message {
            serde_json::from_value(json!({
                "message_id": 9,
                "date": 1_700_000_000,
                "chat": {"id": chat_id, "type": "private"},
                "from": {"id": user_id, "is_bot": false, "first_name": "Test"},
                "photo": [{
                    "file_id": "AgACAgQAAxkBAAI",
                    "file_unique_id": "AQADphoto",
                    "width": 100,
                    "height": 100,
                    "file_size": 50
                }]
            }))
            .unwrap()
        }

        #[tokio::test]
        async fn 非文字的_service_message_不進_inbox() {
            let adapter = TelegramAdapter::new("dummy:token", HashMap::new(), HashMap::new());
            adapter.handle_message(service_message(111)).await;
            let mut guard = adapter.inbox_rx.lock().await;
            assert!(guard.as_mut().unwrap().try_recv().is_err());
        }

        #[tokio::test]
        async fn 一般文字訊息仍會進_inbox() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter.handle_message(text_message(111, 42, "hi")).await;
            let mut guard = adapter.inbox_rx.lock().await;
            let incoming = guard
                .as_mut()
                .unwrap()
                .try_recv()
                .expect("應該收到一則訊息");
            assert_eq!(incoming.text, "hi");
            assert!(incoming.attachment.is_none());
        }

        #[tokio::test]
        async fn 轉發文字訊息帶_fyr_前綴() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter
                .handle_message(forwarded_text_message(111, 42, "請幫我改設定", "小美"))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            let incoming = guard
                .as_mut()
                .unwrap()
                .try_recv()
                .expect("應該收到一則訊息");
            assert_eq!(incoming.text, "[FYR | 來自 小美]\n請幫我改設定");
        }

        #[tokio::test]
        async fn 帶_document_無_text_的訊息會進_inbox() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter
                .handle_message(document_message(111, 42, Some("report.pdf"), None, None))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            let incoming = guard
                .as_mut()
                .unwrap()
                .try_recv()
                .expect("document 訊息不應被早期丟棄");
            assert_eq!(incoming.text, "");
            let attachment = incoming.attachment.expect("應帶 PendingAttachment");
            assert_eq!(attachment.file_name, "report.pdf");
            assert_eq!(attachment.source_id, "BQACAgQAAxkBAAI");
        }

        #[tokio::test]
        async fn document_無檔名時用_file_unique_id() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter
                .handle_message(document_message(111, 42, None, Some("說明"), None))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            let incoming = guard.as_mut().unwrap().try_recv().unwrap();
            assert_eq!(incoming.text, "說明");
            assert_eq!(incoming.attachment.unwrap().file_name, "AgADunique123");
        }

        #[tokio::test]
        async fn photo_訊息仍被丟棄() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter.handle_message(photo_message(111, 42)).await;
            let mut guard = adapter.inbox_rx.lock().await;
            assert!(guard.as_mut().unwrap().try_recv().is_err());
        }

        #[tokio::test]
        async fn chat_不在白名單時_document_不進_inbox() {
            let adapter = TelegramAdapter::new("dummy:token", HashMap::new(), HashMap::new());
            adapter
                .handle_message(document_message(111, 42, Some("a.pdf"), None, None))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            assert!(
                guard.as_mut().unwrap().try_recv().is_err(),
                "白名單外不得建構 IncomingMessage／PendingAttachment"
            );
        }

        #[tokio::test]
        async fn sender_不在白名單時_document_不進_inbox() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, HashMap::new());
            adapter
                .handle_message(document_message(111, 99, Some("a.pdf"), None, None))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            assert!(guard.as_mut().unwrap().try_recv().is_err());
        }

        #[tokio::test]
        async fn thread_不在允許清單時_document_不進_inbox() {
            let allowed_users = HashMap::from([(111i64, vec![42i64])]);
            let allowed_threads = HashMap::from([(111i64, vec![Some(7i32)])]);
            let adapter = TelegramAdapter::new("dummy:token", allowed_users, allowed_threads);
            adapter
                .handle_message(document_message(111, 42, Some("a.pdf"), None, Some(99)))
                .await;
            let mut guard = adapter.inbox_rx.lock().await;
            assert!(guard.as_mut().unwrap().try_recv().is_err());
        }
    }
}
