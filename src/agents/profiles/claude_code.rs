use agent_client_protocol::schema::v1::{
    McpServer, ResumeSessionRequest, SessionId, SessionModeId, SetSessionConfigOptionRequest,
};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{AgentProfile, ModelEntry};

pub struct ClaudeCodeProfile;

#[async_trait]
impl AgentProfile for ClaudeCodeProfile {
    fn name(&self) -> &'static str {
        "claude-code"
    }

    fn spawn_args(
        &self,
        base: &[String],
        _model: Option<&str>,
        _effort: Option<&str>,
        skip_agent_permissions: bool,
    ) -> Vec<String> {
        let mut args = base.to_vec();
        if skip_agent_permissions {
            if !args.iter().any(|a| a == "--permission-mode") {
                args.push("--permission-mode".to_string());
                args.push("bypassPermissions".to_string());
            }
        }
        args
    }

    fn mode_id(&self, mode: SessionMode) -> SessionModeId {
        match mode {
            SessionMode::Ask => SessionModeId::new("default"),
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
                ResumeSessionRequest::new(SessionId::new(session_id), cwd.to_path_buf())
                    .mcp_servers(mcp_servers),
            )
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(SessionId::new(session_id))
    }

    async fn list_models(&self, _command: &str) -> AgentResult<Vec<ModelEntry>> {
        Ok(crate::db::store::claude_code_seed_entries()
            .into_iter()
            .map(|(id, label)| ModelEntry { id, label })
            .collect())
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
    #[tokio::test]
    async fn list_models不依賴cli且含seeder_id() {
        let entries = ClaudeCodeProfile.list_models("nonexistent-binary").await.unwrap();
        let ids: Vec<&str> = entries.iter().map(|e| e.id.as_str()).collect();
        assert!(ids.contains(&"haiku"), "應含 haiku，實際：{ids:?}");
        assert!(ids.contains(&"opus"), "應含 opus，實際：{ids:?}");
    }

    #[test]
    fn spawn_args_skip_true_加_permission_mode() {
        let args = ClaudeCodeProfile.spawn_args(&[], None, None, true);
        assert!(args.iter().any(|a| a == "--permission-mode"));
        assert!(args.iter().any(|a| a == "bypassPermissions"));
    }

    #[test]
    fn spawn_args_skip_false_不加旗標() {
        let args = ClaudeCodeProfile.spawn_args(&[], None, None, false);
        assert!(!args.iter().any(|a| a == "--permission-mode"));
        assert!(!args.iter().any(|a| a == "bypassPermissions"));
    }

    #[test]
    fn spawn_args_base_已有_permission_mode_不重複() {
        let base = vec![
            "--permission-mode".to_string(),
            "bypassPermissions".to_string(),
        ];
        let args = ClaudeCodeProfile.spawn_args(&base, None, None, true);
        assert_eq!(args.iter().filter(|a| *a == "--permission-mode").count(), 1);
        assert_eq!(args.iter().filter(|a| *a == "bypassPermissions").count(), 1);
    }
}
