//! 設定檔載入。所有可調的東西集中在 config.yaml，驗證一律 fail fast。
//!
//! 對應 Python 版 `config.py`；`deny_unknown_fields` 對應 pydantic 的
//! `extra="forbid"`，`Config::load()` 裡的檢查對應各個 `model_validator`。

use std::collections::HashMap;
use std::path::{Path, PathBuf};

use serde::{Deserialize, Serialize};

#[derive(Debug, thiserror::Error)]
pub enum ConfigError {
    #[error("找不到設定檔 {0}，可以從 config.example.yaml 複製一份")]
    NotFound(PathBuf),
    #[error("讀取設定檔失敗：{0}")]
    Io(#[from] std::io::Error),
    #[error("設定檔格式錯誤：{0}")]
    Parse(#[from] serde_yaml::Error),
    #[error("{0}")]
    Validation(String),
}

/// API 回傳 secret 欄位時的遮罩值；PUT 收到此值表示「保留原值」。
/// 此字串為保留值，不得作為真實 token 寫入。
pub const SECRET_MASK: &str = "__KEEP__";

/// 逐欄位的驗證錯誤，供設定 API 回傳給頁面標示。
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct FieldError {
    pub field: String,
    pub message: String,
}

#[derive(Debug, thiserror::Error)]
pub enum SaveError {
    #[error("設定驗證失敗")]
    Validation(Vec<FieldError>),
    #[error("寫入設定檔失敗：{0}")]
    Io(#[from] std::io::Error),
    #[error("設定序列化失敗：{0}")]
    Serialize(#[from] serde_yaml::Error),
}

/// 嘗試綁定指定 host/port 判斷可用性；只反映檢查當下，綁定與實際啟動之間
/// 仍可能被搶佔（TOCTOU），正式啟動的 bind 錯誤才是最終依據。
pub fn port_available(host: &str, port: u16) -> bool {
    std::net::TcpListener::bind((host, port)).is_ok()
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct ChatAccess {
    pub user_ids: Vec<i64>,
    #[serde(default)]
    pub require_mention: bool,
    #[serde(default)]
    pub thread_ids: Option<Vec<Option<i64>>>,
}

impl ChatAccess {
    fn validate(&self) -> Result<(), ConfigError> {
        if self.user_ids.is_empty() {
            return Err(ConfigError::Validation("user_ids 不得為空清單".to_string()));
        }
        if let Some(thread_ids) = &self.thread_ids {
            if thread_ids.is_empty() {
                return Err(ConfigError::Validation(
                    "thread_ids 不得為空清單；省略該欄表示不限制 topic".to_string(),
                ));
            }
            if thread_ids.iter().any(|tid| *tid == Some(1)) {
                return Err(ConfigError::Validation(
                    "thread_ids 不得含字面 1；允許 General（主話題）請寫 null".to_string(),
                ));
            }
        }
        Ok(())
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum Platform {
    Telegram,
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct ChatConfig {
    #[serde(default = "default_platform")]
    pub platform: Platform,
    pub token: String,
    /// 哪些 chat_id 允許互動，及各自的白名單使用者與 mention 規則。
    pub allowed: HashMap<i64, ChatAccess>,
    /// 個人 admin supergroup；能開任務 topic。必須也出現在 allowed 裡。
    pub group_id: i64,
    /// 唯一能下 slash 指令的 Telegram user id；須出現在某個 allowed chat 的 user_ids。
    pub admin_id: i64,
    /// 可選；`group_id` 的主場 topic。省略／null = General（內部 `None`）；禁止字面 1。
    #[serde(default)]
    pub home_thread_id: Option<i64>,
}

fn default_platform() -> Platform {
    Platform::Telegram
}

impl ChatConfig {
    fn validate(&self) -> Result<(), ConfigError> {
        if self.allowed.is_empty() {
            return Err(ConfigError::Validation("chat.allowed 不得為空".to_string()));
        }
        for access in self.allowed.values() {
            access.validate()?;
        }
        if !self.allowed.contains_key(&self.group_id) {
            return Err(ConfigError::Validation(format!(
                "chat.group_id = {} 沒有出現在 chat.allowed 裡；group_id 也要有自己的白名單設定",
                self.group_id
            )));
        }
        let admin_known = self
            .allowed
            .values()
            .any(|access| access.user_ids.contains(&self.admin_id));
        if !admin_known {
            return Err(ConfigError::Validation(format!(
                "chat.admin_id = {} 沒有出現在任何 chat.allowed.*.user_ids 裡",
                self.admin_id
            )));
        }
        if self.home_thread_id == Some(1) {
            return Err(ConfigError::Validation(
                "chat.home_thread_id 不得為字面 1；General（主話題）請省略或寫 null".to_string(),
            ));
        }
        Ok(())
    }

    /// 內部主場 thread：`None` = General；`Some("42")` = 設定的 topic。
    pub fn home_thread_key(&self) -> Option<String> {
        self.home_thread_id.map(|id| id.to_string())
    }

    /// 開機 hello 的 `(chat_id, thread_id)`。
    pub fn hello_destination(&self) -> (String, Option<String>) {
        (self.group_id.to_string(), self.home_thread_key())
    }

    /// 是否為該 chat 的主對話（briefing／memory／summary 等 main-only 路徑）。
    pub fn is_main_chat(&self, chat_id: &str, thread_id: Option<&str>) -> bool {
        let group = self.group_id.to_string();
        match self.home_thread_key() {
            Some(home) if chat_id == group => thread_id == Some(home.as_str()),
            _ => thread_id.is_none(),
        }
    }

    pub fn require_mention_for(&self, chat_id: i64) -> bool {
        self.allowed
            .get(&chat_id)
            .map(|access| access.require_mention)
            .unwrap_or(false)
    }
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct McpConfig {
    #[serde(default = "default_mcp_host")]
    pub host: String,
    #[serde(default = "default_mcp_port")]
    pub port: u16,
    pub token: String,
}

fn default_mcp_host() -> String {
    "127.0.0.1".to_string()
}

fn default_mcp_port() -> u16 {
    8765
}

impl McpConfig {
    /// streamable HTTP 路徑為 /mcp。
    pub fn url(&self) -> String {
        format!("http://{}:{}/mcp", self.host, self.port)
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, Serialize)]
#[serde(rename_all = "kebab-case")]
pub enum AgentProfileName {
    ClaudeCode,
    Cursor,
    Kiro,
    Codex,
}

impl AgentProfileName {
    pub fn default_command(self) -> &'static str {
        match self {
            Self::ClaudeCode => "claude-agent-acp",
            Self::Cursor => "agent",
            Self::Kiro => "kiro-cli",
            Self::Codex => "codex",
        }
    }

    pub fn default_args(self) -> &'static [&'static str] {
        match self {
            Self::ClaudeCode | Self::Codex => &[],
            Self::Cursor | Self::Kiro => &["acp"],
        }
    }
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct AgentConfig {
    /// 省略或空字串時 spawn 用 `profile` 的預設 command。
    #[serde(default)]
    pub command: String,
    /// `None` = YAML 未寫 `args`，spawn 用 profile 預設；`Some`（含空陣列）用寫入值。
    #[serde(default)]
    pub args: Option<Vec<String>>,
    #[serde(default)]
    pub model: Option<String>,
    #[serde(default)]
    pub effort: Option<String>,
    #[serde(default)]
    pub good_at: String,
    #[serde(default = "default_true")]
    pub enabled: bool,
    #[serde(default = "default_profile")]
    pub profile: AgentProfileName,
}

impl AgentConfig {
    fn command_omitted(&self) -> bool {
        self.command.trim().is_empty()
    }

    pub fn effective_command(&self) -> &str {
        if self.command_omitted() {
            self.profile.default_command()
        } else {
            self.command.trim()
        }
    }

    pub fn effective_args(&self) -> Vec<String> {
        match &self.args {
            Some(args) => args.clone(),
            None => self
                .profile
                .default_args()
                .iter()
                .map(|s| (*s).to_string())
                .collect(),
        }
    }

    /// 把省略的 command／args 寫成該 profile 預設，供桌面儲存保持可 spawn 的檔案形狀。
    pub fn materialize_profile_defaults(&mut self) {
        if self.command_omitted() {
            self.command = self.profile.default_command().to_string();
        }
        if self.args.is_none() {
            self.args = Some(
                self.profile
                    .default_args()
                    .iter()
                    .map(|s| (*s).to_string())
                    .collect(),
            );
        }
    }
}

fn default_true() -> bool {
    true
}

fn default_profile() -> AgentProfileName {
    AgentProfileName::ClaudeCode
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct SchedulerConfig {
    #[serde(default = "default_poll_interval")]
    pub poll_interval_seconds: u64,
    /// 遲到超過這個時間就跳過不執行，只通知。
    #[serde(default = "default_max_lateness")]
    pub max_lateness_minutes: u64,
    /// 全域排程時區；所有排程共用，不再逐筆指定。
    #[serde(default = "default_timezone")]
    pub timezone: String,
}

fn default_poll_interval() -> u64 {
    30
}

fn default_max_lateness() -> u64 {
    30
}

fn default_timezone() -> String {
    "Asia/Taipei".to_string()
}

impl Default for SchedulerConfig {
    fn default() -> Self {
        Self {
            poll_interval_seconds: default_poll_interval(),
            max_lateness_minutes: default_max_lateness(),
            timezone: default_timezone(),
        }
    }
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct BrainConfig {
    #[serde(default = "default_brain_agent")]
    pub agent: String,
    #[serde(default)]
    pub model: Option<String>,
    #[serde(default)]
    pub effort: Option<String>,
    #[serde(default = "default_session_reset_after_hours")]
    pub session_reset_after_hours: u64,
}

fn default_brain_agent() -> String {
    "claude-code".to_string()
}

fn default_session_reset_after_hours() -> u64 {
    6
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct PermissionsConfig {
    /// 開機時 bypass 旗標的初始值；重開 process 後一律以此為準，不看上次關閉前的狀態。
    #[serde(default)]
    pub bypass_default: bool,
}

impl Default for PermissionsConfig {
    fn default() -> Self {
        Self {
            bypass_default: false,
        }
    }
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Config {
    pub database: PathBuf,
    pub chat: ChatConfig,
    pub mcp: McpConfig,
    pub brain: BrainConfig,
    #[serde(default)]
    pub scheduler: SchedulerConfig,
    pub agents: HashMap<String, AgentConfig>,
    #[serde(default)]
    pub permissions: PermissionsConfig,
}

impl Config {
    /// First-run 表單用的可填範本；不呼叫 `validate`（允許空 token、空 allowed）。
    /// MCP token 為 hyphen-less uuid；每次呼叫新產一組。
    pub fn first_run_template() -> Config {
        let mut agents = HashMap::new();
        agents.insert(
            "claude-code".to_string(),
            AgentConfig {
                command: "claude-agent-acp".to_string(),
                args: Some(Vec::new()),
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: true,
                profile: AgentProfileName::ClaudeCode,
            },
        );
        Config {
            database: PathBuf::from("telebrain.db"),
            chat: ChatConfig {
                platform: Platform::Telegram,
                token: String::new(),
                allowed: HashMap::new(),
                group_id: 0,
                admin_id: 0,
                home_thread_id: None,
            },
            mcp: McpConfig {
                host: default_mcp_host(),
                port: default_mcp_port(),
                token: uuid::Uuid::new_v4().simple().to_string(),
            },
            brain: BrainConfig {
                agent: default_brain_agent(),
                model: None,
                effort: None,
                session_reset_after_hours: default_session_reset_after_hours(),
            },
            scheduler: SchedulerConfig::default(),
            agents,
            permissions: PermissionsConfig::default(),
        }
    }

    pub fn load(path: impl AsRef<Path>) -> Result<Config, ConfigError> {
        let path = path.as_ref();
        if !path.exists() {
            return Err(ConfigError::NotFound(path.to_path_buf()));
        }
        let text = std::fs::read_to_string(path)?;
        let config: Config = serde_yaml::from_str(&text)?;
        config.validate()?;
        Ok(config)
    }

    fn validate(&self) -> Result<(), ConfigError> {
        self.chat.validate()?;
        match self.agents.get(&self.brain.agent) {
            None => {
                let mut names: Vec<&str> = self.agents.keys().map(String::as_str).collect();
                names.sort();
                return Err(ConfigError::Validation(format!(
                    "brain.agent = {:?} 在 agents 裡找不到；可用的有 {:?}",
                    self.brain.agent, names
                )));
            }
            Some(agent) if !agent.enabled => {
                return Err(ConfigError::Validation(format!(
                    "brain.agent = {:?} 被設成 enabled: false",
                    self.brain.agent
                )));
            }
            Some(_) => {}
        }
        Ok(())
    }

    pub fn enabled_agents(&self) -> HashMap<&str, &AgentConfig> {
        self.agents
            .iter()
            .filter(|(_, agent)| agent.enabled)
            .map(|(name, agent)| (name.as_str(), agent))
            .collect()
    }

    /// 回傳 secret 遮罩後的副本，供設定 API 回傳（不回傳明文 token）。
    pub fn masked(&self) -> Config {
        let mut config = self.clone();
        if !config.chat.token.is_empty() {
            config.chat.token = SECRET_MASK.to_string();
        }
        config
    }

    /// PUT 收到遮罩值時保留原設定的 secret；在驗證與寫回之前呼叫。
    pub fn keep_masked_secrets(&mut self, original: &Config) {
        if self.chat.token == SECRET_MASK {
            self.chat.token = original.chat.token.clone();
        }
    }

    /// 儲存前驗證：必填欄位、數值範圍、結構（沿用載入時的 validate）、
    /// port 可用性。`bound_by_us` 是本 process 目前佔用的 MCP listen 位址；
    /// 新設定與它相同時跳過 port 檢查（apply 會先收工再重建，相同位址合法）。
    pub fn validate_for_save(&self, bound_by_us: Option<(&str, u16)>) -> Vec<FieldError> {
        let mut errors = Vec::new();
        let mut check = |field: &str, bad: bool, message: &str| {
            if bad {
                errors.push(FieldError {
                    field: field.to_string(),
                    message: message.to_string(),
                });
            }
        };
        check(
            "chat.token",
            self.chat.token.trim().is_empty(),
            "Telegram bot token 不得為空",
        );
        check(
            "chat.token",
            self.chat.token == SECRET_MASK,
            &format!("{SECRET_MASK} 為遮罩保留值，不得作為 token"),
        );
        check(
            "mcp.token",
            self.mcp.token.trim().is_empty(),
            "MCP token 不得為空",
        );
        check(
            "mcp.port",
            self.mcp.port == 0,
            "port 不得為 0（0 表示由 OS 指派，不適用於固定服務）",
        );
        check(
            "scheduler.poll_interval_seconds",
            self.scheduler.poll_interval_seconds == 0,
            "poll_interval_seconds 不得為 0",
        );
        check(
            "scheduler.max_lateness_minutes",
            self.scheduler.max_lateness_minutes == 0,
            "max_lateness_minutes 不得為 0",
        );
        check(
            "brain.session_reset_after_hours",
            self.brain.session_reset_after_hours == 0,
            "session_reset_after_hours 不得為 0",
        );
        if self.database.as_os_str().is_empty() {
            errors.push(FieldError {
                field: "database".to_string(),
                message: "database 路徑不得為空".to_string(),
            });
        }
        if let Err(err) = self.validate() {
            errors.push(FieldError {
                field: "general".to_string(),
                message: err.to_string(),
            });
        }
        let exempt = bound_by_us.is_some_and(|(_, p)| p == self.mcp.port);
        // 設定頁／MCP listener 一律綁 127.0.0.1，可用性以 loopback 為準。
        if !exempt && self.mcp.port != 0 && !port_available("127.0.0.1", self.mcp.port) {
            errors.push(FieldError {
                field: "mcp.port".to_string(),
                message: format!(
                    "127.0.0.1:{} 目前無法綁定（可能被其他程式佔用）",
                    self.mcp.port
                ),
            });
        }
        errors
    }

    /// 驗證通過才寫回；寫入前把原檔複製為 `<path>.bak`。
    /// 寫回會正規化 YAML，註解與排版不保留（備份檔留有原始內容）。
    pub fn save(
        path: impl AsRef<Path>,
        config: &Config,
        bound_by_us: Option<(&str, u16)>,
    ) -> Result<(), SaveError> {
        let path = path.as_ref();
        let errors = config.validate_for_save(bound_by_us);
        if !errors.is_empty() {
            return Err(SaveError::Validation(errors));
        }
        if path.exists() {
            std::fs::copy(path, backup_path(path))?;
        }
        let mut config = config.clone();
        for agent in config.agents.values_mut() {
            agent.materialize_profile_defaults();
        }
        let text = serde_yaml::to_string(&config)?;
        std::fs::write(path, text)?;
        Ok(())
    }
}

/// `config.yaml` → `config.yaml.bak`（附加在完整檔名後，非替換副檔名）。
pub fn backup_path(path: &Path) -> PathBuf {
    let mut name = path
        .file_name()
        .map(|n| n.to_os_string())
        .unwrap_or_default();
    name.push(".bak");
    path.with_file_name(name)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn write_config(dir: &std::path::Path, contents: &str) -> PathBuf {
        let path = dir.join("config.yaml");
        std::fs::write(&path, contents).unwrap();
        path
    }

    const MINIMAL_VALID: &str = r#"
database: db.sqlite3
chat:
  token: "bot-token"
  admin_id: 1
  group_id: -100
  allowed:
    -100:
      user_ids: [1]
mcp:
  token: "mcp-token"
brain:
  agent: claude-code
agents:
  claude-code:
    command: claude
"#;

    #[test]
    fn 缺少設定檔時回報找不到() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let missing = dir.join("no-such-config.yaml");
        let err = Config::load(&missing).unwrap_err();
        assert!(matches!(err, ConfigError::NotFound(_)));
    }

    #[test]
    fn 最小合法設定載入成功() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = write_config(&dir, MINIMAL_VALID);
        let config = Config::load(&path).unwrap();
        assert_eq!(config.chat.admin_id, 1);
        assert!(config.chat.require_mention_for(-100) == false);
    }

    #[test]
    fn profile_接受_codex() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  codex:\n    command: codex\n    profile: codex\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        assert_eq!(
            config.agents.get("codex").unwrap().profile,
            AgentProfileName::Codex
        );
    }

    #[test]
    fn 未知欄位視為錯誤() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = format!("{MINIMAL_VALID}\nnot_a_real_field: 1\n");
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Parse(_)));
    }

    #[test]
    fn admin_id_不在任何_user_ids_裡時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace("admin_id: 1", "admin_id: 999");
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("admin_id")));
    }

    #[test]
    fn group_id_不在_allowed_裡時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace("group_id: -100", "group_id: -200");
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("group_id")));
    }

    #[test]
    fn brain_agent_不存在時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace("agent: claude-code", "agent: nope");
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("brain.agent")));
    }

    #[test]
    fn brain_agent_被停用時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = format!("{MINIMAL_VALID}\n").replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n    enabled: false\n",
        );
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("enabled: false")));
    }

    #[test]
    fn thread_ids_含字面_1_時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "      user_ids: [1]\n",
            "      user_ids: [1]\n      thread_ids: [1]\n",
        );
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("thread_ids")));
    }

    #[test]
    fn thread_ids_接受_null_代表_general() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "      user_ids: [1]\n",
            "      user_ids: [1]\n      thread_ids: [null, 42]\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        let access = &config.chat.allowed[&-100];
        assert_eq!(access.thread_ids, Some(vec![None, Some(42)]));
    }

    #[test]
    fn require_mention_未設定的_chat_一律回傳_false() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = write_config(&dir, MINIMAL_VALID);
        let config = Config::load(&path).unwrap();
        assert!(!config.chat.require_mention_for(-999));
    }

    #[test]
    fn home_thread_id_含字面_1_時載入失敗() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: 1\n",
        );
        let path = write_config(&dir, &contents);
        let err = Config::load(&path).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("home_thread_id")));
    }

    #[test]
    fn home_thread_id_省略或_null_時為_none() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = write_config(&dir, MINIMAL_VALID);
        let config = Config::load(&path).unwrap();
        assert_eq!(config.chat.home_thread_id, None);

        let with_null = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: null\n",
        );
        let path = write_config(&dir, &with_null);
        let config = Config::load(&path).unwrap();
        assert_eq!(config.chat.home_thread_id, None);
    }

    #[test]
    fn home_thread_id_接受非_1_整數() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: 42\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        assert_eq!(config.chat.home_thread_id, Some(42));
    }

    #[test]
    fn is_main_chat_真值表() {
        let mut chat = ChatConfig {
            platform: Platform::Telegram,
            token: "t".into(),
            allowed: HashMap::new(),
            group_id: -100,
            admin_id: 1,
            home_thread_id: None,
        };
        // 無 home：任一 chat 的 None 為主場
        assert!(chat.is_main_chat("-100", None));
        assert!(chat.is_main_chat("999", None));
        assert!(!chat.is_main_chat("-100", Some("42")));
        assert!(!chat.is_main_chat("999", Some("42")));

        chat.home_thread_id = Some(42);
        // 有 home：僅 (group_id, "42") 為主場
        assert!(chat.is_main_chat("-100", Some("42")));
        assert!(!chat.is_main_chat("-100", None));
        assert!(!chat.is_main_chat("-100", Some("99")));
        assert!(chat.is_main_chat("999", None));
        assert!(!chat.is_main_chat("999", Some("42")));
        assert_eq!(chat.home_thread_key().as_deref(), Some("42"));
        assert_eq!(
            chat.hello_destination(),
            ("-100".to_string(), Some("42".to_string()))
        );
        chat.home_thread_id = None;
        assert_eq!(chat.hello_destination(), ("-100".to_string(), None));
    }

    fn uuid_like() -> String {
        use std::time::{SystemTime, UNIX_EPOCH};
        let nanos = SystemTime::now()
            .duration_since(UNIX_EPOCH)
            .unwrap()
            .as_nanos();
        format!("{nanos}-{:?}", std::thread::current().id())
    }

    fn temp_dir() -> PathBuf {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn masked_把token換成遮罩_空token不遮() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let config = Config::load(&path).unwrap();
        let masked = config.masked();
        assert_eq!(masked.chat.token, SECRET_MASK);
        assert_eq!(config.chat.token, "bot-token", "原設定不應被修改");
    }

    #[test]
    fn keep_masked_secrets_收到遮罩時保留原值() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let original = Config::load(&path).unwrap();
        let mut edited = original.masked();
        edited.chat.admin_id = 1;
        edited.keep_masked_secrets(&original);
        assert_eq!(edited.chat.token, "bot-token");

        let mut edited = original.masked();
        edited.chat.token = "new-token".to_string();
        edited.keep_masked_secrets(&original);
        assert_eq!(
            edited.chat.token, "new-token",
            "明確改過的 token 不應被原值覆蓋"
        );
    }

    #[test]
    fn port_available_已佔用與空閒() {
        let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
        let occupied = held.local_addr().unwrap().port();
        assert!(!port_available("127.0.0.1", occupied));

        let free = std::net::TcpListener::bind(("127.0.0.1", 0))
            .unwrap()
            .local_addr()
            .unwrap()
            .port();
        // listener 已 drop，port 釋放
        assert!(port_available("127.0.0.1", free));
    }

    #[test]
    fn validate_for_save_必填與範圍錯誤逐欄位回報() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let mut config = Config::load(&path).unwrap();
        config.chat.token = "  ".to_string();
        config.mcp.token = String::new();
        config.mcp.port = 0;
        config.scheduler.poll_interval_seconds = 0;
        let errors = config.validate_for_save(None);
        let fields: Vec<&str> = errors.iter().map(|e| e.field.as_str()).collect();
        assert!(fields.contains(&"chat.token"), "實際：{fields:?}");
        assert!(fields.contains(&"mcp.token"), "實際：{fields:?}");
        assert!(fields.contains(&"mcp.port"), "實際：{fields:?}");
        assert!(
            fields.contains(&"scheduler.poll_interval_seconds"),
            "實際：{fields:?}"
        );
    }

    #[test]
    fn validate_for_save_port被佔用時報mcp_port_豁免自己佔用的位址() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let mut config = Config::load(&path).unwrap();

        let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
        let occupied = held.local_addr().unwrap().port();
        config.mcp.port = occupied;

        let errors = config.validate_for_save(None);
        assert!(
            errors.iter().any(|e| e.field == "mcp.port"),
            "實際：{errors:?}"
        );

        let errors = config.validate_for_save(Some(("127.0.0.1", occupied)));
        assert!(
            !errors.iter().any(|e| e.field == "mcp.port"),
            "自己佔用的位址應豁免，實際：{errors:?}"
        );
    }

    #[test]
    fn save_驗證失敗時不寫檔也不留備份() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let original_text = std::fs::read_to_string(&path).unwrap();
        let mut config = Config::load(&path).unwrap();

        let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
        config.mcp.port = held.local_addr().unwrap().port();

        let err = Config::save(&path, &config, None).unwrap_err();
        assert!(matches!(err, SaveError::Validation(_)));
        assert_eq!(
            std::fs::read_to_string(&path).unwrap(),
            original_text,
            "驗證失敗不得動原檔"
        );
        assert!(
            !path.with_extension("yaml.bak").exists(),
            "驗證失敗不得留備份"
        );
    }

    #[test]
    fn save_成功時先備份原檔再寫入_且遮罩token保留原值() {
        let dir = temp_dir();
        let path = write_config(&dir, MINIMAL_VALID);
        let original_text = std::fs::read_to_string(&path).unwrap();
        let original = Config::load(&path).unwrap();

        let free = std::net::TcpListener::bind(("127.0.0.1", 0))
            .unwrap()
            .local_addr()
            .unwrap()
            .port();
        let mut edited = original.masked();
        edited.mcp.port = free;
        edited.keep_masked_secrets(&original);

        Config::save(&path, &edited, None).unwrap();

        let bak = path.with_extension("yaml.bak");
        assert_eq!(
            std::fs::read_to_string(&bak).unwrap(),
            original_text,
            "備份應為原檔內容"
        );

        let reloaded = Config::load(&path).unwrap();
        assert_eq!(
            reloaded.chat.token, "bot-token",
            "遮罩未動的 token 應保留原值"
        );
        assert_eq!(reloaded.mcp.port, free);
    }

    #[test]
    fn first_run_template_產出空token與產生的mcp_token() {
        let config = Config::first_run_template();
        assert_eq!(config.chat.token, "");
        assert!(config.chat.allowed.is_empty());
        assert_eq!(config.chat.admin_id, 0);
        assert_eq!(config.chat.group_id, 0);
        assert_eq!(config.mcp.host, "127.0.0.1");
        assert_eq!(config.mcp.port, 8765);
        assert!(
            config.mcp.token.len() >= 8,
            "MCP token 應為非空產生值，實際：{:?}",
            config.mcp.token
        );
        assert!(
            !config.mcp.token.contains('-'),
            "MCP token 應為 hyphen-less uuid，實際：{}",
            config.mcp.token
        );
        assert_eq!(config.brain.agent, "claude-code");
        assert_eq!(config.brain.session_reset_after_hours, 6);
        let agent = config
            .agents
            .get("claude-code")
            .expect("應含 enabled 的 claude-code agent");
        assert!(agent.enabled);
        assert_eq!(agent.command, "claude-agent-acp");
        assert_eq!(config.database, PathBuf::from("telebrain.db"));

        let again = Config::first_run_template();
        assert_ne!(
            config.mcp.token, again.mcp.token,
            "每次呼叫應新產一組 MCP token"
        );

        let errors = config.validate_for_save(None);
        assert!(
            errors.iter().any(|e| e.field == "chat.token"),
            "範本不得當成已可跑的完整設定，實際：{errors:?}"
        );
    }

    #[test]
    fn profile_預設command與args() {
        assert_eq!(
            AgentProfileName::ClaudeCode.default_command(),
            "claude-agent-acp"
        );
        assert!(AgentProfileName::ClaudeCode.default_args().is_empty());
        assert_eq!(AgentProfileName::Cursor.default_command(), "agent");
        assert_eq!(AgentProfileName::Cursor.default_args(), &["acp"]);
        assert_eq!(AgentProfileName::Kiro.default_command(), "kiro-cli");
        assert_eq!(AgentProfileName::Kiro.default_args(), &["acp"]);
        assert_eq!(AgentProfileName::Codex.default_command(), "codex");
        assert!(AgentProfileName::Codex.default_args().is_empty());
    }

    #[test]
    fn 省略command與args時用profile預設() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        let kiro = config.agents.get("kiro").unwrap();
        assert_eq!(kiro.effective_command(), "kiro-cli");
        assert_eq!(kiro.effective_args(), vec!["acp".to_string()]);
    }

    #[test]
    fn 省略command的kiro與cursor仍為enabled且effective對應預設() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n    enabled: true\n  cursor:\n    profile: cursor\n    enabled: true\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        let enabled = config.enabled_agents();
        assert!(enabled.contains_key("kiro"));
        assert!(enabled.contains_key("cursor"));
        assert_eq!(enabled["kiro"].effective_command(), "kiro-cli");
        assert_eq!(enabled["kiro"].effective_args(), vec!["acp".to_string()]);
        assert_eq!(enabled["cursor"].effective_command(), "agent");
        assert_eq!(enabled["cursor"].effective_args(), vec!["acp".to_string()]);
    }

    #[test]
    fn 顯式command覆寫且空args不套用預設() {
        let dir = std::env::temp_dir().join(format!("telebrain-test-{}", uuid_like()));
        std::fs::create_dir_all(&dir).unwrap();
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n    command: kiro-cli.exe\n  cursor:\n    profile: cursor\n    command: agent\n    args: []\n",
        );
        let path = write_config(&dir, &contents);
        let config = Config::load(&path).unwrap();
        let kiro = config.agents.get("kiro").unwrap();
        assert_eq!(kiro.effective_command(), "kiro-cli.exe");
        assert_eq!(kiro.effective_args(), vec!["acp".to_string()]);
        let cursor = config.agents.get("cursor").unwrap();
        assert_eq!(cursor.effective_command(), "agent");
        assert!(cursor.effective_args().is_empty());
    }
}
