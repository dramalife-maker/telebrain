use std::path::PathBuf;
use std::sync::Arc;

use futures::future::BoxFuture;

/// 「套用並重啟」的動作。回傳 Err 的訊息會原樣顯示在設定頁上；
/// 成功時完整 runtime 已在同一 process 內重建（見 `main.rs`）。
pub type ApplyCallback = Arc<dyn Fn() -> BoxFuture<'static, Result<(), String>> + Send + Sync>;

#[derive(Clone)]
pub struct SettingsState {
    /// 讀寫目標；啟動時決定，之後不變。
    pub config_path: Arc<PathBuf>,
    /// 本 process 目前佔用的 MCP listen 位址；port 檢查與儲存驗證對它豁免
    /// （apply 會先收工再重建，相同位址合法）。設定模式下為 None。
    pub bound_by_us: Option<(String, u16)>,
    pub apply: ApplyCallback,
}
