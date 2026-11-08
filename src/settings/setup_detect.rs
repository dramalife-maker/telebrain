//! 首次設定的對話偵測：以使用者貼上的 Bot token 呼叫 Telegram `getMe` 與 `getUpdates`。
//!
//! `getUpdates` 不帶 `offset`，Telegram 不會把這些更新標為已確認，bot 啟動後仍收得到。
//! token 只出現在對 Telegram 的請求網址；錯誤、回應與 log 一律不含 token 或 reqwest 的錯誤內容
//! （其訊息帶完整請求網址）。

use std::collections::HashMap;
use std::sync::LazyLock;

use axum::http::StatusCode;
use regex::Regex;
use serde_json::{Value, json};

use crate::chat::telegram::telegram_method_url;

pub(crate) const TELEGRAM_API_URL: &str = "https://api.telegram.org";

static TOKEN_FORMAT: LazyLock<Regex> =
    LazyLock::new(|| Regex::new(r"^\d{6,}:[A-Za-z0-9_-]{20,}$").expect("token 格式規則"));

#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize)]
pub(crate) struct DetectedChat {
    pub chat_id: i64,
    /// `private`、`group` 或 `supergroup`。
    pub kind: String,
    pub title: String,
    pub from_id: Option<i64>,
    pub from_name: String,
    /// ISO 8601（UTC）。
    pub last_at: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub(crate) struct DetectResult {
    pub bot_username: String,
    pub chats: Vec<DetectedChat>,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) enum DetectError {
    InvalidFormat,
    InvalidToken,
    Webhook,
    Unreachable,
}

impl DetectError {
    pub(crate) fn status(self) -> StatusCode {
        match self {
            Self::InvalidFormat | Self::InvalidToken | Self::Webhook => StatusCode::BAD_REQUEST,
            Self::Unreachable => StatusCode::BAD_GATEWAY,
        }
    }

    pub(crate) fn message(self) -> &'static str {
        match self {
            Self::InvalidFormat => "Bot token 格式不正確",
            Self::InvalidToken => "Bot token 無效，請到 @BotFather 確認",
            Self::Webhook => "這個 bot 設定了 webhook，請先移除 webhook 再偵測",
            Self::Unreachable => "連不到 Telegram，請檢查網路後再試",
        }
    }
}

pub(crate) fn token_format_ok(token: &str) -> bool {
    TOKEN_FORMAT.is_match(token)
}

/// 回傳 HTTP 狀態與 JSON 本文（無法解析時為 `Null`）；連線或逾時錯誤一律視為 `Unreachable`。
async fn send(request: reqwest::RequestBuilder) -> Result<(u16, Value), DetectError> {
    let response = request.send().await.map_err(|_| DetectError::Unreachable)?;
    let status = response.status().as_u16();
    let body = response.json::<Value>().await.unwrap_or(Value::Null);
    Ok((status, body))
}

fn person_name(person: &Value) -> String {
    let part = |key: &str| person.get(key).and_then(Value::as_str).unwrap_or("").trim();
    let full = format!("{} {}", part("first_name"), part("last_name"));
    let full = full.trim();
    if !full.is_empty() {
        return full.to_string();
    }
    part("username").to_string()
}

fn format_time(unix: i64) -> String {
    chrono::DateTime::from_timestamp(unix, 0)
        .unwrap_or_default()
        .format("%Y-%m-%dT%H:%M:%SZ")
        .to_string()
}

/// 真人傳送者；`is_bot` 為 true（含匿名管理員的 `GroupAnonymousBot`）或訊息帶 `sender_chat`
/// （匿名管理員、頻道轉貼的 777000）時 `from` 是系統帳號，不是管理員。
fn human_sender(message: &Value) -> Option<(i64, String)> {
    let from = message.get("from")?;
    if message.get("sender_chat").is_some()
        || from.get("is_bot").and_then(Value::as_bool) == Some(true)
    {
        return None;
    }
    Some((from.get("id")?.as_i64()?, person_name(from)))
}

/// `from_id`／`from_name` 留空，由 `human_sender` 另行填入。
fn chat_from_message(message: &Value) -> Option<(i64, DetectedChat)> {
    let chat = message.get("chat")?;
    let chat_id = chat.get("id")?.as_i64()?;
    let kind = chat.get("type")?.as_str()?;
    if !matches!(kind, "private" | "group" | "supergroup") {
        return None;
    }
    let title = if kind == "private" {
        person_name(chat)
    } else {
        chat.get("title")
            .and_then(Value::as_str)
            .unwrap_or("")
            .trim()
            .to_string()
    };
    let title = if title.is_empty() {
        chat_id.to_string()
    } else {
        title
    };
    let date = message.get("date").and_then(Value::as_i64).unwrap_or(0);
    Some((
        date,
        DetectedChat {
            chat_id,
            kind: kind.to_string(),
            title,
            from_id: None,
            from_name: String::new(),
            last_at: format_time(date),
        },
    ))
}

pub(crate) async fn detect_chats(
    client: &reqwest::Client,
    api_url: reqwest::Url,
    token: &str,
) -> Result<DetectResult, DetectError> {
    let (status, body) =
        send(client.get(telegram_method_url(api_url.clone(), token, "getMe"))).await?;
    match status {
        200 => {}
        401 | 404 => return Err(DetectError::InvalidToken),
        _ => return Err(DetectError::Unreachable),
    }
    let bot_username = body
        .pointer("/result/username")
        .and_then(Value::as_str)
        .ok_or(DetectError::Unreachable)?
        .to_string();

    let updates_request = client
        .post(telegram_method_url(api_url, token, "getUpdates"))
        .json(&json!({ "limit": 100, "timeout": 0, "allowed_updates": ["message"] }));
    let (status, body) = send(updates_request).await?;
    match status {
        200 => {}
        401 | 404 => return Err(DetectError::InvalidToken),
        409 => return Err(DetectError::Webhook),
        _ => return Err(DetectError::Unreachable),
    }
    let updates = body
        .get("result")
        .and_then(Value::as_array)
        .ok_or(DetectError::Unreachable)?;

    // 每個 chat 保留最新一則訊息的對話資料，與最新一則真人訊息的傳送者。
    type Sender = ((i64, usize), i64, String);
    let mut latest: HashMap<i64, ((i64, usize), DetectedChat)> = HashMap::new();
    let mut humans: HashMap<i64, Sender> = HashMap::new();
    for (index, update) in updates.iter().enumerate() {
        let Some(message) = update.get("message") else {
            continue;
        };
        let Some((date, chat)) = chat_from_message(message) else {
            continue;
        };
        let key = (date, index);
        if let Some((id, name)) = human_sender(message) {
            let newer = humans
                .get(&chat.chat_id)
                .is_none_or(|(old, _, _)| key > *old);
            if newer {
                humans.insert(chat.chat_id, (key, id, name));
            }
        }
        let newer = latest.get(&chat.chat_id).is_none_or(|(old, _)| key > *old);
        if newer {
            latest.insert(chat.chat_id, (key, chat));
        }
    }
    let mut ordered: Vec<((i64, usize), DetectedChat)> = latest.into_values().collect();
    ordered.sort_by_key(|entry| std::cmp::Reverse(entry.0));
    let chats = ordered
        .into_iter()
        .map(|(_, mut chat)| {
            if let Some((_, id, name)) = humans.remove(&chat.chat_id) {
                chat.from_id = Some(id);
                chat.from_name = name;
            }
            chat
        })
        .collect();
    Ok(DetectResult {
        bot_username,
        chats,
    })
}
