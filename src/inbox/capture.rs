//! Inbox 擷取入口；無有效 session 時為 no-op。

use std::path::Path;

use crate::config::InboxConfig;
use crate::inbox::gate::inbox_active;

/// 嘗試處理一則 user-client 訊息。回傳是否實際寫入 JSONL。
///
/// 無有效 session 時一律 `false`（不寫檔、不報錯）。
pub fn try_capture(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    _append: impl FnOnce(),
) -> bool {
    if !inbox_active(config, session_file) {
        return false;
    }
    _append();
    true
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::InboxConfig;
    use crate::inbox::gate::session_file_path;
    use std::sync::atomic::{AtomicBool, Ordering};

    #[test]
    fn capture_is_noop_without_session() {
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        let wrote = AtomicBool::new(false);
        let ok = try_capture(&config, "missing-session-file", || {
            wrote.store(true, Ordering::SeqCst);
        });
        assert!(!ok);
        assert!(!wrote.load(Ordering::SeqCst));
    }

    #[test]
    fn capture_runs_append_when_active() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-capture-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        crate::inbox::gate::write_session_file_for_tests(&path);
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        let wrote = AtomicBool::new(false);
        let ok = try_capture(&config, &path, || {
            wrote.store(true, Ordering::SeqCst);
        });
        assert!(ok);
        assert!(wrote.load(Ordering::SeqCst));
    }
}
