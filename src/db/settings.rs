//! 執行期設定的 SQLite 讀寫：`app_settings`／`chat_allowed`／`agents` 三表
//! 與記憶體 `Config` 互相組裝、拆解。取代原本的 `config.yaml` 讀寫。
//!
//! 對應 openspec change `config-to-sqlite`；資料庫檔案路徑本身不存在這三
//! 表裡，那是啟動參數，不是「設定」的一部分。

use std::collections::HashMap;
use std::path::Path;

use serde::Deserialize;
use sqlx::Row;
use sqlx::sqlite::SqlitePool;

use crate::config::{
    AgentConfig, AgentProfileName, BrainConfig, ChatAccess, ChatConfig, Config, InboxConfig,
    InboxWhitelistEntry, McpConfig, Platform, SaveError, SchedulerConfig,
    normalize_whitelist_label,
};

/// 讀取設定時得到的三種結果；`Invalid` 的訊息不含 yaml 字樣，可直接顯示給操作者。
#[derive(Debug)]
pub enum LoadOutcome {
    /// `app_settings` 尚無列：first-run。
    Empty,
    Invalid(String),
    Loaded(Box<Config>),
}

/// 單列讀取 `agents` 時的錯誤（開／重建 session 路徑用）。
#[derive(Debug, Clone, PartialEq, Eq, thiserror::Error)]
pub enum LoadAgentError {
    #[error("找不到 agent {0:?}")]
    NotFound(String),
    #[error("agent {0:?} 已停用")]
    Disabled(String),
    #[error("讀取 agents 失敗：{0}")]
    Db(String),
}

/// 從 SQLite 載入指定名稱且 `enabled = 1` 的 agent 列。
///
/// 開／重建 ACP session 時呼叫；缺列或停用回傳錯誤，呼叫端不得 fallback
/// 到其他 agent。非 `agents` 表的設定（MCP／allowlist 等）仍須經 settings
/// apply-and-restart 才生效。
pub async fn load_enabled_agent(
    pool: &SqlitePool,
    name: &str,
) -> Result<AgentConfig, LoadAgentError> {
    let row = sqlx::query(
        "SELECT name, profile, command, args_json, model, effort, good_at, enabled \
         FROM agents WHERE name = ?",
    )
    .bind(name)
    .fetch_optional(pool)
    .await
    .map_err(|e| LoadAgentError::Db(e.to_string()))?;

    let Some(row) = row else {
        return Err(LoadAgentError::NotFound(name.to_string()));
    };
    if row.get::<i64, _>("enabled") == 0 {
        return Err(LoadAgentError::Disabled(name.to_string()));
    }

    let profile_str: String = row.get("profile");
    let args_json: Option<String> = row.get("args_json");
    let args: Option<Vec<String>> = args_json
        .as_deref()
        .and_then(|s| serde_json::from_str(s).ok());
    Ok(AgentConfig {
        command: row.get("command"),
        args,
        model: row.get("model"),
        effort: row.get("effort"),
        good_at: row.get("good_at"),
        enabled: true,
        profile: parse_profile(&profile_str),
    })
}

struct AppSettingsRow {
    chat_token: String,
    chat_group_id: i64,
    chat_admin_id: i64,
    chat_home_thread_id: Option<i64>,
    mcp_host: String,
    mcp_port: i64,
    mcp_token: String,
    brain_agent: String,
    brain_model: Option<String>,
    brain_effort: Option<String>,
    brain_briefing: Option<String>,
    operator_salutation: Option<String>,
    brain_session_reset_after_hours: i64,
    brain_doc_download_retention_hours: i64,
    scheduler_poll_interval_seconds: i64,
    scheduler_max_lateness_minutes: i64,
    scheduler_timezone: String,
    inbox_digest_times_json: String,
    inbox_raw_retention_days: i64,
    inbox_summary_retention_days: i64,
    inbox_processed_retention_days: i64,
    inbox_user_client_configured: i64,
    inbox_user_client_api_id: Option<i64>,
    inbox_user_client_api_hash: String,
    inbox_todo_destination: String,
    inbox_todo_mcp_name: String,
    inbox_todo_mcp_url: String,
    inbox_todo_mcp_token: String,
    inbox_todo_instruction: String,
    heartbeat_enabled: i64,
    heartbeat_interval_minutes: i64,
    heartbeat_active_hours: Option<String>,
    inbox_advice_enabled: i64,
}

async fn fetch_app_settings(pool: &SqlitePool) -> sqlx::Result<Option<AppSettingsRow>> {
    let row = sqlx::query(
        "SELECT chat_token, chat_group_id, chat_admin_id, chat_home_thread_id, \
         mcp_host, mcp_port, mcp_token, brain_agent, brain_model, brain_effort, \
         brain_briefing, operator_salutation, brain_session_reset_after_hours, \
         brain_doc_download_retention_hours, \
         scheduler_poll_interval_seconds, \
         scheduler_max_lateness_minutes, scheduler_timezone, \
         inbox_digest_times_json, inbox_raw_retention_days, inbox_summary_retention_days, \
         inbox_processed_retention_days, inbox_user_client_configured, \
         inbox_user_client_api_id, inbox_user_client_api_hash, \
         inbox_todo_destination, inbox_todo_mcp_name, inbox_todo_mcp_url, \
         inbox_todo_mcp_token, inbox_todo_instruction, \
         heartbeat_enabled, heartbeat_interval_minutes, heartbeat_active_hours, \
         inbox_advice_enabled \
         FROM app_settings WHERE id = 1",
    )
    .fetch_optional(pool)
    .await?;
    Ok(row.map(|row| AppSettingsRow {
        chat_token: row.get("chat_token"),
        chat_group_id: row.get("chat_group_id"),
        chat_admin_id: row.get("chat_admin_id"),
        chat_home_thread_id: row.get("chat_home_thread_id"),
        mcp_host: row.get("mcp_host"),
        mcp_port: row.get("mcp_port"),
        mcp_token: row.get("mcp_token"),
        brain_agent: row.get("brain_agent"),
        brain_model: row.get("brain_model"),
        brain_effort: row.get("brain_effort"),
        brain_briefing: row.get("brain_briefing"),
        operator_salutation: row.get("operator_salutation"),
        brain_session_reset_after_hours: row.get("brain_session_reset_after_hours"),
        brain_doc_download_retention_hours: row.get("brain_doc_download_retention_hours"),
        scheduler_poll_interval_seconds: row.get("scheduler_poll_interval_seconds"),
        scheduler_max_lateness_minutes: row.get("scheduler_max_lateness_minutes"),
        scheduler_timezone: row.get("scheduler_timezone"),
        inbox_digest_times_json: row.get("inbox_digest_times_json"),
        inbox_raw_retention_days: row.get("inbox_raw_retention_days"),
        inbox_summary_retention_days: row.get("inbox_summary_retention_days"),
        inbox_processed_retention_days: row.get("inbox_processed_retention_days"),
        inbox_user_client_configured: row.get("inbox_user_client_configured"),
        inbox_user_client_api_id: row.get("inbox_user_client_api_id"),
        inbox_user_client_api_hash: row.get("inbox_user_client_api_hash"),
        inbox_todo_destination: row.get("inbox_todo_destination"),
        inbox_todo_mcp_name: row.get("inbox_todo_mcp_name"),
        inbox_todo_mcp_url: row.get("inbox_todo_mcp_url"),
        inbox_todo_mcp_token: row.get("inbox_todo_mcp_token"),
        inbox_todo_instruction: row.get("inbox_todo_instruction"),
        heartbeat_enabled: row.get("heartbeat_enabled"),
        heartbeat_interval_minutes: row.get("heartbeat_interval_minutes"),
        heartbeat_active_hours: row.get("heartbeat_active_hours"),
        inbox_advice_enabled: row.get("inbox_advice_enabled"),
    }))
}

async fn fetch_inbox_whitelist(
    pool: &SqlitePool,
    kind: &str,
) -> sqlx::Result<Vec<InboxWhitelistEntry>> {
    let rows =
        sqlx::query("SELECT chat_id, label FROM inbox_whitelist WHERE kind = ? ORDER BY chat_id")
            .bind(kind)
            .fetch_all(pool)
            .await?;
    Ok(rows
        .iter()
        .map(|row| InboxWhitelistEntry {
            chat_id: row.get("chat_id"),
            label: normalize_whitelist_label(row.get::<Option<String>, _>("label")),
        })
        .collect())
}

async fn fetch_chat_allowed(pool: &SqlitePool) -> sqlx::Result<HashMap<i64, ChatAccess>> {
    let rows = sqlx::query(
        "SELECT chat_id, user_ids_json, require_mention, thread_ids_json, label FROM chat_allowed",
    )
    .fetch_all(pool)
    .await?;
    let mut allowed = HashMap::new();
    for row in rows {
        let chat_id: i64 = row.get("chat_id");
        let user_ids_json: String = row.get("user_ids_json");
        let user_ids: Vec<i64> = serde_json::from_str(&user_ids_json).unwrap_or_default();
        let thread_ids_json: Option<String> = row.get("thread_ids_json");
        let thread_ids: Option<Vec<Option<i64>>> = thread_ids_json
            .as_deref()
            .and_then(|s| serde_json::from_str(s).ok());
        let label: Option<String> = row.get::<Option<String>, _>("label").and_then(|s| {
            let trimmed = s.trim();
            if trimmed.is_empty() {
                None
            } else {
                Some(trimmed.to_string())
            }
        });
        allowed.insert(
            chat_id,
            ChatAccess {
                user_ids,
                require_mention: row.get::<i64, _>("require_mention") != 0,
                thread_ids,
                label,
            },
        );
    }
    Ok(allowed)
}

async fn fetch_agents(pool: &SqlitePool) -> sqlx::Result<HashMap<String, AgentConfig>> {
    let rows = sqlx::query(
        "SELECT name, profile, command, args_json, model, effort, good_at, enabled FROM agents",
    )
    .fetch_all(pool)
    .await?;
    let mut agents = HashMap::new();
    for row in rows {
        let name: String = row.get("name");
        let profile_str: String = row.get("profile");
        let profile = parse_profile(&profile_str);
        let args_json: Option<String> = row.get("args_json");
        let args: Option<Vec<String>> = args_json
            .as_deref()
            .and_then(|s| serde_json::from_str(s).ok());
        agents.insert(
            name,
            AgentConfig {
                command: row.get("command"),
                args,
                model: row.get("model"),
                effort: row.get("effort"),
                good_at: row.get("good_at"),
                enabled: row.get::<i64, _>("enabled") != 0,
                profile,
            },
        );
    }
    Ok(agents)
}

fn parse_profile(s: &str) -> AgentProfileName {
    match s {
        "cursor" => AgentProfileName::Cursor,
        "kiro" => AgentProfileName::Kiro,
        "codex" => AgentProfileName::Codex,
        "agy" => AgentProfileName::Agy,
        _ => AgentProfileName::ClaudeCode,
    }
}

fn profile_str(profile: AgentProfileName) -> &'static str {
    match profile {
        AgentProfileName::ClaudeCode => "claude-code",
        AgentProfileName::Cursor => "cursor",
        AgentProfileName::Kiro => "kiro",
        AgentProfileName::Codex => "codex",
        AgentProfileName::Agy => "agy",
    }
}

fn assemble(
    settings: AppSettingsRow,
    allowed: HashMap<i64, ChatAccess>,
    agents: HashMap<String, AgentConfig>,
    dm_whitelist: Vec<InboxWhitelistEntry>,
    group_whitelist: Vec<InboxWhitelistEntry>,
) -> Config {
    let digest_times: Vec<String> =
        serde_json::from_str(&settings.inbox_digest_times_json).unwrap_or_default();
    Config {
        chat: ChatConfig {
            platform: Platform::Telegram,
            token: settings.chat_token,
            allowed,
            group_id: settings.chat_group_id,
            admin_id: settings.chat_admin_id,
            home_thread_id: settings.chat_home_thread_id,
        },
        mcp: McpConfig {
            host: settings.mcp_host,
            port: settings.mcp_port as u16,
            token: settings.mcp_token,
        },
        brain: BrainConfig {
            agent: settings.brain_agent,
            model: settings.brain_model,
            effort: settings.brain_effort,
            briefing: settings.brain_briefing.and_then(|s| {
                let trimmed = s.trim();
                if trimmed.is_empty() { None } else { Some(s) }
            }),
            operator_salutation: settings.operator_salutation.and_then(|s| {
                let trimmed = s.trim();
                if trimmed.is_empty() {
                    None
                } else {
                    Some(trimmed.to_string())
                }
            }),
            session_reset_after_hours: settings.brain_session_reset_after_hours as u64,
            doc_download_retention_hours: settings.brain_doc_download_retention_hours as u64,
        },
        scheduler: SchedulerConfig {
            poll_interval_seconds: settings.scheduler_poll_interval_seconds as u64,
            max_lateness_minutes: settings.scheduler_max_lateness_minutes as u64,
            timezone: settings.scheduler_timezone,
        },
        inbox: InboxConfig {
            digest_times: InboxConfig::normalize_digest_times(digest_times),
            raw_retention_days: settings.inbox_raw_retention_days.max(0) as u32,
            summary_retention_days: settings.inbox_summary_retention_days.max(0) as u32,
            processed_retention_days: settings.inbox_processed_retention_days.max(0) as u32,
            dm_whitelist,
            group_whitelist,
            user_client_configured: settings.inbox_user_client_configured != 0,
            user_client_api_id: settings
                .inbox_user_client_api_id
                .and_then(|id| i32::try_from(id).ok())
                .filter(|&id| id > 0),
            user_client_api_hash: settings.inbox_user_client_api_hash,
            todo_destination: crate::config::TodoDestination::parse(
                &settings.inbox_todo_destination,
            )
            .unwrap_or_default(),
            todo_mcp_name: settings.inbox_todo_mcp_name,
            todo_mcp_url: settings.inbox_todo_mcp_url,
            todo_mcp_token: settings.inbox_todo_mcp_token,
            todo_instruction: settings.inbox_todo_instruction,
            advice_enabled: settings.inbox_advice_enabled != 0,
        },
        heartbeat: crate::config::HeartbeatConfig {
            enabled: settings.heartbeat_enabled != 0,
            interval_minutes: settings.heartbeat_interval_minutes.max(0) as u64,
            active_hours: settings
                .heartbeat_active_hours
                .map(|s| s.trim().to_string())
                .filter(|s| !s.is_empty()),
        },
        agents,
    }
}

/// 讀取 `app_settings`／`chat_allowed`／`agents`，組裝並驗證記憶體 `Config`。
pub async fn load(pool: &SqlitePool) -> sqlx::Result<LoadOutcome> {
    let Some(settings) = fetch_app_settings(pool).await? else {
        return Ok(LoadOutcome::Empty);
    };
    let allowed = fetch_chat_allowed(pool).await?;
    let agents = fetch_agents(pool).await?;
    let dm_whitelist = fetch_inbox_whitelist(pool, "dm").await?;
    let group_whitelist = fetch_inbox_whitelist(pool, "group").await?;
    let config = assemble(settings, allowed, agents, dm_whitelist, group_whitelist);
    if let Err(err) = config.validate() {
        return Ok(LoadOutcome::Invalid(err.to_string()));
    }
    Ok(LoadOutcome::Loaded(Box::new(config)))
}

/// 驗證（含 port 可用性）通過才寫入；寫入以一個交易覆寫三表。
/// `bound_by_us` 見 `Config::validate_for_save`。
pub async fn save(
    pool: &SqlitePool,
    config: &Config,
    bound_by_us: Option<(&str, u16)>,
) -> Result<(), SaveError> {
    let errors = config.validate_for_save(bound_by_us);
    if !errors.is_empty() {
        return Err(SaveError::Validation(errors));
    }
    write_unchecked(pool, config).await?;
    Ok(())
}

/// 不驗證直接寫入三表；供已驗證過的呼叫端（`save`／`import_yaml_if_empty`）
/// 與測試種子資料使用。
pub(crate) async fn write_unchecked(pool: &SqlitePool, config: &Config) -> Result<(), sqlx::Error> {
    let mut config = config.clone();
    for agent in config.agents.values_mut() {
        agent.materialize_profile_defaults();
    }

    let digest_times_json = serde_json::to_string(&InboxConfig::normalize_digest_times(
        config.inbox.digest_times.clone(),
    ))
    .unwrap_or_else(|_| "[\"12:30\",\"20:00\"]".to_string());

    let mut tx = pool.begin().await?;
    sqlx::query(
        "INSERT INTO app_settings \
         (id, chat_token, chat_group_id, chat_admin_id, chat_home_thread_id, \
          mcp_host, mcp_port, mcp_token, brain_agent, brain_model, brain_effort, \
          brain_briefing, operator_salutation, brain_session_reset_after_hours, \
          brain_doc_download_retention_hours, \
          scheduler_poll_interval_seconds, \
          scheduler_max_lateness_minutes, scheduler_timezone, \
          inbox_digest_times_json, inbox_raw_retention_days, inbox_summary_retention_days, \
          inbox_processed_retention_days, inbox_user_client_configured, \
          inbox_user_client_api_id, inbox_user_client_api_hash, \
          inbox_todo_destination, inbox_todo_mcp_name, inbox_todo_mcp_url, \
          inbox_todo_mcp_token, inbox_todo_instruction, \
          heartbeat_enabled, heartbeat_interval_minutes, heartbeat_active_hours, \
          inbox_advice_enabled) \
         VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) \
         ON CONFLICT(id) DO UPDATE SET \
         chat_token = excluded.chat_token, \
         chat_group_id = excluded.chat_group_id, \
         chat_admin_id = excluded.chat_admin_id, \
         chat_home_thread_id = excluded.chat_home_thread_id, \
         mcp_host = excluded.mcp_host, \
         mcp_port = excluded.mcp_port, \
         mcp_token = excluded.mcp_token, \
         brain_agent = excluded.brain_agent, \
         brain_model = excluded.brain_model, \
         brain_effort = excluded.brain_effort, \
         brain_briefing = excluded.brain_briefing, \
         operator_salutation = excluded.operator_salutation, \
         brain_session_reset_after_hours = excluded.brain_session_reset_after_hours, \
         brain_doc_download_retention_hours = excluded.brain_doc_download_retention_hours, \
         scheduler_poll_interval_seconds = excluded.scheduler_poll_interval_seconds, \
         scheduler_max_lateness_minutes = excluded.scheduler_max_lateness_minutes, \
         scheduler_timezone = excluded.scheduler_timezone, \
         inbox_digest_times_json = excluded.inbox_digest_times_json, \
         inbox_raw_retention_days = excluded.inbox_raw_retention_days, \
         inbox_summary_retention_days = excluded.inbox_summary_retention_days, \
         inbox_processed_retention_days = excluded.inbox_processed_retention_days, \
         inbox_user_client_configured = excluded.inbox_user_client_configured, \
         inbox_user_client_api_id = excluded.inbox_user_client_api_id, \
         inbox_user_client_api_hash = excluded.inbox_user_client_api_hash, \
         inbox_todo_destination = excluded.inbox_todo_destination, \
         inbox_todo_mcp_name = excluded.inbox_todo_mcp_name, \
         inbox_todo_mcp_url = excluded.inbox_todo_mcp_url, \
         inbox_todo_mcp_token = excluded.inbox_todo_mcp_token, \
         inbox_todo_instruction = excluded.inbox_todo_instruction, \
         heartbeat_enabled = excluded.heartbeat_enabled, \
         heartbeat_interval_minutes = excluded.heartbeat_interval_minutes, \
         heartbeat_active_hours = excluded.heartbeat_active_hours, \
         inbox_advice_enabled = excluded.inbox_advice_enabled",
    )
    .bind(&config.chat.token)
    .bind(config.chat.group_id)
    .bind(config.chat.admin_id)
    .bind(config.chat.home_thread_id)
    .bind(&config.mcp.host)
    .bind(config.mcp.port as i64)
    .bind(&config.mcp.token)
    .bind(&config.brain.agent)
    .bind(&config.brain.model)
    .bind(&config.brain.effort)
    .bind(
        config
            .brain
            .briefing
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty()),
    )
    .bind(
        config
            .brain
            .operator_salutation
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty()),
    )
    .bind(config.brain.session_reset_after_hours as i64)
    .bind(config.brain.doc_download_retention_hours as i64)
    .bind(config.scheduler.poll_interval_seconds as i64)
    .bind(config.scheduler.max_lateness_minutes as i64)
    .bind(&config.scheduler.timezone)
    .bind(&digest_times_json)
    .bind(config.inbox.raw_retention_days as i64)
    .bind(config.inbox.summary_retention_days as i64)
    .bind(config.inbox.processed_retention_days as i64)
    .bind(i64::from(config.inbox.user_client_configured))
    .bind(config.inbox.user_client_api_id.map(i64::from))
    .bind(&config.inbox.user_client_api_hash)
    .bind(config.inbox.todo_destination.as_str())
    .bind(&config.inbox.todo_mcp_name)
    .bind(&config.inbox.todo_mcp_url)
    .bind(&config.inbox.todo_mcp_token)
    .bind(&config.inbox.todo_instruction)
    .bind(i64::from(config.heartbeat.enabled))
    .bind(config.heartbeat.interval_minutes as i64)
    .bind(config.heartbeat.normalized_active_hours())
    .bind(i64::from(config.inbox.advice_enabled))
    .execute(&mut *tx)
    .await?;

    sqlx::query("DELETE FROM chat_allowed")
        .execute(&mut *tx)
        .await?;
    for (chat_id, access) in &config.chat.allowed {
        let user_ids_json = serde_json::to_string(&access.user_ids).unwrap_or_default();
        let thread_ids_json = access
            .thread_ids
            .as_ref()
            .map(|ids| serde_json::to_string(ids).unwrap_or_default());
        let label = access
            .label
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty());
        sqlx::query(
            "INSERT INTO chat_allowed (chat_id, user_ids_json, require_mention, thread_ids_json, label) \
             VALUES (?, ?, ?, ?, ?)",
        )
        .bind(chat_id)
        .bind(user_ids_json)
        .bind(i64::from(access.require_mention))
        .bind(thread_ids_json)
        .bind(label)
        .execute(&mut *tx)
        .await?;
    }

    sqlx::query("DELETE FROM inbox_whitelist WHERE kind = 'dm'")
        .execute(&mut *tx)
        .await?;
    for entry in &config.inbox.dm_whitelist {
        let label = normalize_whitelist_label(entry.label.clone());
        sqlx::query("INSERT INTO inbox_whitelist (chat_id, kind, label) VALUES (?, 'dm', ?)")
            .bind(entry.chat_id)
            .bind(label)
            .execute(&mut *tx)
            .await?;
    }
    sqlx::query("DELETE FROM inbox_whitelist WHERE kind = 'group'")
        .execute(&mut *tx)
        .await?;
    for entry in &config.inbox.group_whitelist {
        let label = normalize_whitelist_label(entry.label.clone());
        sqlx::query("INSERT INTO inbox_whitelist (chat_id, kind, label) VALUES (?, 'group', ?)")
            .bind(entry.chat_id)
            .bind(label)
            .execute(&mut *tx)
            .await?;
    }

    sqlx::query("DELETE FROM agents").execute(&mut *tx).await?;
    for (name, agent) in &config.agents {
        let args_json = agent
            .args
            .as_ref()
            .map(|args| serde_json::to_string(args).unwrap_or_default());
        sqlx::query(
            "INSERT INTO agents (name, profile, command, args_json, model, effort, good_at, enabled) \
             VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
        )
        .bind(name)
        .bind(profile_str(agent.profile))
        .bind(&agent.command)
        .bind(args_json)
        .bind(&agent.model)
        .bind(&agent.effort)
        .bind(&agent.good_at)
        .bind(i64::from(agent.enabled))
        .execute(&mut *tx)
        .await?;
    }

    tx.commit().await?;
    Ok(())
}

/// 舊版 `config.yaml` 的形狀（含 `database` 欄位）；只用於一次性 import，
/// 讀完即轉成當前 `Config`（不含 `database`）。
#[derive(Debug, Deserialize)]
#[serde(deny_unknown_fields)]
struct LegacyYamlConfig {
    #[allow(dead_code)]
    #[serde(default)]
    database: std::path::PathBuf,
    chat: ChatConfig,
    mcp: McpConfig,
    brain: BrainConfig,
    #[serde(default)]
    scheduler: SchedulerConfig,
    #[serde(default)]
    inbox: InboxConfig,
    agents: HashMap<String, AgentConfig>,
    /// 舊版 yaml 可能含此區塊；匯入時略過。
    #[serde(default)]
    #[allow(dead_code)]
    permissions: Option<serde_yaml::Value>,
}

impl From<LegacyYamlConfig> for Config {
    fn from(legacy: LegacyYamlConfig) -> Self {
        Config {
            chat: legacy.chat,
            mcp: legacy.mcp,
            brain: legacy.brain,
            scheduler: legacy.scheduler,
            inbox: legacy.inbox,
            heartbeat: Default::default(),
            agents: legacy.agents,
        }
    }
}

/// 一次性匯入結果；僅供 log／診斷用，呼叫端一律視為成功（匯入失敗不擋開庫）。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ImportOutcome {
    /// `app_settings` 已有列，不嘗試匯入。
    NotAttempted,
    /// `app_settings` 無列，且 db_path 旁沒有 `config.yaml`。
    NoSiblingFile,
    /// 找到 `config.yaml` 但解析或驗證失敗，未寫入任何設定列。
    Failed,
    /// 已成功匯入並寫入三表。
    Imported,
}

/// 若 `app_settings` 尚無列，嘗試從 `db_path` 同目錄的 `config.yaml` 匯入。
pub async fn import_yaml_if_empty(
    pool: &SqlitePool,
    db_path: &Path,
) -> sqlx::Result<ImportOutcome> {
    if fetch_app_settings(pool).await?.is_some() {
        return Ok(ImportOutcome::NotAttempted);
    }
    let yaml_path = db_path
        .parent()
        .unwrap_or_else(|| Path::new("."))
        .join("config.yaml");
    if !yaml_path.exists() {
        return Ok(ImportOutcome::NoSiblingFile);
    }
    let Ok(text) = std::fs::read_to_string(&yaml_path) else {
        return Ok(ImportOutcome::Failed);
    };
    let Ok(legacy) = serde_yaml::from_str::<LegacyYamlConfig>(&text) else {
        return Ok(ImportOutcome::Failed);
    };
    let config: Config = legacy.into();
    if config.validate().is_err() {
        return Ok(ImportOutcome::Failed);
    }
    write_unchecked(pool, &config).await?;
    Ok(ImportOutcome::Imported)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
    use crate::db::store::Store;

    async fn temp_store() -> (Store, std::path::PathBuf) {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-settings-store-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("t.db");
        (Store::connect(&path).await.unwrap(), path)
    }

    #[tokio::test]
    async fn load_空庫回_empty() {
        let (store, _) = temp_store().await;
        match load(store.pool()).await.unwrap() {
            LoadOutcome::Empty => {}
            _ => panic!("空庫應回 Empty"),
        }
    }

    /// 指定一個當下空閒的 port，避免與本機正在跑的服務撞 8765。
    fn free_port() -> u16 {
        std::net::TcpListener::bind(("127.0.0.1", 0))
            .unwrap()
            .local_addr()
            .unwrap()
            .port()
    }

    #[tokio::test]
    async fn save_後_load_回組裝且驗證通過的_config() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        save(store.pool(), &config, None).await.unwrap();

        match load(store.pool()).await.unwrap() {
            LoadOutcome::Loaded(loaded) => {
                assert_eq!(loaded.chat.token, "bot-token");
                assert_eq!(loaded.chat.admin_id, 1);
                assert_eq!(loaded.chat.group_id, -100);
                assert_eq!(loaded.chat.allowed.get(&-100).unwrap().user_ids, vec![1]);
                assert_eq!(loaded.mcp.token, "mcp-token");
                assert_eq!(loaded.brain.agent, "claude-code");
            }
            LoadOutcome::Empty => panic!("save 後應有列"),
            LoadOutcome::Invalid(msg) => panic!("save 後應驗證通過：{msg}"),
        }
    }

    #[tokio::test]
    async fn thread_ids_含_general_的_null_往返不失真() {
        let (store, _) = temp_store().await;
        let contents = MINIMAL_VALID.replace(
            "      user_ids: [1]\n",
            "      user_ids: [1]\n      thread_ids: [null, 42]\n",
        );
        let mut config = parse_and_validate(&contents).unwrap();
        config.mcp.port = free_port();
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(
            loaded.chat.allowed.get(&-100).unwrap().thread_ids,
            Some(vec![None, Some(42)])
        );
    }

    #[tokio::test]
    async fn agent_args_json_為_null_代表_profile_預設_空陣列代表明確空() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.agents.insert(
            "kiro".to_string(),
            AgentConfig {
                command: String::new(),
                args: None,
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: true,
                profile: AgentProfileName::Kiro,
            },
        );
        config.agents.insert(
            "agy".to_string(),
            AgentConfig {
                command: String::new(),
                args: None,
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: true,
                profile: AgentProfileName::Agy,
            },
        );
        config.agents.insert(
            "cursor".to_string(),
            AgentConfig {
                command: "agent".to_string(),
                args: Some(Vec::new()),
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: true,
                profile: AgentProfileName::Cursor,
            },
        );
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        let kiro = loaded.agents.get("kiro").unwrap();
        assert_eq!(kiro.effective_command(), "kiro-cli");
        assert_eq!(kiro.effective_args(), vec!["acp".to_string()]);
        let cursor = loaded.agents.get("cursor").unwrap();
        assert_eq!(cursor.effective_command(), "agent");
        assert!(cursor.effective_args().is_empty());
        let agy = loaded.agents.get("agy").unwrap();
        assert_eq!(agy.effective_command(), "agy-acp");
        assert!(agy.effective_args().is_empty());
        assert_eq!(agy.profile, AgentProfileName::Agy);
    }

    #[tokio::test]
    async fn heartbeat_設定往返且空白時段存_null() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.heartbeat = crate::config::HeartbeatConfig {
            enabled: true,
            interval_minutes: 15,
            active_hours: Some("08:00-23:00".into()),
        };
        save(store.pool(), &config, Some(("127.0.0.1", 8765)))
            .await
            .unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.heartbeat, config.heartbeat);

        config.heartbeat.active_hours = Some("  ".into());
        save(store.pool(), &config, Some(("127.0.0.1", 8765)))
            .await
            .unwrap();
        let raw: Option<String> =
            sqlx::query_scalar("SELECT heartbeat_active_hours FROM app_settings WHERE id = 1")
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(raw, None);
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.heartbeat.active_hours, None);
    }

    #[tokio::test]
    async fn heartbeat_間隔為_0_或時段不合法時存檔被拒() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.heartbeat.interval_minutes = 0;
        assert!(matches!(
            save(store.pool(), &config, Some(("127.0.0.1", 8765))).await,
            Err(SaveError::Validation(_))
        ));
        config.heartbeat.interval_minutes = 30;
        config.heartbeat.active_hours = Some("09:00-09:00".into());
        assert!(matches!(
            save(store.pool(), &config, Some(("127.0.0.1", 8765))).await,
            Err(SaveError::Validation(_))
        ));
    }

    #[tokio::test]
    async fn admin_id_不在任何_user_ids_時_load_回_invalid() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        // 繞過 Config::validate（save 會擋），直接寫入不合法的列，
        // 模擬「資料庫被直接改壞」的情境。
        config.chat.admin_id = 999;
        write_unchecked(store.pool(), &config).await.unwrap();

        match load(store.pool()).await.unwrap() {
            LoadOutcome::Invalid(msg) => assert!(msg.contains("admin_id"), "{msg}"),
            _ => panic!("admin_id 不在 user_ids 時應為 Invalid"),
        }
    }

    #[tokio::test]
    async fn import_有效_sibling_yaml_寫入三表且之後只從_sqlite_讀() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-import-yaml-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("telebrain.db");
        std::fs::write(
            dir.join("config.yaml"),
            format!("database: telebrain.db\n{MINIMAL_VALID}"),
        )
        .unwrap();

        let pool = connect_pool(&db_path).await;
        let outcome = import_yaml_if_empty(&pool, &db_path).await.unwrap();
        assert_eq!(outcome, ImportOutcome::Imported);

        match load(&pool).await.unwrap() {
            LoadOutcome::Loaded(config) => {
                assert_eq!(config.chat.token, "bot-token");
                assert_eq!(config.chat.admin_id, 1);
            }
            _ => panic!("匯入後應可從 SQLite 載入"),
        }

        // 之後不再重新匯入：即使把 YAML 改壞，既有列仍原封不動。
        std::fs::write(dir.join("config.yaml"), "chat: [不是合法結構").unwrap();
        let again = import_yaml_if_empty(&pool, &db_path).await.unwrap();
        assert_eq!(again, ImportOutcome::NotAttempted);
        match load(&pool).await.unwrap() {
            LoadOutcome::Loaded(config) => assert_eq!(config.chat.token, "bot-token"),
            _ => panic!("既有列不應被壞掉的 YAML 影響"),
        }
    }

    #[tokio::test]
    async fn import_無_sibling_yaml_維持_first_run() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-import-none-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("telebrain.db");
        let pool = connect_pool(&db_path).await;

        let outcome = import_yaml_if_empty(&pool, &db_path).await.unwrap();
        assert_eq!(outcome, ImportOutcome::NoSiblingFile);
        match load(&pool).await.unwrap() {
            LoadOutcome::Empty => {}
            _ => panic!("無 sibling YAML 時不應插入任何列"),
        }
    }

    #[tokio::test]
    async fn import_無效_sibling_yaml_不寫入任何列() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-import-invalid-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("telebrain.db");
        std::fs::write(dir.join("config.yaml"), "chat: [不是合法結構").unwrap();
        let pool = connect_pool(&db_path).await;

        let outcome = import_yaml_if_empty(&pool, &db_path).await.unwrap();
        assert_eq!(outcome, ImportOutcome::Failed);
        match load(&pool).await.unwrap() {
            LoadOutcome::Empty => {}
            _ => panic!("解析失敗的 YAML 不應寫入任何列"),
        }
    }

    #[tokio::test]
    async fn import_驗證失敗的_sibling_yaml_不寫入任何列() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-import-invalid-validate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("telebrain.db");
        let bad = MINIMAL_VALID.replace("admin_id: 1", "admin_id: 999");
        std::fs::write(dir.join("config.yaml"), format!("database: t.db\n{bad}")).unwrap();
        let pool = connect_pool(&db_path).await;

        let outcome = import_yaml_if_empty(&pool, &db_path).await.unwrap();
        assert_eq!(outcome, ImportOutcome::Failed);
        match load(&pool).await.unwrap() {
            LoadOutcome::Empty => {}
            _ => panic!("驗證失敗的 YAML 不應寫入任何列"),
        }
    }

    async fn connect_pool(db_path: &std::path::Path) -> SqlitePool {
        use sqlx::sqlite::{SqliteConnectOptions, SqlitePoolOptions};
        let options = SqliteConnectOptions::new()
            .filename(db_path)
            .create_if_missing(true);
        let pool = SqlitePoolOptions::new()
            .connect_with(options)
            .await
            .unwrap();
        sqlx::raw_sql(crate::db::store::SCHEMA_SQL)
            .execute(&pool)
            .await
            .unwrap();
        pool
    }

    #[tokio::test]
    async fn save_驗證失敗時不寫入任何表() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.token = String::new();

        let err = save(store.pool(), &config, None).await.unwrap_err();
        assert!(matches!(err, SaveError::Validation(_)));
        match load(store.pool()).await.unwrap() {
            LoadOutcome::Empty => {}
            _ => panic!("驗證失敗不得寫入任何列"),
        }
    }

    #[tokio::test]
    async fn chat_allowed_label_往返() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.chat.allowed.get_mut(&-100).unwrap().label = Some("工程群".into());
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(
            loaded.chat.allowed.get(&-100).unwrap().label.as_deref(),
            Some("工程群")
        );
    }

    #[tokio::test]
    async fn chat_allowed_無_label_時為_none() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        assert!(config.chat.allowed.get(&-100).unwrap().label.is_none());
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.chat.allowed.get(&-100).unwrap().label, None);
    }

    #[tokio::test]
    async fn brain_briefing_往返() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.brain.briefing = Some("hello {{agents}}".into());
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.brain.briefing.as_deref(), Some("hello {{agents}}"));
    }

    #[tokio::test]
    async fn brain_briefing_空字串存成_null() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.brain.briefing = Some("custom".into());
        save(store.pool(), &config, None).await.unwrap();
        config.brain.briefing = Some(String::new());
        save(store.pool(), &config, None).await.unwrap();

        let row: Option<Option<String>> =
            sqlx::query_scalar("SELECT brain_briefing FROM app_settings WHERE id = 1")
                .fetch_optional(store.pool())
                .await
                .unwrap();
        assert_eq!(row, Some(None), "空字串應存成 NULL");

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert!(
            loaded.brain.briefing.as_ref().is_none_or(|s| s.is_empty()),
            "NULL 應對呼叫端呈現為 absent／空"
        );
    }

    #[tokio::test]
    async fn operator_salutation_往返() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.brain.operator_salutation = Some("阿明".into());
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.brain.operator_salutation.as_deref(), Some("阿明"));
    }

    #[tokio::test]
    async fn operator_salutation_空白存成_null() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.brain.operator_salutation = Some("阿明".into());
        save(store.pool(), &config, None).await.unwrap();
        config.brain.operator_salutation = Some("   ".into());
        save(store.pool(), &config, None).await.unwrap();

        let row: Option<Option<String>> =
            sqlx::query_scalar("SELECT operator_salutation FROM app_settings WHERE id = 1")
                .fetch_optional(store.pool())
                .await
                .unwrap();
        assert_eq!(row, Some(None), "空白應存成 NULL");

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert!(loaded.brain.operator_salutation.is_none());
    }

    #[tokio::test]
    async fn inbox_未設定時刻時載入預設_1230_與_2000() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.inbox.digest_times.clear();
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(
            loaded.inbox.digest_times,
            vec!["12:30".to_string(), "20:00".to_string()]
        );
    }

    #[tokio::test]
    async fn inbox_digest_時刻與白名單往返() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.inbox.digest_times = vec!["09:00".into(), "21:00".into()];
        config.inbox.dm_whitelist =
            vec![crate::config::InboxWhitelistEntry::with_label(111, "小美")];
        config.inbox.group_whitelist = vec![crate::config::InboxWhitelistEntry::new(-100222)];
        config.inbox.raw_retention_days = 14;
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(
            loaded.inbox.digest_times,
            vec!["09:00".to_string(), "21:00".to_string()]
        );
        assert_eq!(
            loaded.inbox.dm_whitelist,
            vec![crate::config::InboxWhitelistEntry::with_label(111, "小美")]
        );
        assert_eq!(
            loaded.inbox.group_whitelist,
            vec![crate::config::InboxWhitelistEntry::new(-100222)]
        );
        assert_eq!(loaded.inbox.raw_retention_days, 14);
    }

    #[tokio::test]
    async fn blank_whitelist_label_is_stored_as_null() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.inbox.dm_whitelist = vec![crate::config::InboxWhitelistEntry {
            chat_id: 111,
            label: Some("   ".into()),
        }];
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.inbox.dm_whitelist.len(), 1);
        assert_eq!(loaded.inbox.dm_whitelist[0].chat_id, 111);
        assert!(loaded.inbox.dm_whitelist[0].label.is_none());
        let db_label: Option<String> =
            sqlx::query_scalar("SELECT label FROM inbox_whitelist WHERE chat_id = 111")
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert!(db_label.is_none());
    }

    #[tokio::test]
    async fn inbox_user_client_configured_往返且設定不含_session_secret() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.inbox.user_client_configured = true;
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert!(loaded.inbox.user_client_configured);
        let masked = loaded.masked();
        assert!(masked.inbox.user_client_configured);
        let json = serde_json::to_value(&masked).unwrap();
        let inbox = json.get("inbox").expect("inbox object");
        assert!(
            inbox.get("session").is_none() && inbox.get("session_secret").is_none(),
            "設定序列化不得含 session secret：{inbox}"
        );
    }

    #[tokio::test]
    async fn round_trip_user_client_api_credentials() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        config.inbox.user_client_api_id = Some(12345);
        config.inbox.user_client_api_hash = "secret-hash".into();
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.inbox.user_client_api_id, Some(12345));
        assert_eq!(loaded.inbox.user_client_api_hash, "secret-hash");
    }

    #[tokio::test]
    async fn round_trip_doc_download_retention_hours() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        assert_eq!(
            config.brain.doc_download_retention_hours, 168,
            "未設定時預設 168 小時"
        );
        config.brain.doc_download_retention_hours = 24;
        save(store.pool(), &config, None).await.unwrap();
        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert_eq!(loaded.brain.doc_download_retention_hours, 24);
    }

    #[tokio::test]
    async fn advice_settings_round_trip() {
        let (store, _) = temp_store().await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.mcp.port = free_port();
        assert!(!config.inbox.advice_enabled);
        config.inbox.advice_enabled = true;
        save(store.pool(), &config, None).await.unwrap();

        let LoadOutcome::Loaded(loaded) = load(store.pool()).await.unwrap() else {
            panic!("應載入成功");
        };
        assert!(loaded.inbox.advice_enabled);
    }
}
