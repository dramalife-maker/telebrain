//! ACP 實作的 AgentBackend。
//!
//! 對應 Python 版 `agents/acp.py`。跟 Python 版最大的差異：這裡用官方
//! `agent-client-protocol` crate 的 `Client.builder().connect_with(agent, closure)`
//! 模式——整條連線的生命週期綁在那個 closure 上。telebrain 需要跨越多輪、
//! 時間跨度很長的 `.prompt()` 呼叫（使用者在 Telegram 裡分好幾則訊息講話），
//! 所以把這個 closure 常駐成背景 tokio task，`AcpSession::prompt()`／`cancel()`／
//! `close()` 透過 channel 送指令進去、用 oneshot 等回應。
//!
//! 已對照真的 `claude-agent-acp` CLI 跑過驗證（見 `examples/acp_smoke.rs`）：
//! 開 session → 送兩輪跨時間的獨立 `.prompt()`（第二輪能接續第一輪的上下文）
//! → 關閉，全部正常運作。

use std::path::Path;
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use agent_client_protocol::schema::ProtocolVersion;
use agent_client_protocol::schema::v1::{
    ContentBlock, HttpHeader, InitializeRequest, McpServer, McpServerHttp, PromptRequest,
    TextContent,
};
use agent_client_protocol::{AcpAgent, Agent, Client, ConnectionTo};
use async_trait::async_trait;
use tokio::sync::{mpsc, oneshot};
use tokio::task::AbortHandle;

use super::base::{
    AgentBackend, AgentError, AgentEvent, AgentResult, AgentSession, Finished, McpServerRef,
    OpenSessionOptions, PermissionAsk, TimeoutPhase,
};
use super::profile::{AgentProfile, resolve_command};

/// 初始化握手（ready_rx）上限。
const DEFAULT_INIT_TIMEOUT: Duration = Duration::from_secs(60);
/// 單次 prompt idle 上限：距上次 ACP 活動超過此時長才 Timeout。
const DEFAULT_PROMPT_TIMEOUT: Duration = Duration::from_secs(600);

enum Command {
    Prompt {
        text: String,
        reply: oneshot::Sender<AgentResult<Finished>>,
    },
    Cancel {
        reply: oneshot::Sender<AgentResult<()>>,
    },
    Close {
        reply: oneshot::Sender<AgentResult<()>>,
    },
}

pub struct AcpSession {
    session_id: String,
    tx: mpsc::UnboundedSender<Command>,
    abort: AbortHandle,
    prompt_timeout: Duration,
    /// 上次可觀測 ACP 活動（session 通知或 permission 請求）。
    last_activity: Arc<Mutex<Instant>>,
}

fn touch_activity(last_activity: &Arc<Mutex<Instant>>) {
    *last_activity.lock().unwrap() = Instant::now();
}

enum IdleWaitError {
    TimedOut,
    ReplyLost,
}

/// 等到 prompt 完成，或距上次活動超過 `idle`。
async fn await_prompt_idle(
    rx: oneshot::Receiver<AgentResult<Finished>>,
    idle: Duration,
    last_activity: &Arc<Mutex<Instant>>,
) -> Result<AgentResult<Finished>, IdleWaitError> {
    tokio::pin!(rx);
    loop {
        let remaining = {
            let last = *last_activity.lock().unwrap();
            idle.saturating_sub(last.elapsed())
        };
        if remaining.is_zero() {
            return Err(IdleWaitError::TimedOut);
        }
        tokio::select! {
            result = &mut rx => {
                return match result {
                    Ok(inner) => Ok(inner),
                    Err(_) => Err(IdleWaitError::ReplyLost),
                };
            }
            _ = tokio::time::sleep(remaining) => {
                let last = *last_activity.lock().unwrap();
                if last.elapsed() >= idle {
                    return Err(IdleWaitError::TimedOut);
                }
            }
        }
    }
}

fn send_failed() -> AgentError {
    AgentError::Other(anyhow::anyhow!("agent 背景連線已經關閉"))
}

fn reply_lost() -> AgentError {
    AgentError::Other(anyhow::anyhow!(
        "沒收到 agent 背景連線的回應（可能已經關閉）"
    ))
}

fn timeout_err(phase: TimeoutPhase, timeout: Duration) -> AgentError {
    AgentError::Timeout {
        phase,
        secs: timeout.as_secs().max(1),
    }
}

/// Windows：在同目錄（或 `deps/` 的上一層）找 `acp_shim.exe`。
#[cfg(windows)]
fn acp_shim_path() -> std::path::PathBuf {
    if let Ok(exe) = std::env::current_exe()
        && let Some(dir) = exe.parent()
    {
        let same_dir = dir.join("acp_shim.exe");
        if same_dir.is_file() {
            return same_dir;
        }
        if let Some(parent) = dir.parent() {
            let sibling = parent.join("acp_shim.exe");
            if sibling.is_file() {
                return sibling;
            }
        }
    }
    std::path::PathBuf::from("acp_shim.exe")
}

/// 組出實際 spawn 的命令列；Windows 外包一層 `acp_shim`。
fn full_spawn_command(command: &str, spawn_args: Vec<String>) -> Vec<String> {
    let mut full_command = vec![resolve_command(command)];
    full_command.extend(spawn_args);
    #[cfg(windows)]
    {
        let mut wrapped = vec![acp_shim_path().to_string_lossy().into_owned()];
        wrapped.append(&mut full_command);
        wrapped
    }
    #[cfg(not(windows))]
    {
        full_command
    }
}

#[async_trait]
impl AgentSession for AcpSession {
    fn session_id(&self) -> &str {
        &self.session_id
    }

    async fn prompt(&self, text: &str) -> AgentResult<Finished> {
        let (reply, rx) = oneshot::channel();
        self.tx
            .send(Command::Prompt {
                text: text.to_string(),
                reply,
            })
            .map_err(|_| send_failed())?;
        touch_activity(&self.last_activity);
        match await_prompt_idle(rx, self.prompt_timeout, &self.last_activity).await {
            Ok(result) => result,
            Err(IdleWaitError::ReplyLost) => Err(reply_lost()),
            Err(IdleWaitError::TimedOut) => {
                self.abort.abort();
                Err(timeout_err(TimeoutPhase::Prompt, self.prompt_timeout))
            }
        }
    }

    async fn cancel(&self) -> AgentResult<()> {
        let (reply, rx) = oneshot::channel();
        self.tx
            .send(Command::Cancel { reply })
            .map_err(|_| send_failed())?;
        rx.await.map_err(|_| reply_lost())?
    }

    async fn close(&self) -> AgentResult<()> {
        let (reply, rx) = oneshot::channel();
        if self.tx.send(Command::Close { reply }).is_err() {
            self.abort.abort();
            return Ok(());
        }
        match tokio::time::timeout(Duration::from_secs(5), rx).await {
            Ok(Ok(result)) => result,
            _ => {
                self.abort.abort();
                Ok(())
            }
        }
    }
}

fn mcp_payload(servers: &[McpServerRef]) -> Vec<McpServer> {
    servers
        .iter()
        .map(|m| {
            McpServer::Http(
                McpServerHttp::new(m.name.clone(), m.url.clone()).headers(vec![HttpHeader::new(
                    "Authorization",
                    format!("Bearer {}", m.token),
                )]),
            )
        })
        .collect()
}

pub struct AcpBackend {
    command: String,
    args: Vec<String>,
    profile: Arc<dyn AgentProfile>,
    init_timeout: Duration,
    prompt_timeout: Duration,
}

impl AcpBackend {
    pub fn new(
        command: impl Into<String>,
        args: Vec<String>,
        profile: Arc<dyn AgentProfile>,
    ) -> Self {
        Self {
            command: command.into(),
            args,
            profile,
            init_timeout: DEFAULT_INIT_TIMEOUT,
            prompt_timeout: DEFAULT_PROMPT_TIMEOUT,
        }
    }

    /// 覆寫初始化／prompt timeout（測試與診斷用；正式路徑用 `new` 的預設值）。
    pub fn with_timeouts(mut self, init: Duration, prompt: Duration) -> Self {
        self.init_timeout = init;
        self.prompt_timeout = prompt;
        self
    }

    async fn start(
        &self,
        resume: Option<String>,
        opts: OpenSessionOptions,
    ) -> AgentResult<Box<dyn AgentSession>> {
        let spawn_args = self.profile.spawn_args(
            &self.args,
            opts.model.as_deref(),
            opts.effort.as_deref(),
            opts.mode,
        );
        let full_command = full_spawn_command(&self.command, spawn_args);
        tracing::info!(command = %full_command.join(" "), "spawning ACP agent");
        let agent = AcpAgent::from_args(full_command)
            .map_err(|e| AgentError::Other(anyhow::anyhow!("{e}")))?;

        let profile = self.profile.clone();
        let cwd = opts.cwd.clone();
        let mode = opts.mode;
        let model = opts.model.clone();
        let effort = opts.effort.clone();
        let mcp_servers = mcp_payload(&opts.mcp_servers);
        let on_event = opts.on_event.clone();
        let on_permission = opts.on_permission.clone();
        let init_timeout = self.init_timeout;
        let prompt_timeout = self.prompt_timeout;

        let (cmd_tx, mut cmd_rx) = mpsc::unbounded_channel::<Command>();
        let (ready_tx, ready_rx) = oneshot::channel::<AgentResult<String>>();
        let last_activity = Arc::new(Mutex::new(Instant::now()));
        let last_activity_bg = last_activity.clone();

        let join = tokio::spawn(async move {
            let mut ready_tx = Some(ready_tx);
            let result = Client
                .builder()
                .on_receive_notification(
                    {
                        let on_event = on_event.clone();
                        let last_activity = last_activity_bg.clone();
                        move |notification: agent_client_protocol::schema::v1::SessionNotification, _cx| {
                            let on_event = on_event.clone();
                            let last_activity = last_activity.clone();
                            async move {
                                touch_activity(&last_activity);
                                if let Some(event) = translate_update(notification.update) {
                                    on_event.on_event(event).await;
                                }
                                Ok(())
                            }
                        }
                    },
                    agent_client_protocol::on_receive_notification!(),
                )
                .on_receive_request(
                    {
                        let on_permission = on_permission.clone();
                        let last_activity = last_activity_bg.clone();
                        move |request: agent_client_protocol::schema::v1::RequestPermissionRequest,
                              responder: agent_client_protocol::Responder<
                            agent_client_protocol::schema::v1::RequestPermissionResponse,
                        >,
                              _connection| {
                            let on_permission = on_permission.clone();
                            let last_activity = last_activity.clone();
                            async move {
                                touch_activity(&last_activity);
                                let ask = translate_permission_ask(&request);
                                let allowed = on_permission.on_permission(ask).await;
                                let outcome = pick_outcome(&request.options, allowed);
                                responder.respond(
                                    agent_client_protocol::schema::v1::RequestPermissionResponse::new(
                                        outcome,
                                    ),
                                )
                            }
                        }
                    },
                    agent_client_protocol::on_receive_request!(),
                )
                .connect_with(agent, move |connection: ConnectionTo<Agent>| async move {
                    let init = async {
                        connection
                            .send_request(InitializeRequest::new(ProtocolVersion::V1))
                            .block_task()
                            .await
                            .map_err(|e| AgentError::Other(e.into()))?;
                        profile.authenticate(&connection).await?;
                        let session_id = profile
                            .start_session(&connection, resume.as_deref(), Path::new(&cwd), mcp_servers)
                            .await?;
                        profile.apply_mode(&connection, &session_id, mode).await?;
                        profile
                            .apply_model_effort(&connection, &session_id, model.as_deref(), effort.as_deref())
                            .await?;
                        Ok::<_, AgentError>(session_id)
                    }
                    .await;

                    let session_id = match init {
                        Ok(id) => id,
                        Err(err) => {
                            if let Some(tx) = ready_tx.take() {
                                let _ = tx.send(Err(err));
                            }
                            return Ok(());
                        }
                    };

                    if let Some(tx) = ready_tx.take() {
                        let _ = tx.send(Ok(session_id.to_string()));
                    }

                    while let Some(cmd) = cmd_rx.recv().await {
                        match cmd {
                            Command::Prompt { text, reply } => {
                                let outcome = connection
                                    .send_request(PromptRequest::new(
                                        session_id.clone(),
                                        vec![ContentBlock::Text(TextContent::new(text))],
                                    ))
                                    .block_task()
                                    .await
                                    .map(|response| Finished {
                                        stop_reason: stop_reason_wire(response.stop_reason),
                                        total_tokens: None,
                                    })
                                    .map_err(|e| AgentError::Other(e.into()));
                                let _ = reply.send(outcome);
                            }
                            Command::Cancel { reply } => {
                                let outcome = connection
                                    .send_notification(
                                        agent_client_protocol::schema::v1::CancelNotification::new(
                                            session_id.clone(),
                                        ),
                                    )
                                    .map_err(|e| AgentError::Other(e.into()));
                                let _ = reply.send(outcome);
                            }
                            Command::Close { reply } => {
                                let _ = reply.send(Ok(()));
                                break;
                            }
                        }
                    }

                    Ok(())
                })
                .await;

            if let Err(err) = result {
                tracing::warn!(?err, "ACP 連線結束");
            }
        });

        let abort = join.abort_handle();
        let session_id = match tokio::time::timeout(init_timeout, ready_rx).await {
            Ok(Ok(result)) => result?,
            Ok(Err(_)) => {
                abort.abort();
                return Err(reply_lost());
            }
            Err(_) => {
                abort.abort();
                return Err(timeout_err(TimeoutPhase::Initialization, init_timeout));
            }
        };
        Ok(Box::new(AcpSession {
            session_id,
            tx: cmd_tx,
            abort,
            prompt_timeout,
            last_activity,
        }))
    }
}

#[async_trait]
impl AgentBackend for AcpBackend {
    async fn open_session(&self, opts: OpenSessionOptions) -> AgentResult<Box<dyn AgentSession>> {
        self.start(None, opts).await
    }

    async fn resume_session(
        &self,
        session_id: &str,
        opts: OpenSessionOptions,
    ) -> AgentResult<Box<dyn AgentSession>> {
        self.start(Some(session_id.to_string()), opts).await
    }

    async fn aclose(&self) {}
}

fn translate_update(
    update: agent_client_protocol::schema::v1::SessionUpdate,
) -> Option<AgentEvent> {
    use agent_client_protocol::schema::v1::SessionUpdate;
    match update {
        SessionUpdate::AgentMessageChunk(chunk) => {
            extract_text(chunk.content).map(|text| AgentEvent::TextChunk { text })
        }
        SessionUpdate::AgentThoughtChunk(_) => Some(AgentEvent::ThoughtChunk),
        SessionUpdate::ToolCall(tool_call) => Some(AgentEvent::ToolEvent {
            kind: format!("{:?}", tool_call.kind),
            title: tool_call.title,
            command: None,
        }),
        _ => None,
    }
}

fn extract_text(block: ContentBlock) -> Option<String> {
    match block {
        ContentBlock::Text(text) => Some(text.text),
        _ => None,
    }
}

/// ACP `StopReason` 的 wire 值（snake_case）。Debug 是 PascalCase，
/// 拿去跟協定字面值比對會全部對不上。
fn stop_reason_wire(reason: agent_client_protocol::schema::v1::StopReason) -> String {
    serde_json::to_value(reason)
        .ok()
        .and_then(|v| v.as_str().map(str::to_string))
        .unwrap_or_else(|| format!("{reason:?}"))
}

/// ACP 的 `toolCall.fields` 帶 title／kind；title 缺席才退回 tool_call_id。
/// kind 一律小寫，對齊 `action_for_kind` 與白名單比較。
/// `raw` 以 ACP 欄位名 `rawInput`／`locations` 帶出 toolCall 的原始參數與路徑；`command` 恆為 None。
fn translate_permission_ask(
    request: &agent_client_protocol::schema::v1::RequestPermissionRequest,
) -> PermissionAsk {
    let fields = &request.tool_call.fields;
    PermissionAsk {
        kind: fields
            .kind
            .as_ref()
            .map(|k| format!("{k:?}").to_lowercase())
            .unwrap_or_else(|| "other".to_string()),
        title: fields
            .title
            .clone()
            .unwrap_or_else(|| request.tool_call.tool_call_id.to_string()),
        command: None,
        raw: permission_raw(fields),
    }
}

fn permission_raw(
    fields: &agent_client_protocol::schema::v1::ToolCallUpdateFields,
) -> serde_json::Map<String, serde_json::Value> {
    let mut raw = serde_json::Map::new();
    if let Some(raw_input) = &fields.raw_input {
        raw.insert("rawInput".to_string(), raw_input.clone());
    }
    if let Some(locations) = &fields.locations
        && !locations.is_empty()
        && let Ok(value) = serde_json::to_value(locations)
    {
        raw.insert("locations".to_string(), value);
    }
    raw
}

fn pick_outcome(
    options: &[agent_client_protocol::schema::v1::PermissionOption],
    allow: bool,
) -> agent_client_protocol::schema::v1::RequestPermissionOutcome {
    use agent_client_protocol::schema::v1::{
        PermissionOptionKind, RequestPermissionOutcome, SelectedPermissionOutcome,
    };
    let wanted = if allow {
        PermissionOptionKind::AllowOnce
    } else {
        PermissionOptionKind::RejectOnce
    };
    let chosen = options.iter().find(|o| o.kind == wanted).or_else(|| {
        options.iter().find(|o| {
            matches!(
                (allow, &o.kind),
                (true, PermissionOptionKind::AllowAlways)
                    | (false, PermissionOptionKind::RejectAlways)
            )
        })
    });
    match chosen {
        Some(option) => RequestPermissionOutcome::Selected(SelectedPermissionOutcome::new(
            option.option_id.clone(),
        )),
        None => RequestPermissionOutcome::Cancelled,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use agent_client_protocol::schema::v1::{
        PermissionOption, PermissionOptionId, PermissionOptionKind, SessionModeId,
    };
    use std::sync::Arc;

    use crate::agents::base::{EventSink, PermissionGate, SessionMode};
    use crate::agents::profile::AgentProfile;

    fn option(id: &str, kind: PermissionOptionKind) -> PermissionOption {
        PermissionOption::new(PermissionOptionId::new(id), format!("label-{id}"), kind)
    }

    fn ask_request(
        title: Option<&str>,
        kind: Option<agent_client_protocol::schema::v1::ToolKind>,
    ) -> agent_client_protocol::schema::v1::RequestPermissionRequest {
        use agent_client_protocol::schema::v1::{
            RequestPermissionRequest, SessionId, ToolCallUpdate, ToolCallUpdateFields,
        };
        let fields = ToolCallUpdateFields::new()
            .title(title.map(str::to_string))
            .kind(kind);
        RequestPermissionRequest::new(
            SessionId::new("s1"),
            ToolCallUpdate::new("toolu_abc", fields),
            vec![],
        )
    }

    struct NoopSink;
    #[async_trait]
    impl EventSink for NoopSink {
        async fn on_event(&self, _event: AgentEvent) {}
    }

    struct AllowGate;
    #[async_trait]
    impl PermissionGate for AllowGate {
        async fn on_permission(&self, _ask: PermissionAsk) -> bool {
            true
        }
    }

    struct DummyProfile;
    #[async_trait]
    impl AgentProfile for DummyProfile {
        fn name(&self) -> &'static str {
            "dummy"
        }
        fn mode_id(&self, _mode: SessionMode) -> SessionModeId {
            SessionModeId::new("ask")
        }
        async fn resume_session(
            &self,
            _connection: &ConnectionTo<Agent>,
            _session_id: &str,
            _cwd: &Path,
            _mcp_servers: Vec<McpServer>,
        ) -> AgentResult<agent_client_protocol::schema::v1::SessionId> {
            unreachable!()
        }
    }

    fn open_opts() -> OpenSessionOptions {
        OpenSessionOptions {
            cwd: std::env::temp_dir().to_string_lossy().into_owned(),
            mode: SessionMode::Auto,
            on_event: Arc::new(NoopSink),
            on_permission: Arc::new(AllowGate),
            model: None,
            effort: None,
            mcp_servers: vec![],
        }
    }

    #[test]
    fn stop_reason_轉_snake_case() {
        use agent_client_protocol::schema::v1::StopReason;
        assert_eq!(stop_reason_wire(StopReason::EndTurn), "end_turn");
        assert_eq!(
            stop_reason_wire(StopReason::MaxTurnRequests),
            "max_turn_requests"
        );
        assert_eq!(stop_reason_wire(StopReason::Cancelled), "cancelled");
    }

    #[test]
    fn permission_ask_用_title_不用_tool_call_id() {
        let ask =
            translate_permission_ask(&ask_request(Some("mcp__telebrain__schedule_add"), None));
        assert_eq!(ask.title, "mcp__telebrain__schedule_add");
        assert_eq!(ask.kind, "other");
    }

    #[test]
    fn permission_ask_kind_轉小寫() {
        let ask = translate_permission_ask(&ask_request(
            Some("ls -al"),
            Some(agent_client_protocol::schema::v1::ToolKind::Execute),
        ));
        assert_eq!(ask.kind, "execute");
    }

    #[test]
    fn permission_ask_沒有_title_才退回_tool_call_id() {
        let ask = translate_permission_ask(&ask_request(None, None));
        assert_eq!(ask.title, "toolu_abc");
    }

    #[test]
    fn permission_ask_raw_帶_raw_input_與_locations() {
        use agent_client_protocol::schema::v1::{
            RequestPermissionRequest, SessionId, ToolCallLocation, ToolCallUpdate,
            ToolCallUpdateFields,
        };
        let fields = ToolCallUpdateFields::new()
            .title(Some("Read x".to_string()))
            .raw_input(serde_json::json!({ "file_path": "/p/x.txt" }))
            .locations(vec![ToolCallLocation::new("/p/x.txt").line(1u32)]);
        let request = RequestPermissionRequest::new(
            SessionId::new("s1"),
            ToolCallUpdate::new("toolu_abc", fields),
            vec![],
        );
        let ask = translate_permission_ask(&request);
        assert_eq!(
            ask.raw.get("rawInput"),
            Some(&serde_json::json!({ "file_path": "/p/x.txt" }))
        );
        assert_eq!(
            ask.raw.get("locations"),
            Some(&serde_json::json!([{ "path": "/p/x.txt", "line": 1 }]))
        );
        assert_eq!(ask.command, None);
    }

    #[test]
    fn permission_ask_raw_欄位缺席時為空() {
        let ask = translate_permission_ask(&ask_request(Some("ls"), None));
        assert!(ask.raw.is_empty());
        assert_eq!(ask.command, None);
    }

    #[test]
    fn pick_outcome_選到_allow_once() {
        let options = vec![
            option("allow", PermissionOptionKind::AllowOnce),
            option("reject", PermissionOptionKind::RejectOnce),
        ];
        let outcome = pick_outcome(&options, true);
        match outcome {
            agent_client_protocol::schema::v1::RequestPermissionOutcome::Selected(selected) => {
                assert_eq!(selected.option_id, PermissionOptionId::new("allow"));
            }
            other => panic!("預期 Selected，得到 {other:?}"),
        }
    }

    #[test]
    fn pick_outcome_選到_reject_once() {
        let options = vec![
            option("allow", PermissionOptionKind::AllowOnce),
            option("reject", PermissionOptionKind::RejectOnce),
        ];
        let outcome = pick_outcome(&options, false);
        match outcome {
            agent_client_protocol::schema::v1::RequestPermissionOutcome::Selected(selected) => {
                assert_eq!(selected.option_id, PermissionOptionId::new("reject"));
            }
            other => panic!("預期 Selected，得到 {other:?}"),
        }
    }

    #[test]
    fn pick_outcome_沒有_once_選項時退而求其次選_always() {
        let options = vec![option("allow-always", PermissionOptionKind::AllowAlways)];
        let outcome = pick_outcome(&options, true);
        match outcome {
            agent_client_protocol::schema::v1::RequestPermissionOutcome::Selected(selected) => {
                assert_eq!(selected.option_id, PermissionOptionId::new("allow-always"));
            }
            other => panic!("預期 Selected，得到 {other:?}"),
        }
    }

    #[test]
    fn pick_outcome_找不到符合方向的選項時取消() {
        let options = vec![option("allow", PermissionOptionKind::AllowOnce)];
        let outcome = pick_outcome(&options, false);
        assert!(matches!(
            outcome,
            agent_client_protocol::schema::v1::RequestPermissionOutcome::Cancelled
        ));
    }

    #[test]
    fn mcp_payload_轉出_http_server_帶_bearer_header() {
        let refs = vec![McpServerRef {
            name: "telebrain".to_string(),
            url: "http://127.0.0.1:8765/mcp".to_string(),
            token: "secret".to_string(),
        }];
        let payload = mcp_payload(&refs);
        assert_eq!(payload.len(), 1);
        match &payload[0] {
            McpServer::Http(http) => {
                assert_eq!(http.name, "telebrain");
                assert_eq!(http.url, "http://127.0.0.1:8765/mcp");
                assert_eq!(http.headers.len(), 1);
                assert_eq!(http.headers[0].value, "Bearer secret");
            }
            other => panic!("預期 Http，得到 {other:?}"),
        }
    }

    #[test]
    fn translate_update_agent_thought_chunk_回傳_thought_chunk() {
        use agent_client_protocol::schema::v1::{
            ContentBlock, ContentChunk, SessionUpdate, TextContent,
        };
        let update = SessionUpdate::AgentThoughtChunk(ContentChunk::new(ContentBlock::Text(
            TextContent::new("內部推理不應出現在狀態字"),
        )));
        let event = translate_update(update).expect("thought 不得被丟棄");
        assert_eq!(event, AgentEvent::ThoughtChunk);
    }

    #[test]
    fn translate_update_tool_call_仍回傳_tool_event() {
        use agent_client_protocol::schema::v1::{SessionUpdate, ToolCall};
        let update =
            SessionUpdate::ToolCall(ToolCall::new("toolu_1", "mcp__telebrain__mytodo_add"));
        let event = translate_update(update).expect("tool call 須翻譯");
        match event {
            AgentEvent::ToolEvent { title, .. } => {
                assert_eq!(title, "mcp__telebrain__mytodo_add");
            }
            other => panic!("預期 ToolEvent，得到 {other:?}"),
        }
    }

    #[test]
    #[cfg(windows)]
    fn full_spawn_command_windows_外包_acp_shim() {
        let cmd = full_spawn_command("my-agent", vec!["--flag".into()]);
        assert!(
            cmd[0].ends_with("acp_shim.exe") || cmd[0] == "acp_shim.exe",
            "first arg should be acp_shim, got {:?}",
            cmd[0]
        );
        assert!(cmd.iter().any(|c| c.contains("my-agent")), "{cmd:?}");
        assert!(cmd.iter().any(|c| c == "--flag"), "{cmd:?}");
    }

    #[test]
    #[cfg(not(windows))]
    fn full_spawn_command_non_windows_不包_shim() {
        let cmd = full_spawn_command("my-agent", vec!["--flag".into()]);
        assert_eq!(cmd[0], "my-agent");
        assert!(!cmd.iter().any(|c| c.contains("acp_shim")));
    }

    #[tokio::test]
    async fn init_ready_rx_timeout_aborts_background() {
        let (_ready_tx, ready_rx) = oneshot::channel::<AgentResult<String>>();
        let join = tokio::spawn(std::future::pending::<()>());
        let abort = join.abort_handle();
        let timed_out = tokio::time::timeout(Duration::from_millis(50), ready_rx)
            .await
            .is_err();
        assert!(timed_out);
        abort.abort();
        let err = timeout_err(TimeoutPhase::Initialization, Duration::from_millis(50));
        assert!(matches!(
            err,
            AgentError::Timeout {
                phase: TimeoutPhase::Initialization,
                ..
            }
        ));
        tokio::time::sleep(Duration::from_millis(30)).await;
        assert!(join.is_finished());
    }

    #[tokio::test]
    async fn start_times_out_when_agent_never_initializes() {
        #[cfg(windows)]
        {
            if !acp_shim_path().is_file() {
                // 需先建出 acp_shim；整合測試 `acp_init_timeout` 會覆蓋此路徑。
                return;
            }
        }
        // 永不說 ACP、也不寫 stdout 的假指令；短 init timeout 應回 Timeout。
        let backend = AcpBackend::new(
            "powershell",
            vec![
                "-NoProfile".into(),
                "-Command".into(),
                "Start-Sleep -Seconds 999".into(),
            ],
            Arc::new(DummyProfile),
        )
        .with_timeouts(Duration::from_millis(400), Duration::from_secs(600));

        let started = tokio::time::Instant::now();
        let err = match backend.open_session(open_opts()).await {
            Ok(_) => panic!("應逾時"),
            Err(e) => e,
        };
        assert!(
            started.elapsed() < Duration::from_secs(5),
            "逾時應遠小於預設 60 秒，實際 {:?}",
            started.elapsed()
        );
        match err {
            AgentError::Timeout {
                phase: TimeoutPhase::Initialization,
                secs,
            } => {
                assert!(secs >= 1, "secs={secs}");
            }
            other => panic!("預期 Initialization Timeout，得到 {other:?}"),
        }
    }

    #[tokio::test]
    async fn prompt_times_out_when_background_never_replies() {
        let (tx, mut rx) = mpsc::unbounded_channel::<Command>();
        let join = tokio::spawn(async move {
            while let Some(cmd) = rx.recv().await {
                match cmd {
                    Command::Prompt { reply, .. } => {
                        // 握著手成功後 prompt 永不回應：握著 reply 不送。
                        std::future::pending::<()>().await;
                        drop(reply);
                    }
                    Command::Cancel { reply } => {
                        let _ = reply.send(Ok(()));
                    }
                    Command::Close { reply } => {
                        let _ = reply.send(Ok(()));
                        break;
                    }
                }
            }
        });
        let session = AcpSession {
            session_id: "s1".into(),
            tx,
            abort: join.abort_handle(),
            prompt_timeout: Duration::from_millis(80),
            last_activity: Arc::new(Mutex::new(Instant::now())),
        };
        let err = session.prompt("hi").await.expect_err("應逾時");
        match err {
            AgentError::Timeout {
                phase: TimeoutPhase::Prompt,
                secs,
            } => {
                assert!(secs >= 1, "secs={secs}");
            }
            other => panic!("預期 Prompt Timeout，得到 {other:?}"),
        }
        tokio::time::sleep(Duration::from_millis(50)).await;
        assert!(join.is_finished(), "逾時後背景 task 應被 abort");
    }

    #[tokio::test]
    async fn prompt_succeeds_when_activity_keeps_idle_alive() {
        let last_activity = Arc::new(Mutex::new(Instant::now()));
        let activity = last_activity.clone();
        let (tx, mut rx) = mpsc::unbounded_channel::<Command>();
        let join = tokio::spawn(async move {
            while let Some(cmd) = rx.recv().await {
                match cmd {
                    Command::Prompt { reply, .. } => {
                        // 牆鐘超過 idle，但週期 touch 活動；最後才回 Finished。
                        for _ in 0..5 {
                            tokio::time::sleep(Duration::from_millis(50)).await;
                            touch_activity(&activity);
                        }
                        let _ = reply.send(Ok(Finished {
                            stop_reason: "end_turn".into(),
                            total_tokens: None,
                        }));
                    }
                    Command::Cancel { reply } | Command::Close { reply } => {
                        let _ = reply.send(Ok(()));
                        break;
                    }
                }
            }
        });
        let session = AcpSession {
            session_id: "s1".into(),
            tx,
            abort: join.abort_handle(),
            prompt_timeout: Duration::from_millis(100),
            last_activity,
        };
        let finished = session
            .prompt("hi")
            .await
            .expect("有活動時牆鐘超過 idle 仍應成功");
        assert_eq!(finished.stop_reason, "end_turn");
        let _ = session.close().await;
    }

    #[tokio::test]
    async fn prompt_succeeds_when_reply_arrives_before_timeout() {
        let (tx, mut rx) = mpsc::unbounded_channel::<Command>();
        let join = tokio::spawn(async move {
            while let Some(cmd) = rx.recv().await {
                match cmd {
                    Command::Prompt { reply, .. } => {
                        let _ = reply.send(Ok(Finished {
                            stop_reason: "end_turn".into(),
                            total_tokens: None,
                        }));
                    }
                    Command::Cancel { reply } | Command::Close { reply } => {
                        let _ = reply.send(Ok(()));
                        break;
                    }
                }
            }
        });
        let session = AcpSession {
            session_id: "s1".into(),
            tx,
            abort: join.abort_handle(),
            prompt_timeout: Duration::from_secs(2),
            last_activity: Arc::new(Mutex::new(Instant::now())),
        };
        let finished = session.prompt("hi").await.expect("應成功");
        assert_eq!(finished.stop_reason, "end_turn");
        let _ = session.close().await;
    }

    #[tokio::test]
    async fn ready_rx_succeeds_when_value_arrives_before_timeout() {
        let (ready_tx, ready_rx) = oneshot::channel::<AgentResult<String>>();
        let join = tokio::spawn(async move {
            let _ = ready_tx.send(Ok("sess-ok".into()));
            std::future::pending::<()>().await
        });
        let abort = join.abort_handle();
        let session_id = match tokio::time::timeout(Duration::from_secs(2), ready_rx).await {
            Ok(Ok(result)) => result.expect("ok"),
            Ok(Err(_)) => panic!("channel closed"),
            Err(_) => {
                abort.abort();
                panic!("不應逾時");
            }
        };
        assert_eq!(session_id, "sess-ok");
        abort.abort();
    }
}
