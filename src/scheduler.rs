//! 第二個觸發源：時間。
//!
//! 對應 Python 版 `scheduler.py`。排程觸發不建立 runs，直接送通知或開一輪
//! 全新 agent session。約束：
//!   1. 先推進 next_run / status 再執行動作
//!   2. 遲到超過 max_lateness_minutes 則跳過
//!   3. agent 觸發固定 bypass=True，且不接續 session

use std::collections::HashSet;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use async_trait::async_trait;
use chrono::{DateTime, Utc};

use crate::agents::base::{
    AgentEvent, EventSink, McpServerRef, OpenSessionOptions, PermissionAsk, PermissionGate,
    SessionMode,
};
use crate::agents::resolve::ResolveAgentError;
use crate::brain::{SessionBackendBuilder, action_for_kind, fit, strip_mcp_suffix};
use crate::chat::{ChatAdapter, MessageFormat};
use crate::config::SchedulerConfig;
use crate::db::settings::load_enabled_agent;
use crate::db::store::{ScheduleRow, Store};
use crate::mcp::tools::{TOOL_NAMES, permission_titles};
use crate::permissions::{Context, Decision, Trigger, decide};
use crate::schedules::{SQLITE_FORMAT, next_after, parse_sqlite};

pub struct Scheduler {
    store: Arc<Store>,
    chat: Arc<dyn ChatAdapter>,
    config: SchedulerConfig,
    mcp: McpServerRef,
    schedule_allowed_titles: Arc<HashSet<String>>,
    self_repo: PathBuf,
    session_backend_builder: SessionBackendBuilder,
    followups: crate::followup::FollowupRunner,
}

pub struct SchedulerOptions {
    pub store: Arc<Store>,
    pub chat: Arc<dyn ChatAdapter>,
    pub config: SchedulerConfig,
    pub mcp: McpServerRef,
    pub self_repo: PathBuf,
    pub session_backend_builder: SessionBackendBuilder,
}

impl Scheduler {
    pub fn new(opts: SchedulerOptions) -> Self {
        let schedule_allowed_titles = Arc::new(schedule_allowed_titles(&opts.mcp.name));
        let followups =
            crate::followup::FollowupRunner::new(crate::followup::FollowupRunnerOptions {
                store: opts.store.clone(),
                chat: opts.chat.clone(),
                mcp: opts.mcp.clone(),
                self_repo: opts.self_repo.clone(),
                session_backend_builder: opts.session_backend_builder.clone(),
            });
        Self {
            store: opts.store,
            chat: opts.chat,
            config: opts.config,
            mcp: opts.mcp,
            schedule_allowed_titles,
            self_repo: opts.self_repo,
            session_backend_builder: opts.session_backend_builder,
            followups,
        }
    }

    pub async fn run_forever(&self) {
        loop {
            if let Err(err) = self.tick(Utc::now()).await {
                tracing::error!(?err, "排程器這一輪失敗");
                let _ = self
                    .store
                    .add_audit_log(&format!("[排程器錯誤] {err:?}"))
                    .await;
            }
            tokio::time::sleep(std::time::Duration::from_secs(
                self.config.poll_interval_seconds,
            ))
            .await;
        }
    }

    /// 強制立即執行一次 active 排程（含暫停中）；不推進 `next_run`、不改 status 與暫停狀態。
    pub async fn execute_now(&self, schedule_id: i64) -> Result<String, String> {
        let row = self
            .store
            .get_schedule(schedule_id)
            .await
            .map_err(|err| format!("錯誤：{err}"))?
            .ok_or_else(|| format!("錯誤：找不到排程 #{schedule_id}。"))?;
        if row.status != "active" {
            return Err(format!(
                "錯誤：排程 #{schedule_id} 不是 active（目前 {}）。",
                row.status
            ));
        }

        tracing::info!(id = row.id, kind = %row.kind, "手動執行排程");
        let result = if row.kind == "static" {
            Ok(delivery_outcome(self.report(&row, &row.prompt).await))
        } else {
            self.run_agent(&row).await
        };
        let ran_at = Utc::now();
        match result {
            Ok(outcome) => {
                self.record_outcome(&row, ran_at, &outcome).await;
                Ok(format!("已執行排程 #{}（{}）。", row.id, row.title))
            }
            Err(err) => {
                self.report_failure(&row, &err).await;
                self.record_run(&row, ran_at, "failed", Some(&failure_detail(&err)))
                    .await;
                if let Some(crate::agents::base::AgentError::Timeout { phase, secs }) =
                    err.downcast_ref::<crate::agents::base::AgentError>()
                {
                    return Err(format!(
                        "錯誤：排程 #{} 執行逾時（{phase}，超過 {secs} 秒無活動），已終止並清理底層 process。",
                        row.id
                    ));
                }
                Err(format!("錯誤：排程 #{} 執行失敗：{err}", row.id))
            }
        }
    }

    pub async fn tick(&self, now: DateTime<Utc>) -> anyhow::Result<()> {
        let due = self
            .store
            .due_schedules(&now.format(SQLITE_FORMAT).to_string())
            .await?;
        for row in due {
            if let Err(err) = self.fire(&row, now).await {
                self.report_failure(&row, &err).await;
                self.record_run(&row, now, "failed", Some(&failure_detail(&err)))
                    .await;
                // once 已在 advance 轉 done；recurring 維持 active。
                // 外層例外也不得中斷其餘排程。
            }
        }
        self.followups.tick(now).await?;
        Ok(())
    }

    // ------------------------------------------------------------------

    async fn fire(&self, row: &ScheduleRow, now: DateTime<Utc>) -> anyhow::Result<()> {
        let due_at = row.next_run.clone().unwrap_or_default();
        tracing::info!(id = row.id, kind = %row.kind, due_at = %due_at, "排程觸發");

        if !self.advance(row, now).await {
            return Ok(());
        }

        let due_at_parsed = parse_sqlite(&due_at)?;
        let late = now - due_at_parsed;
        if late > chrono::Duration::minutes(self.config.max_lateness_minutes as i64) {
            let _ = self
                .report(
                    row,
                    &format!(
                        "排程 #{}（{}）錯過了：原定 {due_at} UTC，晚了 {}，這次跳過。下次照常。",
                        row.id,
                        label(row),
                        human(late),
                    ),
                )
                .await;
            self.record_run(row, now, "skipped", None).await;
            return Ok(());
        }

        let result = if row.kind == "static" {
            Ok(delivery_outcome(self.report(row, &row.prompt).await))
        } else {
            self.run_agent(row).await
        };
        match result {
            Ok(outcome) => self.record_outcome(row, now, &outcome).await,
            Err(err) => {
                self.report_failure(row, &err).await;
                self.record_run(row, now, "failed", Some(&failure_detail(&err)))
                    .await;
            }
        }
        Ok(())
    }

    async fn record_outcome(&self, row: &ScheduleRow, at: DateTime<Utc>, outcome: &RunOutcome) {
        match outcome {
            RunOutcome::Delivered => self.record_run(row, at, "ok", None).await,
            RunOutcome::Failed(detail) => self.record_run(row, at, "failed", Some(detail)).await,
        }
    }

    /// 紀錄寫入失敗只記 log，不影響通知與後續排程。
    async fn record_run(
        &self,
        row: &ScheduleRow,
        at: DateTime<Utc>,
        result: &str,
        error: Option<&str>,
    ) {
        let error = error.map(summarize_error);
        let run_at = at.format(SQLITE_FORMAT).to_string();
        if let Err(err) = self
            .store
            .record_schedule_run(row.id, &run_at, result, error.as_deref())
            .await
        {
            tracing::error!(id = row.id, ?err, "排程執行紀錄寫入失敗");
        }
    }

    /// 寫入下一次時間或轉 done。回 false 代表規格壞掉已取消。
    async fn advance(&self, row: &ScheduleRow, now: DateTime<Utc>) -> bool {
        if !row.is_recurring {
            let _ = self.store.cancel_schedule(row.id).await;
            return true;
        }

        match next_after(true, &row.cron, &self.config.timezone, now) {
            Ok(next) => {
                let _ = self.store.set_next_run(row.id, next.as_deref()).await;
                true
            }
            Err(exc) => {
                tracing::warn!(id = row.id, %exc, "排程規格壞掉，取消");
                let _ = self.store.cancel_schedule(row.id).await;
                let _ = self
                    .store
                    .add_audit_log(&format!("[排程 #{} 已取消] {exc}", row.id))
                    .await;
                false
            }
        }
    }

    async fn run_agent(&self, row: &ScheduleRow) -> anyhow::Result<RunOutcome> {
        let agent_type = row
            .agent_type
            .as_deref()
            .filter(|s| !s.is_empty())
            .ok_or_else(|| anyhow::anyhow!("找不到 agent catalog 項目 {:?}", row.agent_type))?;
        let cfg = load_enabled_agent(self.store.pool(), agent_type).await?;
        let backend = (self.session_backend_builder)(&cfg)
            .map_err(|e: ResolveAgentError| anyhow::anyhow!("{e}"))?;
        let model = row.agent_model.clone().or_else(|| cfg.model.clone());
        let effort = cfg.effort.clone();

        let project =
            match row.project_id {
                Some(id) => Some(self.store.get_project(id).await?.ok_or_else(|| {
                    anyhow::anyhow!("排程 #{} 指向的專案不見了或被停用了", row.id)
                })?),
                None => None,
            };

        let cwd = project
            .as_ref()
            .map(|p| p.path.clone())
            .unwrap_or_else(|| self.self_repo.to_string_lossy().to_string());
        let writable = project.as_ref().is_some_and(|p| p.writable);
        let is_self = project
            .as_ref()
            .map(|p| paths_equal(Path::new(&p.path), &self.self_repo))
            .unwrap_or(false);

        let transcript = Arc::new(std::sync::Mutex::new(Vec::<String>::new()));

        let session = backend
            .open_session(OpenSessionOptions {
                cwd,
                mode: SessionMode::Bypass,
                on_event: Arc::new(TranscriptSink {
                    transcript: transcript.clone(),
                }),
                on_permission: Arc::new(ScheduleGate {
                    writable,
                    is_self,
                    allowed_titles: self.schedule_allowed_titles.clone(),
                }),
                model,
                effort,
                mcp_servers: vec![self.mcp.clone()],
            })
            .await
            .map_err(anyhow::Error::from)?;

        let result = session.prompt(&schedule_prompt(row, &self.mcp.name)).await;
        let _ = session.close().await;
        let finished = result.map_err(anyhow::Error::from)?;

        let transcript = {
            let joined = transcript.lock().unwrap().concat();
            joined.trim().to_string()
        };
        let relayed = crate::mcp::relay::fetch_relayed_reply(
            &strip_mcp_suffix(&self.mcp.url),
            &self.mcp.token,
            &row.chat_id,
            row.message_thread_id.as_deref(),
        )
        .await
        .ok()
        .flatten()
        .filter(|r| !r.text.trim().is_empty() || !r.files.is_empty());

        if finished.stop_reason != "end_turn" {
            let headline = format!("failed：stop_reason={}", finished.stop_reason);
            let _ = self.report_plain(row, &headline, &transcript).await;
            return Ok(RunOutcome::Failed(failed_detail(&headline, &transcript)));
        }
        let Some(relayed) = relayed else {
            let headline = "failed：agent 沒有呼叫 send_message";
            let _ = self.report_plain(row, headline, &transcript).await;
            return Ok(RunOutcome::Failed(failed_detail(headline, &transcript)));
        };

        Ok(delivery_outcome(self.report_relayed(row, &relayed).await))
    }

    /// 成功路徑：原樣送出 agent 指定的內容與格式；送出失敗就降級重送 Plain。
    async fn report_relayed(
        &self,
        row: &ScheduleRow,
        relayed: &crate::mcp::relay::RelayedReply,
    ) -> Result<(), String> {
        let mut undelivered: Option<String> = None;
        let format = MessageFormat::from_label(&relayed.format);
        if !relayed.text.trim().is_empty() {
            let text = fit(&relayed.text, self.chat.max_message_length());
            tracing::info!(
                id = row.id,
                fmt = %relayed.format,
                chars = text.chars().count(),
                "排程輸出送出"
            );
            match self
                .chat
                .send(
                    &row.chat_id,
                    &text,
                    row.message_thread_id.as_deref(),
                    None,
                    format,
                )
                .await
            {
                Ok(_) => {}
                Err(err) => {
                    tracing::warn!(id = row.id, fmt = %relayed.format, ?err, "排程輸出送出失敗，降級 Plain 重送");
                    if let Err(error) = self
                        .report_plain(
                            row,
                            &format_send_fallback_headline(&relayed.format, &err),
                            &relayed.text,
                        )
                        .await
                    {
                        undelivered.get_or_insert(error);
                    }
                }
            }
        }
        for file in &relayed.files {
            if let Err(err) = self
                .chat
                .send_file(
                    &row.chat_id,
                    &file.path,
                    row.message_thread_id.as_deref(),
                    Some(file.caption.as_str()).filter(|s| !s.is_empty()),
                )
                .await
            {
                tracing::warn!(id = row.id, path = %file.path, ?err, "排程送檔失敗");
                if let Err(error) = self
                    .report(
                        row,
                        &format!(
                            "⏰ 排程 #{}（{}）檔案送出失敗：{}",
                            row.id,
                            label(row),
                            crate::brain::file_display_name(&file.path)
                        ),
                    )
                    .await
                {
                    undelivered.get_or_insert(error);
                }
            }
        }
        undelivered.map_or(Ok(()), Err)
    }

    /// 失敗／降級路徑：header + 內文，一律 Plain 並截到平台上限。
    async fn report_plain(
        &self,
        row: &ScheduleRow,
        headline: &str,
        body: &str,
    ) -> Result<(), String> {
        let body = if body.trim().is_empty() {
            "（agent 沒有輸出文字）"
        } else {
            body.trim()
        };
        self.report(
            row,
            &format!("⏰ 排程 #{}（{}）{headline}\n{body}", row.id, label(row)),
        )
        .await
    }

    async fn report_failure(&self, row: &ScheduleRow, err: &anyhow::Error) {
        tracing::error!(id = row.id, ?err, "排程執行失敗");
        let _ = self
            .report(
                row,
                &format!(
                    "排程 #{}（{}）觸發失敗：\n{}",
                    row.id,
                    label(row),
                    failure_detail(err)
                ),
            )
            .await;
    }

    /// 所有 Plain 通知的唯一出口；截到平台上限，避免超長訊息被 Telegram 整則拒絕。
    async fn report(&self, row: &ScheduleRow, text: &str) -> Result<(), String> {
        let text = fit(text, self.chat.max_message_length());
        match self
            .chat
            .send(
                &row.chat_id,
                &text,
                row.message_thread_id.as_deref(),
                None,
                MessageFormat::Plain,
            )
            .await
        {
            Ok(_) => Ok(()),
            Err(err) => {
                tracing::error!(id = row.id, ?err, "排程通知送出失敗");
                Err(chat_error_text(&err))
            }
        }
    }
}

fn paths_equal(a: &Path, b: &Path) -> bool {
    match (a.canonicalize(), b.canonicalize()) {
        (Ok(a), Ok(b)) => a == b,
        _ => false,
    }
}

/// `last_error` 保存的錯誤摘要上限（字元）。
const LAST_ERROR_MAX_CHARS: usize = 500;

/// 一次觸發的結果；`Failed` 帶的失敗已經通知過聊天，只需要記錄。
enum RunOutcome {
    Delivered,
    Failed(String),
}

static BOT_TOKEN_IN_URL: std::sync::LazyLock<regex::Regex> =
    std::sync::LazyLock::new(|| regex::Regex::new(r"bot\d+:[A-Za-z0-9_-]+").expect("bot URL 規則"));
static BARE_BOT_TOKEN: std::sync::LazyLock<regex::Regex> = std::sync::LazyLock::new(|| {
    regex::Regex::new(r"\d{6,}:[A-Za-z0-9_-]{20,}").expect("bot token 規則")
});

/// 平台錯誤文字可能含帶 Bot token 的請求網址；寫入 `last_error` 前遮蔽。
fn redact_bot_token(text: &str) -> String {
    let text = BOT_TOKEN_IN_URL.replace_all(text, "bot***");
    BARE_BOT_TOKEN.replace_all(&text, "***").into_owned()
}

fn chat_error_text(err: &crate::chat::ChatError) -> String {
    redact_bot_token(&err.to_string())
}

/// 通知有沒有送到聊天：靜態排程與 agent 結果轉送失敗時，記錄成 `failed`。
fn delivery_outcome(sent: Result<(), String>) -> RunOutcome {
    match sent {
        Ok(()) => RunOutcome::Delivered,
        Err(error) => RunOutcome::Failed(format!("訊息送出失敗：{error}")),
    }
}

fn summarize_error(text: &str) -> String {
    text.chars().take(LAST_ERROR_MAX_CHARS).collect()
}

/// 失敗通知的內文（登入提示加錯誤文字）；同時是 `last_error` 的來源。
fn failure_detail(err: &anyhow::Error) -> String {
    let err_text = format!("{err:?}");
    let hint = crate::agents::base::login_hint(&err_text)
        .map(|h| format!("{h}\n"))
        .unwrap_or_default();
    format!("{hint}{err_text}")
}

fn failed_detail(headline: &str, transcript: &str) -> String {
    if transcript.is_empty() {
        headline.to_string()
    } else {
        format!("{headline}\n{transcript}")
    }
}

fn label(row: &ScheduleRow) -> String {
    if row.title.is_empty() {
        format!("#{}", row.id)
    } else {
        row.title.clone()
    }
}

/// 排程觸發時前置到 prompt 的無人值守 briefing。
///
/// 每次觸發現組，不寫進 `schedules.prompt`——既有與新增的排程都自動適用。
/// 依送出錯誤來源組降級 headline（JSON／schema 錯 vs Telegram 拒收）。
fn format_send_fallback_headline(format: &str, err: &crate::chat::ChatError) -> String {
    let msg = err.to_string();
    if msg.contains("rich message JSON 格式錯誤") {
        format!("format={format} 的 JSON／schema 不正確，以純文字重送")
    } else {
        format!("格式 {format} 被 Telegram 拒絕，以純文字重送")
    }
}

fn schedule_prompt(row: &ScheduleRow, mcp_name: &str) -> String {
    let thread = match row.message_thread_id.as_deref() {
        Some(tid) if !tid.is_empty() => format!("，thread={tid}"),
        _ => "，不要帶 thread".to_string(),
    };
    format!(
        "這是排程自動觸發，沒有人在線上：不要提問、不要要求確認，問了不會有人回答。\n\
         最終產出必須呼叫 {mcp_name} 的 send_message 或 send_file，帶 chat_id={}{thread}；\
文字用 send_message 並指定 format（plain／html／richMessage），檔案用 send_file（路徑須在專案內）。\n\
         需要粗斜體／標題／表格／<details> 等格式時用 format=richMessage + Telegram Rich Markdown。\n\
         整段 text 不要再包一層 ```；內容裡的程式碼區塊可以。\n\
         只把成品放進 send_message：過程說明不要送，也不要用 ```markdown 之類的\n\
         code fence 包住內容——format 參數已經表明格式了。\n\
         權限詢問一律視為拒絕，不要等人回答。\n\n\
         ---\n\n{}",
        row.chat_id, row.prompt
    )
}

fn human(delta: chrono::Duration) -> String {
    let minutes = delta.num_minutes();
    if minutes < 60 {
        return format!("{minutes} 分鐘");
    }
    let hours = minutes / 60;
    let rem_minutes = minutes % 60;
    if hours < 24 {
        return format!("{hours} 小時 {rem_minutes} 分鐘");
    }
    format!("{} 天 {} 小時", hours / 24, hours % 24)
}

struct TranscriptSink {
    transcript: Arc<std::sync::Mutex<Vec<String>>>,
}
#[async_trait]
impl EventSink for TranscriptSink {
    async fn on_event(&self, event: AgentEvent) {
        if let AgentEvent::TextChunk { text } = event {
            self.transcript.lock().unwrap().push(text);
        }
    }
}

/// 排程只允許已知 MCP title 與明確列出的唯讀 web 工具；其他空 kind 不視為 MCP。
struct ScheduleGate {
    writable: bool,
    is_self: bool,
    allowed_titles: Arc<HashSet<String>>,
}

#[async_trait]
impl PermissionGate for ScheduleGate {
    async fn on_permission(&self, ask: PermissionAsk) -> bool {
        if self.allowed_titles.contains(&ask.title) {
            tracing::info!(title = %ask.title, "排程白名單工具放行");
            return true;
        }
        if ask.kind.is_empty() || ask.kind == "other" {
            tracing::warn!(kind = %ask.kind, title = %ask.title, "排程拒絕未知工具");
            return false;
        }
        let action = action_for_kind(&ask.kind);
        // project_id 有值時一定是已註冊的專案；沒有 project 時 cwd 是
        // self_repo，同樣不算越界——所以排程觸發 in_scope 恆真。
        let mut ctx = Context::new(action, Trigger::Schedule, self.writable);
        ctx.is_self = self.is_self;
        decide(ctx) == Decision::Allow
    }
}

fn schedule_allowed_titles(server: &str) -> HashSet<String> {
    let mut titles = HashSet::new();
    for tool in TOOL_NAMES {
        titles.extend(permission_titles(server, tool));
    }
    titles.extend(
        ["Fetching web content", "Searching the web"]
            .into_iter()
            .map(str::to_string),
    );
    titles
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::agents::base::{AgentBackend, AgentResult, AgentSession, Finished};
    use crate::config::AgentConfig;
    use crate::db::store::Store;
    use futures::stream::BoxStream;
    use std::sync::atomic::{AtomicUsize, Ordering};

    struct FakeSession {
        id: String,
        reply: String,
        boom: bool,
        timeout: bool,
        sink: Arc<dyn EventSink>,
        relay_on_prompt: Option<(Arc<crate::mcp::relay::ReplyRelay>, String, String)>,
    }
    #[async_trait]
    impl AgentSession for FakeSession {
        fn session_id(&self) -> &str {
            &self.id
        }
        async fn prompt(&self, _text: &str) -> AgentResult<Finished> {
            if self.timeout {
                return Err(crate::agents::base::AgentError::Timeout {
                    phase: crate::agents::base::TimeoutPhase::Prompt,
                    secs: 600,
                });
            }
            if self.boom {
                return Err(crate::agents::base::AgentError::Other(anyhow::anyhow!(
                    "agent exploded"
                )));
            }
            if let Some((relay, chat_id, path)) = &self.relay_on_prompt {
                relay.append_file(chat_id, None, path, "");
            }
            self.sink
                .on_event(AgentEvent::TextChunk {
                    text: self.reply.clone(),
                })
                .await;
            Ok(Finished {
                stop_reason: "end_turn".into(),
                total_tokens: None,
            })
        }
        async fn cancel(&self) -> AgentResult<()> {
            Ok(())
        }
        async fn close(&self) -> AgentResult<()> {
            Ok(())
        }
    }

    struct FakeBackend {
        n: AtomicUsize,
        boom: bool,
        timeout: bool,
        reply: String,
        opens: std::sync::Mutex<Vec<OpenSessionOptions>>,
        relay_on_prompt: Option<(Arc<crate::mcp::relay::ReplyRelay>, String, String)>,
    }
    impl FakeBackend {
        fn new(reply: &str) -> Self {
            Self {
                n: AtomicUsize::new(0),
                boom: false,
                timeout: false,
                reply: reply.to_string(),
                opens: std::sync::Mutex::new(Vec::new()),
                relay_on_prompt: None,
            }
        }
    }
    #[async_trait]
    impl AgentBackend for FakeBackend {
        async fn open_session(
            &self,
            opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            if self.timeout {
                return Err(crate::agents::base::AgentError::Timeout {
                    phase: crate::agents::base::TimeoutPhase::Initialization,
                    secs: 60,
                });
            }
            let n = self.n.fetch_add(1, Ordering::SeqCst) + 1;
            let sink = opts.on_event.clone();
            let session = FakeSession {
                id: format!("sess-{n}"),
                reply: self.reply.clone(),
                boom: self.boom,
                timeout: false,
                sink,
                relay_on_prompt: self.relay_on_prompt.clone(),
            };
            self.opens.lock().unwrap().push(opts);
            Ok(Box::new(session))
        }
        async fn resume_session(
            &self,
            _session_id: &str,
            _opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            panic!("排程觸發不得 resume")
        }
        async fn aclose(&self) {}
    }

    struct FakeChat {
        sent: std::sync::Mutex<Vec<(String, String, Option<String>)>>,
        formats: std::sync::Mutex<Vec<MessageFormat>>,
        files: std::sync::Mutex<Vec<(String, String, Option<String>)>>,
        reject_non_plain: bool,
        reject_rich_json: bool,
        /// 所有 `send`／`send_file` 都回錯誤（錯誤訊息帶 Bot API 網址）。
        fail_all: bool,
        /// 只有 `send_file` 回錯誤。
        fail_files: bool,
        send_attempts: AtomicUsize,
    }
    const FAKE_TOKEN: &str = "123456789:AAFsecret_token-value_0123456789ab";
    impl FakeChat {
        fn new() -> Self {
            Self {
                sent: std::sync::Mutex::new(Vec::new()),
                formats: std::sync::Mutex::new(Vec::new()),
                files: std::sync::Mutex::new(Vec::new()),
                reject_non_plain: false,
                reject_rich_json: false,
                fail_all: false,
                fail_files: false,
                send_attempts: AtomicUsize::new(0),
            }
        }
        fn failing() -> Self {
            Self {
                fail_all: true,
                ..Self::new()
            }
        }
        fn failing_files() -> Self {
            Self {
                fail_files: true,
                ..Self::new()
            }
        }
        fn failure() -> crate::chat::ChatError {
            crate::chat::ChatError::Other(anyhow::anyhow!(
                "error sending request for url (https://api.telegram.org/bot{FAKE_TOKEN}/sendMessage): chat not found"
            ))
        }
        fn rejecting_non_plain() -> Self {
            Self {
                reject_non_plain: true,
                ..Self::new()
            }
        }
        fn rejecting_rich_json() -> Self {
            Self {
                reject_rich_json: true,
                ..Self::new()
            }
        }
        fn texts(&self) -> Vec<String> {
            self.sent
                .lock()
                .unwrap()
                .iter()
                .map(|(_, t, _)| t.clone())
                .collect()
        }
        fn formats(&self) -> Vec<MessageFormat> {
            self.formats.lock().unwrap().clone()
        }
        fn sent_files(&self) -> Vec<(String, String, Option<String>)> {
            self.files.lock().unwrap().clone()
        }
    }
    #[async_trait]
    impl ChatAdapter for FakeChat {
        fn max_message_length(&self) -> usize {
            4096
        }
        async fn start(&self) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn stop(&self) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn preflight(&self, _conversation_id: &str) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        fn listen(&self) -> BoxStream<'static, crate::chat::IncomingMessage> {
            Box::pin(futures::stream::empty())
        }
        async fn send(
            &self,
            conversation_id: &str,
            text: &str,
            thread_id: Option<&str>,
            _reply_to_message_id: Option<&str>,
            format: MessageFormat,
        ) -> Result<String, crate::chat::ChatError> {
            self.send_attempts.fetch_add(1, Ordering::SeqCst);
            if self.fail_all {
                return Err(Self::failure());
            }
            if self.reject_rich_json && format == MessageFormat::RichMessage {
                return Err(crate::chat::ChatError::Other(anyhow::anyhow!(
                    "rich message JSON 格式錯誤: missing field `size`"
                )));
            }
            if self.reject_non_plain && format != MessageFormat::Plain {
                return Err(crate::chat::ChatError::Other(anyhow::anyhow!(
                    "can't parse entities"
                )));
            }
            self.formats.lock().unwrap().push(format);
            self.sent.lock().unwrap().push((
                conversation_id.to_string(),
                text.to_string(),
                thread_id.map(str::to_string),
            ));
            Ok("1".to_string())
        }
        async fn edit(
            &self,
            _conversation_id: &str,
            _message_id: &str,
            _text: &str,
            _format: MessageFormat,
        ) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn delete_message(
            &self,
            _conversation_id: &str,
            _message_id: &str,
        ) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn send_file(
            &self,
            conversation_id: &str,
            path: &str,
            thread_id: Option<&str>,
            caption: Option<&str>,
        ) -> Result<String, crate::chat::ChatError> {
            let _ = caption;
            if self.fail_all || self.fail_files {
                return Err(Self::failure());
            }
            self.files.lock().unwrap().push((
                conversation_id.to_string(),
                path.to_string(),
                thread_id.map(str::to_string),
            ));
            Ok("2".to_string())
        }
        async fn open_thread(
            &self,
            _conversation_id: &str,
            _title: &str,
        ) -> Result<String, crate::chat::ChatError> {
            Ok("t1".to_string())
        }
        async fn close_thread(
            &self,
            _conversation_id: &str,
            _thread_id: &str,
        ) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn ask(
            &self,
            _conversation_id: &str,
            _question: &str,
            _choices: &[crate::chat::Choice],
            _thread_id: Option<&str>,
            _timeout_seconds: f64,
        ) -> Result<Option<String>, crate::chat::ChatError> {
            Ok(None)
        }
    }

    fn mcp_ref() -> McpServerRef {
        McpServerRef {
            name: "telebrain".into(),
            url: "http://127.0.0.1:8765/mcp".into(),
            token: "test-token".into(),
        }
    }

    async fn setup() -> (std::path::PathBuf, Arc<Store>) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-scheduler-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Arc::new(Store::connect(dir.join("t.db")).await.unwrap());
        sqlx::query("INSERT INTO projects (name, path, writable) VALUES ('web', ?, 1)")
            .bind(dir.join("web").to_string_lossy().to_string())
            .execute(store.pool())
            .await
            .unwrap();
        (dir, store)
    }

    /// `add_schedule` 的欄位；未指定的選填欄位為 `None`。
    #[derive(Default)]
    struct NewSchedule<'a> {
        title: &'a str,
        kind: &'a str,
        prompt: &'a str,
        cron: &'a str,
        is_recurring: bool,
        next_run: &'a str,
        chat_id: &'a str,
        thread_id: Option<&'a str>,
        project_id: Option<i64>,
        agent_type: Option<&'a str>,
        agent_model: Option<&'a str>,
    }

    async fn add_schedule(store: &Store, new: NewSchedule<'_>) -> i64 {
        let NewSchedule {
            title,
            kind,
            prompt,
            cron,
            is_recurring,
            next_run,
            chat_id,
            thread_id,
            project_id,
            agent_type,
            agent_model,
        } = new;
        let id: i64 = sqlx::query_scalar(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, \
             chat_id, message_thread_id, sphere, project_id, agent_type, agent_model) \
             VALUES (?, ?, ?, ?, ?, ?, 'active', ?, ?, 'personal', ?, ?, ?) RETURNING id",
        )
        .bind(title)
        .bind(kind)
        .bind(prompt)
        .bind(cron)
        .bind(is_recurring as i64)
        .bind(next_run)
        .bind(chat_id)
        .bind(thread_id)
        .bind(project_id)
        .bind(agent_type)
        .bind(agent_model)
        .fetch_one(store.pool())
        .await
        .unwrap();
        if let Some(name) = agent_type {
            // 預設 seed；測試若需覆寫 model 可再呼叫 seed_agent
            seed_agent(store, name, Some("catalog-model")).await;
        }
        id
    }

    fn at(text: &str) -> DateTime<Utc> {
        chrono::NaiveDateTime::parse_from_str(text, "%Y-%m-%d %H:%M")
            .unwrap()
            .and_utc()
    }

    fn scheduler(
        store: Arc<Store>,
        chat: Arc<dyn ChatAdapter>,
        backend: Arc<FakeBackend>,
        self_repo: std::path::PathBuf,
        mcp: Option<McpServerRef>,
    ) -> Scheduler {
        let mcp = mcp.unwrap_or_else(mcp_ref);
        let builder_backend = backend.clone();
        Scheduler::new(SchedulerOptions {
            store,
            chat,
            config: SchedulerConfig {
                poll_interval_seconds: 30,
                max_lateness_minutes: 30,
                timezone: "Asia/Taipei".into(),
            },
            mcp,
            self_repo,
            session_backend_builder: Arc::new(move |_cfg: &AgentConfig| {
                Ok(builder_backend.clone() as Arc<dyn AgentBackend>)
            }),
        })
    }

    async fn seed_agent(store: &Store, name: &str, model: Option<&str>) {
        sqlx::query(
            "INSERT OR REPLACE INTO agents \
             (name, profile, command, args_json, model, effort, good_at, enabled) \
             VALUES (?, 'claude-code', 'claude-agent-acp', '[]', ?, NULL, '', 1)",
        )
        .bind(name)
        .bind(model)
        .execute(store.pool())
        .await
        .unwrap();
    }

    async fn spawn_scheduler_mcp(
        relay: Arc<crate::mcp::relay::ReplyRelay>,
        store: &Store,
    ) -> McpServerRef {
        use crate::db::userdata::UserDataStore;
        use crate::mcp::server::{build_router, serve_on};
        use crate::mcp::tools::Tools;

        let tools = Tools::new(
            Arc::new(UserDataStore::new(store.pool().clone())),
            vec!["claude-code".into()],
            "Asia/Taipei".into(),
            relay.clone(),
            None,
            -100,
            None,
            None,
            std::env::temp_dir(),
            None,
        );
        let router = build_router(tools, relay, "test-token");
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let addr = listener.local_addr().unwrap();
        tokio::spawn(async move {
            let _ = serve_on(listener, router).await;
        });
        tokio::time::sleep(std::time::Duration::from_millis(50)).await;
        McpServerRef {
            name: "telebrain".into(),
            url: format!("http://{addr}/mcp"),
            token: "test-token".into(),
        }
    }

    #[tokio::test]
    async fn 只挑出_active_且到期的排程() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "due",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        add_schedule(
            &store,
            NewSchedule {
                title: "future",
                kind: "static",
                prompt: "未來",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-03 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let done_id = add_schedule(
            &store,
            NewSchedule {
                title: "done",
                kind: "static",
                prompt: "完成",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-01 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        store.cancel_schedule(done_id).await.unwrap();

        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("agent 輸出"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let texts = chat.texts();
        assert!(texts.iter().any(|t| t.contains("起床")));
        assert!(!texts.iter().any(|t| t.contains("未來")));
        assert!(!texts.iter().any(|t| t.contains("完成")));
    }

    #[tokio::test]
    async fn static_送出_prompt_原文且不碰_agent() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "原文内容",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-42",
                thread_id: Some("7"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert_eq!(
            *chat.sent.lock().unwrap(),
            vec![(
                "-42".to_string(),
                "原文内容".to_string(),
                Some("7".to_string())
            )]
        );
        assert!(backend.opens.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn execute_now_static_不改_next_run_與_status() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "立刻跑",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-10 01:00:00",
                chat_id: "-42",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store.clone(), chat.clone(), backend.clone(), dir, None);

        let msg = s.execute_now(sid).await.unwrap();
        assert!(
            msg.contains("已執行") && msg.contains(&sid.to_string()),
            "{msg}"
        );
        assert!(chat.texts().iter().any(|t| t == "立刻跑"));
        assert!(backend.opens.lock().unwrap().is_empty());

        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(row.status, "active");
        assert_eq!(row.next_run.as_deref(), Some("2026-08-10 01:00:00"));
    }

    #[tokio::test]
    async fn execute_now_agent_不改_lifecycle() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "agent跑",
                kind: "agent",
                prompt: "去做",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-10 01:00:00",
                chat_id: "-100",
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("agent 輸出"));
        let s = scheduler(store.clone(), chat.clone(), backend.clone(), dir, None);

        let msg = s.execute_now(sid).await.unwrap();
        assert!(msg.contains("已執行"), "{msg}");
        assert!(!backend.opens.lock().unwrap().is_empty());

        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(row.status, "active");
        assert_eq!(row.next_run.as_deref(), Some("2026-08-10 01:00:00"));
    }

    #[tokio::test]
    async fn execute_now_拒絕未知與非_active() {
        let (dir, store) = setup().await;
        let done_id = add_schedule(
            &store,
            NewSchedule {
                title: "done",
                kind: "static",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: false,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        store.cancel_schedule(done_id).await.unwrap();
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);

        let err = s.execute_now(99999).await.unwrap_err();
        assert!(err.contains("找不到"), "{err}");
        let err = s.execute_now(done_id).await.unwrap_err();
        assert!(err.contains("不是 active"), "{err}");
        assert!(chat.texts().is_empty());
    }

    #[tokio::test]
    async fn 推進_next_run() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store.clone(), chat, backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let row = store.due_schedules("2099-01-01 00:00:00").await.unwrap();
        let row = row.iter().find(|r| r.id == sid).unwrap();
        assert_eq!(row.next_run.as_deref(), Some("2026-08-03 01:00:00"));
    }

    #[tokio::test]
    async fn 同一輪不會重複觸發() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert_eq!(chat.texts().len(), 1);
    }

    #[tokio::test]
    async fn 還沒到時間不會觸發() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 00:59")).await.unwrap();
        assert!(chat.texts().is_empty());
    }

    #[tokio::test]
    async fn 遲到太久就跳過但仍然告知() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 09:00")).await.unwrap();

        let texts = chat.texts();
        assert!(
            texts
                .iter()
                .any(|t| t.contains("錯過") && t.contains("跳過"))
        );
        assert!(!texts.iter().any(|t| t == "起床"));
    }

    #[tokio::test]
    async fn 只遲到一點還是照跑() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:20")).await.unwrap();
        assert!(chat.texts().iter().any(|t| t == "起床"));
    }

    #[tokio::test]
    async fn once_觸發後_status_變_done() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "2026-08-02 09:00",
                is_recurring: false,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store.clone(), chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let status: String = sqlx::query_scalar("SELECT status FROM schedules WHERE id = ?")
            .bind(sid)
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(status, "done");
        assert!(chat.texts().iter().any(|t| t == "起床"));
    }

    #[tokio::test]
    async fn once_done_後不再觸發() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "2026-08-02 09:00",
                is_recurring: false,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        s.tick(at("2026-08-02 01:01")).await.unwrap();
        assert_eq!(chat.texts().len(), 1);
    }

    #[tokio::test]
    async fn agent_使用_catalog_預設_model() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "跑測試",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("agent 輸出"));
        let s = scheduler(store.clone(), chat.clone(), backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        {
            let opens = backend.opens.lock().unwrap();
            assert_eq!(opens.len(), 1);
            assert_eq!(opens[0].model.as_deref(), Some("catalog-model"));
            assert_eq!(opens[0].mode, SessionMode::Bypass);
        }
        let session_count: i64 = sqlx::query_scalar("SELECT count(*) FROM sessions")
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(session_count, 0);
        assert!(chat.texts().iter().any(|t| t.contains("agent 輸出")));
    }

    #[tokio::test]
    async fn agent_排程model取自db列_null時不帶model() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "跑測試",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        seed_agent(&store, "claude-code", None).await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat, backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert_eq!(backend.opens.lock().unwrap()[0].model, None);
    }

    #[tokio::test]
    async fn agent_附加_telebrain_mcp() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "跑測試",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat, backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let opens = backend.opens.lock().unwrap();
        assert_eq!(opens[0].mcp_servers.len(), 1);
        assert_eq!(opens[0].mcp_servers[0].name, mcp_ref().name);
    }

    fn dummy_row() -> ScheduleRow {
        ScheduleRow {
            id: 1,
            title: "摘要".into(),
            kind: "agent".into(),
            prompt: "x".into(),
            cron: "0 9 * * *".into(),
            is_recurring: true,
            next_run: None,
            status: "active".into(),
            chat_id: "-100".into(),
            message_thread_id: None,
            sphere: "personal".into(),
            project_id: None,
            agent_type: Some("claude-code".into()),
            agent_model: None,
            template_id: None,
            paused_at: None,
            last_run_at: None,
            last_result: None,
            last_error: None,
        }
    }

    async fn one_row(store: &Store) -> ScheduleRow {
        store
            .due_schedules("2099-01-01 00:00:00")
            .await
            .unwrap()
            .remove(0)
    }

    #[test]
    fn schedule_prompt_帶上_chat_id_與_thread() {
        let row = ScheduleRow {
            chat_id: "-100".into(),
            message_thread_id: Some("7".into()),
            prompt: "整理今天的動態".into(),
            ..dummy_row()
        };
        let text = schedule_prompt(&row, "telebrain");
        assert!(text.contains("chat_id=-100"));
        assert!(text.contains("thread=7"));
        assert!(text.contains("整理今天的動態"));
        assert!(text.contains("沒有人在線上"));
        assert!(text.contains("code fence"));
    }

    #[test]
    fn schedule_prompt_一般對話明示不要帶_thread() {
        let row = ScheduleRow {
            chat_id: "-100".into(),
            message_thread_id: None,
            ..dummy_row()
        };
        let text = schedule_prompt(&row, "telebrain");
        assert!(text.contains("不要帶 thread"));
        assert!(!text.contains("thread="));
    }

    #[test]
    fn schedule_prompt_提及_send_file() {
        let row = ScheduleRow {
            chat_id: "-100".into(),
            ..dummy_row()
        };
        let text = schedule_prompt(&row, "telebrain");
        assert!(text.contains("send_file"));
        assert!(
            text.contains("plain／html／richMessage"),
            "should list formats without markdown：{text}"
        );
        assert!(
            text.contains("Rich Markdown"),
            "schedule prompt 應引導 Rich Markdown：{text}"
        );
        assert!(
            text.contains("<details>") || text.contains("details"),
            "schedule prompt 應提及 foldable（details）：{text}"
        );
        assert!(
            !text.contains("cells")
                && !text.contains(r#""type":"table""#)
                && !text.contains("expandable_blockquote")
                && !text.contains("plain／markdown／html"),
            "schedule prompt 不應再推 format=markdown 或 JSON blocks schema：{text}"
        );
    }

    async fn last_run(store: &Store, id: i64) -> (Option<String>, Option<String>, Option<String>) {
        let row = store.get_schedule(id).await.unwrap().unwrap();
        (row.last_run_at, row.last_result, row.last_error)
    }

    fn agent_schedule<'a>(title: &'a str, next_run: &'a str) -> NewSchedule<'a> {
        NewSchedule {
            title,
            kind: "agent",
            prompt: "x",
            cron: "0 9 * * *",
            is_recurring: true,
            next_run,
            chat_id: "-100",
            project_id: Some(1),
            agent_type: Some("claude-code"),
            ..Default::default()
        }
    }

    #[tokio::test]
    async fn 紀錄_靜態送出為_ok_且清掉舊錯誤() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        sqlx::query(
            "UPDATE schedules SET last_result = 'failed', last_error = '舊錯誤' WHERE id = ?",
        )
        .bind(sid)
        .execute(store.pool())
        .await
        .unwrap();
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert_eq!(chat.texts(), vec!["起床".to_string()]);
        assert_eq!(
            last_run(&store, sid).await,
            (Some("2026-08-02 01:00:00".into()), Some("ok".into()), None)
        );
    }

    #[tokio::test]
    async fn 紀錄_agent_成功為_ok() {
        let (dir, store) = setup().await;
        std::fs::create_dir_all(dir.join("web")).unwrap();
        let proj_file = dir.join("web").join("out.pdf");
        std::fs::write(&proj_file, b"%PDF").unwrap();
        let sid = add_schedule(&store, agent_schedule("送檔", "2026-08-02 01:00:00")).await;
        let relay = Arc::new(crate::mcp::relay::ReplyRelay::new());
        let mcp = spawn_scheduler_mcp(relay.clone(), &store).await;
        let mut backend = FakeBackend::new("");
        backend.relay_on_prompt = Some((
            relay,
            "-100".into(),
            proj_file.to_string_lossy().to_string(),
        ));
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(store.clone(), chat, Arc::new(backend), dir, Some(mcp));
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert_eq!(
            last_run(&store, sid).await,
            (Some("2026-08-02 01:00:00".into()), Some("ok".into()), None)
        );
    }

    #[tokio::test]
    async fn 紀錄_agent_例外與逾時為_failed_且仍通知聊天() {
        for (timeout, expect) in [(false, "agent exploded"), (true, "逾時")] {
            let (dir, store) = setup().await;
            let sid = add_schedule(&store, agent_schedule("每日測試", "2026-08-02 01:00:00")).await;
            let chat = Arc::new(FakeChat::new());
            let mut backend = FakeBackend::new("x");
            backend.boom = !timeout;
            backend.timeout = timeout;
            let s = scheduler(store.clone(), chat.clone(), Arc::new(backend), dir, None);
            s.tick(at("2026-08-02 01:00")).await.unwrap();

            let (run_at, result, error) = last_run(&store, sid).await;
            assert_eq!(run_at.as_deref(), Some("2026-08-02 01:00:00"));
            assert_eq!(result.as_deref(), Some("failed"));
            assert!(error.as_deref().unwrap_or("").contains(expect), "{error:?}");
            assert!(
                chat.texts()
                    .iter()
                    .any(|t| t.contains("每日測試") && t.contains("失敗")),
                "failure is still notified: {:?}",
                chat.texts()
            );
        }
    }

    #[tokio::test]
    async fn 紀錄_agent_沒有送出內容為_failed() {
        let (dir, store) = setup().await;
        let sid = add_schedule(&store, agent_schedule("摘要", "2026-08-02 01:00:00")).await;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("我先講一下…")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let (_, result, error) = last_run(&store, sid).await;
        assert_eq!(result.as_deref(), Some("failed"));
        assert!(
            error
                .as_deref()
                .unwrap_or("")
                .contains("agent 沒有呼叫 send_message"),
            "{error:?}"
        );
        assert_eq!(chat.texts().len(), 1, "notification is unchanged");
    }

    #[tokio::test]
    async fn 紀錄_遲到跳過為_skipped_且清掉錯誤() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        sqlx::query(
            "UPDATE schedules SET last_result = 'failed', last_error = '舊錯誤' WHERE id = ?",
        )
        .bind(sid)
        .execute(store.pool())
        .await
        .unwrap();
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 09:00")).await.unwrap();

        assert!(chat.texts().iter().any(|t| t.contains("錯過")));
        assert_eq!(
            last_run(&store, sid).await,
            (
                Some("2026-08-02 09:00:00".into()),
                Some("skipped".into()),
                None
            )
        );
    }

    #[tokio::test]
    async fn 紀錄_一次性排程觸發後_done_且帶紀錄() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "一次",
                kind: "static",
                prompt: "x",
                cron: "2026-08-02 09:00",
                is_recurring: false,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let s = scheduler(
            store.clone(),
            Arc::new(FakeChat::new()),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(row.status, "done");
        assert_eq!(row.last_result.as_deref(), Some("ok"));
    }

    #[tokio::test]
    async fn 紀錄_手動執行依結果記錄且不改暫停狀態() {
        let (dir, store) = setup().await;
        let ok_id = add_schedule(
            &store,
            NewSchedule {
                title: "手動",
                kind: "static",
                prompt: "hi",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-10 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        sqlx::query("UPDATE schedules SET paused_at = '2026-08-01 00:00:00' WHERE id = ?")
            .bind(ok_id)
            .execute(store.pool())
            .await
            .unwrap();
        let fail_id = add_schedule(&store, agent_schedule("手動失敗", "2026-08-10 01:00:00")).await;
        let mut backend = FakeBackend::new("x");
        backend.boom = true;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(store.clone(), chat.clone(), Arc::new(backend), dir, None);

        s.execute_now(ok_id).await.unwrap();
        let row = store.get_schedule(ok_id).await.unwrap().unwrap();
        assert_eq!(row.paused_at.as_deref(), Some("2026-08-01 00:00:00"));
        assert_eq!(row.next_run.as_deref(), Some("2026-08-10 01:00:00"));
        assert_eq!(row.last_result.as_deref(), Some("ok"));
        assert!(row.last_run_at.is_some());

        s.execute_now(fail_id).await.unwrap_err();
        let (run_at, result, error) = last_run(&store, fail_id).await;
        assert!(run_at.is_some());
        assert_eq!(result.as_deref(), Some("failed"));
        assert!(error.as_deref().unwrap_or("").contains("agent exploded"));
        assert!(
            chat.texts()
                .iter()
                .any(|t| t.contains("手動失敗") && t.contains("失敗"))
        );
    }

    #[tokio::test]
    async fn 紀錄寫入失敗不影響通知與下一次排程() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        sqlx::query(
            "CREATE TRIGGER block_run_record BEFORE UPDATE OF last_result ON schedules \
             BEGIN SELECT RAISE(ABORT, 'record blocked'); END",
        )
        .execute(store.pool())
        .await
        .unwrap();
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert_eq!(chat.texts(), vec!["起床".to_string()]);
        let next: Option<String> =
            sqlx::query_scalar("SELECT next_run FROM schedules WHERE id = ?")
                .bind(sid)
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(
            next.as_deref(),
            Some("2026-08-03 01:00:00"),
            "next trigger is still scheduled"
        );
    }

    #[tokio::test]
    async fn 暫停中的到期排程不觸發_恢復後才會() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        sqlx::query("UPDATE schedules SET paused_at = '2026-08-01 00:00:00' WHERE id = ?")
            .bind(sid)
            .execute(store.pool())
            .await
            .unwrap();
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert!(chat.texts().is_empty());
        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(row.next_run.as_deref(), Some("2026-08-02 01:00:00"));
        assert_eq!(row.last_result, None);
    }

    fn static_schedule<'a>(title: &'a str) -> NewSchedule<'a> {
        NewSchedule {
            title,
            kind: "static",
            prompt: "起床",
            cron: "0 9 * * *",
            is_recurring: true,
            next_run: "2026-08-02 01:00:00",
            chat_id: "-100",
            ..Default::default()
        }
    }

    #[tokio::test]
    async fn 送不出去_靜態排程記_failed_且錯誤不含_token() {
        let (dir, store) = setup().await;
        let sid = add_schedule(&store, static_schedule("提醒")).await;
        let chat = Arc::new(FakeChat::failing());
        let s = scheduler(
            store.clone(),
            chat,
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let (run_at, result, error) = last_run(&store, sid).await;
        assert_eq!(run_at.as_deref(), Some("2026-08-02 01:00:00"));
        assert_eq!(result.as_deref(), Some("failed"));
        let error = error.unwrap_or_default();
        assert!(error.contains("chat not found"), "{error}");
        assert!(
            !error.contains(FAKE_TOKEN) && !error.contains("AAFsecret"),
            "{error}"
        );
        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(
            row.next_run.as_deref(),
            Some("2026-08-03 01:00:00"),
            "next_run 照常推進"
        );
        assert_eq!(row.status, "active");
    }

    #[tokio::test]
    async fn 送不出去_手動執行靜態排程記_failed() {
        let (dir, store) = setup().await;
        let sid = add_schedule(&store, static_schedule("提醒")).await;
        let s = scheduler(
            store.clone(),
            Arc::new(FakeChat::failing()),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.execute_now(sid).await.unwrap();
        let (_, result, error) = last_run(&store, sid).await;
        assert_eq!(result.as_deref(), Some("failed"));
        assert!(error.unwrap_or_default().contains("chat not found"));
    }

    #[tokio::test]
    async fn 送不出去_agent_文字與降級重送都失敗記_failed() {
        let (dir, store) = setup().await;
        let sid = add_schedule(&store, agent_schedule("摘要", "2026-08-02 01:00:00")).await;
        let relay = Arc::new(crate::mcp::relay::ReplyRelay::new());
        let mcp = spawn_scheduler_mcp(relay.clone(), &store).await;
        relay.put("-100", None, "今日摘要", "plain");
        let chat = Arc::new(FakeChat::failing());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(FakeBackend::new("")),
            dir,
            Some(mcp),
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let (_, result, error) = last_run(&store, sid).await;
        assert_eq!(result.as_deref(), Some("failed"));
        let error = error.unwrap_or_default();
        assert!(
            error.contains("chat not found") && !error.contains(FAKE_TOKEN),
            "{error}"
        );
        assert_eq!(
            chat.send_attempts.load(Ordering::SeqCst),
            2,
            "原樣送出一次、降級 Plain 一次，不再重試"
        );
    }

    #[tokio::test]
    async fn 送不出去_agent_檔案與通知都失敗記_failed() {
        let (dir, store) = setup().await;
        std::fs::create_dir_all(dir.join("web")).unwrap();
        let proj_file = dir.join("web").join("out.pdf");
        std::fs::write(&proj_file, b"%PDF").unwrap();
        let sid = add_schedule(&store, agent_schedule("送檔", "2026-08-02 01:00:00")).await;
        let relay = Arc::new(crate::mcp::relay::ReplyRelay::new());
        let mcp = spawn_scheduler_mcp(relay.clone(), &store).await;
        let mut backend = FakeBackend::new("");
        backend.relay_on_prompt = Some((
            relay,
            "-100".into(),
            proj_file.to_string_lossy().to_string(),
        ));
        let s = scheduler(
            store.clone(),
            Arc::new(FakeChat::failing()),
            Arc::new(backend),
            dir,
            Some(mcp),
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert_eq!(last_run(&store, sid).await.1.as_deref(), Some("failed"));
    }

    #[tokio::test]
    async fn 檔案送不出去但聊天收到說明仍記_ok() {
        let (dir, store) = setup().await;
        std::fs::create_dir_all(dir.join("web")).unwrap();
        let proj_file = dir.join("web").join("out.pdf");
        std::fs::write(&proj_file, b"%PDF").unwrap();
        let sid = add_schedule(&store, agent_schedule("送檔", "2026-08-02 01:00:00")).await;
        let relay = Arc::new(crate::mcp::relay::ReplyRelay::new());
        let mcp = spawn_scheduler_mcp(relay.clone(), &store).await;
        let mut backend = FakeBackend::new("");
        backend.relay_on_prompt = Some((
            relay,
            "-100".into(),
            proj_file.to_string_lossy().to_string(),
        ));
        let chat = Arc::new(FakeChat::failing_files());
        let s = scheduler(
            store.clone(),
            chat.clone(),
            Arc::new(backend),
            dir,
            Some(mcp),
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert!(chat.texts().iter().any(|t| t.contains("檔案送出失敗")));
        assert_eq!(last_run(&store, sid).await.1.as_deref(), Some("ok"));
    }

    #[tokio::test]
    async fn 失敗通知送不出去只記_log_不重試且記錄原失敗() {
        let (dir, store) = setup().await;
        let sid = add_schedule(&store, agent_schedule("每日測試", "2026-08-02 01:00:00")).await;
        let chat = Arc::new(FakeChat::failing());
        let mut backend = FakeBackend::new("x");
        backend.boom = true;
        let s = scheduler(store.clone(), chat.clone(), Arc::new(backend), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert_eq!(
            chat.send_attempts.load(Ordering::SeqCst),
            1,
            "失敗通知只送一次"
        );
        let (_, result, error) = last_run(&store, sid).await;
        assert_eq!(result.as_deref(), Some("failed"));
        assert!(error.unwrap_or_default().contains("agent exploded"));
    }

    #[test]
    fn 錯誤文字中的_bot_token_會被遮蔽() {
        let text = format!(
            "error sending request for url (https://api.telegram.org/bot{FAKE_TOKEN}/sendMessage): x; raw {FAKE_TOKEN}"
        );
        let redacted = redact_bot_token(&text);
        assert!(
            !redacted.contains(FAKE_TOKEN) && !redacted.contains("AAFsecret"),
            "{redacted}"
        );
        assert!(
            redacted.contains("api.telegram.org") && redacted.contains("/sendMessage"),
            "{redacted}"
        );
        assert_eq!(redact_bot_token("chat not found"), "chat not found");
    }

    #[test]
    fn 錯誤摘要截到_500_字() {
        let long = "錯".repeat(800);
        let summary = summarize_error(&long);
        assert_eq!(summary.chars().count(), 500);
        assert_eq!(summarize_error("短"), "短");
    }

    #[tokio::test]
    async fn 只_relay_files_算成功並送檔() {
        let (dir, store) = setup().await;
        std::fs::create_dir_all(dir.join("web")).unwrap();
        let proj_file = dir.join("web").join("out.pdf");
        std::fs::write(&proj_file, b"%PDF").unwrap();
        add_schedule(
            &store,
            NewSchedule {
                title: "送檔",
                kind: "agent",
                prompt: "產出報表",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let relay = Arc::new(crate::mcp::relay::ReplyRelay::new());
        let mcp = spawn_scheduler_mcp(relay.clone(), &store).await;
        let path = proj_file.to_string_lossy().to_string();
        let mut backend = FakeBackend::new("");
        backend.relay_on_prompt = Some((relay, "-100".into(), path));
        let backend = Arc::new(backend);
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(store, chat.clone(), backend, dir, Some(mcp));
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        assert!(chat.texts().is_empty(), "file-only must not fail headline");
        let files = chat.sent_files();
        assert_eq!(files.len(), 1);
        assert!(files[0].1.replace('\\', "/").ends_with("out.pdf"));
    }

    #[tokio::test]
    async fn report_relayed_只有_files_也會送檔() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "送檔",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let row = one_row(&store).await;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        let relayed = crate::mcp::relay::RelayedReply {
            text: String::new(),
            format: "plain".into(),
            files: vec![crate::mcp::relay::RelayedFile {
                path: "/proj/out.pdf".into(),
                caption: "附檔".into(),
            }],
        };
        s.report_relayed(&row, &relayed).await.unwrap();
        assert!(chat.texts().is_empty());
        assert_eq!(chat.sent_files().len(), 1);
    }

    #[tokio::test]
    async fn 成功時原樣送出_html_不加_header() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "摘要",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let row = one_row(&store).await;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        let relayed = crate::mcp::relay::RelayedReply {
            text: "<b>標題</b>".into(),
            format: "html".into(),
            files: vec![],
        };
        s.report_relayed(&row, &relayed).await.unwrap();

        assert_eq!(chat.texts(), vec!["<b>標題</b>".to_string()]);
        assert_eq!(chat.formats(), vec![MessageFormat::Html]);
    }

    #[tokio::test]
    async fn 格式被拒時降級_plain_重送並說明() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "摘要",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let row = one_row(&store).await;
        let chat = Arc::new(FakeChat::rejecting_non_plain());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        let relayed = crate::mcp::relay::RelayedReply {
            text: "<div>不合法</div>".into(),
            format: "html".into(),
            files: vec![],
        };
        s.report_relayed(&row, &relayed).await.unwrap();

        let texts = chat.texts();
        assert_eq!(texts.len(), 1);
        assert!(texts[0].contains("被 Telegram 拒絕"));
        assert!(texts[0].contains("<div>不合法</div>"));
        assert_eq!(chat.formats(), vec![MessageFormat::Plain]);
    }

    #[tokio::test]
    async fn richmessage_json錯誤時降級說明區分schema() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "摘要",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let row = one_row(&store).await;
        let chat = Arc::new(FakeChat::rejecting_rich_json());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        let relayed = crate::mcp::relay::RelayedReply {
            text: r#"[{"type":"heading","level":1,"text":"晨報"}]"#.into(),
            format: "richMessage".into(),
            files: vec![],
        };
        s.report_relayed(&row, &relayed).await.unwrap();

        let texts = chat.texts();
        assert_eq!(texts.len(), 1);
        assert!(
            texts[0].contains("JSON／schema 不正確"),
            "should distinguish schema errors: {}",
            texts[0]
        );
        assert!(!texts[0].contains("被 Telegram 拒絕"));
        assert!(texts[0].contains(r#""type":"heading""#));
        assert_eq!(chat.formats(), vec![MessageFormat::Plain]);
    }

    #[tokio::test]
    async fn 沒有呼叫_send_message_視為失敗並附_transcript() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "摘要",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("我先講一下…")),
            dir,
            None,
        );
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let texts = chat.texts();
        assert_eq!(texts.len(), 1);
        assert!(texts[0].contains("failed：agent 沒有呼叫 send_message"));
        assert!(texts[0].contains("我先講一下…"));
        assert_eq!(chat.formats(), vec![MessageFormat::Plain]);
    }

    #[tokio::test]
    async fn 失敗訊息內文為空時給明確佔位() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "摘要",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let row = one_row(&store).await;
        let chat = Arc::new(FakeChat::new());
        let s = scheduler(
            store,
            chat.clone(),
            Arc::new(FakeBackend::new("x")),
            dir,
            None,
        );
        s.report_plain(&row, "failed：stop_reason=refusal", "   ")
            .await
            .unwrap();

        assert!(chat.texts()[0].contains("（agent 沒有輸出文字）"));
    }

    fn schedule_gate(writable: bool, is_self: bool) -> ScheduleGate {
        ScheduleGate {
            writable,
            is_self,
            allowed_titles: Arc::new(schedule_allowed_titles("telebrain")),
        }
    }

    #[tokio::test]
    async fn 排程只放行白名單工具與唯讀_web() {
        let gate = schedule_gate(false, false);
        assert!(
            gate.on_permission(PermissionAsk {
                kind: "".into(),
                title: "Running: @telebrain/mytodo_list".into(),
                command: None,
                raw: Default::default(),
            })
            .await
        );
        assert!(
            gate.on_permission(PermissionAsk {
                kind: "other".into(),
                title: "mcp__telebrain__send_message".into(),
                command: None,
                raw: Default::default(),
            })
            .await
        );
        assert!(
            gate.on_permission(PermissionAsk {
                kind: "other".into(),
                title: "Searching the web".into(),
                command: None,
                raw: Default::default(),
            })
            .await
        );
        assert!(
            !gate
                .on_permission(PermissionAsk {
                    kind: "other".into(),
                    title: "Running: @evil/project_list".into(),
                    command: None,
                    raw: Default::default(),
                })
                .await
        );
        assert!(
            !gate
                .on_permission(PermissionAsk {
                    kind: "".into(),
                    title: "Running: $urls = @{}".into(),
                    command: None,
                    raw: Default::default(),
                })
                .await
        );
    }

    #[tokio::test]
    async fn 排程唯讀專案仍拒_shell_寫入() {
        let gate = schedule_gate(false, false);
        assert!(
            !gate
                .on_permission(PermissionAsk {
                    kind: "execute".into(),
                    title: "Bash".into(),
                    command: Some("rm -rf /".into()),
                    raw: Default::default(),
                })
                .await
        );
        assert!(
            !gate
                .on_permission(PermissionAsk {
                    kind: "edit".into(),
                    title: "Edit".into(),
                    command: Some("foo.py".into()),
                    raw: Default::default(),
                })
                .await
        );
    }

    #[tokio::test]
    async fn agent_model_覆蓋_catalog() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "跑測試",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                agent_model: Some("override-model"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat, backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert_eq!(
            backend.opens.lock().unwrap()[0].model.as_deref(),
            Some("override-model")
        );
    }

    #[tokio::test]
    async fn 連續兩次觸發不共享_session() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "跑測試",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store.clone(), chat, backend.clone(), dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        sqlx::query("UPDATE schedules SET next_run = '2026-08-03 01:00:00'")
            .execute(store.pool())
            .await
            .unwrap();
        s.tick(at("2026-08-03 01:00")).await.unwrap();

        assert_eq!(backend.opens.lock().unwrap().len(), 2);
        let session_count: i64 = sqlx::query_scalar("SELECT count(*) FROM sessions")
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(session_count, 0);
    }

    #[tokio::test]
    async fn agent_例外會發失敗通知且標明排程() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "每日測試",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let mut backend = FakeBackend::new("x");
        backend.boom = true;
        let backend = Arc::new(backend);
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert!(
            chat.texts()
                .iter()
                .any(|t| t.contains("每日測試") && t.contains("失敗"))
        );
    }

    #[tokio::test]
    async fn agent_逾時走_report_failure_且不改_status_next_run() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "逾時排程",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-10 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let before_next: Option<String> =
            sqlx::query_scalar("SELECT next_run FROM schedules WHERE id = ?")
                .bind(sid)
                .fetch_one(store.pool())
                .await
                .unwrap();
        let chat = Arc::new(FakeChat::new());
        let mut backend = FakeBackend::new("x");
        backend.timeout = true;
        let backend = Arc::new(backend);
        let s = scheduler(store.clone(), chat.clone(), backend, dir, None);

        // execute_now 不推進 lifecycle；逾時仍應通知 chat。
        let err = s.execute_now(sid).await.unwrap_err();
        assert!(err.contains("逾時"), "{err}");
        assert!(err.contains("60"), "{err}");
        assert!(err.contains("清理"), "{err}");
        assert!(
            chat.texts()
                .iter()
                .any(|t| t.contains("逾時排程") && t.contains("失敗")),
            "{:?}",
            chat.texts()
        );

        let status: String = sqlx::query_scalar("SELECT status FROM schedules WHERE id = ?")
            .bind(sid)
            .fetch_one(store.pool())
            .await
            .unwrap();
        let after_next: Option<String> =
            sqlx::query_scalar("SELECT next_run FROM schedules WHERE id = ?")
                .bind(sid)
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(status, "active");
        assert_eq!(after_next, before_next);
    }

    #[tokio::test]
    async fn fire_逾時仍送失敗通知() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "逾時觸發",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let mut backend = FakeBackend::new("x");
        backend.timeout = true;
        let backend = Arc::new(backend);
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert!(
            chat.texts()
                .iter()
                .any(|t| t.contains("逾時觸發") && t.contains("失敗")),
            "{:?}",
            chat.texts()
        );
    }

    #[tokio::test]
    async fn once_失敗後仍變_done() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "x",
                cron: "2026-08-02 09:00",
                is_recurring: false,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let mut backend = FakeBackend::new("x");
        backend.boom = true;
        let backend = Arc::new(backend);
        let s = scheduler(store.clone(), chat, backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        let status: String = sqlx::query_scalar("SELECT status FROM schedules WHERE id = ?")
            .bind(sid)
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(status, "done");
    }

    #[tokio::test]
    async fn recurring_失敗後維持_active() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "agent",
                prompt: "x",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                project_id: Some(1),
                agent_type: Some("claude-code"),
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let mut backend = FakeBackend::new("x");
        backend.boom = true;
        let backend = Arc::new(backend);
        let s = scheduler(store.clone(), chat, backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        let status: String = sqlx::query_scalar("SELECT status FROM schedules WHERE id = ?")
            .bind(sid)
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(status, "active");
    }

    #[tokio::test]
    async fn 一筆壞掉不影響其他排程() {
        let (dir, store) = setup().await;
        add_schedule(
            &store,
            NewSchedule {
                title: "壞的",
                kind: "static",
                prompt: "壞的",
                cron: "這不是 cron",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "第二筆",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert!(chat.texts().iter().any(|t| t == "第二筆"));
    }

    #[tokio::test]
    async fn 已取消的排程不會被撿走() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;
        store.cancel_schedule(sid).await.unwrap();
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store, chat.clone(), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();
        assert!(chat.texts().is_empty());
    }

    #[tokio::test]
    async fn 先推進時間再執行動作即使送訊息失敗() {
        let (dir, store) = setup().await;
        let sid = add_schedule(
            &store,
            NewSchedule {
                title: "提醒",
                kind: "static",
                prompt: "起床",
                cron: "0 9 * * *",
                is_recurring: true,
                next_run: "2026-08-02 01:00:00",
                chat_id: "-100",
                ..Default::default()
            },
        )
        .await;

        struct ExplodingChat;
        #[async_trait]
        impl ChatAdapter for ExplodingChat {
            fn max_message_length(&self) -> usize {
                4096
            }
            async fn start(&self) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            async fn stop(&self) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            async fn preflight(&self, _c: &str) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            fn listen(&self) -> BoxStream<'static, crate::chat::IncomingMessage> {
                Box::pin(futures::stream::empty())
            }
            async fn send(
                &self,
                _c: &str,
                _t: &str,
                _th: Option<&str>,
                _r: Option<&str>,
                _f: MessageFormat,
            ) -> Result<String, crate::chat::ChatError> {
                Err(crate::chat::ChatError::Other(anyhow::anyhow!(
                    "Telegram 掛了"
                )))
            }
            async fn edit(
                &self,
                _c: &str,
                _m: &str,
                _t: &str,
                _f: MessageFormat,
            ) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            async fn delete_message(
                &self,
                _c: &str,
                _m: &str,
            ) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            async fn send_file(
                &self,
                _c: &str,
                _p: &str,
                _th: Option<&str>,
                _cap: Option<&str>,
            ) -> Result<String, crate::chat::ChatError> {
                Ok("2".into())
            }
            async fn open_thread(
                &self,
                _c: &str,
                _t: &str,
            ) -> Result<String, crate::chat::ChatError> {
                Ok("t".into())
            }
            async fn close_thread(&self, _c: &str, _t: &str) -> Result<(), crate::chat::ChatError> {
                Ok(())
            }
            async fn ask(
                &self,
                _c: &str,
                _q: &str,
                _ch: &[crate::chat::Choice],
                _th: Option<&str>,
                _to: f64,
            ) -> Result<Option<String>, crate::chat::ChatError> {
                Ok(None)
            }
        }

        let backend = Arc::new(FakeBackend::new("x"));
        let s = scheduler(store.clone(), Arc::new(ExplodingChat), backend, dir, None);
        s.tick(at("2026-08-02 01:00")).await.unwrap();

        let row = store.due_schedules("2099-01-01 00:00:00").await.unwrap();
        let row = row.iter().find(|r| r.id == sid).unwrap();
        assert_eq!(row.next_run.as_deref(), Some("2026-08-03 01:00:00"));
    }

    #[test]
    fn 排程預設值撐得住() {
        let c = SchedulerConfig::default();
        assert!(c.poll_interval_seconds > 0);
        assert_eq!(c.timezone, "Asia/Taipei");
        assert!(c.max_lateness_minutes * 60 > c.poll_interval_seconds * 4);
    }
}
