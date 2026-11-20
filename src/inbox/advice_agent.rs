//! Inbox 純文字分析的 Claude ACP session 設定。

use std::path::Path;
use std::sync::{Arc, Mutex};

use agent_client_protocol::schema::v1::{McpServer, NewSessionRequest, SessionId, SessionModeId};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;

use super::advice::{
    AdviceAnalyzer, build_advice_prompt, build_group_reeval_prompt, build_reeval_prompt,
};
use super::advice_store::OpenSuggestion;
use crate::agents::acp::AcpBackend;
use crate::agents::base::{
    AgentBackend, AgentError, AgentEvent, AgentResult, EventSink, OpenSessionOptions,
    PermissionAsk, PermissionGate, SessionMode,
};
use crate::agents::profile::AgentProfile;
use crate::agents::profiles::claude_code::ClaudeCodeProfile;
use crate::config::{AgentConfig, AgentProfileName, Config};

pub struct AcpAdviceAnalyzer {
    pub config: Arc<Config>,
}

impl AcpAdviceAnalyzer {
    pub fn new(config: Config) -> Self {
        Self {
            config: Arc::new(config),
        }
    }
}

pub fn build_advice_agent_config(base: &AgentConfig) -> Result<AgentConfig, String> {
    if base.profile != AgentProfileName::ClaudeCode {
        return Err(format!(
            "Agent profile '{:?}' does not support tool-disabled Advice analysis; only ClaudeCode is supported",
            base.profile
        ));
    }
    if !base.enabled {
        return Err("Advice analysis agent is disabled".into());
    }
    Ok(base.clone())
}

struct AdviceClaudeProfile;

#[async_trait]
impl AgentProfile for AdviceClaudeProfile {
    fn name(&self) -> &'static str {
        "claude-code-advice"
    }

    fn mode_id(&self, _: SessionMode) -> SessionModeId {
        SessionModeId::new("default")
    }

    async fn resume_session(
        &self,
        _: &ConnectionTo<Agent>,
        _: &str,
        _: &Path,
        _: Vec<McpServer>,
    ) -> AgentResult<SessionId> {
        Err(AgentError::Other(anyhow::anyhow!(
            "Advice sessions cannot be resumed"
        )))
    }

    async fn start_session(
        &self,
        connection: &ConnectionTo<Agent>,
        resume: Option<&str>,
        cwd: &Path,
        mcp_servers: Vec<McpServer>,
    ) -> AgentResult<SessionId> {
        if resume.is_some() || !mcp_servers.is_empty() {
            return Err(AgentError::Other(anyhow::anyhow!(
                "Advice requires a new session without MCP servers"
            )));
        }
        let mut request = NewSessionRequest::new(cwd.to_path_buf());
        request.meta = serde_json::json!({
            "claudeCode": { "options": {
                "tools": [],
                "disallowedTools": ["*"],
                "settingSources": []
            }}
        })
        .as_object()
        .cloned();
        let response = connection
            .send_request(request)
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(response.session_id)
    }

    async fn apply_model_effort(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &SessionId,
        model: Option<&str>,
        effort: Option<&str>,
    ) -> AgentResult<()> {
        ClaudeCodeProfile
            .apply_model_effort(connection, session_id, model, effort)
            .await
    }
}

pub(crate) struct DenyAllPermissionGate;

#[async_trait]
impl PermissionGate for DenyAllPermissionGate {
    async fn on_permission(&self, _: PermissionAsk) -> bool {
        false
    }
}

struct TextAccumulator(Mutex<String>);

#[async_trait]
impl EventSink for TextAccumulator {
    async fn on_event(&self, event: AgentEvent) {
        if let AgentEvent::TextChunk { text } = event {
            self.0.lock().unwrap().push_str(&text);
        }
    }
}

impl AcpAdviceAnalyzer {
    /// 隔離分析 session：Auto、不掛 MCP、拒絕權限、不可恢復。
    async fn run_isolated_prompt(&self, prompt: &str) -> Result<String, String> {
        let agent_name = &self.config.brain.agent;
        let agent = self
            .config
            .agents
            .get(agent_name)
            .ok_or_else(|| format!("找不到設定的 agent: {agent_name}"))?;
        let agent = build_advice_agent_config(agent)?;
        let backend = AcpBackend::new(
            agent.effective_command(),
            agent.effective_args(),
            Arc::new(AdviceClaudeProfile),
        );
        let accumulator = Arc::new(TextAccumulator(Mutex::new(String::new())));
        let session = backend
            .open_session(OpenSessionOptions {
                cwd: std::env::temp_dir().to_string_lossy().into_owned(),
                mode: SessionMode::Auto,
                on_event: accumulator.clone(),
                on_permission: Arc::new(DenyAllPermissionGate),
                model: self.config.brain.model.clone(),
                effort: self.config.brain.effort.clone(),
                mcp_servers: Vec::new(),
            })
            .await
            .map_err(|e| format!("開啟 ACP 分析 session 失敗：{e}"))?;
        let result = session.prompt(prompt).await;
        let _ = session.close().await;
        result.map_err(|e| format!("ACP 分析推論失敗：{e}"))?;
        let output = accumulator.0.lock().unwrap().clone();
        Ok(output)
    }
}

#[async_trait]
impl AdviceAnalyzer for AcpAdviceAnalyzer {
    async fn analyze(
        &self,
        input_snapshot: &str,
        open: &[OpenSuggestion],
    ) -> Result<String, String> {
        self.run_isolated_prompt(&build_advice_prompt(input_snapshot, open))
            .await
    }

    async fn reevaluate(
        &self,
        input_snapshot: &str,
        allow_resolved: bool,
    ) -> Result<String, String> {
        self.run_isolated_prompt(&build_reeval_prompt(input_snapshot, allow_resolved))
            .await
    }

    async fn reevaluate_group(
        &self,
        input_snapshot: &str,
        allow_resolved: bool,
    ) -> Result<String, String> {
        self.run_isolated_prompt(&build_group_reeval_prompt(input_snapshot, allow_resolved))
            .await
    }
}
