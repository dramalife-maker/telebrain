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

/// `<data_dir>/.brain/inbox`：JSONL、summary、last_digest 狀態。
pub fn inbox_root(data_dir: impl AsRef<Path>) -> PathBuf {
    data_dir.as_ref().join(".brain").join("inbox")
}

/// 舊版根目錄 `<data_dir>/inbox`。
pub fn legacy_inbox_root(data_dir: impl AsRef<Path>) -> PathBuf {
    data_dir.as_ref().join("inbox")
}

fn dir_has_any_file(path: &Path) -> bool {
    if path.is_file() {
        return true;
    }
    if !path.is_dir() {
        return false;
    }
    let Ok(entries) = std::fs::read_dir(path) else {
        return false;
    };
    for ent in entries.flatten() {
        let p = ent.path();
        if p.is_file() || dir_has_any_file(&p) {
            return true;
        }
    }
    false
}

fn copy_dir_recursive(src: &Path, dst: &Path) -> std::io::Result<()> {
    std::fs::create_dir_all(dst)?;
    for ent in std::fs::read_dir(src)? {
        let ent = ent?;
        let from = ent.path();
        let to = dst.join(ent.file_name());
        if from.is_dir() {
            copy_dir_recursive(&from, &to)?;
        } else {
            std::fs::copy(&from, &to)?;
        }
    }
    Ok(())
}

/// 舊 `data_dir/inbox` 有內容且新根為空時，一次性搬到 `.brain/inbox`。
/// 新根已有檔案則不覆蓋。
pub fn migrate_legacy_inbox_if_needed(data_dir: impl AsRef<Path>) -> std::io::Result<()> {
    let data_dir = data_dir.as_ref();
    let legacy = legacy_inbox_root(data_dir);
    let new_root = inbox_root(data_dir);
    if !legacy.is_dir() || !dir_has_any_file(&legacy) {
        return Ok(());
    }
    if dir_has_any_file(&new_root) {
        tracing::info!(
            new = %new_root.display(),
            legacy = %legacy.display(),
            "inbox 新根已有資料，跳過舊路徑遷移"
        );
        return Ok(());
    }
    if let Some(parent) = new_root.parent() {
        std::fs::create_dir_all(parent)?;
    }
    if new_root.exists() {
        std::fs::remove_dir_all(&new_root)?;
    }
    match std::fs::rename(&legacy, &new_root) {
        Ok(()) => {
            tracing::info!(
                from = %legacy.display(),
                to = %new_root.display(),
                "已遷移 inbox 目錄至 .brain/inbox"
            );
            Ok(())
        }
        Err(rename_err) => {
            tracing::warn!(
                error = %rename_err,
                "inbox rename 失敗，改為複製後刪除舊目錄"
            );
            copy_dir_recursive(&legacy, &new_root)?;
            std::fs::remove_dir_all(&legacy)?;
            tracing::info!(
                from = %legacy.display(),
                to = %new_root.display(),
                "已複製遷移 inbox 目錄至 .brain/inbox"
            );
            Ok(())
        }
    }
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
    if let Err(err) = migrate_legacy_inbox_if_needed(&data_dir) {
        tracing::error!(error = %err, "inbox 舊目錄遷移失敗，改用新根繼續");
    }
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

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::{InboxConfig, SchedulerConfig};
    use crate::inbox::record::{Direction, InboxRecord};
    use crate::inbox::store::{append_record, chat_jsonl_path};
    use crate::inbox::summary::{SummaryInput, write_summary};

    use chrono::TimeZone;

    #[test]
    fn inbox_root_resolves_under_dot_brain() {
        let data_dir = PathBuf::from("/tmp/tb-data");
        assert_eq!(
            inbox_root(&data_dir),
            data_dir.join(".brain").join("inbox")
        );
    }

    #[test]
    fn chat_jsonl_uses_new_root_under_brain() {
        let data_dir = std::env::temp_dir().join(format!("tb-iroot-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&data_dir).unwrap();
        let root = inbox_root(&data_dir);
        let rec = InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: Utc::now().to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("hi".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();
        let path = chat_jsonl_path(&root, 111);
        assert_eq!(
            path,
            data_dir
                .join(".brain")
                .join("inbox")
                .join("chats")
                .join("111.jsonl")
        );
        assert!(path.is_file());
    }

    #[test]
    fn empty_new_root_receives_legacy_tree() {
        let data_dir = std::env::temp_dir().join(format!("tb-mig-ok-{}", uuid::Uuid::new_v4()));
        let legacy = legacy_inbox_root(&data_dir);
        let chats = legacy.join("chats");
        std::fs::create_dir_all(&chats).unwrap();
        let legacy_file = chats.join("1.jsonl");
        std::fs::write(&legacy_file, b"{}\n").unwrap();

        migrate_legacy_inbox_if_needed(&data_dir).unwrap();

        let moved = inbox_root(&data_dir).join("chats").join("1.jsonl");
        assert!(moved.is_file(), "應搬到 .brain/inbox：{}", moved.display());
        assert!(!legacy_file.exists(), "舊檔應已搬走");
    }

    #[test]
    fn populated_new_root_is_left_alone() {
        let data_dir = std::env::temp_dir().join(format!("tb-mig-skip-{}", uuid::Uuid::new_v4()));
        let new_root = inbox_root(&data_dir);
        std::fs::create_dir_all(new_root.join("chats")).unwrap();
        let keep = new_root.join("chats").join("keep.jsonl");
        std::fs::write(&keep, b"keep\n").unwrap();

        let legacy = legacy_inbox_root(&data_dir);
        std::fs::create_dir_all(legacy.join("chats")).unwrap();
        std::fs::write(legacy.join("chats").join("old.jsonl"), b"old\n").unwrap();

        migrate_legacy_inbox_if_needed(&data_dir).unwrap();

        assert_eq!(std::fs::read_to_string(&keep).unwrap(), "keep\n");
        assert!(
            legacy.join("chats").join("old.jsonl").is_file(),
            "新根已有資料時不應搬走舊樹"
        );
        assert!(!new_root.join("chats").join("old.jsonl").exists());
    }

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
        assert!(
            last_digest_path(&dir).starts_with(dir.join(".brain").join("inbox")),
            "last_digest 應在 .brain/inbox 下"
        );
        // 同一 slot 再 tick 不重複跑。
        ran = false;
        let again = tick_inbox(&cfg, &sched, &dir, now, || ran = true);
        assert!(!ran);
        assert_eq!(again, DigestOutcome::SkippedInactive);
    }

    #[test]
    fn summary_file_created_under_brain_inbox_root() {
        let data_dir = std::env::temp_dir().join(format!("tb-sum-root-{}", uuid::Uuid::new_v4()));
        let root = inbox_root(&data_dir);
        let input = SummaryInput {
            chat_id: 111,
            chat_title: "客戶群".into(),
            thread_id: None,
            thread_title: "—".into(),
            period_start: "2026-09-05T12:30:00+08:00".into(),
            period_end: "2026-09-05T20:00:00+08:00".into(),
            timezone: "Asia/Taipei".into(),
            generated_at: "2026-09-05T20:00:01+08:00".into(),
            period_id: "20260905-1230-2000".into(),
            overview: "x".into(),
            pending_lines: vec![],
            other_lines: vec![],
        };
        let path = write_summary(&root, &input).unwrap();
        assert_eq!(
            path,
            data_dir
                .join(".brain")
                .join("inbox")
                .join("summaries")
                .join("111")
                .join("_")
                .join("20260905-1230-2000.md")
        );
        assert!(path.is_file());
    }
}
