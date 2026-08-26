//! M2 手動驗收：對一個真的 agent CLI 跑通「開 session → 送一輪 prompt → 收到回覆 → 關閉」。
//!
//! 用法：
//!   cargo run --example acp_smoke -- claude-agent-acp
//!
//! 不進單元測試套件（需要真的裝好 agent CLI），純手動執行用。

use std::sync::Arc;

use async_trait::async_trait;
use telebrain::agents::acp::AcpBackend;
use telebrain::agents::base::{
    AgentBackend, AgentEvent, EventSink, OpenSessionOptions, PermissionAsk, PermissionGate,
    SessionMode,
};
use telebrain::agents::profiles::get_profile;

struct PrintEvents;

#[async_trait]
impl EventSink for PrintEvents {
    async fn on_event(&self, event: AgentEvent) {
        match event {
            AgentEvent::TextChunk { text } => print!("{text}"),
            AgentEvent::ThoughtChunk => {}
            AgentEvent::ToolEvent { kind, title, .. } => {
                println!("\n[tool call: {kind} — {title}]");
            }
        }
    }
}

struct AllowAll;

#[async_trait]
impl PermissionGate for AllowAll {
    async fn on_permission(&self, ask: PermissionAsk) -> bool {
        eprintln!("[auto-approving permission: {} / {}]", ask.kind, ask.title);
        true
    }
}

#[tokio::main]
async fn main() -> anyhow::Result<()> {
    tracing_subscriber::fmt()
        .with_env_filter(tracing_subscriber::EnvFilter::new("info"))
        .init();

    let command = std::env::args()
        .nth(1)
        .unwrap_or_else(|| "claude-agent-acp".to_string());
    let prompt = std::env::args()
        .nth(2)
        .unwrap_or_else(|| "What is 2+2? Answer with just the number.".to_string());

    let profile = get_profile("claude-code")?;
    let backend = AcpBackend::new(command, vec![], profile);

    let cwd = std::env::current_dir()?.to_string_lossy().to_string();
    println!("開 session（cwd={cwd}）…");
    let session = backend
        .open_session(OpenSessionOptions {
            cwd,
            mode: SessionMode::Ask,
            on_event: Arc::new(PrintEvents),
            on_permission: Arc::new(AllowAll),
            model: None,
            effort: None,
            mcp_servers: vec![],
            skip_agent_permissions: false,
        })
        .await
        .map_err(|e| anyhow::anyhow!("{e}"))?;

    println!("session id: {}", session.session_id());
    println!("送 prompt: {prompt}");
    println!("--- agent 回覆 ---");
    let finished = session
        .prompt(&prompt)
        .await
        .map_err(|e| anyhow::anyhow!("{e}"))?;
    println!("\n--- 完成：stop_reason={} ---", finished.stop_reason);

    // 驗證同一個 session 能跨多輪 prompt()（模擬使用者分好幾則訊息講話）。
    println!("\n送第二輪 prompt（同一個 session）: 現在再加 10，等於多少？");
    println!("--- agent 回覆 ---");
    let finished2 = session
        .prompt("現在再加 10，等於多少？只回數字。")
        .await
        .map_err(|e| anyhow::anyhow!("{e}"))?;
    println!("\n--- 完成：stop_reason={} ---", finished2.stop_reason);

    session.close().await.map_err(|e| anyhow::anyhow!("{e}"))?;
    println!("session 已關閉。");

    Ok(())
}
