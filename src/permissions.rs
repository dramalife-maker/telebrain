//! D5 的權限決策核心。純函式，無 I/O。
//!
//! 對應 Python 版 `permissions.py`。三層策略：
//!   1. projects 表——沒註冊的路徑 in_scope=false
//!   2. 逐專案 writable，預設 false
//!   3. 這裡的動作分級
//!
//! 沒有獨立的 shell 旗標，`writable: true` 即可跑任意 shell。

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Action {
    Read,
    Write,
    Shell,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Trigger {
    Chat,
    Schedule,
}

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
pub enum Decision {
    Allow,
    Deny,
}

#[derive(Debug, Clone, Copy)]
pub struct Context {
    pub action: Action,
    pub trigger: Trigger,
    /// 目標專案的 projects.writable。
    pub writable: bool,
    /// 目標是 telebrain 自己的原始碼。
    pub is_self: bool,
    /// 目標路徑落在某個已註冊的專案裡。
    pub in_scope: bool,
}

impl Context {
    pub fn new(action: Action, trigger: Trigger, writable: bool) -> Self {
        Self {
            action,
            trigger,
            writable,
            is_self: false,
            in_scope: true,
        }
    }
}

pub fn decide(ctx: Context) -> Decision {
    if !ctx.in_scope {
        return Decision::Deny;
    }

    if ctx.action == Action::Read {
        return Decision::Allow;
    }

    // 改自己：硬編特例，不看 writable。
    if ctx.is_self {
        if ctx.trigger == Trigger::Schedule {
            return Decision::Deny;
        }
        return Decision::Allow;
    }

    if ctx.writable {
        return Decision::Allow;
    }

    // writable=false。
    if ctx.action == Action::Write {
        return Decision::Deny;
    }

    if ctx.trigger != Trigger::Chat {
        return Decision::Deny;
    }
    Decision::Allow
}

#[cfg(test)]
mod tests {
    use super::*;

    fn ctx(action: Action, trigger: Trigger, writable: bool) -> Context {
        Context::new(action, trigger, writable)
    }

    const ACTIONS: [Action; 3] = [Action::Read, Action::Write, Action::Shell];
    const TRIGGERS: [Trigger; 2] = [Trigger::Chat, Trigger::Schedule];

    #[test]
    fn 未註冊路徑一律拒絕() {
        for &action in &ACTIONS {
            for &trigger in &TRIGGERS {
                for &writable in &[true, false] {
                    let mut c = ctx(action, trigger, writable);
                    c.in_scope = false;
                    assert_eq!(decide(c), Decision::Deny);
                }
            }
        }
    }

    #[test]
    fn 讀取永遠放行() {
        for &trigger in &TRIGGERS {
            for &writable in &[true, false] {
                assert_eq!(
                    decide(ctx(Action::Read, trigger, writable)),
                    Decision::Allow
                );
            }
        }
    }

    #[test]
    fn 可寫專案自動放行() {
        for &action in &[Action::Write, Action::Shell] {
            for &trigger in &TRIGGERS {
                assert_eq!(decide(ctx(action, trigger, true)), Decision::Allow);
            }
        }
    }

    #[test]
    fn 唯讀專案不准改檔() {
        assert_eq!(
            decide(ctx(Action::Write, Trigger::Chat, false)),
            Decision::Deny
        );
    }

    #[test]
    fn 唯讀專案排程時不准改檔() {
        assert_eq!(
            decide(ctx(Action::Write, Trigger::Schedule, false)),
            Decision::Deny
        );
    }

    #[test]
    fn 唯讀專案聊天時跑指令放行() {
        assert_eq!(
            decide(ctx(Action::Shell, Trigger::Chat, false)),
            Decision::Allow
        );
    }

    #[test]
    fn 唯讀專案排程時跑指令直接拒絕() {
        assert_eq!(
            decide(ctx(Action::Shell, Trigger::Schedule, false)),
            Decision::Deny
        );
    }

    #[test]
    fn 改自己聊天時一律放行() {
        for &action in &[Action::Write, Action::Shell] {
            for &writable in &[true, false] {
                let mut c = ctx(action, Trigger::Chat, writable);
                c.is_self = true;
                assert_eq!(decide(c), Decision::Allow);
            }
        }
    }

    #[test]
    fn 改自己排程時一律拒絕() {
        for &action in &[Action::Write, Action::Shell] {
            for &writable in &[true, false] {
                let mut c = ctx(action, Trigger::Schedule, writable);
                c.is_self = true;
                assert_eq!(decide(c), Decision::Deny);
            }
        }
    }

    #[test]
    fn 改自己仍可讀取() {
        let mut c = ctx(Action::Read, Trigger::Chat, false);
        c.is_self = true;
        assert_eq!(decide(c), Decision::Allow);
    }

    #[test]
    fn decision_table_without_bypass() {
        let cases = [
            (
                false,
                Action::Shell,
                Trigger::Chat,
                false,
                true,
                Decision::Allow,
            ),
            (
                false,
                Action::Write,
                Trigger::Chat,
                true,
                true,
                Decision::Allow,
            ),
            (
                false,
                Action::Write,
                Trigger::Schedule,
                true,
                true,
                Decision::Deny,
            ),
            (
                false,
                Action::Write,
                Trigger::Chat,
                false,
                true,
                Decision::Deny,
            ),
            (
                false,
                Action::Shell,
                Trigger::Schedule,
                false,
                true,
                Decision::Deny,
            ),
            (
                false,
                Action::Shell,
                Trigger::Chat,
                false,
                false,
                Decision::Deny,
            ),
        ];
        for (writable, action, trigger, is_self, in_scope, expected) in cases {
            let mut c = ctx(action, trigger, writable);
            c.is_self = is_self;
            c.in_scope = in_scope;
            assert_eq!(
                decide(c),
                expected,
                "writable={writable:?} action={action:?} trigger={trigger:?} is_self={is_self} in_scope={in_scope}"
            );
        }
    }
}
