//! Inbox 秘書：可選 user-client 擷取、digest、狀態。
//!
//! 無有效 user-client session 時整包關閉；既有 bot／brain 路徑不受影響。

pub mod actions;
pub mod advice;
mod advice_agent;
pub mod advice_store;
pub mod advice_thread;
pub mod candidate_store;
pub mod candidates;
pub mod capture;
pub mod classifier;
pub mod confirm;
pub mod digest;
pub mod gate;
pub mod mention;
pub mod names;
pub mod pipeline;
pub mod record;
pub mod runtime;
pub mod schedule;
pub mod sink;
pub mod store;
pub mod summary;
pub mod test_feed;
pub mod whitelist;

pub use advice::{AcpAdviceAnalyzer, AdviceDeliverer, AdviceRunner, DeliveryOutcome};
pub use gate::{inbox_active, is_grammers_session_file, session_file_path};
pub use record::{Direction, InboxRecord, MediaMeta, normalize_thread_id, thread_key};
pub use runtime::{inbox_root, legacy_inbox_root, migrate_legacy_inbox_if_needed};
pub use test_feed::{
    TELEBRAIN_INBOX_TEST_FEED_URL_ENV, inbox_test_feed_url_from_env, parse_inbox_test_feed_url,
};
