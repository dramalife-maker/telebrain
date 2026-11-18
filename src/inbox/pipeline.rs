//! Digest orchestrator：讀視窗 → 缺名補齊 → 候選分析 → 寫 summary → 主場確認清單。
//!
//! `runtime::tick_inbox` 只負責到期判定與 `last_digest_end` 持久化；本模組編排一次
//! digest 執行本身，透過注入的 classifier／resolver／sinks 保持可測試、不依賴具體平台。

use std::collections::BTreeMap;
use std::path::Path;
use std::str::FromStr;

use chrono::Utc;
use chrono_tz::Tz;

use crate::config::SchedulerConfig;
use crate::inbox::candidates::{DigestCandidate, RequestClassifier, select_candidates};
use crate::inbox::confirm::{
    candidate_label, confirm_message_header, format_confirm_entry, thread_label,
};
use crate::inbox::digest::DigestOutcome;
use crate::inbox::names::{NameCache, ResolvedLabels, TitleResolver, resolve_missing_titles};
use crate::inbox::record::InboxRecord;
use crate::inbox::schedule::DigestWindow;
use crate::inbox::store::load_window_records;
use crate::inbox::summary::{SummaryInput, write_summary};

/// 一則待確認候選在確認清單中的完整定址（供 callback 的 `inbox:add|dismiss:...` 使用）。
#[derive(Clone, Debug)]
pub struct ConfirmEntry {
    pub chat_id: i64,
    pub thread_id: Option<String>,
    pub message_id: i64,
    /// 已含編號與話題行的完整文字（`format_confirm_entry` 輸出）。
    pub text: String,
    pub label: String,
    pub chat_title: Option<String>,
    pub thread_title: Option<String>,
    pub message_date: Option<String>,
    pub raw_text: String,
}

/// 一次 digest 的確認清單：主場訊息開頭 + 逐候選內容。
#[derive(Clone, Debug)]
pub struct ConfirmList {
    pub header: String,
    pub entries: Vec<ConfirmEntry>,
}

/// `run_digest_pipeline` 需要的外部依賴；呼叫端（`runtime.rs`／`main.rs`）決定具體實作。
pub struct DigestPipelineDeps<'a> {
    pub classifier: &'a mut dyn RequestClassifier,
    pub resolver: &'a mut dyn TitleResolver,
    pub name_cache: &'a mut NameCache,
    /// ready 或 sent 建議已擁有的 `(chat_id, thread_key, message_id)`。
    pub surfaced_sources: &'a std::collections::HashSet<(i64, String, i64)>,
    /// 分析失敗時通知主場的訊息文字。
    pub notify_failure: &'a mut dyn FnMut(&str),
    /// 有候選時送出確認清單；零候選不會被呼叫。
    pub send_confirm: &'a mut dyn FnMut(&ConfirmList),
}

/// 測試與尚未載入資料庫時使用的空集合。
pub fn empty_surfaced_sources() -> &'static std::collections::HashSet<(i64, String, i64)> {
    static EMPTY: std::sync::LazyLock<std::collections::HashSet<(i64, String, i64)>> =
        std::sync::LazyLock::new(std::collections::HashSet::new);
    &EMPTY
}

fn resolve_tz(timezone: &str) -> Tz {
    Tz::from_str(timezone).unwrap_or(chrono_tz::Asia::Taipei)
}

fn label_for(
    labels: &std::collections::HashMap<(i64, Option<String>), ResolvedLabels>,
    chat_id: i64,
    thread_id: &Option<String>,
) -> ResolvedLabels {
    labels
        .get(&(chat_id, thread_id.clone()))
        .cloned()
        .unwrap_or_else(|| ResolvedLabels {
            chat_title: chat_id.to_string(),
            thread_title: thread_id.clone(),
        })
}

/// 執行一次 digest：讀視窗 JSONL、補缺名、模型判定候選、寫每 thread summary、
/// 有候選時經 `send_confirm` 送出確認清單。分析失敗時呼叫 `notify_failure` 並回
/// [`DigestOutcome::AnalysisFailed`]；零候選仍回 [`DigestOutcome::Ran`]（不送確認清單）。
pub fn run_digest_pipeline(
    inbox_root: impl AsRef<Path>,
    window: &DigestWindow,
    scheduler: &SchedulerConfig,
    deps: DigestPipelineDeps,
) -> DigestOutcome {
    let inbox_root = inbox_root.as_ref();
    let records = load_window_records(inbox_root, window.period_start, window.period_end);

    let labels = resolve_missing_titles(&records, deps.name_cache, deps.resolver);

    let candidates = match select_candidates(&records, deps.classifier, deps.surfaced_sources) {
        Ok(c) => c,
        Err(err) => {
            (deps.notify_failure)(&format!("Inbox digest 分析失敗：{err}"));
            return DigestOutcome::AnalysisFailed;
        }
    };

    write_thread_summaries(
        inbox_root,
        window,
        scheduler,
        &records,
        &candidates,
        &labels,
    );

    if !candidates.is_empty() {
        let list = build_confirm_list(window, scheduler, &candidates, &labels);
        (deps.send_confirm)(&list);
    }

    DigestOutcome::Ran
}

fn write_thread_summaries(
    inbox_root: &Path,
    window: &DigestWindow,
    scheduler: &SchedulerConfig,
    records: &[InboxRecord],
    candidates: &[DigestCandidate],
    labels: &std::collections::HashMap<(i64, Option<String>), ResolvedLabels>,
) {
    let tz = resolve_tz(&scheduler.timezone);
    let period_start_local = window.period_start.with_timezone(&tz);
    let period_end_local = window.period_end.with_timezone(&tz);
    let generated_at_local = Utc::now().with_timezone(&tz);

    let mut groups: BTreeMap<(i64, Option<String>), usize> = BTreeMap::new();
    for r in records {
        *groups.entry((r.chat_id, r.thread_id.clone())).or_insert(0) += 1;
    }

    for ((chat_id, thread_id), msg_count) in groups {
        let resolved = label_for(labels, chat_id, &thread_id);
        let cands_in_group: Vec<&DigestCandidate> = candidates
            .iter()
            .filter(|c| c.record.chat_id == chat_id && c.record.thread_id == thread_id)
            .collect();
        let pending_lines: Vec<String> = cands_in_group
            .iter()
            .map(|c| candidate_label(&c.record, &resolved.chat_title))
            .collect();
        let overview = match cands_in_group.first() {
            Some(first) => format!(
                "此時段共 {msg_count} 則訊息，其中 {} 則待確認：{}",
                cands_in_group.len(),
                candidate_label(&first.record, &resolved.chat_title)
            ),
            None => format!("此時段共 {msg_count} 則訊息，無待確認請求。"),
        };
        let input = SummaryInput {
            chat_id,
            chat_title: resolved.chat_title,
            thread_id: thread_id.clone(),
            thread_title: resolved.thread_title.unwrap_or_else(|| "—".into()),
            period_start: period_start_local.to_rfc3339(),
            period_end: period_end_local.to_rfc3339(),
            timezone: scheduler.timezone.clone(),
            generated_at: generated_at_local.to_rfc3339(),
            period_id: window.period_id.clone(),
            overview,
            pending_lines,
            other_lines: vec![],
        };
        let _ = write_summary(inbox_root, &input);
    }
}

fn build_confirm_list(
    window: &DigestWindow,
    scheduler: &SchedulerConfig,
    candidates: &[DigestCandidate],
    labels: &std::collections::HashMap<(i64, Option<String>), ResolvedLabels>,
) -> ConfirmList {
    let tz = resolve_tz(&scheduler.timezone);
    let start_local = window.period_start.with_timezone(&tz);
    let end_local = window.period_end.with_timezone(&tz);
    let header = confirm_message_header(
        &end_local.format("%Y-%m-%d").to_string(),
        &start_local.format("%H%M").to_string(),
        &end_local.format("%H%M").to_string(),
        &scheduler.timezone,
    );
    let entries = candidates
        .iter()
        .enumerate()
        .map(|(i, c)| {
            let resolved = label_for(labels, c.record.chat_id, &c.record.thread_id);
            let label = candidate_label(&c.record, &resolved.chat_title);
            let t_label = thread_label(
                c.record.thread_id.as_deref(),
                resolved.thread_title.as_deref(),
            );
            ConfirmEntry {
                chat_id: c.record.chat_id,
                thread_id: c.record.thread_id.clone(),
                message_id: c.record.message_id,
                text: format_confirm_entry(i + 1, &label, &t_label),
                label,
                chat_title: Some(resolved.chat_title),
                thread_title: resolved.thread_title,
                message_date: Some(c.record.date.clone()),
                raw_text: c.record.text.clone().unwrap_or_default(),
            }
        })
        .collect();
    ConfirmList { header, entries }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::record::Direction;
    use crate::inbox::store::append_record;
    use chrono::TimeZone;

    struct AlwaysTask;
    impl RequestClassifier for AlwaysTask {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Ok(true)
        }
    }

    struct NoopResolver;
    impl TitleResolver for NoopResolver {
        fn resolve_chat_title(&mut self, chat_id: i64) -> Result<String, String> {
            Err(format!("no resolver:{chat_id}"))
        }
        fn resolve_thread_title(
            &mut self,
            _chat_id: i64,
            thread_id: &str,
        ) -> Result<String, String> {
            Err(format!("no resolver:{thread_id}"))
        }
    }

    struct WorkingResolver;
    impl TitleResolver for WorkingResolver {
        fn resolve_chat_title(&mut self, _chat_id: i64) -> Result<String, String> {
            Ok("客戶群".into())
        }
        fn resolve_thread_title(
            &mut self,
            _chat_id: i64,
            thread_id: &str,
        ) -> Result<String, String> {
            Ok(format!("topic-{thread_id}"))
        }
    }

    fn window() -> DigestWindow {
        DigestWindow {
            period_start: Utc.with_ymd_and_hms(2026, 9, 5, 4, 30, 0).unwrap(),
            period_end: Utc.with_ymd_and_hms(2026, 9, 5, 12, 0, 0).unwrap(),
            period_id: "20260905-1230-2000".into(),
        }
    }

    #[test]
    fn due_digest_with_candidates_performs_analysis_summary_and_confirm() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut confirms: Vec<String> = Vec::new();

        let outcome = run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| confirms.push(list.header.clone()),
            },
        );

        assert_eq!(outcome, DigestOutcome::Ran);
        assert!(failures.is_empty());
        assert_eq!(confirms.len(), 1);
        assert!(confirms[0].starts_with("Inbox 待確認（"));
        let summary =
            crate::inbox::summary::read_summary(&dir, 111, None, "20260905-1230-2000").unwrap();
        assert!(summary.contains("# Inbox summary"));
        assert!(summary.contains("客戶群"));
    }

    struct NeverTask;
    impl RequestClassifier for NeverTask {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Ok(false)
        }
    }

    #[test]
    fn zero_candidates_still_ran_without_sending_confirm() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-zero-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 333,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("哈哈".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = NeverTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut confirms: Vec<String> = Vec::new();

        let outcome = run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| confirms.push(list.header.clone()),
            },
        );

        assert_eq!(outcome, DigestOutcome::Ran);
        assert!(failures.is_empty());
        assert!(confirms.is_empty(), "零候選不應送出確認清單");
        let summary =
            crate::inbox::summary::read_summary(&dir, 333, None, "20260905-1230-2000").unwrap();
        assert!(summary.contains("無待確認請求"));
    }

    #[test]
    fn missing_group_title_is_resolved_before_summary_and_confirm() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-names-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 444,
            thread_id: Some("42".into()),
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            // 缺 chat_title／thread_title：pipeline 開頭應呼叫 resolver 補上。
            chat_title: None,
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = AlwaysTask;
        let mut resolver = WorkingResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut confirms: Vec<ConfirmList> = Vec::new();

        let outcome = run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| {
                    confirms.push(ConfirmList {
                        header: list.header.clone(),
                        entries: Vec::new(),
                    })
                },
            },
        );

        assert_eq!(outcome, DigestOutcome::Ran);
        assert!(failures.is_empty());
        let summary =
            crate::inbox::summary::read_summary(&dir, 444, Some("42"), "20260905-1230-2000")
                .unwrap();
        assert!(summary.contains("- chat_title: 客戶群"));
        assert!(summary.contains("- thread_title: topic-42"));
        assert!(
            summary.contains("[客戶群]"),
            "候選標籤應使用解析後的 chat title"
        );
    }

    #[test]
    fn title_resolution_failure_falls_back_to_id_in_pipeline() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-names-fail-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 555,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut confirms: Vec<String> = Vec::new();

        let outcome = run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| confirms.push(list.header.clone()),
            },
        );

        assert_eq!(outcome, DigestOutcome::Ran);
        // Resolver 失敗時 fallback 用 id 字串，不中止管線。
        let summary =
            crate::inbox::summary::read_summary(&dir, 555, None, "20260905-1230-2000").unwrap();
        assert!(summary.contains("- chat_title: 555"));
        assert_eq!(confirms.len(), 1);
    }

    #[test]
    fn confirm_list_is_delivered_on_bot_home() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-confirm-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 9001,
            chat_id: 666,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut delivered: Vec<ConfirmList> = Vec::new();

        run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| delivered.push(list.clone()),
            },
        );

        assert!(failures.is_empty());
        assert_eq!(
            delivered.len(),
            1,
            "有候選時應送一次確認清單到主場（由呼叫端接到 hello_destination）"
        );
        let list = &delivered[0];
        assert_eq!(list.entries.len(), 1);
        assert_eq!(list.entries[0].chat_id, 666);
        assert_eq!(list.entries[0].message_id, 9001);
        assert!(list.entries[0].text.starts_with("1. "));
    }

    struct FailingClassifier;
    impl RequestClassifier for FailingClassifier {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Err("model down".into())
        }
    }

    #[test]
    fn analysis_failure_notifies_and_skips_summary_and_confirm() {
        let dir = std::env::temp_dir().join(format!("tb-pipe-fail-{}", uuid::Uuid::new_v4()));
        let window = window();
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 222,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&dir, &rec).unwrap();

        let scheduler = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = FailingClassifier;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut failures: Vec<String> = Vec::new();
        let mut confirms: Vec<String> = Vec::new();

        let outcome = run_digest_pipeline(
            &dir,
            &window,
            &scheduler,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |msg| failures.push(msg.to_string()),
                send_confirm: &mut |list: &ConfirmList| confirms.push(list.header.clone()),
            },
        );

        assert_eq!(outcome, DigestOutcome::AnalysisFailed);
        assert_eq!(failures.len(), 1);
        assert!(failures[0].contains("分析失敗"));
        assert!(confirms.is_empty());
        assert!(
            crate::inbox::summary::read_summary(&dir, 222, None, "20260905-1230-2000").is_err()
        );
    }
}
