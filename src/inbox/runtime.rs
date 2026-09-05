//! Inbox 背景循環：digest 時刻觸發、保留裁切；無 session 時整段為 no-op。

use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::time::Duration;

use chrono::{DateTime, Utc};

use crate::config::{InboxConfig, SchedulerConfig};
use crate::db::store::Store;
use crate::inbox::digest::{DigestOutcome, run_digest};
use crate::inbox::gate::{inbox_active, session_file_path};
use crate::inbox::schedule::due_digest_window;
use crate::inbox::store::prune_jsonl_file;
use crate::inbox::summary::prune_summaries;
use crate::schedules::{SQLITE_FORMAT, parse_sqlite};

/// `data_dir/inbox`：JSONL、summary、last_digest 狀態。
pub fn inbox_root(data_dir: impl AsRef<Path>) -> PathBuf {
    data_dir.as_ref().join("inbox")
}

fn last_digest_path(data_dir: impl AsRef<Path>) -> PathBuf {
    inbox_root(data_dir).join("last_digest_end.utc")
}

pub fn load_last_digest_end(data_dir: impl AsRef<Path>) -> Option<DateTime<Utc>> {
    let path = last_digest_path(data_dir);
    let text = std::fs::read_to_string(path).ok()?;
    parse_sqlite(text.trim()).ok()
}

pub fn save_last_digest_end(data_dir: impl AsRef<Path>, end: DateTime<Utc>) -> std::io::Result<()> {
    let path = last_digest_path(&data_dir);
    if let Some(parent) = path.parent() {
        std::fs::create_dir_all(parent)?;
    }
    std::fs::write(path, end.format(SQLITE_FORMAT).to_string())
}

/// 跑一輪：若到期則觸發 digest body；並依設定裁切 raw／summary。
pub fn tick_inbox(
    inbox_cfg: &InboxConfig,
    scheduler: &SchedulerConfig,
    data_dir: impl AsRef<Path>,
    now: DateTime<Utc>,
    mut on_digest: impl FnMut(),
) -> DigestOutcome {
    let data_dir = data_dir.as_ref();
    let session = session_file_path(data_dir);
    if !inbox_active(inbox_cfg, &session) {
        return DigestOutcome::SkippedInactive;
    }

    let last = load_last_digest_end(data_dir);
    if let Ok(Some(window)) =
        due_digest_window(now, &scheduler.timezone, &inbox_cfg.digest_times, last)
    {
        let outcome = run_digest(inbox_cfg, &session, &mut on_digest);
        if outcome == DigestOutcome::Ran {
            let _ = save_last_digest_end(data_dir, window.period_end);
        }
        run_retention(inbox_cfg, data_dir, now);
        return outcome;
    }

    run_retention(inbox_cfg, data_dir, now);
    DigestOutcome::SkippedInactive
}

fn run_retention(inbox_cfg: &InboxConfig, data_dir: &Path, now: DateTime<Utc>) {
    let root = inbox_root(data_dir);
    let chats = root.join("chats");
    if chats.is_dir() {
        let raw_cut = now - chrono::Duration::days(inbox_cfg.raw_retention_days as i64);
        let processed_cut =
            now - chrono::Duration::days(inbox_cfg.processed_retention_days as i64);
        if let Ok(entries) = std::fs::read_dir(&chats) {
            for ent in entries.flatten() {
                let path = ent.path();
                if path.extension().and_then(|e| e.to_str()) == Some("jsonl") {
                    let _ = prune_jsonl_file(&path, raw_cut, processed_cut);
                }
            }
        }
    }
    let summary_cut = std::time::SystemTime::now()
        - Duration::from_secs(u64::from(inbox_cfg.summary_retention_days) * 24 * 3600);
    let _ = prune_summaries(root, summary_cut);
}

/// 每 `poll` 秒讀設定並 tick（供 `App::run` 掛載）。
pub async fn run_forever(
    store: Arc<Store>,
    data_dir: PathBuf,
    poll: Duration,
) {
    loop {
        match crate::db::settings::load(store.pool()).await {
            Ok(crate::db::settings::LoadOutcome::Loaded(cfg)) => {
                let _ = tick_inbox(
                    &cfg.inbox,
                    &cfg.scheduler,
                    &data_dir,
                    Utc::now(),
                    || {
                        tracing::info!("inbox digest 到期（管線 body 由後續接線填實）");
                    },
                );
            }
            _ => {
                // 無設定列：不跑 inbox。
            }
        }
        tokio::time::sleep(poll).await;
    }
}

/// 測試輔助：確認無 session 時 tick 不寫 last_digest。
#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::{InboxConfig, SchedulerConfig};

    use chrono::TimeZone;

    #[test]
    fn no_session_tick_is_noop() {
        let dir = std::env::temp_dir().join(format!("tb-irt-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let mut ran = false;
        let outcome = tick_inbox(
            &InboxConfig::default(),
            &SchedulerConfig::default(),
            &dir,
            Utc::now(),
            || ran = true,
        );
        assert_eq!(outcome, DigestOutcome::SkippedInactive);
        assert!(!ran);
        assert!(!last_digest_path(&dir).exists());
    }

    #[test]
    fn active_session_at_slot_runs_and_persists() {
        let dir = std::env::temp_dir().join(format!("tb-irt2-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let session = session_file_path(&dir);
        crate::inbox::gate::write_session_file_for_tests(&session);
        let cfg = InboxConfig {
            user_client_configured: true,
            digest_times: vec!["12:30".into(), "20:00".into()],
            ..InboxConfig::default()
        };
        let sched = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let now = chrono_tz::Asia::Taipei
            .with_ymd_and_hms(2026, 9, 5, 12, 30, 0)
            .single()
            .unwrap()
            .with_timezone(&Utc);
        let mut ran = false;
        let outcome = tick_inbox(&cfg, &sched, &dir, now, || ran = true);
        assert_eq!(outcome, DigestOutcome::Ran);
        assert!(ran);
        assert!(load_last_digest_end(&dir).is_some());
        // 同一 slot 再 tick 不重複跑。
        ran = false;
        let again = tick_inbox(&cfg, &sched, &dir, now, || ran = true);
        assert!(!ran);
        assert_eq!(again, DigestOutcome::SkippedInactive);
    }
}
