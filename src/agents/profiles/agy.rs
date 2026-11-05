use agent_client_protocol::schema::v1::{
    LoadSessionRequest, McpServer, SessionId, SessionModeId, SetSessionConfigOptionRequest,
};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{
    AgentProfile, ModelEntry, list_models_cli_error, no_window_command, push_unique_arg,
};

pub struct AgyProfile;

#[async_trait]
impl AgentProfile for AgyProfile {
    fn name(&self) -> &'static str {
        "agy"
    }

    fn spawn_args(
        &self,
        base: &[String],
        _model: Option<&str>,
        _effort: Option<&str>,
        mode: SessionMode,
    ) -> Vec<String> {
        let mut args = base.to_vec();
        if mode == SessionMode::Bypass {
            push_unique_arg(&mut args, "--dangerously-skip-permissions");
        }
        args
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
        let binary = if command.contains("agy-acp") {
            "agy"
        } else {
            command
        };
        let output = no_window_command(binary)
            .arg("models")
            .output()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        if !output.status.success() {
            return Err(list_models_cli_error("agy models", &output));
        }
        Ok(parse_agy_models(&String::from_utf8_lossy(&output.stdout)))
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

pub fn parse_agy_models(stdout: &str) -> Vec<ModelEntry> {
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
        .filter(|l| !l.starts_with("Fetching") && !l.eq_ignore_ascii_case("available models"))
        .filter_map(|l| {
            if let Some((id, label)) = l.split_once('\t') {
                let id = id.trim();
                let label = label.trim();
                if !id.is_empty() {
                    return Some(ModelEntry {
                        id: id.to_string(),
                        label: if label.is_empty() {
                            id.to_string()
                        } else {
                            label.to_string()
                        },
                    });
                }
            }
            let parts: Vec<&str> = l.split_whitespace().collect();
            if parts.len() >= 2 {
                Some(ModelEntry {
                    id: parts[0].to_string(),
                    label: parts[1..].join(" "),
                })
            } else if !parts.is_empty() {
                Some(ModelEntry {
                    id: parts[0].to_string(),
                    label: parts[0].to_string(),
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
    fn name_為_agy() {
        assert_eq!(AgyProfile.name(), "agy");
    }

    #[test]
    fn mode_id_auto_與_bypass_皆為_agent() {
        assert_eq!(
            AgyProfile.mode_id(SessionMode::Auto),
            SessionModeId::new("agent")
        );
        assert_eq!(
            AgyProfile.mode_id(SessionMode::Bypass),
            SessionModeId::new("agent")
        );
    }

    #[test]
    fn spawn_args_auto_不帶_dangerously_skip_permissions() {
        let args = AgyProfile.spawn_args(&[], None, None, SessionMode::Auto);
        assert!(!args.iter().any(|a| a == "--dangerously-skip-permissions"));
    }

    #[test]
    fn spawn_args_bypass_加入_dangerously_skip_permissions() {
        let args = AgyProfile.spawn_args(&[], None, None, SessionMode::Bypass);
        assert_eq!(args, vec!["--dangerously-skip-permissions"]);
    }

    #[test]
    fn spawn_args_bypass_已存在時不重複加入() {
        let base = vec!["--dangerously-skip-permissions".to_string()];
        let args = AgyProfile.spawn_args(&base, None, None, SessionMode::Bypass);
        assert_eq!(args, vec!["--dangerously-skip-permissions"]);
    }

    #[test]
    fn parse_agy_models_解析tab分隔輸出() {
        let sample = "gemini-3.8-flash-high\tGemini 3.8 Flash (High)\nclaude-sonnet-4-6\tClaude Sonnet 4.6 (Thinking)\n";
        let entries = parse_agy_models(sample);
        assert_eq!(entries.len(), 2);
        assert_eq!(entries[0].id, "gemini-3.8-flash-high");
        assert_eq!(entries[0].label, "Gemini 3.8 Flash (High)");
        assert_eq!(entries[1].id, "claude-sonnet-4-6");
        assert_eq!(entries[1].label, "Claude Sonnet 4.6 (Thinking)");
    }

    #[test]
    fn parse_agy_models_過濾fetching標頭與空行() {
        let sample =
            "Fetching available models...\n\ngemini-3.8-flash-low\tGemini 3.8 Flash (Low)\n";
        let entries = parse_agy_models(sample);
        assert_eq!(entries.len(), 1);
        assert_eq!(entries[0].id, "gemini-3.8-flash-low");
        assert_eq!(entries[0].label, "Gemini 3.8 Flash (Low)");
    }

    #[test]
    fn parse_agy_models_支援json陣列() {
        let json = r#"[{"id": "gemini-3.8-flash-high", "label": "Gemini 3.8 Flash (High)"}]"#;
        let entries = parse_agy_models(json);
        assert_eq!(entries.len(), 1);
        assert_eq!(entries[0].id, "gemini-3.8-flash-high");
        assert_eq!(entries[0].label, "Gemini 3.8 Flash (High)");
    }
}
