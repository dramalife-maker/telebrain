//! Digest 缺名補齊：每個 distinct chat／topic 每輪至多解析一次。

use std::collections::{HashMap, HashSet};

use crate::inbox::record::InboxRecord;

/// User-client（或測試 mock）提供的顯示名稱解析。
pub trait TitleResolver {
    fn resolve_chat_title(&mut self, chat_id: i64) -> Result<String, String>;
    fn resolve_thread_title(&mut self, chat_id: i64, thread_id: &str) -> Result<String, String>;
}

/// 本機名稱快取：chat_id → title；`(chat_id, thread_id)` → topic title。
#[derive(Debug, Default, Clone)]
pub struct NameCache {
    pub chats: HashMap<i64, String>,
    pub threads: HashMap<(i64, String), String>,
}

/// 一輪 digest 解析後、供 summary／確認／mytodo 使用的顯示名。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ResolvedLabels {
    pub chat_title: String,
    pub thread_title: Option<String>,
}

/// 對本輪涉及的 chat／topic 補齊缺名；寫入 `cache`；失敗時用 id 字串。
pub fn resolve_missing_titles(
    records: &[InboxRecord],
    cache: &mut NameCache,
    resolver: &mut dyn TitleResolver,
) -> HashMap<(i64, Option<String>), ResolvedLabels> {
    // Seed cache from rows that already carry titles.
    for rec in records {
        if let Some(title) = usable(rec.chat_title.as_deref()) {
            cache
                .chats
                .entry(rec.chat_id)
                .or_insert_with(|| title.to_string());
        }
        if let (Some(tid), Some(title)) = (
            rec.thread_id.as_deref(),
            usable(rec.thread_title.as_deref()),
        ) {
            cache
                .threads
                .entry((rec.chat_id, tid.to_string()))
                .or_insert_with(|| title.to_string());
        }
    }

    let chat_ids: HashSet<i64> = records.iter().map(|r| r.chat_id).collect();
    let mut queried_chats: HashSet<i64> = HashSet::new();
    for chat_id in chat_ids {
        if cache.chats.contains_key(&chat_id) {
            continue;
        }
        if !queried_chats.insert(chat_id) {
            continue;
        }
        if let Ok(title) = resolver.resolve_chat_title(chat_id)
            && let Some(t) = usable(Some(title.as_str()))
        {
            cache.chats.insert(chat_id, t.to_string());
        }
    }

    let thread_keys: HashSet<(i64, String)> = records
        .iter()
        .filter_map(|r| r.thread_id.as_ref().map(|tid| (r.chat_id, tid.clone())))
        .collect();
    let mut queried_threads: HashSet<(i64, String)> = HashSet::new();
    for key in thread_keys {
        if cache.threads.contains_key(&key) {
            continue;
        }
        if !queried_threads.insert(key.clone()) {
            continue;
        }
        if let Ok(title) = resolver.resolve_thread_title(key.0, &key.1)
            && let Some(t) = usable(Some(title.as_str()))
        {
            cache.threads.insert(key, t.to_string());
        }
    }

    let mut out = HashMap::new();
    let pairs: HashSet<(i64, Option<String>)> = records
        .iter()
        .map(|r| (r.chat_id, r.thread_id.clone()))
        .collect();
    for (chat_id, thread_id) in pairs {
        let chat_title = cache
            .chats
            .get(&chat_id)
            .cloned()
            .unwrap_or_else(|| chat_id.to_string());
        let thread_title = thread_id.as_ref().map(|tid| {
            cache
                .threads
                .get(&(chat_id, tid.clone()))
                .cloned()
                .unwrap_or_else(|| tid.clone())
        });
        out.insert(
            (chat_id, thread_id),
            ResolvedLabels {
                chat_title,
                thread_title,
            },
        );
    }
    out
}

fn usable(title: Option<&str>) -> Option<&str> {
    title.map(str::trim).filter(|s| !s.is_empty())
}

/// 生產用 `TitleResolver`：chat 標題查 `ReceiveHub` 目前的收訊快照
/// （`telegram_user::receive::DialogSnapshot`）。Forum topic 標題目前沒有
/// 對應的快照來源，一律回 `Err`（呼叫端 fallback 用 id 字串）。
pub struct ReceiveHubTitleResolver {
    hub: std::sync::Arc<crate::telegram_user::ReceiveHub>,
}

impl ReceiveHubTitleResolver {
    pub fn new(hub: std::sync::Arc<crate::telegram_user::ReceiveHub>) -> Self {
        Self { hub }
    }
}

impl TitleResolver for ReceiveHubTitleResolver {
    fn resolve_chat_title(&mut self, chat_id: i64) -> Result<String, String> {
        self.hub
            .dialog_title(chat_id)
            .ok_or_else(|| format!("沒有 chat {chat_id} 的收訊快照"))
    }

    fn resolve_thread_title(&mut self, chat_id: i64, thread_id: &str) -> Result<String, String> {
        thread_id
            .parse()
            .ok()
            .and_then(|id| self.hub.topic_title(chat_id, id))
            .ok_or_else(|| format!("topic 標題暫時無法取得：{thread_id}"))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::record::{Direction, InboxRecord};
    use std::sync::atomic::{AtomicUsize, Ordering};

    struct CountingResolver {
        chat_calls: AtomicUsize,
        thread_calls: AtomicUsize,
        chat_ok: bool,
    }

    impl TitleResolver for CountingResolver {
        fn resolve_chat_title(&mut self, chat_id: i64) -> Result<String, String> {
            self.chat_calls.fetch_add(1, Ordering::SeqCst);
            if self.chat_ok {
                Ok("客戶群".into())
            } else {
                Err(format!("fail:{chat_id}"))
            }
        }

        fn resolve_thread_title(
            &mut self,
            _chat_id: i64,
            thread_id: &str,
        ) -> Result<String, String> {
            self.thread_calls.fetch_add(1, Ordering::SeqCst);
            Ok(format!("topic-{thread_id}"))
        }
    }

    fn rec(chat_id: i64, thread_id: Option<&str>, chat_title: Option<&str>) -> InboxRecord {
        InboxRecord {
            message_id: 1,
            chat_id,
            thread_id: thread_id.map(str::to_string),
            direction: Direction::In,
            from: None,
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: chat_title.map(str::to_string),
            thread_title: None,
            text: Some("hi".into()),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    #[test]
    fn missing_group_title_resolved_once_per_digest() {
        let records = vec![
            rec(-100123, None, None),
            rec(-100123, None, None),
            rec(-100123, Some("42"), None),
        ];
        let mut cache = NameCache::default();
        let mut resolver = CountingResolver {
            chat_calls: AtomicUsize::new(0),
            thread_calls: AtomicUsize::new(0),
            chat_ok: true,
        };
        let labels = resolve_missing_titles(&records, &mut cache, &mut resolver);
        assert_eq!(resolver.chat_calls.load(Ordering::SeqCst), 1);
        assert_eq!(
            labels.get(&(-100123, None)).map(|l| l.chat_title.as_str()),
            Some("客戶群")
        );
        assert_eq!(
            labels
                .get(&(-100123, Some("42".into())))
                .map(|l| l.chat_title.as_str()),
            Some("客戶群")
        );
        assert_eq!(
            cache.chats.get(&-100123).map(String::as_str),
            Some("客戶群")
        );
    }

    #[test]
    fn receive_hub_resolver_uses_dialog_snapshot_title() {
        let hub = std::sync::Arc::new(crate::telegram_user::ReceiveHub::new());
        hub.set_dialogs(vec![crate::telegram_user::DialogSnapshot {
            chat_id: -100123,
            title: Some("客戶群".into()),
            is_group: true,
        }]);
        let mut resolver = ReceiveHubTitleResolver::new(hub);
        assert_eq!(resolver.resolve_chat_title(-100123).unwrap(), "客戶群");
        assert!(resolver.resolve_chat_title(999).is_err());
        assert!(resolver.resolve_thread_title(-100123, "42").is_err());
    }

    #[test]
    fn title_resolution_failure_falls_back_to_id() {
        let records = vec![rec(-100999, None, None)];
        let mut cache = NameCache::default();
        let mut resolver = CountingResolver {
            chat_calls: AtomicUsize::new(0),
            thread_calls: AtomicUsize::new(0),
            chat_ok: false,
        };
        let labels = resolve_missing_titles(&records, &mut cache, &mut resolver);
        assert_eq!(
            labels.get(&(-100999, None)).map(|l| l.chat_title.as_str()),
            Some("-100999")
        );
        assert!(!cache.chats.contains_key(&-100999));
    }
}
