//! Telegram user client（MTProto）登入與 session。

pub mod auth;
pub mod grammers_login;
pub mod receive;
pub mod session_store;
pub mod supervision;
pub mod test_feed;

pub use auth::{
    LoginBackend, LoginBackendKind, LoginError, LoginStep, MockLoginBackend, SignInOutcome,
    UnimplementedLoginBackend, persist_session_file,
};
pub use grammers_login::{ERR_INVALID_CODE, ERR_SIGN_UP_REQUIRED, GrammersLoginBackend};
pub use receive::{
    BotUserIdProvider, DialogSnapshot, LiveMtprotoClient, MtprotoDocumentFetch, ObservedMessage,
    OperatorIdentity, ReceiveDeps, ReceiveHub, ReceiveLoopFlags, should_start_receive,
    should_start_receive_with_feed, spawn_receive_if_ready, try_append_observed,
};
pub use supervision::{
    DEFAULT_FAILURE_BUDGET, SessionSupervisor, SupervisionEvent, disable_inbox_for_relogin,
    should_alert,
};
pub use test_feed::FeedUpdateSource;
