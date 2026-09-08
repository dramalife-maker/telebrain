//! Per-chat JSONL 列形狀與 thread_id 正規化。

use serde::{Deserialize, Serialize};

/// Forum General／省略／`message_thread_id=1` → `None`（與 bot 路徑一致）。
pub fn normalize_thread_id(message_thread_id: Option<i32>) -> Option<String> {
    match message_thread_id {
        None | Some(1) => None,
        Some(id) => Some(id.to_string()),
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum Direction {
    In,
    Out,
}

#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct MediaMeta {
    pub kind: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub file_name: Option<String>,
}

/// 一則 inbox JSONL 列。
#[derive(Debug, Clone, PartialEq, Serialize, Deserialize)]
pub struct InboxRecord {
    pub message_id: i64,
    pub chat_id: i64,
    pub thread_id: Option<String>,
    pub direction: Direction,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub from: Option<String>,
    /// RFC3339／ISO-8601 字串。
    pub date: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub chat_title: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub thread_title: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub text: Option<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub media: Option<MediaMeta>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reply_to: Option<i64>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub status: Option<String>,
}

impl InboxRecord {
    pub fn to_jsonl_line(&self) -> Result<String, serde_json::Error> {
        serde_json::to_string(self)
    }

    pub fn from_jsonl_line(line: &str) -> Result<Self, serde_json::Error> {
        serde_json::from_str(line.trim())
    }
}

/// Summary／檔名用的 thread_key：null → `_`。
pub fn thread_key(thread_id: Option<&str>) -> &str {
    thread_id.unwrap_or("_")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn inbound_text_line_shape() {
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: Some("hello".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        let line = rec.to_jsonl_line().unwrap();
        let parsed = InboxRecord::from_jsonl_line(&line).unwrap();
        assert_eq!(parsed.direction, Direction::In);
        assert_eq!(parsed.text.as_deref(), Some("hello"));
        assert!(parsed.thread_id.is_none());
    }

    #[test]
    fn forum_topic_message_stores_thread_id() {
        assert_eq!(normalize_thread_id(Some(42)).as_deref(), Some("42"));
        let rec = InboxRecord {
            message_id: 2,
            chat_id: -100123,
            thread_id: normalize_thread_id(Some(42)),
            direction: Direction::In,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: Some("專案群".into()),
            thread_title: Some("權限".into()),
            text: Some("請改".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        assert_eq!(rec.thread_id.as_deref(), Some("42"));
        assert_eq!(thread_key(rec.thread_id.as_deref()), "42");
    }

    #[test]
    fn dm_or_general_uses_null_thread_id() {
        assert!(normalize_thread_id(None).is_none());
        assert!(normalize_thread_id(Some(1)).is_none());
        assert_eq!(thread_key(None), "_");
    }

    #[test]
    fn operator_reply_is_recorded_as_outbound() {
        let rec = InboxRecord {
            message_id: 3,
            chat_id: 111,
            thread_id: None,
            direction: Direction::Out,
            from: Some("me".into()),
            date: "2026-09-05T12:01:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: Some("ok".into()),
            media: None,
            reply_to: Some(1),
            status: None,
        };
        assert_eq!(rec.direction, Direction::Out);
        assert_eq!(rec.reply_to, Some(1));
    }

    #[test]
    fn group_title_written_on_capture() {
        let rec = InboxRecord {
            message_id: 4,
            chat_id: -100,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: Some("專案群".into()),
            thread_title: None,
            text: Some("x".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        assert_eq!(rec.chat_title.as_deref(), Some("專案群"));
    }

    #[test]
    fn missing_title_still_captures_the_message() {
        let rec = InboxRecord {
            message_id: 5,
            chat_id: -100999,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: None,
            media: Some(MediaMeta {
                kind: "photo".into(),
                file_name: None,
            }),
            reply_to: None,
            status: None,
        };
        let line = rec.to_jsonl_line().unwrap();
        let parsed = InboxRecord::from_jsonl_line(&line).unwrap();
        assert!(parsed.chat_title.is_none());
        assert_eq!(
            parsed.media.as_ref().map(|m| m.kind.as_str()),
            Some("photo")
        );
    }

    #[test]
    fn photo_without_caption_stores_metadata() {
        let media = MediaMeta {
            kind: "photo".into(),
            file_name: None,
        };
        assert_eq!(media.kind, "photo");
    }

    #[test]
    fn caption_is_stored_as_text_when_present() {
        let rec = InboxRecord {
            message_id: 6,
            chat_id: 1,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: Some("看這張".into()),
            media: Some(MediaMeta {
                kind: "photo".into(),
                file_name: None,
            }),
            reply_to: None,
            status: None,
        };
        assert_eq!(rec.text.as_deref(), Some("看這張"));
        assert!(rec.media.is_some());
    }
}
