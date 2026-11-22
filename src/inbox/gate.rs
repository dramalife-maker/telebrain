//! Inbox 總開關：有效 user-client session 才啟用擷取與 digest。

use std::path::{Path, PathBuf};

use crate::config::InboxConfig;

/// 相對資料目錄的 session 檔名（grammers 可重開格式）。
pub const USER_CLIENT_SESSION_FILE: &str = "telegram_user.session";

/// `data_dir` 底下的 user-client session 路徑。
pub fn session_file_path(data_dir: impl AsRef<Path>) -> PathBuf {
    data_dir.as_ref().join(USER_CLIENT_SESSION_FILE)
}

/// 檔案是否為 grammers 可重開的 telebrain session（拒絕舊 mock 純文字 blob）。
pub fn is_grammers_session_file(path: impl AsRef<Path>) -> bool {
    crate::telegram_user::session_store::is_grammers_session_file(path)
}

/// 設定旗標為真且本機有 grammers 可開 session 時，inbox 擷取／digest 才啟用。
///
/// `TELEBRAIN_INBOX_TEST_FEED_URL` 已設定時：不要求 session 檔，但仍要求
/// `user_client_configured`。
pub fn inbox_active(config: &InboxConfig, session_file: impl AsRef<Path>) -> bool {
    inbox_active_with_feed(
        config,
        session_file,
        crate::inbox::test_feed::inbox_test_feed_configured(),
    )
}

/// 與 [`inbox_active`] 相同，但由呼叫端傳入是否處於 feed 覆寫。
pub fn inbox_active_with_feed(
    config: &InboxConfig,
    session_file: impl AsRef<Path>,
    feed_override: bool,
) -> bool {
    if !config.user_client_configured {
        return false;
    }
    if feed_override {
        return true;
    }
    is_grammers_session_file(session_file)
}

/// 測試用：寫入通過 [`is_grammers_session_file`] 的 session 檔。
#[cfg(test)]
pub fn write_session_file_for_tests(path: impl AsRef<Path>) {
    crate::telegram_user::session_store::write_empty_session_file(path).unwrap();
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::InboxConfig;

    #[test]
    fn no_session_keeps_inbox_off() {
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        let missing =
            std::env::temp_dir().join(format!("telebrain-no-session-{}", uuid::Uuid::new_v4()));
        assert!(!inbox_active(&config, &missing));
    }

    #[test]
    fn flag_off_keeps_inbox_off_even_with_file() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-inbox-flag-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        write_session_file_for_tests(&path);
        let config = InboxConfig {
            user_client_configured: false,
            ..InboxConfig::default()
        };
        assert!(!inbox_active(&config, &path));
    }

    #[test]
    fn valid_session_enables_inbox() {
        let dir = std::env::temp_dir().join(format!("telebrain-inbox-on-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        write_session_file_for_tests(&path);
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        assert!(inbox_active(&config, &path));
    }

    #[test]
    fn mock_blob_is_not_a_valid_production_session() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-mock-blob-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = session_file_path(&dir);
        std::fs::write(&path, b"mock-session:12345:+886900000000").unwrap();
        assert!(!is_grammers_session_file(&path));
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        assert!(!inbox_active_with_feed(&config, &path, false));
    }

    #[test]
    fn feed_override_enables_without_session() {
        let missing = std::env::temp_dir().join(format!(
            "telebrain-feed-no-session-{}",
            uuid::Uuid::new_v4()
        ));
        let config = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        assert!(inbox_active_with_feed(&config, &missing, true));
    }

    #[test]
    fn feed_override_still_requires_user_client_configured() {
        let missing =
            std::env::temp_dir().join(format!("telebrain-feed-flag-off-{}", uuid::Uuid::new_v4()));
        let config = InboxConfig {
            user_client_configured: false,
            ..InboxConfig::default()
        };
        assert!(!inbox_active_with_feed(&config, &missing, true));
    }
}
