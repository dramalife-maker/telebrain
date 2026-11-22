//! 契約測試用 tick 觸發路由（`TELEBRAIN_TEST_TICK_TRIGGERS=1`）。

use std::path::PathBuf;
use std::sync::Arc;

use axum::Json;
use axum::Router;
use axum::extract::State;
use axum::http::StatusCode;
use axum::middleware;
use axum::routing::post;
use chrono::Utc;
use serde_json::{Value, json};

use crate::db::settings::{LoadOutcome, load};
use crate::db::store::Store;
use crate::heartbeat::{Heartbeat, HeartbeatOutcome, SkipReason, TickNowResult, TickOutcome};
use crate::inbox::advice::AdviceRunner;
use crate::inbox::{inbox_active, session_file_path};
use crate::settings::same_origin_guard;

/// 啟用測試用 tick 路由的環境變數；僅值為 `1` 時註冊。
pub const TELEBRAIN_TEST_TICK_TRIGGERS_ENV: &str = "TELEBRAIN_TEST_TICK_TRIGGERS";

/// 心跳觸發路徑（同源 POST）。
pub const HEARTBEAT_TICK_PATH: &str = "/test/tick/heartbeat";

/// 主動建議觸發路徑（同源 POST）。
pub const ADVICE_TICK_PATH: &str = "/test/tick/advice";

/// `TELEBRAIN_TEST_TICK_TRIGGERS` 是否為 `1`。
pub fn enabled() -> bool {
    matches!(
        std::env::var(TELEBRAIN_TEST_TICK_TRIGGERS_ENV).as_deref(),
        Ok("1")
    )
}

#[derive(Clone)]
struct TickState {
    heartbeat: Arc<Heartbeat>,
    advice: Option<Arc<AdviceRunner>>,
    store: Arc<Store>,
    data_dir: PathBuf,
}

/// 註冊兩條 tick 路由；呼叫端須先確認 [`enabled`]。
pub fn router(
    heartbeat: Arc<Heartbeat>,
    advice: Option<Arc<AdviceRunner>>,
    store: Arc<Store>,
    data_dir: PathBuf,
) -> Router {
    Router::new()
        .route(HEARTBEAT_TICK_PATH, post(trigger_heartbeat))
        .route(ADVICE_TICK_PATH, post(trigger_advice))
        .layer(middleware::from_fn(same_origin_guard))
        .with_state(TickState {
            heartbeat,
            advice,
            store,
            data_dir,
        })
}

async fn trigger_heartbeat(State(state): State<TickState>) -> (StatusCode, Json<Value>) {
    (
        StatusCode::OK,
        Json(heartbeat_tick_json(state.heartbeat.tick_now().await)),
    )
}

async fn trigger_advice(State(state): State<TickState>) -> (StatusCode, Json<Value>) {
    let Some(advice) = state.advice.as_ref() else {
        return (
            StatusCode::OK,
            Json(json!({
                "status": "skipped",
                "reason": "advice_runner_unavailable",
            })),
        );
    };
    let cfg = match load(state.store.pool()).await {
        Ok(LoadOutcome::Loaded(cfg)) => cfg,
        Ok(LoadOutcome::Empty) | Ok(LoadOutcome::Invalid(_)) | Err(_) => {
            return (
                StatusCode::OK,
                Json(json!({
                    "status": "error",
                    "reason": "config_unavailable",
                })),
            );
        }
    };
    if !cfg.inbox.advice_enabled {
        return (
            StatusCode::OK,
            Json(json!({
                "status": "skipped",
                "reason": "advice_disabled",
            })),
        );
    }
    let session_file = session_file_path(&state.data_dir);
    if !inbox_active(&cfg.inbox, &session_file) {
        return (
            StatusCode::OK,
            Json(json!({
                "status": "skipped",
                "reason": "inbox_inactive",
            })),
        );
    }
    match advice.tick(Utc::now(), &cfg).await {
        Ok(batches) => (
            StatusCode::OK,
            Json(json!({
                "status": "ran",
                "batches": batches,
            })),
        ),
        Err(err) => (
            StatusCode::OK,
            Json(json!({
                "status": "error",
                "reason": "advice_tick_failed",
                "message": err.to_string(),
            })),
        ),
    }
}

/// 將 [`Heartbeat::tick_now`] 結果編成契約測試可斷言的 JSON。
pub fn heartbeat_tick_json(result: TickNowResult) -> Value {
    match result {
        TickNowResult::Ok(outcome) => match outcome {
            TickOutcome::Disabled => json!({
                "status": "skipped",
                "reason": "disabled",
            }),
            TickOutcome::OutsideActiveHours => json!({
                "status": "skipped",
                "reason": "outside_active_hours",
            }),
            TickOutcome::EmptyChecklist => json!({
                "status": "skipped",
                "reason": "empty_checklist",
            }),
            TickOutcome::Ran(HeartbeatOutcome::Silent) => json!({
                "status": "ran",
                "outcome": "silent",
            }),
            TickOutcome::Ran(HeartbeatOutcome::Delivered) => json!({
                "status": "ran",
                "outcome": "delivered",
            }),
            TickOutcome::Ran(HeartbeatOutcome::Failed) => json!({
                "status": "ran",
                "outcome": "failed",
            }),
            TickOutcome::Ran(HeartbeatOutcome::Skipped(SkipReason::Busy)) => json!({
                "status": "ran",
                "outcome": "busy",
            }),
        },
        TickNowResult::ConfigUnavailable => json!({
            "status": "error",
            "reason": "config_unavailable",
        }),
        TickNowResult::TimezoneInvalid => json!({
            "status": "skipped",
            "reason": "timezone_invalid",
        }),
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
    use crate::db::settings::write_unchecked;
    use crate::heartbeat::{Heartbeat, HeartbeatOutcome, HeartbeatRunner};
    use async_trait::async_trait;
    use axum::body::Body;
    use axum::http::{Request, header};
    use std::sync::Mutex;
    use tower::ServiceExt;

    async fn body_json(response: axum::response::Response) -> Value {
        let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
            .await
            .unwrap();
        serde_json::from_slice(&bytes).unwrap()
    }

    struct CountingRunner {
        calls: Mutex<usize>,
    }

    #[async_trait]
    impl HeartbeatRunner for CountingRunner {
        async fn run_heartbeat(&self, _text: &str) -> HeartbeatOutcome {
            *self.calls.lock().unwrap() += 1;
            HeartbeatOutcome::Silent
        }
    }

    async fn seeded_store(config: &crate::config::Config) -> (Arc<Store>, PathBuf) {
        let dir = std::env::temp_dir().join(format!("tt-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db = dir.join("t.db");
        let store = Store::connect(&db).await.unwrap();
        write_unchecked(store.pool(), config).await.unwrap();
        (Arc::new(store), dir)
    }

    #[tokio::test]
    async fn 未合併路由時路徑回_404() {
        // 未設 TELEBRAIN_TEST_TICK_TRIGGERS=1 時主程式不 merge 此 router，等同路徑不存在。
        let app = Router::new();
        for path in [HEARTBEAT_TICK_PATH, ADVICE_TICK_PATH] {
            let req = Request::builder()
                .method("POST")
                .uri(path)
                .header(header::HOST, "127.0.0.1")
                .body(Body::empty())
                .unwrap();
            let response = app.clone().oneshot(req).await.unwrap();
            assert_eq!(response.status(), StatusCode::NOT_FOUND);
        }
    }

    #[test]
    fn heartbeat_tick_json_對應略過與執行() {
        let skipped = heartbeat_tick_json(TickNowResult::Ok(TickOutcome::Disabled));
        assert_eq!(skipped["status"], "skipped");
        assert_eq!(skipped["reason"], "disabled");
        let ran = heartbeat_tick_json(TickNowResult::Ok(TickOutcome::Ran(
            HeartbeatOutcome::Silent,
        )));
        assert_eq!(ran["status"], "ran");
        assert_eq!(ran["outcome"], "silent");
        let outside = heartbeat_tick_json(TickNowResult::Ok(TickOutcome::OutsideActiveHours));
        assert_eq!(outside["reason"], "outside_active_hours");
    }

    #[tokio::test]
    async fn 觸發心跳已執行並走_tick_now() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.heartbeat.enabled = true;
        config.heartbeat.active_hours = None;
        let (store, dir) = seeded_store(&config).await;
        let workdir = dir.join(".brain");
        std::fs::create_dir_all(&workdir).unwrap();
        std::fs::write(workdir.join("HEARTBEAT.md"), "# H\n- check mail\n").unwrap();
        let runner = Arc::new(CountingRunner {
            calls: Mutex::new(0),
        });
        let heartbeat = Arc::new(Heartbeat::new(
            runner.clone(),
            store.pool().clone(),
            workdir,
        ));
        // tick_now 與路由共用。
        let direct = heartbeat.tick_now().await;
        assert!(matches!(
            direct,
            TickNowResult::Ok(TickOutcome::Ran(HeartbeatOutcome::Silent))
        ));
        assert_eq!(*runner.calls.lock().unwrap(), 1);

        let app = router(heartbeat, None, store, dir.clone());
        let req = Request::builder()
            .method("POST")
            .uri(HEARTBEAT_TICK_PATH)
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap();
        let response = app.oneshot(req).await.unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        let value = body_json(response).await;
        assert_eq!(value["status"], "ran");
        assert_eq!(value["outcome"], "silent");
        assert_eq!(*runner.calls.lock().unwrap(), 2);
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[tokio::test]
    async fn 觸發心跳略過_disabled() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.heartbeat.enabled = false;
        let (store, dir) = seeded_store(&config).await;
        let workdir = dir.join(".brain");
        std::fs::create_dir_all(&workdir).unwrap();
        std::fs::write(workdir.join("HEARTBEAT.md"), "- x\n").unwrap();
        let runner = Arc::new(CountingRunner {
            calls: Mutex::new(0),
        });
        let heartbeat = Arc::new(Heartbeat::new(
            runner.clone(),
            store.pool().clone(),
            workdir,
        ));
        let app = router(heartbeat, None, store, dir.clone());
        let req = Request::builder()
            .method("POST")
            .uri(HEARTBEAT_TICK_PATH)
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap();
        let response = app.oneshot(req).await.unwrap();
        let value = body_json(response).await;
        assert_eq!(value["status"], "skipped");
        assert_eq!(value["reason"], "disabled");
        assert_eq!(*runner.calls.lock().unwrap(), 0);
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[tokio::test]
    async fn advice_未啟用回傳_advice_disabled() {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.inbox.advice_enabled = false;
        config.inbox.user_client_configured = true;
        let (store, dir) = seeded_store(&config).await;
        let runner = Arc::new(CountingRunner {
            calls: Mutex::new(0),
        });
        let heartbeat = Arc::new(Heartbeat::new(
            runner,
            store.pool().clone(),
            dir.join(".brain"),
        ));
        let advice = Arc::new(AdviceRunner::new(
            dir.join(".brain").join("inbox"),
            store.pool().clone(),
            Arc::new(NoopAnalyzer),
            Arc::new(NoopDeliverer),
        ));
        let app = router(heartbeat, Some(advice), store, dir.clone());
        let req = Request::builder()
            .method("POST")
            .uri(ADVICE_TICK_PATH)
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap();
        let response = app.oneshot(req).await.unwrap();
        let value = body_json(response).await;
        assert_eq!(value["status"], "skipped");
        assert_eq!(value["reason"], "advice_disabled");
        let _ = std::fs::remove_dir_all(&dir);
    }

    struct NoopAnalyzer;
    #[async_trait]
    impl crate::inbox::advice::AdviceAnalyzer for NoopAnalyzer {
        async fn analyze(
            &self,
            _input_snapshot: &str,
            _open: &[crate::inbox::advice_store::OpenSuggestion],
        ) -> Result<String, String> {
            unreachable!()
        }
    }

    struct NoopDeliverer;
    #[async_trait]
    impl crate::inbox::advice::AdviceDeliverer for NoopDeliverer {
        async fn deliver_advice(
            &self,
            _batch: &crate::inbox::advice_store::AdviceBatchRecord,
            _suggestion: &crate::inbox::advice::AdviceAnalysisResult,
        ) -> crate::inbox::advice::DeliveryOutcome {
            unreachable!()
        }
    }
}
