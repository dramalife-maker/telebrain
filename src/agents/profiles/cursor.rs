use agent_client_protocol::schema::v1::{
    AuthenticateRequest, LoadSessionRequest, McpServer, SessionId, SessionModeId,
    SetSessionConfigOptionRequest,
};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{AgentProfile, push_unique_arg};

pub struct CursorProfile;

#[async_trait]
impl AgentProfile for CursorProfile {
    fn name(&self) -> &'static str {
        "cursor"
    }

    /// `--force` 插在 command 後、base 前（例如 `agent --force acp`）。
    fn spawn_args(
        &self,
        base: &[String],
        _model: Option<&str>,
        _effort: Option<&str>,
        skip_agent_permissions: bool,
    ) -> Vec<String> {
        let mut args = Vec::new();
        if skip_agent_permissions {
            push_unique_arg(&mut args, "--force");
        }
        for token in base {
            if skip_agent_permissions && token == "--force" && args.iter().any(|a| a == "--force") {
                continue;
            }
            args.push(token.clone());
        }
        args
    }

    async fn authenticate(&self, connection: &ConnectionTo<Agent>) -> AgentResult<()> {
        connection
            .send_request(AuthenticateRequest::new("cursor_login"))
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(())
    }

    fn mode_id(&self, mode: SessionMode) -> SessionModeId {
        match mode {
            SessionMode::Ask => SessionModeId::new("agent"),
            SessionMode::Plan => SessionModeId::new("plan"),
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

    async fn apply_model_effort(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &SessionId,
        model: Option<&str>,
        effort: Option<&str>,
    ) -> AgentResult<()> {
        if let Some(model) = model {
            connection
                .send_request(SetSessionConfigOptionRequest::new(
                    session_id.clone(),
                    "model",
                    model,
                ))
                .block_task()
                .await
                .map_err(|e| AgentError::Other(e.into()))?;
        }
        if let Some(effort) = effort {
            connection
                .send_request(SetSessionConfigOptionRequest::new(
                    session_id.clone(),
                    "effort",
                    effort,
                ))
                .block_task()
                .await
                .map_err(|e| AgentError::Other(e.into()))?;
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn spawn_args_skip_true_force_在_base_前() {
        let base = vec!["acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, true);
        assert_eq!(args, vec!["--force".to_string(), "acp".to_string()]);
    }

    #[test]
    fn spawn_args_skip_false_不加_force() {
        let base = vec!["acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, false);
        assert_eq!(args, vec!["acp".to_string()]);
    }

    #[test]
    fn spawn_args_base_已有_force_不重複() {
        let base = vec!["--force".to_string(), "acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, true);
        assert_eq!(args.iter().filter(|a| *a == "--force").count(), 1);
        assert_eq!(args, vec!["--force".to_string(), "acp".to_string()]);
    }
}
