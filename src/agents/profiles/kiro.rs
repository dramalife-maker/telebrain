use agent_client_protocol::schema::v1::{LoadSessionRequest, McpServer, SessionId, SessionModeId};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::AgentProfile;

pub struct KiroProfile;

#[async_trait]
impl AgentProfile for KiroProfile {
    fn name(&self) -> &'static str {
        "kiro"
    }

    /// Kiro 用 CLI 參數帶 model/effort（spawn 時就決定，不走 RPC）。
    fn spawn_args(
        &self,
        base: &[String],
        model: Option<&str>,
        effort: Option<&str>,
    ) -> Vec<String> {
        let mut args = base.to_vec();
        if let Some(model) = model {
            args.push("--model".to_string());
            args.push(model.to_string());
        }
        if let Some(effort) = effort {
            args.push("--effort".to_string());
            args.push(effort.to_string());
        }
        args
    }

    fn mode_id(&self, mode: SessionMode) -> SessionModeId {
        match mode {
            SessionMode::Ask => SessionModeId::new("kiro_default"),
            SessionMode::Plan => SessionModeId::new("kiro_planner"),
        }
    }

    async fn resume_session(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &str,
        cwd: &Path,
        mcp_servers: Vec<McpServer>,
    ) -> AgentResult<SessionId> {
        connection
            .send_request(
                LoadSessionRequest::new(SessionId::new(session_id), cwd.to_path_buf())
                    .mcp_servers(mcp_servers),
            )
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(SessionId::new(session_id))
    }

    // apply_model_effort 用 trait 預設的 no-op：spawn_args 已經處理過了。
}
