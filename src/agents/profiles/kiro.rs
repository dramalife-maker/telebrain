use agent_client_protocol::schema::v1::{LoadSessionRequest, McpServer, SessionId, SessionModeId};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use crate::agents::base::{AgentError, AgentResult, SessionMode};
use crate::agents::profile::{
    AgentProfile, ModelEntry, list_models_cli_error, no_window_command, push_unique_arg,
};

pub struct KiroProfile;

#[async_trait]
impl AgentProfile for KiroProfile {
    fn name(&self) -> &'static str {
        "kiro"
    }

    /// Kiro 用 CLI 參數帶 model/effort（spawn 時就決定，不走 RPC）。
    /// Auto／Bypass 皆追加 `--trust-all-tools`（無獨立 Auto CLI 政策）。
    fn spawn_args(
        &self,
        base: &[String],
        model: Option<&str>,
        effort: Option<&str>,
        _mode: SessionMode,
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
            SessionMode::Auto | SessionMode::Bypass => SessionModeId::new("kiro_default"),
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
            .args(["chat", "--list-models", "--format", "json"])
            .output()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        if !output.status.success() {
            return Err(list_models_cli_error("kiro list-models", &output));
        }
        parse_kiro_models(&String::from_utf8_lossy(&output.stdout))
    }

    // apply_model_effort 用 trait 預設的 no-op：spawn_args 已經處理過了。
}

/// `kiro-cli chat --list-models --format json` 實際輸出 `{ "models": [ { "model_id", "model_name" } ] }`；
/// 測試假 CLI 仍可能印頂層 JSON 陣列與 `modelId`。
fn parse_kiro_models(stdout: &str) -> AgentResult<Vec<ModelEntry>> {
    let value: serde_json::Value =
        serde_json::from_str(stdout.trim()).map_err(|e| AgentError::Other(e.into()))?;
    let items = value
        .as_array()
        .cloned()
        .or_else(|| value.get("models").and_then(|m| m.as_array()).cloned())
        .ok_or_else(|| AgentError::Other(anyhow::anyhow!("kiro list-models JSON 不是模型陣列")))?;
    Ok(items
        .into_iter()
        .filter_map(|v| {
            let id = v
                .get("model_id")
                .or_else(|| v.get("modelId"))?
                .as_str()?
                .to_string();
            let label = v
                .get("model_name")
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
    #[tokio::test]
    async fn list_models_parse假cli輸出() {
        // 建立假 script，輸出 JSON
        let dir = std::env::temp_dir().join(format!("kiro-list-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        #[cfg(windows)]
        let script = {
            let p = dir.join("fake-kiro.bat");
            std::fs::write(
                &p,
                "@echo off\necho [{\"modelId\":\"claude-haiku-4.5\"},{\"modelId\":\"auto\"}]",
            )
            .unwrap();
            p
        };
        #[cfg(not(windows))]
        let script = {
            let p = dir.join("fake-kiro");
            std::fs::write(
                &p,
                "#!/bin/sh\necho '[{\"modelId\":\"claude-haiku-4.5\"},{\"modelId\":\"auto\"}]'",
            )
            .unwrap();
            std::fs::set_permissions(&p, std::os::unix::fs::PermissionsExt::from_mode(0o755))
                .unwrap();
            p
        };
        let entries = KiroProfile
            .list_models(script.to_str().unwrap())
            .await
            .unwrap();
        let ids: Vec<&str> = entries.iter().map(|e| e.id.as_str()).collect();
        assert!(ids.contains(&"claude-haiku-4.5"), "實際：{ids:?}");
        assert!(ids.contains(&"auto"), "實際：{ids:?}");
    }

    #[test]
    fn parse_kiro_models_物件包models陣列與model_id() {
        let stdout = r#"{"models":[{"model_name":"auto","model_id":"auto"},{"model_name":"Claude Haiku","model_id":"claude-haiku-4.5"}],"default_model":"auto"}"#;
        let entries = parse_kiro_models(stdout).unwrap();
        let ids: Vec<&str> = entries.iter().map(|e| e.id.as_str()).collect();
        assert!(ids.contains(&"auto"), "實際：{ids:?}");
        assert!(ids.contains(&"claude-haiku-4.5"), "實際：{ids:?}");
        let haiku = entries.iter().find(|e| e.id == "claude-haiku-4.5").unwrap();
        assert_eq!(haiku.label, "Claude Haiku");
    }

    #[test]
    fn mode_id_auto_與_bypass_皆為_kiro_default() {
        assert_eq!(
            KiroProfile.mode_id(SessionMode::Auto),
            SessionModeId::new("kiro_default")
        );
        assert_eq!(
            KiroProfile.mode_id(SessionMode::Bypass),
            SessionModeId::new("kiro_default")
        );
    }

    #[test]
    fn spawn_args_auto_與_bypass_皆加_trust_all_tools() {
        let base = vec!["acp".to_string()];
        for mode in [SessionMode::Auto, SessionMode::Bypass] {
            let args = KiroProfile.spawn_args(&base, None, None, mode);
            assert!(args.iter().any(|a| a == "--trust-all-tools"), "{mode:?}");
            assert_eq!(args[0], "acp");
            assert_eq!(args[1], "--trust-all-tools");
        }
    }

    #[test]
    fn spawn_args_base_已有_trust_不重複() {
        let base = vec!["acp".to_string(), "--trust-all-tools".to_string()];
        let args = KiroProfile.spawn_args(&base, None, None, SessionMode::Bypass);
        assert_eq!(args.iter().filter(|a| *a == "--trust-all-tools").count(), 1);
    }
}
