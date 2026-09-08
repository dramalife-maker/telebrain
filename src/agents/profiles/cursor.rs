use agent_client_protocol::schema::v1::{
    AuthenticateRequest, LoadSessionRequest, McpServer, SessionId, SessionModeId,
    SetSessionConfigOptionRequest,
};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{
    AgentProfile, ModelEntry, list_models_cli_error, no_window_command, push_unique_arg,
};

pub struct CursorProfile;

#[async_trait]
impl AgentProfile for CursorProfile {
    fn name(&self) -> &'static str {
        "cursor"
    }

    /// `--force` 在 Bypass 時插在 command 後、base 前（例如 `agent --force acp`）。
    fn spawn_args(
        &self,
        base: &[String],
        _model: Option<&str>,
        _effort: Option<&str>,
        mode: SessionMode,
    ) -> Vec<String> {
        let mut args = Vec::new();
        if mode == SessionMode::Bypass {
            push_unique_arg(&mut args, "--force");
        }
        for token in base {
            if token == "--force" && args.iter().any(|a| a == "--force") {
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
            SessionMode::Auto | SessionMode::Bypass => SessionModeId::new("agent"),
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

    async fn list_models(&self, command: &str) -> AgentResult<Vec<ModelEntry>> {
        let output = no_window_command(command)
            .arg("--list-models")
            .output()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        if !output.status.success() {
            return Err(list_models_cli_error("cursor list-models", &output));
        }
        Ok(parse_cursor_models(&String::from_utf8_lossy(
            &output.stdout,
        )))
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

/// Cursor `agent --list-models` 印 `id - label` 文字表；測試假 CLI 可能印 JSON 陣列。
fn parse_cursor_models(stdout: &str) -> Vec<ModelEntry> {
    let trimmed = stdout.trim();
    if let Ok(items) = serde_json::from_str::<Vec<serde_json::Value>>(trimmed) {
        return items
            .into_iter()
            .filter_map(|v| {
                let id = v
                    .get("id")
                    .or_else(|| v.get("modelId"))?
                    .as_str()?
                    .to_string();
                let label = v
                    .get("label")
                    .and_then(|l| l.as_str())
                    .unwrap_or(&id)
                    .to_string();
                Some(ModelEntry { id, label })
            })
            .collect();
    }
    trimmed
        .lines()
        .map(|l| l.trim())
        .filter(|l| !l.is_empty())
        .filter(|l| !l.eq_ignore_ascii_case("available models"))
        .filter_map(|l| {
            if let Some((id, label)) = l.split_once(" - ") {
                let id = id.trim();
                if id.is_empty() || id.contains(char::is_whitespace) {
                    return None;
                }
                Some(ModelEntry {
                    id: id.to_string(),
                    label: label.trim().to_string(),
                })
            } else if !l.contains(char::is_whitespace) {
                Some(ModelEntry {
                    id: l.to_string(),
                    label: l.to_string(),
                })
            } else {
                None
            }
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn mode_id_auto_與_bypass_皆為_agent() {
        assert_eq!(
            CursorProfile.mode_id(SessionMode::Auto),
            SessionModeId::new("agent")
        );
        assert_eq!(
            CursorProfile.mode_id(SessionMode::Bypass),
            SessionModeId::new("agent")
        );
    }

    #[test]
    fn spawn_args_bypass_force_在_base_前() {
        let base = vec!["acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, SessionMode::Bypass);
        assert_eq!(args, vec!["--force".to_string(), "acp".to_string()]);
    }

    #[test]
    fn spawn_args_auto_不加_force() {
        let base = vec!["acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, SessionMode::Auto);
        assert_eq!(args, vec!["acp".to_string()]);
        assert!(!args.iter().any(|a| a == "--force"));
    }

    #[test]
    fn spawn_args_base_已有_force_不重複() {
        let base = vec!["--force".to_string(), "acp".to_string()];
        let args = CursorProfile.spawn_args(&base, None, None, SessionMode::Bypass);
        assert_eq!(args.iter().filter(|a| *a == "--force").count(), 1);
        assert_eq!(args, vec!["--force".to_string(), "acp".to_string()]);
    }

    #[test]
    fn parse_cursor_models_文字表id減號label() {
        let stdout = "Available models\n\nauto - Auto (current, default)\ngpt-5.3-codex-low - Codex 5.3 Low\n";
        let entries = parse_cursor_models(stdout);
        assert_eq!(entries[0].id, "auto");
        assert_eq!(entries[0].label, "Auto (current, default)");
        assert_eq!(entries[1].id, "gpt-5.3-codex-low");
        assert_eq!(entries[1].label, "Codex 5.3 Low");
        assert_eq!(entries.len(), 2);
    }
}
