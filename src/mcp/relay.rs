//! `send_message` 用的 memory relay：process 內、不落 DB。
//!
//! 對應 Python 版 `mcp/relay.py`。HTTP 路由掛在 `mcp/server.rs`；這裡只放
//! 資料結構跟純邏輯，方便不起 HTTP server 也能測。

use std::collections::VecDeque;
use std::sync::Mutex;

pub const ALLOWED_FORMATS: [&str; 3] = ["plain", "markdown", "html"];
pub const MAX_RELAY_ENTRIES: usize = 256;
pub const RELAY_PATH: &str = "/internal/reply-relay";

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct RelayedReply {
    pub text: String,
    pub format: String,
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
        entries.retain(|(k, _)| k != &key);
        if entries.len() >= self.max {
            entries.pop_front();
        }
        entries.push_back((
            key,
            RelayedReply {
                text: text.to_string(),
                format: format.to_string(),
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
    struct Payload {
        text: String,
        format: String,
    }
    let payload: Payload = resp.json().await?;
    Ok(Some(RelayedReply {
        text: payload.text,
        format: payload.format,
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
        relay.put("c1", None, "new", "markdown");
        let reply = relay.pop("c1", None).unwrap();
        assert_eq!(reply.text, "new");
        assert_eq!(reply.format, "markdown");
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
}
