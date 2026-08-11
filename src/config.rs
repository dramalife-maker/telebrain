//! 設定檔載入。所有可調的東西集中在 config.yaml，驗證一律 fail fast。
//!
//! 對應 Python 版 `config.py`；`deny_unknown_fields` 對應 pydantic 的
//! `extra="forbid"`，`Config::load()` 裡的檢查對應各個 `model_validator`。

use std::collections::HashMap;
use std::path::{Path, PathBuf};

use serde::Deserialize;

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

#[derive(Debug, Clone, Deserialize)]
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
            return Err(ConfigError::Validation(
                "user_ids 不得為空清單".to_string(),
            ));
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

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "lowercase")]
pub enum Platform {
    Telegram,
}

#[derive(Debug, Clone, Deserialize)]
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
            return Err(ConfigError::Validation(
                "chat.allowed 不得為空".to_string(),
            ));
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

#[derive(Debug, Clone, Deserialize)]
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

#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum AgentProfileName {
    ClaudeCode,
    Cursor,
    Kiro,
    Codex,
}

#[derive(Debug, Clone, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AgentConfig {
    pub command: String,
    #[serde(default)]
    pub args: Vec<String>,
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

fn default_true() -> bool {
    true
}

fn default_profile() -> AgentProfileName {
    AgentProfileName::ClaudeCode
}

#[derive(Debug, Clone, Deserialize)]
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

#[derive(Debug, Clone, Deserialize)]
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

#[derive(Debug, Clone, Deserialize)]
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

#[derive(Debug, Clone, Deserialize)]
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
}
