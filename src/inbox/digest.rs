//! Inbox digest 入口；無有效 session 時為 no-op。

use std::path::Path;

use crate::config::InboxConfig;
use crate::inbox::candidates::{DigestCandidate, RequestClassifier, select_candidates};
use crate::inbox::gate::inbox_active;
use crate::inbox::record::InboxRecord;

/// Digest 一輪的結果摘要（供測試與呼叫端觀察）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DigestOutcome {
    /// 無 session／未設定：跳過分析與確認清單。
    SkippedInactive,
    /// 已進入 digest 管線（後續任務再填實作）。
    Ran,
    /// 模型判定失敗：不寫 mytodo、不改 status；主場應收到失敗通知。
    AnalysisFailed,
}

/// 觸發一次 digest。無有效 session 時回傳 [`DigestOutcome::SkippedInactive`]；
/// 否則原樣回傳 `body` 的結果（`Ran`／`AnalysisFailed`）。
pub fn run_digest(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    mut body: impl FnMut() -> DigestOutcome,
) -> DigestOutcome {
    if !inbox_active(config, session_file) {
        return DigestOutcome::SkippedInactive;
    }
    body()
}

/// 對時段列做候選分析；模型失敗時通知主場且不呼叫 `on_candidate`。
pub fn analyze_digest_records(
    records: &[InboxRecord],
    classifier: &mut dyn RequestClassifier,
    mut on_candidate: impl FnMut(&DigestCandidate),
    mut notify_failure: impl FnMut(&str),
) -> DigestOutcome {
    match select_candidates(records, classifier) {
        Ok(cands) => {
            for c in &cands {
                on_candidate(c);
            }
            DigestOutcome::Ran
        }
        Err(err) => {
            notify_failure(&format!("Inbox digest 分析失敗：{err}"));
            DigestOutcome::AnalysisFailed
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::InboxConfig;
    use crate::inbox::gate::session_file_path;
    use crate::inbox::record::{Direction, InboxRecord};
    use crate::inbox::store::{append_record, chat_jsonl_path};
    use std::sync::atomic::{AtomicUsize, Ordering};

    #[test]
    fn no_session_makes_digest_a_noop() {
        let config = InboxConfig::default();
        let calls = AtomicUsize::new(0);
        let outcome = run_digest(&config, "nope", || {
            calls.fetch_add(1, Ordering::SeqCst);
            DigestOutcome::Ran
        });
        assert_eq!(outcome, DigestOutcome::SkippedInactive);
        assert_eq!(calls.load(Ordering::SeqCst), 0);
    }

    #[test]
    fn active_session_runs_digest_body() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-digest-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        crate::inbox::gate::write_session_file_for_tests(&path);
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        let calls = AtomicUsize::new(0);
        let outcome = run_digest(&config, &path, || {
            calls.fetch_add(1, Ordering::SeqCst);
            DigestOutcome::Ran
        });
        assert_eq!(outcome, DigestOutcome::Ran);
        assert_eq!(calls.load(Ordering::SeqCst), 1);
    }

    #[test]
    fn active_session_propagates_analysis_failed_from_body() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-digest-fail-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        crate::inbox::gate::write_session_file_for_tests(&path);
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        let outcome = run_digest(&config, &path, || DigestOutcome::AnalysisFailed);
        assert_eq!(outcome, DigestOutcome::AnalysisFailed);
    }

    struct FailingClassifier;
    impl RequestClassifier for FailingClassifier {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Err("model down".into())
        }
    }

    #[test]
    fn model_error_skips_mytodo_writes() {
        let dir = std::env::temp_dir().join(format!("tb-anfail-{}", uuid::Uuid::new_v4()));
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: Some("請處理".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();
        let before = std::fs::read_to_string(chat_jsonl_path(&dir, 111)).unwrap();

        let todo_calls = AtomicUsize::new(0);
        let mut notices = Vec::new();
        let mut clf = FailingClassifier;
        let outcome = analyze_digest_records(
            &[rec],
            &mut clf,
            |_| {
                todo_calls.fetch_add(1, Ordering::SeqCst);
            },
            |msg| notices.push(msg.to_string()),
        );
        assert_eq!(outcome, DigestOutcome::AnalysisFailed);
        assert_eq!(todo_calls.load(Ordering::SeqCst), 0);
        assert_eq!(notices.len(), 1);
        assert!(notices[0].contains("分析失敗"));
        let after = std::fs::read_to_string(chat_jsonl_path(&dir, 111)).unwrap();
        assert_eq!(before, after);
        let parsed = InboxRecord::from_jsonl_line(after.trim()).unwrap();
        assert!(parsed.status.is_none());
    }
}
