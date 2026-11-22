//! 心跳：定時喚醒主對話的 agent，依 brain workdir 根目錄的 `HEARTBEAT.md`
//! 清單行動；回覆 `HEARTBEAT_OK` 時不送訊息。

use std::path::PathBuf;
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use chrono::{DateTime, Utc};
use sqlx::SqlitePool;

use crate::config::{ActiveHours, HeartbeatConfig};
use crate::db::settings::{LoadOutcome, load};

pub const HEARTBEAT_FILE: &str = "HEARTBEAT.md";
pub const HEARTBEAT_TOKEN: &str = "HEARTBEAT_OK";
/// 移除 `HEARTBEAT_OK` 後仍視為靜默的剩餘字元上限（Unicode 字元數）。
pub const SILENT_REMAINDER_MAX_CHARS: usize = 300;

const PROMPT_PREAMBLE: &str = "[heartbeat] 這是定時心跳，不是使用者訊息。嚴格依照下列 HEARTBEAT.md 清單逐項檢查並處理；\
不要推測或重做先前對話中的舊任務。若沒有任何事項需要回報或處理，只回覆 HEARTBEAT_OK。";

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SkipReason {
    Busy,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum HeartbeatOutcome {
    Skipped(SkipReason),
    Silent,
    Delivered,
    Failed,
}

/// 執行一輪心跳的對象（`Brain` 實作）。
#[async_trait]
pub trait HeartbeatRunner: Send + Sync {
    async fn run_heartbeat(&self, text: &str) -> HeartbeatOutcome;
}

/// 一次 tick 的結果。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TickOutcome {
    Disabled,
    OutsideActiveHours,
    EmptyChecklist,
    Ran(HeartbeatOutcome),
}

/// [`Heartbeat::tick_now`] 的結果：含設定／時區無法使用的情況。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TickNowResult {
    Ok(TickOutcome),
    ConfigUnavailable,
    TimezoneInvalid,
}

/// 檔案不存在／只有空白，或每行都是標題、空白行、空的清單項目。
pub fn is_empty_checklist(content: &str) -> bool {
    content.lines().all(|line| {
        let line = line.trim();
        if line.is_empty() || line.starts_with('#') {
            return true;
        }
        let item = line
            .strip_prefix("- ")
            .or_else(|| line.strip_prefix("* "))
            .or_else(|| (line == "-" || line == "*").then_some(""));
        match item {
            Some(rest) => {
                let rest = rest.trim();
                let rest = ["[ ]", "[x]", "[X]"]
                    .iter()
                    .find_map(|m| rest.strip_prefix(m))
                    .unwrap_or(rest);
                rest.trim().is_empty()
            }
            None => false,
        }
    })
}

pub fn build_prompt(checklist: &str) -> String {
    format!("{PROMPT_PREAMBLE}\n\n{checklist}")
}

/// 回覆是否不送出：帶檔案一律送出；含 `HEARTBEAT_OK` 且移除後剩餘 ≤ 300 字元則靜默。
pub fn is_silent_reply(text: &str, has_files: bool) -> bool {
    if has_files {
        return false;
    }
    if !text.contains(HEARTBEAT_TOKEN) {
        return false;
    }
    let remainder = text.replace(HEARTBEAT_TOKEN, "");
    remainder.trim().chars().count() <= SILENT_REMAINDER_MAX_CHARS
}

pub struct Heartbeat {
    runner: Arc<dyn HeartbeatRunner>,
    pool: SqlitePool,
    workdir: PathBuf,
}

impl Heartbeat {
    pub fn new(runner: Arc<dyn HeartbeatRunner>, pool: SqlitePool, workdir: PathBuf) -> Self {
        Self {
            runner,
            pool,
            workdir,
        }
    }

    /// 每次 tick 重讀設定；`interval_minutes` 變動時重建計時器。
    pub async fn run_forever(&self) {
        let mut period = self.current_period().await;
        let mut ticker = new_ticker(period);
        loop {
            ticker.tick().await;
            match self.tick_now().await {
                TickNowResult::Ok(outcome) => tracing::debug!(?outcome, "心跳 tick"),
                TickNowResult::ConfigUnavailable => {
                    tracing::warn!("心跳：讀取設定失敗，略過本次 tick");
                }
                TickNowResult::TimezoneInvalid => {
                    tracing::warn!("心跳：scheduler.timezone 無法解析，略過本次 tick");
                }
            }
            let wanted = self.current_period().await;
            if wanted != period {
                period = wanted;
                ticker = new_ticker(period);
            }
        }
    }

    /// 重讀設定並執行單次 tick（背景計時器與測試觸發路由共用）。
    pub async fn tick_now(&self) -> TickNowResult {
        let Ok(LoadOutcome::Loaded(config)) = load(&self.pool).await else {
            return TickNowResult::ConfigUnavailable;
        };
        match config.scheduler.timezone.parse::<chrono_tz::Tz>() {
            Ok(tz) => TickNowResult::Ok(self.tick(&config.heartbeat, tz, Utc::now()).await),
            Err(_) => TickNowResult::TimezoneInvalid,
        }
    }

    async fn current_period(&self) -> Duration {
        match load(&self.pool).await {
            Ok(LoadOutcome::Loaded(config)) => interval_period(&config.heartbeat),
            _ => interval_period(&HeartbeatConfig::default()),
        }
    }

    /// 單次 tick：依設定、時段、`HEARTBEAT.md` 決定是否呼叫 agent。
    pub async fn tick(
        &self,
        config: &HeartbeatConfig,
        tz: chrono_tz::Tz,
        now: DateTime<Utc>,
    ) -> TickOutcome {
        if !config.enabled {
            return TickOutcome::Disabled;
        }
        if let Some(hours) = config.parsed_active_hours()
            && !within(&hours, tz, now)
        {
            return TickOutcome::OutsideActiveHours;
        }
        let checklist = self.read_checklist().await;
        if is_empty_checklist(&checklist) {
            return TickOutcome::EmptyChecklist;
        }
        TickOutcome::Ran(self.runner.run_heartbeat(&build_prompt(&checklist)).await)
    }

    async fn read_checklist(&self) -> String {
        let path = self.workdir.join(HEARTBEAT_FILE);
        match tokio::fs::read_to_string(&path).await {
            Ok(content) => content,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => String::new(),
            Err(err) => {
                tracing::warn!(?err, path = %path.display(), "心跳：讀取 HEARTBEAT.md 失敗");
                String::new()
            }
        }
    }
}

const NEW_FILE_HEADING: &str = "# Heartbeat";

/// 清單項目文字：以 `- ` 開頭且後面有非空白文字的行；其餘行回傳 `None`。
fn item_text(line: &str) -> Option<&str> {
    let rest = line.trim_start().strip_prefix("- ")?.trim();
    (!rest.is_empty()).then_some(rest)
}

/// `HEARTBEAT.md` 的清單項目，依檔案順序。
pub fn list_items(content: &str) -> Vec<String> {
    content
        .lines()
        .filter_map(item_text)
        .map(str::to_string)
        .collect()
}

/// 前後空白去除、換行壓成單一空白；空字串回 `None`。
pub fn normalize_item(text: &str) -> Option<String> {
    let joined = text.split_whitespace().collect::<Vec<_>>().join(" ");
    (!joined.is_empty()).then_some(joined)
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum AddOutcome {
    Added(String),
    Exists(String),
}

/// 在 `content` 末端追加 `- <text>`；既有項目完全相同則不動。
/// 回傳（新內容，結果）。`content` 為 `None` 表示檔案不存在，新檔含 `# Heartbeat` 標題。
pub fn add_item(content: Option<&str>, text: &str) -> Result<(String, AddOutcome), String> {
    let item = normalize_item(text).ok_or_else(|| "項目內容不能是空的。".to_string())?;
    let existing = content.unwrap_or("");
    if list_items(existing).contains(&item) {
        return Ok((existing.to_string(), AddOutcome::Exists(item)));
    }
    let mut out = match content {
        Some(c) => c.to_string(),
        None => format!("{NEW_FILE_HEADING}\n"),
    };
    if !out.is_empty() && !out.ends_with('\n') {
        out.push('\n');
    }
    out.push_str(&format!("- {item}\n"));
    Ok((out, AddOutcome::Added(item)))
}

/// 刪除 `selector`（1 起算的編號，或與某項目完全相符的文字）指到的那一項。
/// 回傳（新內容，被移除的項目文字）。
pub fn remove_item(content: &str, selector: &str) -> Result<(String, String), String> {
    let selector = selector.trim();
    let items = list_items(content);
    let target = match selector.parse::<usize>() {
        Ok(n) if (1..=items.len()).contains(&n) => n - 1,
        _ => items
            .iter()
            .position(|i| i == selector)
            .ok_or_else(|| format!("找不到清單項目 {selector:?}。"))?,
    };
    let mut seen = 0usize;
    let mut removed = String::new();
    let mut kept: Vec<&str> = Vec::new();
    for line in content.lines() {
        if item_text(line).is_some() {
            if seen == target {
                removed = item_text(line).unwrap_or_default().to_string();
                seen += 1;
                continue;
            }
            seen += 1;
        }
        kept.push(line);
    }
    let mut out = kept.join("\n");
    if !kept.is_empty() {
        out.push('\n');
    }
    Ok((out, removed))
}

/// 讀 `path`；不存在回 `None`。
pub fn read_checklist(path: &std::path::Path) -> std::io::Result<Option<String>> {
    match std::fs::read_to_string(path) {
        Ok(s) => Ok(Some(s)),
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => Ok(None),
        Err(e) => Err(e),
    }
}

/// 寫同目錄暫存檔後 rename 取代 `path`。
pub fn write_checklist(path: &std::path::Path, content: &str) -> std::io::Result<()> {
    let tmp = path.with_extension("md.tmp");
    std::fs::write(&tmp, content)?;
    std::fs::rename(&tmp, path)
}

fn within(hours: &ActiveHours, tz: chrono_tz::Tz, now: DateTime<Utc>) -> bool {
    hours.contains(now.with_timezone(&tz).time())
}

fn interval_period(config: &HeartbeatConfig) -> Duration {
    Duration::from_secs(config.interval_minutes.max(1) * 60)
}

/// 首次 tick 在一個週期之後；錯過的 tick 不補發。
fn new_ticker(period: Duration) -> tokio::time::Interval {
    let mut ticker = tokio::time::interval_at(tokio::time::Instant::now() + period, period);
    ticker.set_missed_tick_behavior(tokio::time::MissedTickBehavior::Skip);
    ticker
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::sync::Mutex;
    use std::sync::atomic::{AtomicUsize, Ordering};

    #[tokio::test]
    async fn 錯過多個週期後只補一次_tick() {
        let period = Duration::from_millis(200);
        let mut ticker = new_ticker(period);
        tokio::time::sleep(period * 3 + Duration::from_millis(50)).await;
        tokio::time::timeout(Duration::from_millis(60), ticker.tick())
            .await
            .expect("錯過的 tick 應立即觸發一次");
        let second = tokio::time::timeout(Duration::from_millis(60), ticker.tick()).await;
        assert!(second.is_err(), "不應連續補發被錯過的 tick");
    }

    #[test]
    fn list_items_依檔案順序編號並略過標題與空項目() {
        let c = "# Heartbeat\n- watch deploys\n\n- \n  <!-- note -->\n- check new PRs\n";
        assert_eq!(list_items(c), vec!["watch deploys", "check new PRs"]);
    }

    #[test]
    fn add_item_輸入正規化表() {
        let (c, o) = add_item(Some("# H\n"), "  check mail  ").unwrap();
        assert_eq!(c, "# H\n- check mail\n");
        assert_eq!(o, AddOutcome::Added("check mail".into()));
        let (c, _) = add_item(Some("# H\n"), "line one\nline two").unwrap();
        assert_eq!(c, "# H\n- line one line two\n");
        assert!(add_item(Some("# H\n"), "   ").is_err());
    }

    #[test]
    fn add_item_重複不加且其他行保留() {
        let src = "# H\n<!-- keep -->\n- watch deploys";
        let (c, o) = add_item(Some(src), "watch deploys").unwrap();
        assert_eq!(c, src);
        assert_eq!(o, AddOutcome::Exists("watch deploys".into()));
        let (c, _) = add_item(Some(src), "check new PRs").unwrap();
        assert_eq!(c, "# H\n<!-- keep -->\n- watch deploys\n- check new PRs\n");
    }

    #[test]
    fn add_item_檔案不存在時建立含標題的新檔() {
        let (c, _) = add_item(None, "watch deploys").unwrap();
        assert_eq!(c, "# Heartbeat\n- watch deploys\n");
    }

    #[test]
    fn remove_item_依編號與依完全相符文字() {
        let src = "# H\n- watch deploys\nnote\n- check new PRs\n";
        let (c, r) = remove_item(src, "1").unwrap();
        assert_eq!(c, "# H\nnote\n- check new PRs\n");
        assert_eq!(r, "watch deploys");
        let (c, r) = remove_item(src, "check new PRs").unwrap();
        assert_eq!(c, "# H\n- watch deploys\nnote\n");
        assert_eq!(r, "check new PRs");
    }

    #[test]
    fn remove_item_找不到回錯誤() {
        let src = "- a\n- b\n";
        assert!(remove_item(src, "5").is_err());
        assert!(remove_item(src, "0").is_err());
        assert!(remove_item(src, "c").is_err());
    }

    #[test]
    fn write_checklist_以_rename_取代並可讀回() {
        let dir = std::env::temp_dir().join(format!("hb-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let p = dir.join("HEARTBEAT.md");
        assert_eq!(read_checklist(&p).unwrap(), None);
        write_checklist(&p, "# H\n- a\n").unwrap();
        assert_eq!(read_checklist(&p).unwrap().as_deref(), Some("# H\n- a\n"));
        assert!(!dir.join("HEARTBEAT.md.tmp").exists());
    }

    #[test]
    fn 空清單判斷表() {
        assert!(is_empty_checklist(""));
        assert!(is_empty_checklist("  \n\n \t\n"));
        assert!(is_empty_checklist("# Heartbeat\n\n- \n- [ ] \n*\n"));
        assert!(!is_empty_checklist("# Heartbeat\n- [ ] check mail\n"));
        assert!(!is_empty_checklist("- check the deploy status"));
        assert!(!is_empty_checklist("just a sentence"));
    }

    #[test]
    fn prompt_含清單全文與_ok_約定() {
        let prompt = build_prompt("- check the deploy status");
        assert!(prompt.contains("- check the deploy status"));
        assert!(prompt.contains(HEARTBEAT_TOKEN));
    }

    #[test]
    fn 靜默門檻表() {
        let pad = |n: usize| "字".repeat(n);
        assert!(is_silent_reply("HEARTBEAT_OK", false));
        assert!(is_silent_reply(
            "HEARTBEAT_OK, nothing pending today",
            false
        ));
        assert!(is_silent_reply(&format!("HEARTBEAT_OK{}", pad(300)), false));
        assert!(!is_silent_reply(
            &format!("HEARTBEAT_OK{}", pad(301)),
            false
        ));
        assert!(!is_silent_reply(&pad(400), false));
        assert!(!is_silent_reply("HEARTBEAT_OK", true));
    }

    struct FakeRunner {
        prompts: Mutex<Vec<String>>,
        calls: AtomicUsize,
    }

    #[async_trait]
    impl HeartbeatRunner for FakeRunner {
        async fn run_heartbeat(&self, text: &str) -> HeartbeatOutcome {
            self.calls.fetch_add(1, Ordering::SeqCst);
            self.prompts.lock().unwrap().push(text.to_string());
            HeartbeatOutcome::Silent
        }
    }

    async fn heartbeat_with(checklist: Option<&str>) -> (Heartbeat, Arc<FakeRunner>) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-heartbeat-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        if let Some(content) = checklist {
            std::fs::write(dir.join(HEARTBEAT_FILE), content).unwrap();
        }
        let store = crate::db::store::Store::connect(dir.join("t.db"))
            .await
            .unwrap();
        let runner = Arc::new(FakeRunner {
            prompts: Mutex::new(Vec::new()),
            calls: AtomicUsize::new(0),
        });
        (
            Heartbeat::new(runner.clone(), store.pool().clone(), dir),
            runner,
        )
    }

    fn enabled(active_hours: Option<&str>) -> HeartbeatConfig {
        HeartbeatConfig {
            enabled: true,
            interval_minutes: 30,
            active_hours: active_hours.map(str::to_string),
        }
    }

    fn at(hour: u32) -> DateTime<Utc> {
        chrono::TimeZone::with_ymd_and_hms(&Utc, 2026, 10, 21, hour, 0, 0).unwrap()
    }

    #[tokio::test]
    async fn 停用時不呼叫_agent() {
        let (hb, runner) = heartbeat_with(Some("- check mail")).await;
        let config = HeartbeatConfig::default();
        let out = hb.tick(&config, chrono_tz::UTC, at(12)).await;
        assert_eq!(out, TickOutcome::Disabled);
        assert_eq!(runner.calls.load(Ordering::SeqCst), 0);
    }

    #[tokio::test]
    async fn 時段外不呼叫_agent() {
        let (hb, runner) = heartbeat_with(Some("- check mail")).await;
        let out = hb
            .tick(&enabled(Some("08:00-23:00")), chrono_tz::UTC, at(3))
            .await;
        assert_eq!(out, TickOutcome::OutsideActiveHours);
        assert_eq!(runner.calls.load(Ordering::SeqCst), 0);
    }

    #[tokio::test]
    async fn 時段依設定時區判斷() {
        let (hb, runner) = heartbeat_with(Some("- check mail")).await;
        // 台北 = UTC+8：UTC 02:00 為台北 10:00，落在 08:00-23:00 內。
        let out = hb
            .tick(
                &enabled(Some("08:00-23:00")),
                chrono_tz::Asia::Taipei,
                at(2),
            )
            .await;
        assert_eq!(out, TickOutcome::Ran(HeartbeatOutcome::Silent));
        assert_eq!(runner.calls.load(Ordering::SeqCst), 1);
    }

    #[tokio::test]
    async fn 檔案缺少或為空時不呼叫_agent() {
        let (hb, runner) = heartbeat_with(None).await;
        assert_eq!(
            hb.tick(&enabled(None), chrono_tz::UTC, at(12)).await,
            TickOutcome::EmptyChecklist
        );
        let (hb2, runner2) = heartbeat_with(Some("# 標題\n- [ ] \n")).await;
        assert_eq!(
            hb2.tick(&enabled(None), chrono_tz::UTC, at(12)).await,
            TickOutcome::EmptyChecklist
        );
        assert_eq!(runner.calls.load(Ordering::SeqCst), 0);
        assert_eq!(runner2.calls.load(Ordering::SeqCst), 0);
    }

    #[tokio::test]
    async fn 啟用且有內容時呼叫一次並內嵌清單() {
        let (hb, runner) = heartbeat_with(Some("- check the deploy status\n")).await;
        let out = hb.tick(&enabled(None), chrono_tz::UTC, at(12)).await;
        assert_eq!(out, TickOutcome::Ran(HeartbeatOutcome::Silent));
        let prompts = runner.prompts.lock().unwrap();
        assert_eq!(prompts.len(), 1);
        assert!(prompts[0].contains("- check the deploy status"));
    }
}
