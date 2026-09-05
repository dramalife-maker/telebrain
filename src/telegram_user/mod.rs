//! Telegram user client（MTProto）登入與 session。

pub mod auth;
pub mod grammers_login;
pub mod session_store;
pub mod supervision;

pub use auth::{
    LoginBackend, LoginBackendKind, LoginError, LoginStep, MockLoginBackend, SignInOutcome,
    UnimplementedLoginBackend, persist_session_file,
};
pub use grammers_login::{GrammersLoginBackend, ERR_INVALID_CODE, ERR_SIGN_UP_REQUIRED};
pub use supervision::{
    DEFAULT_FAILURE_BUDGET, SessionSupervisor, SupervisionEvent, disable_inbox_for_relogin,
    should_alert,
};
