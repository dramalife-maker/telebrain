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

pub struct CodexProfile;

/// Codex 用 `session/set_config_option` 的 `collaboration_mode` 表達 Auto／Bypass，
/// 沒有 ACP 標準的 `session/set_mode`；model/effort 也走 config option
/// （`model` / `reasoning_effort`）。
const COLLABORATION_MODE_CONFIG_ID: &str = "collaboration_mode";
const MODEL_CONFIG_ID: &str = "model";
const REASONING_EFFORT_CONFIG_ID: &str = "reasoning_effort";

impl CodexProfile {
    fn collaboration_mode(mode: SessionMode) -> &'static str {
        match mode {
            SessionMode::Auto | SessionMode::Bypass => "default",
        }
    }
}

#[async_trait]
impl AgentProfile for CodexProfile {
    fn name(&self) -> &'static str {
        "codex"
    }

    /// Auto／Bypass 皆追加 `--yolo`（無獨立 Auto CLI 政策）。
    fn spawn_args(
        &self,
        base: &[String],
        _model: Option<&str>,
        _effort: Option<&str>,
        _mode: SessionMode,
    ) -> Vec<String> {
        let mut args = base.to_vec();
        push_unique_arg(&mut args, "--yolo");
        args
    }

    /// Codex 已登入時 `initialize` 回 `authMethods: []`；認證走 `codex login`
    /// 的 out-of-band 流程，不呼叫 ACP `authenticate`（比照 Claude Code / Kiro）。
    /// authenticate 用 trait 預設的 no-op。

    /// `mode_id` 回傳的是 `collaboration_mode` 的 value id；Codex 沒有
    /// `session/set_mode`，`apply_mode` 覆寫成用 config option 送出。
    fn mode_id(&self, mode: SessionMode) -> SessionModeId {
        SessionModeId::new(Self::collaboration_mode(mode))
    }

    async fn apply_mode(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &SessionId,
        mode: SessionMode,
    ) -> AgentResult<()> {
        connection
            .send_request(SetSessionConfigOptionRequest::new(
                session_id.clone(),
                COLLABORATION_MODE_CONFIG_ID,
                Self::collaboration_mode(mode),
            ))
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(())
    }

    /// Codex 走 codex app-server 的 `session/load`（`agentCapabilities.loadSession`）。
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
            .args(["debug", "models"])
            .output()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        if !output.status.success() {
            return Err(list_models_cli_error("codex debug models", &output));
        }
        parse_codex_models(&String::from_utf8_lossy(&output.stdout))
    }

    /// model 走 `model` config option、effort 走 `reasoning_effort` config option。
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
                    MODEL_CONFIG_ID,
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
                    REASONING_EFFORT_CONFIG_ID,
                    effort,
                ))
                .block_task()
                .await
                .map_err(|e| AgentError::Other(e.into()))?;
        }
        Ok(())
    }
}

/// `codex debug models` 實際輸出 `{ "models": [ { "slug", "display_name" } ] }`；
/// 測試假 CLI 仍可能印頂層 JSON 陣列。
fn parse_codex_models(stdout: &str) -> AgentResult<Vec<ModelEntry>> {
    let value: serde_json::Value = match serde_json::from_str(stdout.trim()) {
        Ok(v) => v,
        Err(_) => {
            return Ok(stdout
                .lines()
                .map(|l| l.trim())
                .filter(|l| !l.is_empty())
                .map(|l| ModelEntry {
                    id: l.to_string(),
                    label: l.to_string(),
                })
                .collect());
        }
    };
    let items = value
        .as_array()
        .cloned()
        .or_else(|| value.get("models").and_then(|m| m.as_array()).cloned())
        .ok_or_else(|| {
            AgentError::Other(anyhow::anyhow!("codex debug models JSON 不是模型陣列"))
        })?;
    Ok(items
        .into_iter()
        .filter_map(|v| {
            let id = v
                .get("slug")
                .or_else(|| v.get("id"))
                .or_else(|| v.get("modelId"))?
                .as_str()?
                .to_string();
            let label = v
                .get("display_name")
                .or_else(|| v.get("label"))
                .and_then(|l| l.as_str())
                .unwrap_or(&id)
                .to_string();
            Some(ModelEntry { id, label })
        })
        .collect())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn name_是_codex() {
        assert_eq!(CodexProfile.name(), "codex");
    }

    #[test]
    fn mode_對應_collaboration_mode() {
        assert_eq!(
            CodexProfile::collaboration_mode(SessionMode::Auto),
            "default"
        );
        assert_eq!(
            CodexProfile::collaboration_mode(SessionMode::Bypass),
            "default"
        );
    }

    #[test]
    fn mode_id_是_collaboration_mode_的_value_id() {
        assert_eq!(
            CodexProfile.mode_id(SessionMode::Auto),
            SessionModeId::new("default")
        );
        assert_eq!(
            CodexProfile.mode_id(SessionMode::Bypass),
            SessionModeId::new("default")
        );
    }

    #[test]
    fn spawn_args_auto_與_bypass_皆加_yolo() {
        let base = vec!["acp".to_string()];
        for mode in [SessionMode::Auto, SessionMode::Bypass] {
            assert!(
                CodexProfile
                    .spawn_args(&base, None, None, mode)
                    .iter()
                    .any(|a| a == "--yolo"),
                "{mode:?}"
            );
        }
    }

    #[test]
    fn spawn_args_base_已有_yolo_不重複() {
        let base = vec!["acp".to_string(), "--yolo".to_string()];
        let args = CodexProfile.spawn_args(&base, None, None, SessionMode::Bypass);
        assert_eq!(args.iter().filter(|a| *a == "--yolo").count(), 1);
    }

    #[test]
    fn parse_codex_models_物件包models陣列與slug() {
        let stdout = r#"{"models":[{"slug":"gpt-5.3-codex","display_name":"GPT-5.3-Codex"},{"slug":"gpt-5.2","display_name":"GPT-5.2"}]}"#;
        let entries = parse_codex_models(stdout).unwrap();
        let ids: Vec<&str> = entries.iter().map(|e| e.id.as_str()).collect();
        assert!(ids.contains(&"gpt-5.3-codex"), "實際：{ids:?}");
        assert!(ids.contains(&"gpt-5.2"), "實際：{ids:?}");
        let row = entries.iter().find(|e| e.id == "gpt-5.3-codex").unwrap();
        assert_eq!(row.label, "GPT-5.3-Codex");
    }
}
