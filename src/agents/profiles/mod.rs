pub mod agy;
pub mod claude_code;
pub mod codex;
pub mod cursor;
pub mod kiro;

use std::sync::Arc;

use super::profile::AgentProfile;

pub fn get_profile(name: &str) -> anyhow::Result<Arc<dyn AgentProfile>> {
    match name {
        "claude-code" => Ok(Arc::new(claude_code::ClaudeCodeProfile)),
        "cursor" => Ok(Arc::new(cursor::CursorProfile)),
        "kiro" => Ok(Arc::new(kiro::KiroProfile)),
        "codex" => Ok(Arc::new(codex::CodexProfile)),
        "agy" => Ok(Arc::new(agy::AgyProfile)),
        other => {
            anyhow::bail!(
                "未知的 agent profile {other:?}；可用的有 claude-code, cursor, kiro, codex, agy"
            )
        }
    }
}
