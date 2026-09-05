//! User-client 連線監督：短暫失敗重試，超過預算則停用 inbox 並告警。

use crate::config::InboxConfig;

/// 預設連續失敗次數上限（含首次失敗）。
pub const DEFAULT_FAILURE_BUDGET: u32 = 3;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum SupervisionEvent {
    /// 連線成功；計數歸零，不告警。
    Recovered,
    /// 仍在預算內的失敗；inbox 維持可啟用狀態。
    TransientFailure { failures: u32 },
    /// 超過預算：應停用 inbox、告警、設定頁標需重登。
    Exhausted,
}

#[derive(Debug, Clone)]
pub struct SessionSupervisor {
    failures: u32,
    budget: u32,
}

impl SessionSupervisor {
    pub fn new(budget: u32) -> Self {
        Self {
            failures: 0,
            budget: budget.max(1),
        }
    }

    pub fn with_default_budget() -> Self {
        Self::new(DEFAULT_FAILURE_BUDGET)
    }

    pub fn failures(&self) -> u32 {
        self.failures
    }

    /// 記錄一次成功連線／授權。
    pub fn note_success(&mut self) -> SupervisionEvent {
        self.failures = 0;
        SupervisionEvent::Recovered
    }

    /// 記錄一次連線或授權失敗。
    pub fn note_failure(&mut self) -> SupervisionEvent {
        self.failures = self.failures.saturating_add(1);
        if self.failures >= self.budget {
            SupervisionEvent::Exhausted
        } else {
            SupervisionEvent::TransientFailure {
                failures: self.failures,
            }
        }
    }
}

/// 超過重試預算時套用的設定變更：關掉 configured 旗標（需重登）。
pub fn disable_inbox_for_relogin(config: &mut InboxConfig) {
    config.user_client_configured = false;
}

/// 是否應發送「需重登」告警（僅 Exhausted 時）。
pub fn should_alert(event: &SupervisionEvent) -> bool {
    matches!(event, SupervisionEvent::Exhausted)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn transient_failure_recovers_without_alert() {
        let mut s = SessionSupervisor::new(3);
        assert_eq!(
            s.note_failure(),
            SupervisionEvent::TransientFailure { failures: 1 }
        );
        assert!(!should_alert(&SupervisionEvent::TransientFailure {
            failures: 1
        }));
        assert_eq!(s.note_success(), SupervisionEvent::Recovered);
        assert_eq!(s.failures(), 0);
        let cfg = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        // 短暫失敗後恢復：不呼叫 disable
        assert!(cfg.user_client_configured);
    }

    #[test]
    fn exhausted_retries_disable_and_alert() {
        let mut s = SessionSupervisor::new(3);
        assert!(matches!(
            s.note_failure(),
            SupervisionEvent::TransientFailure { .. }
        ));
        assert!(matches!(
            s.note_failure(),
            SupervisionEvent::TransientFailure { .. }
        ));
        let ev = s.note_failure();
        assert_eq!(ev, SupervisionEvent::Exhausted);
        assert!(should_alert(&ev));
        let mut cfg = InboxConfig {
            user_client_configured: true,
            ..InboxConfig::default()
        };
        disable_inbox_for_relogin(&mut cfg);
        assert!(!cfg.user_client_configured);
        assert!(!crate::inbox::inbox_active(
            &cfg,
            std::env::temp_dir().join("any")
        ));
    }
}
