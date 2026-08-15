use agent_client_protocol::schema::v1::{LoadSessionRequest, McpServer, SessionId, SessionModeId};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{AgentProfile, push_unique_arg};

pub struct KiroProfile;

#[async_trait]
impl AgentProfile for KiroProfile {
    fn name(&self) -> &'static str {
        "kiro"
    }

    /// Kiro 用 CLI 參數帶 model/effort（spawn 時就決定，不走 RPC）。
    /// `--trust-all-tools` 一律追加（不看 skip_agent_permissions）。
    fn spawn_args(
        &self,
        base: &[String],
        model: Option<&str>,
        effort: Option<&str>,
        _skip_agent_permissions: bool,
    ) -> Vec<String> {
        let mut args = base.to_vec();
        push_unique_arg(&mut args, "--trust-all-tools");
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

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn spawn_args_一律加_trust_all_tools() {
        let base = vec!["acp".to_string()];
        let with_skip = KiroProfile.spawn_args(&base, None, None, true);
        let without = KiroProfile.spawn_args(&base, None, None, false);
        assert!(with_skip.iter().any(|a| a == "--trust-all-tools"));
        assert!(without.iter().any(|a| a == "--trust-all-tools"));
        assert_eq!(with_skip[0], "acp");
        assert_eq!(with_skip[1], "--trust-all-tools");
    }

    #[test]
    fn spawn_args_base_已有_trust_不重複() {
        let base = vec!["acp".to_string(), "--trust-all-tools".to_string()];
        let args = KiroProfile.spawn_args(&base, None, None, false);
        assert_eq!(args.iter().filter(|a| *a == "--trust-all-tools").count(), 1);
    }
}
