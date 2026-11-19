//! 自 SettingsState 計算 status／brain／logs 指紋，供非資料庫事件偵測。

use std::collections::hash_map::DefaultHasher;
use std::hash::{Hash, Hasher};
use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::sync::atomic::Ordering;

use sqlx::Row;

use super::events::NonDbSources;
use super::state::{RuntimeMode, SettingsState};

/// 以 SettingsState 為來源的非 DB 指紋。
pub struct SettingsNonDbSources {
    state: SettingsState,
}

impl SettingsNonDbSources {
    pub fn new(state: SettingsState) -> Self {
        Self { state }
    }
}

fn hash_of(value: &impl Hash) -> u64 {
    let mut h = DefaultHasher::new();
    value.hash(&mut h);
    h.finish()
}

fn logs_dir(db_path: &Path) -> PathBuf {
    db_path
        .parent()
        .unwrap_or_else(|| Path::new("."))
        .join("logs")
}

/// 最新日誌檔的 (len, mtime_secs)；無檔時為 (0, 0)。
fn newest_log_meta(db_path: &Path) -> (u64, u64) {
    let dir = logs_dir(db_path);
    let Ok(entries) = std::fs::read_dir(&dir) else {
        return (0, 0);
    };
    let mut best: Option<(u64, u64)> = None;
    for entry in entries.flatten() {
        let path = entry.path();
        let name = path.file_name().and_then(|n| n.to_str()).unwrap_or("");
        if !name.starts_with("telebrain.log") {
            continue;
        }
        let Ok(meta) = entry.metadata() else {
            continue;
        };
        let len = meta.len();
        let mtime = meta
            .modified()
            .ok()
            .and_then(|t| t.duration_since(std::time::UNIX_EPOCH).ok())
            .map(|d| d.as_secs())
            .unwrap_or(0);
        match best {
            None => best = Some((len, mtime)),
            Some((_, prev_mtime)) if mtime >= prev_mtime => best = Some((len, mtime)),
            Some(_) => {}
        }
    }
    best.unwrap_or((0, 0))
}

async fn brain_fingerprint(state: &SettingsState) -> u64 {
    use crate::db::settings::{LoadAgentError, load_enabled_agent};

    let Some(store) = state.store.as_ref() else {
        return hash_of(&("none", Option::<String>::None, Option::<String>::None));
    };
    let result: anyhow::Result<(String, Option<String>, &'static str)> = async {
        let settings = sqlx::query(
            "SELECT chat_group_id, chat_home_thread_id, brain_agent, brain_model FROM app_settings WHERE id = 1",
        )
        .fetch_optional(&state.settings_pool)
        .await?
        .ok_or_else(|| anyhow::anyhow!("尚未建立設定"))?;
        let chat_id = settings.try_get::<i64, _>("chat_group_id")?.to_string();
        let thread_id = settings
            .try_get::<Option<i64>, _>("chat_home_thread_id")?
            .map(|id| id.to_string());
        let configured_agent: String = settings.try_get("brain_agent")?;
        let configured_model: Option<String> = settings.try_get("brain_model")?;
        let session = store.get_session(&chat_id, thread_id.as_deref()).await?;
        let (agent, source) = match session {
            Some(record) => (record.agent, "session"),
            None => (configured_agent.clone(), "config"),
        };
        let model = match load_enabled_agent(store.pool(), &agent).await {
            Ok(row) => row.model,
            Err(LoadAgentError::NotFound(_) | LoadAgentError::Disabled(_)) => {
                if agent == configured_agent {
                    configured_model
                } else {
                    None
                }
            }
            Err(error) => return Err(error.into()),
        };
        Ok((agent, model, source))
    }
    .await;
    match result {
        Ok((agent, model, source)) => hash_of(&(agent, model, source)),
        Err(_) => hash_of(&"brain-error"),
    }
}

#[async_trait::async_trait]
impl NonDbSources for SettingsNonDbSources {
    async fn status_fp(&self) -> u64 {
        let snap = self.state.runtime.lock().unwrap().clone();
        let pending = self.state.settings_pending_apply.load(Ordering::SeqCst);
        // 不含 uptime_seconds：該欄每秒變動，不能當「有意義的狀態變化」。
        let mode = match snap.mode {
            RuntimeMode::Setup => "setup",
            RuntimeMode::Running => "running",
        };
        hash_of(&(mode, snap.reason, pending))
    }

    async fn brain_fp(&self) -> u64 {
        brain_fingerprint(&self.state).await
    }

    async fn logs_fp(&self) -> u64 {
        hash_of(&newest_log_meta(self.state.db_path.as_ref()))
    }
}

/// 啟動 SettingsState 的非 DB 偵測任務。
pub fn spawn_for_state(state: &SettingsState) {
    let sources: Arc<dyn NonDbSources> = Arc::new(SettingsNonDbSources::new(state.clone()));
    state.events.spawn_non_db_watch(sources);
}
