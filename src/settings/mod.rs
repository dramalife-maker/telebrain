//! 內建設定頁與設定 API。
//!
//! 對應 openspec change `add-settings-web-ui`：單檔 HTML 以 `include_str!`
//! 內嵌，API 為同 origin 的 REST 端點。設定路由一律不掛 MCP 的 bearer
//! middleware（瀏覽器沒有 token）；防 DNS rebinding 改用 same-origin
//! 檢查（Origin 的 authority 必須等於 Host），listener 一律只綁 127.0.0.1。

use axum::Router;

mod handlers;
mod state;

pub use state::{
    ApplyCallback, LoginBackendFactory, PendingUserLogin, RecentDialogsProvider,
    ReceiveHealthProvider, RuntimeMode, RuntimeStatus, SettingsState,
    default_login_backend_factory, default_receive_health_provider,
    default_recent_dialogs_provider,
};

/// 設定頁與 API 的 router。掛進既有 MCP axum instance 時要放在 auth
/// middleware 之外（見 `mcp/server.rs`）。
pub fn router(state: SettingsState) -> Router {
    handlers::router(state)
}

const PAGE_HTML: &str = include_str!("page.html");

#[cfg(test)]
mod tests;
