//! 內建工具的實際邏輯。跟 MCP 的註冊（`server.rs`）分開，測試不用起 HTTP server。
//!
//! 對應 Python 版 `mcp/tools.py`。每個 `#[tool(description = "...")]` 的說明
//! 是送給模型看的，不是寫給人看的文件。回傳一律是精簡文字——這些工具從不
//! 拋錯，失敗直接把錯誤文字放進回傳值，跟 Python 版行為一致。

use chrono_tz::Tz;
use rmcp::handler::server::router::tool::ToolRouter;
use rmcp::handler::server::wrapper::Parameters;
use rmcp::model::{ServerCapabilities, ServerInfo};
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use schemars::JsonSchema;
use serde::Deserialize;
use std::sync::Arc;

use crate::db::store::{FOLLOWUP_DEFAULT_INTERVAL_SECS, FOLLOWUP_MIN_INTERVAL_SECS, FollowupRow};
use crate::db::userdata::{
    MEMORY_MAX_CHARS, MEMORY_MAX_COUNT, MemoryAddError, MemoryUpdateError,
    SCHEDULE_EXPIRED_MESSAGE, SchedulePause, ScheduleResume, ScheduleUpdate, TodoClock, TodoDraft,
    TodoUpdate, TodoWriteError, UserDataStore, merge_todo_params,
};
use crate::projects::{resolve_path, validate_send_file_path};
use crate::scheduler::Scheduler;
use crate::schedules::SQLITE_FORMAT;
use crate::sessions::SessionRegistry;

use super::relay::{
    ALLOWED_FORMATS, MAX_SEND_FILE_CAPTION_CHARS, ReplyRelay, normalize_send_format,
};

pub const MCP_SERVER_NAME: &str = "telebrain";

/// Telegram chat/thread id 長得像數字，agent 常把它們當 JSON number 傳而不加引號；
/// 這裡兩型都收，一律正規化成 String。
fn de_id_string<'de, D>(deserializer: D) -> Result<String, D::Error>
where
    D: serde::Deserializer<'de>,
{
    #[derive(Deserialize)]
    #[serde(untagged)]
    enum IdValue {
        String(String),
        Number(serde_json::Number),
    }
    Ok(match IdValue::deserialize(deserializer)? {
        IdValue::String(s) => s,
        IdValue::Number(n) => n.to_string(),
    })
}

/// `de_id_string` 的 `Option<String>` 版本；欄位另需 `#[serde(default)]`。
fn de_opt_id_string<'de, D>(deserializer: D) -> Result<Option<String>, D::Error>
where
    D: serde::Deserializer<'de>,
{
    #[derive(Deserialize)]
    #[serde(untagged)]
    enum IdValue {
        String(String),
        Number(serde_json::Number),
    }
    let opt: Option<IdValue> = Option::deserialize(deserializer)?;
    Ok(opt.map(|v| match v {
        IdValue::String(s) => s,
        IdValue::Number(n) => n.to_string(),
    }))
}

/// 唯一的工具名單：server 照它註冊，大腦照它決定放行誰。
///
/// agent 那端看到的 title 依 CLI 而異；白名單集合見 `permission_titles`。
pub const TOOL_NAMES: [&str; 40] = [
    "mytodo_add",
    "mytodo_list",
    "mytodo_update",
    "mytodo_type_list",
    "mytodo_start",
    "mytodo_complete",
    "mytodo_cancel",
    "schedule_add",
    "schedule_list",
    "schedule_get",
    "schedule_edit",
    "schedule_remove",
    "schedule_pause",
    "schedule_resume",
    "schedule_execute",
    "followup_add",
    "followup_list",
    "followup_cancel",
    "followup_complete",
    "project_list",
    "project_propose",
    "send_message",
    "send_file",
    "memory_add",
    "memory_list",
    "memory_update",
    "memory_remove",
    "datetime_now",
    "datetime_convert",
    "datetime_add",
    "inbox_schedule_get",
    "inbox_schedule_set",
    "inbox_summary_get",
    "inbox_digest_run",
    "heartbeat_list",
    "heartbeat_add",
    "heartbeat_remove",
    "inbox_advice_propose",
    "inbox_advice_adopt_draft",
    "inbox_advice_dismiss",
];

pub fn qualified_name(tool: &str) -> String {
    format!("mcp__{MCP_SERVER_NAME}__{tool}")
}

/// 大腦權限白名單用的 MCP tool title 集合。
///
/// Claude Code：`mcp__<server>__<tool>`
/// Cursor：`<server>-<tool>: <tool>`（spike 實測）
/// Kiro：`Running: @<server>/<tool>`（spike 實測；亦含 `@<server>/<tool>`、bare `<tool>`）
pub fn permission_titles(server: &str, tool: &str) -> Vec<String> {
    vec![
        format!("mcp__{server}__{tool}"),
        format!("{server}-{tool}: {tool}"),
        format!("{server}-{tool}"),
        format!("Running: @{server}/{tool}"),
        format!("@{server}/{tool}"),
        tool.to_string(),
    ]
}

const TODO_STATUSES: [&str; 4] = ["open", "doing", "done", "cancelled"];
const SCHEDULE_KINDS: [&str; 2] = ["static", "agent"];
const SCHEDULE_SPHERES: [&str; 2] = ["personal", "work"];

/// datetime_* 工具共用的日期時間字串格式。
const DATETIME_FORMAT: &str = "%Y-%m-%d %H:%M:%S";
const EXAMPLE_DATETIME: &str = "2026-08-25 14:30:00";

#[derive(Debug, Deserialize, JsonSchema)]
pub struct SendMessageRequest {
    /// 目標 chat；原樣帶入使用者訊息前綴裡的 chat_id。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 回覆內容。
    pub text: String,
    /// 目標 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
    /// 'plain'、'html' 或 'richMessage'（'markdown' 為別名）；省略時自動偵測 Markdown，每次獨立判斷。
    /// 需要粗斜體／標題／表格等格式時用 format=richMessage + Telegram Rich Markdown。
    /// 整段 text 不要再包一層 ```；內容裡的程式碼區塊可以。
    #[serde(default)]
    pub format: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct SendFileRequest {
    /// 目標 chat；原樣帶入使用者訊息前綴裡的 chat_id。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 本機檔案的絕對路徑；必須在已啟用專案目錄內。
    pub path: String,
    /// 目標 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
    /// 可選；Telegram document caption，超過 1024 字元會截斷。
    #[serde(default)]
    pub caption: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MytodoAddRequest {
    /// 標題，必填，最多 200 字。
    pub title: String,
    /// 內文。可省略。
    #[serde(default)]
    pub content: Option<String>,
    /// 待辦類型名稱，須與已設定的類型一致。
    #[serde(default, rename = "type")]
    pub r#type: Option<String>,
    /// 計畫開始，格式 'YYYY-MM-DD' 或 'YYYY-MM-DD HH:MM'。
    #[serde(default)]
    pub start_at: Option<String>,
    /// 期限，格式 'YYYY-MM-DD' 或 'YYYY-MM-DD HH:MM'。可省略。
    #[serde(default)]
    pub due_at: Option<String>,
    /// 訊息前綴裡的 chat_id。有帶時來源記為 chat。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub chat_id: Option<String>,
    /// 訊息前綴裡的 thread。沒有 topic 就省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
    /// 收件匣建議編號。存在時來源記為 inbox_advice。
    #[serde(default)]
    pub advice_id: Option<i64>,
    /// 額外參數。鍵是連接器參數名稱，值是字串。省略表示不帶。
    #[serde(default)]
    pub params: Option<std::collections::HashMap<String, String>>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MytodoUpdateRequest {
    /// mytodo_list 裡看到的編號。
    pub todo_id: i64,
    /// 新標題。空白會被拒絕。省略表示不改。
    #[serde(default)]
    pub title: Option<String>,
    /// 內文。空字串清除。省略表示不改。
    #[serde(default)]
    pub content: Option<String>,
    /// 類型名稱。空字串清除。省略表示不改。
    #[serde(default, rename = "type")]
    pub r#type: Option<String>,
    /// 計畫開始。空字串清除。省略表示不改。
    #[serde(default)]
    pub start_at: Option<String>,
    /// 期限。空字串清除。省略表示不改。
    #[serde(default)]
    pub due_at: Option<String>,
    /// 要合併的額外參數。空字串刪除該鍵。省略表示不改。
    #[serde(default)]
    pub params: Option<std::collections::HashMap<String, String>>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MytodoListRequest {
    /// 'active'（預設，含 open 與 doing）、'open'、'doing'、'done'、'cancelled'，或 'all' 列全部。
    #[serde(default)]
    pub status: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MytodoIdRequest {
    /// mytodo_list 裡看到的編號。
    pub todo_id: i64,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct ScheduleAddRequest {
    pub title: String,
    /// 'static'（原封不動送出 prompt）或 'agent'（把 prompt 當指令丟給 agent）。
    pub kind: String,
    pub prompt: String,
    /// is_recurring=true 時為 cron 運算式（如 '0 9 * * *'）；false 時為本地時間如 '2026-08-03 09:00'。
    pub cron: String,
    pub is_recurring: bool,
    /// 'personal' 或 'work'。
    pub sphere: String,
    /// 排程觸發時要回報到哪個 chat；原樣帶入前綴裡的 chat_id，不要自己編。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// kind='agent' 時可選；static 時不可填。
    #[serde(default)]
    pub project: Option<String>,
    /// kind='agent' 時必填；static 時不可填。
    #[serde(default)]
    pub agent_type: Option<String>,
    /// 可選，覆蓋該 agent 的預設 model；static 時不可填。
    #[serde(default)]
    pub agent_model: Option<String>,
    /// 結果送到哪個 topic；預設原樣帶入前綴裡的 thread。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub message_thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct ScheduleIdRequest {
    /// schedule_list 裡看到的編號。
    pub schedule_id: i64,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct FollowupAddRequest {
    pub title: String,
    /// 自足的查詢指引（須含外部 session／job id 等）；執行時會附上 followup id。
    pub prompt: String,
    /// 回報目標 chat；原樣帶入前綴裡的 chat_id。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// catalog 內的 agent 名稱。
    pub agent_type: String,
    /// 回報目標 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub message_thread_id: Option<String>,
    /// 再查間隔秒數；省略為 300，下限 60。
    #[serde(default)]
    pub interval_seconds: Option<i64>,
    /// 可選專案名稱。
    #[serde(default)]
    pub project: Option<String>,
    /// 可選，覆蓋該 agent 的預設 model。
    #[serde(default)]
    pub agent_model: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct FollowupIdRequest {
    /// followup_list 裡看到的編號。
    pub followup_id: i64,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct FollowupCompleteRequest {
    pub followup_id: i64,
    /// 最終結果摘要；會 silent 注入原 brain session。
    pub result_summary: String,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct ScheduleEditRequest {
    pub schedule_id: i64,
    #[serde(default)]
    pub title: Option<String>,
    /// 'static' 或 'agent'；省略代表不變。
    #[serde(default)]
    pub kind: Option<String>,
    #[serde(default)]
    pub prompt: Option<String>,
    #[serde(default)]
    pub cron: Option<String>,
    #[serde(default)]
    pub is_recurring: Option<bool>,
    /// 'personal' 或 'work'；省略代表不變。
    #[serde(default)]
    pub sphere: Option<String>,
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub chat_id: Option<String>,
    /// 傳空字串清掉目前綁定的專案；省略代表不變。static 時不可填非空值。
    #[serde(default)]
    pub project: Option<String>,
    /// kind='agent' 時可改；必須是 catalog 裡有的 agent。省略代表不變。
    #[serde(default)]
    pub agent_type: Option<String>,
    /// 覆蓋該 agent 的預設 model；傳空字串清掉（改回 catalog 預設）；省略代表不變。static 時不可填非空值。
    #[serde(default)]
    pub agent_model: Option<String>,
    /// 傳空字串清掉（改送主對話）；省略代表不變。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub message_thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct ProjectProposeRequest {
    /// 之後在對話裡叫它的名字。
    pub name: String,
    /// 專案目錄的路徑，要是這台機器上實際存在的目錄。
    pub path: String,
    /// 為什麼要加，會原樣顯示給使用者看。
    pub reason: String,
    #[serde(default)]
    pub description: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MemoryAddRequest {
    /// 要長期記住的偏好、約束或約定（不是聊天逐則紀錄）。
    pub content: String,
    /// 呼叫當下的 chat_id；原樣帶入使用者訊息前綴裡的 chat_id。一律寫入該 scope，不能寫全域。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 呼叫當下的 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MemoryListRequest {
    /// 呼叫當下的 chat_id；原樣帶入使用者訊息前綴裡的 chat_id。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 呼叫當下的 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MemoryRemoveRequest {
    pub memory_id: i64,
    /// 呼叫當下的 chat_id；只能刪與此 scope 完全相符的列。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 呼叫當下的 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct MemoryUpdateRequest {
    pub memory_id: i64,
    /// 覆寫後的內容；不改 scope。
    pub content: String,
    /// 呼叫當下的 chat_id；只能改與此 scope 完全相符的列。
    #[serde(deserialize_with = "de_id_string")]
    pub chat_id: String,
    /// 呼叫當下的 topic；一般對話省略或傳 null。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct DatetimeConvertRequest {
    /// 要轉換的日期時間字串，格式 'YYYY-MM-DD HH:MM:SS'。
    pub date_time: String,
    /// date_time 所在的 IANA 時區，例如 'Asia/Taipei'。
    pub from_zone: String,
    /// 要轉換到的 IANA 時區，例如 'America/New_York'。
    pub to_zone: String,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct DatetimeAddRequest {
    /// 要調整的日期時間字串，格式 'YYYY-MM-DD HH:MM:SS'。
    pub date_time: String,
    /// 要加減的天數，可為負數。
    #[serde(default)]
    pub days: Option<i64>,
    /// 要加減的小時數，可為負數。
    #[serde(default)]
    pub hours: Option<i64>,
    /// 要加減的分鐘數，可為負數。
    #[serde(default)]
    pub minutes: Option<i64>,
    /// 要加減的月數，可為負數；用日曆加法。
    #[serde(default)]
    pub months: Option<i32>,
    /// 要加減的年數，可為負數。
    #[serde(default)]
    pub years: Option<i32>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct InboxScheduleSetRequest {
    /// Digest 觸發時刻列表，每項 `HH:MM`（scheduler_timezone）。空列表會正規化成預設 `12:30`／`20:00`。
    pub times: Vec<String>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct InboxSummaryGetRequest {
    pub chat_id: i64,
    /// DM／forum General 傳 `null` 或省略；forum topic 傳該 thread 的 id 字串。
    #[serde(default, deserialize_with = "de_opt_id_string")]
    pub thread_id: Option<String>,
    /// `{YYYYMMDD}-{HHmm}-{HHmm}`，與 digest 產出的 period_id 一致。
    pub period_id: String,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct HeartbeatAddRequest {
    /// 要持續留意或定期自查的一件事（一句話）。
    pub text: String,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct HeartbeatRemoveRequest {
    /// `heartbeat_list` 顯示的編號（從 1 起算），或與某項目完全相同的文字。
    #[serde(deserialize_with = "de_id_string")]
    pub item: String,
}

#[derive(Debug, Deserialize, JsonSchema, Clone)]
pub struct QuestionAnswer {
    /// 從 0 起算的問題序號。
    pub index: usize,
    /// 對該問題的回答。
    pub answer: String,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct InboxAdviceProposeRequest {
    /// 建議編號。
    pub advice_id: i64,
    /// 覆寫待處理提議的回覆草稿。
    #[serde(default)]
    pub reply_draft: Option<String>,
    /// 合併進已回答問題的回答清單。
    #[serde(default)]
    pub answers: Option<Vec<QuestionAnswer>>,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct InboxAdviceAdoptDraftRequest {
    /// 建議編號。
    pub advice_id: i64,
}

#[derive(Debug, Deserialize, JsonSchema)]
pub struct InboxAdviceDismissRequest {
    /// 建議編號。
    pub advice_id: i64,
}

#[derive(Clone)]
pub struct Tools {
    store: Arc<UserDataStore>,
    agents: Vec<String>,
    timezone: String,
    relay: Arc<ReplyRelay>,
    /// 用於新增記憶後通知活著的一般對話 session；測試可為 None。
    registry: Option<Arc<SessionRegistry>>,
    group_id: i64,
    home_thread_id: Option<i64>,
    /// 強制立即執行排程；測試可為 None。
    scheduler: Option<Arc<Scheduler>>,
    /// `inbox_summary_get` 據此組出 `.brain/inbox` 根目錄。
    data_dir: std::path::PathBuf,
    /// `inbox_digest_run` 強制立即執行一輪 digest；測試可為 None。
    digest_runner: Option<Arc<crate::inbox::runtime::InboxDigestRunner>>,
    /// `heartbeat_*` 工具讀寫的 `HEARTBEAT.md` 路徑；None 時三個工具回錯誤。
    heartbeat_file: Option<std::path::PathBuf>,
    tool_router: ToolRouter<Self>,
}

fn format_todo_line(row: &crate::db::userdata::TodoRow) -> String {
    let mut line = format!("#{} [{}] {}", row.id, row.status, row.display_title());
    if let Some(name) = row.type_name.as_deref().filter(|name| !name.is_empty()) {
        line.push_str(&format!(" [類型 {name}]"));
    }
    if let Some(start) = row.start_at.as_deref() {
        line.push_str(&format!(" (開始 {start})"));
    }
    if let Some(due) = row.due_at.as_deref() {
        line.push_str(&format!(" (期限 {due})"));
    }
    if let Some(params) = row.params.as_deref().filter(|text| !text.is_empty()) {
        line.push_str(&format!(" params={params}"));
    }
    line
}

/// 省略不改；trim 後空白則清除。
fn clearable_patch(value: Option<String>) -> Option<Option<String>> {
    match value {
        None => None,
        Some(text) if text.trim().is_empty() => Some(None),
        Some(text) => Some(Some(text)),
    }
}

fn todo_write_message(err: TodoWriteError) -> String {
    match err {
        TodoWriteError::BlankTitle => "錯誤：標題不能空白。".into(),
        TodoWriteError::TitleTooLong => "錯誤：標題不可超過 200 字。".into(),
        TodoWriteError::BadDate => "錯誤：日期格式須為 YYYY-MM-DD 或 YYYY-MM-DD HH:MM。".into(),
        TodoWriteError::StartAfterDue => "錯誤：開始時間不可晚於期限。".into(),
        TodoWriteError::BadTimezone => "錯誤：認不得的時區。".into(),
        TodoWriteError::UnknownType => "錯誤：找不到這個類型。".into(),
        TodoWriteError::InvalidStatus => "錯誤：狀態不正確。".into(),
        TodoWriteError::NotFound => "錯誤：找不到待辦。".into(),
        TodoWriteError::Db(err) => format!("錯誤：{err}"),
    }
}

fn escape_rich_markdown(s: &str) -> String {
    let mut out = String::with_capacity(s.len() + 8);
    for c in s.chars() {
        if matches!(
            c,
            '\\' | '*' | '_' | '~' | '`' | '|' | '[' | ']' | '(' | ')' | '<' | '>' | '#'
        ) {
            out.push('\\');
        }
        out.push(c);
    }
    out
}

#[derive(Debug, Clone, Copy)]
enum TodoCardAction {
    Add,
    Update,
    Start,
    Complete,
    Cancel,
}

impl TodoCardAction {
    fn icon(self) -> &'static str {
        match self {
            Self::Add => "✅",
            Self::Update => "✏️",
            Self::Start => "▶️",
            Self::Complete => "✔️",
            Self::Cancel => "✖️",
        }
    }

    fn label(self) -> &'static str {
        match self {
            Self::Add => "新增",
            Self::Update => "更新",
            Self::Start => "開始",
            Self::Complete => "完成",
            Self::Cancel => "取消",
        }
    }
}

#[tool_router]
impl Tools {
    #[allow(clippy::too_many_arguments)]
    pub fn new(
        store: Arc<UserDataStore>,
        agents: Vec<String>,
        timezone: String,
        relay: Arc<ReplyRelay>,
        registry: Option<Arc<SessionRegistry>>,
        group_id: i64,
        home_thread_id: Option<i64>,
        scheduler: Option<Arc<Scheduler>>,
        data_dir: std::path::PathBuf,
        digest_runner: Option<Arc<crate::inbox::runtime::InboxDigestRunner>>,
    ) -> Self {
        Self {
            store,
            agents,
            timezone,
            relay,
            registry,
            group_id,
            home_thread_id,
            scheduler,
            data_dir,
            digest_runner,
            heartbeat_file: None,
            tool_router: Self::tool_router(),
        }
    }

    pub fn with_heartbeat_file(mut self, path: std::path::PathBuf) -> Self {
        self.heartbeat_file = Some(path);
        self
    }

    fn heartbeat_path(&self) -> Result<&std::path::Path, String> {
        self.heartbeat_file
            .as_deref()
            .ok_or_else(|| "錯誤：心跳清單檔案路徑未設定。".to_string())
    }

    #[tool(
        description = "列出心跳清單（HEARTBEAT.md）的項目，附編號。心跳會定時喚醒你逐項檢查這些事。"
    )]
    async fn heartbeat_list(&self) -> String {
        let path = match self.heartbeat_path() {
            Ok(p) => p,
            Err(e) => return e,
        };
        match crate::heartbeat::read_checklist(path) {
            Ok(content) => {
                let items = crate::heartbeat::list_items(content.as_deref().unwrap_or(""));
                if items.is_empty() {
                    return "目前沒有心跳清單項目（清單是空的）。".to_string();
                }
                items
                    .iter()
                    .enumerate()
                    .map(|(i, t)| format!("{}. {t}", i + 1))
                    .collect::<Vec<_>>()
                    .join("\n")
            }
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "把一件沒有固定時間點、需要持續留意或定期自查的事加進心跳清單。有固定時間點的事用 schedule_add。重複的項目不會再加。"
    )]
    async fn heartbeat_add(&self, Parameters(req): Parameters<HeartbeatAddRequest>) -> String {
        let path = match self.heartbeat_path() {
            Ok(p) => p,
            Err(e) => return e,
        };
        let content = match crate::heartbeat::read_checklist(path) {
            Ok(c) => c,
            Err(err) => return format!("錯誤：{err}"),
        };
        match crate::heartbeat::add_item(content.as_deref(), &req.text) {
            Err(err) => format!("錯誤：{err}"),
            Ok((_, crate::heartbeat::AddOutcome::Exists(item))) => {
                format!("心跳清單已有這一項：{item}")
            }
            Ok((new_content, crate::heartbeat::AddOutcome::Added(item))) => {
                match crate::heartbeat::write_checklist(path, &new_content) {
                    Ok(()) => format!("已加入心跳清單：{item}"),
                    Err(err) => format!("錯誤：{err}"),
                }
            }
        }
    }

    #[tool(
        description = "從心跳清單移除一項（不再持續留意）。item 傳 heartbeat_list 的編號，或與項目完全相同的文字。"
    )]
    async fn heartbeat_remove(
        &self,
        Parameters(req): Parameters<HeartbeatRemoveRequest>,
    ) -> String {
        let path = match self.heartbeat_path() {
            Ok(p) => p,
            Err(e) => return e,
        };
        let content = match crate::heartbeat::read_checklist(path) {
            Ok(c) => c.unwrap_or_default(),
            Err(err) => return format!("錯誤：{err}"),
        };
        match crate::heartbeat::remove_item(&content, &req.item) {
            Err(err) => format!("錯誤：{err}"),
            Ok((new_content, removed)) => {
                match crate::heartbeat::write_checklist(path, &new_content) {
                    Ok(()) => format!("已從心跳清單移除：{removed}"),
                    Err(err) => format!("錯誤：{err}"),
                }
            }
        }
    }

    /// 送出一則 Telegram 回覆。被動串流文字不會當成回覆；要回使用者就呼叫這個。
    #[tool(
        description = "送出一則 Telegram 回覆。被動串流文字不會當成回覆；要回使用者就呼叫這個。format 可選 plain／html／richMessage；需要粗斜體／標題／表格／<details> 等用 richMessage + Telegram Rich Markdown。整段 text 不要再包一層 ```；內容裡的程式碼區塊可以。"
    )]
    async fn send_message(&self, Parameters(req): Parameters<SendMessageRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let format = req.format.as_deref().unwrap_or_else(|| {
            match crate::chat::MessageFormat::detect(&req.text) {
                crate::chat::MessageFormat::RichMessage => "richMessage",
                _ => "plain",
            }
        });
        let Some(format) = normalize_send_format(format) else {
            return format!(
                "錯誤：format 只能是 {ALLOWED_FORMATS:?}（markdown 會當成 richMessage），收到 {format:?}。"
            );
        };
        tracing::debug!(
            source = "send_message",
            explicit = req.format.is_some(),
            format,
            "回覆格式選擇"
        );
        self.relay
            .put(chat_id, req.thread_id.as_deref(), &req.text, format);
        "已排入回覆。".to_string()
    }

    /// 排入一個 Telegram document；與 send_message 共用 relay key。
    #[tool(
        description = "送出本機檔案給使用者（Telegram document）。路徑必須在已註冊且啟用的專案內。"
    )]
    async fn send_file(&self, Parameters(req): Parameters<SendFileRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let path = req.path.trim();
        if path.is_empty() {
            return "錯誤：path 不能是空的。".to_string();
        }
        let resolved = match validate_send_file_path(self.store.pool(), path).await {
            Ok(p) => p,
            Err(err) => return format!("錯誤：{err}"),
        };
        let caption = req
            .caption
            .as_deref()
            .unwrap_or("")
            .trim()
            .chars()
            .take(MAX_SEND_FILE_CAPTION_CHARS)
            .collect::<String>();
        self.relay
            .append_file(chat_id, req.thread_id.as_deref(), &resolved, &caption);
        "已排入檔案。".to_string()
    }

    #[tool(
        description = "列出待辦類型。每種類型含給大腦的說明、連接器名稱與參數定義；name 為 null 的那筆是沒有類型的待辦，描述預設連接器。"
    )]
    async fn mytodo_type_list(&self) -> String {
        let types = match self.store.list_todo_types().await {
            Ok(rows) => rows,
            Err(err) => return format!("錯誤：{err}"),
        };
        let connectors = match self.store.list_connectors().await {
            Ok(rows) => rows,
            Err(_) => return "錯誤：讀取連接器失敗".to_string(),
        };
        let settings = match self.store.sync_settings().await {
            Ok(settings) => settings,
            Err(err) => return format!("錯誤：{err}"),
        };
        let by_id: std::collections::HashMap<i64, _> =
            connectors.iter().map(|row| (row.id, row)).collect();
        let mut entries = Vec::new();
        for row in &types {
            let connector = row.connector_id.and_then(|id| by_id.get(&id));
            entries.push(serde_json::json!({
                "name": row.name,
                "instruction": row.ai_instruction,
                "connector": connector.map(|item| item.name.clone()),
                "params": connector.map(|item| item.params.clone()).unwrap_or_default(),
            }));
        }
        let default = settings.default_connector_id.and_then(|id| by_id.get(&id));
        entries.push(serde_json::json!({
            "name": null,
            "instruction": "",
            "connector": default.map(|item| item.name.clone()),
            "params": default.map(|item| item.params.clone()).unwrap_or_default(),
        }));
        serde_json::json!({ "types": entries }).to_string()
    }

    #[tool(
        description = "新增一件待辦。只是記下來，不會自動提醒。要在特定時間收到通知或觸發工作，另外用 schedule_add。新增有類型的待辦前先呼叫 mytodo_type_list，依類型說明詢問使用者或填 params；必填參數沒有預設且推不出來時要先問使用者。"
    )]
    async fn mytodo_add(&self, Parameters(req): Parameters<MytodoAddRequest>) -> String {
        if req.title.trim().is_empty() {
            return "錯誤：標題不能空白。".to_string();
        }
        let type_id = match self.optional_todo_type(req.r#type.as_deref()).await {
            Ok(type_id) => type_id,
            Err(msg) => return msg,
        };
        let (source_type, source) = match self.todo_source(&req).await {
            Ok(source) => source,
            Err(msg) => return msg,
        };
        let params = match req.params.as_ref() {
            Some(patch) => match merge_todo_params(None, patch) {
                Ok(map) => Some(map),
                Err(message) => return format!("錯誤：{message}"),
            },
            None => None,
        };
        let draft = TodoDraft {
            title: req.title,
            content: req.content.unwrap_or_default(),
            type_id,
            start_at: req.start_at,
            due_at: req.due_at,
            source_type,
            source,
        };
        match self.store.create_todo(draft).await {
            Ok(id) => {
                if let Some(params) = params.as_ref()
                    && let Err(err) = self.store.replace_todo_params(id, params).await
                {
                    return todo_write_message(err);
                }
                match self.store.get_todo(id).await {
                    Ok(Some(row)) => self.todo_confirmation_card(TodoCardAction::Add, &row).await,
                    _ => format!("已新增待辦 #{id}"),
                }
            }
            Err(err) => todo_write_message(err),
        }
    }

    #[tool(description = "列出待辦。")]
    async fn mytodo_list(&self, Parameters(req): Parameters<MytodoListRequest>) -> String {
        let status = req.status.as_deref().unwrap_or("active");
        if status != "all" && status != "active" && !TODO_STATUSES.contains(&status) {
            return format!("錯誤：status 只能是 'active'、{TODO_STATUSES:?} 或 'all'。");
        }
        let rows = if status == "active" {
            self.store.list_active_todos(50).await
        } else {
            let filter = if status == "all" { None } else { Some(status) };
            self.store.list_todos(filter, 50).await
        };
        match rows {
            Ok(rows) if rows.is_empty() => "沒有符合的待辦。".to_string(),
            Ok(rows) => rows
                .iter()
                .map(format_todo_line)
                .collect::<Vec<_>>()
                .join("\n"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "修改待辦的標題、內文、類型、開始時間或期限。省略的欄位不改；空字串清除內文、類型、開始或期限。"
    )]
    async fn mytodo_update(&self, Parameters(req): Parameters<MytodoUpdateRequest>) -> String {
        if req
            .title
            .as_deref()
            .is_some_and(|title| title.trim().is_empty())
        {
            return "錯誤：標題不能空白。".to_string();
        }
        let merged_params = if let Some(patch) = req.params.as_ref() {
            let current = match self.store.get_todo(req.todo_id).await {
                Ok(Some(row)) => row.params,
                Ok(None) => return format!("錯誤：找不到待辦 #{}。", req.todo_id),
                Err(err) => return format!("錯誤：{err}"),
            };
            match merge_todo_params(current.as_deref(), patch) {
                Ok(map) => Some(map),
                Err(message) => return format!("錯誤：{message}"),
            }
        } else {
            None
        };
        let type_id = match req.r#type.as_deref() {
            None => None,
            Some(name) if name.trim().is_empty() => Some(None),
            Some(name) => match self.resolve_todo_type(name).await {
                Ok(id) => Some(Some(id)),
                Err(msg) => return msg,
            },
        };
        let patch = TodoUpdate {
            title: req.title,
            content: clearable_patch(req.content),
            type_id,
            start_at: clearable_patch(req.start_at),
            due_at: clearable_patch(req.due_at),
            status: None,
        };
        let clock = TodoClock {
            timezone: self.timezone.clone(),
            now: chrono::Utc::now(),
        };
        match self.store.update_todo(req.todo_id, patch, &clock).await {
            Ok(()) => {
                if let Some(params) = merged_params.as_ref()
                    && let Err(err) = self.store.replace_todo_params(req.todo_id, params).await
                {
                    return todo_write_message(err);
                }
                match self.store.get_todo(req.todo_id).await {
                    Ok(Some(row)) => {
                        self.todo_confirmation_card(TodoCardAction::Update, &row)
                            .await
                    }
                    _ => format!("待辦 #{} 已更新。", req.todo_id),
                }
            }
            Err(TodoWriteError::NotFound) => format!("錯誤：找不到待辦 #{}。", req.todo_id),
            Err(err) => todo_write_message(err),
        }
    }

    #[tool(description = "把待辦標記成進行中。")]
    async fn mytodo_start(&self, Parameters(req): Parameters<MytodoIdRequest>) -> String {
        self.set_todo(req.todo_id, "doing", TodoCardAction::Start)
            .await
    }

    #[tool(description = "把待辦標記成完成。")]
    async fn mytodo_complete(&self, Parameters(req): Parameters<MytodoIdRequest>) -> String {
        self.set_todo(req.todo_id, "done", TodoCardAction::Complete)
            .await
    }

    #[tool(description = "取消待辦（不做了，跟完成不一樣）。")]
    async fn mytodo_cancel(&self, Parameters(req): Parameters<MytodoIdRequest>) -> String {
        self.set_todo(req.todo_id, "cancelled", TodoCardAction::Cancel)
            .await
    }

    #[tool(
        description = "建立一個排程。排程觸發時沒有人在線上可以回答權限徵詢，需要人決定的動作會直接被拒絕。要做有風險的事就當場派工。"
    )]
    async fn schedule_add(&self, Parameters(req): Parameters<ScheduleAddRequest>) -> String {
        let mut schedule = match crate::schedule_create::validate_new_schedule(
            crate::schedule_create::NewSchedule {
                title: &req.title,
                kind: &req.kind,
                prompt: &req.prompt,
                cron: &req.cron,
                is_recurring: req.is_recurring,
                sphere: &req.sphere,
                chat_id: &req.chat_id,
                message_thread_id: req.message_thread_id.as_deref(),
                project: req.project.as_deref(),
                agent_type: req.agent_type.as_deref(),
                agent_model: req.agent_model.as_deref(),
            },
            &self.store,
            &self.agents,
            &self.timezone,
            chrono::Utc::now(),
        )
        .await
        {
            Ok(schedule) => schedule,
            Err(error) => return error,
        };

        // 呼叫端漏帶 thread（None）時，該 chat 若當下只有唯一一筆 active session，以它補上；
        // 呼叫端有明確傳值（例如使用者指定送到別的地方）就不動。
        if schedule.message_thread_id.is_none() {
            schedule.message_thread_id = self
                .store
                .sole_active_thread(&schedule.chat_id)
                .await
                .ok()
                .flatten()
                .flatten();
        }
        let id = match crate::schedule_create::create_schedule(&self.store, &schedule).await {
            Ok(id) => id,
            Err(err) => return format!("錯誤：{err}"),
        };
        match self.store.get_schedule(id).await {
            Ok(Some(row)) => format!("已建立排程 #{id}。\n{}", schedule_line(&row, false)),
            _ => format!("已建立排程 #{id}。"),
        }
    }

    #[tool(description = "列出所有排程，含下次觸發時間（UTC）。")]
    async fn schedule_list(&self) -> String {
        match self.store.list_schedules(50).await {
            Ok(rows) if rows.is_empty() => "目前沒有排程。".to_string(),
            Ok(rows) => rows
                .iter()
                .map(|r| schedule_line(r, true))
                .collect::<Vec<_>>()
                .join("\n"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(description = "查一筆排程的完整內容，含 schedule_list 會截斷掉的完整 prompt。")]
    async fn schedule_get(&self, Parameters(req): Parameters<ScheduleIdRequest>) -> String {
        match self.store.get_schedule(req.schedule_id).await {
            Ok(Some(row)) => schedule_line(&row, false),
            Ok(None) => format!("錯誤：找不到排程 #{}。", req.schedule_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "修改一個既有排程。只有帶值的參數會被改動，省略的維持原樣。可改 agent_type、agent_model（空字串清掉 model）、project、prompt、cron 等。改完會回報完整的排程內容。"
    )]
    async fn schedule_edit(&self, Parameters(req): Parameters<ScheduleEditRequest>) -> String {
        let row = match self.store.get_schedule(req.schedule_id).await {
            Ok(Some(row)) => row,
            Ok(None) => return format!("錯誤：找不到排程 #{}。", req.schedule_id),
            Err(err) => return format!("錯誤：{err}"),
        };
        if row.status != "active" {
            return format!(
                "錯誤：排程 #{} 已經是 {}，不能編輯。",
                req.schedule_id, row.status
            );
        }

        let mut update = ScheduleUpdate::default();

        if let Some(title) = &req.title {
            let title = title.trim();
            if title.is_empty() {
                return "錯誤：title 不能是空的。".to_string();
            }
            update.title = Some(title.to_string());
        }
        if let Some(prompt) = &req.prompt {
            let prompt = prompt.trim();
            if prompt.is_empty() {
                return "錯誤：prompt 不能是空的。".to_string();
            }
            update.prompt = Some(prompt.to_string());
        }
        if let Some(sphere) = &req.sphere {
            if !SCHEDULE_SPHERES.contains(&sphere.as_str()) {
                return format!("錯誤：sphere 只能是 {SCHEDULE_SPHERES:?}。");
            }
            update.sphere = Some(sphere.clone());
        }
        if let Some(chat_id) = &req.chat_id {
            let chat_id = chat_id.trim();
            if chat_id.is_empty() {
                return "錯誤：chat_id 不能是空的。".to_string();
            }
            update.chat_id = Some(chat_id.to_string());
        }
        if let Some(mtid) = &req.message_thread_id {
            update.message_thread_id = Some(if mtid.is_empty() {
                None
            } else {
                Some(mtid.clone())
            });
        }

        let eff_kind = req.kind.clone().unwrap_or_else(|| row.kind.clone());
        if !SCHEDULE_KINDS.contains(&eff_kind.as_str()) {
            return format!("錯誤：kind 只能是 {SCHEDULE_KINDS:?}。");
        }

        if eff_kind == "static" {
            let has_agent_bits = req.agent_type.as_deref().is_some_and(|s| !s.is_empty())
                || req.agent_model.as_deref().is_some_and(|s| !s.is_empty())
                || req.project.as_deref().is_some_and(|s| !s.is_empty());
            if has_agent_bits {
                return "錯誤：kind=static 時不能設定 agent_type、agent_model 或 project。"
                    .to_string();
            }
            if req.kind.is_some() {
                update.kind = req.kind.clone();
                update.agent_type = Some(None);
                update.agent_model = Some(None);
                update.project_id = Some(None);
            }
        } else {
            let eff_agent_type = req.agent_type.clone().or_else(|| row.agent_type.clone());
            if eff_agent_type.as_deref().unwrap_or("").is_empty() {
                return "錯誤：kind=agent 時必須指定 agent_type。".to_string();
            }
            if let Some(agent_type) = &req.agent_type {
                if let Some(err) = self.check_agent(Some(agent_type)) {
                    return err;
                }
                update.agent_type = Some(Some(agent_type.clone()));
            }
            if let Some(agent_model) = &req.agent_model {
                update.agent_model = Some(if agent_model.is_empty() {
                    None
                } else {
                    Some(agent_model.clone())
                });
            }
            if let Some(project) = &req.project {
                if project.is_empty() {
                    update.project_id = Some(None);
                } else {
                    match self.resolve_project(project).await {
                        Ok(p) => update.project_id = Some(Some(p.id)),
                        Err(msg) => return msg,
                    }
                }
            }
            if req.kind.is_some() {
                update.kind = req.kind.clone();
            }
        }

        if req.cron.is_some() || req.is_recurring.is_some() {
            let eff_cron = req.cron.clone().unwrap_or_else(|| row.cron.clone());
            let eff_is_recurring = req.is_recurring.unwrap_or(row.is_recurring);
            let (valid_cron, next) = match crate::schedule_create::validate_schedule_rule(
                &eff_cron,
                eff_is_recurring,
                &self.timezone,
                chrono::Utc::now(),
            ) {
                Ok(res) => res,
                Err(err) => return err,
            };
            update.cron = Some(valid_cron);
            update.is_recurring = Some(eff_is_recurring);
            update.next_run = Some(next);
        }

        match self.store.update_schedule(req.schedule_id, &update).await {
            Ok(false) => "沒有帶任何要改的欄位。".to_string(),
            Ok(true) => match self.store.get_schedule(req.schedule_id).await {
                Ok(Some(updated)) => format!(
                    "排程 #{} 已更新。\n{}",
                    req.schedule_id,
                    schedule_line(&updated, false)
                ),
                _ => format!("排程 #{} 已更新。", req.schedule_id),
            },
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(description = "取消一個排程（標成 done，不再觸發）。")]
    async fn schedule_remove(&self, Parameters(req): Parameters<ScheduleIdRequest>) -> String {
        match self.store.cancel_schedule(req.schedule_id).await {
            Ok(true) => format!("排程 #{} 已取消。", req.schedule_id),
            Ok(false) => format!("錯誤：找不到可取消的排程 #{}。", req.schedule_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "暫停一個排程：保留設定，不再觸發，也不出現在行事曆。用 schedule_resume 恢復；和 schedule_remove（取消，標成 done）不同。"
    )]
    async fn schedule_pause(&self, Parameters(req): Parameters<ScheduleIdRequest>) -> String {
        let id = req.schedule_id;
        match self.store.pause_schedule(id, chrono::Utc::now()).await {
            Ok(SchedulePause::Paused) => format!("排程 #{id} 已暫停。"),
            Ok(SchedulePause::AlreadyPaused) => format!("排程 #{id} 本來就是暫停中。"),
            Ok(SchedulePause::Done) => format!("錯誤：排程 #{id} 已結束，無法暫停。"),
            Ok(SchedulePause::NotFound) => format!("錯誤：找不到排程 #{id}。"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "恢復暫停中的排程：從現在往後算下一次，不補跑暫停期間錯過的時間。一次性排程的時間已過時會失敗，要先用 schedule_edit 改時間。"
    )]
    async fn schedule_resume(&self, Parameters(req): Parameters<ScheduleIdRequest>) -> String {
        let id = req.schedule_id;
        match self
            .store
            .resume_schedule(id, &self.timezone, chrono::Utc::now())
            .await
        {
            Ok(ScheduleResume::Resumed(next)) => format!("排程 #{id} 已恢復，下次 {next} UTC。"),
            Ok(ScheduleResume::NotPaused(_)) => format!("排程 #{id} 沒有暫停。"),
            Ok(ScheduleResume::Expired) => format!("錯誤：{SCHEDULE_EXPIRED_MESSAGE}。"),
            Ok(ScheduleResume::Bad(message)) => format!("錯誤：{message}"),
            Ok(ScheduleResume::Done) => format!("錯誤：排程 #{id} 已結束，無法恢復。"),
            Ok(ScheduleResume::NotFound) => format!("錯誤：找不到排程 #{id}。"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "強制現在執行一次指定排程。不改 next_run／status（多跑一次，不是提前兌現到期）。只對 active 排程有效。"
    )]
    async fn schedule_execute(&self, Parameters(req): Parameters<ScheduleIdRequest>) -> String {
        let Some(scheduler) = &self.scheduler else {
            return "錯誤：排程執行器未就緒。".to_string();
        };
        match scheduler.execute_now(req.schedule_id).await {
            Ok(msg) => msg,
            Err(err) => err,
        }
    }

    #[tool(
        description = "建立一個交辦後進度追蹤（followup）。用於非阻塞 MCP 交辦後稍後查進度；不是使用者時間提醒——那種用 schedule_add。預設約 5 分鐘後第一次查詢。"
    )]
    async fn followup_add(&self, Parameters(req): Parameters<FollowupAddRequest>) -> String {
        let title = req.title.trim();
        let prompt = req.prompt.trim();
        let chat_id = req.chat_id.trim();
        let agent_type = req.agent_type.trim();
        if title.is_empty() {
            return "錯誤：title 不能是空的。".to_string();
        }
        if prompt.is_empty() {
            return "錯誤：prompt 不能是空的。".to_string();
        }
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        if agent_type.is_empty() {
            return "錯誤：agent_type 不能是空的。".to_string();
        }
        if let Some(err) = self.check_agent(Some(agent_type)) {
            return err;
        }
        let interval = req
            .interval_seconds
            .unwrap_or(FOLLOWUP_DEFAULT_INTERVAL_SECS);
        if interval < FOLLOWUP_MIN_INTERVAL_SECS {
            return format!("錯誤：interval_seconds 下限為 {FOLLOWUP_MIN_INTERVAL_SECS}。");
        }
        let project_id = match &req.project {
            None => None,
            Some(name) => match self.resolve_project(name).await {
                Ok(p) => Some(p.id),
                Err(msg) => return msg,
            },
        };
        let next_run = (chrono::Utc::now() + chrono::Duration::seconds(interval))
            .format(SQLITE_FORMAT)
            .to_string();
        // 呼叫端漏帶 thread（None）時，該 chat 若當下只有唯一一筆 active session，以它補上；
        // 呼叫端有明確傳值就不動。
        let message_thread_id = match req.message_thread_id.clone() {
            Some(v) => Some(v),
            None => self
                .store
                .sole_active_thread(chat_id)
                .await
                .ok()
                .flatten()
                .flatten(),
        };
        let id = match self
            .store
            .add_followup(
                title,
                prompt,
                chat_id,
                message_thread_id.as_deref(),
                agent_type,
                req.agent_model.as_deref(),
                project_id,
                &next_run,
                interval,
            )
            .await
        {
            Ok(id) => id,
            Err(err) => return format!("錯誤：{err}"),
        };
        match self.store.get_followup(id).await {
            Ok(Some(row)) => format!("已建立 followup #{id}。\n{}", followup_line(&row, false)),
            _ => format!("已建立 followup #{id}。"),
        }
    }

    #[tool(description = "列出 followup（交辦後進度追蹤），不含排程。")]
    async fn followup_list(&self) -> String {
        match self.store.list_followups(50).await {
            Ok(rows) if rows.is_empty() => "目前沒有 followup。".to_string(),
            Ok(rows) => rows
                .iter()
                .map(|r| followup_line(r, true))
                .collect::<Vec<_>>()
                .join("\n"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(description = "取消一個尚在追蹤的 followup，之後不會再觸發。")]
    async fn followup_cancel(&self, Parameters(req): Parameters<FollowupIdRequest>) -> String {
        match self.store.cancel_followup(req.followup_id).await {
            Ok(true) => format!("followup #{} 已取消。", req.followup_id),
            Ok(false) => format!("錯誤：找不到可取消的 followup #{}。", req.followup_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "標記 followup 已完成並寫入最終結果摘要。僅短命 followup agent 在判定完成時呼叫；會觸發最終回報與原 brain session 通知佇列。"
    )]
    async fn followup_complete(
        &self,
        Parameters(req): Parameters<FollowupCompleteRequest>,
    ) -> String {
        let summary = req.result_summary.trim();
        if summary.is_empty() {
            return "錯誤：result_summary 不能是空的。".to_string();
        }
        match self.store.complete_followup(req.followup_id, summary).await {
            Ok(Some(row)) => {
                self.relay.put_if_absent(
                    &row.chat_id,
                    row.message_thread_id.as_deref(),
                    summary,
                    "plain",
                );
                self.try_notify_followup_result(&row, summary).await;
                format!(
                    "followup #{} 已完成。\n{}",
                    row.id,
                    followup_line(&row, false)
                )
            }
            Ok(None) => format!(
                "錯誤：找不到可完成的 active followup #{}。",
                req.followup_id
            ),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "新增一筆長期記憶（偏好、約束、約定），綁定呼叫當下的 chat/thread。不要用來記錄普通聊天內容；要改內容用 memory_update，要刪除用 memory_remove。全域記憶只能由使用者用 /remember add --global 寫入。"
    )]
    async fn memory_add(&self, Parameters(req): Parameters<MemoryAddRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let thread_id = req.thread_id.as_deref().filter(|s| !s.is_empty());
        match self
            .store
            .add_memory(&req.content, Some(chat_id), thread_id)
            .await
        {
            Ok(id) => {
                let content = req.content.trim();
                self.notify_memory_added(content, Some(chat_id), thread_id)
                    .await;
                format!("已新增長期記憶 #{id}：{content}")
            }
            Err(MemoryAddError::Empty) => "錯誤：記憶內容不能是空的。".to_string(),
            Err(MemoryAddError::TooLong) => {
                format!("錯誤：單筆記憶最多 {MEMORY_MAX_CHARS} 字。")
            }
            Err(MemoryAddError::AtLimit) => {
                format!("錯誤：長期記憶已達上限 {MEMORY_MAX_COUNT} 筆，請先 memory_remove。")
            }
            Err(MemoryAddError::Db(err)) => format!("錯誤：{err}"),
        }
    }

    #[tool(description = "列出可見的長期記憶（全域 + 呼叫當下 chat/thread）。")]
    async fn memory_list(&self, Parameters(req): Parameters<MemoryListRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let thread_id = req.thread_id.as_deref().filter(|s| !s.is_empty());
        match self.store.list_memories(Some(chat_id), thread_id).await {
            Ok(rows) if rows.is_empty() => "目前沒有長期記憶。".to_string(),
            Ok(rows) => rows
                .iter()
                .map(|r| {
                    if r.is_global {
                        format!("#{}: [全域] {}", r.id, r.content)
                    } else {
                        format!("#{}: {}", r.id, r.content)
                    }
                })
                .collect::<Vec<_>>()
                .join("\n"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "更新一筆長期記憶的內容；只能改呼叫當下 chat/thread 自己的列，不能改全域或其他 thread，也不改 scope。"
    )]
    async fn memory_update(&self, Parameters(req): Parameters<MemoryUpdateRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let thread_id = req.thread_id.as_deref().filter(|s| !s.is_empty());
        match self
            .store
            .update_memory_scoped(req.memory_id, &req.content, Some(chat_id), thread_id, true)
            .await
        {
            Ok(row) => {
                let content = row.content.as_str();
                self.notify_memory_updated(
                    content,
                    row.chat_id.as_deref(),
                    row.message_thread_id.as_deref(),
                )
                .await;
                format!("已更新長期記憶 #{}：{content}", req.memory_id)
            }
            Err(MemoryUpdateError::Empty) => "錯誤：記憶內容不能是空的。".to_string(),
            Err(MemoryUpdateError::TooLong) => {
                format!("錯誤：單筆記憶最多 {MEMORY_MAX_CHARS} 字。")
            }
            Err(MemoryUpdateError::NotFound) => {
                format!("錯誤：找不到長期記憶 #{}。", req.memory_id)
            }
            Err(MemoryUpdateError::Db(err)) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "刪除一筆長期記憶；只能刪呼叫當下 chat/thread 自己的列，不能刪全域或其他 thread。"
    )]
    async fn memory_remove(&self, Parameters(req): Parameters<MemoryRemoveRequest>) -> String {
        let chat_id = req.chat_id.trim();
        if chat_id.is_empty() {
            return "錯誤：chat_id 不能是空的。".to_string();
        }
        let thread_id = req.thread_id.as_deref().filter(|s| !s.is_empty());
        match self
            .store
            .remove_memory(req.memory_id, Some(chat_id), thread_id, true)
            .await
        {
            Ok(true) => format!("已刪除長期記憶 #{}。", req.memory_id),
            Ok(false) => format!("錯誤：找不到長期記憶 #{}。", req.memory_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    fn is_main_chat(&self, chat_id: &str, thread_id: Option<&str>) -> bool {
        let group = self.group_id.to_string();
        match (self.home_thread_id, thread_id) {
            (Some(home), Some(tid)) if chat_id == group => tid == home.to_string(),
            (Some(_), _) if chat_id == group => false,
            _ => thread_id.is_none(),
        }
    }

    async fn notify_memory_added(
        &self,
        content: &str,
        memory_chat_id: Option<&str>,
        memory_thread_id: Option<&str>,
    ) {
        self.notify_memory_change("新增", content, memory_chat_id, memory_thread_id)
            .await;
    }

    async fn notify_memory_updated(
        &self,
        content: &str,
        memory_chat_id: Option<&str>,
        memory_thread_id: Option<&str>,
    ) {
        self.notify_memory_change("更新", content, memory_chat_id, memory_thread_id)
            .await;
    }

    async fn notify_memory_change(
        &self,
        verb: &str,
        content: &str,
        memory_chat_id: Option<&str>,
        memory_thread_id: Option<&str>,
    ) {
        let Some(registry) = &self.registry else {
            return;
        };
        let text = format!("{verb}長期記憶：{content}");
        for (chat_id, thread_id) in registry.keys().await {
            if !self.is_main_chat(&chat_id, thread_id.as_deref()) {
                continue;
            }
            let matches = match memory_chat_id {
                None => true,
                Some(mc) => chat_id == mc && thread_id.as_deref() == memory_thread_id,
            };
            if !matches {
                continue;
            }
            if let Some(slot) = registry.get(&chat_id, thread_id.as_deref()).await {
                let _ = slot.session.prompt(&text).await;
            }
        }
    }

    /// live 且 idle 時 silent prompt 並標 `brain_notified`；否則維持 pending。
    async fn try_notify_followup_result(&self, row: &FollowupRow, summary: &str) {
        let Some(registry) = &self.registry else {
            return;
        };
        let Some(slot) = registry
            .get(&row.chat_id, row.message_thread_id.as_deref())
            .await
        else {
            return;
        };
        let Ok(_guard) = slot.lock.try_lock() else {
            return;
        };
        let text = format!("[系統通知｜交辦完成結果] 勿向使用者重複播報過程。\n\n{summary}");
        if slot.session.prompt(&text).await.is_ok() {
            let _ = self.store.mark_followup_brain_notified(row.id).await;
        }
    }

    #[tool(
        description = "列出可以派工的專案。只有列在這裡的專案 agent 碰得到。要加新專案用 project_propose。"
    )]
    async fn project_list(&self) -> String {
        match self.store.list_projects().await {
            Ok(rows) if rows.is_empty() => {
                "還沒有註冊任何專案，所以現在沒辦法派工。可以用 project_propose 提議一個。"
                    .to_string()
            }
            Ok(rows) => rows
                .iter()
                .map(|r| {
                    let mode = if r.writable { "可寫" } else { "唯讀" };
                    format!("{} [{mode}] {}", r.name, r.description)
                        .trim_end()
                        .to_string()
                })
                .collect::<Vec<_>>()
                .join("\n"),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "提議註冊一個新專案，等使用者在聊天軟體上按確認。只能註冊成唯讀；不會直接生效。"
    )]
    async fn project_propose(&self, Parameters(req): Parameters<ProjectProposeRequest>) -> String {
        let name = req.name.trim();
        if name.is_empty() {
            return "錯誤：name 不能是空的。".to_string();
        }
        let reason = req.reason.trim();
        if reason.is_empty() {
            return "錯誤：要說明為什麼要加這個專案，使用者才知道自己在同意什麼。".to_string();
        }

        match self.store.find_project(name).await {
            Ok(Some(_)) => return format!("錯誤：已經有一個註冊過的專案叫 {name:?} 了。"),
            Ok(None) => {}
            Err(err) => return format!("錯誤：{err}"),
        }
        match self.store.has_pending_proposal(name).await {
            Ok(true) => return format!("{name:?} 已經有一則待確認的提議了，等使用者回覆。"),
            Ok(false) => {}
            Err(err) => return format!("錯誤：{err}"),
        }

        let resolved = match resolve_path(&req.path) {
            Ok(p) => p,
            Err(err) => return format!("錯誤：{err}"),
        };

        let description = req.description.as_deref().unwrap_or("");
        match self
            .store
            .add_proposal(name, &resolved, description, reason)
            .await
        {
            Ok(id) => format!(
                "已送出提議 #{id}：{name} → {resolved}（唯讀）。使用者確認之前不能派工到這個專案。"
            ),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "取得目前日期時間與所在時區（telebrain 設定的時區，不是 UTC）。使用者講相對時間（今天/明天/下週/幾分鐘後等）時，先呼叫這個換算成絕對時間再操作。"
    )]
    async fn datetime_now(&self) -> String {
        let Ok(tz) = self.timezone.parse::<Tz>() else {
            return format!("錯誤：設定的時區 {:?} 無法解析。", self.timezone);
        };
        let now = chrono::Utc::now().with_timezone(&tz);
        format!(
            "{}, {} in {}",
            now.format(DATETIME_FORMAT),
            now.format("%A"),
            self.timezone
        )
    }

    #[tool(
        description = "把一個日期時間字串從一個 IANA 時區轉換到另一個。日期時間格式須為 'YYYY-MM-DD HH:MM:SS'（例如 '2026-08-25 14:30:00'），時區須為合法 IANA 名稱（例如 'Asia/Taipei'、'America/New_York'）。"
    )]
    async fn datetime_convert(
        &self,
        Parameters(req): Parameters<DatetimeConvertRequest>,
    ) -> String {
        let Ok(from_tz) = req.from_zone.parse::<Tz>() else {
            return format!("錯誤：認不得的時區 {:?}。", req.from_zone);
        };
        let Ok(to_tz) = req.to_zone.parse::<Tz>() else {
            return format!("錯誤：認不得的時區 {:?}。", req.to_zone);
        };
        let naive = match chrono::NaiveDateTime::parse_from_str(
            req.date_time.trim(),
            DATETIME_FORMAT,
        ) {
            Ok(dt) => dt,
            Err(_) => {
                return format!(
                    "錯誤：日期時間格式不對：{:?}。必須是 'YYYY-MM-DD HH:MM:SS'，例如 {EXAMPLE_DATETIME:?}。",
                    req.date_time
                );
            }
        };
        let zoned = match naive.and_local_timezone(from_tz) {
            chrono::LocalResult::Single(dt) => dt,
            chrono::LocalResult::Ambiguous(dt, _) => dt,
            chrono::LocalResult::None => {
                return format!(
                    "錯誤：{:?} 在時區 {:?} 不存在（可能落在夏令時間跳點）。",
                    req.date_time, req.from_zone
                );
            }
        };
        let converted = zoned.with_timezone(&to_tz);
        format!(
            "{}, {} in {}",
            converted.format(DATETIME_FORMAT),
            converted.format("%A"),
            req.to_zone
        )
    }

    #[tool(
        description = "調整一個日期時間字串：加減天／小時／分鐘／月／年（皆可為負數）。日期時間格式須為 'YYYY-MM-DD HH:MM:SS'。月／年用日曆加法，先套用再套用天／小時／分鐘。"
    )]
    async fn datetime_add(&self, Parameters(req): Parameters<DatetimeAddRequest>) -> String {
        let naive = match chrono::NaiveDateTime::parse_from_str(
            req.date_time.trim(),
            DATETIME_FORMAT,
        ) {
            Ok(dt) => dt,
            Err(_) => {
                return format!(
                    "錯誤：日期時間格式不對：{:?}。必須是 'YYYY-MM-DD HH:MM:SS'，例如 {EXAMPLE_DATETIME:?}。",
                    req.date_time
                );
            }
        };

        let months_total = req.years.unwrap_or(0) * 12 + req.months.unwrap_or(0);
        let after_months = if months_total >= 0 {
            naive.checked_add_months(chrono::Months::new(months_total as u32))
        } else {
            naive.checked_sub_months(chrono::Months::new((-months_total) as u32))
        };
        let Some(after_months) = after_months else {
            return "錯誤：調整後的日期超出範圍。".to_string();
        };

        let delta = chrono::Duration::days(req.days.unwrap_or(0))
            + chrono::Duration::hours(req.hours.unwrap_or(0))
            + chrono::Duration::minutes(req.minutes.unwrap_or(0));
        let Some(result) = after_months.checked_add_signed(delta) else {
            return "錯誤：調整後的日期超出範圍。".to_string();
        };

        result.format(DATETIME_FORMAT).to_string()
    }

    #[tool(description = "讀取 inbox digest 的觸發時刻列表（與設定頁同一 SQLite 真相）。")]
    async fn inbox_schedule_get(&self) -> String {
        match crate::db::settings::load(self.store.pool()).await {
            Ok(crate::db::settings::LoadOutcome::Loaded(cfg)) => {
                format!("digest_times: {}", cfg.inbox.digest_times.join(", "))
            }
            Ok(crate::db::settings::LoadOutcome::Empty) => {
                let defaults = crate::config::InboxConfig::default().digest_times;
                format!(
                    "digest_times: {}（尚未存設定，為預設）",
                    defaults.join(", ")
                )
            }
            Ok(crate::db::settings::LoadOutcome::Invalid(msg)) => {
                format!("錯誤：設定無法讀取：{msg}")
            }
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "設定 inbox digest 觸發時刻列表（HH:MM），寫入 SQLite；後續排程立即採用。"
    )]
    async fn inbox_schedule_set(
        &self,
        Parameters(req): Parameters<InboxScheduleSetRequest>,
    ) -> String {
        let times = crate::config::InboxConfig::normalize_digest_times(req.times);
        for t in &times {
            if chrono::NaiveTime::parse_from_str(t.trim(), "%H:%M").is_err() {
                return format!("錯誤：時刻格式不對：{t:?}。必須是 HH:MM。");
            }
        }
        match crate::db::settings::load(self.store.pool()).await {
            Ok(crate::db::settings::LoadOutcome::Loaded(mut cfg)) => {
                cfg.inbox.digest_times = times.clone();
                match crate::db::settings::write_unchecked(self.store.pool(), &cfg).await {
                    Ok(()) => format!("已更新 digest_times: {}", times.join(", ")),
                    Err(err) => format!("錯誤：{err}"),
                }
            }
            Ok(crate::db::settings::LoadOutcome::Empty) => {
                "錯誤：尚無設定列；請先在設定頁完成首次儲存。".to_string()
            }
            Ok(crate::db::settings::LoadOutcome::Invalid(msg)) => {
                format!("錯誤：設定無法讀取：{msg}")
            }
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "讀取指定 chat／thread／period 的 inbox digest summary（Markdown 正文）。找不到會清楚說明。不會自動加進目前對話。"
    )]
    async fn inbox_summary_get(
        &self,
        Parameters(req): Parameters<InboxSummaryGetRequest>,
    ) -> String {
        let inbox_root = crate::inbox::runtime::inbox_root(&self.data_dir);
        match crate::inbox::summary::read_summary(
            inbox_root,
            req.chat_id,
            req.thread_id.as_deref(),
            &req.period_id,
        ) {
            Ok(body) => body,
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "立即執行一次 inbox digest，走與排程相同的分析／summary／確認清單管線，不受 digest_times 是否到期約束。視窗為「上次成功結束→現在」；成功才推進 last_digest_end。用於測試或不想等排程時刻。"
    )]
    async fn inbox_digest_run(&self) -> String {
        match &self.digest_runner {
            Some(runner) => runner.run_now().await,
            None => "錯誤：inbox digest 執行器未就緒。".to_string(),
        }
    }

    #[tool(
        description = "為 Inbox 主動建議提議新回覆草稿或標記已回答的問題。advice_id 為建議編號；reply_draft 可選；answers 可選（列表，每項包含從 0 起算的問題序號 index 與回答 answer）。兩者至少需提供一項。"
    )]
    pub async fn inbox_advice_propose(
        &self,
        Parameters(req): Parameters<InboxAdviceProposeRequest>,
    ) -> String {
        let has_draft = req
            .reply_draft
            .as_ref()
            .map(|s| !s.trim().is_empty())
            .unwrap_or(false);
        let has_answers = req.answers.as_ref().map(|a| !a.is_empty()).unwrap_or(false);
        if !has_draft && !has_answers {
            return "錯誤：至少需提供 reply_draft 或 answers 其中一項。".to_string();
        }

        let batch =
            match crate::inbox::advice_store::get_batch(self.store.pool(), req.advice_id).await {
                Ok(Some(b)) => b,
                Ok(None) => return format!("錯誤：找不到建議 #{}。", req.advice_id),
                Err(err) => return format!("錯誤：{err}"),
            };

        if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent {
            return format!(
                "錯誤：建議 #{} 狀態非 sent（目前為 {}）。",
                req.advice_id,
                batch.status.as_str()
            );
        }

        let mut updated_answers_json = batch.answers_json.clone();
        if let Some(answers) = &req.answers {
            let questions: Vec<String> = if let Some(res_json) = &batch.result_json {
                if let Ok(res) =
                    serde_json::from_str::<crate::inbox::advice::AdviceAnalysisResult>(res_json)
                {
                    res.questions
                } else if let Ok(val) = serde_json::from_str::<serde_json::Value>(res_json) {
                    val.get("questions")
                        .and_then(|q| q.as_array())
                        .map(|arr| {
                            arr.iter()
                                .filter_map(|v| v.as_str().map(str::to_string))
                                .collect()
                        })
                        .unwrap_or_default()
                } else {
                    Vec::new()
                }
            } else {
                Vec::new()
            };

            for qa in answers {
                if qa.index >= questions.len() {
                    return format!(
                        "錯誤：無效的問題序號 {}（建議 #{} 共有 {} 道待釐清問題）。",
                        qa.index,
                        req.advice_id,
                        questions.len()
                    );
                }
            }

            let mut map: std::collections::BTreeMap<String, String> = updated_answers_json
                .as_deref()
                .and_then(|s| serde_json::from_str(s).ok())
                .unwrap_or_default();
            for qa in answers {
                map.insert(qa.index.to_string(), qa.answer.clone());
            }
            updated_answers_json = Some(serde_json::to_string(&map).unwrap_or_default());
        }

        let mut updated_proposal_json = batch.proposal_json.clone();
        if let Some(draft) = req
            .reply_draft
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            let proposal = serde_json::json!({
                "reply_draft": draft,
                "created_at": chrono::Utc::now().to_rfc3339(),
            });
            updated_proposal_json = Some(serde_json::to_string(&proposal).unwrap_or_default());
        }

        match sqlx::query(
            "UPDATE inbox_advice_batches \
             SET proposal_json = ?, answers_json = ?, updated_at = datetime('now') \
             WHERE id = ?",
        )
        .bind(updated_proposal_json)
        .bind(updated_answers_json)
        .bind(req.advice_id)
        .execute(self.store.pool())
        .await
        {
            Ok(_) => format!("已為建議 #{} 記錄草稿提議與已回答問題。", req.advice_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "採用 Inbox 主動建議的大腦草稿提議，將提議中的回覆草稿寫入建議並清除待處理提議。"
    )]
    pub async fn inbox_advice_adopt_draft(
        &self,
        Parameters(req): Parameters<InboxAdviceAdoptDraftRequest>,
    ) -> String {
        let batch =
            match crate::inbox::advice_store::get_batch(self.store.pool(), req.advice_id).await {
                Ok(Some(b)) => b,
                Ok(None) => return format!("錯誤：找不到建議 #{}。", req.advice_id),
                Err(err) => return format!("錯誤：{err}"),
            };

        if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent {
            return format!(
                "錯誤：建議 #{} 狀態非 sent（目前為 {}）。",
                req.advice_id,
                batch.status.as_str()
            );
        }

        let Some(prop_json) = &batch.proposal_json else {
            return format!("錯誤：建議 #{} 無待處理的草稿提議。", req.advice_id);
        };

        let Ok(val) = serde_json::from_str::<serde_json::Value>(prop_json) else {
            return format!("錯誤：建議 #{} 的提議格式無效。", req.advice_id);
        };

        let Some(new_draft) = val.get("reply_draft").and_then(|v| v.as_str()) else {
            return format!("錯誤：建議 #{} 的提議無 reply_draft。", req.advice_id);
        };

        let mut res_val: serde_json::Value = batch
            .result_json
            .as_deref()
            .and_then(|s| serde_json::from_str(s).ok())
            .unwrap_or_else(|| serde_json::json!({}));
        res_val["reply_draft"] = serde_json::json!(new_draft);
        let updated_result_json = serde_json::to_string(&res_val).unwrap_or_default();

        match sqlx::query(
            "UPDATE inbox_advice_batches \
             SET result_json = ?, proposal_json = NULL, updated_at = datetime('now') \
             WHERE id = ?",
        )
        .bind(updated_result_json)
        .bind(req.advice_id)
        .execute(self.store.pool())
        .await
        {
            Ok(_) => format!("已採用建議 #{} 的新草稿。", req.advice_id),
            Err(err) => format!("錯誤：{err}"),
        }
    }

    #[tool(
        description = "略過收件匣中的主動建議。僅在使用者明確要求略過、不處理或不用記待辦時呼叫。"
    )]
    pub async fn inbox_advice_dismiss(
        &self,
        Parameters(req): Parameters<InboxAdviceDismissRequest>,
    ) -> String {
        match crate::inbox::advice_store::dismiss_advice(self.store.pool(), req.advice_id).await {
            Ok(crate::inbox::advice_store::AdviceActionResult::Ok) => {
                format!(
                    "已略過建議 #{}，可在收件匣的「已略過」還原。",
                    req.advice_id
                )
            }
            Ok(crate::inbox::advice_store::AdviceActionResult::NotFound) => {
                format!("錯誤：找不到建議 #{}。", req.advice_id)
            }
            Ok(crate::inbox::advice_store::AdviceActionResult::InvalidState) => {
                format!("錯誤：建議 #{} 目前無法略過。", req.advice_id)
            }
            Err(err) => format!("錯誤：{err}"),
        }
    }

    // ------------------------------------------------------------------

    /// 空白或省略的類型名稱不指定類型。
    async fn optional_todo_type(&self, name: Option<&str>) -> Result<Option<i64>, String> {
        match name.map(str::trim).filter(|name| !name.is_empty()) {
            None => Ok(None),
            Some(name) => self.resolve_todo_type(name).await.map(Some),
        }
    }

    /// 類型名稱必須在 trim 後完全符合已設定的名稱。
    async fn resolve_todo_type(&self, name: &str) -> Result<i64, String> {
        let name = name.trim();
        let types = self
            .store
            .list_todo_types()
            .await
            .map_err(|err| format!("錯誤：{err}"))?;
        if let Some(todo_type) = types.iter().find(|todo_type| todo_type.name == name) {
            return Ok(todo_type.id);
        }
        if types.is_empty() {
            return Err(format!("錯誤：沒有類型「{name}」。目前沒有設定任何類型。"));
        }
        let names = types
            .iter()
            .map(|todo_type| todo_type.name.as_str())
            .collect::<Vec<_>>()
            .join("、");
        Err(format!("錯誤：沒有類型「{name}」。目前有：{names}。"))
    }

    /// advice_id 優先於 chat。兩者都沒有時來源留空。聊天來源不含 message_id。
    async fn todo_source(
        &self,
        req: &MytodoAddRequest,
    ) -> Result<(Option<String>, Option<String>), String> {
        if let Some(advice_id) = req.advice_id {
            let exists = self
                .advice_exists(advice_id)
                .await
                .map_err(|err| format!("錯誤：{err}"))?;
            if !exists {
                return Err(format!("錯誤：找不到建議 #{advice_id}。"));
            }
            let source = serde_json::json!({ "advice_id": advice_id }).to_string();
            return Ok((Some("inbox_advice".into()), Some(source)));
        }
        let Some(chat_id) = req
            .chat_id
            .as_deref()
            .map(str::trim)
            .filter(|id| !id.is_empty())
        else {
            return Ok((None, None));
        };
        let chat_value = match chat_id.parse::<i64>() {
            Ok(id) => serde_json::json!(id),
            Err(_) => serde_json::json!(chat_id),
        };
        let thread_id = req
            .thread_id
            .as_deref()
            .map(str::trim)
            .filter(|id| !id.is_empty());
        let source = serde_json::json!({
            "chat_id": chat_value,
            "thread_id": thread_id,
        })
        .to_string();
        Ok((Some("chat".into()), Some(source)))
    }

    async fn advice_exists(&self, advice_id: i64) -> sqlx::Result<bool> {
        let found: Option<i64> =
            sqlx::query_scalar("SELECT id FROM inbox_advice_batches WHERE id = ?")
                .bind(advice_id)
                .fetch_optional(self.store.pool())
                .await?;
        Ok(found.is_some())
    }

    async fn resolve_todo_connector(
        &self,
        type_id: Option<i64>,
    ) -> Option<crate::db::todo_sync::ConnectorRecord> {
        let connectors = self.store.list_connectors().await.ok()?;
        let settings = self.store.sync_settings().await.ok()?;
        let connector_id = match type_id {
            Some(tid) => {
                let types = self.store.list_todo_types().await.ok()?;
                types
                    .into_iter()
                    .find(|t| t.id == tid)
                    .and_then(|t| t.connector_id)
            }
            None => settings.default_connector_id,
        }?;
        connectors.into_iter().find(|c| c.id == connector_id)
    }

    async fn todo_confirmation_card(
        &self,
        action: TodoCardAction,
        row: &crate::db::userdata::TodoRow,
    ) -> String {
        let mut lines = Vec::new();

        lines.push(format!(
            "{} 已{}待辦 #{}",
            action.icon(),
            action.label(),
            row.id
        ));
        lines.push(escape_rich_markdown(row.display_title()));

        let status_label = match row.status.as_str() {
            "open" => "未開始",
            "doing" => "進行中",
            "done" => "已完成",
            "cancelled" => "已取消",
            other => other,
        };
        let mut segments = vec![format!("狀態：{status_label}")];
        if let Some(name) = row
            .type_name
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            segments.push(format!("類型：{name}"));
        }
        if let Some(start) = row
            .start_at
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            segments.push(format!("開始：{start}"));
        }
        if let Some(due) = row
            .due_at
            .as_deref()
            .map(str::trim)
            .filter(|s| !s.is_empty())
        {
            segments.push(format!("期限：{due}"));
        }
        lines.push(segments.join("｜"));

        if let Some(connector) = self.resolve_todo_connector(row.type_id).await {
            let stored_params: std::collections::HashMap<String, String> = row
                .params
                .as_deref()
                .and_then(|raw| serde_json::from_str::<serde_json::Value>(raw).ok())
                .and_then(|v| v.as_object().cloned())
                .map(|map| {
                    map.into_iter()
                        .filter_map(|(k, v)| v.as_str().map(|s| (k, s.to_string())))
                        .collect()
                })
                .unwrap_or_default();

            let mut param_pairs = Vec::new();
            let mut missing_labels = Vec::new();

            for param in &connector.params {
                if let Some(val) = stored_params
                    .get(&param.name)
                    .map(String::as_str)
                    .map(str::trim)
                    .filter(|s| !s.is_empty())
                {
                    param_pairs.push(format!("{} {}", param.label, escape_rich_markdown(val)));
                }
                if param.required {
                    let resolved = crate::todo_sync::resolve_param_value(
                        stored_params.get(&param.name).map(String::as_str),
                        param.default.as_deref(),
                    );
                    if resolved.is_empty() {
                        missing_labels.push(param.label.as_str());
                    }
                }
            }

            if !param_pairs.is_empty() {
                lines.push(format!("參數：{}", param_pairs.join("、")));
            }
            if !missing_labels.is_empty() {
                lines.push(format!(
                    "⚠️ 缺少參數：{}（補上後才會同步）",
                    missing_labels.join("、")
                ));
            }
        }

        lines.push("【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。".to_string());
        lines.join("\n")
    }

    async fn set_todo(&self, todo_id: i64, status: &str, action: TodoCardAction) -> String {
        let clock = TodoClock {
            timezone: self.timezone.clone(),
            now: chrono::Utc::now(),
        };
        match self.store.set_todo_status(todo_id, status, &clock).await {
            Ok(true) => match self.store.get_todo(todo_id).await {
                Ok(Some(row)) => self.todo_confirmation_card(action, &row).await,
                _ => format!("待辦 #{todo_id} 已{}。", action.label()),
            },
            Ok(false) => match self.store.todo_exists(todo_id).await {
                Ok(true) => format!("待辦 #{todo_id} 本來就是這個狀態，沒有改動。"),
                _ => format!("錯誤：找不到待辦 #{todo_id}。"),
            },
            Err(err) => todo_write_message(err),
        }
    }

    async fn resolve_project(&self, name: &str) -> Result<crate::db::userdata::ProjectRef, String> {
        if name.is_empty() {
            return Err("錯誤：要指定 project。先用 project_list 看有哪些。".to_string());
        }
        match self.store.find_project(name).await {
            Ok(Some(row)) => Ok(row),
            Ok(None) => {
                let available: Vec<String> = self
                    .store
                    .list_projects()
                    .await
                    .unwrap_or_default()
                    .into_iter()
                    .map(|r| r.name)
                    .collect();
                let shown = if available.is_empty() {
                    "（一個都沒有）".to_string()
                } else {
                    format!("{available:?}")
                };
                Err(format!(
                    "錯誤：沒有註冊過的專案叫 {name:?}。有的是：{shown}"
                ))
            }
            Err(err) => Err(format!("錯誤：{err}")),
        }
    }

    fn check_agent(&self, agent: Option<&str>) -> Option<String> {
        match agent {
            None => None,
            Some(a) if self.agents.iter().any(|x| x == a) => None,
            Some(a) => Some(format!(
                "錯誤：沒有 {a:?} 這個 agent。可用的是：{:?}",
                self.agents
            )),
        }
    }
}

#[tool_handler(router = self.tool_router)]
impl ServerHandler for Tools {
    fn get_info(&self) -> ServerInfo {
        ServerInfo::new(ServerCapabilities::builder().enable_tools().build())
    }
}

const SCHEDULE_PROMPT_LIST_LIMIT: usize = 60;
const SCHEDULE_ERROR_LIST_LIMIT: usize = 80;

/// 排程清單裡的上次失敗原因：只留第一行並截短。
fn last_error_preview(error: &str) -> String {
    let first = error.lines().next().unwrap_or("").trim();
    let mut preview: String = first.chars().take(SCHEDULE_ERROR_LIST_LIMIT).collect();
    if first.chars().count() > SCHEDULE_ERROR_LIST_LIMIT {
        preview.push('…');
    }
    preview
}

fn schedule_line(row: &crate::db::store::ScheduleRow, truncate: bool) -> String {
    let state = if row.status != "active" {
        format!(" [{}]", row.status)
    } else if row.paused_at.is_some() {
        " [paused]".to_string()
    } else {
        String::new()
    };
    let last_run = match (&row.last_run_at, &row.last_result) {
        (Some(at), Some(result)) => match row.last_error.as_deref().filter(|e| !e.is_empty()) {
            Some(error) => format!(" · 上次 {at} UTC {result}（{}）", last_error_preview(error)),
            None => format!(" · 上次 {at} UTC {result}"),
        },
        _ => String::new(),
    };
    let next = row.next_run.as_deref().unwrap_or("未排定");
    let recur = if row.is_recurring { "cron" } else { "once" };
    let mut dest = format!("chat={}", row.chat_id);
    if let Some(mtid) = &row.message_thread_id
        && !mtid.is_empty()
    {
        dest.push_str(&format!(" thread={mtid}"));
    }
    let mut agent_bits = String::new();
    if row.kind == "agent" {
        agent_bits = format!(" agent={}", row.agent_type.as_deref().unwrap_or(""));
        if let Some(model) = &row.agent_model {
            agent_bits.push_str(&format!(" model={model}"));
        }
        if let Some(pid) = row.project_id {
            agent_bits.push_str(&format!(" project_id={pid}"));
        }
    }
    let mut prompt = row.prompt.clone();
    if truncate && prompt.chars().count() > SCHEDULE_PROMPT_LIST_LIMIT {
        prompt = prompt
            .chars()
            .take(SCHEDULE_PROMPT_LIST_LIMIT)
            .collect::<String>()
            + "…";
    }
    format!(
        "#{}{state} [{}] {} {} ({recur}:{}) → 下次 {next} UTC{last_run} · {dest}{agent_bits} · prompt={prompt}",
        row.id, row.sphere, row.kind, row.title, row.cron
    )
}

fn followup_line(row: &FollowupRow, truncate: bool) -> String {
    let state = if row.status == "active" {
        String::new()
    } else {
        format!(" [{}]", row.status)
    };
    let dest = match &row.message_thread_id {
        Some(t) if !t.is_empty() => format!("chat={} thread={}", row.chat_id, t),
        _ => format!("chat={}", row.chat_id),
    };
    let model = row
        .agent_model
        .as_deref()
        .map(|m| format!("/{m}"))
        .unwrap_or_default();
    let mut prompt = row.prompt.clone();
    if truncate && prompt.chars().count() > SCHEDULE_PROMPT_LIST_LIMIT {
        prompt = prompt
            .chars()
            .take(SCHEDULE_PROMPT_LIST_LIMIT)
            .collect::<String>()
            + "…";
    }
    let summary = row
        .result_summary
        .as_deref()
        .map(|s| format!(" · result={s}"))
        .unwrap_or_default();
    format!(
        "#{}{state} {} → 下次 {} UTC · every {}s · attempt {} · {} · agent={}{} · prompt={}{}",
        row.id,
        row.title,
        row.next_run,
        row.interval_seconds,
        row.attempt_count,
        dest,
        row.agent_type,
        model,
        prompt,
        summary
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;
    use chrono::TimeZone;

    #[test]
    fn 數字型_chat_id_與_thread_id_可正常反序列化() {
        let req: SendMessageRequest = serde_json::from_value(serde_json::json!({
            "chat_id": -1002809753968i64,
            "thread_id": 20,
            "text": "done"
        }))
        .unwrap();
        assert_eq!(req.chat_id, "-1002809753968");
        assert_eq!(req.thread_id.as_deref(), Some("20"));

        let req: SendMessageRequest = serde_json::from_value(serde_json::json!({
            "chat_id": "-1002809753968",
            "thread_id": "20",
            "text": "done"
        }))
        .unwrap();
        assert_eq!(req.chat_id, "-1002809753968");
        assert_eq!(req.thread_id.as_deref(), Some("20"));

        let req: SendMessageRequest = serde_json::from_value(serde_json::json!({
            "chat_id": -100,
            "text": "done"
        }))
        .unwrap();
        assert_eq!(req.thread_id, None);
    }

    async fn tools() -> Tools {
        tools_with_pool().await.0
    }

    async fn tools_with_pool() -> (Tools, sqlx::sqlite::SqlitePool) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-tools-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Store::connect(dir.join("t.db")).await.unwrap();
        let pool = store.pool().clone();
        let tools = Tools::new(
            Arc::new(UserDataStore::new(pool.clone())),
            vec!["claude-code".to_string()],
            "Asia/Taipei".to_string(),
            Arc::new(ReplyRelay::new()),
            None,
            -100,
            None,
            None,
            dir,
            None,
        );
        (tools, pool)
    }

    #[tokio::test]
    async fn heartbeat_工具端到端_add_list_remove() {
        let file = std::env::temp_dir()
            .join(format!("hb-tools-{}", uuid::Uuid::new_v4()))
            .join("HEARTBEAT.md");
        std::fs::create_dir_all(file.parent().unwrap()).unwrap();
        let t = tools().await.with_heartbeat_file(file.clone());

        assert!(t.heartbeat_list().await.contains("空"));
        assert!(!file.exists());

        let r = t
            .heartbeat_add(Parameters(HeartbeatAddRequest {
                text: " watch deploys ".into(),
            }))
            .await;
        assert!(r.contains("已加入"), "{r}");
        let r = t
            .heartbeat_add(Parameters(HeartbeatAddRequest {
                text: "watch deploys".into(),
            }))
            .await;
        assert!(r.contains("已有"), "{r}");
        assert_eq!(
            std::fs::read_to_string(&file).unwrap(),
            "# Heartbeat\n- watch deploys\n"
        );
        assert_eq!(t.heartbeat_list().await, "1. watch deploys");

        let r = t
            .heartbeat_remove(Parameters(HeartbeatRemoveRequest { item: "9".into() }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
        let r = t
            .heartbeat_remove(Parameters(HeartbeatRemoveRequest { item: "1".into() }))
            .await;
        assert!(r.contains("watch deploys"), "{r}");
        assert!(t.heartbeat_list().await.contains("空"));
    }

    #[tokio::test]
    async fn heartbeat_工具未設定路徑時回錯誤() {
        let t = tools().await;
        assert!(t.heartbeat_list().await.starts_with("錯誤"));
        let r = t
            .heartbeat_add(Parameters(HeartbeatAddRequest { text: "x".into() }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
        let r = t
            .heartbeat_remove(Parameters(HeartbeatRemoveRequest { item: "1".into() }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
    }

    #[test]
    fn permission_titles_涵蓋_heartbeat_工具() {
        assert!(
            permission_titles("telebrain", "heartbeat_add")
                .contains(&"mcp__telebrain__heartbeat_add".to_string())
        );
        for name in ["heartbeat_list", "heartbeat_add", "heartbeat_remove"] {
            assert!(TOOL_NAMES.contains(&name));
        }
    }

    async fn seed_schedule(t: &Tools, cron: &str, is_recurring: bool, next_run: &str) -> i64 {
        t.store
            .add_schedule(
                "每日",
                "static",
                "起床",
                cron,
                is_recurring,
                next_run,
                "-100",
                None,
                "personal",
                None,
                None,
                None,
                None,
            )
            .await
            .unwrap()
    }

    #[test]
    fn 排程暫停與恢復工具在工具名單內() {
        assert!(TOOL_NAMES.contains(&"schedule_pause"));
        assert!(TOOL_NAMES.contains(&"schedule_resume"));
        assert_eq!(TOOL_NAMES.len(), 40);
        assert!(
            permission_titles("telebrain", "schedule_pause")
                .contains(&"mcp__telebrain__schedule_pause".to_string())
        );
    }

    #[tokio::test]
    async fn schedule_暫停與恢復並顯示在清單與詳情() {
        let t = tools().await;
        let id = seed_schedule(&t, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        let req = || Parameters(ScheduleIdRequest { schedule_id: id });

        let reply = t.schedule_pause(req()).await;
        assert!(reply.contains("已暫停"), "{reply}");
        assert!(t.schedule_list().await.contains("[paused]"));
        assert!(t.schedule_get(req()).await.contains("[paused]"));
        assert!(t.schedule_pause(req()).await.contains("本來就是暫停"));

        let reply = t.schedule_resume(req()).await;
        assert!(reply.contains("已恢復"), "{reply}");
        let row = t.store.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.paused_at, None);
        assert!(
            crate::schedules::parse_sqlite(row.next_run.as_deref().unwrap()).unwrap()
                > chrono::Utc::now()
        );
        assert!(!t.schedule_list().await.contains("[paused]"));
        assert!(t.schedule_resume(req()).await.contains("沒有暫停"));
    }

    #[tokio::test]
    async fn schedule_恢復一次性過期與已結束與不存在() {
        let t = tools().await;
        let once = seed_schedule(&t, "2020-01-01 09:00", false, "2020-01-01 01:00:00").await;
        t.schedule_pause(Parameters(ScheduleIdRequest { schedule_id: once }))
            .await;
        let reply = t
            .schedule_resume(Parameters(ScheduleIdRequest { schedule_id: once }))
            .await;
        assert!(reply.starts_with("錯誤："), "{reply}");
        assert!(
            reply.contains("這個一次性排程的時間已過，請先修改時間"),
            "{reply}"
        );
        assert!(
            t.store
                .get_schedule(once)
                .await
                .unwrap()
                .unwrap()
                .paused_at
                .is_some()
        );

        let done = seed_schedule(&t, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        t.schedule_remove(Parameters(ScheduleIdRequest { schedule_id: done }))
            .await;
        for reply in [
            t.schedule_pause(Parameters(ScheduleIdRequest { schedule_id: done }))
                .await,
            t.schedule_resume(Parameters(ScheduleIdRequest { schedule_id: done }))
                .await,
        ] {
            assert!(
                reply.starts_with("錯誤：") && reply.contains("已結束"),
                "{reply}"
            );
        }
        let missing = t
            .schedule_pause(Parameters(ScheduleIdRequest { schedule_id: 9999 }))
            .await;
        assert!(missing.contains("找不到"), "{missing}");
    }

    #[tokio::test]
    async fn schedule_remove_仍標成已結束而不刪除() {
        let t = tools().await;
        let id = seed_schedule(&t, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        let reply = t
            .schedule_remove(Parameters(ScheduleIdRequest { schedule_id: id }))
            .await;
        assert!(reply.contains("已取消"), "{reply}");
        let row = t.store.get_schedule(id).await.unwrap().expect("列仍在");
        assert_eq!(row.status, "done");
        assert!(t.schedule_list().await.contains("[done]"));
    }

    #[tokio::test]
    async fn schedule_清單與詳情顯示上次執行狀態() {
        let (t, pool) = tools_with_pool().await;
        let id = seed_schedule(&t, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        let plain = seed_schedule(&t, "0 8 * * *", true, "2026-11-08 23:30:00").await;
        sqlx::query("UPDATE schedules SET last_run_at = '2026-11-08 07:00:00', last_result = 'failed', last_error = 'boom' WHERE id = ?")
            .bind(id)
            .execute(&pool)
            .await
            .unwrap();
        let list = t.schedule_list().await;
        let line = list
            .lines()
            .find(|l| l.starts_with(&format!("#{id} ")))
            .unwrap();
        assert!(
            line.contains("上次 2026-11-08 07:00:00 UTC failed（boom）"),
            "{line}"
        );
        let plain_line = list
            .lines()
            .find(|l| l.starts_with(&format!("#{plain} ")))
            .unwrap();
        assert!(!plain_line.contains("上次"), "{plain_line}");
        let detail = t
            .schedule_get(Parameters(ScheduleIdRequest { schedule_id: id }))
            .await;
        assert!(
            detail.contains("上次 2026-11-08 07:00:00 UTC failed（boom）"),
            "{detail}"
        );
    }

    #[tokio::test]
    async fn schedule_execute_未接_scheduler_時回錯誤() {
        let t = tools().await;
        let reply = t
            .schedule_execute(Parameters(ScheduleIdRequest { schedule_id: 1 }))
            .await;
        assert!(reply.contains("未就緒"), "{reply}");
    }

    #[tokio::test]
    async fn permission_titles_涵蓋_schedule_execute() {
        let titles = permission_titles("telebrain", "schedule_execute");
        assert!(titles.iter().any(|t| t.contains("schedule_execute")));
    }

    #[tokio::test]
    async fn inbox_digest_run_未接_runner_時回錯誤() {
        let t = tools().await;
        let reply = t.inbox_digest_run().await;
        assert!(reply.contains("未就緒"), "{reply}");
    }

    #[tokio::test]
    async fn permission_titles_涵蓋_inbox_digest_run() {
        let titles = permission_titles("telebrain", "inbox_digest_run");
        assert!(titles.iter().any(|t| t.contains("inbox_digest_run")));
    }

    #[tokio::test]
    async fn schedule_execute_active_成功且不改狀態() {
        use crate::chat::{ChatAdapter, ChatError, IncomingMessage, MessageFormat};
        use crate::config::SchedulerConfig;
        use crate::scheduler::{Scheduler, SchedulerOptions};
        use async_trait::async_trait;
        use futures::stream::BoxStream;

        struct FakeChat;
        #[async_trait]
        impl ChatAdapter for FakeChat {
            fn max_message_length(&self) -> usize {
                4096
            }
            async fn start(&self) -> Result<(), ChatError> {
                Ok(())
            }
            async fn stop(&self) -> Result<(), ChatError> {
                Ok(())
            }
            async fn preflight(&self, _: &str) -> Result<(), ChatError> {
                Ok(())
            }
            fn listen(&self) -> BoxStream<'static, IncomingMessage> {
                Box::pin(futures::stream::empty())
            }
            async fn send(
                &self,
                _: &str,
                _: &str,
                _: Option<&str>,
                _: Option<&str>,
                _: MessageFormat,
            ) -> Result<String, ChatError> {
                Ok("1".into())
            }
            async fn edit(
                &self,
                _: &str,
                _: &str,
                _: &str,
                _: MessageFormat,
            ) -> Result<(), ChatError> {
                Ok(())
            }
            async fn delete_message(&self, _: &str, _: &str) -> Result<(), ChatError> {
                Ok(())
            }
            async fn send_file(
                &self,
                _: &str,
                _: &str,
                _: Option<&str>,
                _: Option<&str>,
            ) -> Result<String, ChatError> {
                Ok("2".into())
            }
            async fn open_thread(&self, _: &str, _: &str) -> Result<String, ChatError> {
                Ok("t".into())
            }
            async fn close_thread(&self, _: &str, _: &str) -> Result<(), ChatError> {
                Ok(())
            }
            async fn ask(
                &self,
                _: &str,
                _: &str,
                _: &[crate::chat::Choice],
                _: Option<&str>,
                _: f64,
            ) -> Result<Option<String>, ChatError> {
                Ok(None)
            }
        }

        let dir =
            std::env::temp_dir().join(format!("telebrain-tools-exec-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Arc::new(Store::connect(dir.join("t.db")).await.unwrap());
        let sid: i64 = sqlx::query_scalar(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, \
             chat_id, sphere) VALUES ('提醒', 'static', 'hi', '0 9 * * *', 1, '2026-08-10 01:00:00', \
             'active', '-100', 'personal') RETURNING id",
        )
        .fetch_one(store.pool())
        .await
        .unwrap();

        let scheduler = Arc::new(Scheduler::new(SchedulerOptions {
            store: store.clone(),
            chat: Arc::new(FakeChat),
            config: SchedulerConfig {
                poll_interval_seconds: 30,
                max_lateness_minutes: 30,
                timezone: "Asia/Taipei".into(),
            },
            mcp: crate::agents::base::McpServerRef {
                name: "telebrain".into(),
                url: "http://127.0.0.1:9/mcp".into(),
                token: "t".into(),
            },
            self_repo: dir.clone(),
            session_backend_builder: crate::brain::default_acp_session_backend_builder(),
        }));

        let t = Tools::new(
            Arc::new(UserDataStore::new(store.pool().clone())),
            vec!["claude-code".into()],
            "Asia/Taipei".into(),
            Arc::new(ReplyRelay::new()),
            None,
            -100,
            None,
            Some(scheduler),
            dir.clone(),
            None,
        );
        let reply = t
            .schedule_execute(Parameters(ScheduleIdRequest { schedule_id: sid }))
            .await;
        assert!(reply.contains("已執行"), "{reply}");
        let row = store.get_schedule(sid).await.unwrap().unwrap();
        assert_eq!(row.status, "active");
        assert_eq!(row.next_run.as_deref(), Some("2026-08-10 01:00:00"));

        let bad = t
            .schedule_execute(Parameters(ScheduleIdRequest { schedule_id: 99999 }))
            .await;
        assert!(bad.contains("找不到"), "{bad}");
    }

    #[tokio::test]
    async fn memory_add_list_remove_流程() {
        let t = tools().await;
        let added = t
            .memory_add(Parameters(MemoryAddRequest {
                content: "回覆要短".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(added.contains("已新增長期記憶"), "{added}");
        let listed = t
            .memory_list(Parameters(MemoryListRequest {
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(listed.contains("回覆要短"), "{listed}");
        assert!(!listed.contains("[全域]"), "{listed}");
        let id: i64 = added
            .split('#')
            .nth(1)
            .and_then(|s| s.split('：').next())
            .and_then(|s| s.parse().ok())
            .unwrap();
        let removed = t
            .memory_remove(Parameters(MemoryRemoveRequest {
                memory_id: id,
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(removed.contains("已刪除"), "{removed}");
        assert_eq!(
            t.memory_list(Parameters(MemoryListRequest {
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await,
            "目前沒有長期記憶。"
        );
    }

    #[tokio::test]
    async fn memory_remove_不能刪全域或其他_thread() {
        let t = tools().await;
        let g = t.store.add_memory("全域", None, None).await.unwrap();
        let other = t
            .store
            .add_memory("其他", Some("c1"), Some("t2"))
            .await
            .unwrap();
        let own = t
            .memory_add(Parameters(MemoryAddRequest {
                content: "自己".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(own.contains("已新增"), "{own}");

        let bad_g = t
            .memory_remove(Parameters(MemoryRemoveRequest {
                memory_id: g,
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_g.contains("找不到"), "{bad_g}");
        assert!(
            t.store
                .list_memories(None, None)
                .await
                .unwrap()
                .iter()
                .any(|r| r.id == g)
        );

        let bad_o = t
            .memory_remove(Parameters(MemoryRemoveRequest {
                memory_id: other,
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_o.contains("找不到"), "{bad_o}");
    }

    #[tokio::test]
    async fn memory_update_成功改自己的列且拒絕全域他thread空過長() {
        let t = tools().await;
        let g = t.store.add_memory("全域", None, None).await.unwrap();
        let other = t
            .store
            .add_memory("其他", Some("c1"), Some("t2"))
            .await
            .unwrap();
        let own = t
            .store
            .add_memory("自己", Some("c1"), Some("t1"))
            .await
            .unwrap();

        let ok = t
            .memory_update(Parameters(MemoryUpdateRequest {
                memory_id: own,
                content: "回覆要更短".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(ok.contains("已更新長期記憶"), "{ok}");
        assert!(ok.contains("回覆要更短"), "{ok}");
        let listed = t
            .memory_list(Parameters(MemoryListRequest {
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(listed.contains("回覆要更短"), "{listed}");
        assert!(!listed.contains("自己"), "{listed}");

        let bad_g = t
            .memory_update(Parameters(MemoryUpdateRequest {
                memory_id: g,
                content: "改全域".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_g.contains("找不到"), "{bad_g}");

        let bad_o = t
            .memory_update(Parameters(MemoryUpdateRequest {
                memory_id: other,
                content: "改他thread".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_o.contains("找不到"), "{bad_o}");

        let bad_empty = t
            .memory_update(Parameters(MemoryUpdateRequest {
                memory_id: own,
                content: "   ".into(),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_empty.contains("不能是空的"), "{bad_empty}");

        let bad_long = t
            .memory_update(Parameters(MemoryUpdateRequest {
                memory_id: own,
                content: "x".repeat(MEMORY_MAX_CHARS + 1),
                chat_id: "c1".into(),
                thread_id: Some("t1".into()),
            }))
            .await;
        assert!(bad_long.contains("最多"), "{bad_long}");

        let still = t.store.list_memories(Some("c1"), Some("t1")).await.unwrap();
        assert_eq!(
            still.iter().find(|r| r.id == own).unwrap().content,
            "回覆要更短"
        );
    }

    #[tokio::test]
    async fn permission_titles_涵蓋_memory_工具() {
        let titles = permission_titles("telebrain", "memory_add");
        assert!(titles.iter().any(|t| t.contains("memory_add")));
        let update = permission_titles("telebrain", "memory_update");
        assert!(update.iter().any(|t| t.contains("memory_update")));
    }

    #[tokio::test]
    async fn send_message_auto_detects_markdown_without_format() {
        let t = tools().await;
        for (text, expected) in [
            ("**主要翻譯：**", "richMessage"),
            ("# 晨報", "richMessage"),
            ("- 第一項\n- 第二項", "richMessage"),
            ("hello", "plain"),
            ("wallet_url and 2 * 3", "plain"),
        ] {
            t.send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: text.into(),
                thread_id: None,
                format: None,
            }))
            .await;
            let reply = t.relay.pop("c1", None).unwrap();
            assert_eq!(reply.format, expected, "{text}");
            assert_eq!(reply.text, text);
        }
    }

    #[tokio::test]
    async fn send_message_explicit_format_overrides_detection() {
        let t = tools().await;
        for format in ["plain", "html", "richMessage"] {
            t.send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "**主要翻譯：**".into(),
                thread_id: None,
                format: Some(format.into()),
            }))
            .await;
            let reply = t.relay.pop("c1", None).unwrap();
            assert_eq!(reply.format, format);
            assert_eq!(reply.text, "**主要翻譯：**");
        }
        t.send_message(Parameters(SendMessageRequest {
            chat_id: "c1".into(),
            text: "hello".into(),
            thread_id: None,
            format: None,
        }))
        .await;
        assert_eq!(t.relay.pop("c1", None).unwrap().format, "plain");
    }

    #[tokio::test]
    async fn send_message_排入_relay() {
        let t = tools().await;
        let reply = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "hi".into(),
                thread_id: None,
                format: None,
            }))
            .await;
        assert_eq!(reply, "已排入回覆。");
        let popped = t.relay.pop("c1", None).unwrap();
        assert_eq!(popped.text, "hi");
        assert_eq!(popped.format, "plain");
    }

    #[tokio::test]
    async fn send_message_不合法_format_回錯誤() {
        let t = tools().await;
        let reply = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "hi".into(),
                thread_id: None,
                format: Some("xml".into()),
            }))
            .await;
        assert!(reply.contains("錯誤"));
    }

    #[tokio::test]
    async fn send_message_markdown_format_別名成_rich_message() {
        let t = tools().await;
        let reply = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "*hi*".into(),
                thread_id: None,
                format: Some("markdown".into()),
            }))
            .await;
        assert_eq!(reply, "已排入回覆。", "{reply}");
        let popped = t.relay.pop("c1", None).unwrap();
        assert_eq!(popped.format, "richMessage");
        assert_eq!(popped.text, "*hi*");
    }

    #[tokio::test]
    async fn send_message_接受_html_format() {
        let t = tools().await;
        let reply = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "<b>hi</b>".into(),
                thread_id: None,
                format: Some("html".into()),
            }))
            .await;
        assert_eq!(reply, "已排入回覆。");
        let popped = t.relay.pop("c1", None).unwrap();
        assert_eq!(popped.format, "html");
    }

    #[tokio::test]
    async fn send_message_省略_format_不延續前次_html() {
        let t = tools().await;
        t.send_message(Parameters(SendMessageRequest {
            chat_id: "c1".into(),
            text: "first".into(),
            thread_id: None,
            format: Some("html".into()),
        }))
        .await;
        t.relay.pop("c1", None);
        let reply = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "second".into(),
                thread_id: None,
                format: None,
            }))
            .await;
        assert_eq!(reply, "已排入回覆。");
        let popped = t.relay.pop("c1", None).unwrap();
        assert_eq!(popped.format, "plain");
    }

    async fn tools_with_project(dir: &std::path::Path) -> (Tools, std::path::PathBuf) {
        let proj = dir.join("demo");
        std::fs::create_dir_all(&proj).unwrap();
        let file = proj.join("out.pdf");
        std::fs::write(&file, b"%PDF-1").unwrap();
        let store = Store::connect(dir.join("t.db")).await.unwrap();
        sqlx::query(
            "INSERT INTO projects (name, path, writable, description, enabled) VALUES ('demo', ?, 1, '', 1)",
        )
        .bind(proj.to_string_lossy().to_string())
        .execute(store.pool())
        .await
        .unwrap();
        let t = Tools::new(
            Arc::new(UserDataStore::new(store.pool().clone())),
            vec!["claude-code".to_string()],
            "Asia/Taipei".to_string(),
            Arc::new(ReplyRelay::new()),
            None,
            -100,
            None,
            None,
            dir.to_path_buf(),
            None,
        );
        (t, file)
    }

    #[tokio::test]
    async fn send_file_專案內檔進_relay_且_send_message_保留_files() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-send-file-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let (t, file) = tools_with_project(&dir).await;
        let path = file.to_string_lossy().to_string();
        let ok = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: path.clone(),
                thread_id: None,
                caption: Some("圖表".into()),
            }))
            .await;
        assert_eq!(ok, "已排入檔案。");
        let msg = t
            .send_message(Parameters(SendMessageRequest {
                chat_id: "c1".into(),
                text: "請收".into(),
                thread_id: None,
                format: None,
            }))
            .await;
        assert_eq!(msg, "已排入回覆。");
        let popped = t.relay.pop("c1", None).unwrap();
        assert_eq!(popped.text, "請收");
        assert_eq!(popped.files.len(), 1);
        assert!(popped.files[0].path.replace('\\', "/").ends_with("out.pdf"));
        assert_eq!(popped.files[0].caption, "圖表");
    }

    #[tokio::test]
    async fn send_file_專案外缺檔目錄過大_不進_relay() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-send-file-bad-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let (t, file) = tools_with_project(&dir).await;
        let outside = dir.join("outside.txt");
        std::fs::write(&outside, b"x").unwrap();
        let big = dir.join("demo").join("big.bin");
        std::fs::write(
            &big,
            vec![0u8; (crate::mcp::relay::MAX_SEND_FILE_BYTES + 1) as usize],
        )
        .unwrap();

        let bad_outside = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: outside.to_string_lossy().to_string(),
                thread_id: None,
                caption: None,
            }))
            .await;
        assert!(bad_outside.contains("錯誤"), "{bad_outside}");
        assert!(bad_outside.contains("專案"), "{bad_outside}");

        let bad_missing = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: dir
                    .join("demo")
                    .join("nope.pdf")
                    .to_string_lossy()
                    .to_string(),
                thread_id: None,
                caption: None,
            }))
            .await;
        assert!(bad_missing.contains("錯誤"), "{bad_missing}");

        let bad_dir = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: dir.join("demo").to_string_lossy().to_string(),
                thread_id: None,
                caption: None,
            }))
            .await;
        assert!(bad_dir.contains("錯誤"), "{bad_dir}");
        assert!(bad_dir.contains("目錄"), "{bad_dir}");

        let bad_big = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: big.to_string_lossy().to_string(),
                thread_id: None,
                caption: None,
            }))
            .await;
        assert!(bad_big.contains("錯誤"), "{bad_big}");
        assert!(bad_big.contains("50"), "{bad_big}");

        let ok = t
            .send_file(Parameters(SendFileRequest {
                chat_id: "c1".into(),
                path: file.to_string_lossy().to_string(),
                thread_id: None,
                caption: None,
            }))
            .await;
        assert_eq!(ok, "已排入檔案。");
        assert!(t.relay.pop("c1", None).is_some());
    }

    #[test]
    fn permission_titles_涵蓋_send_file() {
        let titles = permission_titles("telebrain", "send_file");
        assert!(titles.contains(&"mcp__telebrain__send_file".to_string()));
    }

    #[tokio::test]
    async fn mytodo_add_list_complete_流程() {
        let t = tools().await;
        let added = t.mytodo_add(Parameters(add_req("買菜"))).await;
        assert!(added.contains("已新增待辦"));
        let listed = t
            .mytodo_list(Parameters(MytodoListRequest { status: None }))
            .await;
        assert!(listed.contains("買菜"));
        let completed = t
            .mytodo_complete(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(completed.contains("已完成"));
        let again = t
            .mytodo_complete(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(again.contains("沒有改動"));
        let missing = t
            .mytodo_complete(Parameters(MytodoIdRequest { todo_id: 999 }))
            .await;
        assert!(missing.contains("找不到"));
    }

    #[tokio::test]
    async fn mytodo_start_流程與工具名稱() {
        assert!(TOOL_NAMES.contains(&"mytodo_start"));

        let t = tools().await;
        t.mytodo_add(Parameters(add_req("買貓砂"))).await;

        let started = t
            .mytodo_start(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(started.contains("已開始"), "實際回傳：{started}");

        let default_list = t
            .mytodo_list(Parameters(MytodoListRequest { status: None }))
            .await;
        assert!(
            default_list.contains("#1 [doing] 買貓砂"),
            "實際清單：{default_list}"
        );

        let active_list = t
            .mytodo_list(Parameters(MytodoListRequest {
                status: Some("active".into()),
            }))
            .await;
        assert!(
            active_list.contains("#1 [doing] 買貓砂"),
            "實際 active 清單：{active_list}"
        );

        let doing_list = t
            .mytodo_list(Parameters(MytodoListRequest {
                status: Some("doing".into()),
            }))
            .await;
        assert!(
            doing_list.contains("#1 [doing] 買貓砂"),
            "實際 doing 清單：{doing_list}"
        );
    }

    fn assert_taipei_minute(
        start: &str,
        before: chrono::DateTime<chrono::Utc>,
        after: chrono::DateTime<chrono::Utc>,
    ) {
        let naive = chrono::NaiveDateTime::parse_from_str(start, "%Y-%m-%d %H:%M")
            .unwrap_or_else(|_| panic!("開始時間應為 YYYY-MM-DD HH:MM，實際 {start}"));
        let tz: chrono_tz::Tz = "Asia/Taipei".parse().unwrap();
        let utc = tz
            .from_local_datetime(&naive)
            .single()
            .unwrap_or_else(|| panic!("無法解釋台北時間 {start}"))
            .with_timezone(&chrono::Utc);
        let lower = before - chrono::Duration::minutes(1);
        let upper = after + chrono::Duration::minutes(1);
        assert!(
            utc >= lower && utc <= upper,
            "開始時間 {start} 不在這次呼叫的台北分鐘內"
        );
    }

    #[tokio::test]
    async fn todo_auto_start_mytodo_start_fills() {
        let (t, pool) = tools_with_pool().await;
        t.mytodo_add(Parameters(add_req("報價"))).await;
        let before = chrono::Utc::now();
        let started = t
            .mytodo_start(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        let after = chrono::Utc::now();
        assert!(started.contains("已開始"), "實際回傳：{started}");
        let row = UserDataStore::new(pool).get_todo(1).await.unwrap().unwrap();
        let start = row
            .start_at
            .as_deref()
            .expect("mytodo_start 應填入開始時間");
        assert_taipei_minute(start, before, after);
    }

    #[tokio::test]
    async fn todo_auto_start_mytodo_update_keeps_start() {
        let (t, pool) = tools_with_pool().await;
        let mut req = add_req("報價");
        req.start_at = Some("2026-11-10".into());
        t.mytodo_add(Parameters(req)).await;
        let started = t
            .mytodo_start(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(started.contains("已開始"), "實際回傳：{started}");
        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: Some("新標題".into()),
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: None,
            }))
            .await;
        assert!(updated.contains("已更新"), "實際回傳：{updated}");
        let row = UserDataStore::new(pool).get_todo(1).await.unwrap().unwrap();
        assert_eq!(row.title, "新標題");
        assert_eq!(row.status, "doing");
        assert_eq!(row.start_at.as_deref(), Some("2026-11-10"));
    }

    fn add_req(title: &str) -> MytodoAddRequest {
        MytodoAddRequest {
            title: title.into(),
            content: None,
            r#type: None,
            start_at: None,
            due_at: None,
            chat_id: None,
            thread_id: None,
            advice_id: None,
            params: None,
        }
    }

    #[test]
    fn mytodo_工具名單含_update_且沒有舊名稱() {
        assert!(TOOL_NAMES.contains(&"mytodo_update"));
        assert!(TOOL_NAMES.contains(&"mytodo_list"));
        assert!(!TOOL_NAMES.contains(&"todo_list"));
        assert!(!TOOL_NAMES.contains(&"todo_add"));
        assert!(!TOOL_NAMES.contains(&"todo_complete"));
        assert!(!TOOL_NAMES.contains(&"todo_cancel"));
    }

    #[tokio::test]
    async fn mytodo_update_moves_due_and_keeps_title() {
        let t = tools().await;
        for _ in 0..6 {
            t.mytodo_add(Parameters(add_req("填充"))).await;
        }
        let added = t
            .mytodo_add(Parameters(MytodoAddRequest {
                due_at: Some("2026-11-18".into()),
                ..add_req("報價")
            }))
            .await;
        assert!(added.contains("#7"), "{added}");
        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 7,
                title: None,
                content: None,
                r#type: None,
                start_at: None,
                due_at: Some("2026-11-25".into()),
                params: None,
            }))
            .await;
        assert!(!updated.starts_with("錯誤："), "{updated}");
        let row = t.store.get_todo(7).await.unwrap().unwrap();
        assert_eq!(row.due_at.as_deref(), Some("2026-11-25"));
        assert_eq!(row.title, "報價");
        assert_eq!(row.status, "open");
    }

    #[tokio::test]
    async fn mytodo_add_unknown_type_lists_names_and_creates_nothing() {
        let t = tools().await;
        t.store.add_todo_type("工作").await.unwrap();
        t.store.add_todo_type("生活").await.unwrap();
        let result = t
            .mytodo_add(Parameters(MytodoAddRequest {
                r#type: Some("公事".into()),
                ..add_req("報價")
            }))
            .await;
        assert!(result.starts_with("錯誤："), "{result}");
        assert!(
            result.contains("工作") && result.contains("生活"),
            "{result}"
        );
        let rows = t.store.list_todos(None, 10).await.unwrap();
        assert!(rows.is_empty(), "{rows:?}");
    }

    #[tokio::test]
    async fn mytodo_add_chat_source_omits_message_id() {
        let t = tools().await;
        let added = t
            .mytodo_add(Parameters(MytodoAddRequest {
                chat_id: Some("-100".into()),
                thread_id: Some("42".into()),
                ..add_req("回覆報價")
            }))
            .await;
        assert!(added.contains("已新增待辦"), "{added}");
        let row = t.store.get_todo(1).await.unwrap().unwrap();
        assert_eq!(row.source_type.as_deref(), Some("chat"));
        let source: serde_json::Value =
            serde_json::from_str(row.source.as_deref().unwrap()).unwrap();
        assert_eq!(source["chat_id"], -100);
        assert_eq!(source["thread_id"], "42");
        assert!(source.get("message_id").is_none(), "{source}");
    }

    #[tokio::test]
    async fn mytodo_add_missing_advice_is_an_error() {
        let t = tools().await;
        let result = t
            .mytodo_add(Parameters(MytodoAddRequest {
                advice_id: Some(99),
                ..add_req("回覆")
            }))
            .await;
        assert!(result.starts_with("錯誤："), "{result}");
        let rows = t.store.list_todos(None, 10).await.unwrap();
        assert!(rows.is_empty());
    }

    #[tokio::test]
    async fn mytodo_type_list_includes_instruction_and_param_defs() {
        let t = tools().await;
        let connector = t
            .store
            .insert_connector(&crate::db::todo_sync::ConnectorWrite {
                name: "Notion".into(),
                enabled: true,
                url: "https://mcp.example/notion".into(),
                token: String::new(),
                create_tool: "create_task".into(),
                create_args: serde_json::json!({"name": "{{title}}"}),
                id_path: "id".into(),
                update_tool: None,
                update_args: None,
                status_map: crate::todo_sync::StatusMap {
                    open: Some("未開始".into()),
                    doing: Some("進行中".into()),
                    done: Some("已完成".into()),
                    cancelled: None,
                },
                params: vec![crate::db::todo_sync::ConnectorParam {
                    name: "assignee".into(),
                    label: "指派人".into(),
                    description: String::new(),
                    required: true,
                    default: None,
                }],
            })
            .await
            .unwrap();
        let type_id = t.store.add_todo_type("工作").await.unwrap();
        t.store
            .update_todo_type(type_id, None, None, Some(Some(connector)))
            .await
            .unwrap();
        t.store
            .set_todo_type_instruction(type_id, "指派人要先問使用者")
            .await
            .unwrap();
        let listed = t.mytodo_type_list().await;
        let json: serde_json::Value = serde_json::from_str(&listed).expect(&listed);
        let work = json["types"]
            .as_array()
            .unwrap()
            .iter()
            .find(|row| row["name"] == "工作")
            .unwrap();
        assert_eq!(work["instruction"], "指派人要先問使用者");
        assert_eq!(work["connector"], "Notion");
        assert_eq!(work["params"][0]["name"], "assignee");
        assert_eq!(work["params"][0]["required"], true);
        assert!(
            json["types"]
                .as_array()
                .unwrap()
                .iter()
                .any(|row| row["name"].is_null())
        );
    }

    #[tokio::test]
    async fn mytodo_add_stores_params_and_update_deletes_blank_keys() {
        let t = tools().await;
        t.store.add_todo_type("工作").await.unwrap();
        let added = t
            .mytodo_add(Parameters(MytodoAddRequest {
                r#type: Some("工作".into()),
                params: Some(std::collections::HashMap::from([(
                    "assignee".into(),
                    "wynne".into(),
                )])),
                ..add_req("報價")
            }))
            .await;
        assert!(added.contains("已新增"), "{added}");
        let row = t.store.get_todo(1).await.unwrap().unwrap();
        let params: serde_json::Value =
            serde_json::from_str(row.params.as_deref().unwrap_or("null")).unwrap();
        assert_eq!(params["assignee"], "wynne");

        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: None,
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: Some(std::collections::HashMap::from([(
                    "project".into(),
                    "TOP".into(),
                )])),
            }))
            .await;
        assert!(!updated.starts_with("錯誤"), "{updated}");
        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: None,
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: Some(std::collections::HashMap::from([(
                    "project".into(),
                    String::new(),
                )])),
            }))
            .await;
        assert!(!updated.starts_with("錯誤"), "{updated}");
        let row = t.store.get_todo(1).await.unwrap().unwrap();
        let params: serde_json::Value =
            serde_json::from_str(row.params.as_deref().unwrap_or("null")).unwrap();
        assert_eq!(params, serde_json::json!({"assignee": "wynne"}));
        let listed = t
            .mytodo_list(Parameters(MytodoListRequest { status: None }))
            .await;
        assert!(listed.contains("wynne"), "{listed}");
    }

    #[tokio::test]
    async fn mytodo_params_reject_over_limit_without_writing() {
        let t = tools().await;
        let added = t
            .mytodo_add(Parameters(MytodoAddRequest {
                params: Some(std::collections::HashMap::from([(
                    "note".into(),
                    "字".repeat(501),
                )])),
                ..add_req("報價")
            }))
            .await;
        assert!(added.starts_with("錯誤"), "{added}");
        assert!(t.store.list_todos(None, 10).await.unwrap().is_empty());

        t.mytodo_add(Parameters(add_req("報價"))).await;
        let mut too_many = std::collections::HashMap::new();
        for index in 0..21 {
            too_many.insert(format!("k{index}"), "v".into());
        }
        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: Some("不該寫入".into()),
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: Some(too_many),
            }))
            .await;
        assert!(updated.starts_with("錯誤"), "{updated}");
        let row = t.store.get_todo(1).await.unwrap().unwrap();
        assert_eq!(row.title, "報價");
        assert!(row.params.is_none());
    }

    #[tokio::test]
    async fn mytodo_list_shows_type_start_and_due() {
        let t = tools().await;
        t.store.add_todo_type("工作").await.unwrap();
        t.mytodo_add(Parameters(MytodoAddRequest {
            content: Some("細節".into()),
            r#type: Some("工作".into()),
            start_at: Some("2026-11-20".into()),
            due_at: Some("2026-11-21".into()),
            ..add_req("報價單")
        }))
        .await;
        let listed = t
            .mytodo_list(Parameters(MytodoListRequest { status: None }))
            .await;
        assert!(listed.contains("#1"), "{listed}");
        assert!(listed.contains("[open]"), "{listed}");
        assert!(listed.contains("報價單"), "{listed}");
        assert!(listed.contains("工作"), "{listed}");
        assert!(listed.contains("2026-11-20"), "{listed}");
        assert!(listed.contains("2026-11-21"), "{listed}");
    }

    #[tokio::test]
    async fn schedule_add_get_edit_remove_流程() {
        let t = tools().await;
        let added = t
            .schedule_add(Parameters(ScheduleAddRequest {
                title: "提醒".into(),
                kind: "static".into(),
                prompt: "起床".into(),
                cron: "0 9 * * *".into(),
                is_recurring: true,
                sphere: "personal".into(),
                chat_id: "-100".into(),
                project: None,
                agent_type: None,
                agent_model: None,
                message_thread_id: None,
            }))
            .await;
        assert!(added.contains("已建立排程 #1"));

        let listed = t.schedule_list().await;
        assert!(listed.contains("提醒"));

        let got = t
            .schedule_get(Parameters(ScheduleIdRequest { schedule_id: 1 }))
            .await;
        assert!(got.contains("起床"));

        let edited = t
            .schedule_edit(Parameters(ScheduleEditRequest {
                schedule_id: 1,
                title: Some("新標題".into()),
                kind: None,
                prompt: None,
                cron: None,
                is_recurring: None,
                sphere: None,
                chat_id: None,
                project: None,
                agent_type: None,
                agent_model: None,
                message_thread_id: None,
            }))
            .await;
        assert!(edited.contains("新標題"));

        let removed = t
            .schedule_remove(Parameters(ScheduleIdRequest { schedule_id: 1 }))
            .await;
        assert!(removed.contains("已取消"));
        let removed_again = t
            .schedule_remove(Parameters(ScheduleIdRequest { schedule_id: 1 }))
            .await;
        assert!(removed_again.contains("錯誤"));
    }

    #[tokio::test]
    async fn schedule_add_漏帶_thread_時用唯一_active_session_補上() {
        let t = tools().await;
        sqlx::query(
            "INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) \
             VALUES (?, ?, 'acp-1', 'claude-code')",
        )
        .bind("-100")
        .bind("689")
        .execute(t.store.pool())
        .await
        .unwrap();

        let added = t
            .schedule_add(Parameters(ScheduleAddRequest {
                title: "提醒".into(),
                kind: "static".into(),
                prompt: "起床".into(),
                cron: "0 9 * * *".into(),
                is_recurring: true,
                sphere: "personal".into(),
                chat_id: "-100".into(),
                project: None,
                agent_type: None,
                agent_model: None,
                message_thread_id: None,
            }))
            .await;
        assert!(added.contains("已建立排程 #1"), "{added}");
        let row = t.store.get_schedule(1).await.unwrap().unwrap();
        assert_eq!(row.message_thread_id.as_deref(), Some("689"));
    }

    #[tokio::test]
    async fn schedule_add_明確傳_thread_時不被_session_覆蓋() {
        let t = tools().await;
        sqlx::query(
            "INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) \
             VALUES (?, ?, 'acp-1', 'claude-code')",
        )
        .bind("-100")
        .bind("689")
        .execute(t.store.pool())
        .await
        .unwrap();

        let added = t
            .schedule_add(Parameters(ScheduleAddRequest {
                title: "提醒".into(),
                kind: "static".into(),
                prompt: "起床".into(),
                cron: "0 9 * * *".into(),
                is_recurring: true,
                sphere: "personal".into(),
                chat_id: "-100".into(),
                project: None,
                agent_type: None,
                agent_model: None,
                message_thread_id: Some("999".into()),
            }))
            .await;
        assert!(added.contains("已建立排程 #1"), "{added}");
        let row = t.store.get_schedule(1).await.unwrap().unwrap();
        assert_eq!(row.message_thread_id.as_deref(), Some("999"));
    }

    #[tokio::test]
    async fn schedule_add_agent_需要合法_agent_type() {
        let t = tools().await;
        let bad = t
            .schedule_add(Parameters(ScheduleAddRequest {
                title: "x".into(),
                kind: "agent".into(),
                prompt: "跑".into(),
                cron: "0 9 * * *".into(),
                is_recurring: true,
                sphere: "work".into(),
                chat_id: "-100".into(),
                project: None,
                agent_type: Some("nope".into()),
                agent_model: None,
                message_thread_id: None,
            }))
            .await;
        assert!(bad.contains("沒有") && bad.contains("agent"));
    }

    #[tokio::test]
    async fn schedule_add_已過期的_once_回錯誤() {
        let t = tools().await;
        let reply = t
            .schedule_add(Parameters(ScheduleAddRequest {
                title: "x".into(),
                kind: "static".into(),
                prompt: "y".into(),
                cron: "2000-01-01 09:00".into(),
                is_recurring: false,
                sphere: "personal".into(),
                chat_id: "-100".into(),
                project: None,
                agent_type: None,
                agent_model: None,
                message_thread_id: None,
            }))
            .await;
        assert!(reply.contains("已經過去了"));
    }

    #[tokio::test]
    async fn project_list_與_propose() {
        let t = tools().await;
        let empty = t.project_list().await;
        assert!(empty.contains("還沒有註冊"));

        let proposed = t
            .project_propose(Parameters(ProjectProposeRequest {
                name: "demo".into(),
                path: std::env::temp_dir().to_string_lossy().to_string(),
                reason: "測試".into(),
                description: None,
            }))
            .await;
        assert!(proposed.contains("已送出提議"));

        let dup = t
            .project_propose(Parameters(ProjectProposeRequest {
                name: "demo".into(),
                path: std::env::temp_dir().to_string_lossy().to_string(),
                reason: "again".into(),
                description: None,
            }))
            .await;
        assert!(dup.contains("待確認的提議"));
    }

    #[test]
    fn permission_titles_涵蓋各家_cli_的格式() {
        let titles = permission_titles("telebrain", "send_message");
        assert!(titles.contains(&"mcp__telebrain__send_message".to_string()));
        assert!(titles.contains(&"telebrain-send_message: send_message".to_string()));
        assert!(titles.contains(&"Running: @telebrain/send_message".to_string()));
        assert!(titles.contains(&"send_message".to_string()));
    }

    #[test]
    fn qualified_name_格式() {
        assert_eq!(
            qualified_name("send_message"),
            "mcp__telebrain__send_message"
        );
    }

    #[tokio::test]
    async fn datetime_now_回傳目前時區() {
        let t = tools().await;
        let reply = t.datetime_now().await;
        assert!(reply.contains("Asia/Taipei"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_convert_台北轉紐約() {
        let t = tools().await;
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-01-01 09:00:00".into(),
                from_zone: "Asia/Taipei".into(),
                to_zone: "America/New_York".into(),
            }))
            .await;
        assert!(reply.contains("2025-12-31 20:00:00"), "{reply}");
        assert!(reply.contains("America/New_York"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_convert_台北轉_utc_跨日邊界() {
        let t = tools().await;
        // Asia/Taipei (UTC+8) 00:00:00 剛好是前一天 UTC 16:00:00，日期會往回跳一天。
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-01-01 00:00:00".into(),
                from_zone: "Asia/Taipei".into(),
                to_zone: "UTC".into(),
            }))
            .await;
        assert!(reply.contains("2025-12-31 16:00:00"), "{reply}");

        // 07:59:59 仍是 UTC 前一天最後一秒；08:00:00 才跨到新的一天。
        let just_before = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-01-01 07:59:59".into(),
                from_zone: "Asia/Taipei".into(),
                to_zone: "UTC".into(),
            }))
            .await;
        assert!(just_before.contains("2025-12-31 23:59:59"), "{just_before}");

        let at_boundary = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-01-01 08:00:00".into(),
                from_zone: "Asia/Taipei".into(),
                to_zone: "UTC".into(),
            }))
            .await;
        assert!(at_boundary.contains("2026-01-01 00:00:00"), "{at_boundary}");
    }

    #[tokio::test]
    async fn datetime_convert_utc_轉台北跨日邊界() {
        let t = tools().await;
        // UTC 16:00:00 是台北隔天 00:00:00，往前跨一天。
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2025-12-31 16:00:00".into(),
                from_zone: "UTC".into(),
                to_zone: "Asia/Taipei".into(),
            }))
            .await;
        assert!(reply.contains("2026-01-01 00:00:00"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_convert_不合法時區回錯誤() {
        let t = tools().await;
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-01-01 09:00:00".into(),
                from_zone: "Nowhere/Nope".into(),
                to_zone: "America/New_York".into(),
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_convert_不合法格式回錯誤() {
        let t = tools().await;
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "not-a-date".into(),
                from_zone: "Asia/Taipei".into(),
                to_zone: "America/New_York".into(),
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_add_日月年混合() {
        let t = tools().await;
        let reply = t
            .datetime_add(Parameters(DatetimeAddRequest {
                date_time: "2026-01-31 10:00:00".into(),
                days: None,
                hours: Some(2),
                minutes: Some(-30),
                months: Some(1),
                years: None,
            }))
            .await;
        assert_eq!(reply, "2026-02-28 11:30:00");
    }

    #[tokio::test]
    async fn datetime_add_不合法格式回錯誤() {
        let t = tools().await;
        let reply = t
            .datetime_add(Parameters(DatetimeAddRequest {
                date_time: "2026/01/31".into(),
                days: Some(1),
                hours: None,
                minutes: None,
                months: None,
                years: None,
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_convert_dst_跳點回錯誤() {
        let t = tools().await;
        // 2026-03-08 美東進入夏令時間，02:00 直接跳到 03:00，02:30 這個時刻不存在。
        let reply = t
            .datetime_convert(Parameters(DatetimeConvertRequest {
                date_time: "2026-03-08 02:30:00".into(),
                from_zone: "America/New_York".into(),
                to_zone: "UTC".into(),
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
        assert!(reply.contains("不存在"), "{reply}");
    }

    #[tokio::test]
    async fn datetime_add_超出範圍回錯誤() {
        let t = tools().await;
        let reply = t
            .datetime_add(Parameters(DatetimeAddRequest {
                date_time: "9999-01-01 00:00:00".into(),
                days: None,
                hours: None,
                minutes: None,
                months: None,
                years: Some(300_000),
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
        assert!(reply.contains("超出範圍"), "{reply}");
    }

    #[tokio::test]
    async fn mcp_get_returns_configured_times() {
        use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
        let t = tools().await;
        let mut cfg = parse_and_validate(MINIMAL_VALID).unwrap();
        cfg.inbox.digest_times = vec!["12:30".into(), "20:00".into()];
        crate::db::settings::write_unchecked(t.store.pool(), &cfg)
            .await
            .unwrap();
        let reply = t.inbox_schedule_get().await;
        assert!(reply.contains("12:30"), "{reply}");
        assert!(reply.contains("20:00"), "{reply}");
    }

    #[tokio::test]
    async fn mcp_set_updates_times() {
        use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
        let t = tools().await;
        let cfg = parse_and_validate(MINIMAL_VALID).unwrap();
        crate::db::settings::write_unchecked(t.store.pool(), &cfg)
            .await
            .unwrap();
        let reply = t
            .inbox_schedule_set(Parameters(InboxScheduleSetRequest {
                times: vec!["11:00".into()],
            }))
            .await;
        assert!(reply.contains("11:00"), "{reply}");
        let crate::db::settings::LoadOutcome::Loaded(loaded) =
            crate::db::settings::load(t.store.pool()).await.unwrap()
        else {
            panic!("expected loaded");
        };
        assert_eq!(loaded.inbox.digest_times, vec!["11:00".to_string()]);
    }

    #[tokio::test]
    async fn mcp_get_returns_existing_summary_text() {
        let t = tools().await;
        let inbox_root = crate::inbox::runtime::inbox_root(&t.data_dir);
        crate::inbox::summary::write_summary(
            &inbox_root,
            &crate::inbox::summary::SummaryInput {
                chat_id: 111,
                chat_title: "客戶群".into(),
                thread_id: None,
                thread_title: "—".into(),
                period_start: "2026-09-05T12:30:00+08:00".into(),
                period_end: "2026-09-05T20:00:00+08:00".into(),
                timezone: "Asia/Taipei".into(),
                generated_at: "2026-09-05T20:00:01+08:00".into(),
                period_id: "20260905-1230-2000".into(),
                overview: "此時段共 1 則訊息。".into(),
                pending_lines: vec![],
                other_lines: vec![],
            },
        )
        .unwrap();

        let reply = t
            .inbox_summary_get(Parameters(InboxSummaryGetRequest {
                chat_id: 111,
                thread_id: None,
                period_id: "20260905-1230-2000".into(),
            }))
            .await;
        assert!(reply.contains("# Inbox summary"), "{reply}");
        assert!(reply.contains("客戶群"), "{reply}");
    }

    #[tokio::test]
    async fn mcp_get_reports_missing_summary() {
        let t = tools().await;
        let reply = t
            .inbox_summary_get(Parameters(InboxSummaryGetRequest {
                chat_id: 999,
                thread_id: None,
                period_id: "20260905-1230-2000".into(),
            }))
            .await;
        assert!(reply.contains("錯誤"), "{reply}");
        assert!(reply.contains("找不到"), "{reply}");
    }

    #[tokio::test]
    async fn followup_add_list_cancel_流程與未知_agent() {
        let t = tools().await;
        let before = chrono::Utc::now();
        let added = t
            .followup_add(Parameters(FollowupAddRequest {
                title: "查 job".into(),
                prompt: "查 job-9；完成呼叫 followup_complete".into(),
                chat_id: "-100".into(),
                agent_type: "claude-code".into(),
                message_thread_id: Some("7".into()),
                interval_seconds: None,
                project: None,
                agent_model: None,
            }))
            .await;
        assert!(added.contains("已建立 followup #"), "{added}");
        let row = t.store.get_followup(1).await.unwrap().unwrap();
        assert_eq!(row.interval_seconds, FOLLOWUP_DEFAULT_INTERVAL_SECS);
        assert_eq!(row.attempt_count, 0);
        assert_eq!(row.status, "active");
        let next = chrono::NaiveDateTime::parse_from_str(&row.next_run, SQLITE_FORMAT).unwrap();
        let next = next.and_utc();
        let expected = before + chrono::Duration::seconds(FOLLOWUP_DEFAULT_INTERVAL_SECS);
        let skew = (next - expected).num_seconds().abs();
        assert!(
            skew <= 5,
            "next_run skew={skew}s row={} expected≈{expected}",
            row.next_run
        );

        let bad = t
            .followup_add(Parameters(FollowupAddRequest {
                title: "x".into(),
                prompt: "y".into(),
                chat_id: "-100".into(),
                agent_type: "nope".into(),
                message_thread_id: None,
                interval_seconds: None,
                project: None,
                agent_model: None,
            }))
            .await;
        assert!(bad.contains("錯誤"), "{bad}");
        assert!(bad.contains("nope"), "{bad}");
        assert_eq!(t.store.list_followups(50).await.unwrap().len(), 1);

        let listed = t.followup_list().await;
        assert!(listed.contains("查 job"), "{listed}");
        let schedules = t.schedule_list().await;
        assert!(
            schedules.contains("目前沒有排程") || !schedules.contains("查 job"),
            "{schedules}"
        );

        let cancelled = t
            .followup_cancel(Parameters(FollowupIdRequest { followup_id: 1 }))
            .await;
        assert!(cancelled.contains("已取消"), "{cancelled}");
        let due = sqlx::query_scalar::<_, i64>(
            "SELECT COUNT(*) FROM followups WHERE status = 'active' AND next_run <= ?",
        )
        .bind("2099-01-01 00:00:00")
        .fetch_one(t.store.pool())
        .await
        .unwrap();
        assert_eq!(due, 0, "cancel 後不得再 due");
    }

    #[tokio::test]
    async fn followup_add_唯一_active_session_覆蓋呼叫端漏帶的_thread() {
        let t = tools().await;
        sqlx::query(
            "INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) \
             VALUES (?, ?, 'acp-1', 'claude-code')",
        )
        .bind("-100")
        .bind("689")
        .execute(t.store.pool())
        .await
        .unwrap();

        let added = t
            .followup_add(Parameters(FollowupAddRequest {
                title: "查 job".into(),
                prompt: "查 job-9".into(),
                chat_id: "-100".into(),
                agent_type: "claude-code".into(),
                message_thread_id: None,
                interval_seconds: None,
                project: None,
                agent_model: None,
            }))
            .await;
        assert!(added.contains("已建立 followup #"), "{added}");
        let row = t.store.get_followup(1).await.unwrap().unwrap();
        assert_eq!(row.message_thread_id.as_deref(), Some("689"));
    }

    #[tokio::test]
    async fn followup_add_同_chat_多_thread_並存時信任呼叫端傳入值() {
        let t = tools().await;
        for thread in ["689", "42"] {
            sqlx::query(
                "INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent) \
                 VALUES (?, ?, 'acp-1', 'claude-code')",
            )
            .bind("-100")
            .bind(thread)
            .execute(t.store.pool())
            .await
            .unwrap();
        }

        let added = t
            .followup_add(Parameters(FollowupAddRequest {
                title: "查 job".into(),
                prompt: "查 job-9".into(),
                chat_id: "-100".into(),
                agent_type: "claude-code".into(),
                message_thread_id: Some("42".into()),
                interval_seconds: None,
                project: None,
                agent_model: None,
            }))
            .await;
        assert!(added.contains("已建立 followup #"), "{added}");
        let row = t.store.get_followup(1).await.unwrap().unwrap();
        assert_eq!(row.message_thread_id.as_deref(), Some("42"));
    }

    #[tokio::test]
    async fn followup_complete_僅_active_成功且不寫_memories() {
        let t = tools().await;
        t.followup_add(Parameters(FollowupAddRequest {
            title: "查 job".into(),
            prompt: "查".into(),
            chat_id: "-100".into(),
            agent_type: "claude-code".into(),
            message_thread_id: None,
            interval_seconds: Some(60),
            project: None,
            agent_model: None,
        }))
        .await;
        let other = t
            .followup_add(Parameters(FollowupAddRequest {
                title: "另一筆".into(),
                prompt: "查".into(),
                chat_id: "-100".into(),
                agent_type: "claude-code".into(),
                message_thread_id: None,
                interval_seconds: Some(60),
                project: None,
                agent_model: None,
            }))
            .await;
        assert!(other.contains("#2"), "{other}");

        let done = t
            .followup_complete(Parameters(FollowupCompleteRequest {
                followup_id: 1,
                result_summary: "job 完成了".into(),
            }))
            .await;
        assert!(done.contains("已完成"), "{done}");
        let row = t.store.get_followup(1).await.unwrap().unwrap();
        assert_eq!(row.status, "done");
        assert_eq!(row.result_summary.as_deref(), Some("job 完成了"));
        assert!(!row.brain_notified);
        let other_row = t.store.get_followup(2).await.unwrap().unwrap();
        assert_eq!(other_row.status, "active");

        let missing = t
            .followup_complete(Parameters(FollowupCompleteRequest {
                followup_id: 999,
                result_summary: "x".into(),
            }))
            .await;
        assert!(missing.contains("錯誤"), "{missing}");
        let again = t
            .followup_complete(Parameters(FollowupCompleteRequest {
                followup_id: 1,
                result_summary: "再次".into(),
            }))
            .await;
        assert!(again.contains("錯誤"), "{again}");
        let memories = t.store.list_all_memories().await.unwrap();
        assert!(
            memories.is_empty(),
            "complete 不得寫入 memories：{memories:?}"
        );
    }

    async fn seed_test_advice(
        t: &Tools,
        status: &str,
        questions: &[&str],
        draft: Option<&str>,
    ) -> i64 {
        let res = serde_json::json!({
            "decision": "suggest",
            "summary": "測試摘要",
            "facts": ["事實1"],
            "questions": questions,
            "next_step": "下一步",
            "reply_draft": draft,
        });
        sqlx::query(
            "INSERT INTO inbox_advice_batches \
             (source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot, result_json) \
             VALUES (1, -100, 42, 500, ?, 'snap', ?)",
        )
        .bind(status)
        .bind(serde_json::to_string(&res).unwrap())
        .execute(t.store.pool())
        .await
        .unwrap()
        .last_insert_rowid()
    }

    #[tokio::test]
    async fn inbox_advice_propose_then_adopt() {
        let t = tools().await;
        let id = seed_test_advice(&t, "sent", &["Q1", "Q2"], Some("Draft A")).await;

        let r = t
            .inbox_advice_propose(Parameters(InboxAdviceProposeRequest {
                advice_id: id,
                reply_draft: Some("Draft B".into()),
                answers: Some(vec![QuestionAnswer {
                    index: 0,
                    answer: "Ans 1".into(),
                }]),
            }))
            .await;
        assert!(!r.starts_with("錯誤"), "{r}");

        let batch = crate::inbox::advice_store::get_batch(t.store.pool(), id)
            .await
            .unwrap()
            .unwrap();
        assert!(batch.proposal_json.as_deref().unwrap().contains("Draft B"));
        assert!(batch.answers_json.as_deref().unwrap().contains("Ans 1"));

        let r2 = t
            .inbox_advice_adopt_draft(Parameters(InboxAdviceAdoptDraftRequest { advice_id: id }))
            .await;
        assert!(!r2.starts_with("錯誤"), "{r2}");

        let batch_after = crate::inbox::advice_store::get_batch(t.store.pool(), id)
            .await
            .unwrap()
            .unwrap();
        assert!(batch_after.proposal_json.is_none());
        let res: serde_json::Value =
            serde_json::from_str(&batch_after.result_json.unwrap()).unwrap();
        assert_eq!(res["reply_draft"], "Draft B");
    }

    #[tokio::test]
    async fn inbox_advice_propose_invalid_question_index() {
        let t = tools().await;
        let id = seed_test_advice(&t, "sent", &["Q1", "Q2", "Q3"], None).await;

        let r = t
            .inbox_advice_propose(Parameters(InboxAdviceProposeRequest {
                advice_id: id,
                reply_draft: None,
                answers: Some(vec![QuestionAnswer {
                    index: 3,
                    answer: "Out of bounds".into(),
                }]),
            }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
    }

    #[tokio::test]
    async fn inbox_advice_propose_non_sent_advice() {
        let t = tools().await;
        let id = seed_test_advice(&t, "ready", &["Q1"], None).await;

        let r = t
            .inbox_advice_propose(Parameters(InboxAdviceProposeRequest {
                advice_id: id,
                reply_draft: Some("Draft X".into()),
                answers: None,
            }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
    }

    #[tokio::test]
    async fn inbox_advice_propose_both_fields_missing() {
        let t = tools().await;
        let id = seed_test_advice(&t, "sent", &["Q1"], None).await;

        let r = t
            .inbox_advice_propose(Parameters(InboxAdviceProposeRequest {
                advice_id: id,
                reply_draft: None,
                answers: None,
            }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
    }

    #[tokio::test]
    async fn inbox_advice_adopt_draft_when_no_proposal() {
        let t = tools().await;
        let id = seed_test_advice(&t, "sent", &["Q1"], Some("Draft A")).await;

        let r = t
            .inbox_advice_adopt_draft(Parameters(InboxAdviceAdoptDraftRequest { advice_id: id }))
            .await;
        assert!(r.starts_with("錯誤"), "{r}");
    }

    #[tokio::test]
    async fn todo_card_五個工具成功時回傳卡片且第一行正確() {
        let t = tools().await;
        const RELAY: &str = "【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。";

        // 1. mytodo_add
        let added = t.mytodo_add(Parameters(add_req("買菜"))).await;
        assert!(
            added.starts_with("✅ 已新增待辦 #1\n買菜\n狀態：未開始"),
            "actual:\n{added}"
        );
        assert!(added.ends_with(RELAY), "actual:\n{added}");

        // 2. mytodo_update
        let updated = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: Some("買好菜".into()),
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: None,
            }))
            .await;
        assert!(
            updated.starts_with("✏️ 已更新待辦 #1\n買好菜\n狀態：未開始"),
            "actual:\n{updated}"
        );
        assert!(updated.ends_with(RELAY), "actual:\n{updated}");

        // 3. mytodo_start
        let started = t
            .mytodo_start(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(
            started.starts_with("▶️ 已開始待辦 #1\n買好菜\n狀態：進行中"),
            "actual:\n{started}"
        );
        assert!(started.ends_with(RELAY), "actual:\n{started}");

        // 4. mytodo_complete
        let completed = t
            .mytodo_complete(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(
            completed.starts_with("✔️ 已完成待辦 #1\n買好菜\n狀態：已完成"),
            "actual:\n{completed}"
        );
        assert!(completed.ends_with(RELAY), "actual:\n{completed}");

        // 5. mytodo_cancel
        t.mytodo_update(Parameters(MytodoUpdateRequest {
            todo_id: 1,
            title: Some("取消這項".into()),
            content: None,
            r#type: None,
            start_at: None,
            due_at: None,
            params: None,
        }))
        .await;
        let cancelled = t
            .mytodo_cancel(Parameters(MytodoIdRequest { todo_id: 1 }))
            .await;
        assert!(
            cancelled.starts_with("✖️ 已取消待辦 #1\n取消這項\n狀態：已取消"),
            "actual:\n{cancelled}"
        );
        assert!(cancelled.ends_with(RELAY), "actual:\n{cancelled}");
    }

    #[tokio::test]
    async fn todo_card_空欄位省略() {
        let t = tools().await;
        let card = t.mytodo_add(Parameters(add_req("純待辦"))).await;
        let lines: Vec<&str> = card.lines().collect();
        assert_eq!(
            lines,
            vec![
                "✅ 已新增待辦 #1",
                "純待辦",
                "狀態：未開始",
                "【回覆指示】把上方卡片原樣傳給使用者，最多在卡片後補一句話。",
            ],
            "空欄位應全部省略，只留狀態：\n{card}"
        );
    }

    #[tokio::test]
    async fn todo_card_參數行與缺少參數行() {
        let t = tools().await;
        let connector = t
            .store
            .insert_connector(&crate::db::todo_sync::ConnectorWrite {
                name: "TestConn".into(),
                enabled: true,
                url: "http://localhost:9999".into(),
                token: "token".into(),
                create_tool: "create_task".into(),
                create_args: serde_json::json!({}),
                id_path: "id".into(),
                update_tool: None,
                update_args: None,
                status_map: crate::todo_sync::StatusMap {
                    open: None,
                    doing: None,
                    done: None,
                    cancelled: None,
                },
                params: vec![
                    crate::db::todo_sync::ConnectorParam {
                        name: "assignee".into(),
                        label: "指派人".into(),
                        description: "".into(),
                        required: true,
                        default: None,
                    },
                    crate::db::todo_sync::ConnectorParam {
                        name: "priority".into(),
                        label: "優先級".into(),
                        description: "".into(),
                        required: false,
                        default: None,
                    },
                    crate::db::todo_sync::ConnectorParam {
                        name: "project".into(),
                        label: "專案".into(),
                        description: "".into(),
                        required: true,
                        default: Some("預設專案".into()),
                    },
                ],
            })
            .await
            .unwrap();
        let type_id = t.store.add_todo_type("工作").await.unwrap();
        t.store
            .update_todo_type(type_id, None, None, Some(Some(connector)))
            .await
            .unwrap();

        // 案例 A：缺必填參數（assignee 缺值、project 有預設不缺值）且無填參數
        let mut req_a = add_req("報價單");
        req_a.r#type = Some("工作".into());
        let card_a = t.mytodo_add(Parameters(req_a)).await;
        assert!(
            card_a.contains("⚠️ 缺少參數：指派人（補上後才會同步）"),
            "缺必填參數時應警告：\n{card_a}"
        );
        assert!(
            !card_a.lines().any(|l| l.starts_with("參數：")),
            "未填參數時不應有參數行：\n{card_a}"
        );

        // 案例 B：補上必填參數與選填參數
        let card_b = t
            .mytodo_update(Parameters(MytodoUpdateRequest {
                todo_id: 1,
                title: None,
                content: None,
                r#type: None,
                start_at: None,
                due_at: None,
                params: Some(std::collections::HashMap::from([
                    ("assignee".into(), "小明".into()),
                    ("priority".into(), "高".into()),
                ])),
            }))
            .await;
        assert!(
            card_b.contains("參數：指派人 小明、優先級 高"),
            "有填參數時應顯示參數行：\n{card_b}"
        );
        assert!(
            !card_b.contains("⚠️ 缺少參數"),
            "必填參數補齊後不應有缺少警告：\n{card_b}"
        );
    }

    #[tokio::test]
    async fn todo_card_標題含_markdown_符號照字面顯示() {
        let t = tools().await;
        let card = t.mytodo_add(Parameters(add_req("*急* 報價_v2"))).await;
        assert!(card.starts_with("✅ 已新增待辦 #1"), "{card}");
        let lines: Vec<&str> = card.lines().collect();
        assert_eq!(lines[1], r"\*急\* 報價\_v2");
        let content = crate::chat::rich_message::resolve_rich_message_content(&card)
            .expect("resolve_rich_message_content 應成功");
        match content {
            crate::chat::rich_message::RichMessageContent::Markdown(text) => {
                assert!(
                    text.contains(r"\*急\* 報價\_v2"),
                    "markdown 應含跳脫後的標題：{text}"
                );
                use pulldown_cmark::{Event, Parser, Tag};
                let has_emphasis = Parser::new(&text)
                    .any(|ev| matches!(ev, Event::Start(Tag::Emphasis | Tag::Strong)));
                assert!(!has_emphasis, "跳脫後不應解析出 Emphasis / Strong 格式");
                let mut rendered = String::new();
                for ev in Parser::new(&text) {
                    if let Event::Text(chunk) = ev {
                        rendered.push_str(&chunk);
                    }
                }
                assert!(
                    rendered.contains("*急* 報價_v2"),
                    "markdown 解析後應還原出原始字面標題：{rendered}"
                );
            }
            _ => panic!("預期解析為 Markdown"),
        }
    }

    #[test]
    fn inbox_advice_dismiss_在工具名單內() {
        assert!(TOOL_NAMES.contains(&"inbox_advice_dismiss"));
        assert_eq!(TOOL_NAMES.len(), 40);
    }

    #[tokio::test]
    async fn inbox_advice_dismiss_流程與錯誤處理() {
        let t = tools().await;
        let id = seed_test_advice(&t, "sent", &["Q1"], None).await;

        let active_before = crate::inbox::advice_store::list_active_advice(t.store.pool())
            .await
            .unwrap();
        assert!(
            active_before.iter().any(|b| b.id == id),
            "初始應在活躍清單中"
        );

        let r = t
            .inbox_advice_dismiss(Parameters(InboxAdviceDismissRequest { advice_id: id }))
            .await;
        assert_eq!(r, format!("已略過建議 #{id}，可在收件匣的「已略過」還原。"));

        let active_after = crate::inbox::advice_store::list_active_advice(t.store.pool())
            .await
            .unwrap();
        assert!(
            !active_after.iter().any(|b| b.id == id),
            "略過後不應在活躍清單中"
        );

        crate::inbox::advice_store::restore_advice(t.store.pool(), id)
            .await
            .unwrap();
        let active_restored = crate::inbox::advice_store::list_active_advice(t.store.pool())
            .await
            .unwrap();
        assert!(
            active_restored.iter().any(|b| b.id == id),
            "還原後應重新列出"
        );

        let r_again = t
            .inbox_advice_dismiss(Parameters(InboxAdviceDismissRequest { advice_id: id }))
            .await;
        assert_eq!(
            r_again,
            format!("已略過建議 #{id}，可在收件匣的「已略過」還原。")
        );

        let r_repeat = t
            .inbox_advice_dismiss(Parameters(InboxAdviceDismissRequest { advice_id: id }))
            .await;
        assert_eq!(r_repeat, format!("錯誤：建議 #{id} 目前無法略過。"));

        let r_not_found = t
            .inbox_advice_dismiss(Parameters(InboxAdviceDismissRequest { advice_id: 99999 }))
            .await;
        assert_eq!(r_not_found, "錯誤：找不到建議 #99999。");

        let pending_id = seed_test_advice(&t, "pending_analysis", &["Q1"], None).await;
        let r_pending = t
            .inbox_advice_dismiss(Parameters(InboxAdviceDismissRequest {
                advice_id: pending_id,
            }))
            .await;
        assert_eq!(
            r_pending,
            format!("錯誤：建議 #{pending_id} 目前無法略過。")
        );
    }
}
