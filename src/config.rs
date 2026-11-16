//! 執行期設定的型別與驗證規則；讀寫由 `db::settings` 負責（SQLite 三表組裝
//! ／拆解成這裡的 `Config`），這個模組只定義形狀與 fail-fast 驗證。
//!
//! `deny_unknown_fields` 同時套用在設定 API 的 JSON 與 `db::settings` 一次性
//! 匯入舊版 `config.yaml` 時的解析——多餘欄位在兩種路徑都視為錯誤。

use std::collections::HashMap;

use serde::{Deserialize, Serialize};

#[derive(Debug, thiserror::Error)]
pub enum ConfigError {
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
    #[error("寫入設定失敗：{0}")]
    Db(#[from] sqlx::Error),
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
    /// 顯示用名稱；不參與白名單比對。
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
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
            if thread_ids.contains(&Some(1)) {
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
    Agy,
}

impl AgentProfileName {
    pub fn default_command(self) -> &'static str {
        match self {
            Self::ClaudeCode => "claude-agent-acp",
            Self::Cursor => "agent",
            Self::Kiro => "kiro-cli",
            Self::Codex => "codex",
            Self::Agy => "agy-acp",
        }
    }

    pub fn default_args(self) -> &'static [&'static str] {
        match self {
            Self::ClaudeCode => &["--allowedTools", "mcp__*"],
            Self::Codex | Self::Agy => &[],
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

/// 心跳設定；`active_hours` 為 `HH:MM-HH:MM` 字串，省略＝全天。
#[derive(Debug, Clone, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct HeartbeatConfig {
    #[serde(default)]
    pub enabled: bool,
    #[serde(default = "default_heartbeat_interval_minutes")]
    pub interval_minutes: u64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub active_hours: Option<String>,
}

fn default_heartbeat_interval_minutes() -> u64 {
    30
}

impl Default for HeartbeatConfig {
    fn default() -> Self {
        Self {
            enabled: false,
            interval_minutes: default_heartbeat_interval_minutes(),
            active_hours: None,
        }
    }
}

impl HeartbeatConfig {
    /// 空白時段視為未設定。
    pub fn normalized_active_hours(&self) -> Option<&str> {
        self.active_hours
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty())
    }

    /// 已解析的時段；字串不合法時回 `None`（驗證階段會先擋下）。
    pub fn parsed_active_hours(&self) -> Option<ActiveHours> {
        self.normalized_active_hours()
            .and_then(|s| ActiveHours::parse(s).ok())
    }

    pub(crate) fn validate(&self) -> Result<(), String> {
        if self.interval_minutes < 1 {
            return Err("heartbeat.interval_minutes 不得小於 1".to_string());
        }
        if let Some(s) = self.normalized_active_hours() {
            ActiveHours::parse(s).map_err(|e| format!("heartbeat.active_hours：{e}"))?;
        }
        Ok(())
    }
}

/// 一日內的時段 `[start, end)`；`start > end` 表示跨夜。起訖相同無效。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct ActiveHours {
    pub start: chrono::NaiveTime,
    pub end: chrono::NaiveTime,
}

impl ActiveHours {
    /// 解析 `HH:MM-HH:MM`。
    pub fn parse(s: &str) -> Result<Self, String> {
        let (a, b) = s
            .trim()
            .split_once('-')
            .ok_or_else(|| format!("{s:?} 不是 HH:MM-HH:MM 格式"))?;
        let time = |t: &str| {
            chrono::NaiveTime::parse_from_str(t.trim(), "%H:%M")
                .map_err(|_| format!("{s:?} 不是 HH:MM-HH:MM 格式"))
        };
        let (start, end) = (time(a)?, time(b)?);
        if start == end {
            return Err(format!("{s:?} 的起訖時間不得相同"));
        }
        Ok(Self { start, end })
    }

    pub fn contains(&self, t: chrono::NaiveTime) -> bool {
        if self.start < self.end {
            self.start <= t && t < self.end
        } else {
            t >= self.start || t < self.end
        }
    }
}

/// Inbox 白名單一筆：chat id + 可選顯示名稱（不參與收訊比對）。
#[derive(Debug, Clone, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct InboxWhitelistEntry {
    pub chat_id: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub label: Option<String>,
}

impl InboxWhitelistEntry {
    pub fn new(chat_id: i64) -> Self {
        Self {
            chat_id,
            label: None,
        }
    }

    pub fn with_label(chat_id: i64, label: impl Into<String>) -> Self {
        Self {
            chat_id,
            label: normalize_whitelist_label(Some(label.into())),
        }
    }
}

/// 空白／純空白 label → `None`（對應 DB NULL）。
pub fn normalize_whitelist_label(label: Option<String>) -> Option<String> {
    label.and_then(|s| {
        let trimmed = s.trim();
        if trimmed.is_empty() {
            None
        } else {
            Some(trimmed.to_string())
        }
    })
}

/// 確認「加入待辦」寫入目的地：內建 mytodo 或 HTTP MCP agent。
#[derive(Debug, Clone, Copy, Deserialize, Serialize, PartialEq, Eq, Default)]
#[serde(rename_all = "snake_case")]
pub enum TodoDestination {
    #[default]
    Mytodo,
    McpAgent,
}

impl TodoDestination {
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Mytodo => "mytodo",
            Self::McpAgent => "mcp_agent",
        }
    }

    pub fn parse(raw: &str) -> Option<Self> {
        match raw.trim() {
            "mytodo" | "" => Some(Self::Mytodo),
            "mcp_agent" => Some(Self::McpAgent),
            _ => None,
        }
    }
}

/// Inbox 秘書設定：digest 時刻、保留天數、DM／群組白名單、user-client 是否已設定。
#[derive(Debug, Clone, Deserialize, Serialize, PartialEq, Eq)]
#[serde(deny_unknown_fields)]
pub struct InboxConfig {
    /// `HH:MM` 列表；空則載入時視為預設 `12:30`／`20:00`。
    #[serde(default = "default_inbox_digest_times")]
    pub digest_times: Vec<String>,
    #[serde(default = "default_inbox_raw_retention_days")]
    pub raw_retention_days: u32,
    #[serde(default = "default_inbox_summary_retention_days")]
    pub summary_retention_days: u32,
    #[serde(default = "default_inbox_processed_retention_days")]
    pub processed_retention_days: u32,
    #[serde(default)]
    pub dm_whitelist: Vec<InboxWhitelistEntry>,
    #[serde(default)]
    pub group_whitelist: Vec<InboxWhitelistEntry>,
    /// 本機是否已有 user-client session（不含 secret 本身）。
    #[serde(default)]
    pub user_client_configured: bool,
    /// Telegram application api_id；`None`／缺欄＝未設定。
    #[serde(default)]
    pub user_client_api_id: Option<i32>,
    /// Telegram application api_hash；空字串＝未設定（設定 API 以 SECRET_MASK 遮罩）。
    #[serde(default)]
    pub user_client_api_hash: String,
    /// 確認加入待辦時的寫入目的地；缺欄／預設為 `mytodo`。
    #[serde(default)]
    pub todo_destination: TodoDestination,
    /// 目的地 MCP server 名稱（`mcp_agent` 時使用）。
    #[serde(default)]
    pub todo_mcp_name: String,
    /// 目的地 HTTP MCP URL（僅支援 HTTP + Bearer）。
    #[serde(default)]
    pub todo_mcp_url: String,
    /// 目的地 MCP Bearer token；設定 API 以 SECRET_MASK 遮罩。
    #[serde(default)]
    pub todo_mcp_token: String,
    /// 寫入目的地時給 agent 的自訂指示。
    #[serde(default)]
    pub todo_instruction: String,
    /// 是否啟用主動討論建議；預設 false。
    #[serde(default)]
    pub advice_enabled: bool,
}

fn default_inbox_digest_times() -> Vec<String> {
    vec!["12:30".into(), "20:00".into()]
}

fn default_inbox_raw_retention_days() -> u32 {
    30
}

fn default_inbox_summary_retention_days() -> u32 {
    60
}

fn default_inbox_processed_retention_days() -> u32 {
    7
}

impl Default for InboxConfig {
    fn default() -> Self {
        Self {
            digest_times: default_inbox_digest_times(),
            raw_retention_days: default_inbox_raw_retention_days(),
            summary_retention_days: default_inbox_summary_retention_days(),
            processed_retention_days: default_inbox_processed_retention_days(),
            dm_whitelist: Vec::new(),
            group_whitelist: Vec::new(),
            user_client_configured: false,
            user_client_api_id: None,
            user_client_api_hash: String::new(),
            todo_destination: TodoDestination::Mytodo,
            todo_mcp_name: String::new(),
            todo_mcp_url: String::new(),
            todo_mcp_token: String::new(),
            todo_instruction: String::new(),
            advice_enabled: false,
        }
    }
}

impl InboxConfig {
    /// DB／API 若存了空 `digest_times`，正規化成預設時刻。
    pub fn normalize_digest_times(times: Vec<String>) -> Vec<String> {
        let cleaned: Vec<String> = times
            .into_iter()
            .map(|t| t.trim().to_string())
            .filter(|t| !t.is_empty())
            .collect();
        if cleaned.is_empty() {
            default_inbox_digest_times()
        } else {
            cleaned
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
    /// 主場開場 briefing 模板；`None`／空白表示用內建預設。
    #[serde(default)]
    pub briefing: Option<String>,
    /// 對運營者的稱呼；`None`／空白＝hello／briefing 不帶特定稱呼。
    #[serde(default)]
    pub operator_salutation: Option<String>,
    #[serde(default = "default_session_reset_after_hours")]
    pub session_reset_after_hours: u64,
    /// `.brain/temp` document 下載保留時數；逾時由背景迴圈清檔。
    #[serde(default = "default_doc_download_retention_hours")]
    pub doc_download_retention_hours: u64,
}

fn default_brain_agent() -> String {
    "claude-code".to_string()
}

fn default_session_reset_after_hours() -> u64 {
    6
}

fn default_doc_download_retention_hours() -> u64 {
    168
}

#[derive(Debug, Clone, Deserialize, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Config {
    pub chat: ChatConfig,
    pub mcp: McpConfig,
    pub brain: BrainConfig,
    #[serde(default)]
    pub scheduler: SchedulerConfig,
    #[serde(default)]
    pub inbox: InboxConfig,
    #[serde(default)]
    pub heartbeat: HeartbeatConfig,
    pub agents: HashMap<String, AgentConfig>,
}

impl Config {
    /// First-run 表單用的可填範本；不呼叫 `validate`（允許空 token、空 allowed）。
    /// `mcp.token` 固定空字串；實際產生點在首次存檔流程。
    pub fn first_run_template() -> Config {
        let mut agents = HashMap::new();
        agents.insert(
            "claude-code".to_string(),
            AgentConfig {
                command: "claude-agent-acp".to_string(),
                args: None,
                model: None,
                effort: None,
                good_at: String::new(),
                enabled: true,
                profile: AgentProfileName::ClaudeCode,
            },
        );
        Config {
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
                token: String::new(),
            },
            brain: BrainConfig {
                agent: default_brain_agent(),
                model: None,
                effort: None,
                briefing: None,
                operator_salutation: None,
                session_reset_after_hours: default_session_reset_after_hours(),
                doc_download_retention_hours: default_doc_download_retention_hours(),
            },
            scheduler: SchedulerConfig::default(),
            inbox: InboxConfig::default(),
            heartbeat: HeartbeatConfig::default(),
            agents,
        }
    }

    pub(crate) fn validate(&self) -> Result<(), ConfigError> {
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
        self.heartbeat.validate().map_err(ConfigError::Validation)?;
        Ok(())
    }

    pub fn enabled_agents(&self) -> HashMap<&str, &AgentConfig> {
        self.agents
            .iter()
            .filter(|(_, agent)| agent.enabled)
            .map(|(name, agent)| (name.as_str(), agent))
            .collect()
    }

    /// 回傳三個設定秘密欄位的末四碼；少於八個字元時不提供提示。
    pub fn secret_hints(&self) -> HashMap<&'static str, Option<String>> {
        let suffix = |secret: &str| {
            let length = secret.chars().count();
            (length >= 8).then(|| secret.chars().skip(length - 4).collect())
        };
        HashMap::from([
            ("chat.token", suffix(&self.chat.token)),
            (
                "inbox.user_client_api_hash",
                suffix(&self.inbox.user_client_api_hash),
            ),
            ("inbox.todo_mcp_token", suffix(&self.inbox.todo_mcp_token)),
        ])
    }

    /// 回傳 secret 遮罩後的副本，供設定 API 回傳（不回傳明文 token）。
    /// `mcp.token` 一律遮罩；`chat.token` 僅非空時遮罩；
    /// `inbox.user_client_api_hash`／`inbox.todo_mcp_token` 非空時遮罩。
    pub fn masked(&self) -> Config {
        let mut config = self.clone();
        if !config.chat.token.is_empty() {
            config.chat.token = SECRET_MASK.to_string();
        }
        config.mcp.token = SECRET_MASK.to_string();
        if !config.inbox.user_client_api_hash.is_empty() {
            config.inbox.user_client_api_hash = SECRET_MASK.to_string();
        }
        if !config.inbox.todo_mcp_token.is_empty() {
            config.inbox.todo_mcp_token = SECRET_MASK.to_string();
        }
        config
    }

    /// PUT 收到遮罩值時保留原設定的 secret；在驗證與寫回之前呼叫。
    pub fn keep_masked_secrets(&mut self, original: &Config) {
        if self.chat.token == SECRET_MASK {
            self.chat.token = original.chat.token.clone();
        }
        if self.mcp.token == SECRET_MASK {
            self.mcp.token = original.mcp.token.clone();
        }
        if self.inbox.user_client_api_hash == SECRET_MASK {
            self.inbox.user_client_api_hash = original.inbox.user_client_api_hash.clone();
        }
        if self.inbox.todo_mcp_token == SECRET_MASK {
            self.inbox.todo_mcp_token = original.inbox.todo_mcp_token.clone();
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
        check(
            "heartbeat.interval_minutes",
            self.heartbeat.interval_minutes < 1,
            "interval_minutes 不得小於 1",
        );
        let active_hours_error = self
            .heartbeat
            .normalized_active_hours()
            .and_then(|s| ActiveHours::parse(s).err());
        check(
            "heartbeat.active_hours",
            active_hours_error.is_some(),
            active_hours_error.as_deref().unwrap_or_default(),
        );
        if self.inbox.todo_destination == TodoDestination::McpAgent {
            let url = self.inbox.todo_mcp_url.trim();
            check(
                "inbox.todo_mcp_url",
                url.is_empty(),
                "mcp_agent 目的地需要 MCP URL",
            );
            check(
                "inbox.todo_mcp_url",
                !(url.is_empty() || url.starts_with("http://") || url.starts_with("https://")),
                "mcp_agent 目的地 URL 必須以 http:// 或 https:// 開頭",
            );
            check(
                "inbox.todo_mcp_token",
                self.inbox.todo_mcp_token.trim().is_empty(),
                "mcp_agent 目的地需要 Bearer token",
            );
            check(
                "inbox.todo_mcp_name",
                self.inbox.todo_mcp_name.trim().is_empty(),
                "mcp_agent 目的地需要 MCP 名稱",
            );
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
}

#[cfg(test)]
pub(crate) mod tests {

    #[test]
    fn active_hours_邊界時刻() {
        let t = |s: &str| chrono::NaiveTime::parse_from_str(s, "%H:%M").unwrap();
        let day = ActiveHours::parse("08:00-23:00").unwrap();
        assert!(day.contains(t("08:00")));
        assert!(!day.contains(t("23:00")));
        assert!(!day.contains(t("03:00")));
        let night = ActiveHours::parse("22:00-06:00").unwrap();
        assert!(night.contains(t("22:00")));
        assert!(night.contains(t("23:30")));
        assert!(night.contains(t("05:59")));
        assert!(!night.contains(t("06:00")));
        assert!(!night.contains(t("12:00")));
    }

    #[test]
    fn active_hours_起訖相同或格式錯誤被拒() {
        assert!(ActiveHours::parse("09:00-09:00").is_err());
        assert!(ActiveHours::parse("25:00-26:00").is_err());
        assert!(ActiveHours::parse("0800-2300").is_err());
        assert!(ActiveHours::parse("08:00").is_err());
    }

    #[test]
    fn heartbeat_預設停用且省略時段() {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        assert_eq!(config.heartbeat, HeartbeatConfig::default());
        assert!(!config.heartbeat.enabled);
        assert_eq!(config.heartbeat.interval_minutes, 30);
    }

    #[test]
    fn heartbeat_間隔為_0_驗證失敗() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.heartbeat.interval_minutes = 0;
        assert!(config.validate().is_err());
    }
    use super::*;

    /// 解析並驗證一段 YAML（無 `database:` 欄位——那是舊版 YAML 專用，見
    /// `db::settings::LegacyYamlConfig`）；供本模組與 `db::settings` 的測試共用。
    pub(crate) fn parse_and_validate(yaml: &str) -> Result<Config, ConfigError> {
        let config: Config = serde_yaml::from_str(yaml).expect("應能解析為 YAML");
        config.validate()?;
        Ok(config)
    }

    pub(crate) const MINIMAL_VALID: &str = r#"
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
    fn 最小合法設定載入成功() {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        assert_eq!(config.chat.admin_id, 1);
        assert!(!config.chat.require_mention_for(-100));
    }

    #[test]
    fn profile_接受_codex() {
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  codex:\n    command: codex\n    profile: codex\n",
        );
        let config = parse_and_validate(&contents).unwrap();
        assert_eq!(
            config.agents.get("codex").unwrap().profile,
            AgentProfileName::Codex
        );
    }

    #[test]
    fn 未知欄位視為錯誤() {
        let contents = format!("{MINIMAL_VALID}\nnot_a_real_field: 1\n");
        let err = serde_yaml::from_str::<Config>(&contents).unwrap_err();
        let _ = err;
    }

    #[test]
    fn admin_id_不在任何_user_ids_裡時載入失敗() {
        let contents = MINIMAL_VALID.replace("admin_id: 1", "admin_id: 999");
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("admin_id")));
    }

    #[test]
    fn group_id_不在_allowed_裡時載入失敗() {
        let contents = MINIMAL_VALID.replace("group_id: -100", "group_id: -200");
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("group_id")));
    }

    #[test]
    fn brain_agent_不存在時載入失敗() {
        let contents = MINIMAL_VALID.replace("agent: claude-code", "agent: nope");
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("brain.agent")));
    }

    #[test]
    fn brain_agent_被停用時載入失敗() {
        let contents = format!("{MINIMAL_VALID}\n").replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n    enabled: false\n",
        );
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("enabled: false")));
    }

    #[test]
    fn thread_ids_含字面_1_時載入失敗() {
        let contents = MINIMAL_VALID.replace(
            "      user_ids: [1]\n",
            "      user_ids: [1]\n      thread_ids: [1]\n",
        );
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("thread_ids")));
    }

    #[test]
    fn thread_ids_接受_null_代表_general() {
        let contents = MINIMAL_VALID.replace(
            "      user_ids: [1]\n",
            "      user_ids: [1]\n      thread_ids: [null, 42]\n",
        );
        let config = parse_and_validate(&contents).unwrap();
        let access = &config.chat.allowed[&-100];
        assert_eq!(access.thread_ids, Some(vec![None, Some(42)]));
    }

    #[test]
    fn require_mention_未設定的_chat_一律回傳_false() {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        assert!(!config.chat.require_mention_for(-999));
    }

    #[test]
    fn home_thread_id_含字面_1_時載入失敗() {
        let contents = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: 1\n",
        );
        let err = parse_and_validate(&contents).unwrap_err();
        assert!(matches!(err, ConfigError::Validation(msg) if msg.contains("home_thread_id")));
    }

    #[test]
    fn home_thread_id_省略或_null_時為_none() {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        assert_eq!(config.chat.home_thread_id, None);

        let with_null = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: null\n",
        );
        let config = parse_and_validate(&with_null).unwrap();
        assert_eq!(config.chat.home_thread_id, None);
    }

    #[test]
    fn home_thread_id_接受非_1_整數() {
        let contents = MINIMAL_VALID.replace(
            "  group_id: -100\n",
            "  group_id: -100\n  home_thread_id: 42\n",
        );
        let config = parse_and_validate(&contents).unwrap();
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

    #[test]
    fn secret_hints_依字元數限制末四碼且不含mcp_token() {
        for (value, expected) in [
            ("", None),
            ("abc1234", None),
            ("abcd1234", Some("1234")),
            ("123456:ABCDEFa1B2", Some("a1B2")),
            ("éééé", None),
            ("秘密字元甲乙丙丁", Some("甲乙丙丁")),
        ] {
            let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
            config.chat.token = value.into();
            config.inbox.user_client_api_hash = value.into();
            config.inbox.todo_mcp_token = value.into();
            let hints = config.secret_hints();
            assert_eq!(hints.len(), 3);
            for key in [
                "chat.token",
                "inbox.user_client_api_hash",
                "inbox.todo_mcp_token",
            ] {
                assert_eq!(hints[key].as_deref(), expected, "{key}");
            }
            assert!(!hints.contains_key("mcp.token"));
            assert_eq!(config.chat.token, value);
        }
    }

    #[test]
    fn masked_把token換成遮罩_空token不遮() {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        let masked = config.masked();
        assert_eq!(masked.chat.token, SECRET_MASK);
        assert_eq!(config.chat.token, "bot-token", "原設定不應被修改");
    }

    #[test]
    fn masked_mcp_token_非空與空一律遮罩() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        assert!(!config.mcp.token.is_empty());
        assert_eq!(config.masked().mcp.token, SECRET_MASK);

        config.mcp.token = String::new();
        assert_eq!(config.masked().mcp.token, SECRET_MASK);
        assert_eq!(config.mcp.token, "", "原設定不應被修改");
    }

    #[test]
    fn keep_masked_secrets_收到遮罩時保留原值() {
        let original = parse_and_validate(MINIMAL_VALID).unwrap();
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
    fn keep_masked_secrets_mcp_token_遮罩時還原原值() {
        let original = parse_and_validate(MINIMAL_VALID).unwrap();
        let expected = original.mcp.token.clone();
        let mut edited = original.clone();
        edited.mcp.token = SECRET_MASK.to_string();
        edited.keep_masked_secrets(&original);
        assert_eq!(edited.mcp.token, expected);
    }

    #[test]
    fn masked_與_keep_對_user_client_api_hash_生效() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.inbox.user_client_api_id = Some(12345);
        config.inbox.user_client_api_hash = "secret-hash".into();
        let masked = config.masked();
        assert_eq!(masked.inbox.user_client_api_id, Some(12345));
        assert_eq!(masked.inbox.user_client_api_hash, SECRET_MASK);
        assert_eq!(config.inbox.user_client_api_hash, "secret-hash");

        let mut edited = masked;
        edited.keep_masked_secrets(&config);
        assert_eq!(edited.inbox.user_client_api_hash, "secret-hash");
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
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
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
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();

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
    fn first_run_template_產出空token與空mcp_token() {
        let config = Config::first_run_template();
        assert_eq!(config.chat.token, "");
        assert!(config.chat.allowed.is_empty());
        assert_eq!(config.chat.admin_id, 0);
        assert_eq!(config.chat.group_id, 0);
        assert_eq!(config.mcp.host, "127.0.0.1");
        assert_eq!(config.mcp.port, 8765);
        assert_eq!(config.mcp.token, "");
        assert_eq!(config.brain.agent, "claude-code");
        assert_eq!(config.brain.session_reset_after_hours, 6);
        let agent = config
            .agents
            .get("claude-code")
            .expect("應含 enabled 的 claude-code agent");
        assert!(agent.enabled);
        assert_eq!(agent.command, "claude-agent-acp");

        let errors = config.validate_for_save(None);
        assert!(
            errors.iter().any(|e| e.field == "chat.token"),
            "範本不得當成已可跑的完整設定，實際：{errors:?}"
        );
        assert!(
            errors.iter().any(|e| e.field == "mcp.token"),
            "範本 mcp.token 為空，應在 validate_for_save 回報，實際：{errors:?}"
        );
    }

    #[test]
    fn profile_預設command與args() {
        assert_eq!(
            AgentProfileName::ClaudeCode.default_command(),
            "claude-agent-acp"
        );
        assert_eq!(
            AgentProfileName::ClaudeCode.default_args(),
            &["--allowedTools", "mcp__*"]
        );
        assert_eq!(AgentProfileName::Cursor.default_command(), "agent");
        assert_eq!(AgentProfileName::Cursor.default_args(), &["acp"]);
        assert_eq!(AgentProfileName::Kiro.default_command(), "kiro-cli");
        assert_eq!(AgentProfileName::Kiro.default_args(), &["acp"]);
        assert_eq!(AgentProfileName::Codex.default_command(), "codex");
        assert!(AgentProfileName::Codex.default_args().is_empty());
        assert_eq!(AgentProfileName::Agy.default_command(), "agy-acp");
        assert!(AgentProfileName::Agy.default_args().is_empty());
    }

    #[test]
    fn 省略command與args時用profile預設() {
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n",
        );
        let config = parse_and_validate(&contents).unwrap();
        let claude = config.agents.get("claude-code").unwrap();
        assert_eq!(
            claude.effective_args(),
            vec!["--allowedTools".to_string(), "mcp__*".to_string()]
        );
        let kiro = config.agents.get("kiro").unwrap();
        assert_eq!(kiro.effective_command(), "kiro-cli");
        assert_eq!(kiro.effective_args(), vec!["acp".to_string()]);
    }

    #[test]
    fn 省略command的kiro與cursor仍為enabled且effective對應預設() {
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n    enabled: true\n  cursor:\n    profile: cursor\n    enabled: true\n",
        );
        let config = parse_and_validate(&contents).unwrap();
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
        let contents = MINIMAL_VALID.replace(
            "  claude-code:\n    command: claude\n",
            "  claude-code:\n    command: claude\n  kiro:\n    profile: kiro\n    command: kiro-cli.exe\n  cursor:\n    profile: cursor\n    command: agent\n    args: []\n",
        );
        let config = parse_and_validate(&contents).unwrap();
        let kiro = config.agents.get("kiro").unwrap();
        assert_eq!(kiro.effective_command(), "kiro-cli.exe");
        assert_eq!(kiro.effective_args(), vec!["acp".to_string()]);
        let cursor = config.agents.get("cursor").unwrap();
        assert_eq!(cursor.effective_command(), "agent");
        assert!(cursor.effective_args().is_empty());
    }
}
