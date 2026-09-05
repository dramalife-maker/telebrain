//! 群組 mention／reply-to-operator 門檻。

/// 群組訊息是否應寫入 inbox（已通過白名單之後）。
pub fn group_message_eligible(
    mentions_operator: bool,
    replies_to_operator: bool,
) -> bool {
    mentions_operator || replies_to_operator
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn group_mention_is_captured() {
        assert!(group_message_eligible(true, false));
    }

    #[test]
    fn group_reply_to_operator_is_captured() {
        assert!(group_message_eligible(false, true));
    }

    #[test]
    fn group_message_without_mention_or_reply_is_ignored() {
        assert!(!group_message_eligible(false, false));
    }
}
