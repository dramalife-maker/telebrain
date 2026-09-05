//! 白名單：DM／群組分開；空＝不聽。

use crate::config::InboxConfig;

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum ChatKind {
    Dm,
    Group,
}

/// 該 chat 是否允許寫入 inbox JSONL（尚未套用群組 mention 門檻）。
pub fn is_whitelisted(config: &InboxConfig, kind: ChatKind, chat_id: i64) -> bool {
    let list = match kind {
        ChatKind::Dm => &config.dm_whitelist,
        ChatKind::Group => &config.group_whitelist,
    };
    list.iter().any(|entry| entry.chat_id == chat_id)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::{InboxConfig, InboxWhitelistEntry};

    #[test]
    fn empty_dm_whitelist_listens_to_nothing() {
        let config = InboxConfig::default();
        assert!(config.dm_whitelist.is_empty());
        assert!(!is_whitelisted(&config, ChatKind::Dm, 111));
    }

    #[test]
    fn whitelisted_dm_is_captured() {
        let config = InboxConfig {
            dm_whitelist: vec![InboxWhitelistEntry::new(111)],
            ..InboxConfig::default()
        };
        assert!(is_whitelisted(&config, ChatKind::Dm, 111));
        assert!(!is_whitelisted(&config, ChatKind::Dm, 222));
    }

    #[test]
    fn listen_gating_ignores_label() {
        let with_label = InboxConfig {
            dm_whitelist: vec![InboxWhitelistEntry::with_label(111, "小美")],
            ..InboxConfig::default()
        };
        let without_label = InboxConfig {
            dm_whitelist: vec![InboxWhitelistEntry::new(111)],
            ..InboxConfig::default()
        };
        assert_eq!(
            is_whitelisted(&with_label, ChatKind::Dm, 111),
            is_whitelisted(&without_label, ChatKind::Dm, 111)
        );
        assert!(is_whitelisted(&with_label, ChatKind::Dm, 111));
    }

    #[test]
    fn group_whitelist_is_independent_of_dm_whitelist() {
        let config = InboxConfig {
            dm_whitelist: vec![],
            group_whitelist: vec![InboxWhitelistEntry::new(222)],
            ..InboxConfig::default()
        };
        assert!(!is_whitelisted(&config, ChatKind::Dm, 111));
        assert!(is_whitelisted(&config, ChatKind::Group, 222));
    }
}
