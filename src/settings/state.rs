use std::path::PathBuf;
use std::sync::atomic::AtomicBool;
use std::sync::{Arc, Mutex};
use std::time::Instant;

use futures::future::BoxFuture;
use serde::Serialize;
use sqlx::sqlite::SqlitePool;

use crate::db::store::Store;
use crate::schedule_draft::ScheduleDrafter;
use crate::telegram_user::{GrammersLoginBackend, LoginBackend};
use crate::todo_sync::suggest::ConnectorSuggester;

use super::EventHub;

/// 「套用並重啟」的動作。回傳 Err 的訊息會原樣顯示在設定頁上；
/// 成功時完整 runtime 已在同一 process 內重建（見 `main.rs`）。
pub type ApplyCallback = Arc<dyn Fn() -> BoxFuture<'static, Result<(), String>> + Send + Sync>;

/// 建立一輪 user-client 登入後端（測試可注入 mock）。
pub type LoginBackendFactory = Arc<dyn Fn() -> Box<dyn LoginBackend> + Send + Sync>;

/// 已連線時列出最近對話（設定頁白名單挑選）；未接 MTProto 時預設空列表。
pub type RecentDialogsProvider = Arc<dyn Fn() -> Vec<serde_json::Value> + Send + Sync>;

/// 收訊健康快照（settings status）；未接收訊時回預設空值。
pub type ReceiveHealthProvider = Arc<dyn Fn() -> serde_json::Value + Send + Sync>;

pub fn default_login_backend_factory() -> LoginBackendFactory {
    Arc::new(|| Box::new(GrammersLoginBackend::new()) as Box<dyn LoginBackend>)
}

pub fn default_recent_dialogs_provider() -> RecentDialogsProvider {
    Arc::new(Vec::new)
}

pub fn default_receive_health_provider() -> ReceiveHealthProvider {
    Arc::new(|| {
        serde_json::json!({
            "receive_active": false,
            "last_update_at": null,
            "stall_reconnect_count": 0
        })
    })
}

/// 進行中的 user-client 登入。
pub struct PendingUserLogin {
    pub backend: Box<dyn LoginBackend>,
    /// 本輪登入使用的 api_id（授權成功後寫入設定）。
    pub api_id: i32,
    /// 本輪登入使用的 api_hash（授權成功後寫入設定）。
    pub api_hash: String,
}

/// supervise 目前處於設定模式或完整 runtime；狀態 API 只反映這一層。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum RuntimeMode {
    Setup,
    Running,
}

/// `GET /api/status` 的快照；`reason` 僅設定模式有值。
#[derive(Clone)]
pub struct RuntimeStatus {
    pub mode: RuntimeMode,
    pub reason: Option<String>,
    pub schedule_drafter: Option<Arc<dyn ScheduleDrafter>>,
    pub schedule_draft_running: Arc<AtomicBool>,
    pub schedule_draft_timeout: std::time::Duration,
    pub inbox_accept_timeout: std::time::Duration,
}

impl std::fmt::Debug for RuntimeStatus {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("RuntimeStatus")
            .field("mode", &self.mode)
            .field("reason", &self.reason)
            .finish()
    }
}

impl RuntimeStatus {
    pub fn setup(reason: impl Into<String>) -> Self {
        Self {
            mode: RuntimeMode::Setup,
            reason: Some(reason.into()),
            schedule_drafter: None,
            schedule_draft_running: Arc::new(AtomicBool::new(false)),
            schedule_draft_timeout: std::time::Duration::from_secs(120),
            inbox_accept_timeout: std::time::Duration::from_secs(120),
        }
    }

    pub fn running() -> Self {
        Self {
            mode: RuntimeMode::Running,
            reason: None,
            schedule_drafter: None,
            schedule_draft_running: Arc::new(AtomicBool::new(false)),
            schedule_draft_timeout: std::time::Duration::from_secs(120),
            inbox_accept_timeout: std::time::Duration::from_secs(120),
        }
    }

    pub fn with_schedule_drafter(mut self, drafter: Arc<dyn ScheduleDrafter>) -> Self {
        self.schedule_drafter = Some(drafter);
        self
    }

    pub fn mark_running(&mut self) {
        self.mode = RuntimeMode::Running;
        self.reason = None;
    }
}

/// 建議討論的執行期操作（發送 bot 訊息、排入大腦處理、查詢忙碌）。
#[async_trait::async_trait]
pub trait AdviceDiscussionHandle: Send + Sync {
    /// bot 在主場送出一則回覆訊息，回傳送出的 Telegram 訊息 id。
    async fn send_bot_message(
        &self,
        chat_id: i64,
        thread_id: Option<i64>,
        reply_to_id: i64,
        text: &str,
    ) -> Result<i64, anyhow::Error>;

    /// 將合成的 IncomingMessage 推入 inbox_tx 排隊。
    fn queue_incoming(&self, msg: crate::chat::IncomingMessage) -> Result<(), anyhow::Error>;

    /// 檢查主場 session 是否正在處理中。
    async fn is_busy(&self, chat_id: i64, thread_id: Option<i64>) -> bool;
}

#[derive(Clone)]
pub struct SettingsState {
    /// SQLite 資料庫檔案路徑；決定 log 目錄位置，不再是設定的儲存來源本身。
    pub db_path: Arc<PathBuf>,
    /// 設定讀寫用的 pool；不論 setup／running 都存在（設定 API 在兩種模式下
    /// 都要能運作，尤其 setup 模式正是需要修正設定的時候）。
    pub settings_pool: SqlitePool,
    /// 本 process 目前佔用的 MCP listen 位址；port 檢查與儲存驗證對它豁免
    /// （apply 會先收工再重建，相同位址合法）。設定模式下為 None。
    pub bound_by_us: Option<(String, u16)>,
    pub apply: ApplyCallback,
    /// supervise 寫入、狀態 API 讀取。
    pub runtime: Arc<Mutex<RuntimeStatus>>,
    /// 已儲存但尚未由完整 runtime 載入；跨 listener 重建共用。
    pub settings_pending_apply: Arc<AtomicBool>,
    /// 本 listener／state 建立時刻；`uptime_seconds` 由此起算，setup→running 不重置。
    pub started_at: Instant,
    /// 完整 runtime 的 DB；設定模式為 None，記憶／專案／session／排程／模型 API 此時回 503。
    pub store: Option<Arc<Store>>,
    /// user-client 登入後端工廠。
    pub login_backend_factory: LoginBackendFactory,
    /// 進行中的 user-client 登入（同時間一輪）。
    pub pending_user_login: Arc<Mutex<Option<PendingUserLogin>>>,
    /// 已連線時的最近對話列表（設定頁挑選白名單）。
    pub recent_dialogs_provider: RecentDialogsProvider,
    /// 收訊 loop 健康（active／last_update／stall 重連次數）。
    pub receive_health_provider: ReceiveHealthProvider,
    /// Inbox 共用操作（add/dismiss/restore）與候選列表；未啟用或設定模式為 None。
    pub inbox_actions: Option<Arc<crate::inbox::actions::InboxActions>>,
    /// 建議討論處理 handle；設定模式為 None，討論送出接口此時回 503。
    pub advice_discussion_handle: Option<Arc<dyn AdviceDiscussionHandle>>,
    /// 連接器欄位建議。未裝上時建議端點回 503。
    pub connector_suggester: Option<Arc<dyn ConnectorSuggester>>,
    /// 控制台即時事件中心（SSE）。
    pub events: Arc<EventHub>,
}
