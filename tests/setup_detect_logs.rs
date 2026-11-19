//! 首次設定偵測的 log 不得含 token。獨立成一個 test binary：tracing 的 callsite 快取
//! 會被同 process 內平行執行的其他測試影響，擷取 log 的測試必須單獨一個 process。

use std::sync::atomic::AtomicBool;
use std::sync::{Arc, Mutex};

use axum::Router;
use axum::body::Body;
use axum::extract::State;
use axum::http::{Request, StatusCode, header};
use serde_json::{Value, json};
use telebrain::db::store::Store;
use telebrain::settings::{
    RuntimeStatus, SettingsState, default_login_backend_factory, default_receive_health_provider,
    default_recent_dialogs_provider, router_with_telegram_api,
};
use tower::ServiceExt;
use tracing_subscriber::fmt::MakeWriter;

const TOKEN: &str = "123456789:AAFsecret_token-value_0123456789ab";

#[derive(Clone, Default)]
struct LogBuf(Arc<Mutex<Vec<u8>>>);

impl std::io::Write for LogBuf {
    fn write(&mut self, buf: &[u8]) -> std::io::Result<usize> {
        self.0.lock().unwrap().extend_from_slice(buf);
        Ok(buf.len())
    }
    fn flush(&mut self) -> std::io::Result<()> {
        Ok(())
    }
}

impl<'a> MakeWriter<'a> for LogBuf {
    type Writer = LogBuf;
    fn make_writer(&'a self) -> LogBuf {
        self.clone()
    }
}

type Plan = Arc<Mutex<((u16, Value), (u16, Value))>>;

async fn mock_handler(
    State(plan): State<Plan>,
    req: Request<Body>,
) -> (StatusCode, axum::Json<Value>) {
    let plan = plan.lock().unwrap().clone();
    let (status, body) = if req.uri().path().ends_with("/getMe") {
        plan.0
    } else {
        plan.1
    };
    (StatusCode::from_u16(status).unwrap(), axum::Json(body))
}

async fn start_mock(plan: Plan) -> reqwest::Url {
    let app = Router::new().fallback(mock_handler).with_state(plan);
    let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0))
        .await
        .unwrap();
    let addr = listener.local_addr().unwrap();
    tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
    reqwest::Url::parse(&format!("http://{addr}")).unwrap()
}

async fn setup_state(dir: &std::path::Path) -> SettingsState {
    let db_path = dir.join("t.db");
    let store = Store::connect(&db_path).await.unwrap();
    SettingsState {
        db_path: Arc::new(db_path),
        settings_pool: store.pool().clone(),
        bound_by_us: None,
        apply: Arc::new(|| Box::pin(async { Ok(()) })),
        runtime: Arc::new(Mutex::new(RuntimeStatus::setup("尚未設定"))),
        settings_pending_apply: Arc::new(AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: default_login_backend_factory(),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: default_recent_dialogs_provider(),
        receive_health_provider: default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: telebrain::settings::EventHub::new(),
    }
}

async fn detect(app: &Router) -> (StatusCode, String) {
    let req = Request::builder()
        .method("POST")
        .uri("/settings/api/setup/detect")
        .header(header::HOST, "127.0.0.1")
        .header(header::CONTENT_TYPE, "application/json")
        .body(Body::from(json!({ "token": TOKEN }).to_string()))
        .unwrap();
    let response = app.clone().oneshot(req).await.unwrap();
    let status = response.status();
    let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
        .await
        .unwrap();
    (status, String::from_utf8(bytes.to_vec()).unwrap())
}

fn closed_port_url() -> reqwest::Url {
    let listener = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
    let url = reqwest::Url::parse(&format!("http://{}", listener.local_addr().unwrap())).unwrap();
    drop(listener);
    url
}

#[tokio::test]
async fn detection_logs_never_contain_the_token() {
    let buf = LogBuf::default();
    let _guard = tracing::subscriber::set_default(
        tracing_subscriber::fmt()
            .with_writer(buf.clone())
            .with_max_level(tracing::Level::TRACE)
            .with_ansi(false)
            .finish(),
    );
    let dir = std::env::temp_dir().join(format!("telebrain-detect-log-{}", std::process::id()));
    std::fs::create_dir_all(&dir).unwrap();
    let me_ok = (
        200,
        json!({ "ok": true, "result": { "username": "my_bot" } }),
    );
    let updates_ok = (
        200,
        json!({ "ok": true, "result": [{ "update_id": 1, "message": { "message_id": 1, "date": 1794114000,
            "chat": { "id": 10000001, "type": "private", "first_name": "Power" },
            "from": { "id": 10000001, "first_name": "Power" }, "text": "hi" } }] }),
    );
    let plan: Plan = Arc::new(Mutex::new((me_ok.clone(), updates_ok)));
    let base = start_mock(plan.clone()).await;
    let app = router_with_telegram_api(setup_state(&dir).await, base);

    let mut statuses = vec![detect(&app).await.0];
    plan.lock().unwrap().0 = (401, json!({ "ok": false, "error_code": 401 }));
    statuses.push(detect(&app).await.0);
    *plan.lock().unwrap() = (me_ok.clone(), (409, json!({ "ok": false })));
    statuses.push(detect(&app).await.0);
    *plan.lock().unwrap() = (me_ok, (500, json!({ "ok": false })));
    statuses.push(detect(&app).await.0);
    let unreachable = router_with_telegram_api(setup_state(&dir).await, closed_port_url());
    statuses.push(detect(&unreachable).await.0);
    assert_eq!(
        statuses,
        vec![
            StatusCode::OK,
            StatusCode::BAD_REQUEST,
            StatusCode::BAD_REQUEST,
            StatusCode::BAD_GATEWAY,
            StatusCode::BAD_GATEWAY,
        ]
    );

    let logs = String::from_utf8_lossy(&buf.0.lock().unwrap()).to_string();
    assert!(logs.contains("偵測對話"), "detection is logged: {logs}");
    assert!(!logs.contains(TOKEN), "log contains the token: {logs}");
    assert!(
        !logs.contains("AAFsecret"),
        "log contains part of the token: {logs}"
    );
    let _ = std::fs::remove_dir_all(&dir);
}
