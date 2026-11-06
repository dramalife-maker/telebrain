// Independent review reproductions; each assertion specifies the required behavior.
use std::sync::{Arc, atomic::{AtomicUsize, Ordering}};
use chrono::{Duration, Utc};
use telebrain::config::{Config, InboxWhitelistEntry};
use telebrain::db::store::Store;
use telebrain::inbox::{Direction, InboxRecord};
use telebrain::inbox::advice::{AdviceAnalyzer, AdviceAnalysisResult, AdviceDeliverer, AdviceRunner, DeliveryOutcome, select_advice_batches};
use telebrain::inbox::advice_store::{self, AdviceBatchRecord, SourceRef};

struct Analyzer;
#[async_trait::async_trait]
impl AdviceAnalyzer for Analyzer {
    async fn analyze(&self, _: &str) -> Result<String, String> { panic!("unexpected analysis") }
}
struct Deliverer(AtomicUsize);
#[async_trait::async_trait]
impl AdviceDeliverer for Deliverer {
    async fn deliver_advice(&self, _: &AdviceBatchRecord, _: &AdviceAnalysisResult) -> DeliveryOutcome {
        self.0.fetch_add(1, Ordering::SeqCst);
        DeliveryOutcome::Delivered(99)
    }
}
async fn env() -> (std::path::PathBuf, Store, Config) {
    let dir = std::env::temp_dir().join(format!("tb-independent-review-{}", uuid::Uuid::new_v4()));
    std::fs::create_dir_all(&dir).unwrap();
    let store = Store::connect(dir.join("review.db")).await.unwrap();
    let mut config = Config::first_run_template();
    config.inbox.advice_enabled = true;
    config.inbox.user_client_configured = true;
    config.inbox.dm_whitelist = vec![InboxWhitelistEntry::new(111)];
    (dir, store, config)
}
async fn ready(store: &Store, config: &Config) -> i64 {
    let id = advice_store::create_batch(store.pool(), 111, "", "snapshot", config.chat.group_id, config.chat.home_thread_id, &[SourceRef::new(111, None, 1)]).await.unwrap().unwrap();
    advice_store::record_analysis_success(store.pool(), id, r#"{"decision":"suggest","summary":"scope","facts":[],"questions":["which mode?"],"next_step":"clarify"}"#).await.unwrap();
    id
}

#[tokio::test]
async fn review_all_claimed_anchors_are_in_analyzed_snapshot() {
    let (dir, store, _) = env().await;
    let root = dir.join(".brain/inbox");
    let now = Utc::now();
    for id in 1..=20 {
        telebrain::inbox::store::append_record(&root, &InboxRecord {
            message_id: id, chat_id: 111, thread_id: None, direction: Direction::In,
            from: Some("client".into()), date: (now - Duration::minutes(21-id)).to_rfc3339(),
            chat_title: None, thread_title: None, text: Some("x".repeat(1000)),
            media: None, reply_to: None, status: None,
        }).unwrap();
    }
    let batches = select_advice_batches(&root, store.pool(), &[111], now, 3).await.unwrap();
    let b = &batches[0];
    let missing: Vec<_> = b.sources.iter().filter(|s| !b.input_snapshot.contains(&format!("ID: {},",s.message_id))).map(|s|s.message_id).collect();
    assert!(missing.is_empty(), "owned sources absent from model input: {missing:?}; owned={}", b.sources.len());
}

#[tokio::test]
async fn review_missing_session_must_suppress_delivery() {
    let (dir, store, config) = env().await;
    ready(&store, &config).await;
    assert!(!dir.join("telegram_user.session").exists());
    let deliverer = Arc::new(Deliverer(AtomicUsize::new(0)));
    let runner = AdviceRunner::new(dir.join(".brain/inbox"), store.pool().clone(), Arc::new(Analyzer), deliverer.clone());
    let count = runner.tick(Utc::now(), &config).await.unwrap();
    assert_eq!(count, 0, "delivered despite absent user-client session; calls={}", deliverer.0.load(Ordering::SeqCst));
}

#[tokio::test]
async fn review_delivery_commit_failure_must_not_report_success() {
    let (dir, store, config) = env().await;
    let id = ready(&store, &config).await;
    sqlx::query("CREATE TRIGGER review_fail_sent BEFORE UPDATE ON inbox_advice_batches WHEN NEW.status = 'sent' BEGIN SELECT RAISE(FAIL, 'review injected write failure'); END").execute(store.pool()).await.unwrap();
    let deliverer = Arc::new(Deliverer(AtomicUsize::new(0)));
    let runner = AdviceRunner::new(dir.join(".brain/inbox"), store.pool().clone(), Arc::new(Analyzer), deliverer.clone());
    let result = runner.tick(Utc::now(), &config).await;
    let saved = advice_store::get_batch(store.pool(), id).await.unwrap().unwrap();
    assert!(result.is_err(), "tick reported {result:?}; persisted status={:?}, delivery_calls={}",saved.status,deliverer.0.load(Ordering::SeqCst));
}
