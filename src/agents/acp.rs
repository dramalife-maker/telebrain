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
use std::sync::Arc;

use agent_client_protocol::schema::ProtocolVersion;
use agent_client_protocol::schema::v1::{
    ContentBlock, HttpHeader, InitializeRequest, McpServer, McpServerHttp, PromptRequest,
    TextContent,
};
use agent_client_protocol::{AcpAgent, Agent, Client, ConnectionTo};
use async_trait::async_trait;
use tokio::sync::{mpsc, oneshot};

use super::base::{
    AgentBackend, AgentError, AgentEvent, AgentResult, AgentSession, Finished, McpServerRef,
    OpenSessionOptions, PermissionAsk,
};
use super::profile::{AgentProfile, resolve_command};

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
}

fn send_failed() -> AgentError {
    AgentError::Other(anyhow::anyhow!("agent 背景連線已經關閉"))
}

fn reply_lost() -> AgentError {
    AgentError::Other(anyhow::anyhow!(
        "沒收到 agent 背景連線的回應（可能已經關閉）"
    ))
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
        rx.await.map_err(|_| reply_lost())?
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
        self.tx
            .send(Command::Close { reply })
            .map_err(|_| send_failed())?;
        rx.await.map_err(|_| reply_lost())?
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
        }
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
            opts.skip_agent_permissions,
        );
        let mut full_command = vec![resolve_command(&self.command)];
        full_command.extend(spawn_args);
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

        let (cmd_tx, mut cmd_rx) = mpsc::unbounded_channel::<Command>();
        let (ready_tx, ready_rx) = oneshot::channel::<AgentResult<String>>();

        tokio::spawn(async move {
            let mut ready_tx = Some(ready_tx);
            let result = Client
                .builder()
                .on_receive_notification(
                    {
                        let on_event = on_event.clone();
                        move |notification: agent_client_protocol::schema::v1::SessionNotification, _cx| {
                            let on_event = on_event.clone();
                            async move {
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
                        move |request: agent_client_protocol::schema::v1::RequestPermissionRequest,
                              responder: agent_client_protocol::Responder<
                            agent_client_protocol::schema::v1::RequestPermissionResponse,
                        >,
                              _connection| {
                            let on_permission = on_permission.clone();
                            async move {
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

        let session_id = ready_rx.await.map_err(|_| reply_lost())??;
        Ok(Box::new(AcpSession {
            session_id,
            tx: cmd_tx,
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
        raw: serde_json::Map::new(),
    }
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
        PermissionOption, PermissionOptionId, PermissionOptionKind,
    };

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
        let update = SessionUpdate::ToolCall(ToolCall::new(
            "toolu_1",
            "mcp__telebrain__mytodo_add",
        ));
        let event = translate_update(update).expect("tool call 須翻譯");
        match event {
            AgentEvent::ToolEvent { title, .. } => {
                assert_eq!(title, "mcp__telebrain__mytodo_add");
            }
            other => panic!("預期 ToolEvent，得到 {other:?}"),
        }
    }

}
