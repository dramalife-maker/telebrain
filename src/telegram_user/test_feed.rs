//! 契約測試收件匣 feed：長輪詢 HTTP 取得 [`ObservedMessage`]，不連 MTProto。

use std::collections::VecDeque;
use std::time::Duration;

use async_trait::async_trait;
use serde::Deserialize;
use tokio::task::JoinHandle;

use crate::inbox::test_feed::TELEBRAIN_INBOX_TEST_FEED_URL_ENV;
use crate::telegram_user::receive::{
    DialogSnapshot, LiveMtprotoClient, NextOutcome, ObservedMessage, OperatorIdentity,
    ReceiveError, ReceiveHub, UpdateSource,
};

/// `GET {base}/v1/operator` 的回應。
#[derive(Debug, Deserialize)]
struct OperatorResponse {
    user_id: i64,
    #[serde(default)]
    username: Option<String>,
}

/// `GET {base}/v1/updates?offset=&timeout=` 的回應。
#[derive(Debug, Deserialize)]
struct UpdatesResponse {
    #[serde(default)]
    messages: Vec<ObservedMessage>,
    next_offset: i64,
}

/// 長輪詢假／測試 feed；`live_client` 永遠為 `None`（大檔／recent dialogs 不可用）。
pub struct FeedUpdateSource {
    base: reqwest::Url,
    client: reqwest::Client,
    offset: i64,
    operator: Option<OperatorIdentity>,
    pending: VecDeque<ObservedMessage>,
}

impl FeedUpdateSource {
    pub fn new(base: reqwest::Url) -> Self {
        let host = base.host_str().unwrap_or("").to_string();
        tracing::warn!(
            host = %host,
            "{TELEBRAIN_INBOX_TEST_FEED_URL_ENV} 覆寫收件匣收訊"
        );
        Self {
            base,
            client: reqwest::Client::new(),
            offset: 0,
            operator: None,
            pending: VecDeque::new(),
        }
    }

    fn join(&self, path: &str) -> Result<reqwest::Url, ReceiveError> {
        self.base
            .join(path)
            .map_err(|err| ReceiveError::Message(format!("feed URL join: {err}")))
    }

    fn enrich_mentions(msg: &mut ObservedMessage, operator: &OperatorIdentity) {
        if !msg.is_group || msg.outgoing {
            return;
        }
        let Some(username) = operator.username.as_ref() else {
            return;
        };
        let needle = format!("@{username}").to_ascii_lowercase();
        let hit = msg
            .text
            .as_ref()
            .is_some_and(|text| text.to_ascii_lowercase().contains(&needle));
        if hit {
            msg.mentions_operator = true;
        }
    }
}

#[async_trait]
impl UpdateSource for FeedUpdateSource {
    async fn operator(&mut self) -> Result<OperatorIdentity, ReceiveError> {
        if let Some(op) = self.operator.clone() {
            return Ok(op);
        }
        let url = self.join("v1/operator")?;
        let response = self
            .client
            .get(url)
            .send()
            .await
            .map_err(|err| ReceiveError::Message(format!("feed operator: {err}")))?;
        if !response.status().is_success() {
            return Err(ReceiveError::Message(format!(
                "feed operator HTTP {}",
                response.status()
            )));
        }
        let body: OperatorResponse = response
            .json()
            .await
            .map_err(|err| ReceiveError::Message(format!("feed operator JSON: {err}")))?;
        let op = OperatorIdentity {
            user_id: body.user_id,
            username: body.username,
        };
        self.operator = Some(op.clone());
        Ok(op)
    }

    async fn list_dialogs(&mut self) -> Result<Vec<DialogSnapshot>, ReceiveError> {
        Err(ReceiveError::Message(
            "user client 不可用（inbox test feed 模式）".into(),
        ))
    }

    fn start_dialog_listing(&mut self, hub: ReceiveHub) -> JoinHandle<()> {
        hub.clear_dialogs();
        tokio::spawn(async {})
    }

    async fn next_message(&mut self, idle: Duration) -> Result<Option<NextOutcome>, ReceiveError> {
        if let Some(mut msg) = self.pending.pop_front() {
            if let Some(op) = self.operator.clone() {
                Self::enrich_mentions(&mut msg, &op);
            }
            return Ok(Some(NextOutcome::Message(Box::new(msg))));
        }

        let mut url = self.join("v1/updates")?;
        {
            let mut pairs = url.query_pairs_mut();
            pairs.append_pair("offset", &self.offset.to_string());
            pairs.append_pair("timeout", &idle.as_secs().max(1).to_string());
        }

        let response =
            match tokio::time::timeout(idle + Duration::from_secs(2), self.client.get(url).send())
                .await
            {
                Ok(Ok(response)) => response,
                Ok(Err(err)) => {
                    return Err(ReceiveError::Message(format!("feed updates: {err}")));
                }
                Err(_) => {
                    return Err(ReceiveError::Stall {
                        idle_secs: idle.as_secs(),
                    });
                }
            };
        if !response.status().is_success() {
            return Err(ReceiveError::Message(format!(
                "feed updates HTTP {}",
                response.status()
            )));
        }
        let body: UpdatesResponse = response
            .json()
            .await
            .map_err(|err| ReceiveError::Message(format!("feed updates JSON: {err}")))?;
        self.offset = body.next_offset;
        if body.messages.is_empty() {
            return Ok(Some(NextOutcome::Heartbeat));
        }
        let mut iter = body.messages.into_iter();
        let Some(mut first) = iter.next() else {
            return Ok(Some(NextOutcome::Heartbeat));
        };
        self.pending.extend(iter);
        if let Some(op) = self.operator.clone() {
            Self::enrich_mentions(&mut first, &op);
        }
        Ok(Some(NextOutcome::Message(Box::new(first))))
    }

    fn live_client(&self) -> Option<LiveMtprotoClient> {
        None
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use std::path::PathBuf;
    use std::sync::Arc;
    use std::sync::Mutex as StdMutex;
    use std::sync::atomic::{AtomicUsize, Ordering};

    use axum::Router;
    use axum::extract::{Query, State};
    use axum::routing::get;
    use serde::Deserialize;
    use serde_json::json;
    use tokio::sync::watch;

    use crate::config::InboxConfig;
    use crate::inbox::gate::{session_file_path, write_session_file_for_tests};
    use crate::inbox::runtime::inbox_root;
    use crate::inbox::store::chat_jsonl_path;
    use crate::telegram_user::receive::{
        LoopTuning, ReceiveDeps, ReceiveLoopEnd, ReceiveLoopFlags, run_receive_loop_with_append,
        try_append_observed_with_feed,
    };

    #[derive(Clone)]
    struct FakeFeedState {
        operator: OperatorIdentity,
        /// (offset after which message is visible, message)
        queued: Arc<StdMutex<Vec<(i64, ObservedMessage)>>>,
        polls: Arc<AtomicUsize>,
    }

    #[derive(Debug, Deserialize)]
    struct UpdatesQuery {
        offset: i64,
        #[serde(default)]
        timeout: u64,
    }

    async fn feed_operator(State(state): State<FakeFeedState>) -> axum::Json<serde_json::Value> {
        axum::Json(json!({
            "user_id": state.operator.user_id,
            "username": state.operator.username,
        }))
    }

    async fn feed_updates(
        State(state): State<FakeFeedState>,
        Query(query): Query<UpdatesQuery>,
    ) -> axum::Json<serde_json::Value> {
        state.polls.fetch_add(1, Ordering::SeqCst);
        let ready: Vec<ObservedMessage> = {
            let guard = state.queued.lock().unwrap();
            guard
                .iter()
                .filter(|(ready_at, _)| *ready_at <= query.offset)
                .map(|(_, msg)| msg.clone())
                .collect()
        };
        if ready.is_empty() && query.timeout > 0 {
            tokio::time::sleep(Duration::from_millis(50)).await;
        }
        let ready: Vec<ObservedMessage> = {
            let mut guard = state.queued.lock().unwrap();
            let mut out = Vec::new();
            guard.retain(|(ready_at, msg)| {
                if *ready_at <= query.offset {
                    out.push(msg.clone());
                    false
                } else {
                    true
                }
            });
            out
        };
        let next_offset = query.offset + i64::try_from(ready.len()).unwrap_or(0);
        axum::Json(json!({
            "messages": ready,
            "next_offset": next_offset,
        }))
    }

    async fn start_fake_feed(
        operator: OperatorIdentity,
        messages: Vec<(i64, ObservedMessage)>,
    ) -> (
        reqwest::Url,
        FakeFeedState,
        tokio::sync::oneshot::Sender<()>,
    ) {
        let state = FakeFeedState {
            operator,
            queued: Arc::new(StdMutex::new(messages)),
            polls: Arc::new(AtomicUsize::new(0)),
        };
        let app = Router::new()
            .route("/v1/operator", get(feed_operator))
            .route("/v1/updates", get(feed_updates))
            .with_state(state.clone());
        let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0))
            .await
            .unwrap();
        let addr = listener.local_addr().unwrap();
        let (shutdown_tx, shutdown_rx) = tokio::sync::oneshot::channel::<()>();
        tokio::spawn(async move {
            axum::serve(listener, app)
                .with_graceful_shutdown(async {
                    let _ = shutdown_rx.await;
                })
                .await
                .unwrap();
        });
        (
            reqwest::Url::parse(&format!("http://{addr}/")).unwrap(),
            state,
            shutdown_tx,
        )
    }

    fn temp_data_dir() -> PathBuf {
        let dir = std::env::temp_dir().join(format!("telebrain-feed-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    fn feed_config(dm: Vec<i64>, group: Vec<i64>) -> InboxConfig {
        // api 憑證僅滿足未設 feed 環境變數時的 should_start_receive；append 仍以 feed_override 測試。
        InboxConfig {
            user_client_configured: true,
            user_client_api_id: Some(1),
            user_client_api_hash: "hash".into(),
            dm_whitelist: dm
                .into_iter()
                .map(crate::config::InboxWhitelistEntry::new)
                .collect(),
            group_whitelist: group
                .into_iter()
                .map(crate::config::InboxWhitelistEntry::new)
                .collect(),
            ..InboxConfig::default()
        }
    }

    fn observed(
        message_id: i64,
        chat_id: i64,
        is_group: bool,
        text: &str,
        mentions: bool,
    ) -> ObservedMessage {
        ObservedMessage {
            message_id,
            chat_id,
            is_group,
            outgoing: false,
            from: Some("同事".into()),
            date: "2026-11-22T03:00:00+08:00".into(),
            chat_title: Some("工作群".into()),
            thread_id: None,
            thread_title: None,
            text: Some(text.into()),
            media_kind: None,
            media_file_name: None,
            reply_to: None,
            mentions_operator: mentions,
            replies_to_operator: false,
        }
    }

    #[tokio::test]
    async fn feed_appends_whitelisted_and_drops_others_then_stops() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        // 迴圈啟用：本測以 feed_override=true 的 append／should_start 路徑為準，仍寫 session
        // 以免未設環境變數時正式 should_start_receive 擋下。
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = feed_config(vec![], vec![-100777]);
        let operator = OperatorIdentity {
            user_id: 42,
            username: Some("alice".into()),
        };
        let (base, _feed, feed_shutdown) = start_fake_feed(
            operator,
            vec![
                (0, observed(1, -100777, true, "明天開會", true)),
                (0, observed(2, -100999, true, "外人", true)),
            ],
        )
        .await;

        let hub = ReceiveHub::new();
        let flags = ReceiveLoopFlags::default();
        let (shutdown_tx, shutdown_rx) = watch::channel(false);
        let source = FeedUpdateSource::new(base);
        assert!(source.live_client().is_none());

        let cfg = config.clone();
        let session2 = session.clone();
        let root2 = root.clone();
        let end = tokio::spawn(async move {
            run_receive_loop_with_append(
                source,
                ReceiveDeps {
                    load_config: move || cfg.clone(),
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session2,
                    inbox_root: root2,
                    hub,
                    flags,
                    shutdown: shutdown_rx,
                },
                LoopTuning {
                    queue_capacity: 8,
                    idle_timeout: Duration::from_millis(200),
                },
                |cfg, session, root, msg| {
                    try_append_observed_with_feed(cfg, session, root, msg, true)
                },
            )
            .await
        });

        let deadline = tokio::time::Instant::now() + Duration::from_secs(3);
        while tokio::time::Instant::now() < deadline {
            if chat_jsonl_path(&root, -100777).exists() {
                break;
            }
            tokio::time::sleep(Duration::from_millis(20)).await;
        }
        let body = std::fs::read_to_string(chat_jsonl_path(&root, -100777)).unwrap();
        assert!(body.contains("明天開會"), "body={body}");
        assert!(
            !chat_jsonl_path(&root, -100999).exists(),
            "non-whitelisted must not be written"
        );

        let _ = shutdown_tx.send(true);
        let end = end.await.unwrap();
        assert_eq!(end, ReceiveLoopEnd::ShutdownOrInactive);
        let _ = feed_shutdown.send(());
    }

    #[tokio::test]
    async fn feed_operator_username_enables_mention_gate() {
        let data = temp_data_dir();
        let session = session_file_path(&data);
        write_session_file_for_tests(&session);
        let root = inbox_root(&data);
        let config = feed_config(vec![], vec![-100777]);
        let operator = OperatorIdentity {
            user_id: 42,
            username: Some("alice".into()),
        };
        // mentions_operator=false；文字含 @alice → enrich 後應寫入。
        let (base, _feed, feed_shutdown) = start_fake_feed(
            operator,
            vec![(0, observed(3, -100777, true, "@alice 請看這則", false))],
        )
        .await;

        let hub = ReceiveHub::new();
        let flags = ReceiveLoopFlags::default();
        let (shutdown_tx, shutdown_rx) = watch::channel(false);
        let source = FeedUpdateSource::new(base);
        let cfg = config.clone();
        let session2 = session.clone();
        let root2 = root.clone();
        let end = tokio::spawn(async move {
            run_receive_loop_with_append(
                source,
                ReceiveDeps {
                    load_config: move || cfg.clone(),
                    persist_config: |_| {},
                    on_alert: || {},
                    session_file: session2,
                    inbox_root: root2,
                    hub,
                    flags,
                    shutdown: shutdown_rx,
                },
                LoopTuning {
                    queue_capacity: 8,
                    idle_timeout: Duration::from_millis(200),
                },
                |cfg, session, root, msg| {
                    try_append_observed_with_feed(cfg, session, root, msg, true)
                },
            )
            .await
        });

        let deadline = tokio::time::Instant::now() + Duration::from_secs(3);
        while tokio::time::Instant::now() < deadline {
            if chat_jsonl_path(&root, -100777).exists() {
                break;
            }
            tokio::time::sleep(Duration::from_millis(20)).await;
        }
        let body = std::fs::read_to_string(chat_jsonl_path(&root, -100777)).unwrap();
        assert!(body.contains("請看這則"), "body={body}");
        let _ = shutdown_tx.send(true);
        assert_eq!(end.await.unwrap(), ReceiveLoopEnd::ShutdownOrInactive);
        let _ = feed_shutdown.send(());
    }

    #[tokio::test]
    async fn feed_list_dialogs_reports_unavailable() {
        let (base, _state, shutdown) = start_fake_feed(
            OperatorIdentity {
                user_id: 1,
                username: None,
            },
            vec![],
        )
        .await;
        let mut source = FeedUpdateSource::new(base);
        let err = source.list_dialogs().await.unwrap_err();
        assert!(err.to_string().contains("user client 不可用"), "err={err}");
        let _ = shutdown.send(());
    }
}
