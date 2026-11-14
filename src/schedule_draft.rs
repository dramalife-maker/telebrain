use std::{
    fs, io,
    path::{Path, PathBuf},
    sync::{
        Arc, Mutex,
        atomic::{AtomicU64, Ordering},
    },
    time::{SystemTime, UNIX_EPOCH},
};

use async_trait::async_trait;
use serde_json::Value;
use sqlx::sqlite::SqlitePool;

use crate::agents::base::{
    AgentEvent, AgentSession, EventSink, OpenSessionOptions, PermissionAsk, PermissionGate,
    SessionMode,
};
use crate::agents::resolve::resolve_enabled_agent;

#[derive(Clone)]
pub struct DraftContext {
    pub local_now: String,
    pub timezone: String,
    pub allowed_chats: Vec<(String, String)>,
    pub home_chat_id: String,
    pub home_thread_id: Option<String>,
    pub agents: Vec<String>,
    pub brain_agent: String,
    pub projects: Vec<String>,
}

#[derive(Debug)]
pub struct ScheduleDraft {
    pub title: String,
    pub kind: String,
    pub prompt: String,
    pub is_recurring: bool,
    pub cron: String,
    pub sphere: String,
    pub chat_id: String,
    pub agent_type: Option<String>,
    pub project: Option<String>,
}

#[derive(Debug)]
pub enum DraftError {
    Declined(String),
    Failed(String),
}

#[async_trait]
pub trait ScheduleDrafter: Send + Sync {
    async fn draft(
        &self,
        sentence: &str,
        context: &DraftContext,
    ) -> Result<ScheduleDraft, DraftError>;
}

pub struct AcpScheduleDrafter {
    pool: SqlitePool,
    agent_name: String,
    model: Option<String>,
}

impl AcpScheduleDrafter {
    pub fn new(pool: SqlitePool, agent_name: String, model: Option<String>) -> Self {
        Self {
            pool,
            agent_name,
            model,
        }
    }
}

struct TranscriptSink(Arc<Mutex<Vec<String>>>);

#[async_trait]
impl EventSink for TranscriptSink {
    async fn on_event(&self, event: AgentEvent) {
        if let AgentEvent::TextChunk { text } = event {
            self.0.lock().unwrap().push(text);
        }
    }
}

struct DenyPermissions;

#[async_trait]
impl PermissionGate for DenyPermissions {
    async fn on_permission(&self, _ask: PermissionAsk) -> bool {
        false
    }
}

struct DraftWorkspace {
    path: PathBuf,
}

impl DraftWorkspace {
    fn new() -> io::Result<Self> {
        static NEXT_ID: AtomicU64 = AtomicU64::new(0);
        let root = std::env::temp_dir();
        loop {
            let timestamp = SystemTime::now()
                .duration_since(UNIX_EPOCH)
                .unwrap_or_default()
                .as_nanos();
            let counter = NEXT_ID.fetch_add(1, Ordering::Relaxed);
            let path = root.join(format!(
                "telebrain-schedule-draft-{}-{timestamp}-{counter}",
                std::process::id()
            ));
            match fs::create_dir(&path) {
                Ok(()) => return Ok(Self { path }),
                Err(error) if error.kind() == io::ErrorKind::AlreadyExists => continue,
                Err(error) => return Err(error),
            }
        }
    }

    fn path(&self) -> &Path {
        &self.path
    }
}

impl Drop for DraftWorkspace {
    fn drop(&mut self) {
        if let Err(error) = fs::remove_dir_all(&self.path)
            && error.kind() != io::ErrorKind::NotFound
        {
            tracing::warn!(path = %self.path.display(), %error, "failed to remove schedule draft workspace");
        }
    }
}

fn build_session_options(
    workspace: &DraftWorkspace,
    model: Option<String>,
    effort: Option<String>,
    on_event: Arc<dyn EventSink>,
) -> OpenSessionOptions {
    OpenSessionOptions {
        cwd: workspace.path().to_string_lossy().into_owned(),
        mode: SessionMode::Auto,
        on_event,
        on_permission: Arc::new(DenyPermissions),
        model,
        effort,
        mcp_servers: vec![],
    }
}

struct SessionGuard {
    session: Option<Box<dyn AgentSession>>,
    workspace: Option<DraftWorkspace>,
}

impl SessionGuard {
    fn new(session: Option<Box<dyn AgentSession>>, workspace: DraftWorkspace) -> Self {
        Self {
            session,
            workspace: Some(workspace),
        }
    }

    async fn close(&mut self) {
        if let Some(session) = self.session.as_mut() {
            let _ = session.close().await;
        }
        self.session.take();
        self.workspace.take();
    }
}

impl Drop for SessionGuard {
    fn drop(&mut self) {
        let session = self.session.take();
        let workspace = self.workspace.take();
        if let Some(session) = session
            && let Ok(handle) = tokio::runtime::Handle::try_current()
        {
            handle.spawn(async move {
                let _ = session.cancel().await;
                let _ = session.close().await;
                drop(workspace);
            });
            return;
        }
        drop(workspace);
    }
}

#[async_trait]
impl ScheduleDrafter for AcpScheduleDrafter {
    async fn draft(
        &self,
        sentence: &str,
        context: &DraftContext,
    ) -> Result<ScheduleDraft, DraftError> {
        let resolved = resolve_enabled_agent(&self.pool, &self.agent_name)
            .await
            .map_err(|err| DraftError::Failed(err.to_string()))?;
        let workspace = DraftWorkspace::new().map_err(|err| DraftError::Failed(err.to_string()))?;
        let transcript = Arc::new(Mutex::new(Vec::new()));
        let session = resolved
            .backend
            .open_session(build_session_options(
                &workspace,
                self.model.clone().or(resolved.config.model.clone()),
                resolved.config.effort.clone(),
                Arc::new(TranscriptSink(transcript.clone())),
            ))
            .await
            .map_err(|err| DraftError::Failed(err.to_string()))?;
        let mut guard = SessionGuard::new(Some(session), workspace);
        let result = guard
            .session
            .as_ref()
            .unwrap()
            .prompt(&build_prompt(sentence, context))
            .await;
        guard.close().await;
        result.map_err(|err| DraftError::Failed(err.to_string()))?;
        parse_output(&transcript.lock().unwrap().concat()).map_err(DraftError::Declined)
    }
}

pub fn build_prompt(sentence: &str, context: &DraftContext) -> String {
    let chats = context
        .allowed_chats
        .iter()
        .map(|(id, label)| format!("{id}: {label}"))
        .collect::<Vec<_>>()
        .join("\n");
    format!(
        "請將使用者描述整理成一個排程，只輸出單一 JSON 物件。無法整理時只輸出 {{\"error\":\"原因\"}}。\n目前本地時間：{}\n時區：{}\n允許聊天（id: label）：\n{}\n主場 chat：{}\n主場 thread：{}\n啟用 agent：{}\n大腦 agent：{}\n啟用專案：{}\n未指名聊天時用主場；agent 未指名時用大腦 agent；sphere 不明時用 personal。static 的 prompt 是要傳送的文字，agent 的 prompt 是交給 agent 的指令。使用 recurring cron 五欄式或一次性本地時間 YYYY-MM-DD HH:MM。\n輸出格式：{{\"title\":\"…\",\"kind\":\"static|agent\",\"prompt\":\"…\",\"is_recurring\":true,\"cron\":\"0 9 * * 1\",\"sphere\":\"personal|work\",\"chat_id\":\"…\",\"agent_type\":null,\"project\":null}}\n使用者描述：\n{}",
        context.local_now,
        context.timezone,
        chats,
        context.home_chat_id,
        context.home_thread_id.as_deref().unwrap_or("null"),
        context.agents.join(", "),
        context.brain_agent,
        context.projects.join(", "),
        sentence
    )
}

fn parse_output(text: &str) -> Result<ScheduleDraft, String> {
    let value = extract_first_json_value(text)?;
    if let Some(error) = value.get("error").and_then(Value::as_str) {
        return Err(error.to_string());
    }
    let required = |key: &str| {
        value
            .get(key)
            .and_then(Value::as_str)
            .map(str::to_string)
            .ok_or_else(|| format!("缺少欄位 {key}"))
    };
    let title = required("title")?;
    let kind = required("kind")?;
    let prompt = required("prompt")?;
    let cron = required("cron")?;
    let sphere = required("sphere")?;
    let chat_id = required("chat_id")?;
    for key in ["agent_type", "project"] {
        if value.get(key).is_none() {
            return Err(format!("缺少欄位 {key}"));
        }
        if !value[key].is_null() && !value[key].is_string() {
            return Err(format!("欄位 {key} 格式錯誤"));
        }
    }
    let is_recurring = value
        .get("is_recurring")
        .and_then(Value::as_bool)
        .ok_or_else(|| "缺少欄位 is_recurring".to_string())?;
    Ok(ScheduleDraft {
        title,
        kind,
        prompt,
        is_recurring,
        cron,
        sphere,
        chat_id,
        agent_type: value
            .get("agent_type")
            .and_then(Value::as_str)
            .map(str::to_string),
        project: value
            .get("project")
            .and_then(Value::as_str)
            .map(str::to_string),
    })
}

fn extract_first_json_value(text: &str) -> Result<Value, String> {
    let mut saw_object = false;
    for (start, _) in text.char_indices().filter(|(_, ch)| *ch == '{') {
        let mut depth = 0usize;
        let mut in_string = false;
        let mut escaped = false;
        for (offset, current) in text[start..].char_indices() {
            if in_string {
                if escaped {
                    escaped = false;
                } else if current == '\\' {
                    escaped = true;
                } else if current == '"' {
                    in_string = false;
                }
            } else if current == '"' {
                in_string = true;
            } else if current == '{' {
                depth += 1;
            } else if current == '}' {
                depth = depth.saturating_sub(1);
                if depth == 0 {
                    saw_object = true;
                    let end = start + offset + current.len_utf8();
                    if let Ok(value) = serde_json::from_str::<Value>(&text[start..end]) {
                        return Ok(value);
                    }
                    break;
                }
            }
        }
    }
    if saw_object {
        Err("大腦輸出沒有可解析的 JSON 物件".to_string())
    } else {
        Err("大腦輸出沒有完整 JSON 物件".to_string())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    struct WorkspaceSession {
        workspace: PathBuf,
        closed: Arc<Mutex<bool>>,
    }

    #[async_trait]
    impl AgentSession for WorkspaceSession {
        fn session_id(&self) -> &str {
            "workspace-test"
        }

        async fn prompt(
            &self,
            _text: &str,
        ) -> crate::agents::base::AgentResult<crate::agents::base::Finished> {
            Ok(crate::agents::base::Finished {
                stop_reason: "end_turn".into(),
                total_tokens: None,
            })
        }

        async fn cancel(&self) -> crate::agents::base::AgentResult<()> {
            Ok(())
        }

        async fn close(&self) -> crate::agents::base::AgentResult<()> {
            assert!(self.workspace.is_dir());
            *self.closed.lock().unwrap() = true;
            Ok(())
        }
    }

    #[tokio::test]
    async fn draft_session_options_use_auto_mode_and_workspace_cwd() {
        let workspace = DraftWorkspace::new().unwrap();
        let cwd = workspace.path().to_string_lossy().into_owned();
        let options = build_session_options(
            &workspace,
            None,
            None,
            Arc::new(TranscriptSink(Arc::new(Mutex::new(Vec::new())))),
        );

        assert_eq!(options.mode, SessionMode::Auto);
        assert_eq!(options.cwd, cwd);
        assert!(std::path::Path::new(&options.cwd).is_dir());
        drop(workspace);
    }

    #[tokio::test]
    async fn session_guard_removes_workspace_after_close() {
        let workspace = DraftWorkspace::new().unwrap();
        let path = workspace.path().to_path_buf();
        let closed = Arc::new(Mutex::new(false));
        let session = WorkspaceSession {
            workspace: path.clone(),
            closed: closed.clone(),
        };
        let mut guard = SessionGuard::new(Some(Box::new(session)), workspace);

        guard.close().await;

        assert!(*closed.lock().unwrap());
        assert!(!path.exists());
    }

    #[test]
    fn parses_json_with_surrounding_text() {
        let draft = parse_output("整理如下： {\"title\":\"週報\",\"kind\":\"static\",\"prompt\":\"寫週報\",\"is_recurring\":true,\"cron\":\"0 9 * * 1\",\"sphere\":\"work\",\"chat_id\":\"-100\",\"agent_type\":null,\"project\":null} 完成").unwrap();
        assert_eq!(draft.title, "週報");
    }

    #[test]
    fn skips_unrelated_braces_before_json_object() {
        let draft = parse_output("前言 {不是 JSON} 結果： {\"title\":\"週報\",\"kind\":\"static\",\"prompt\":\"寫週報\",\"is_recurring\":true,\"cron\":\"0 9 * * 1\",\"sphere\":\"work\",\"chat_id\":\"-100\",\"agent_type\":null,\"project\":null}").unwrap();
        assert_eq!(draft.title, "週報");
    }

    #[test]
    fn returns_decline_reason() {
        assert_eq!(
            parse_output("{\"error\":\"看不出時間\"}").unwrap_err(),
            "看不出時間"
        );
    }

    #[test]
    fn rejects_missing_title() {
        assert!(
            parse_output("{\"kind\":\"static\"}")
                .unwrap_err()
                .contains("title")
        );
    }
}
