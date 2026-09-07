//! 非阻塞 MCP 交辦後的延遲追蹤 runner。
//!
//! 與 `schedules` 完全分離：只 tick `followups` 表。執行語意對齊排程 agent
//! （全新 session、bypass 權限閘、hybrid 附加 telebrain MCP），但資料來源不同。

use std::collections::HashSet;
use std::path::{Path, PathBuf};
use std::sync::Arc;

use async_trait::async_trait;
use chrono::{DateTime, Duration, Utc};

use crate::agents::base::{
    AgentEvent, EventSink, McpServerRef, OpenSessionOptions, PermissionAsk, PermissionGate,
    SessionMode,
};
use crate::agents::resolve::ResolveAgentError;
use crate::brain::{SessionBackendBuilder, action_for_kind, fit, strip_mcp_suffix};
use crate::chat::{ChatAdapter, MessageFormat};
use crate::db::settings::load_enabled_agent;
use crate::db::store::{
    FOLLOWUP_MAX_ATTEMPTS, FollowupRow, Store,
};
use crate::mcp::tools::{TOOL_NAMES, permission_titles};
use crate::permissions::{Context, Decision, Trigger, decide};
use crate::schedules::SQLITE_FORMAT;

pub struct FollowupRunner {
    store: Arc<Store>,
    chat: Arc<dyn ChatAdapter>,
    mcp: McpServerRef,
    allowed_titles: Arc<HashSet<String>>,
    self_repo: PathBuf,
    session_backend_builder: SessionBackendBuilder,
}

pub struct FollowupRunnerOptions {
    pub store: Arc<Store>,
    pub chat: Arc<dyn ChatAdapter>,
    pub mcp: McpServerRef,
    pub self_repo: PathBuf,
    pub session_backend_builder: SessionBackendBuilder,
}

impl FollowupRunner {
    pub fn new(opts: FollowupRunnerOptions) -> Self {
        let allowed_titles = Arc::new(followup_allowed_titles(&opts.mcp.name));
        Self {
            store: opts.store,
            chat: opts.chat,
            mcp: opts.mcp,
            allowed_titles,
            self_repo: opts.self_repo,
            session_backend_builder: opts.session_backend_builder,
        }
    }

    pub async fn tick(&self, now: DateTime<Utc>) -> anyhow::Result<()> {
        let due = self
            .store
            .due_followups(&now.format(SQLITE_FORMAT).to_string())
            .await?;
        for row in due {
            if let Err(err) = self.fire(&row, now).await {
                tracing::error!(id = row.id, ?err, "followup 執行失敗");
                let _ = self
                    .store
                    .add_audit_log(&format!("[followup #{} 錯誤] {err:?}", row.id))
                    .await;
                self.after_attempt(&row, now).await?;
            }
        }
        Ok(())
    }

    async fn fire(&self, row: &FollowupRow, now: DateTime<Utc>) -> anyhow::Result<()> {
        tracing::info!(id = row.id, due_at = %row.next_run, "followup 觸發");
        if let Err(err) = self.run_agent(row).await {
            self.report_failure(row, &err).await;
            self.after_attempt(row, now).await?;
            return Ok(());
        }
        // agent 結束後若仍 active → 未 complete，推進下一槍
        let current = self.store.get_followup(row.id).await?;
        if current.as_ref().is_some_and(|r| r.status == "active") {
            self.after_attempt(row, now).await?;
        }
        Ok(())
    }

    async fn after_attempt(&self, row: &FollowupRow, now: DateTime<Utc>) -> anyhow::Result<()> {
        let next_run = (now + Duration::seconds(row.interval_seconds))
            .format(SQLITE_FORMAT)
            .to_string();
        let advanced = self
            .store
            .advance_incomplete(row.id, &next_run)
            .await?
            .ok_or_else(|| anyhow::anyhow!("followup #{} 無法 advance", row.id))?;
        if advanced.attempt_count >= FOLLOWUP_MAX_ATTEMPTS {
            if self.store.abandon_at_limit(row.id).await? {
                self.report(
                    row,
                    &format!(
                        "followup #{}（{}）已放棄：連續 {} 次未完成。",
                        row.id, row.title, FOLLOWUP_MAX_ATTEMPTS
                    ),
                )
                .await;
            }
        }
        Ok(())
    }

    async fn run_agent(&self, row: &FollowupRow) -> anyhow::Result<()> {
        let cfg = load_enabled_agent(self.store.pool(), &row.agent_type).await?;
        let backend = (self.session_backend_builder)(&cfg)
            .map_err(|e: ResolveAgentError| anyhow::anyhow!("{e}"))?;
        let model = row.agent_model.clone().or_else(|| cfg.model.clone());
        let effort = cfg.effort.clone();

        let project = match row.project_id {
            Some(id) => Some(self.store.get_project(id).await?.ok_or_else(|| {
                anyhow::anyhow!("followup #{} 指向的專案不見了或被停用了", row.id)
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
                mode: SessionMode::Ask,
                on_event: Arc::new(TranscriptSink {
                    transcript: transcript.clone(),
                }),
                on_permission: Arc::new(FollowupGate {
                    writable,
                    is_self,
                    allowed_titles: self.allowed_titles.clone(),
                }),
                model,
                effort,
                mcp_servers: vec![self.mcp.clone()],
            })
            .await
            .map_err(anyhow::Error::from)?;

        let result = session.prompt(&followup_prompt(row, &self.mcp.name)).await;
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

        // 完成路徑：followup_complete 已標 done；若有 relay 內容照樣送出
        let current = self.store.get_followup(row.id).await?;
        let completed = current.as_ref().is_some_and(|r| r.status == "done");

        if finished.stop_reason != "end_turn" && !completed {
            self.report_plain(
                row,
                &format!("failed：stop_reason={}", finished.stop_reason),
                &transcript,
            )
            .await;
            return Ok(());
        }

        if let Some(relayed) = relayed {
            self.report_relayed(row, &relayed).await;
        } else if completed {
            if let Some(summary) = current.and_then(|r| r.result_summary) {
                self.report(row, &summary).await;
            }
        }
        // 未 complete 且無 relay：過程可選失敗摘要；不標 done
        Ok(())
    }

    async fn report_failure(&self, row: &FollowupRow, err: &anyhow::Error) {
        let msg = if let Some(crate::agents::base::AgentError::Timeout { phase, secs }) =
            err.downcast_ref::<crate::agents::base::AgentError>()
        {
            format!(
                "followup #{}（{}）執行逾時（{phase}，超過 {secs} 秒無回應）。",
                row.id, row.title
            )
        } else {
            format!("followup #{}（{}）執行失敗：{err}", row.id, row.title)
        };
        self.report(row, &msg).await;
    }

    async fn report(&self, row: &FollowupRow, text: &str) {
        let text = fit(text, self.chat.max_message_length());
        let _ = self
            .chat
            .send(
                &row.chat_id,
                &text,
                row.message_thread_id.as_deref(),
                None,
                MessageFormat::Plain,
            )
            .await;
    }

    async fn report_plain(&self, row: &FollowupRow, headline: &str, body: &str) {
        let text = if body.trim().is_empty() {
            headline.to_string()
        } else {
            format!("{headline}\n\n{body}")
        };
        self.report(row, &text).await;
    }

    async fn report_relayed(&self, row: &FollowupRow, relayed: &crate::mcp::relay::RelayedReply) {
        let format = match relayed.format.as_str() {
            "markdown" => MessageFormat::Markdown,
            "html" => MessageFormat::Html,
            "richMessage" => MessageFormat::RichMessage,
            _ => MessageFormat::Plain,
        };
        if !relayed.text.trim().is_empty() {
            let text = fit(&relayed.text, self.chat.max_message_length());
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
                    tracing::warn!(id = row.id, ?err, "followup 輸出送出失敗，降級 Plain");
                    self.report_plain(row, "格式被拒絕，以純文字重送", &relayed.text)
                        .await;
                }
            }
        }
        for file in &relayed.files {
            let _ = self
                .chat
                .send_file(
                    &row.chat_id,
                    &file.path,
                    row.message_thread_id.as_deref(),
                    Some(file.caption.as_str()).filter(|s| !s.is_empty()),
                )
                .await;
        }
    }
}

fn followup_prompt(row: &FollowupRow, mcp_name: &str) -> String {
    let thread = match row.message_thread_id.as_deref() {
        Some(tid) if !tid.is_empty() => format!("，thread={tid}"),
        _ => "，不要帶 thread".to_string(),
    };
    format!(
        "這是 followup 自動追蹤（id={}），沒有人在線上：不要提問、不要要求確認。\n\
         用可用工具查進度；過程進度用 {mcp_name} 的 send_message 回報（chat_id={}{thread}）。\n\
         判定完成時必須呼叫 {mcp_name} 的 followup_complete，帶 followup_id={} 與 result_summary。\n\
         權限詢問一律視為拒絕，不要等人回答。\n\n\
         ---\n\n{}",
        row.id, row.chat_id, row.id, row.prompt
    )
}

fn followup_allowed_titles(server: &str) -> HashSet<String> {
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

fn paths_equal(a: &Path, b: &Path) -> bool {
    match (a.canonicalize(), b.canonicalize()) {
        (Ok(x), Ok(y)) => x == y,
        _ => a == b,
    }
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

struct FollowupGate {
    writable: bool,
    is_self: bool,
    allowed_titles: Arc<HashSet<String>>,
}

#[async_trait]
impl PermissionGate for FollowupGate {
    async fn on_permission(&self, ask: PermissionAsk) -> bool {
        if self.allowed_titles.contains(&ask.title) {
            return true;
        }
        if ask.kind.is_empty() || ask.kind == "other" {
            return false;
        }
        let action = action_for_kind(&ask.kind);
        let mut ctx = Context::new(action, Trigger::Schedule, self.writable);
        ctx.is_self = self.is_self;
        decide(ctx) == Decision::Allow
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::agents::base::{
        AgentBackend, AgentResult, AgentSession, Finished, SessionMode,
    };
    use crate::config::AgentConfig;
    use crate::db::userdata::UserDataStore;
    use async_trait::async_trait;
    use futures::stream::BoxStream;
    use std::sync::atomic::{AtomicUsize, Ordering};

    struct FakeBackend {
        n: AtomicUsize,
        reply: String,
        boom: bool,
        opens: std::sync::Mutex<Vec<OpenSessionOptions>>,
    }
    impl FakeBackend {
        fn new(reply: &str) -> Self {
            Self {
                n: AtomicUsize::new(0),
                reply: reply.to_string(),
                boom: false,
                opens: std::sync::Mutex::new(Vec::new()),
            }
        }
    }
    #[async_trait]
    impl AgentBackend for FakeBackend {
        async fn open_session(
            &self,
            opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            let n = self.n.fetch_add(1, Ordering::SeqCst) + 1;
            let session = FakeSession {
                id: format!("sess-{n}"),
                reply: self.reply.clone(),
                boom: self.boom,
                sink: opts.on_event.clone(),
            };
            self.opens.lock().unwrap().push(opts);
            Ok(Box::new(session))
        }
        async fn resume_session(
            &self,
            _session_id: &str,
            _opts: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            panic!("followup 不得 resume")
        }
        async fn aclose(&self) {}
    }

    struct FakeSession {
        id: String,
        reply: String,
        boom: bool,
        sink: Arc<dyn EventSink>,
    }
    #[async_trait]
    impl AgentSession for FakeSession {
        fn session_id(&self) -> &str {
            &self.id
        }
        async fn prompt(&self, _text: &str) -> AgentResult<Finished> {
            if self.boom {
                return Err(crate::agents::base::AgentError::Other(anyhow::anyhow!(
                    "boom"
                )));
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

    struct FakeChat {
        sent: std::sync::Mutex<Vec<(String, String, Option<String>)>>,
    }
    impl FakeChat {
        fn new() -> Self {
            Self {
                sent: std::sync::Mutex::new(Vec::new()),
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
        async fn preflight(&self, _: &str) -> Result<(), crate::chat::ChatError> {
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
            _: Option<&str>,
            _: MessageFormat,
        ) -> Result<String, crate::chat::ChatError> {
            self.sent.lock().unwrap().push((
                conversation_id.to_string(),
                text.to_string(),
                thread_id.map(str::to_string),
            ));
            Ok("1".into())
        }
        async fn edit(
            &self,
            _: &str,
            _: &str,
            _: &str,
            _: MessageFormat,
        ) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn delete_message(&self, _: &str, _: &str) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn send_file(
            &self,
            _: &str,
            _: &str,
            _: Option<&str>,
            _: Option<&str>,
        ) -> Result<String, crate::chat::ChatError> {
            Ok("2".into())
        }
        async fn open_thread(&self, _: &str, _: &str) -> Result<String, crate::chat::ChatError> {
            Ok("t1".into())
        }
        async fn close_thread(&self, _: &str, _: &str) -> Result<(), crate::chat::ChatError> {
            Ok(())
        }
        async fn ask(
            &self,
            _: &str,
            _: &str,
            _: &[crate::chat::Choice],
            _: Option<&str>,
            _: f64,
        ) -> Result<Option<String>, crate::chat::ChatError> {
            Ok(None)
        }
    }

    async fn setup() -> (std::path::PathBuf, Arc<Store>) {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-followup-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Arc::new(Store::connect(dir.join("t.db")).await.unwrap());
        (dir, store)
    }

    async fn seed_agent(store: &Store, name: &str) {
        sqlx::query(
            "INSERT OR REPLACE INTO agents \
             (name, profile, command, args_json, model, effort, good_at, enabled) \
             VALUES (?, 'claude-code', 'claude-agent-acp', '[]', 'catalog-model', NULL, '', 1)",
        )
        .bind(name)
        .execute(store.pool())
        .await
        .unwrap();
    }

    async fn add_followup(
        store: &Store,
        title: &str,
        prompt: &str,
        next_run: &str,
        agent_type: &str,
        attempt_count: i64,
    ) -> i64 {
        seed_agent(store, agent_type).await;
        let ud = UserDataStore::new(store.pool().clone());
        let id = ud
            .add_followup(
                title,
                prompt,
                "-100",
                Some("9"),
                agent_type,
                None,
                None,
                next_run,
                300,
            )
            .await
            .unwrap();
        if attempt_count > 0 {
            sqlx::query("UPDATE followups SET attempt_count = ? WHERE id = ?")
                .bind(attempt_count)
                .bind(id)
                .execute(store.pool())
                .await
                .unwrap();
        }
        id
    }

    fn runner(
        store: Arc<Store>,
        chat: Arc<dyn ChatAdapter>,
        backend: Arc<FakeBackend>,
        self_repo: std::path::PathBuf,
    ) -> FollowupRunner {
        let builder_backend = backend.clone();
        FollowupRunner::new(FollowupRunnerOptions {
            store,
            chat,
            mcp: McpServerRef {
                name: "telebrain".into(),
                url: "http://127.0.0.1:9/mcp".into(),
                token: "t".into(),
            },
            self_repo,
            session_backend_builder: Arc::new(move |_cfg: &AgentConfig| {
                Ok(builder_backend.clone() as Arc<dyn crate::agents::base::AgentBackend>)
            }),
        })
    }

    fn at(text: &str) -> DateTime<Utc> {
        chrono::NaiveDateTime::parse_from_str(text, "%Y-%m-%d %H:%M")
            .unwrap()
            .and_utc()
    }

    #[tokio::test]
    async fn due_followup_開全新_agent_且附_telebrain_mcp() {
        let (dir, store) = setup().await;
        add_followup(
            &store,
            "查 job",
            "查 job-1",
            "2026-09-06 12:00:00",
            "claude-code",
            0,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let r = runner(store.clone(), chat, backend.clone(), dir);
        r.tick(at("2026-09-06 12:00")).await.unwrap();

        let opens = backend.opens.lock().unwrap();
        assert_eq!(opens.len(), 1);
        assert_eq!(opens[0].mode, SessionMode::Ask);
        assert_eq!(opens[0].mcp_servers.len(), 1);
        assert_eq!(opens[0].mcp_servers[0].name, "telebrain");
        assert!(
            opens[0].mcp_servers.iter().all(|s| s.name == "telebrain"),
            "不得注入 user MCP 檔複製的伺服器"
        );
    }

    #[tokio::test]
    async fn 未到期不開_session() {
        let (dir, store) = setup().await;
        add_followup(
            &store,
            "查 job",
            "查",
            "2026-09-06 13:00:00",
            "claude-code",
            0,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let r = runner(store, chat, backend.clone(), dir);
        r.tick(at("2026-09-06 12:00")).await.unwrap();
        assert!(backend.opens.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn prompt_含_followup_id_與原_prompt() {
        let (dir, store) = setup().await;
        let id = add_followup(
            &store,
            "查 job",
            "UNIQUE-PROMPT-XYZ",
            "2026-09-06 12:00:00",
            "claude-code",
            0,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let prompts = Arc::new(std::sync::Mutex::new(Vec::<String>::new()));
        let prompts_for_builder = prompts.clone();
        let r = FollowupRunner::new(FollowupRunnerOptions {
            store: store.clone(),
            chat,
            mcp: McpServerRef {
                name: "telebrain".into(),
                url: "http://127.0.0.1:9/mcp".into(),
                token: "t".into(),
            },
            self_repo: dir,
            session_backend_builder: Arc::new(move |_cfg: &AgentConfig| {
                let prompts = prompts_for_builder.clone();
                Ok(Arc::new(PromptRecordingBackend { prompts }) as Arc<dyn AgentBackend>)
            }),
        });

        struct PromptRecordingBackend {
            prompts: Arc<std::sync::Mutex<Vec<String>>>,
        }
        #[async_trait]
        impl AgentBackend for PromptRecordingBackend {
            async fn open_session(
                &self,
                opts: OpenSessionOptions,
            ) -> AgentResult<Box<dyn AgentSession>> {
                Ok(Box::new(CapturingSession {
                    id: "s1".into(),
                    sink: opts.on_event.clone(),
                    prompts: self.prompts.clone(),
                }))
            }
            async fn resume_session(
                &self,
                _: &str,
                _: OpenSessionOptions,
            ) -> AgentResult<Box<dyn AgentSession>> {
                panic!("no resume")
            }
            async fn aclose(&self) {}
        }
        struct CapturingSession {
            id: String,
            sink: Arc<dyn EventSink>,
            prompts: Arc<std::sync::Mutex<Vec<String>>>,
        }
        #[async_trait]
        impl AgentSession for CapturingSession {
            fn session_id(&self) -> &str {
                &self.id
            }
            async fn prompt(&self, text: &str) -> AgentResult<Finished> {
                self.prompts.lock().unwrap().push(text.to_string());
                self.sink
                    .on_event(AgentEvent::TextChunk {
                        text: "ok".into(),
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

        r.tick(at("2026-09-06 12:00")).await.unwrap();
        let recorded = prompts.lock().unwrap();
        assert_eq!(recorded.len(), 1);
        assert!(recorded[0].contains(&format!("id={id}")), "{}", recorded[0]);
        assert!(recorded[0].contains("UNIQUE-PROMPT-XYZ"), "{}", recorded[0]);
        assert!(
            recorded[0].contains("followup_complete"),
            "{}",
            recorded[0]
        );
    }

    #[tokio::test]
    async fn 兩次未_complete_推進_next_run() {
        let (dir, store) = setup().await;
        let id = add_followup(
            &store,
            "查 job",
            "查",
            "2026-09-06 12:00:00",
            "claude-code",
            0,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let r = runner(store.clone(), chat, backend, dir);

        r.tick(at("2026-09-06 12:00")).await.unwrap();
        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.attempt_count, 1);
        assert_eq!(row.status, "active");
        assert_eq!(row.next_run, "2026-09-06 12:05:00");

        r.tick(at("2026-09-06 12:05")).await.unwrap();
        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.attempt_count, 2);
        assert_eq!(row.next_run, "2026-09-06 12:10:00");
    }

    #[tokio::test]
    async fn 滿限_abandoned_並送失敗通知() {
        let (dir, store) = setup().await;
        let id = add_followup(
            &store,
            "查 job",
            "查",
            "2026-09-06 12:00:00",
            "claude-code",
            FOLLOWUP_MAX_ATTEMPTS - 1,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let backend = Arc::new(FakeBackend::new("x"));
        let r = runner(store.clone(), chat.clone(), backend, dir);
        r.tick(at("2026-09-06 12:00")).await.unwrap();

        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.status, "abandoned");
        assert_eq!(row.attempt_count, FOLLOWUP_MAX_ATTEMPTS);
        let texts = chat.texts();
        assert!(
            texts.iter().any(|t| t.contains("已放棄") && t.contains(&id.to_string())),
            "{texts:?}"
        );
    }

    #[tokio::test]
    async fn complete_後不再_advance() {
        let (dir, store) = setup().await;
        let id = add_followup(
            &store,
            "查 job",
            "查",
            "2026-09-06 12:00:00",
            "claude-code",
            0,
        )
        .await;
        let chat = Arc::new(FakeChat::new());
        let store2 = store.clone();
        let r = FollowupRunner::new(FollowupRunnerOptions {
            store: store.clone(),
            chat,
            mcp: McpServerRef {
                name: "telebrain".into(),
                url: "http://127.0.0.1:9/mcp".into(),
                token: "t".into(),
            },
            self_repo: dir,
            session_backend_builder: Arc::new(move |_cfg: &AgentConfig| {
                let store = store2.clone();
                Ok(Arc::new(CompletingBackend { store, id }) as Arc<dyn AgentBackend>)
            }),
        });

        struct CompletingBackend {
            store: Arc<Store>,
            id: i64,
        }
        #[async_trait]
        impl AgentBackend for CompletingBackend {
            async fn open_session(
                &self,
                opts: OpenSessionOptions,
            ) -> AgentResult<Box<dyn AgentSession>> {
                Ok(Box::new(CompletingSession {
                    id: "s".into(),
                    store: self.store.clone(),
                    followup_id: self.id,
                    sink: opts.on_event.clone(),
                }))
            }
            async fn resume_session(
                &self,
                _: &str,
                _: OpenSessionOptions,
            ) -> AgentResult<Box<dyn AgentSession>> {
                panic!("no")
            }
            async fn aclose(&self) {}
        }
        struct CompletingSession {
            id: String,
            store: Arc<Store>,
            followup_id: i64,
            sink: Arc<dyn EventSink>,
        }
        #[async_trait]
        impl AgentSession for CompletingSession {
            fn session_id(&self) -> &str {
                &self.id
            }
            async fn prompt(&self, _: &str) -> AgentResult<Finished> {
                let ud = UserDataStore::new(self.store.pool().clone());
                ud.complete_followup(self.followup_id, "完成摘要")
                    .await
                    .unwrap();
                self.sink
                    .on_event(AgentEvent::TextChunk {
                        text: "done".into(),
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

        r.tick(at("2026-09-06 12:00")).await.unwrap();
        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.status, "done");
        assert_eq!(row.attempt_count, 0);
    }
}
