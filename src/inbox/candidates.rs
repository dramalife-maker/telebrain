//! Digest 候選：同 thread 未回覆 + 模型判定為請求／任務；已 captured／dismissed 排除。

use crate::inbox::record::{Direction, InboxRecord};

/// 模型（或測試 stub）對「是否為請求／任務」的判定。
pub trait RequestClassifier {
    fn is_request_or_task(&mut self, record: &InboxRecord) -> Result<bool, String>;
}

/// 通過未回覆與模型判定的候選。
#[derive(Debug, Clone, PartialEq)]
pub struct DigestCandidate {
    pub record: InboxRecord,
}

/// 從時段內 JSONL 列選出候選（同一 `chat_id`+`thread_id` 未回覆，且模型為真）。
pub fn select_candidates(
    records: &[InboxRecord],
    classifier: &mut dyn RequestClassifier,
) -> Result<Vec<DigestCandidate>, String> {
    let mut out = Vec::new();
    for (idx, rec) in records.iter().enumerate() {
        if rec.direction != Direction::In {
            continue;
        }
        if matches!(rec.status.as_deref(), Some("captured" | "dismissed")) {
            continue;
        }
        if has_later_outbound(records, idx, rec) {
            continue;
        }
        if !classifier.is_request_or_task(rec)? {
            continue;
        }
        out.push(DigestCandidate {
            record: rec.clone(),
        });
    }
    Ok(out)
}

fn has_later_outbound(records: &[InboxRecord], _inbound_idx: usize, inbound: &InboxRecord) -> bool {
    records.iter().any(|later| {
        later.direction == Direction::Out
            && later.chat_id == inbound.chat_id
            && later.thread_id == inbound.thread_id
            && later.date > inbound.date
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    struct AlwaysTask;
    impl RequestClassifier for AlwaysTask {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Ok(true)
        }
    }

    struct NeverTask;
    impl RequestClassifier for NeverTask {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Ok(false)
        }
    }

    fn inbound(
        message_id: i64,
        chat_id: i64,
        thread_id: Option<&str>,
        date: &str,
        text: &str,
        status: Option<&str>,
    ) -> InboxRecord {
        InboxRecord {
            message_id,
            chat_id,
            thread_id: thread_id.map(str::to_string),
            direction: Direction::In,
            from: Some("小美".into()),
            date: date.into(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some(text.into()),
            media: None,
            reply_to: None,
            status: status.map(str::to_string),
        }
    }

    fn outbound(message_id: i64, chat_id: i64, thread_id: Option<&str>, date: &str) -> InboxRecord {
        InboxRecord {
            message_id,
            chat_id,
            thread_id: thread_id.map(str::to_string),
            direction: Direction::Out,
            from: Some("me".into()),
            date: date.into(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("ok".into()),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    #[test]
    fn unreplied_task_becomes_a_candidate() {
        let records = vec![inbound(
            1,
            -100123,
            Some("42"),
            "2026-09-05T12:00:00+08:00",
            "請改權限",
            None,
        )];
        let mut clf = AlwaysTask;
        let cands = select_candidates(&records, &mut clf).unwrap();
        assert_eq!(cands.len(), 1);
        assert_eq!(cands[0].record.message_id, 1);
    }

    #[test]
    fn operator_reply_suppresses_candidacy() {
        let records = vec![
            inbound(
                1,
                -100123,
                Some("42"),
                "2026-09-05T12:00:00+08:00",
                "請改",
                None,
            ),
            outbound(2, -100123, Some("42"), "2026-09-05T12:05:00+08:00"),
        ];
        let mut clf = AlwaysTask;
        let cands = select_candidates(&records, &mut clf).unwrap();
        assert!(cands.is_empty());
    }

    #[test]
    fn reply_in_another_topic_does_not_suppress() {
        let records = vec![
            inbound(
                1,
                -100123,
                Some("42"),
                "2026-09-05T12:00:00+08:00",
                "請改",
                None,
            ),
            outbound(2, -100123, Some("99"), "2026-09-05T12:05:00+08:00"),
        ];
        let mut clf = AlwaysTask;
        let cands = select_candidates(&records, &mut clf).unwrap();
        assert_eq!(cands.len(), 1);
        assert_eq!(cands[0].record.message_id, 1);
    }

    #[test]
    fn previously_dismissed_item_is_not_proposed_again() {
        let records = vec![inbound(
            1,
            -100123,
            Some("42"),
            "2026-09-05T12:00:00+08:00",
            "請改",
            Some("dismissed"),
        )];
        let mut clf = AlwaysTask;
        let cands = select_candidates(&records, &mut clf).unwrap();
        assert!(cands.is_empty());
    }

    #[test]
    fn non_request_is_not_a_candidate() {
        let records = vec![inbound(
            1,
            111,
            None,
            "2026-09-05T12:00:00+08:00",
            "哈哈",
            None,
        )];
        let mut clf = NeverTask;
        let cands = select_candidates(&records, &mut clf).unwrap();
        assert!(cands.is_empty());
    }
}
