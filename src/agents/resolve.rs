//! 開／重建 ACP session 時從 SQLite `agents` 列解析 backend。
//!
//! 不以開機時的 catalog／backends map 為 profile／command 真相來源。

use std::sync::Arc;

use sqlx::sqlite::SqlitePool;

use super::acp::AcpBackend;
use super::base::AgentBackend;
use super::profiles::get_profile;
use crate::config::{AgentConfig, AgentProfileName};
use crate::db::settings::{LoadAgentError, load_enabled_agent};

/// 依名稱從 DB 載入且已啟用的 agent，並組出可 spawn 的 backend。
#[derive(Clone)]
pub struct ResolvedAgent {
    pub name: String,
    pub config: AgentConfig,
    pub backend: Arc<dyn AgentBackend>,
}

impl std::fmt::Debug for ResolvedAgent {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ResolvedAgent")
            .field("name", &self.name)
            .field("config", &self.config)
            .finish_non_exhaustive()
    }
}

#[derive(Debug, thiserror::Error)]
pub enum ResolveAgentError {
    #[error("找不到 agent {0:?}")]
    NotFound(String),
    #[error("agent {0:?} 已停用")]
    Disabled(String),
    #[error("讀取 agents 失敗：{0}")]
    Db(String),
    #[error("組出 agent backend 失敗：{0}")]
    Backend(String),
}

impl From<LoadAgentError> for ResolveAgentError {
    fn from(err: LoadAgentError) -> Self {
        match err {
            LoadAgentError::NotFound(name) => Self::NotFound(name),
            LoadAgentError::Disabled(name) => Self::Disabled(name),
            LoadAgentError::Db(msg) => Self::Db(msg),
        }
    }
}

fn profile_name(profile: AgentProfileName) -> &'static str {
    match profile {
        AgentProfileName::ClaudeCode => "claude-code",
        AgentProfileName::Cursor => "cursor",
        AgentProfileName::Kiro => "kiro",
        AgentProfileName::Codex => "codex",
        AgentProfileName::Agy => "agy",
    }
}

/// 由已載入的 `AgentConfig` 組出 `AcpBackend`。
pub fn backend_from_config(cfg: &AgentConfig) -> Result<Arc<dyn AgentBackend>, ResolveAgentError> {
    let profile = get_profile(profile_name(cfg.profile))
        .map_err(|e| ResolveAgentError::Backend(e.to_string()))?;
    Ok(Arc::new(AcpBackend::new(
        cfg.effective_command().to_string(),
        cfg.effective_args(),
        profile,
    )))
}

/// 從 SQLite 讀取啟用中的 agent 列並組出 backend。
pub async fn resolve_enabled_agent(
    pool: &SqlitePool,
    name: &str,
) -> Result<ResolvedAgent, ResolveAgentError> {
    let config = load_enabled_agent(pool, name).await?;
    let backend = backend_from_config(&config)?;
    Ok(ResolvedAgent {
        name: name.to_string(),
        config,
        backend,
    })
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
    use crate::db::settings::{save, write_unchecked};
    use crate::db::store::Store;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-resolve-agent-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("t.db");
        Store::connect(&path).await.unwrap()
    }

    fn free_port() -> u16 {
        std::net::TcpListener::bind(("127.0.0.1", 0))
            .unwrap()
            .local_addr()
            .unwrap()
            .port()
    }

    /// Spec example: in-memory 仍像 kiro，DB 已改 cursor + model NULL。
    #[tokio::test]
    async fn 開session解析以_db列為準_profile改cursor且model為null() {
        let store = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.agents.insert(
            "crm-devops".to_string(),
            AgentConfig {
                command: "kiro-cli".to_string(),
                args: Some(vec!["acp".to_string()]),
                model: Some("claude-haiku-4.5".to_string()),
                effort: None,
                good_at: "crm".to_string(),
                enabled: true,
                profile: AgentProfileName::Kiro,
            },
        );
        save(store.pool(), &config, None).await.unwrap();

        // 模擬操作員直接改表：profile/command → cursor，model → NULL
        sqlx::query(
            "UPDATE agents SET profile = 'cursor', command = 'agent', args_json = ?, model = NULL \
             WHERE name = 'crm-devops'",
        )
        .bind(r#"["acp"]"#)
        .execute(store.pool())
        .await
        .unwrap();

        let resolved = resolve_enabled_agent(store.pool(), "crm-devops")
            .await
            .expect("應以 DB 列解析成功");
        assert_eq!(resolved.config.profile, AgentProfileName::Cursor);
        assert_eq!(resolved.config.effective_command(), "agent");
        assert_eq!(resolved.config.effective_args(), vec!["acp".to_string()]);
        assert_eq!(resolved.config.model, None);
    }

    #[tokio::test]
    async fn enabled為0時拒絕解析且不fallback() {
        let store = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.agents.insert(
            "crm-devops".to_string(),
            AgentConfig {
                command: "agent".to_string(),
                args: Some(vec!["acp".to_string()]),
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: false,
                profile: AgentProfileName::Cursor,
            },
        );
        // enabled=false 可能被 validate 擋；直接寫入
        write_unchecked(store.pool(), &config).await.unwrap();

        let err = resolve_enabled_agent(store.pool(), "crm-devops")
            .await
            .expect_err("停用 agent 不得解析成功");
        assert!(
            matches!(err, ResolveAgentError::Disabled(ref n) if n == "crm-devops"),
            "{err:?}"
        );
    }

    #[tokio::test]
    async fn 列不存在時拒絕解析且不fallback() {
        let store = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        save(store.pool(), &config, None).await.unwrap();

        let err = resolve_enabled_agent(store.pool(), "nope")
            .await
            .expect_err("缺列不得解析成功");
        assert!(
            matches!(err, ResolveAgentError::NotFound(ref n) if n == "nope"),
            "{err:?}"
        );
    }

    #[tokio::test]
    async fn 解析啟用中的agy_agent() {
        let store = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.agents.insert(
            "agy-worker".to_string(),
            AgentConfig {
                command: String::new(),
                args: None,
                model: None,
                effort: None,
                good_at: "testing".to_string(),
                enabled: true,
                profile: AgentProfileName::Agy,
            },
        );
        save(store.pool(), &config, None).await.unwrap();

        let resolved = resolve_enabled_agent(store.pool(), "agy-worker")
            .await
            .expect("應解析成功");
        assert_eq!(resolved.config.profile, AgentProfileName::Agy);
        assert_eq!(resolved.config.effective_command(), "agy-acp");
        assert!(resolved.config.effective_args().is_empty());
    }
}
