//! Agent backend 的抽象介面。介面不洩漏特定協定概念。
//!
//! 對應 Python 版 `agents/base.py`。串流更新走 `EventSink`（單向），
//! 權限徵詢走 `PermissionGate`（要回值）。`open_session` 的 mode 必填
//! （`Auto`／`Bypass`；語意由各 agent profile 的 mode id 與 spawn 旗標實作）。

use async_trait::async_trait;
use std::sync::Arc;

/// AUTO | BYPASS；不含 ask / plan。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SessionMode {
    /// 例行工具與編輯可 auto-allow；高風險仍可觸發權限提示。
    Auto,
    /// 略過權限提示；對齊各 profile 完整 skip-permission CLI。
    Bypass,
}

#[derive(Debug, Clone, Default)]
pub struct PermissionAsk {
    /// 動作類別，例如 execute / edit / read。MCP 工具一律是 other。
    pub kind: String,
    /// MCP 工具的格式是 `mcp__<server>__<工具>`。
    pub title: String,
    /// 完整指令字串，來自 ACP 的 raw_input.command。
    pub command: Option<String>,
    pub raw: serde_json::Map<String, serde_json::Value>,
}

/// 回 `true` 放行、`false` 拒絕。實作端負責翻譯成該協定的回應格式。
#[async_trait]
pub trait PermissionGate: Send + Sync {
    async fn on_permission(&self, ask: PermissionAsk) -> bool;
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum AgentEvent {
    TextChunk {
        text: String,
    },
    /// ACP `AgentThoughtChunk`；僅作活動訊號，不渲染內文。
    ThoughtChunk,
    ToolEvent {
        kind: String,
        title: String,
        command: Option<String>,
    },
}

#[async_trait]
pub trait EventSink: Send + Sync {
    async fn on_event(&self, event: AgentEvent);
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Finished {
    pub stop_reason: String,
    pub total_tokens: Option<u64>,
}

/// 決定 agent 那端看到的工具前綴 `mcp__<name>__`。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct McpServerRef {
    pub name: String,
    pub url: String,
    pub token: String,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum TimeoutPhase {
    /// 初始化握手（initialize／authenticate／session start／mode／model）。
    Initialization,
    /// 單次 prompt 執行。
    Prompt,
}

impl std::fmt::Display for TimeoutPhase {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match self {
            Self::Initialization => write!(f, "初始化握手"),
            Self::Prompt => write!(f, "prompt 執行"),
        }
    }
}

#[derive(Debug, thiserror::Error)]
pub enum AgentError {
    #[error("執行逾時（{phase}，超過 {secs} 秒無活動）")]
    Timeout { phase: TimeoutPhase, secs: u64 },
    #[error("{0}")]
    Other(#[from] anyhow::Error),
}

pub type AgentResult<T> = Result<T, AgentError>;

/// ACP 協定層對「agent CLI 未登入／登入過期」只會回一句籠統的
/// `dispatch failure`，沒有結構化錯誤碼可分辨成因。這裡先用已知字串比對，
/// 命中就在原始錯誤前加一句提示；之後從 `acp-stderr.log`（見 `acp_shim`）
/// 觀察到更多樣本，再擴充關鍵字。
pub fn login_hint(err_text: &str) -> Option<&'static str> {
    if err_text.to_lowercase().contains("dispatch failure") {
        Some("⚠️ 可能是 agent CLI 登入過期，請重新登入後再試。")
    } else {
        None
    }
}

/// 開新／resume session 用的選項；欄位太多，集中成一個結構比一長串參數清楚。
pub struct OpenSessionOptions {
    pub cwd: String,
    pub mode: SessionMode,
    pub on_event: Arc<dyn EventSink>,
    pub on_permission: Arc<dyn PermissionGate>,
    pub model: Option<String>,
    pub effort: Option<String>,
    pub mcp_servers: Vec<McpServerRef>,
}

#[async_trait]
pub trait AgentSession: Send + Sync {
    fn session_id(&self) -> &str;

    /// 送一輪對話並等它跑完。
    async fn prompt(&self, text: &str) -> AgentResult<Finished>;

    async fn cancel(&self) -> AgentResult<()>;

    /// 關閉 session 並收掉底下的 agent 行程。
    async fn close(&self) -> AgentResult<()>;
}

#[async_trait]
pub trait AgentBackend: Send + Sync {
    async fn open_session(&self, opts: OpenSessionOptions) -> AgentResult<Box<dyn AgentSession>>;

    /// 接回一條先前的 session。
    ///
    /// 實作端必須重新套用 mode / model / effort（resume 後會回到 agent 預設）。
    async fn resume_session(
        &self,
        session_id: &str,
        opts: OpenSessionOptions,
    ) -> AgentResult<Box<dyn AgentSession>>;

    async fn aclose(&self);
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn session_mode_只有_auto_與_bypass() {
        assert_ne!(SessionMode::Auto, SessionMode::Bypass);
        let modes = [SessionMode::Auto, SessionMode::Bypass];
        assert_eq!(modes.len(), 2);
        match modes[0] {
            SessionMode::Auto | SessionMode::Bypass => {}
        }
    }

    #[test]
    fn timeout_display_包含階段與秒數() {
        let err = AgentError::Timeout {
            phase: TimeoutPhase::Initialization,
            secs: 60,
        };
        let s = err.to_string();
        assert!(s.contains("初始化握手"), "{s}");
        assert!(s.contains("60"), "{s}");
        assert!(s.contains("逾時"), "{s}");
        assert!(s.contains("無活動"), "{s}");
        assert!(!s.contains("無回應"), "{s}");

        let err = AgentError::Timeout {
            phase: TimeoutPhase::Prompt,
            secs: 600,
        };
        let s = err.to_string();
        assert!(s.contains("prompt 執行"), "{s}");
        assert!(s.contains("600"), "{s}");
        assert!(s.contains("無活動"), "{s}");
        assert!(!s.contains("無回應"), "{s}");
    }

    #[test]
    fn login_hint_命中_dispatch_failure不分大小寫() {
        assert!(login_hint("Internal error: dispatch failure").is_some());
        assert!(login_hint("DISPATCH FAILURE").is_some());
        assert!(login_hint("...Dispatch Failure...").is_some());
    }

    #[test]
    fn login_hint_無關錯誤回none() {
        assert!(login_hint("執行逾時（prompt 執行，超過 600 秒無活動）").is_none());
        assert!(login_hint("connection refused").is_none());
    }
}
