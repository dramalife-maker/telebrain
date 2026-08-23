//! Agent profile：ACP 協定差異（auth、mode 對應、resume 方式）的單一來源。
//!
//! 對應 Python 版 `agents/profiles.py` + `agents/acp.py._start()` 裡依 profile
//! 欄位分支的部分——但這裡改成 trait 多型：`AcpBackend` 的主流程只呼叫這個
//! trait 的方法，不判斷是哪個具體 profile。

use agent_client_protocol::schema::v1::{
    McpServer, NewSessionRequest, SessionId, SessionModeId, SetSessionModeRequest,
};
use agent_client_protocol::{Agent, ConnectionTo};
use async_trait::async_trait;
use std::path::Path;

use super::base::{AgentError, AgentResult, SessionMode};

/// 模型清單中的一筆。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ModelEntry {
    pub id: String,
    pub label: String,
}

/// 每個 profile 自己決定怎麼開/接回 session、要不要 authenticate、
/// model/effort 要用 RPC 設定還是已經在 spawn 參數裡處理過。
#[async_trait]
pub trait AgentProfile: Send + Sync {
    fn name(&self) -> &'static str;

    /// spawn 子行程時的額外參數；CLI 傳 model/effort 的 profile（如 Kiro）在這裡塞。
    /// `skip_agent_permissions` 為 true 時，bypass-gated profile（Claude／Cursor）
    /// 注入跳過授權旗標；Codex／Kiro 一律注入（不看此旗標）。
    fn spawn_args(
        &self,
        base: &[String],
        model: Option<&str>,
        effort: Option<&str>,
        skip_agent_permissions: bool,
    ) -> Vec<String> {
        let _ = (model, effort, skip_agent_permissions);
        base.to_vec()
    }

    /// initialize 完成後要不要 authenticate；預設 no-op。
    async fn authenticate(&self, _connection: &ConnectionTo<Agent>) -> AgentResult<()> {
        Ok(())
    }

    fn mode_id(&self, mode: SessionMode) -> SessionModeId;

    /// 套用 session mode。預設走 ACP 標準的 `session/set_mode`（帶 `mode_id`）；
    /// 沒有 `session/set_mode`、改用 config option 表達 mode 的 profile（如 Codex）
    /// 覆寫這支。
    async fn apply_mode(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &SessionId,
        mode: SessionMode,
    ) -> AgentResult<()> {
        connection
            .send_request(SetSessionModeRequest::new(
                session_id.clone(),
                self.mode_id(mode),
            ))
            .block_task()
            .await
            .map_err(|e| AgentError::Other(e.into()))?;
        Ok(())
    }

    /// 接回一條先前的 session；每個 profile 自己決定呼叫 `session/resume`
    /// 還是 `session/load`，呼叫端不必知道方法名稱。
    async fn resume_session(
        &self,
        connection: &ConnectionTo<Agent>,
        session_id: &str,
        cwd: &Path,
        mcp_servers: Vec<McpServer>,
    ) -> AgentResult<SessionId>;

    /// 開新 session 或接回舊的。沒有 `resume` 時一律走 `session/new`——
    /// 這是 ACP 協定層面所有 agent 共通的行為，不是 profile 差異，
    /// 所以這裡提供預設實作；差異只在 `resume_session` 那一支。
    async fn start_session(
        &self,
        connection: &ConnectionTo<Agent>,
        resume: Option<&str>,
        cwd: &Path,
        mcp_servers: Vec<McpServer>,
    ) -> AgentResult<SessionId> {
        match resume {
            Some(session_id) => {
                self.resume_session(connection, session_id, cwd, mcp_servers)
                    .await
            }
            None => {
                let response = connection
                    .send_request(
                        NewSessionRequest::new(cwd.to_path_buf()).mcp_servers(mcp_servers),
                    )
                    .block_task()
                    .await
                    .map_err(|e| AgentError::Other(e.into()))?;
                Ok(response.session_id)
            }
        }
    }

    /// 列出該 profile 可用的模型。有 CLI 的 profile spawn 解析；
    /// Claude Code 回傳 seeder 同一份靜態清單。
    async fn list_models(&self, _command: &str) -> AgentResult<Vec<ModelEntry>> {
        Ok(vec![])
    }

    /// RPC 設定 model/effort；CLI-配置的 profile（Kiro）覆寫成 no-op，
    /// 因為已經在 `spawn_args` 做掉。
    async fn apply_model_effort(
        &self,
        _connection: &ConnectionTo<Agent>,
        _session_id: &SessionId,
        _model: Option<&str>,
        _effort: Option<&str>,
    ) -> AgentResult<()> {
        Ok(())
    }
}

/// 若 `args` 尚未含相同 token，附加之（避免與 config base args 重複）。
pub fn push_unique_arg(args: &mut Vec<String>, token: &str) {
    if !args.iter().any(|a| a == token) {
        args.push(token.to_string());
    }
}

/// Windows 上無副檔名時：PATH 有 `.cmd` 用 `.cmd`，否則有 `.exe` 用 `.exe`，
/// 否則保留原名交 OS/PATH（避免把僅有 `.exe` 的 CLI 硬補成不存在的 `.cmd`）。
///
/// `std::process::Command` 在 Windows 上不像 cmd.exe 那樣沿 PATHEXT 自動補副檔名，
/// npm／vendor 全域安裝的 CLI（例如 `agent`、`codex`）常常只有 `.cmd` wrapper。
pub fn resolve_command(command: &str) -> String {
    if !cfg!(windows) {
        return command.to_string();
    }
    let lower = command.to_lowercase();
    if lower.ends_with(".exe") || lower.ends_with(".cmd") || lower.ends_with(".bat") {
        return command.to_string();
    }
    if which::which(format!("{command}.cmd")).is_ok() {
        return format!("{command}.cmd");
    }
    if which::which(format!("{command}.exe")).is_ok() {
        return format!("{command}.exe");
    }
    command.to_string()
}

/// Windows 上不帶 `CREATE_NO_WINDOW` spawn 主控台程式，GUI 行程（Tauri）會閃一個
/// cmd 視窗；`list_models` 這類短命的背景探測呼叫一律走這個建構子。
pub fn no_window_command(command: &str) -> tokio::process::Command {
    let cmd = tokio::process::Command::new(resolve_command(command));
    #[cfg(windows)]
    let mut cmd = cmd;
    #[cfg(windows)]
    {
        const CREATE_NO_WINDOW: u32 = 0x08000000;
        cmd.creation_flags(CREATE_NO_WINDOW);
    }
    cmd
}

pub fn list_models_cli_error(label: &str, output: &std::process::Output) -> AgentError {
    let stderr = String::from_utf8_lossy(&output.stderr);
    let stderr = stderr.trim();
    if stderr.is_empty() {
        AgentError::Other(anyhow::anyhow!("{label} exited {}", output.status))
    } else {
        AgentError::Other(anyhow::anyhow!(
            "{label} exited {}: {stderr}",
            output.status
        ))
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolve_command_已有副檔名時原樣回傳() {
        assert_eq!(resolve_command("foo.exe"), "foo.exe");
        assert_eq!(resolve_command("foo.cmd"), "foo.cmd");
    }
}
