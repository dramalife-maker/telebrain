//! 內建設定頁與設定 API。
//!
//! 前端靜態檔位於 `src/static/`，以 `rust-embed` 提供。API 為同 origin 的 REST 端點。
//! 設定路由一律不掛 MCP 的 bearer middleware（瀏覽器沒有 token）；防 DNS rebinding
//! 改用 same-origin 檢查（Origin 的 authority 必須等於 Host），listener 一律只綁 127.0.0.1。

use axum::Router;

pub use crate::schedule_draft::ScheduleDrafter;

mod events;
mod handlers;
mod non_db;
mod setup_detect;
mod state;

pub use events::{EventHub, install_update_hook};

pub use state::{
    AdviceDiscussionHandle, ApplyCallback, LoginBackendFactory, PendingUserLogin,
    ReceiveHealthProvider, RecentDialogsProvider, RuntimeMode, RuntimeStatus, SettingsState,
    default_login_backend_factory, default_receive_health_provider,
    default_recent_dialogs_provider,
};

#[doc(hidden)]
pub use handlers::router_with_telegram_api;

pub(crate) use handlers::same_origin_guard;

/// 設定頁與 API 的 router。掛進既有 MCP axum instance 時要放在 auth
/// middleware 之外（見 `mcp/server.rs`）。
pub fn router(state: SettingsState) -> Router {
    non_db::spawn_for_state(&state);
    handlers::router(state)
}

#[cfg(test)]
mod tests;
