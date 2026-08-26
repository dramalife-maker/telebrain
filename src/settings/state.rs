use std::path::PathBuf;
use std::sync::{Arc, Mutex};
use std::time::Instant;

use futures::future::BoxFuture;
use serde::Serialize;
use sqlx::sqlite::SqlitePool;

use crate::db::store::Store;

/// 「套用並重啟」的動作。回傳 Err 的訊息會原樣顯示在設定頁上；
/// 成功時完整 runtime 已在同一 process 內重建（見 `main.rs`）。
pub type ApplyCallback = Arc<dyn Fn() -> BoxFuture<'static, Result<(), String>> + Send + Sync>;

/// supervise 目前處於設定模式或完整 runtime；狀態 API 只反映這一層。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize)]
#[serde(rename_all = "snake_case")]
pub enum RuntimeMode {
    Setup,
    Running,
}

/// `GET /api/status` 的快照；`reason` 僅設定模式有值。
#[derive(Debug, Clone)]
pub struct RuntimeStatus {
    pub mode: RuntimeMode,
    pub reason: Option<String>,
}

impl RuntimeStatus {
    pub fn setup(reason: impl Into<String>) -> Self {
        Self {
            mode: RuntimeMode::Setup,
            reason: Some(reason.into()),
        }
    }

    pub fn running() -> Self {
        Self {
            mode: RuntimeMode::Running,
            reason: None,
        }
    }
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
    /// 本 listener／state 建立時刻；`uptime_seconds` 由此起算，setup→running 不重置。
    pub started_at: Instant,
    /// 完整 runtime 的 DB；設定模式為 None，記憶／專案／session／排程／模型 API 此時回 503。
    pub store: Option<Arc<Store>>,
}
