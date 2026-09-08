//! 初始化握手逾時：永不說 ACP 的假指令應在短 timeout 內回 `AgentError::Timeout`。
//!
//! 此整合測試會觸發 `CARGO_BIN_EXE_acp_shim` 建置，確保 Windows spawn 路徑找得到 shim。

use std::path::Path;
use std::sync::Arc;
use std::time::Duration;

use agent_client_protocol::schema::v1::{McpServer, SessionModeId};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use telebrain::agents::acp::AcpBackend;
use telebrain::agents::base::{
    AgentBackend, AgentError, AgentEvent, AgentResult, EventSink, OpenSessionOptions,
    PermissionAsk, PermissionGate, SessionMode, TimeoutPhase,
};
use telebrain::agents::profile::AgentProfile;

struct NoopSink;
#[async_trait]
impl EventSink for NoopSink {
    async fn on_event(&self, _event: AgentEvent) {}
}

struct AllowGate;
#[async_trait]
impl PermissionGate for AllowGate {
    async fn on_permission(&self, _ask: PermissionAsk) -> bool {
        true
    }
}

struct DummyProfile;
#[async_trait]
impl AgentProfile for DummyProfile {
    fn name(&self) -> &'static str {
        "dummy"
    }
    fn mode_id(&self, _mode: SessionMode) -> SessionModeId {
        SessionModeId::new("ask")
    }
    async fn resume_session(
        &self,
        _connection: &ConnectionTo<Agent>,
        _session_id: &str,
        _cwd: &Path,
        _mcp_servers: Vec<McpServer>,
    ) -> AgentResult<agent_client_protocol::schema::v1::SessionId> {
        unreachable!()
    }
}

#[tokio::test]
async fn start_times_out_when_agent_never_initializes() {
    // 觸發 acp_shim 建置（Windows spawn 路徑會包它）。
    let _shim = option_env!("CARGO_BIN_EXE_acp_shim");

    let backend = AcpBackend::new(
        "powershell",
        vec![
            "-NoProfile".into(),
            "-Command".into(),
            "Start-Sleep -Seconds 999".into(),
        ],
        Arc::new(DummyProfile),
    )
    .with_timeouts(Duration::from_millis(400), Duration::from_secs(600));

    let opts = OpenSessionOptions {
        cwd: std::env::temp_dir().to_string_lossy().into_owned(),
        mode: SessionMode::Auto,
        on_event: Arc::new(NoopSink),
        on_permission: Arc::new(AllowGate),
        model: None,
        effort: None,
        mcp_servers: vec![],
    };

    let started = tokio::time::Instant::now();
    let err = match backend.open_session(opts).await {
        Ok(_) => panic!("應逾時"),
        Err(e) => e,
    };
    assert!(
        started.elapsed() < Duration::from_secs(5),
        "elapsed {:?}",
        started.elapsed()
    );
    match err {
        AgentError::Timeout {
            phase: TimeoutPhase::Initialization,
            secs,
        } => assert!(secs >= 1, "secs={secs}"),
        other => panic!("預期 Initialization Timeout，得到 {other:?}"),
    }
}
