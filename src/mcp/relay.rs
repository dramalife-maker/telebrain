//! `send_message` 用的 memory relay：process 內、不落 DB。
//!
//! 對應 Python 版 `mcp/relay.py`。HTTP 路由掛在 `mcp/server.rs`；這裡只放
//! 資料結構跟純邏輯，方便不起 HTTP server 也能測。

use std::collections::VecDeque;
use std::sync::Mutex;

pub const ALLOWED_FORMATS: [&str; 3] = ["plain", "html", "richMessage"];

/// 正規化 `send_message` format；`"markdown"` 別名存成 `"richMessage"`。
pub fn normalize_send_format(format: &str) -> Option<&'static str> {
    match format {
        "plain" => Some("plain"),
        "html" => Some("html"),
        "richMessage" | "markdown" => Some("richMessage"),
        _ => None,
    }
}
pub const MAX_RELAY_ENTRIES: usize = 256;
pub const RELAY_PATH: &str = "/internal/reply-relay";
pub const FILES_ONLY_REPLY: &str = "已傳送檔案";
pub const MAX_SEND_FILE_BYTES: u64 = 50 * 1024 * 1024;
pub const MAX_SEND_FILE_CAPTION_CHARS: usize = 1024;

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RelayedFile {
    pub path: String,
    pub caption: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RelayedReply {
    pub text: String,
    pub format: String,
    pub files: Vec<RelayedFile>,
}

/// 正規化 send_message / relay 用的 thread_id。
///
/// 空字串、字面 'None'/'null'、Forum General 的 '1' 皆視為一般對話（`None`）。
pub fn normalize_thread_id(thread_id: Option<&str>) -> Option<String> {
    let text = thread_id?.trim();
    if text.is_empty()
        || text.eq_ignore_ascii_case("none")
        || text.eq_ignore_ascii_case("null")
        || text == "1"
    {
        None
    } else {
        Some(text.to_string())
    }
}

type RelayKey = (String, Option<String>);

/// 以 (chat_id, thread_id) 為 key 的待送回覆佇列；超過上限淘汰最舊未取值項目。
pub struct ReplyRelay {
    max: usize,
    entries: Mutex<VecDeque<(RelayKey, RelayedReply)>>,
}

impl ReplyRelay {
    pub fn new() -> Self {
        Self::with_capacity(MAX_RELAY_ENTRIES)
    }

    pub fn with_capacity(max: usize) -> Self {
        Self {
            max,
            entries: Mutex::new(VecDeque::new()),
        }
    }

    pub fn put(&self, chat_id: &str, thread_id: Option<&str>, text: &str, format: &str) {
        let key: RelayKey = (chat_id.to_string(), normalize_thread_id(thread_id));
        let mut entries = self.entries.lock().unwrap();
        let files = entries
            .iter()
            .find(|(k, _)| k == &key)
            .map(|(_, v)| v.files.clone())
            .unwrap_or_default();
        entries.retain(|(k, _)| k != &key);
        if entries.len() >= self.max {
            entries.pop_front();
        }
        entries.push_back((
            key,
            RelayedReply {
                text: text.to_string(),
                format: format.to_string(),
                files,
            },
        ));
    }

    /// 該 key 尚無 entry 時才寫入；已有則不動。回傳是否寫入。
    pub fn put_if_absent(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        text: &str,
        format: &str,
    ) -> bool {
        let key: RelayKey = (chat_id.to_string(), normalize_thread_id(thread_id));
        let mut entries = self.entries.lock().unwrap();
        if entries.iter().any(|(k, _)| k == &key) {
            return false;
        }
        if entries.len() >= self.max {
            entries.pop_front();
        }
        entries.push_back((
            key,
            RelayedReply {
                text: text.to_string(),
                format: format.to_string(),
                files: Vec::new(),
            },
        ));
        true
    }

    /// 在既有 entry 上 append 一個檔；尚無 entry 時建立空 text。
    pub fn append_file(&self, chat_id: &str, thread_id: Option<&str>, path: &str, caption: &str) {
        let key: RelayKey = (chat_id.to_string(), normalize_thread_id(thread_id));
        let file = RelayedFile {
            path: path.to_string(),
            caption: caption.to_string(),
        };
        let mut entries = self.entries.lock().unwrap();
        if let Some(pos) = entries.iter().position(|(k, _)| k == &key) {
            entries[pos].1.files.push(file);
            return;
        }
        if entries.len() >= self.max {
            entries.pop_front();
        }
        entries.push_back((
            key,
            RelayedReply {
                text: String::new(),
                format: "plain".to_string(),
                files: vec![file],
            },
        ));
    }

    /// 先對精確 (chat_id, thread_id)；沒命中則取同 chat 最新一筆。
    ///
    /// Agent 常把錯誤 thread_id（例如舊 topic）寫進 send_message，而使用者
    /// 其實在一般對話；嚴格精確匹配會整輪落到「沒有回應」。
    pub fn pop(&self, chat_id: &str, thread_id: Option<&str>) -> Option<RelayedReply> {
        let key: RelayKey = (chat_id.to_string(), normalize_thread_id(thread_id));
        let mut entries = self.entries.lock().unwrap();
        if let Some(pos) = entries.iter().position(|(k, _)| k == &key) {
            return entries.remove(pos).map(|(_, v)| v);
        }
        if let Some(pos) = entries.iter().rposition(|(k, _)| k.0 == chat_id) {
            return entries.remove(pos).map(|(_, v)| v);
        }
        None
    }

    pub fn len(&self) -> usize {
        self.entries.lock().unwrap().len()
    }

    pub fn is_empty(&self) -> bool {
        self.len() == 0
    }
}

impl Default for ReplyRelay {
    fn default() -> Self {
        Self::new()
    }
}

/// 從 telebrain-mcp 的內部 relay 路由 pop 一筆待送回覆。
///
/// `base_url`：`http://host:port`（不含 `/mcp`）。查無資料回 `Ok(None)`。
pub async fn fetch_relayed_reply(
    base_url: &str,
    token: &str,
    chat_id: &str,
    thread_id: Option<&str>,
) -> anyhow::Result<Option<RelayedReply>> {
    let mut url = format!(
        "{}{}?chat_id={}",
        base_url.trim_end_matches('/'),
        RELAY_PATH,
        urlencoding::encode(chat_id)
    );
    if let Some(tid) = thread_id {
        url.push_str("&thread_id=");
        url.push_str(&urlencoding::encode(tid));
    }
    let client = reqwest::Client::new();
    let resp = client
        .get(&url)
        .bearer_auth(token)
        .timeout(std::time::Duration::from_secs(5))
        .send()
        .await?;
    if resp.status() == reqwest::StatusCode::NOT_FOUND {
        return Ok(None);
    }
    let resp = resp.error_for_status()?;
    #[derive(serde::Deserialize)]
    struct PayloadFile {
        path: String,
        #[serde(default)]
        caption: String,
    }
    #[derive(serde::Deserialize)]
    struct Payload {
        text: String,
        format: String,
        #[serde(default)]
        files: Vec<PayloadFile>,
    }
    let payload: Payload = resp.json().await?;
    Ok(Some(RelayedReply {
        text: payload.text,
        format: payload.format,
        files: payload
            .files
            .into_iter()
            .map(|f| RelayedFile {
                path: f.path,
                caption: f.caption,
            })
            .collect(),
    }))
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn normalize_thread_id_視同一般對話的情況() {
        assert_eq!(normalize_thread_id(None), None);
        assert_eq!(normalize_thread_id(Some("")), None);
        assert_eq!(normalize_thread_id(Some("  ")), None);
        assert_eq!(normalize_thread_id(Some("none")), None);
        assert_eq!(normalize_thread_id(Some("NULL")), None);
        assert_eq!(normalize_thread_id(Some("1")), None);
        assert_eq!(normalize_thread_id(Some("42")), Some("42".to_string()));
    }

    #[test]
    fn normalize_send_format_markdown_別名成_rich_message() {
        assert_eq!(normalize_send_format("markdown"), Some("richMessage"));
        assert_eq!(normalize_send_format("richMessage"), Some("richMessage"));
        assert_eq!(normalize_send_format("plain"), Some("plain"));
        assert_eq!(normalize_send_format("html"), Some("html"));
        assert_eq!(normalize_send_format("xml"), None);
    }

    #[test]
    fn put_後可以照精確_key_取回() {
        let relay = ReplyRelay::new();
        relay.put("c1", Some("t1"), "hi", "plain");
        let reply = relay.pop("c1", Some("t1")).unwrap();
        assert_eq!(reply.text, "hi");
        assert_eq!(reply.format, "plain");
        assert!(relay.pop("c1", Some("t1")).is_none());
    }

    #[test]
    fn pop_精確沒命中時退而求其次拿同_chat_最新一筆() {
        let relay = ReplyRelay::new();
        relay.put("c1", Some("old-topic"), "first", "plain");
        let reply = relay.pop("c1", None).unwrap();
        assert_eq!(reply.text, "first");
    }

    #[test]
    fn pop_不同_chat_不會被取走() {
        let relay = ReplyRelay::new();
        relay.put("c1", None, "hi", "plain");
        assert!(relay.pop("c2", None).is_none());
    }

    #[test]
    fn put_同一把_key_覆蓋舊值() {
        let relay = ReplyRelay::new();
        relay.put("c1", None, "old", "plain");
        relay.put("c1", None, "new", "html");
        let reply = relay.pop("c1", None).unwrap();
        assert_eq!(reply.text, "new");
        assert_eq!(reply.format, "html");
    }

    #[test]
    fn 超過上限時淘汰最舊未取值項目() {
        let relay = ReplyRelay::with_capacity(2);
        relay.put("c1", None, "a", "plain");
        relay.put("c2", None, "b", "plain");
        relay.put("c3", None, "c", "plain");
        assert_eq!(relay.len(), 2);
        assert!(relay.pop("c1", None).is_none());
        assert!(relay.pop("c2", None).is_some());
        assert!(relay.pop("c3", None).is_some());
    }

    #[test]
    fn send_file_append_後_send_message_蓋寫_text_但保留_files() {
        let relay = ReplyRelay::new();
        relay.append_file("c1", None, "/proj/a.pdf", "圖表");
        relay.put("c1", None, "說明", "html");
        let reply = relay.pop("c1", None).unwrap();
        assert_eq!(reply.text, "說明");
        assert_eq!(reply.format, "html");
        assert_eq!(reply.files.len(), 1);
        assert_eq!(reply.files[0].path, "/proj/a.pdf");
        assert_eq!(reply.files[0].caption, "圖表");
    }

    #[test]
    fn 多個_send_file_都留在同一_key() {
        let relay = ReplyRelay::new();
        relay.append_file("c1", None, "/proj/a.pdf", "");
        relay.append_file("c1", None, "/proj/b.pdf", "附檔");
        let reply = relay.pop("c1", None).unwrap();
        assert_eq!(reply.files.len(), 2);
        assert_eq!(reply.files[0].path, "/proj/a.pdf");
        assert_eq!(reply.files[1].path, "/proj/b.pdf");
    }
}
