// Offline second-review reproduction: only temporary databases and fake delivery.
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

#[tokio::main]
async fn main() {
    let dir = std::env::temp_dir().join(format!("tb-independent-review2-{}", uuid::Uuid::new_v4()));
    std::fs::create_dir_all(&dir).unwrap();
    let store = Store::connect(dir.join("review.db")).await.unwrap();
    let now = Utc::now();
    let root = dir.join(".brain/inbox");
    for id in 1..=20 {
        telebrain::inbox::store::append_record(&root, &InboxRecord {
            message_id: id, chat_id: 111, thread_id: None, direction: Direction::In,
            from: Some("N".repeat(128)), date: (now - Duration::minutes(21-id)).to_rfc3339(),
            chat_title: None, thread_title: None,
            text: Some(if id == 1 { format!("ID: 20, {}", "x".repeat(1000)) } else { "x".repeat(1000) }),
            media: None, reply_to: None, status: None,
        }).unwrap();
    }
    let batches = select_advice_batches(&root, store.pool(), &[111], now, 3).await.unwrap();
    let batch = &batches[0];
    let missing: Vec<_> = batch.sources.iter().filter(|s| !batch.input_snapshot.contains(&format!("(ID: {}, inbound):", s.message_id))).map(|s|s.message_id).collect();
    println!("ANCHOR_CHECK: owned={}, missing actual headers={missing:?}", batch.sources.len());

    let mut config = Config::first_run_template();
    config.inbox.advice_enabled = true;
    config.inbox.user_client_configured = true;
    config.inbox.dm_whitelist = vec![InboxWhitelistEntry::new(222)];
    telebrain::telegram_user::session_store::write_empty_session_file(dir.join("telegram_user.session")).unwrap();
    let id = advice_store::create_batch(store.pool(), 222, "", "snapshot", config.chat.group_id, config.chat.home_thread_id, &[SourceRef::new(222, None, 1)]).await.unwrap().unwrap();
    advice_store::record_analysis_success(store.pool(), id, r#"{"decision":"suggest","summary":"scope","facts":[],"questions":["which mode?"],"next_step":"clarify"}"#).await.unwrap();
    sqlx::query("CREATE TRIGGER review_fail_sent BEFORE UPDATE ON inbox_advice_batches WHEN NEW.status = 'sent' BEGIN SELECT RAISE(FAIL, 'review injected write failure'); END").execute(store.pool()).await.unwrap();
    let deliverer = Arc::new(Deliverer(AtomicUsize::new(0)));
    let runner = AdviceRunner::new(root, store.pool().clone(), Arc::new(Analyzer), deliverer.clone());
    for tick in 0..4 {
        let result = runner.tick(now + Duration::minutes(tick * 10), &config).await;
        println!("DELIVERY_CHECK tick={tick}, returned_error={}", result.is_err());
    }
    let saved = advice_store::get_batch(store.pool(), id).await.unwrap().unwrap();
    let deliveries = deliverer.0.load(Ordering::SeqCst);
    println!("DELIVERY_CHECK: calls={deliveries}, persisted status={:?}, delivery_attempts={}", saved.status, saved.delivery_attempts);
    assert!(missing.is_empty() && deliveries <= 3, "review regressions remain: missing={missing:?}, sends={deliveries}");
}
