//! Inbox 背景循環：digest 時刻觸發、保留裁切；無 session 時整段為 no-op。

use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::time::Duration;

use chrono::{DateTime, Utc};
use sqlx::SqlitePool;

use crate::config::{InboxConfig, SchedulerConfig};
use crate::db::store::Store;
use crate::inbox::candidate_store;
use crate::inbox::classifier::AcpRequestClassifier;
use crate::inbox::digest::{DigestOutcome, run_digest};
use crate::inbox::gate::{inbox_active, session_file_path};
use crate::inbox::names::{NameCache, ReceiveHubTitleResolver};
use crate::inbox::pipeline::{ConfirmEntry, ConfirmList, DigestPipelineDeps, run_digest_pipeline};
use crate::inbox::schedule::{
    DigestWindow, DueDigestError, due_digest_window, force_digest_window,
};
use crate::inbox::store::prune_jsonl_file;
use crate::inbox::summary::prune_summaries;
use crate::schedules::{SQLITE_FORMAT, parse_sqlite};
use crate::telegram_user::ReceiveHub;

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
    mut on_digest: impl FnMut(&DigestWindow) -> DigestOutcome,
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
        let outcome = run_digest(inbox_cfg, &session, || on_digest(&window));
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
        let processed_cut = now - chrono::Duration::days(inbox_cfg.processed_retention_days as i64);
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

/// 送出確認清單的回呼。
pub type SendConfirmFn = Arc<dyn Fn(&ConfirmList) -> Result<(), String> + Send + Sync>;

/// 分析失敗通知回呼。
pub type NotifyFailureFn = Arc<dyn Fn(&str) -> Result<(), String> + Send + Sync>;

/// `run_forever` 執行 digest 本體所需的生產依賴；由 `main.rs` 在啟動時組出。
#[derive(Clone)]
pub struct DigestRuntimeDeps {
    pub receive_hub: Arc<ReceiveHub>,
    /// 分類用 agent 名稱（DB `agents` 表既有列）。每次判定都開全新 ephemeral
    /// session（見 `AcpRequestClassifier`），不共用 `SessionRegistry` 的日常 session，
    /// 即使沿用同一個 agent 設定。
    pub classifier_agent_name: String,
    pub classifier_cwd: String,
    /// 有候選時送出確認清單；失敗只記 log，不中止 digest 迴圈。
    pub send_confirm: SendConfirmFn,
    /// 分析失敗時通知主場。
    pub notify_failure: NotifyFailureFn,
    /// 與 MCP `inbox_digest_run` 共用，序列化排程 tick 與強制執行，避免雙寫 summary／雙送確認。
    pub lock: Arc<tokio::sync::Mutex<()>>,
    /// 主動建議執行器；在 Digest lock 釋放後獨立執行，固定每 10 分鐘 tick。
    pub advice_runner: Option<Arc<crate::inbox::advice::AdviceRunner>>,
}

/// Advice 固定背景 tick 間隔（10 分鐘）。
pub const ADVICE_TICK_INTERVAL_SECS: i64 = 600;

/// 將確認清單中的候選項目逐筆寫入 inbox_candidates。
fn persist_confirm_candidates(pool: &SqlitePool, entries: &[ConfirmEntry]) {
    let pool = pool.clone();
    let entries = entries.to_vec();
    tokio::task::block_in_place(|| {
        tokio::runtime::Handle::current().block_on(async {
            for entry in &entries {
                let thread_key = entry.thread_id.as_deref().unwrap_or("");
                let cand = candidate_store::NewCandidate {
                    chat_id: entry.chat_id,
                    thread_key,
                    message_id: entry.message_id,
                    label: &entry.label,
                    chat_title: entry.chat_title.as_deref(),
                    thread_title: entry.thread_title.as_deref(),
                    message_date: entry.message_date.as_deref(),
                    text: &entry.raw_text,
                };
                if let Err(err) = candidate_store::upsert_candidate(&pool, &cand).await {
                    tracing::warn!(
                        error = %err,
                        chat_id = entry.chat_id,
                        message_id = entry.message_id,
                        "寫入 inbox_candidates 失敗"
                    );
                }
            }
        })
    });
}

/// 檢查並執行單輪 runtime tick（含 digest 與 advice）。
///
/// Digest 執行時持有 `deps.lock`；完成後釋放鎖。
/// Advice 在 digest lock 釋放後執行，固定每 10 分鐘 tick 一次，
/// 其執行完全獨立於 Digest 的啟用、跳過、失敗或視窗推進。
pub async fn tick_runtime_once(
    store: &Store,
    data_dir: &Path,
    deps: &DigestRuntimeDeps,
    name_cache: &mut NameCache,
    last_advice_tick: &mut Option<DateTime<Utc>>,
    now: DateTime<Utc>,
) -> Result<(), String> {
    let cfg = match crate::db::settings::load(store.pool()).await {
        Ok(crate::db::settings::LoadOutcome::Loaded(cfg)) => cfg,
        Ok(crate::db::settings::LoadOutcome::Empty) => return Ok(()),
        Ok(crate::db::settings::LoadOutcome::Invalid(err)) => {
            return Err(format!("設定無效：{err}"));
        }
        Err(e) => return Err(format!("載入設定失敗：{e}")),
    };

    let inbox_root_path = inbox_root(data_dir);
    let mut classifier = AcpRequestClassifier::new(
        store.pool().clone(),
        deps.classifier_agent_name.clone(),
        deps.classifier_cwd.clone(),
    );
    let mut resolver = ReceiveHubTitleResolver::new(deps.receive_hub.clone());
    let scheduler_cfg = cfg.scheduler.clone();

    // 1. Digest tick (持有 lock)
    {
        let _guard = deps.lock.lock().await;
        let surfaced =
            match crate::inbox::advice_store::list_surfaced_source_keys(store.pool()).await {
                Ok(keys) => keys,
                Err(err) => {
                    tracing::error!(error = %err, "讀取已呈現來源失敗");
                    std::collections::HashSet::new()
                }
            };
        let _ = tick_inbox(&cfg.inbox, &scheduler_cfg, data_dir, now, |window| {
            run_digest_pipeline(
                &inbox_root_path,
                window,
                &scheduler_cfg,
                DigestPipelineDeps {
                    classifier: &mut classifier,
                    resolver: &mut resolver,
                    name_cache,
                    surfaced_sources: &surfaced,
                    notify_failure: &mut |msg| {
                        if let Err(err) = (deps.notify_failure)(msg) {
                            tracing::error!(error = %err, "inbox digest 失敗通知送不出去");
                        }
                    },
                    send_confirm: &mut |list: &ConfirmList| match (deps.send_confirm)(list) {
                        Ok(()) => persist_confirm_candidates(store.pool(), &list.entries),
                        Err(err) => {
                            tracing::error!(error = %err, "inbox 確認清單送不出去");
                        }
                    },
                },
            )
        });
    }

    // 2. Advice tick：在 digest lock 釋放後執行，固定每 10 分鐘 tick
    if let Some(advice_runner) = deps.advice_runner.as_ref() {
        let should_tick = match last_advice_tick {
            None => true,
            Some(last) => (now - *last).num_seconds() >= ADVICE_TICK_INTERVAL_SECS,
        };
        if should_tick {
            *last_advice_tick = Some(now);
            if let Err(err) = advice_runner.tick(now, &cfg).await {
                tracing::error!(error = %err, "inbox advice tick 執行失敗");
            }
        }
    }

    Ok(())
}

/// 每 `poll` 秒讀設定並 tick（供 `App::run` 掛載）。到期時執行完整 digest 管線
/// （讀視窗→補名→分析→summary→確認），不再只是打一行 log。
pub async fn run_forever(
    store: Arc<Store>,
    data_dir: PathBuf,
    poll: Duration,
    deps: DigestRuntimeDeps,
) {
    if let Err(err) = migrate_legacy_inbox_if_needed(&data_dir) {
        tracing::error!(error = %err, "inbox 舊目錄遷移失敗，改用新根繼續");
    }
    let mut name_cache = NameCache::default();
    let mut last_advice_tick: Option<DateTime<Utc>> = None;
    loop {
        if let Err(err) = tick_runtime_once(
            &store,
            &data_dir,
            &deps,
            &mut name_cache,
            &mut last_advice_tick,
            Utc::now(),
        )
        .await
        {
            tracing::error!(error = %err, "inbox runtime tick 失敗");
        }
        tokio::time::sleep(poll).await;
    }
}

/// 強制執行一輪 digest 的核心邏輯：無 session 回 `SkippedInactive`；否則算出強制
/// 視窗並呼叫與 [`run_forever`] 相同的 `run_digest_pipeline`，成功才推進
/// `last_digest_end`。抽成獨立函式讓 `deps` 可注入假分類器／resolver 測試，不必
/// 經過生產用 `AcpRequestClassifier`（需要真實 agent／模型呼叫）。
fn run_forced_digest(
    inbox_cfg: &InboxConfig,
    scheduler: &SchedulerConfig,
    data_dir: &Path,
    now: DateTime<Utc>,
    deps: DigestPipelineDeps,
) -> Result<(DigestOutcome, Option<DigestWindow>), DueDigestError> {
    let session = session_file_path(data_dir);
    if !inbox_active(inbox_cfg, &session) {
        return Ok((DigestOutcome::SkippedInactive, None));
    }

    let last = load_last_digest_end(data_dir);
    let window = force_digest_window(now, &scheduler.timezone, &inbox_cfg.digest_times, last)?;

    let inbox_root_path = inbox_root(data_dir);
    let outcome = run_digest_pipeline(&inbox_root_path, &window, scheduler, deps);
    if outcome == DigestOutcome::Ran {
        let _ = save_last_digest_end(data_dir, window.period_end);
    }
    Ok((outcome, Some(window)))
}

/// MCP `inbox_digest_run` 用：立即跑一輪 digest，走與 [`run_forever`] 相同的
/// `run_digest_pipeline`；用 `deps.lock` 與排程 tick 序列化。
pub struct InboxDigestRunner {
    store: Arc<Store>,
    data_dir: PathBuf,
    deps: DigestRuntimeDeps,
}

impl InboxDigestRunner {
    pub fn new(store: Arc<Store>, data_dir: PathBuf, deps: DigestRuntimeDeps) -> Self {
        Self {
            store,
            data_dir,
            deps,
        }
    }

    /// 回傳精簡結果文字：`Ran period_id=...`／`AnalysisFailed period_id=...`／
    /// 說明無 session、未設定或視窗建立失敗的原因。
    pub async fn run_now(&self) -> String {
        let _guard = self.deps.lock.lock().await;

        let cfg = match crate::db::settings::load(self.store.pool()).await {
            Ok(crate::db::settings::LoadOutcome::Loaded(cfg)) => cfg,
            Ok(crate::db::settings::LoadOutcome::Empty) => {
                return "Inbox digest 尚未設定：請先在設定頁完成首次儲存。".to_string();
            }
            Ok(crate::db::settings::LoadOutcome::Invalid(msg)) => {
                return format!("錯誤：設定無法讀取：{msg}");
            }
            Err(err) => return format!("錯誤：{err}"),
        };

        let mut classifier = AcpRequestClassifier::new(
            self.store.pool().clone(),
            self.deps.classifier_agent_name.clone(),
            self.deps.classifier_cwd.clone(),
        );
        let mut resolver = ReceiveHubTitleResolver::new(self.deps.receive_hub.clone());
        let mut name_cache = NameCache::default();

        let surfaced =
            match crate::inbox::advice_store::list_surfaced_source_keys(self.store.pool()).await {
                Ok(keys) => keys,
                Err(err) => {
                    tracing::error!(error = %err, "讀取已呈現來源失敗");
                    std::collections::HashSet::new()
                }
            };
        let result = run_forced_digest(
            &cfg.inbox,
            &cfg.scheduler,
            &self.data_dir,
            Utc::now(),
            DigestPipelineDeps {
                classifier: &mut classifier,
                resolver: &mut resolver,
                name_cache: &mut name_cache,
                surfaced_sources: &surfaced,
                notify_failure: &mut |msg| {
                    if let Err(err) = (self.deps.notify_failure)(msg) {
                        tracing::error!(error = %err, "inbox digest 失敗通知送不出去");
                    }
                },
                send_confirm: &mut |list: &ConfirmList| match (self.deps.send_confirm)(list) {
                    Ok(()) => persist_confirm_candidates(self.store.pool(), &list.entries),
                    Err(err) => {
                        tracing::error!(error = %err, "inbox 確認清單送不出去");
                    }
                },
            },
        );

        match result {
            Ok((DigestOutcome::Ran, Some(window))) => format!("Ran period_id={}", window.period_id),
            Ok((DigestOutcome::AnalysisFailed, Some(window))) => {
                format!("AnalysisFailed period_id={}", window.period_id)
            }
            Ok((DigestOutcome::SkippedInactive, _)) | Ok((_, None)) => {
                "Inbox digest 已跳過：無有效 user-client session 或未啟用。".to_string()
            }
            Err(err) => format!("錯誤：強制視窗建立失敗：{err:?}"),
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::{InboxConfig, SchedulerConfig};
    use crate::inbox::pipeline::empty_surfaced_sources;
    use crate::inbox::record::{Direction, InboxRecord};
    use crate::inbox::store::{append_record, chat_jsonl_path};
    use crate::inbox::summary::{SummaryInput, write_summary};

    use chrono::TimeZone;

    #[test]
    fn inbox_root_resolves_under_dot_brain() {
        let data_dir = PathBuf::from("/tmp/tb-data");
        assert_eq!(inbox_root(&data_dir), data_dir.join(".brain").join("inbox"));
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
            |_window| {
                ran = true;
                DigestOutcome::Ran
            },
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
        let outcome = tick_inbox(&cfg, &sched, &dir, now, |_window| {
            ran = true;
            DigestOutcome::Ran
        });
        assert_eq!(outcome, DigestOutcome::Ran);
        assert!(ran);
        assert!(load_last_digest_end(&dir).is_some());
        assert!(
            last_digest_path(&dir).starts_with(dir.join(".brain").join("inbox")),
            "last_digest 應在 .brain/inbox 下"
        );
        // 同一 slot 再 tick 不重複跑。
        ran = false;
        let again = tick_inbox(&cfg, &sched, &dir, now, |_window| {
            ran = true;
            DigestOutcome::Ran
        });
        assert!(!ran);
        assert_eq!(again, DigestOutcome::SkippedInactive);
    }

    #[test]
    fn analysis_failed_does_not_advance_last_digest_end() {
        let dir = std::env::temp_dir().join(format!("tb-irt3-{}", uuid::Uuid::new_v4()));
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
        let outcome = tick_inbox(&cfg, &sched, &dir, now, |_window| {
            DigestOutcome::AnalysisFailed
        });
        assert_eq!(outcome, DigestOutcome::AnalysisFailed);
        assert!(
            load_last_digest_end(&dir).is_none(),
            "AnalysisFailed 不應推進 last_digest_end"
        );

        // 同一視窗仍應在下次 tick 重試（last_digest_end 未推進）。
        let retry = tick_inbox(&cfg, &sched, &dir, now, |_window| DigestOutcome::Ran);
        assert_eq!(retry, DigestOutcome::Ran);
        assert!(load_last_digest_end(&dir).is_some());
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

    struct AlwaysTask;
    impl crate::inbox::candidates::RequestClassifier for AlwaysTask {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Ok(true)
        }
    }

    struct FailingClassifier;
    impl crate::inbox::candidates::RequestClassifier for FailingClassifier {
        fn is_request_or_task(&mut self, _record: &InboxRecord) -> Result<bool, String> {
            Err("model down".into())
        }
    }

    struct NoopResolver;
    impl crate::inbox::names::TitleResolver for NoopResolver {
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

    fn record_at(dir: &Path, window: &DigestWindow) {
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
        append_record(dir, &rec).unwrap();
    }

    #[test]
    fn forced_digest_no_session_is_skipped_and_leaves_last_end_untouched() {
        let dir = std::env::temp_dir().join(format!("tb-force-noop-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let cfg = InboxConfig {
            user_client_configured: true,
            digest_times: vec!["12:30".into(), "20:00".into()],
            ..InboxConfig::default()
        };
        let sched = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };
        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let (outcome, window) = run_forced_digest(
            &cfg,
            &sched,
            &dir,
            Utc::now(),
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |_| {},
                send_confirm: &mut |_| {},
            },
        )
        .unwrap();
        assert_eq!(outcome, DigestOutcome::SkippedInactive);
        assert!(window.is_none());
        assert!(load_last_digest_end(&dir).is_none());
    }

    #[test]
    fn forced_digest_runs_outside_configured_clock_time_and_advances_last_end() {
        let dir = std::env::temp_dir().join(format!("tb-force-ran-{}", uuid::Uuid::new_v4()));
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
        // 14:00 台北：不是設定的 digest_times 時刻。
        let now = chrono_tz::Asia::Taipei
            .with_ymd_and_hms(2026, 9, 5, 14, 0, 0)
            .single()
            .unwrap()
            .with_timezone(&Utc);
        let window_probe = DigestWindow {
            period_start: now - chrono::Duration::hours(2),
            period_end: now,
            period_id: String::new(),
        };
        record_at(&inbox_root(&dir), &window_probe);

        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let mut confirms = 0;
        let (outcome, window) = run_forced_digest(
            &cfg,
            &sched,
            &dir,
            now,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |_| {},
                send_confirm: &mut |_| confirms += 1,
            },
        )
        .unwrap();
        assert_eq!(outcome, DigestOutcome::Ran);
        let window = window.expect("Ran 應附帶視窗");
        assert_eq!(window.period_end, now);
        assert_eq!(
            confirms, 1,
            "候選存在時應送一次確認清單，證明走同一條 pipeline"
        );
        assert_eq!(load_last_digest_end(&dir), Some(now));
    }

    #[test]
    fn forced_digest_analysis_failed_does_not_advance_last_end() {
        let dir = std::env::temp_dir().join(format!("tb-force-fail-{}", uuid::Uuid::new_v4()));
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
            .with_ymd_and_hms(2026, 9, 5, 14, 0, 0)
            .single()
            .unwrap()
            .with_timezone(&Utc);
        let window_probe = DigestWindow {
            period_start: now - chrono::Duration::hours(2),
            period_end: now,
            period_id: String::new(),
        };
        record_at(&inbox_root(&dir), &window_probe);

        let mut clf = FailingClassifier;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let (outcome, _) = run_forced_digest(
            &cfg,
            &sched,
            &dir,
            now,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |_| {},
                send_confirm: &mut |_| {},
            },
        )
        .unwrap();
        assert_eq!(outcome, DigestOutcome::AnalysisFailed);
        assert!(
            load_last_digest_end(&dir).is_none(),
            "AnalysisFailed 不應推進 last_digest_end"
        );
    }

    struct RuntimeTestAnalyzer {
        response: String,
    }

    #[async_trait::async_trait]
    impl crate::inbox::advice::AdviceAnalyzer for RuntimeTestAnalyzer {
        async fn analyze(
            &self,
            _snapshot: &str,
            _open: &[crate::inbox::advice_store::OpenSuggestion],
        ) -> Result<String, String> {
            Ok(self.response.clone())
        }
    }

    struct RuntimeTestDeliverer {
        delivered_msg_id: i64,
        calls: Arc<std::sync::atomic::AtomicUsize>,
    }

    #[async_trait::async_trait]
    impl crate::inbox::advice::AdviceDeliverer for RuntimeTestDeliverer {
        async fn deliver_advice(
            &self,
            _batch: &crate::inbox::advice_store::AdviceBatchRecord,
            _suggestion: &crate::inbox::advice::AdviceAnalysisResult,
        ) -> crate::inbox::advice::DeliveryOutcome {
            self.calls.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
            crate::inbox::advice::DeliveryOutcome::Delivered(self.delivered_msg_id)
        }
    }

    #[tokio::test]
    async fn advice_runtime_independent_of_digest() {
        use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
        let dir = std::env::temp_dir().join(format!("tb-rt-indep-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        crate::inbox::gate::write_session_file_for_tests(crate::inbox::gate::session_file_path(
            &dir,
        ));
        let db_path = dir.join("test.db");
        let store = Arc::new(Store::connect(&db_path).await.unwrap());

        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.chat.home_thread_id = Some(888);
        config.inbox.advice_enabled = true;
        config.inbox.user_client_configured = true;
        config.inbox.digest_times = vec!["12:30".into()];
        config.inbox.dm_whitelist = vec![crate::config::InboxWhitelistEntry {
            chat_id: 1001,
            label: Some("User".into()),
        }];
        crate::db::settings::save(store.pool(), &config, Some(("127.0.0.1", config.mcp.port)))
            .await
            .unwrap();

        let now = DateTime::parse_from_rfc3339("2026-11-05T02:00:00Z")
            .unwrap()
            .with_timezone(&Utc);

        let root = inbox_root(&dir);
        let rec = InboxRecord {
            message_id: 10,
            chat_id: 1001,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: (now - chrono::Duration::minutes(5)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("Can you help clarify project scope?".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        let deliver_calls = Arc::new(std::sync::atomic::AtomicUsize::new(0));
        let analyzer = Arc::new(RuntimeTestAnalyzer {
            response: serde_json::json!({
                "decision": "suggest",
                "summary": "Project scope clarification",
                "facts": ["Client asked about scope"],
                "questions": ["Which milestone?"],
                "next_step": "Reply to client",
                "reply_draft": "We can cover milestone 1 first."
            })
            .to_string(),
        });
        let deliverer = Arc::new(RuntimeTestDeliverer {
            delivered_msg_id: 777111,
            calls: deliver_calls.clone(),
        });
        let runner = Arc::new(crate::inbox::advice::AdviceRunner::new(
            root.clone(),
            store.pool().clone(),
            analyzer,
            deliverer,
        ));

        let lock = Arc::new(tokio::sync::Mutex::new(()));
        let deps = DigestRuntimeDeps {
            receive_hub: Arc::new(crate::telegram_user::ReceiveHub::new()),
            classifier_agent_name: "test".into(),
            classifier_cwd: ".".into(),
            send_confirm: Arc::new(|_| Ok(())),
            notify_failure: Arc::new(|_| Ok(())),
            lock: lock.clone(),
            advice_runner: Some(runner),
        };

        let mut name_cache = NameCache::default();
        let mut last_advice_tick: Option<DateTime<Utc>> = None;

        tick_runtime_once(
            &store,
            &dir,
            &deps,
            &mut name_cache,
            &mut last_advice_tick,
            now,
        )
        .await
        .unwrap();

        assert!(
            load_last_digest_end(&dir).is_none(),
            "Digest last_digest_end 不應被推進"
        );
        assert!(
            lock.try_lock().is_ok(),
            "Digest lock 應在 advice 執行後維持已釋放狀態"
        );
        assert_eq!(
            deliver_calls.load(std::sync::atomic::Ordering::SeqCst),
            1,
            "Advice 應獨立送達一則建議"
        );

        tick_runtime_once(
            &store,
            &dir,
            &deps,
            &mut name_cache,
            &mut last_advice_tick,
            now + chrono::Duration::minutes(5),
        )
        .await
        .unwrap();
        assert_eq!(
            deliver_calls.load(std::sync::atomic::Ordering::SeqCst),
            1,
            "10 分鐘內不重複執行 Advice"
        );
    }

    #[tokio::test]
    async fn advice_sent_state_tracks_message_id() {
        use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
        let dir = std::env::temp_dir().join(format!("tb-rt-sent-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        crate::inbox::gate::write_session_file_for_tests(crate::inbox::gate::session_file_path(
            &dir,
        ));
        let db_path = dir.join("test.db");
        let store = Arc::new(Store::connect(&db_path).await.unwrap());

        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.chat.home_thread_id = Some(888);
        config.inbox.advice_enabled = true;
        config.inbox.user_client_configured = true;
        config.inbox.dm_whitelist = vec![crate::config::InboxWhitelistEntry {
            chat_id: 1002,
            label: Some("Client".into()),
        }];
        crate::db::settings::save(store.pool(), &config, Some(("127.0.0.1", config.mcp.port)))
            .await
            .unwrap();

        let root = inbox_root(&dir);
        let rec = InboxRecord {
            message_id: 25,
            chat_id: 1002,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: Utc::now().to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("Need feedback on proposal".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        let analyzer = Arc::new(RuntimeTestAnalyzer {
            response: serde_json::json!({
                "decision": "suggest",
                "summary": "Proposal feedback",
                "facts": ["Client requested feedback"],
                "questions": ["Is budget finalized?"],
                "next_step": "Send proposal notes",
                "reply_draft": "Reviewing now."
            })
            .to_string(),
        });
        let deliverer = Arc::new(RuntimeTestDeliverer {
            delivered_msg_id: 888999,
            calls: Arc::new(std::sync::atomic::AtomicUsize::new(0)),
        });
        let runner = Arc::new(crate::inbox::advice::AdviceRunner::new(
            root.clone(),
            store.pool().clone(),
            analyzer,
            deliverer,
        ));

        let now = Utc::now();
        let count = runner.tick(now, &config).await.unwrap();
        assert_eq!(count, 1);

        let delivered = crate::inbox::advice_store::find_advice_by_delivery(
            store.pool(),
            -100,
            Some(888),
            888999,
        )
        .await
        .unwrap()
        .expect("應能依 delivered_message_id 查到已送達批次");

        assert_eq!(delivered.sent_message_id, Some(888999));
        assert_eq!(
            delivered.status,
            crate::inbox::advice_store::AdviceBatchStatus::Sent
        );
        assert!(delivered.last_error.is_none());
    }

    #[tokio::test(flavor = "multi_thread", worker_threads = 2)]
    async fn runtime_digest_persists_candidates_on_success_and_send_failure_skips() {
        use crate::db::store::Store;
        use crate::inbox::candidate_store::{CandidateStatus, get_candidate_by_key};
        use crate::inbox::record::Direction;
        use crate::inbox::store::append_record;

        let dir = std::env::temp_dir().join(format!("tb-rt-cand-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("test.db");
        let store = Arc::new(Store::connect(&db_path).await.unwrap());

        let window = DigestWindow {
            period_start: Utc::now() - chrono::Duration::hours(2),
            period_end: Utc::now(),
            period_id: "20260905-1230-1430".into(),
        };

        let long_body = "請求處理報告事項：".to_string() + &"續".repeat(600);
        let rec = InboxRecord {
            message_id: 9001,
            chat_id: -100123,
            thread_id: Some("topic9".into()),
            direction: Direction::In,
            from: Some("用戶甲".into()),
            date: (window.period_start + chrono::Duration::hours(1)).to_rfc3339(),
            chat_title: Some("工作群組".into()),
            thread_title: Some("功能討論".into()),
            text: Some(long_body),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(inbox_root(&dir), &rec).unwrap();

        let sched = SchedulerConfig {
            timezone: "Asia/Taipei".into(),
            ..SchedulerConfig::default()
        };

        // 1. send_confirm 失敗時：不應寫入任何候選
        let mut clf = AlwaysTask;
        let mut resolver = NoopResolver;
        let mut cache = NameCache::default();
        let failing_send_confirm: SendConfirmFn = Arc::new(|_| Err("網路斷線".into()));

        run_digest_pipeline(
            inbox_root(&dir),
            &window,
            &sched,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |_| {},
                send_confirm: &mut |list| match failing_send_confirm(list) {
                    Ok(()) => persist_confirm_candidates(store.pool(), &list.entries),
                    Err(err) => tracing::error!(error = %err, "send failed"),
                },
            },
        );

        let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM inbox_candidates")
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(count, 0, "send_confirm 失敗時不得寫入候選");

        // 2. send_confirm 成功時：候選寫入 inbox_candidates（文字截斷為 500 字）
        let success_send_confirm: SendConfirmFn = Arc::new(|_| Ok(()));

        run_digest_pipeline(
            inbox_root(&dir),
            &window,
            &sched,
            DigestPipelineDeps {
                classifier: &mut clf,
                resolver: &mut resolver,
                name_cache: &mut cache,
                surfaced_sources: empty_surfaced_sources(),
                notify_failure: &mut |_| {},
                send_confirm: &mut |list| match success_send_confirm(list) {
                    Ok(()) => persist_confirm_candidates(store.pool(), &list.entries),
                    Err(err) => tracing::error!(error = %err, "send failed"),
                },
            },
        );

        let cand = get_candidate_by_key(store.pool(), -100123, "topic9", 9001)
            .await
            .unwrap()
            .expect("候選應成功寫入 inbox_candidates");

        assert_eq!(cand.status, CandidateStatus::Pending);
        assert_eq!(cand.chat_title.as_deref(), Some("工作群組"));
        assert_eq!(cand.thread_title.as_deref(), Some("功能討論"));
        assert_eq!(cand.text.chars().count(), 500);
        assert!(!cand.label.is_empty());
    }
}
