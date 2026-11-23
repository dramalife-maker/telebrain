use chrono::TimeZone;
use std::path::PathBuf;
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, Mutex};

use async_trait::async_trait;

use axum::body::Body;
use axum::http::{Request, StatusCode, header};
use tower::ServiceExt;

use super::handlers::unimplemented_apply;
use super::state::{RuntimeStatus, SettingsState};
use super::*;
use crate::config::SECRET_MASK;
use crate::config::tests::{MINIMAL_VALID, parse_and_validate};
use crate::db::store::Store;

fn asset(path: &str) -> String {
    let file = handlers::Assets::get(path).unwrap_or_else(|| panic!("asset '{path}' not found"));
    String::from_utf8(file.data.into_owned())
        .unwrap_or_else(|e| panic!("asset '{path}' not utf-8: {e}"))
}

fn assert_no_asset_contains(needle: &str, msg: &str) {
    for path in handlers::Assets::iter() {
        let file = handlers::Assets::get(path.as_ref())
            .unwrap_or_else(|| panic!("asset '{path}' not found"));
        let content = std::str::from_utf8(&file.data)
            .unwrap_or_else(|e| panic!("asset '{path}' not utf-8: {e}"));
        assert!(!content.contains(needle), "{path} 不得含 {needle}：{msg}");
    }
}

fn assert_no_asset_contains_case_insensitive(needle: &str, msg: &str) {
    let lower_needle = needle.to_lowercase();
    for path in handlers::Assets::iter() {
        let file = handlers::Assets::get(path.as_ref())
            .unwrap_or_else(|| panic!("asset '{path}' not found"));
        let content = std::str::from_utf8(&file.data)
            .unwrap_or_else(|e| panic!("asset '{path}' not utf-8: {e}"));
        let lower = content.to_lowercase();
        assert!(
            !lower.contains(&lower_needle),
            "{path} 不得含 {needle}：{msg}"
        );
    }
}

fn assert_no_forbidden_copy_in_assets() {
    for needle in [
        "yaml",
        "YAML",
        "config.yaml",
        "config.example.yaml",
        "文字編輯器",
        "__KEEP__",
    ] {
        assert_no_asset_contains(needle, "操作者文案");
    }
}

fn temp_dir() -> PathBuf {
    let nanos = std::time::SystemTime::now()
        .duration_since(std::time::UNIX_EPOCH)
        .unwrap()
        .as_nanos();
    let dir = std::env::temp_dir().join(format!(
        "telebrain-settings-test-{nanos}-{:?}",
        std::thread::current().id()
    ));
    std::fs::create_dir_all(&dir).unwrap();
    dir
}

fn assert_no_forbidden_copy(text: &str) {
    for needle in [
        "yaml",
        "YAML",
        "config.yaml",
        "config.example.yaml",
        "文字編輯器",
        "__KEEP__",
    ] {
        assert!(!text.contains(needle), "操作者文案不得含 {needle}：{text}");
    }
}

/// 開一個全新的 Store；不寫入任何設定列（= first-run／template 狀態）。
async fn connect_empty() -> (Store, PathBuf) {
    let dir = temp_dir();
    let db_path = dir.join("t.db");
    let store = Store::connect(&db_path).await.unwrap();
    (store, db_path)
}

/// 開一個 Store 並直接（不驗證）寫入給定設定；對應舊版「直接寫設定檔」的
/// 測試種子語意——種子資料本身的合法性由呼叫端保證，不重複走 port 檢查。
async fn connect_seeded(config: &crate::config::Config) -> (Store, PathBuf) {
    let (store, db_path) = connect_empty().await;
    crate::db::settings::write_unchecked(store.pool(), config)
        .await
        .unwrap();
    (store, db_path)
}

fn state_of(
    db_path: PathBuf,
    pool: sqlx::sqlite::SqlitePool,
    store: Option<Arc<Store>>,
    status: RuntimeStatus,
) -> SettingsState {
    SettingsState {
        db_path: Arc::new(db_path),
        settings_pool: pool,
        bound_by_us: None,
        apply: unimplemented_apply(),
        runtime: Arc::new(Mutex::new(status)),
        settings_pending_apply: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store,
        login_backend_factory: super::default_login_backend_factory(),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: super::default_recent_dialogs_provider(),
        receive_health_provider: super::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: super::EventHub::new(),
    }
}

/// 無設定列（template）、`store: None`（記憶／專案等 API 回 503）的 running 狀態。
async fn empty_state() -> SettingsState {
    let (store, db_path) = connect_empty().await;
    let pool = store.pool().clone();
    state_of(db_path, pool, None, RuntimeStatus::running())
}

/// 已種好給定設定、`store: None` 的 running 狀態。
async fn seeded_state(config: &crate::config::Config) -> SettingsState {
    let (store, db_path) = connect_seeded(config).await;
    let pool = store.pool().clone();
    state_of(db_path, pool, None, RuntimeStatus::running())
}

/// 已種好給定設定、`store: Some(...)`（記憶／專案等 API 可用）的 running 狀態。
async fn seeded_state_with_store(config: &crate::config::Config) -> SettingsState {
    let (store, db_path) = connect_seeded(config).await;
    let pool = store.pool().clone();
    state_of(
        db_path,
        pool,
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    )
}

/// 無設定列、`store: Some(...)` 的 running 狀態；供只需要 store（不需要
/// 具體設定內容）的測試（記憶／專案／session／排程／模型）使用。
async fn test_state_with_store() -> SettingsState {
    let (store, db_path) = connect_empty().await;
    let pool = store.pool().clone();
    state_of(
        db_path,
        pool,
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    )
}

#[tokio::test]
async fn pending_apply_tracks_successful_saves_and_rejected_saves() {
    let app = router(empty_state().await);
    let (_, body) = call(app.clone(), get("/api/status")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["settings_pending_apply"],
        false
    );
    let mut invalid = valid_put_body();
    invalid["chat"]["token"] = serde_json::json!("");
    let (status, _) = call(
        app.clone(),
        json_req("PUT", "/settings/api/config", invalid.clone()),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (_, body) = call(app.clone(), get("/api/status")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["settings_pending_apply"],
        false
    );
    let (status, _) = call(
        app.clone(),
        json_req("PUT", "/settings/api/config", valid_put_body()),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, body) = call(app.clone(), get("/api/status")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["settings_pending_apply"],
        true
    );
    let (status, _) = call(
        app.clone(),
        json_req("PUT", "/settings/api/config", invalid),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (_, body) = call(app, get("/api/status")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["settings_pending_apply"],
        true
    );
}

#[tokio::test]
async fn pending_apply_unchanged_when_save_cannot_write() {
    let state = empty_state().await;
    state.settings_pool.close().await;
    let app = router(state);
    let (status, _) = call(
        app.clone(),
        json_req("PUT", "/settings/api/config", valid_put_body()),
    )
    .await;
    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
    let (_, body) = call(app, get("/api/status")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["settings_pending_apply"],
        false
    );
}

async fn call(router: Router, req: Request<Body>) -> (StatusCode, String) {
    let response = router.oneshot(req).await.unwrap();
    let status = response.status();
    let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
        .await
        .unwrap();
    (status, String::from_utf8(bytes.to_vec()).unwrap())
}

async fn call_full(
    router: Router,
    req: Request<Body>,
) -> (StatusCode, axum::http::HeaderMap, String) {
    let response = router.oneshot(req).await.unwrap();
    let status = response.status();
    let headers = response.headers().clone();
    let bytes = axum::body::to_bytes(response.into_body(), usize::MAX)
        .await
        .unwrap();
    (status, headers, String::from_utf8_lossy(&bytes).to_string())
}

fn get(uri: &str) -> Request<Body> {
    Request::builder()
        .uri(uri)
        .header(header::HOST, "127.0.0.1")
        .body(Body::empty())
        .unwrap()
}

#[tokio::test]
async fn api_brain_setup_returns_null() {
    let (status, body) = call(router(empty_state().await), get("/api/brain")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap(),
        serde_json::json!({"ok": true, "agent": null, "model": null, "source": null})
    );
}

async fn read_sse_prefix(
    body: axum::body::Body,
    needle: &str,
    timeout: std::time::Duration,
) -> String {
    use futures::StreamExt;
    let mut stream = body.into_data_stream();
    let mut buf = String::new();
    let deadline = tokio::time::Instant::now() + timeout;
    while tokio::time::Instant::now() < deadline {
        let left = deadline.saturating_duration_since(tokio::time::Instant::now());
        match tokio::time::timeout(left, stream.next()).await {
            Ok(Some(Ok(chunk))) => {
                buf.push_str(&String::from_utf8_lossy(&chunk));
                if buf.contains(needle) {
                    return buf;
                }
            }
            Ok(Some(Err(err))) => panic!("sse body error: {err}"),
            Ok(None) | Err(_) => break,
        }
    }
    buf
}

#[tokio::test]
async fn api_events_stream_starts_with_hello() {
    let app = router(empty_state().await);
    let response = app.oneshot(get("/api/events")).await.unwrap();
    assert_eq!(response.status(), StatusCode::OK);
    let ct = response
        .headers()
        .get(header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .unwrap_or("");
    assert!(ct.starts_with("text/event-stream"), "content-type={ct}");
    let body = read_sse_prefix(
        response.into_body(),
        "event: hello",
        std::time::Duration::from_secs(2),
    )
    .await;
    assert!(
        body.contains("event: hello"),
        "first event must be hello, got: {body:?}"
    );
}

#[tokio::test]
async fn api_events_rejects_foreign_host() {
    let app = router(empty_state().await);
    let request = Request::builder()
        .uri("/api/events")
        .header("host", "evil.example")
        .body(Body::empty())
        .unwrap();
    assert_eq!(call(app, request).await.0, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn api_events_17th_connection_returns_503() {
    let app = router(empty_state().await);
    let mut held = Vec::new();
    for i in 0..super::events::MAX_SSE_CONNECTIONS {
        let response = app.clone().oneshot(get("/api/events")).await.unwrap();
        assert_eq!(
            response.status(),
            StatusCode::OK,
            "connection {i} should succeed"
        );
        held.push(response.into_body());
    }
    let response = app.oneshot(get("/api/events")).await.unwrap();
    assert_eq!(response.status(), StatusCode::SERVICE_UNAVAILABLE);
    drop(held);
}

#[tokio::test]
async fn api_events_lagged_sends_resync() {
    use futures::StreamExt;
    let state = empty_state().await;
    let hub = state.events.clone();
    let app = router(state);
    let response = app.oneshot(get("/api/events")).await.unwrap();
    assert_eq!(response.status(), StatusCode::OK);
    let mut stream = response.into_body().into_data_stream();
    let mut buf = String::new();
    let deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(2);
    while tokio::time::Instant::now() < deadline {
        let left = deadline.saturating_duration_since(tokio::time::Instant::now());
        match tokio::time::timeout(left, stream.next()).await {
            Ok(Some(Ok(chunk))) => {
                buf.push_str(&String::from_utf8_lossy(&chunk));
                if buf.contains("event: hello") {
                    break;
                }
            }
            _ => break,
        }
    }
    assert!(buf.contains("event: hello"), "{buf}");
    for _ in 0..(super::events::BROADCAST_CAPACITY + 8) {
        hub.publish_now("todos");
    }
    let deadline = tokio::time::Instant::now() + std::time::Duration::from_secs(2);
    while tokio::time::Instant::now() < deadline {
        let left = deadline.saturating_duration_since(tokio::time::Instant::now());
        match tokio::time::timeout(left, stream.next()).await {
            Ok(Some(Ok(chunk))) => {
                buf.push_str(&String::from_utf8_lossy(&chunk));
                if buf.contains("event: resync") {
                    return;
                }
            }
            _ => break,
        }
    }
    panic!("expected resync after lag, got: {buf}");
}

#[tokio::test]
async fn api_brain_resolves_home_session_and_enabled_model() {
    for (session_agent, enabled, expected_agent, expected_model, source) in [
        (None, true, "claude-code", Some("agent-model"), "config"),
        (None, false, "claude-code", Some("opus"), "config"),
        (
            Some("cursor"),
            true,
            "cursor",
            Some("cursor-model"),
            "session",
        ),
        (Some("cursor"), false, "cursor", None, "session"),
        (
            Some("claude-code"),
            false,
            "claude-code",
            Some("opus"),
            "session",
        ),
        (Some("missing"), true, "missing", None, "session"),
    ] {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.brain.agent = "claude-code".into();
        config.brain.model = Some("opus".into());
        config.chat.home_thread_id = Some(42);
        let state = seeded_state_with_store(&config).await;
        sqlx::query(
            "UPDATE agents SET model = 'agent-model', enabled = ? WHERE name = 'claude-code'",
        )
        .bind(enabled)
        .execute(&state.settings_pool)
        .await
        .unwrap();
        sqlx::query("INSERT INTO agents (name, profile, command, model, enabled) VALUES ('cursor', 'cursor', 'agent', 'cursor-model', ?)")
            .bind(enabled).execute(&state.settings_pool).await.unwrap();
        let store = state.store.as_ref().unwrap();
        let (chat, thread) = config.chat.hello_destination();
        store
            .upsert_session(&chat, None, "other-session", "other", None, None)
            .await
            .unwrap();
        if let Some(agent) = session_agent {
            store
                .upsert_session(&chat, thread.as_deref(), "home-session", agent, None, None)
                .await
                .unwrap();
        }
        let (status, body) = call(router(state), get("/api/brain")).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(
            serde_json::from_str::<serde_json::Value>(&body).unwrap(),
            serde_json::json!({"ok": true, "agent": expected_agent, "model": expected_model, "source": source})
        );
    }
}

#[tokio::test]
async fn api_brain_read_failure_and_origin_guard() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state.clone());
    let request = Request::builder()
        .uri("/api/brain")
        .header("host", "localhost:3000")
        .header("origin", "https://other.example")
        .body(Body::empty())
        .unwrap();
    assert_eq!(call(app, request).await.0, StatusCode::FORBIDDEN);
    state.settings_pool.close().await;
    let (status, body) = call(router(state), get("/api/brain")).await;
    assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
    let body: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(body["ok"], false);
    assert!(body["error"].is_string());
}

#[tokio::test]
async fn api_brain_store_read_failure_returns_500() {
    for statement in ["DROP TABLE sessions", "DROP TABLE agents"] {
        let config = parse_and_validate(MINIMAL_VALID).unwrap();
        let state = seeded_state_with_store(&config).await;
        sqlx::query(statement)
            .execute(state.store.as_ref().unwrap().pool())
            .await
            .unwrap();
        let (status, body) = call(router(state), get("/api/brain")).await;
        assert_eq!(status, StatusCode::INTERNAL_SERVER_ERROR);
        let body: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(body["ok"], false);
        assert!(body["error"].is_string());
    }
}

#[tokio::test]
async fn api_brain_reflects_runtime_session_switch() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state.clone());
    let (_, body) = call(app.clone(), get("/api/brain")).await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["source"],
        "config"
    );
    let (chat, thread) = config.chat.hello_destination();
    state
        .store
        .as_ref()
        .unwrap()
        .upsert_session(
            &chat,
            thread.as_deref(),
            "runtime-session",
            "cursor",
            None,
            None,
        )
        .await
        .unwrap();
    let (status, body) = call(app, get("/api/brain")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap(),
        serde_json::json!({"ok": true, "agent": "cursor", "model": null, "source": "session"})
    );
}

fn json_req(method: &str, uri: &str, body: serde_json::Value) -> Request<Body> {
    Request::builder()
        .method(method)
        .uri(uri)
        .header(header::HOST, "127.0.0.1")
        .header("content-type", "application/json")
        .body(Body::from(serde_json::to_string(&body).unwrap()))
        .unwrap()
}

#[test]
fn console_design_tokens_match_shared_control_contract() {
    let tokens = asset("css/tokens.css");
    for token in [
        "--bg: #F7F7F5",
        "--surface: #FFFFFF",
        "--nav: #EFEFEC",
        "--text: #18181B",
        "--muted: #3F3F46",
        "--subtle: #52525B",
        "--border: #E4E4E7",
        "--divider: #F4F4F5",
        "--input-border: #D4D4D8",
        "--accent: #2449D8",
        "--accent-hover: #1A36A6",
        "--selected: #EEF2FF",
        "--primary: #18181B",
        "--success: #15803D",
        "--danger: #B42318",
        "--radius-button: 6px",
        "--radius-input: 8px",
        "--radius-panel: 10px",
        "--radius-dialog: 12px",
        "--radius-pill: 999px",
        "--font-title: 22px",
        "--font-column: 18px",
        "--font-body: 14px",
        "--font-secondary: 13px",
        "--font-small: 12px",
        "Inter, \"Noto Sans TC\", \"Microsoft JhengHei\", sans-serif",
        "\"JetBrains Mono\", Consolas, monospace",
    ] {
        assert!(
            tokens.contains(token),
            "missing shared token or control rule: {token}"
        );
    }
    let shell_css = asset("css/shell.css");
    for rule in [
        "outline: 2px solid var(--accent); outline-offset: 2px",
        "@media (prefers-reduced-motion: no-preference)",
    ] {
        assert!(
            shell_css.contains(rule),
            "missing shared control rule in shell.css: {rule}"
        );
    }
    for old in [
        "#5f1515",
        "#fbeae7",
        "#e9f2ea",
        "#e3c9c4",
        "#7d1d1d",
        "font-size: 10px",
        "font-size: 11px",
        "https://fonts",
    ] {
        assert_no_asset_contains_case_insensitive(old, "obsolete style or external resource");
    }
}

#[test]
fn page_html_秘密欄位皆為密碼輸入框() {
    let index = asset("index.html");
    for id in ["f-chat.token", "f-uc.api_hash", "f-inbox.todo_mcp_token"] {
        assert!(
            index.contains(&format!("id=\"{id}\" type=\"password\"")),
            "{id} 必須是 password 輸入框"
        );
    }
}

#[test]
fn page_html_外部標題不經_inner_html_寫入() {
    let inbox_js = asset("js/settings/inbox.js");
    for line in inbox_js.lines() {
        assert!(
            !(line.contains("innerHTML") && line.contains("d.title")),
            "對話標題必須用 textContent 寫入：{line}"
        );
    }
    let memory_js = asset("js/data/memory.js");
    for line in memory_js.lines() {
        assert!(
            !(line.contains("class=\"memory-meta\"") && line.contains("memoryScopeLabel")),
            "記憶範圍標籤必須用 textContent 寫入：{line}"
        );
    }
}

#[test]
fn page_html_導覽標籤為情境() {
    let index = asset("index.html");
    assert!(index.contains("<button type=\"button\" data-tool=\"data\">情境</button>"));
    assert!(!index.contains(">資料</button>"));
}

#[test]
fn page_html_含五分類且不含禁用文案() {
    let index = asset("index.html");
    let tools: Vec<_> = [
        "overview", "calendar", "inbox", "schedule", "data", "settings",
    ]
    .iter()
    .map(|name| index.find(&format!("data-tool=\"{name}\"")).unwrap())
    .collect();
    assert!(tools.windows(2).all(|pair| pair[0] < pair[1]));
    assert_eq!(index.matches("data-tool=\"").count(), 6);
    let shell_url = asset("js/shell/url.js");
    assert!(shell_url.contains("/?view=calendar") || shell_url.contains("'calendar'"));
    let planning_todos = asset("js/planning/todos.js");
    assert!(planning_todos.contains("/api/todos"));
    let planning_calendar = asset("js/planning/calendar.js");
    assert!(planning_calendar.contains("/api/calendar"));
    assert!(planning_calendar.contains("/api/followups"));
    assert!(index.contains("id=\"quick-add-btn\""));
    assert!(index.contains("id=\"context-nav\""));
    assert!(asset("js/shell/url.js").contains("'memories'"));
    assert!(asset("js/data/nav.js").contains("所有記憶"));
    let data_memory = asset("js/data/memory.js");
    assert!(
        data_memory.contains("/api/memories"),
        "記憶工具應呼叫 /api/memories"
    );
    assert!(
        data_memory.contains("服務未就緒，無法管理記憶"),
        "無 store 應顯示不可用提示"
    );
    assert!(index.contains("聊天"), "應有左邊分類「聊天」");
    assert!(index.contains("大腦"), "應有左邊分類「大腦」");
    assert!(index.contains("Agent"), "應有左邊分類「Agent」");
    assert!(index.contains("模型"), "應有左邊分類「模型」");
    assert!(index.contains("系統"), "應有左邊分類「系統」");
    assert!(
        index.contains("data-section=\"chat\""),
        "聊天分類應有 data-section"
    );
    assert!(
        index.contains("data-section=\"brain\""),
        "大腦分類應有 data-section"
    );
    assert!(
        index.contains("data-section=\"agents\""),
        "Agent 分類應有 data-section"
    );
    assert!(
        index.contains("data-section=\"models\""),
        "模型分類應有 data-section"
    );
    assert!(
        index.contains("data-section=\"system\""),
        "系統分類應有 data-section"
    );
    assert!(
        index.contains("data-section-panel=\"models\""),
        "應有模型分類 panel"
    );
    let chat_pos = index.find("data-section=\"chat\"").unwrap();
    let inbox_pos = index.find("data-section=\"inbox\"").unwrap();
    let whitelist_pos = index.find("data-section=\"whitelist\"").unwrap();
    let brain_pos = index.find("data-section=\"brain\"").unwrap();
    let agents_pos = index.find("data-section=\"agents\"").unwrap();
    let models_pos = index.find("data-section=\"models\"").unwrap();
    let system_pos = index.find("data-section=\"system\"").unwrap();
    let logs_pos = index.find("data-section=\"logs\"").unwrap();
    assert!(
        chat_pos < inbox_pos
            && inbox_pos < whitelist_pos
            && whitelist_pos < brain_pos
            && brain_pos < agents_pos
            && agents_pos < models_pos
            && models_pos < system_pos
            && system_pos < logs_pos,
        "內部分類順序應為聊天／收件匣規則／收件匣白名單／大腦／Agent／模型／系統／日誌"
    );
    assert_no_forbidden_copy_in_assets();
    for path in handlers::Assets::iter()
        .filter(|path| path.as_ref() == "index.html" || path.starts_with("js/settings/"))
    {
        assert!(
            !asset(path.as_ref()).contains("disabled = true"),
            "{path} 不得含 disabled = true：缺檔時不得 disable 儲存"
        );
    }
    assert_no_asset_contains("config-path", "不得顯示設定檔路徑");
    assert!(index.contains("已設定"), "已有 token 應顯示「已設定」");
    assert_no_asset_contains("f-permissions.bypass_default", "設定頁不得含 bypass 勾選");
    assert_no_asset_contains("開機時略過權限確認", "設定頁不得含 bypass 文案");
    assert_no_asset_contains(">MCP token<", "設定頁不得顯示 MCP token 標籤");
    assert_no_asset_contains("label for=\"f-mcp.token\"", "設定頁不得顯示 MCP token 標籤");
    assert!(
        index.contains("id=\"f-mcp.token\" type=\"hidden\""),
        "MCP token 應以隱藏欄位承接遮罩值"
    );
    assert_no_asset_contains(
        "id=\"f-mcp.token\" type=\"text\"",
        "MCP token 不得為可見文字輸入框",
    );
    let settings_chat = asset("js/settings/chat.js");
    assert!(
        settings_chat.contains("showSection('chat')"),
        "載入後應顯示聊天分類"
    );
    let shell_status = asset("js/shell/status.js");
    assert!(
        shell_status.contains("/api/status"),
        "狀態工具應重抓 /api/status"
    );
    assert!(
        shell_status.contains("/api/logs"),
        "日誌工具應重抓 /api/logs"
    );
    let core_events = asset("js/core/events.js");
    assert!(core_events.contains("30000"), "斷線保底輪詢間隔為 30 秒");
    assert!(
        core_events.contains("onLiveEvent"),
        "前端應提供 onLiveEvent"
    );
    assert!(
        index.contains("js/core/events.js"),
        "index 應載入 events.js"
    );
}

#[test]
fn page_html_不顯示資料庫路徑() {
    assert_no_asset_contains("f-database", "不得有資料庫路徑輸入欄");
    assert_no_asset_contains("資料庫路徑", "不得顯示「資料庫路徑」文案");
}

#[test]
fn page_html_狀態頁含版本已運行與原因() {
    let index = asset("index.html");
    assert!(
        index.contains("aria-label=\"更新紀錄\""),
        "版本標示應可開啟更新紀錄"
    );
    assert!(index.contains("id=\"runtime-info\""), "應有運行資訊元素");
    assert!(
        index.contains("js/shell/changelog.js"),
        "應載入更新紀錄腳本"
    );
    assert!(index.contains("id=\"status-reason\""), "應顯示設定模式原因");
    let shell_status = asset("js/shell/status.js");
    assert!(
        shell_status.contains("function formatUptime"),
        "uptime_seconds 應轉成可讀時間"
    );
    assert_no_asset_contains("config-path", "狀態頁不得顯示設定檔路徑");
    assert_no_asset_contains("data-subsystem", "不得畫 Telegram／大腦／排程分燈");
}

#[test]
fn page_html_含簡易first_run() {
    let index = asset("index.html");
    assert!(
        index.contains("id=\"simple-setup\""),
        "應有簡易模式標記 simple-setup"
    );
    assert!(index.contains("進階設定"), "應能切到進階設定");
    assert!(
        index.contains("id=\"advanced-settings\""),
        "應有進階設定控制"
    );
    assert!(index.contains("Bot token"), "簡易表單應含 Bot token");
    assert!(index.contains("管理員 ID"), "簡易表單應含管理員 ID");
    assert!(index.contains("家用群組 ID"), "簡易表單應含家用群組 ID");
    let settings_actions = asset("js/settings/actions.js");
    assert!(
        settings_actions.contains("source === 'template'"),
        "僅 template 來源進入簡易模式"
    );
    assert!(
        settings_actions.contains("source === 'store'"),
        "store 來源維持完整四分類"
    );
}

#[test]
fn page_html_簡易儲存合成allowed() {
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("if (simpleMode)"),
        "簡易模式 collect 應走合成 allowed"
    );
    assert!(
        settings_form.contains("require_mention: false"),
        "合成 allowed 的 require_mention 為 false"
    );
    assert!(
        settings_form.contains("user_ids: [admin_id]"),
        "合成 allowed 的 user_ids 含 admin_id"
    );
}

#[test]
fn page_html_allowed_列含名稱輸入() {
    let chat_js = asset("js/settings/chat.js");
    assert!(
        chat_js.contains("data-f=\"label\""),
        "允許的 Chat 列應有名稱輸入框"
    );
    assert!(
        chat_js.contains("access.label"),
        "應以 access.label 帶入既有名稱"
    );
    assert!(
        chat_js.contains("if (label) access.label = label"),
        "空白名稱不得寫入 label 欄位"
    );
}

#[test]
fn page_html_記憶列表優先顯示_chat_label() {
    let memory_js = asset("js/data/memory.js");
    assert!(
        memory_js.contains("row.chat_label"),
        "memoryScopeLabel 應讀取 chat_label"
    );
}

#[test]
fn page_html_進階設定帶入三欄並預填allowlist() {
    let chat_js = asset("js/settings/chat.js");
    assert!(
        chat_js.contains("function openAdvanced"),
        "進階設定應切完整表單"
    );
    assert!(
        chat_js.contains("addAllowedRow(groupId"),
        "空 allowlist 應預填家用群組 ID"
    );
    let agents_js = asset("js/settings/agents.js");
    assert!(
        agents_js.contains("el('advanced-settings').onclick"),
        "進階設定按鈕應切換"
    );
}

#[test]
fn page_html_含新增列控制() {
    let index = asset("index.html");
    assert!(index.contains("id=\"add-allowed\""), "應能新增允許的聊天列");
    assert!(index.contains("id=\"add-agent\""), "應能新增 Agent 列");
    let chat_js = asset("js/settings/chat.js");
    assert!(
        chat_js.contains("if (!chatId && !userIdsText) continue"),
        "收集時應略過 chat id 與 user ids 都空的列"
    );
}

#[test]
fn page_html_agent列含profile不含命令參數() {
    let agents_js = asset("js/settings/agents.js");
    assert!(
        agents_js.contains("<select data-f=\"profile\">"),
        "Agent 列應有 profile 下拉"
    );
    assert!(agents_js.contains("value=\"claude-code\""));
    assert!(agents_js.contains("value=\"cursor\""));
    assert!(agents_js.contains("value=\"kiro\""));
    assert!(agents_js.contains("value=\"codex\""));
    assert_no_asset_contains("<label>命令</label>", "Agent 列不得有命令欄");
    assert_no_asset_contains("<label>參數</label>", "Agent 列不得有參數欄");
}

#[test]
fn page_html_含專案工具() {
    let index = asset("index.html");
    assert!(index.contains("id=\"context-new-project\""));
    assert!(asset("js/data/nav.js").contains("context-add-project"));
    let projects_js = asset("js/data/projects.js");
    assert!(projects_js.contains("/api/projects"));
    assert!(
        projects_js.contains("服務未就緒，無法管理專案"),
        "無 store 應顯示不可用提示"
    );
    assert!(
        index.contains("id=\"project-new-name\""),
        "新增表單應有名稱"
    );
    assert!(
        index.contains("id=\"project-new-path\""),
        "新增表單應有路徑"
    );
    assert!(
        index.contains("id=\"project-new-writable\""),
        "新增表單應有可寫"
    );
    assert!(
        index.contains("id=\"project-new-enabled\""),
        "新增表單應有啟用"
    );
    assert!(
        index.contains("id=\"project-new-description\""),
        "新增表單應有說明"
    );
    assert!(
        index.contains("id=\"project-new-aliases\""),
        "新增表單應有 aliases"
    );
    assert!(
        index.contains("id=\"project-new-system\""),
        "新增表單應有 system prompt"
    );
    assert_no_asset_contains("project_propose", "不得提供提議列表");
    assert_no_asset_contains("project-switch", "不得提供 session switch");
}

#[test]
fn page_html_不含範本工具() {
    let index = asset("index.html");
    assert_no_asset_contains("data-tool=\"template\"", "不含範本工具標籤");
    assert_no_asset_contains("template-card", "不含範本卡片");
    assert_no_asset_contains("/api/schedule-templates", "不呼叫排程範本 API");
    assert!(index.contains("新增排程請在 Telegram 告訴大腦"));
}

#[test]
fn page_html_模型欄用api_models做selector() {
    let settings_models = asset("js/settings/models.js");
    assert!(
        settings_models.contains("/api/models"),
        "模型欄應呼叫 /api/models"
    );
    let settings_agents = asset("js/settings/agents.js");
    assert!(
        settings_agents.contains("data-f=\"model\""),
        "Agent 列應有 model 下拉欄"
    );
    assert!(
        settings_models.contains("models.filter(m => m.enabled)"),
        "下拉選單應只列出 enabled 模型"
    );
}

#[test]
fn page_html_模型分類含模型清單區塊() {
    let index = asset("index.html");
    let models_panel = index
        .split("data-section-panel=\"models\"")
        .nth(1)
        .and_then(|s| s.split("data-section-panel=\"system\"").next())
        .expect("應有 models section");
    let agents_panel = index
        .split("data-section-panel=\"agents\"")
        .nth(1)
        .and_then(|s| s.split("data-section-panel=\"models\"").next())
        .expect("應有 agents section");
    assert!(models_panel.contains("id=\"model-catalog\""));
    assert!(
        !agents_panel.contains("id=\"model-catalog\""),
        "Agent 分類不得含模型清單"
    );
    for profile in ["claude-code", "cursor", "kiro", "codex", "agy"] {
        assert!(
            models_panel.contains(&format!("data-model-profile=\"{profile}\"")),
            "應有 {profile} 卡片"
        );
    }
    assert!(
        !models_panel.contains("data-refresh-profile=\"claude-code\""),
        "claude-code 不應有刷新控制"
    );
    let settings_models = asset("js/settings/models.js");
    for profile in ["cursor", "kiro", "codex", "agy"] {
        assert!(
            settings_models.contains("refresh=1"),
            "{profile} 刷新應帶 refresh=1"
        );
        assert!(
            models_panel.contains(&format!("data-refresh-profile=\"{profile}\"")),
            "應有 {profile} 刷新按鈕"
        );
    }
    assert!(settings_models.contains("/api/models/toggle"));
    assert!(settings_models.contains("model-row-disabled"));
    assert!(settings_models.contains("loadModelCatalogCard"));
    let settings_chat = asset("js/settings/chat.js");
    assert!(
        settings_chat.contains("if (name === 'models')"),
        "進入模型分類應載入 claude-code"
    );
    assert_no_asset_contains(
        "if (name === 'agents') {\n    loadModelCatalogCard('claude-code');",
        "進入 Agent 分類不得載入模型清單",
    );
}

#[test]
fn page_html_欄位錯誤會切到對應分類() {
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("function showFieldErrors"),
        "PUT 逐欄位錯誤應標紅"
    );
    assert!(
        settings_form.contains("function sectionFor"),
        "應把欄位對應到分類"
    );
    assert!(
        settings_form.contains("if (field.startsWith('chat.')) return 'chat'"),
        "chat.token 錯誤應對應聊天分類"
    );
    assert!(
        settings_form.contains("showSection(firstSection)"),
        "有欄位錯誤時應切到該分類"
    );
}

#[test]
fn settings_可讀取內建_brain_briefing_預設且含_agents_佔位() {
    let defaults = crate::brain::default_brain_briefing_template();
    assert!(
        defaults.contains("{{agents}}"),
        "預設模板應含 {{{{agents}}}}：{defaults}"
    );
    assert!(
        defaults.contains("{{operator}}"),
        "預設模板應含 {{{{operator}}}}：{defaults}"
    );
}

#[test]
fn page_html_大腦分類有_briefing_編輯器() {
    let index = asset("index.html");
    let brain_panel = index
        .split("data-section-panel=\"brain\"")
        .nth(1)
        .and_then(|s| s.split("data-section-panel=\"agents\"").next())
        .expect("應有 brain section");
    assert!(
        brain_panel.contains("id=\"f-brain.briefing\"") && brain_panel.contains("<textarea"),
        "大腦分類應有多行 briefing 欄位"
    );
    assert!(
        brain_panel.contains("內建預設") || brain_panel.contains("空白"),
        "應說明空白＝內建預設"
    );
    assert!(
        brain_panel.contains("{{agents}}"),
        "應說明 {{{{agents}}}} 佔位"
    );
    assert!(
        brain_panel.contains("{{operator}}"),
        "應說明 {{{{operator}}}} 佔位"
    );
    assert!(
        !brain_panel.contains("立即") && !brain_panel.contains("重送"),
        "不得宣稱存檔立即重送現行 session"
    );
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("f-brain.briefing")
            && settings_form.contains("config.brain && config.brain.briefing"),
        "fillForm／collect 應接上 brain.briefing"
    );
}

#[test]
fn page_html_大腦分類有_operator_salutation_欄位() {
    let index = asset("index.html");
    let brain_panel = index
        .split("data-section-panel=\"brain\"")
        .nth(1)
        .and_then(|s| s.split("data-section-panel=\"agents\"").next())
        .expect("應有 brain section");
    assert!(
        brain_panel.contains("id=\"f-brain.operator_salutation\"")
            && brain_panel.contains("<input"),
        "大腦分類應有單行稱呼欄位"
    );
    assert!(
        brain_panel.contains("{{operator}}"),
        "說明應提及 {{{{operator}}}}"
    );
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("f-brain.operator_salutation")
            && settings_form.contains("config.brain && config.brain.operator_salutation"),
        "fillForm／collect 應接上 brain.operator_salutation"
    );
}

#[test]
fn page_html_大腦分類有載入預設控制() {
    let index = asset("index.html");
    let brain_panel = index
        .split("data-section-panel=\"brain\"")
        .nth(1)
        .and_then(|s| s.split("data-section-panel=\"agents\"").next())
        .expect("應有 brain section");
    assert!(
        brain_panel.contains("id=\"load-brain-briefing-default\"")
            && brain_panel.contains("載入預設"),
        "大腦分類應有載入預設控制"
    );
    assert!(
        brain_panel.contains("覆寫") || index.contains("覆寫目前編輯"),
        "應提示載入會覆寫目前編輯內容"
    );
}

#[test]
fn page_html_載入預設從_api_defaults_填入且不自動存檔() {
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("settingsDefaults") && settings_form.contains("brain_briefing"),
        "載入預設應使用 API defaults.brain_briefing"
    );
    let agents_js = asset("js/settings/agents.js");
    assert!(
        agents_js.contains("load-brain-briefing-default"),
        "應有載入預設按鈕監聽器"
    );
    assert_no_asset_contains(
        "你是 telebrain 的協調者",
        "不得在前端資源硬編碼內建 briefing 全文",
    );
    let load_fn_start = settings_form
        .find("function loadBrainBriefingDefault")
        .expect("應有載入預設處理");
    let window =
        &settings_form[load_fn_start..load_fn_start.saturating_add(800).min(settings_form.len())];
    assert!(
        !window.contains("method: 'PUT'")
            && !window.contains("method:\"PUT\"")
            && !window.contains("/settings/api/config', {\n    method: 'PUT"),
        "載入預設不得自行 PUT 存檔：{window}"
    );
    assert!(
        settings_form.contains("setVal('f-brain.briefing'")
            || settings_form.contains("el('f-brain.briefing').value"),
        "載入預設應寫入 briefing textarea"
    );
    // defaults 缺失時不得以空字串覆寫
    assert!(
        settings_form.contains("typeof") && settings_form.contains("brain_briefing"),
        "defaults 缺失時應先檢查再填入"
    );
}

#[tokio::test]
async fn get_settings_回傳內嵌html() {
    let router = router(empty_state().await);
    let (status, headers, body) = call_full(router, get("/settings")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        headers
            .get(header::CACHE_CONTROL)
            .unwrap()
            .to_str()
            .unwrap(),
        "no-cache"
    );
    assert!(
        body.contains("<html"),
        "應為 HTML 頁面，實際開頭：{:.80}",
        body
    );
}

#[tokio::test]
async fn get_root_回傳內嵌html() {
    let router = router(empty_state().await);
    let (status, headers, body) = call_full(router, get("/")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        headers
            .get(header::CACHE_CONTROL)
            .unwrap()
            .to_str()
            .unwrap(),
        "no-cache"
    );
    assert!(
        body.contains("<html"),
        "應為 HTML 頁面，實際開頭：{:.80}",
        body
    );
}

#[tokio::test]
async fn static_assets_interface_contract() {
    let r = || async { router(empty_state().await) };

    // 1. GET /static/js/app.js: 200, Content-Type is JavaScript, Cache-Control: no-cache
    let (status, headers, _) = call_full(r().await, get("/static/js/app.js")).await;
    assert_eq!(status, StatusCode::OK);
    let content_type = headers.get(header::CONTENT_TYPE).unwrap().to_str().unwrap();
    assert!(
        content_type.contains("javascript"),
        "expected javascript content-type, got {content_type}"
    );
    assert_eq!(
        headers
            .get(header::CACHE_CONTROL)
            .unwrap()
            .to_str()
            .unwrap(),
        "no-cache"
    );

    // 2. GET /static/css/tokens.css: 200, Content-Type is text/css, Cache-Control: no-cache
    let (status, headers, _) = call_full(r().await, get("/static/css/tokens.css")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        headers.get(header::CONTENT_TYPE).unwrap().to_str().unwrap(),
        "text/css"
    );
    assert_eq!(
        headers
            .get(header::CACHE_CONTROL)
            .unwrap()
            .to_str()
            .unwrap(),
        "no-cache"
    );

    // 3. GET /static/nope.js: 404
    let (status, _, _) = call_full(r().await, get("/static/nope.js")).await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    // 4. GET /static/../Cargo.toml & GET /static/%2e%2e/Cargo.toml: 404
    let (status1, _, body1) = call_full(r().await, get("/static/../Cargo.toml")).await;
    assert_eq!(status1, StatusCode::NOT_FOUND);
    assert!(!body1.contains("[package]"));

    let (status2, _, body2) = call_full(r().await, get("/static/%2e%2e/Cargo.toml")).await;
    assert_eq!(status2, StatusCode::NOT_FOUND);
    assert!(!body2.contains("[package]"));

    // 5. Cross-origin GET /static/js/app.js: 403
    let req = Request::builder()
        .uri("/static/js/app.js")
        .header(header::HOST, "127.0.0.1:8765")
        .header(header::ORIGIN, "http://evil.com")
        .body(Body::empty())
        .unwrap();
    let (status, _, _) = call_full(r().await, req).await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[test]
fn frontend_script_loading_conforms_to_rules() {
    let index = asset("index.html");

    let mut script_srcs = Vec::new();
    for line in index.lines() {
        let trimmed = line.trim();
        if trimmed.starts_with("<script") {
            assert!(
                !trimmed.contains("async"),
                "script 不得有 async 屬性: {trimmed}"
            );
            assert!(
                !trimmed.contains("defer"),
                "script 不得有 defer 屬性: {trimmed}"
            );
            assert!(
                !trimmed.contains("type=\"module\""),
                "script 不得為 module: {trimmed}"
            );
            if let Some(src_start) = trimmed.find("src=\"") {
                let rest = &trimmed[src_start + 5..];
                if let Some(end) = rest.find('\"') {
                    let src = &rest[..end];
                    script_srcs.push(src.to_string());
                }
            } else {
                panic!("index.html 不得有 inline script: {trimmed}");
            }
        }
    }

    assert!(!script_srcs.is_empty(), "index.html 應引用 script");
    assert!(
        script_srcs[0].starts_with("/static/js/core/"),
        "第一個 script 必須位於 /static/js/core/: {}",
        script_srcs[0]
    );
    assert_eq!(
        script_srcs.last().unwrap(),
        "/static/js/app.js",
        "最後一個 script 必須為 /static/js/app.js"
    );

    for src in &script_srcs {
        assert!(
            src.starts_with("/static/"),
            "script 路徑必須以 /static/ 開頭: {src}"
        );
        let rel_path = src.trim_start_matches("/static/");
        assert!(
            handlers::Assets::get(rel_path).is_some(),
            "index.html 引用的 script 不存在: {rel_path}"
        );
    }

    for file in handlers::Assets::iter() {
        let path = file.as_ref();
        if path.starts_with("js/") && path.ends_with(".js") {
            let expected_src = format!("/static/{path}");
            assert!(
                script_srcs.contains(&expected_src),
                "js 檔案未被 index.html 引用: {path}"
            );
            let content = asset(path);
            for line in content.lines() {
                let trimmed = line.trim();
                assert!(
                    !trimmed.starts_with("import ") && !trimmed.starts_with("export "),
                    "{path} 不得含 import / export 陳述式: {trimmed}"
                );
            }
        }
    }
}

#[tokio::test]
async fn api_status_setup時回setup與原因() {
    let mut state = empty_state().await;
    state.runtime = Arc::new(Mutex::new(RuntimeStatus::setup("設定讀不到")));
    let router = router(state);
    let (status, body) = call(router, get("/api/status")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["mode"], "setup");
    let reason = json["reason"].as_str().expect("setup 應有 reason");
    assert!(!reason.is_empty(), "實際：{body}");
    assert_eq!(
        json["version"],
        env!("CARGO_PKG_VERSION"),
        "version 應為 Cargo 套件版本，實際：{body}"
    );
    let uptime = json["uptime_seconds"]
        .as_u64()
        .expect("uptime_seconds 應為非負整數");
    let _ = uptime;
}

#[tokio::test]
async fn api_status_running時reason為null() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/status")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["mode"], "running");
    assert!(json["reason"].is_null(), "實際：{body}");
    assert_eq!(
        json["version"],
        env!("CARGO_PKG_VERSION"),
        "version 應為 Cargo 套件版本，實際：{body}"
    );
    let uptime = json["uptime_seconds"]
        .as_u64()
        .expect("uptime_seconds 應為非負整數");
    let _ = uptime;
}

#[tokio::test]
async fn api_changelog_returns_current_version_and_releases() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/changelog")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["current_version"], env!("CARGO_PKG_VERSION"));
    let releases = json["releases"].as_array().expect("releases");
    assert!(!releases.is_empty());
    assert!(
        releases
            .iter()
            .all(|r| r["version"].as_str() != Some("Unreleased"))
    );
    let first = &releases[0];
    assert!(first["version"].as_str().is_some());
    assert!(first["sections"].is_array());
    let body_text = body.clone();
    assert!(
        !body_text.contains("<html"),
        "response must not include HTML"
    );
}

#[tokio::test]
async fn api_changelog_rejects_cross_origin() {
    let req = Request::builder()
        .method("GET")
        .uri("/api/changelog")
        .header(header::HOST, "127.0.0.1:8765")
        .header(header::ORIGIN, "http://evil.example")
        .body(Body::empty())
        .unwrap();
    let (status, _) = call(router(empty_state().await), req).await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn api_logs_無logs目錄時source為none() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/logs")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["source"], "none");
    assert_eq!(json["text"], "");
    let notice = json["notice"].as_str().expect("無檔時 notice 應非空");
    assert!(!notice.is_empty(), "實際：{body}");
}

#[tokio::test]
async fn api_logs_有今日檔時回檔尾() {
    let state = empty_state().await;
    let logs = state.db_path.parent().unwrap().join("logs");
    std::fs::create_dir_all(&logs).unwrap();
    let date = chrono::Local::now().format("%Y-%m-%d");
    let log_path = logs.join(format!("telebrain.log.{date}"));
    let head = b"HEAD-MARKER";
    let mid = vec![b'x'; 64 * 1024];
    let tail = b"TAIL-MARKER";
    let mut contents = Vec::new();
    contents.extend_from_slice(head);
    contents.extend_from_slice(&mid);
    contents.extend_from_slice(tail);
    std::fs::write(&log_path, &contents).unwrap();

    let router = router(state);
    let (status, body) = call(router, get("/api/logs")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["source"], "file");
    let text = json["text"].as_str().expect("應有 text");
    assert!(
        text.contains("TAIL-MARKER"),
        "應含檔尾，實際長度 {}",
        text.len()
    );
    assert!(!text.contains("HEAD-MARKER"), "超過 64KiB 應截斷檔頭");
    assert!(
        text.len() <= 64 * 1024,
        "text 不得超過 64KiB，實際 {}",
        text.len()
    );
}

#[tokio::test]
async fn get_config_遮罩token不回傳明文() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let router = router(seeded_state(&config).await);
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["source"], "store");
    assert!(
        json["notice"].is_null(),
        "讀得到設定時 notice 應為 null，實際：{body}"
    );
    assert_eq!(json["config"]["chat"]["token"], SECRET_MASK);
    assert_eq!(json["config"]["mcp"]["token"], SECRET_MASK);
    assert!(!body.contains("bot-token"), "回應不得含明文 token：{body}");
    assert!(
        !body.contains("mcp-token"),
        "回應不得含明文 mcp.token：{body}"
    );
    assert!(
        !body.contains("database"),
        "回應不得含 database 欄位：{body}"
    );
    assert!(
        json["config"].get("permissions").is_none(),
        "config JSON 不得含 permissions 鍵：{body}"
    );
}

#[tokio::test]
async fn get_config_無設定列時回傳範本() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["source"], "template");
    let notice = json["notice"].as_str().expect("缺設定 notice 應為非空字串");
    assert!(!notice.is_empty(), "實際：{body}");
    assert_no_forbidden_copy(notice);
    assert_eq!(json["config"]["chat"]["token"], "");
    assert_eq!(json["config"]["mcp"]["port"], 8765);
    assert_eq!(json["config"]["mcp"]["token"], SECRET_MASK);
    assert!(
        json["config"]["agents"].get("claude-code").is_some(),
        "範本應含 claude-code agent，實際：{body}"
    );
}

#[tokio::test]
async fn get_config_secret_hints_只回傳三個秘密欄位末四碼() {
    for (value, expected) in [
        ("", serde_json::Value::Null),
        ("abc1234", serde_json::Value::Null),
        ("abcd1234", serde_json::json!("1234")),
        ("秘密字元甲乙丙丁", serde_json::json!("甲乙丙丁")),
    ] {
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.chat.token = "123456:ABCDEFa1B2".into();
        config.inbox.user_client_api_hash = value.into();
        config.inbox.todo_mcp_token = value.into();
        let app = router(seeded_state(&config).await);
        let (status, body) = call(app, get("/settings/api/config")).await;
        assert_eq!(status, StatusCode::OK);
        let json: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(json["source"], "store");
        assert_eq!(
            json["secret_hints"],
            serde_json::json!({
                "chat.token": "a1B2",
                "inbox.user_client_api_hash": expected,
                "inbox.todo_mcp_token": expected,
            })
        );
        for secret in [config.chat.token.as_str(), config.mcp.token.as_str(), value] {
            if !secret.is_empty() {
                assert!(!body.contains(secret), "回應不得含完整秘密值");
            }
        }
    }
}

#[tokio::test]
async fn get_config_secret_hints_範本來源三者皆為null() {
    for mode in ["empty", "invalid", "unavailable"] {
        let state = if mode == "invalid" {
            let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
            config.chat.admin_id = 999;
            config.chat.token = "123456:ABCDEFa1B2".into();
            config.inbox.user_client_api_hash = "stored-api-hash-1234".into();
            config.inbox.todo_mcp_token = "stored-todo-token-5678".into();
            seeded_state(&config).await
        } else {
            empty_state().await
        };
        if mode == "unavailable" {
            state.settings_pool.close().await;
        }
        let (status, body) = call(router(state), get("/settings/api/config")).await;
        assert_eq!(status, StatusCode::OK);
        let json: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(json["source"], "template");
        assert_eq!(
            json["secret_hints"],
            serde_json::json!({
                "chat.token": null,
                "inbox.user_client_api_hash": null,
                "inbox.todo_mcp_token": null,
            })
        );
        for secret in [
            "123456:ABCDEFa1B2",
            "stored-api-hash-1234",
            "stored-todo-token-5678",
        ] {
            assert!(!body.contains(secret), "範本回應不得含完整秘密值");
        }
    }
}

#[tokio::test]
async fn get_config_設定損壞時回傳範本() {
    // 模擬「設定列存在但組不出合法 Config」：admin_id 不在任何 user_ids 裡。
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.chat.admin_id = 999;
    let router = router(seeded_state(&config).await);
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["source"], "template");
    let notice = json["notice"].as_str().expect("讀不到 notice 應為非空字串");
    assert!(!notice.is_empty(), "實際：{body}");
    assert_no_forbidden_copy(notice);
    assert_eq!(json["config"]["chat"]["token"], "");
    assert_eq!(json["config"]["mcp"]["token"], SECRET_MASK);
}

#[tokio::test]
async fn get_config_含_defaults_brain_briefing() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let router = router(seeded_state(&config).await);
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let defaults = json["defaults"]["brain_briefing"]
        .as_str()
        .expect("GET 應含 defaults.brain_briefing 字串");
    assert_eq!(
        defaults,
        crate::brain::default_brain_briefing_template(),
        "defaults.brain_briefing 須與內建模板同源"
    );
    assert!(
        defaults.contains("{{agents}}"),
        "預設應含 {{{{agents}}}}：{defaults}"
    );
    assert!(
        defaults.contains("{{operator}}"),
        "預設應含 {{{{operator}}}}：{defaults}"
    );
}

#[tokio::test]
async fn get_config_無設定列時仍含_defaults_brain_briefing() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(
        json["defaults"]["brain_briefing"].as_str(),
        Some(crate::brain::default_brain_briefing_template())
    );
}

#[tokio::test]
async fn put_config_忽略_defaults_不影響_briefing_持久化() {
    let mut config = minimal_with_free_port();
    config.brain.briefing = Some("keep-me {{agents}}".into());
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["defaults"] = serde_json::json!({
        "brain_briefing": "should-not-persist"
    });
    // 明確保留既有 briefing；defaults 不得改寫 persistence。
    assert_eq!(submitted["brain"]["briefing"], "keep-me {{agents}}");

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "含 defaults 的 PUT 應成功：{resp}");

    let row: Option<Option<String>> =
        sqlx::query_scalar("SELECT brain_briefing FROM app_settings WHERE id = 1")
            .fetch_optional(&pool)
            .await
            .unwrap();
    assert_eq!(row, Some(Some("keep-me {{agents}}".into())));
}

async fn stored_heartbeat(pool: &sqlx::SqlitePool) -> crate::config::HeartbeatConfig {
    let crate::db::settings::LoadOutcome::Loaded(config) =
        crate::db::settings::load(pool).await.unwrap()
    else {
        panic!("應可載入設定");
    };
    config.heartbeat
}

#[tokio::test]
async fn put_config_payload_無_heartbeat_鍵時保留既有值() {
    let mut config = minimal_with_free_port();
    config.heartbeat.enabled = true;
    config.heartbeat.interval_minutes = 15;
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted.as_object_mut().unwrap().remove("heartbeat");

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");
    let heartbeat = stored_heartbeat(&pool).await;
    assert!(heartbeat.enabled);
    assert_eq!(heartbeat.interval_minutes, 15);
}

#[tokio::test]
async fn put_config_heartbeat_啟用後寫入() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["heartbeat"] = serde_json::json!({ "enabled": true, "interval_minutes": 15, "active_hours": "08:00-23:00" });

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");
    let heartbeat = stored_heartbeat(&pool).await;
    assert!(heartbeat.enabled);
    assert_eq!(heartbeat.interval_minutes, 15);
    assert_eq!(heartbeat.active_hours.as_deref(), Some("08:00-23:00"));
}

#[tokio::test]
async fn put_config_heartbeat_時段不合法回欄位錯誤且不寫入() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["heartbeat"] = serde_json::json!({ "enabled": true, "interval_minutes": 15, "active_hours": "25:00-26:00" });

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{resp}");
    assert!(resp.contains("heartbeat.active_hours"), "實際：{resp}");
    assert_eq!(
        stored_heartbeat(&pool).await,
        crate::config::HeartbeatConfig::default()
    );
}

#[test]
fn 設定頁含心跳欄位並隨存檔送出() {
    let index = asset("index.html");
    for needle in [
        "f-heartbeat.enabled",
        "f-heartbeat.interval_minutes",
        "f-heartbeat.active_hours",
    ] {
        assert!(index.contains(needle), "設定頁缺少 {needle}");
    }
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("heartbeat: {"),
        "設定頁缺少 heartbeat 存檔欄位"
    );
}

/// 指定一個當下空閒的 mcp port，避免與本機正在跑的服務撞 port。
fn minimal_with_free_port() -> crate::config::Config {
    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.mcp.port = free;
    config
}

fn valid_put_body() -> serde_json::Value {
    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    serde_json::json!({
        "chat": {
            "token": "bot-token",
            "admin_id": 1,
            "group_id": -100,
            "allowed": {
                "-100": { "user_ids": [1] }
            }
        },
        "mcp": {
            "host": "127.0.0.1",
            "port": free,
            "token": "mcp-token"
        },
        "brain": { "agent": "claude-code" },
        "agents": {
            "claude-code": { "command": "claude" }
        }
    })
}

#[tokio::test]
async fn put_config_無設定列時首次儲存建立設定() {
    let state = empty_state().await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (status, body) = call(
        router,
        json_req("PUT", "/settings/api/config", valid_put_body()),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert_eq!(reloaded.chat.token, "bot-token");
    assert_eq!(reloaded.chat.admin_id, 1);
    assert_eq!(reloaded.chat.group_id, -100);
    assert!(reloaded.chat.allowed.contains_key(&-100));
}

#[tokio::test]
async fn put_config_首次存檔_mcp_token_遮罩時自動產生() {
    let state = empty_state().await;
    let pool = state.settings_pool.clone();
    let router = router(state);
    let mut body = valid_put_body();
    body["mcp"]["token"] = serde_json::json!(SECRET_MASK);

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", body)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");
    let json: serde_json::Value = serde_json::from_str(&resp).unwrap();
    assert_eq!(json["ok"], true);

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert!(
        !reloaded.mcp.token.is_empty(),
        "首次存檔應產生非空 mcp.token"
    );
    assert!(
        !reloaded.mcp.token.contains('-'),
        "產生的 mcp.token 應為 hyphen-less，實際：{}",
        reloaded.mcp.token
    );
    assert_ne!(reloaded.mcp.token, SECRET_MASK);
}

#[tokio::test]
async fn put_config_有既有列時_mcp_token_一律保留原值() {
    let config = minimal_with_free_port();
    let original_mcp = config.mcp.token.clone();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["mcp"]["token"] = serde_json::json!("attacker-forged-token");
    submitted["brain"]["model"] = serde_json::json!("haiku");

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert_eq!(
        reloaded.mcp.token, original_mcp,
        "有既有列時 mcp.token 不得被請求值覆寫"
    );
    assert_eq!(reloaded.brain.model.as_deref(), Some("haiku"));
}

/// 首次存檔產生的 mcp.token 可被 MCP server 的 Bearer 驗證接受。
#[tokio::test]
async fn 首次存檔產生的_mcp_token_可通過_bearer_驗證() {
    use crate::db::store::Store;
    use crate::db::userdata::UserDataStore;
    use crate::mcp::relay::ReplyRelay;
    use crate::mcp::server::build_router;
    use crate::mcp::tools::Tools;
    use axum::http::header;

    let state = empty_state().await;
    let pool = state.settings_pool.clone();
    let settings_router = router(state);
    let mut body = valid_put_body();
    body["mcp"]["token"] = serde_json::json!(SECRET_MASK);

    let (status, resp) = call(
        settings_router,
        json_req("PUT", "/settings/api/config", body),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    let token = reloaded.mcp.token.clone();
    assert!(!token.is_empty() && token != SECRET_MASK);

    let dir = temp_dir();
    let store = Store::connect(dir.join("mcp.db")).await.unwrap();
    let relay = Arc::new(ReplyRelay::new());
    let tools = Tools::new(
        Arc::new(UserDataStore::new(store.pool().clone())),
        vec![],
        "Asia/Taipei".into(),
        relay.clone(),
        None,
        -100,
        None,
        None,
        dir,
        None,
    );
    let mcp = build_router(tools, relay, &token);
    let ok = mcp
        .clone()
        .oneshot(
            Request::builder()
                .uri("/internal/reply-relay?chat_id=1")
                .header(header::AUTHORIZATION, format!("Bearer {token}"))
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_ne!(
        ok.status(),
        StatusCode::UNAUTHORIZED,
        "產生的 token 應通過 MCP Bearer 驗證，實際：{}",
        ok.status()
    );

    let denied = mcp
        .oneshot(
            Request::builder()
                .uri("/internal/reply-relay?chat_id=1")
                .header(header::AUTHORIZATION, "Bearer wrong")
                .body(Body::empty())
                .unwrap(),
        )
        .await
        .unwrap();
    assert_eq!(denied.status(), StatusCode::UNAUTHORIZED);
}

#[tokio::test]
async fn put_config_allowed_label_有值與留白() {
    let state = empty_state().await;
    let pool = state.settings_pool.clone();
    let router = router(state);
    let mut body = valid_put_body();
    body["chat"]["allowed"] = serde_json::json!({
        "-100": { "user_ids": [1], "label": "工程群" },
        "-200": { "user_ids": [1] }
    });
    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", body)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert_eq!(
        reloaded.chat.allowed.get(&-100).unwrap().label.as_deref(),
        Some("工程群")
    );
    assert_eq!(reloaded.chat.allowed.get(&-200).unwrap().label, None);
}

#[tokio::test]
async fn put_config_kiro_profile無command寫出預設且可多名() {
    use crate::config::AgentProfileName;
    let state = empty_state().await;
    let pool = state.settings_pool.clone();
    let router = router(state);
    let mut body = valid_put_body();
    body["agents"] = serde_json::json!({
        "claude-code": { "command": "claude" },
        "kiro": { "profile": "kiro", "enabled": true },
        "crm-devops": { "profile": "kiro", "enabled": true, "good_at": "crm" }
    });

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", body)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    for name in ["kiro", "crm-devops"] {
        let agent = reloaded.agents.get(name).expect(name);
        assert_eq!(agent.profile, AgentProfileName::Kiro);
        assert_eq!(agent.command, "kiro-cli");
        let args = agent.args.as_ref().expect("save 應寫出 args");
        assert!(args.iter().any(|a| a == "acp"), "{name} args={args:?}");
    }
    assert_eq!(reloaded.agents.get("crm-devops").unwrap().good_at, "crm");
}

#[tokio::test]
async fn put_config_遮罩token保留原值() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["brain"]["model"] = serde_json::json!("haiku");

    let (status, body) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert_eq!(
        reloaded.chat.token, "bot-token",
        "遮罩未動的 token 應保留原值"
    );
    assert_eq!(reloaded.brain.model.as_deref(), Some("haiku"));
}

#[tokio::test]
async fn put_config_port被佔用時回400逐欄位錯誤且不動原設定() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
    let occupied = held.local_addr().unwrap().port();

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["mcp"]["port"] = serde_json::json!(occupied);

    let (status, body) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let fields: Vec<&str> = json["errors"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|e| e["field"].as_str())
        .collect();
    assert!(fields.contains(&"mcp.port"), "實際：{fields:?}");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("驗證失敗不應清空既有設定");
    };
    assert_eq!(reloaded.mcp.port, config.mcp.port, "驗證失敗不得動原設定");
}

#[test]
fn put_config_路徑不重送_briefing() {
    let src = include_str!("handlers.rs");
    let start = src
        .find("async fn put_config")
        .expect("handlers.rs 應有 put_config");
    let rest = &src[start..];
    let end = rest[1..]
        .find("\nasync fn ")
        .map(|i| i + 1)
        .unwrap_or(rest.len());
    let body = &rest[..end];
    assert!(
        !body.contains("briefing(")
            && !body.contains("reload_session")
            && !body.contains(".prompt("),
        "put_config 不得因存檔重送 briefing 或重建 session"
    );
}

#[tokio::test]
async fn put_config_清空_briefing_後_db_為_null() {
    let mut config = minimal_with_free_port();
    config.brain.briefing = Some("custom template {{agents}}".into());
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    assert_eq!(
        submitted["brain"]["briefing"].as_str(),
        Some("custom template {{agents}}")
    );
    submitted["brain"]["briefing"] = serde_json::json!("");

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let row: Option<Option<String>> =
        sqlx::query_scalar("SELECT brain_briefing FROM app_settings WHERE id = 1")
            .fetch_optional(&pool)
            .await
            .unwrap();
    assert_eq!(row, Some(None), "清空後應為 NULL");
}

#[tokio::test]
async fn put_config_operator_salutation_往返() {
    let mut config = minimal_with_free_port();
    config.brain.operator_salutation = Some("阿明".into());
    let state = seeded_state(&config).await;
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let json = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    assert_eq!(
        json["config"]["brain"]["operator_salutation"].as_str(),
        Some("阿明")
    );

    let mut submitted = json["config"].clone();
    submitted["brain"]["operator_salutation"] = serde_json::json!("小美");
    let (status, resp) = call(
        router.clone(),
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let (_, body) = call(router, get("/settings/api/config")).await;
    let json = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    assert_eq!(
        json["config"]["brain"]["operator_salutation"].as_str(),
        Some("小美")
    );
}

#[tokio::test]
async fn put_config_清空_operator_salutation_後_db_為_null() {
    let mut config = minimal_with_free_port();
    config.brain.operator_salutation = Some("阿明".into());
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);

    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["brain"]["operator_salutation"] = serde_json::json!("");

    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::OK, "實際：{resp}");

    let row: Option<Option<String>> =
        sqlx::query_scalar("SELECT operator_salutation FROM app_settings WHERE id = 1")
            .fetch_optional(&pool)
            .await
            .unwrap();
    assert_eq!(row, Some(None), "清空後應為 NULL");
}

#[tokio::test]
async fn check_port_已佔用與空閒() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let router = router(seeded_state(&config).await);

    let held = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
    let occupied = held.local_addr().unwrap().port();
    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/check-port",
            serde_json::json!({"host": "127.0.0.1", "port": occupied}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["available"],
        false
    );

    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let (_, body) = call(
        router,
        json_req(
            "POST",
            "/settings/api/check-port",
            serde_json::json!({"host": "127.0.0.1", "port": free}),
        ),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["available"],
        true
    );
}

#[tokio::test]
async fn check_port_以loopback為準_忽略請求中的host() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let router = router(seeded_state(&config).await);
    let free = std::net::TcpListener::bind(("127.0.0.1", 0))
        .unwrap()
        .local_addr()
        .unwrap()
        .port();
    let (_, body) = call(
        router,
        json_req(
            "POST",
            "/settings/api/check-port",
            serde_json::json!({"host": "203.0.113.1", "port": free}),
        ),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["available"],
        true
    );
}

#[tokio::test]
async fn apply_回呼成功與失敗都反映於回應() {
    let (store, db_path) = connect_seeded(&parse_and_validate(MINIMAL_VALID).unwrap()).await;
    let pool = store.pool().clone();
    let ok_state = SettingsState {
        db_path: Arc::new(db_path.clone()),
        settings_pool: pool.clone(),
        bound_by_us: None,
        apply: Arc::new(|| Box::pin(async { Ok(()) })),
        runtime: Arc::new(Mutex::new(RuntimeStatus::running())),
        settings_pending_apply: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: super::default_login_backend_factory(),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: super::default_recent_dialogs_provider(),
        receive_health_provider: super::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: super::EventHub::new(),
    };
    let (_, body) = call(
        router(ok_state),
        json_req("POST", "/settings/api/apply", serde_json::json!({})),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["ok"],
        true
    );

    let fail_state = SettingsState {
        db_path: Arc::new(db_path),
        settings_pool: pool,
        bound_by_us: None,
        apply: Arc::new(|| Box::pin(async { Err("重建失敗：port 被佔用".to_string()) })),
        runtime: Arc::new(Mutex::new(RuntimeStatus::running())),
        settings_pending_apply: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: super::default_login_backend_factory(),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: super::default_recent_dialogs_provider(),
        receive_health_provider: super::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: super::EventHub::new(),
    };
    let (_, body) = call(
        router(fail_state),
        json_req("POST", "/settings/api/apply", serde_json::json!({})),
    )
    .await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("重建失敗"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn 跨源請求被擋_同源與無origin放行() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let router = router(seeded_state(&config).await);

    let cross = Request::builder()
        .method("POST")
        .uri("/settings/api/apply")
        .header("content-type", "application/json")
        .header("host", "127.0.0.1:8765")
        .header("origin", "http://evil.example")
        .body(Body::from("{}"))
        .unwrap();
    let (status, _) = call(router.clone(), cross).await;
    assert_eq!(status, StatusCode::FORBIDDEN);

    let same = Request::builder()
        .method("POST")
        .uri("/settings/api/apply")
        .header("content-type", "application/json")
        .header("host", "127.0.0.1:8765")
        .header("origin", "http://127.0.0.1:8765")
        .body(Body::from("{}"))
        .unwrap();
    let (status, _) = call(router, same).await;
    assert_eq!(status, StatusCode::OK);
}

#[tokio::test]
async fn memories_無store回503() {
    let router = router(empty_state().await);
    let (status, body) = call(router.clone(), get("/api/memories")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("服務未就緒"),
        "實際：{body}"
    );

    let (status, _) = call(
        router,
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "x" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
}

#[tokio::test]
async fn memories_list_附加_chat_label() {
    let mut config = minimal_with_free_port();
    config.chat.allowed.get_mut(&-100).unwrap().label = Some("工程群".into());
    config.chat.allowed.insert(
        -300,
        crate::config::ChatAccess {
            user_ids: vec![1],
            require_mention: false,
            thread_ids: None,
            label: None,
        },
    );
    let state = seeded_state_with_store(&config).await;
    let ud = crate::db::userdata::UserDataStore::new(state.settings_pool.clone());
    ud.add_memory("全域", None, None).await.unwrap();
    ud.add_memory("有標籤", Some("-100"), None).await.unwrap();
    ud.add_memory("無對應", Some("-200"), None).await.unwrap();
    let router = router(state);

    let (status, body) = call(router, get("/api/memories")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let list = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    let memories = list["memories"].as_array().unwrap();
    assert_eq!(memories.len(), 3);

    let by_content = |c: &str| {
        memories
            .iter()
            .find(|m| m["content"] == c)
            .unwrap_or_else(|| panic!("找不到 {c}"))
            .clone()
    };
    assert!(by_content("全域")["chat_label"].is_null());
    assert_eq!(by_content("有標籤")["chat_label"], "工程群");
    assert!(by_content("無對應")["chat_label"].is_null());
}

#[tokio::test]
async fn memories_list與crud() {
    let state = test_state_with_store().await;
    let router = router(state);

    let (status, body) = call(router.clone(), get("/api/memories")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["memories"].as_array().unwrap().len(), 0);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "全域偏好" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let global_id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({
                "content": "thread約定",
                "chat_id": "C",
                "message_thread_id": "T"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let scoped_id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();

    let (status, body) = call(router.clone(), get("/api/memories")).await;
    assert_eq!(status, StatusCode::OK);
    let list = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    assert_eq!(list["memories"].as_array().unwrap().len(), 2);
    let scoped = list["memories"]
        .as_array()
        .unwrap()
        .iter()
        .find(|r| r["id"] == scoped_id)
        .unwrap();
    assert_eq!(scoped["is_global"], false);
    assert_eq!(scoped["chat_id"], "C");
    assert_eq!(scoped["message_thread_id"], "T");

    let (status, body) = call(
        router.clone(),
        json_req(
            "PUT",
            &format!("/api/memories/{scoped_id}"),
            serde_json::json!({ "content": "新" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["ok"],
        true
    );

    let (status, body) = call(router.clone(), get("/api/memories")).await;
    assert_eq!(status, StatusCode::OK);
    let list = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    let updated = list["memories"]
        .as_array()
        .unwrap()
        .iter()
        .find(|r| r["id"] == scoped_id)
        .unwrap();
    assert_eq!(updated["content"], "新");
    assert_eq!(updated["chat_id"], "C");
    assert_eq!(updated["message_thread_id"], "T");

    let (status, _) = call(
        router.clone(),
        Request::builder()
            .method("DELETE")
            .uri(format!("/api/memories/{global_id}"))
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::OK);

    let (status, body) = call(router.clone(), get("/api/memories")).await;
    assert_eq!(status, StatusCode::OK);
    let list = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    assert_eq!(list["memories"].as_array().unwrap().len(), 1);
    assert_eq!(list["memories"][0]["id"], scoped_id);
}

#[tokio::test]
async fn memories_驗證失敗與404() {
    let state = test_state_with_store().await;
    let router = router(state);

    let (status, _) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "   " }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "x".repeat(crate::db::userdata::MEMORY_MAX_CHARS + 1) }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "ok" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();

    let (status, _) = call(
        router.clone(),
        json_req(
            "PUT",
            &format!("/api/memories/{id}"),
            serde_json::json!({ "content": "   " }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        router.clone(),
        json_req(
            "PUT",
            "/api/memories/99999",
            serde_json::json!({ "content": "新" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    let (status, _) = call(
        router.clone(),
        Request::builder()
            .method("DELETE")
            .uri("/api/memories/99999")
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    // 達上限：已有 1 筆，再加到 MEMORY_MAX_COUNT 後拒絕
    for i in 1..crate::db::userdata::MEMORY_MAX_COUNT {
        let (status, _) = call(
            router.clone(),
            json_req(
                "POST",
                "/api/memories",
                serde_json::json!({ "content": format!("m{i}") }),
            ),
        )
        .await;
        assert_eq!(status, StatusCode::OK, "第 {i} 筆應成功");
    }
    let (status, _) = call(
        router,
        json_req(
            "POST",
            "/api/memories",
            serde_json::json!({ "content": "overflow" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
}

#[tokio::test]
async fn projects_無store回503() {
    let router = router(empty_state().await);
    let (status, body) = call(router.clone(), get("/api/projects")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("服務未就緒"),
        "實際：{body}"
    );

    let (status, _) = call(
        router,
        json_req(
            "POST",
            "/api/projects",
            serde_json::json!({ "name": "demo", "path": "." }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
}

#[tokio::test]
async fn projects_post_get_round_trip_aliases為陣列() {
    let dir = temp_dir();
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("demo");
    std::fs::create_dir_all(&path).unwrap();
    let router = router(test_state_with_store().await);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/projects",
            serde_json::json!({
                "name": "demo",
                "path": path.to_str().unwrap(),
                "aliases": ["d"]
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let created: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(created["ok"], true);
    let id = created["id"].as_i64().expect("應回 id");

    let (status, body) = call(router, get("/api/projects")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let row = json["projects"]
        .as_array()
        .unwrap()
        .iter()
        .find(|p| p["id"] == id)
        .expect("GET 應含新增列");
    assert_eq!(row["name"], "demo");
    assert_eq!(row["writable"], false);
    assert_eq!(row["enabled"], true);
    assert!(row["aliases"].is_array());
    assert_eq!(row["aliases"][0], "d");
}

#[tokio::test]
async fn projects_put改writable_enabled_delete未知id404_缺目錄post400() {
    let dir = temp_dir();
    std::fs::create_dir_all(&dir).unwrap();
    let path = dir.join("crm");
    std::fs::create_dir_all(&path).unwrap();
    let router = router(test_state_with_store().await);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/projects",
            serde_json::json!({ "name": "crm", "path": path.to_str().unwrap() }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();

    let (status, body) = call(
        router.clone(),
        json_req(
            "PUT",
            &format!("/api/projects/{id}"),
            serde_json::json!({
                "name": "crm-tool",
                "path": path.to_str().unwrap(),
                "writable": true,
                "enabled": false
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let (status, body) = call(router.clone(), get("/api/projects")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let row = json["projects"]
        .as_array()
        .unwrap()
        .iter()
        .find(|p| p["id"] == id)
        .unwrap();
    assert_eq!(row["name"], "crm-tool");
    assert_eq!(row["writable"], true);
    assert_eq!(row["enabled"], false);

    let (status, _) = call(
        router.clone(),
        Request::builder()
            .method("DELETE")
            .uri("/api/projects/99999")
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/projects",
            serde_json::json!({ "name": "missing", "path": "/definitely/does/not/exist" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
    let listed = call(router, get("/api/projects")).await.1;
    let listed: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert!(
        listed["projects"]
            .as_array()
            .unwrap()
            .iter()
            .all(|p| p["name"] != "missing")
    );
}

#[tokio::test]
async fn models_有store回claude_code_seed列() {
    let state = test_state_with_store().await;
    let router = router(state);
    let (status, body) = call(router, get("/api/models?profile=claude-code")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["profile"], "claude-code");
    let models = json["models"].as_array().expect("models 應為陣列");
    let ids: Vec<&str> = models.iter().filter_map(|m| m["id"].as_str()).collect();
    assert!(ids.contains(&"haiku"), "應含 haiku，實際：{ids:?}");
    assert!(ids.contains(&"opus"), "應含 opus，實際：{ids:?}");
    let haiku = models.iter().find(|m| m["id"] == "haiku").unwrap();
    assert_eq!(haiku["source"], "seed");
    assert_eq!(haiku["enabled"], true);
    for m in models {
        assert!(
            m["enabled"].is_boolean(),
            "每筆模型應含 enabled 布林值：{m}"
        );
    }
}

#[tokio::test]
async fn models_toggle_成功404與無store503() {
    let state = test_state_with_store().await;
    let router = router(state);

    let (status, body) = call(
        router.clone(),
        json_req(
            "PUT",
            "/api/models/toggle",
            serde_json::json!({
                "profile": "claude-code",
                "model_id": "haiku",
                "enabled": false
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["ok"],
        true
    );

    let (_, body) = call(router.clone(), get("/api/models?profile=claude-code")).await;
    let json = serde_json::from_str::<serde_json::Value>(&body).unwrap();
    let haiku = json["models"]
        .as_array()
        .unwrap()
        .iter()
        .find(|m| m["id"] == "haiku")
        .unwrap();
    assert_eq!(haiku["enabled"], false);

    let (status, _) = call(
        router.clone(),
        json_req(
            "PUT",
            "/api/models/toggle",
            serde_json::json!({
                "profile": "claude-code",
                "model_id": "missing-model",
                "enabled": false
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    let no_store = super::router(empty_state().await);
    let (status, _) = call(
        no_store,
        json_req(
            "PUT",
            "/api/models/toggle",
            serde_json::json!({
                "profile": "claude-code",
                "model_id": "haiku",
                "enabled": true
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
}

#[tokio::test]
async fn models_無store回503() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/models?profile=claude-code")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "實際：{body}");
}

#[tokio::test]
async fn models_未知profile回400() {
    let state = test_state_with_store().await;
    let router = router(state);
    let (status, body) = call(router, get("/api/models?profile=unknown-xyz")).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
}

/// 設定裡把 kiro 的 command 指到自訂路徑（例如 CLI 不在 PATH 上）時，
/// 刷新應該呼叫那個路徑，而不是硬編的 `kiro-cli`。
#[tokio::test]
async fn models_kiro刷新時用設定裡的自訂command() {
    let dir = temp_dir();
    std::fs::create_dir_all(&dir).unwrap();
    #[cfg(windows)]
    let script = {
        let p = dir.join("fake-kiro.bat");
        std::fs::write(
            &p,
            "@echo off\r\necho [{\"modelId\":\"custom-model\",\"label\":\"Custom Model\"}]",
        )
        .unwrap();
        p
    };
    #[cfg(not(windows))]
    let script = {
        let p = dir.join("fake-kiro");
        std::fs::write(
            &p,
            "#!/bin/sh\necho '[{\"modelId\":\"custom-model\",\"label\":\"Custom Model\"}]'",
        )
        .unwrap();
        std::fs::set_permissions(&p, std::os::unix::fs::PermissionsExt::from_mode(0o755)).unwrap();
        p
    };
    let command = script.to_str().unwrap().to_string();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.agents.insert(
        "kiro".to_string(),
        crate::config::AgentConfig {
            command,
            args: None,
            model: None,
            effort: None,
            good_at: String::new(),
            enabled: true,
            profile: crate::config::AgentProfileName::Kiro,
        },
    );
    let state = seeded_state_with_store(&config).await;
    let router = router(state);

    let (status, body) = call(router, get("/api/models?profile=kiro")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let models = json["models"].as_array().expect("models 應為陣列");
    let ids: Vec<&str> = models.iter().filter_map(|m| m["id"].as_str()).collect();
    assert!(
        ids.contains(&"custom-model"),
        "應呼叫設定裡的自訂 command 並取回結果，實際：{body}"
    );
}

#[tokio::test]
async fn models_agy刷新時用設定裡的自訂command() {
    let dir = temp_dir();
    std::fs::create_dir_all(&dir).unwrap();
    #[cfg(windows)]
    let script = {
        let p = dir.join("fake-agy.bat");
        std::fs::write(&p, "@echo off\r\necho custom-agy-model\tCustom Agy Model").unwrap();
        p
    };
    #[cfg(not(windows))]
    let script = {
        let p = dir.join("fake-agy");
        std::fs::write(
            &p,
            "#!/bin/sh\nprintf 'custom-agy-model\tCustom Agy Model\\n'",
        )
        .unwrap();
        std::fs::set_permissions(&p, std::os::unix::fs::PermissionsExt::from_mode(0o755)).unwrap();
        p
    };
    let command = script.to_str().unwrap().to_string();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.agents.insert(
        "agy".to_string(),
        crate::config::AgentConfig {
            command,
            args: None,
            model: None,
            effort: None,
            good_at: String::new(),
            enabled: true,
            profile: crate::config::AgentProfileName::Agy,
        },
    );
    let state = seeded_state_with_store(&config).await;
    let router = router(state);

    let (status, body) = call(router, get("/api/models?profile=agy")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let models = json["models"].as_array().expect("models 應為陣列");
    let ids: Vec<&str> = models.iter().filter_map(|m| m["id"].as_str()).collect();
    assert!(
        ids.contains(&"custom-agy-model"),
        "應呼叫設定裡的自訂 command 並取回結果，實際：{body}"
    );
}

#[tokio::test]
async fn sessions_無store回503() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/sessions")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("服務未就緒"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn sessions_list含專案名稱並依更新時間新到舊排序() {
    let state = test_state_with_store().await;
    let store = state.store.clone().unwrap();
    store
        .upsert_session("chat-a", None, "acp-a", "claude", None, None)
        .await
        .unwrap();
    store
        .upsert_session("chat-b", Some("t1"), "acp-b", "claude", None, None)
        .await
        .unwrap();
    store
        .set_session_summary("chat-b", Some("t1"), Some("摘要文字"))
        .await
        .unwrap();
    let router = router(state);

    let (status, body) = call(router, get("/api/sessions")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let sessions = json["sessions"].as_array().unwrap();
    assert_eq!(sessions.len(), 2);
    let by_chat_b = sessions
        .iter()
        .find(|s| s["chat_id"] == "chat-b")
        .expect("應含 chat-b");
    assert_eq!(by_chat_b["thread_id"], "t1");
    assert_eq!(by_chat_b["summary"], "摘要文字");
    assert!(by_chat_b["project_name"].is_null());
}

async fn insert_schedule(pool: &sqlx::sqlite::SqlitePool, title: &str, status: &str) -> i64 {
    sqlx::query_scalar(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, \
         status, chat_id, sphere) VALUES (?, 'static', 'x', '0 9 * * *', 1, \
         '2026-08-02 01:00:00', ?, '-100', 'personal') RETURNING id",
    )
    .bind(title)
    .bind(status)
    .fetch_one(pool)
    .await
    .unwrap()
}

#[tokio::test]
async fn schedules_無store回503() {
    let router = router(empty_state().await);
    let (status, body) = call(router, get("/api/schedules")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("服務未就緒"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn schedules_預設status篩選active() {
    let state = test_state_with_store().await;
    let store = state.store.clone().unwrap();
    insert_schedule(store.pool(), "still-active", "active").await;
    let done_id = insert_schedule(store.pool(), "finished", "active").await;
    sqlx::query("UPDATE schedules SET status = 'done' WHERE id = ?")
        .bind(done_id)
        .execute(store.pool())
        .await
        .unwrap();
    let router = router(state);

    let (status, body) = call(router.clone(), get("/api/schedules?status=active")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let titles: Vec<&str> = json["schedules"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|s| s["title"].as_str())
        .collect();
    assert_eq!(titles, vec!["still-active"], "實際：{body}");

    let (status, body) = call(router.clone(), get("/api/schedules?status=done")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let titles: Vec<&str> = json["schedules"]
        .as_array()
        .unwrap()
        .iter()
        .filter_map(|s| s["title"].as_str())
        .collect();
    assert_eq!(titles, vec!["finished"], "實際：{body}");

    let (status, body) = call(router, get("/api/schedules?status=all")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(
        json["schedules"].as_array().unwrap().len(),
        2,
        "實際：{body}"
    );
}

fn json_of(body: &str) -> serde_json::Value {
    serde_json::from_str(body).unwrap_or_else(|e| panic!("非 JSON：{e}：{body}"))
}

struct FixedScheduleDrafter {
    delay: std::time::Duration,
    decline: Option<String>,
    chat_id: String,
}

#[async_trait::async_trait]
impl crate::schedule_draft::ScheduleDrafter for FixedScheduleDrafter {
    async fn draft(
        &self,
        _sentence: &str,
        _context: &crate::schedule_draft::DraftContext,
    ) -> Result<crate::schedule_draft::ScheduleDraft, crate::schedule_draft::DraftError> {
        tokio::time::sleep(self.delay).await;
        if let Some(reason) = &self.decline {
            return Err(crate::schedule_draft::DraftError::Declined(reason.clone()));
        }
        Ok(crate::schedule_draft::ScheduleDraft {
            title: "寫週報".into(),
            kind: "static".into(),
            prompt: "記得寫週報".into(),
            is_recurring: true,
            cron: "0 9 * * 1".into(),
            sphere: "work".into(),
            chat_id: self.chat_id.clone(),
            agent_type: None,
            project: None,
        })
    }
}

fn post_json(uri: &str, body: serde_json::Value) -> Request<Body> {
    Request::builder()
        .method("POST")
        .uri(uri)
        .header(header::HOST, "127.0.0.1")
        .header("content-type", "application/json")
        .body(Body::from(body.to_string()))
        .unwrap()
}

#[tokio::test]
async fn schedule_preview_and_create_use_shared_validation() {
    let app = router(schedule_lifecycle_state().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/schedules/preview",
            serde_json::json!({"cron":"0 9 * * 1","is_recurring":true}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert!(json_of(&body)["next_run"].as_str().is_some());
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/schedules/preview",
            serde_json::json!({"cron":"61 9 * * *","is_recurring":true}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let (status, body) = call(app.clone(), post_json("/api/schedules", serde_json::json!({
        "title":"週報","kind":"static","prompt":"寫週報","cron":"0 9 * * 1","is_recurring":true,
        "sphere":"work","chat_id":"-100","message_thread_id":null
    }))).await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let id = json_of(&body)["schedule"]["id"].as_i64().unwrap();
    let (status, body) = call(app.clone(), get(&format!("/api/schedules/{id}"))).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(json_of(&body)["schedule"]["title"], "週報");
    let (status, body) = call(
        app,
        post_json(
            "/api/schedules",
            serde_json::json!({
                "title":"過期提醒","kind":"static","prompt":"寫週報","cron":"2026-11-01 00:00","is_recurring":false,
                "sphere":"work","chat_id":"-100"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    assert!(
        json_of(&body)["error"]
            .as_str()
            .unwrap()
            .contains("已經過去了")
    );
}

#[tokio::test]
async fn schedule_create_rejects_chat_outside_allowlist() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let app = router(state);
    let (status, body) = call(app, post_json("/api/schedules", serde_json::json!({
        "title":"週報","kind":"static","prompt":"寫週報","cron":"0 9 * * 1","is_recurring":true,
        "sphere":"work","chat_id":"-999"
    }))).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    assert!(
        json_of(&body)["error"]
            .as_str()
            .unwrap()
            .contains("允許清單")
    );
    let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM schedules")
        .fetch_one(&pool)
        .await
        .unwrap();
    assert_eq!(count, 0);
}

#[tokio::test]
async fn schedule_draft_reports_unavailable_decline_success_and_timeout() {
    let state = schedule_lifecycle_state().await;
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每週一提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "{body}");

    let state = state;
    state.runtime.lock().unwrap().schedule_drafter = Some(Arc::new(FixedScheduleDrafter {
        delay: std::time::Duration::ZERO,
        decline: Some("看不出時間".into()),
        chat_id: "-100".into(),
    }));
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每週一提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY, "{body}");
    assert!(
        json_of(&body)["error"]
            .as_str()
            .unwrap()
            .contains("看不出時間")
    );

    state.runtime.lock().unwrap().schedule_drafter = Some(Arc::new(FixedScheduleDrafter {
        delay: std::time::Duration::ZERO,
        decline: None,
        chat_id: "-100".into(),
    }));
    let app = router(state.clone());
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每週一提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        json_of(&body)["draft"]["message_thread_id"],
        serde_json::Value::Null
    );
    assert_eq!(
        json_of(&body)["draft"]["agent_model"],
        serde_json::Value::Null
    );
    let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM schedules")
        .fetch_one(&state.store.as_ref().unwrap().pool().clone())
        .await
        .unwrap();
    assert_eq!(count, 0);

    state.runtime.lock().unwrap().schedule_drafter = Some(Arc::new(FixedScheduleDrafter {
        delay: std::time::Duration::from_millis(50),
        decline: None,
        chat_id: "-100".into(),
    }));
    state.runtime.lock().unwrap().schedule_draft_timeout = std::time::Duration::from_millis(1);
    let (status, body) = call(
        router(state),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每週一提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::GATEWAY_TIMEOUT, "{body}");
}

#[tokio::test]
async fn schedule_draft_rejects_disallowed_chat_and_parallel_request() {
    let state = schedule_lifecycle_state().await;
    state.runtime.lock().unwrap().schedule_drafter = Some(Arc::new(FixedScheduleDrafter {
        delay: std::time::Duration::from_millis(30),
        decline: None,
        chat_id: "-999".into(),
    }));
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每週一提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::UNPROCESSABLE_ENTITY, "{body}");

    state.runtime.lock().unwrap().schedule_drafter = Some(Arc::new(FixedScheduleDrafter {
        delay: std::time::Duration::from_millis(60),
        decline: None,
        chat_id: "-100".into(),
    }));
    let app = router(state.clone());
    let first = tokio::spawn(async move {
        call(
            app,
            post_json(
                "/api/schedules/draft",
                serde_json::json!({"sentence":"每週一提醒"}),
            ),
        )
        .await
    });
    tokio::time::timeout(std::time::Duration::from_secs(1), async {
        while !state
            .runtime
            .lock()
            .unwrap()
            .schedule_draft_running
            .load(std::sync::atomic::Ordering::SeqCst)
        {
            tokio::time::sleep(std::time::Duration::from_millis(1)).await;
        }
    })
    .await
    .unwrap();
    let (status, body) = call(
        router(state),
        post_json(
            "/api/schedules/draft",
            serde_json::json!({"sentence":"每天提醒"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CONFLICT, "{body}");
    assert_eq!(first.await.unwrap().0, StatusCode::OK);
}

fn titles_of(body: &str) -> Vec<String> {
    json_of(body)["schedules"]
        .as_array()
        .unwrap()
        .iter()
        .map(|s| s["title"].as_str().unwrap().to_string())
        .collect()
}

async fn schedule_lifecycle_state() -> SettingsState {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    seeded_state_with_store(&config).await
}

#[tokio::test]
async fn schedules_回傳暫停與上次執行欄位() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id = insert_schedule(&pool, "有紀錄", "active").await;
    let plain = insert_schedule(&pool, "沒紀錄", "active").await;
    sqlx::query(
        "UPDATE schedules SET paused_at = '2026-11-08 15:00:00', last_run_at = '2026-11-08 07:00:00', \
         last_result = 'failed', last_error = 'boom' WHERE id = ?",
    )
    .bind(id)
    .execute(&pool)
    .await
    .unwrap();
    let app = router(state);

    let (status, body) = call(app.clone(), get("/api/schedules")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let list = json_of(&body);
    let with = list["schedules"]
        .as_array()
        .unwrap()
        .iter()
        .find(|s| s["id"] == id)
        .unwrap();
    assert_eq!(with["paused_at"], "2026-11-08 15:00:00");
    assert_eq!(with["last_run_at"], "2026-11-08 07:00:00");
    assert_eq!(with["last_result"], "failed");
    assert_eq!(with["last_error"], "boom");
    let without = list["schedules"]
        .as_array()
        .unwrap()
        .iter()
        .find(|s| s["id"] == plain)
        .unwrap();
    for key in ["paused_at", "last_run_at", "last_result", "last_error"] {
        assert!(without.as_object().unwrap().contains_key(key), "{key}");
        assert!(without[key].is_null(), "{key}");
    }

    let (status, body) = call(app, get(&format!("/api/schedules/{id}"))).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let one = &json_of(&body)["schedule"];
    assert_eq!(one["paused_at"], "2026-11-08 15:00:00");
    assert_eq!(one["last_run_at"], "2026-11-08 07:00:00");
    assert_eq!(one["last_result"], "failed");
    assert_eq!(one["last_error"], "boom");
}

#[tokio::test]
async fn schedules_狀態篩選五種() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let active = insert_schedule(&pool, "進行中", "active").await;
    let paused = insert_schedule(&pool, "暫停", "active").await;
    let failed = insert_schedule(&pool, "失敗", "active").await;
    let paused_failed = insert_schedule(&pool, "暫停且失敗", "active").await;
    insert_schedule(&pool, "已結束", "done").await;
    sqlx::query("UPDATE schedules SET last_result = 'ok' WHERE id = ?")
        .bind(active)
        .execute(&pool)
        .await
        .unwrap();
    for id in [paused, paused_failed] {
        sqlx::query("UPDATE schedules SET paused_at = '2026-11-08 00:00:00' WHERE id = ?")
            .bind(id)
            .execute(&pool)
            .await
            .unwrap();
    }
    for id in [failed, paused_failed] {
        sqlx::query("UPDATE schedules SET last_result = 'failed', last_error = 'x' WHERE id = ?")
            .bind(id)
            .execute(&pool)
            .await
            .unwrap();
    }
    let app = router(state);
    let list = |query: &'static str| {
        let app = app.clone();
        async move {
            let (status, body) = call(app, get(&format!("/api/schedules{query}"))).await;
            assert_eq!(status, StatusCode::OK, "實際：{body}");
            let mut titles = titles_of(&body);
            titles.sort();
            titles
        }
    };

    assert_eq!(list("?status=active").await, vec!["失敗", "進行中"]);
    assert_eq!(list("?status=paused").await, vec!["暫停", "暫停且失敗"]);
    assert_eq!(list("?status=failed").await, vec!["失敗"]);
    assert_eq!(list("?status=done").await, vec!["已結束"]);
    assert_eq!(list("?status=all").await.len(), 5);
    assert_eq!(list("").await.len(), 5);
    assert!(list("?status=bogus").await.is_empty());
}

#[tokio::test]
async fn schedules_暫停與恢復() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id = insert_schedule(&pool, "每日", "active").await;
    let app = router(state);
    let post = |path: String| {
        let app = app.clone();
        async move {
            let req = Request::builder()
                .method("POST")
                .uri(path)
                .header(header::HOST, "127.0.0.1")
                .body(Body::empty())
                .unwrap();
            call(app, req).await
        }
    };

    let (status, body) = post(format!("/api/schedules/{id}/pause")).await;
    assert_eq!(
        (status, json_of(&body)),
        (StatusCode::OK, serde_json::json!({ "ok": true }))
    );
    let paused_at: Option<String> =
        sqlx::query_scalar("SELECT paused_at FROM schedules WHERE id = ?")
            .bind(id)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert!(paused_at.is_some());
    let (status, _) = post(format!("/api/schedules/{id}/pause")).await;
    assert_eq!(status, StatusCode::OK, "已暫停再暫停仍成功");
    let again: Option<String> = sqlx::query_scalar("SELECT paused_at FROM schedules WHERE id = ?")
        .bind(id)
        .fetch_one(&pool)
        .await
        .unwrap();
    assert_eq!(again, paused_at, "不變");

    let (status, body) = post(format!("/api/schedules/{id}/resume")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json = json_of(&body);
    assert_eq!(json["ok"], true);
    let next_run = json["next_run"].as_str().unwrap();
    let parsed = crate::schedules::parse_sqlite(next_run).unwrap();
    assert!(
        parsed > chrono::Utc::now(),
        "恢復後 next_run 在現在之後：{next_run}"
    );
    let row: (Option<String>, Option<String>) =
        sqlx::query_as("SELECT paused_at, next_run FROM schedules WHERE id = ?")
            .bind(id)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert_eq!(row, (None, Some(next_run.to_string())));
    let (status, _) = post(format!("/api/schedules/{id}/resume")).await;
    assert_eq!(status, StatusCode::OK, "沒暫停時恢復仍成功");
}

#[tokio::test]
async fn schedules_暫停恢復的錯誤回應() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let once = insert_schedule(&pool, "一次性", "active").await;
    sqlx::query("UPDATE schedules SET is_recurring = 0, cron = '2020-01-01 09:00', paused_at = '2026-11-08 00:00:00' WHERE id = ?")
        .bind(once)
        .execute(&pool)
        .await
        .unwrap();
    let done = insert_schedule(&pool, "已結束", "done").await;
    let app = router(state);
    let post = |path: String| {
        let app = app.clone();
        async move {
            let req = Request::builder()
                .method("POST")
                .uri(path)
                .header(header::HOST, "127.0.0.1")
                .body(Body::empty())
                .unwrap();
            call(app, req).await
        }
    };

    let (status, body) = post(format!("/api/schedules/{once}/resume")).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert_eq!(
        json_of(&body),
        serde_json::json!({ "ok": false, "error": "這個一次性排程的時間已過，請先修改時間" })
    );
    let paused_at: Option<String> =
        sqlx::query_scalar("SELECT paused_at FROM schedules WHERE id = ?")
            .bind(once)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert_eq!(
        paused_at.as_deref(),
        Some("2026-11-08 00:00:00"),
        "維持暫停"
    );

    for action in ["pause", "resume"] {
        let (status, body) = post(format!("/api/schedules/{done}/{action}")).await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{action}：{body}");
        assert_eq!(json_of(&body)["ok"], false);
        let (status, _) = post(format!("/api/schedules/9999/{action}")).await;
        assert_eq!(status, StatusCode::NOT_FOUND, "{action}");
    }
}

#[tokio::test]
async fn schedules_刪除是真的刪除() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let active = insert_schedule(&pool, "進行中", "active").await;
    let done = insert_schedule(&pool, "已結束", "done").await;
    let app = router(state);
    let delete = |id: i64| {
        let app = app.clone();
        async move {
            let req = Request::builder()
                .method("DELETE")
                .uri(format!("/api/schedules/{id}"))
                .header(header::HOST, "127.0.0.1")
                .body(Body::empty())
                .unwrap();
            call(app, req).await
        }
    };

    for id in [active, done] {
        let (status, body) = delete(id).await;
        assert_eq!(
            (status, json_of(&body)),
            (StatusCode::OK, serde_json::json!({ "ok": true }))
        );
        let (status, _) = call(app.clone(), get(&format!("/api/schedules/{id}"))).await;
        assert_eq!(status, StatusCode::NOT_FOUND);
        let (status, _) = delete(id).await;
        assert_eq!(status, StatusCode::NOT_FOUND, "已刪除再刪回 404");
    }
    let remaining: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM schedules")
        .fetch_one(&pool)
        .await
        .unwrap();
    assert_eq!(remaining, 0);
}

#[tokio::test]
async fn schedules_編輯暫停中的排程不會自動恢復() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id = insert_schedule(&pool, "舊標題", "active").await;
    sqlx::query("UPDATE schedules SET paused_at = '2026-11-08 00:00:00' WHERE id = ?")
        .bind(id)
        .execute(&pool)
        .await
        .unwrap();
    let app = router(state);
    let (status, body) = call(
        app,
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({ "title": "新標題", "prompt": "x", "sphere": "personal", "chat_id": "-100" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let row: (String, Option<String>) =
        sqlx::query_as("SELECT title, paused_at FROM schedules WHERE id = ?")
            .bind(id)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert_eq!(
        row,
        (
            "新標題".to_string(),
            Some("2026-11-08 00:00:00".to_string())
        )
    );
}

#[tokio::test]
async fn schedules_編輯每週改每天() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id: i64 = sqlx::query_scalar(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, chat_id, sphere) \
         VALUES ('週報', 'static', '寫週報', '0 9 * * 1', 1, '2026-11-16 01:00:00', 'active', '-100', 'work') RETURNING id",
    )
    .fetch_one(&pool)
    .await
    .unwrap();

    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({
                "title": "週報",
                "prompt": "寫週報",
                "sphere": "work",
                "chat_id": "-100",
                "cron": "0 7 * * *",
                "is_recurring": true
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let (status, body) = call(app, get(&format!("/api/schedules/{id}"))).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let schedule = &json_of(&body)["schedule"];
    assert_eq!(schedule["cron"], "0 7 * * *");
    let next_run = schedule["next_run"].as_str().unwrap();
    let expected_next =
        crate::schedules::next_after(true, "0 7 * * *", "Asia/Taipei", chrono::Utc::now())
            .unwrap()
            .unwrap();
    assert_eq!(next_run, expected_next);
}

#[tokio::test]
async fn schedules_編輯只帶cron缺少is_recurring回400() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id = insert_schedule(&pool, "排程", "active").await;
    let app = router(state);

    let (status, body) = call(
        app.clone(),
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({
                "title": "排程",
                "prompt": "x",
                "sphere": "personal",
                "chat_id": "-100",
                "cron": "0 7 * * *"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");

    let (status, body) = call(
        app.clone(),
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({
                "title": "排程",
                "prompt": "x",
                "sphere": "personal",
                "chat_id": "-100",
                "is_recurring": true
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");

    let row: (String, bool) =
        sqlx::query_as("SELECT cron, is_recurring FROM schedules WHERE id = ?")
            .bind(id)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert_eq!(row, ("0 9 * * *".to_string(), true));
}

#[tokio::test]
async fn schedules_編輯修改規則維持暫停() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let id = insert_schedule(&pool, "暫停排程", "active").await;
    sqlx::query("UPDATE schedules SET paused_at = '2026-11-08 00:00:00' WHERE id = ?")
        .bind(id)
        .execute(&pool)
        .await
        .unwrap();

    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({
                "title": "暫停排程",
                "prompt": "x",
                "sphere": "personal",
                "chat_id": "-100",
                "cron": "0 7 * * *",
                "is_recurring": true
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let row: (Option<String>, String) =
        sqlx::query_as("SELECT paused_at, cron FROM schedules WHERE id = ?")
            .bind(id)
            .fetch_one(&pool)
            .await
            .unwrap();
    assert_eq!(
        row,
        (
            Some("2026-11-08 00:00:00".to_string()),
            "0 7 * * *".to_string()
        )
    );
}

#[tokio::test]
async fn schedules_編輯轉為提醒清空agent欄位() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    sqlx::query("INSERT INTO projects (id, name, path) VALUES (1, 'p1', '/tmp/p1')")
        .execute(&pool)
        .await
        .unwrap();
    let id: i64 = sqlx::query_scalar(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, chat_id, sphere, agent_type, agent_model, project_id) \
         VALUES ('Agent排程', 'agent', '執行', '0 9 * * *', 1, '2026-08-02 01:00:00', 'active', '-100', 'work', 'claude-code', 'sonnet', 1) RETURNING id",
    )
    .fetch_one(&pool)
    .await
    .unwrap();

    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "PUT",
            &format!("/api/schedules/{id}"),
            serde_json::json!({
                "title": "Agent排程",
                "prompt": "執行",
                "sphere": "work",
                "chat_id": "-100"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let row: (String, Option<String>, Option<String>, Option<i64>) = sqlx::query_as(
        "SELECT kind, agent_type, agent_model, project_id FROM schedules WHERE id = ?",
    )
    .bind(id)
    .fetch_one(&pool)
    .await
    .unwrap();
    assert_eq!(row, ("static".to_string(), None, None, None));
}

#[tokio::test]
async fn schedules_編輯已結束排程回400() {
    let state = schedule_lifecycle_state().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let done = insert_schedule(&pool, "已結束", "done").await;

    let app = router(state);
    let (status, body) = call(
        app,
        json_req(
            "PUT",
            &format!("/api/schedules/{done}"),
            serde_json::json!({
                "title": "已結束改名",
                "prompt": "x",
                "sphere": "personal",
                "chat_id": "-100"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
}

#[tokio::test]
async fn schedules_暫停恢復刪除無store回503() {
    let app = router(empty_state().await);
    for (method, path) in [
        ("POST", "/api/schedules/1/pause"),
        ("POST", "/api/schedules/1/resume"),
        ("DELETE", "/api/schedules/1"),
    ] {
        let req = Request::builder()
            .method(method)
            .uri(path)
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap();
        let (status, _) = call(app.clone(), req).await;
        assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "{method} {path}");
    }
}

#[tokio::test]
async fn schedules_列表含_template_id_鍵() {
    let state = test_state_with_store().await;
    let store = state.store.clone().unwrap();
    insert_schedule(store.pool(), "manual", "active").await;
    let router = router(state);
    let (status, body) = call(router, get("/api/schedules?status=all")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let first = &json["schedules"].as_array().unwrap()[0];
    assert!(
        first.as_object().unwrap().contains_key("template_id"),
        "回傳 JSON 應含 template_id 鍵：{body}"
    );
    assert!(first["template_id"].is_null(), "手動建立應為 null：{body}");
}

#[tokio::test]
async fn apply_schedule_template_有效範本成功建立排程() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let store = state.store.clone().unwrap();
    let router = router(state);

    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let schedule_id = json["schedule_id"].as_i64().expect("應回 schedule_id");
    let row = store.get_schedule(schedule_id).await.unwrap().unwrap();
    assert_eq!(row.template_id, Some(1));
    assert_eq!(row.kind, "agent");
    assert_eq!(row.chat_id, "-100");
    assert_eq!(row.message_thread_id, None);
    assert!(row.agent_type.is_none());
    assert!(row.agent_model.is_none());
}

#[tokio::test]
async fn apply_schedule_template_home_thread_unset_時_message_thread_id_為_null() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    assert_eq!(config.chat.home_thread_id, None);
    let state = seeded_state_with_store(&config).await;
    let store = state.store.clone().unwrap();
    let router = router(state);

    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let schedule_id = json["schedule_id"].as_i64().unwrap();
    let row = store.get_schedule(schedule_id).await.unwrap().unwrap();
    assert_eq!(row.message_thread_id, None);
}

#[tokio::test]
async fn apply_schedule_template_找不到範本回_404() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let router = router(state);
    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/999/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("找不到範本"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn apply_schedule_template_已套用過回_409() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let router = router(state);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");

    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CONFLICT, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("已經套用過了"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn apply_schedule_template_過期_cron_回_400() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let router = router(state);
    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/2/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(
        json["error"].as_str().unwrap().contains("過期"),
        "實際：{body}"
    );
}

#[tokio::test]
async fn schedule_templates_已套用狀態可查詢且刪除後恢復() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let store = state.store.clone().unwrap();
    let router = router(state);

    let (status, body) = call(router.clone(), get("/api/schedule-templates")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let t1 = json["templates"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == 1)
        .expect("應含 id=1");
    assert_eq!(t1["applied"], false, "實際：{body}");

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let schedule_id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["schedule_id"]
        .as_i64()
        .unwrap();

    let (status, body) = call(router.clone(), get("/api/schedule-templates")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let t1 = json["templates"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == 1)
        .unwrap();
    assert_eq!(t1["applied"], true, "實際：{body}");

    sqlx::query("DELETE FROM schedules WHERE id = ?")
        .bind(schedule_id)
        .execute(store.pool())
        .await
        .unwrap();

    let (status, body) = call(router, get("/api/schedule-templates")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let t1 = json["templates"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == 1)
        .unwrap();
    assert_eq!(t1["applied"], false, "實際：{body}");
}

#[tokio::test]
async fn schedule_templates_無store回_503() {
    let router = router(empty_state().await);
    let (status, body) = call(router.clone(), get("/api/schedule-templates")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let (status, body2) = call(
        router,
        json_req(
            "POST",
            "/api/schedule-templates/1/apply",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "實際：{body2}");
    let _ = body;
}

async fn seeded_state_with_mock_login(config: &crate::config::Config) -> SettingsState {
    use crate::telegram_user::MockLoginBackend;
    let (store, db_path) = connect_seeded(config).await;
    let pool = store.pool().clone();
    SettingsState {
        db_path: Arc::new(db_path),
        settings_pool: pool,
        bound_by_us: None,
        apply: unimplemented_apply(),
        runtime: Arc::new(Mutex::new(RuntimeStatus::running())),
        settings_pending_apply: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: Arc::new(|| Box::new(MockLoginBackend::default())),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: super::default_recent_dialogs_provider(),
        receive_health_provider: super::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: super::EventHub::new(),
    }
}

#[tokio::test]
async fn user_client_login_api_成功落地_session_且狀態不含_secret() {
    let config = minimal_with_free_port();
    let state = seeded_state_with_mock_login(&config).await;
    let data_dir = state.db_path.parent().unwrap().to_path_buf();
    let router = router(state);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/start",
            serde_json::json!({
                "api_id": 12345,
                "api_hash": "hash",
                "phone": "+886900000001"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["step"],
        "need_code"
    );

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/code",
            serde_json::json!({ "code": "00000" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["step"], "authorized");
    assert_eq!(json["connected"], true);

    let session = crate::inbox::session_file_path(&data_dir);
    assert!(session.is_file(), "應寫入 session 檔");

    let (status, body) = call(router.clone(), get("/settings/api/user-client/status")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let status_json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(status_json["connected"], true);
    assert_eq!(status_json["receive_active"], false);
    assert!(status_json["last_update_at"].is_null());
    assert_eq!(status_json["stall_reconnect_count"], 0);
    assert!(status_json.get("session").is_none());
    assert!(status_json.get("session_secret").is_none());
    assert!(status_json.get("api_hash").is_none());
    assert!(!body.contains("mock-session"));
    assert!(!body.contains("\"hash\""));

    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let cfg: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(cfg["config"]["inbox"]["user_client_api_id"], 12345);
    assert_eq!(cfg["config"]["inbox"]["user_client_api_hash"], SECRET_MASK);
}

#[tokio::test]
async fn incomplete_login_does_not_persist_credentials() {
    let config = minimal_with_free_port();
    let state = seeded_state_with_mock_login(&config).await;
    let router = router(state);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/start",
            serde_json::json!({
                "api_id": 999,
                "api_hash": "temp-hash",
                "phone": "+886900000099"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");

    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let cfg: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(cfg["config"]["inbox"]["user_client_api_id"].is_null());
    assert_eq!(cfg["config"]["inbox"]["user_client_api_hash"], "");
}

#[tokio::test]
async fn masked_api_hash_keeps_prior_value_on_login_start() {
    let mut config = minimal_with_free_port();
    config.inbox.user_client_api_id = Some(42);
    config.inbox.user_client_api_hash = "stored-hash".into();
    let state = seeded_state_with_mock_login(&config).await;
    let router = router(state);

    let (status, body) = call(router.clone(), get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let cfg: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(cfg["config"]["inbox"]["user_client_api_id"], 42);
    assert_eq!(cfg["config"]["inbox"]["user_client_api_hash"], SECRET_MASK);

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/start",
            serde_json::json!({
                "api_id": 42,
                "api_hash": SECRET_MASK,
                "phone": "+886900000042"
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["step"],
        "need_code"
    );

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/code",
            serde_json::json!({ "code": "00000" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");

    let (status, body) = call(router, get("/settings/api/config")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    // 伺服端應仍保有原 hash（回應為遮罩）。
    let cfg: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(cfg["config"]["inbox"]["user_client_api_hash"], SECRET_MASK);
}

#[tokio::test]
async fn restart_reopen_reads_stored_api_credentials() {
    let mut config = minimal_with_free_port();
    config.inbox.user_client_configured = true;
    config.inbox.user_client_api_id = Some(12345);
    config.inbox.user_client_api_hash = "reopen-hash".into();
    let (store, db_path) = connect_seeded(&config).await;
    // 模擬重啟：新 pool 重載。
    let crate::db::settings::LoadOutcome::Loaded(loaded) =
        crate::db::settings::load(store.pool()).await.unwrap()
    else {
        panic!("應載入成功");
    };
    assert_eq!(loaded.inbox.user_client_api_id, Some(12345));
    assert_eq!(loaded.inbox.user_client_api_hash, "reopen-hash");
    assert!(db_path.exists());
}

#[tokio::test]
async fn user_client_login_api_需_2fa() {
    let config = minimal_with_free_port();
    let state = seeded_state_with_mock_login(&config).await;
    let router = router(state);

    let (_, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/start",
            serde_json::json!({
                "api_id": 1,
                "api_hash": "h",
                "phone": "+886900000002"
            }),
        ),
    )
    .await;
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["step"],
        "need_code"
    );

    let (status, body) = call(
        router.clone(),
        json_req(
            "POST",
            "/settings/api/user-client/code",
            serde_json::json!({ "code": "2fa" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["step"],
        "need_password"
    );

    let (status, body) = call(
        router,
        json_req(
            "POST",
            "/settings/api/user-client/password",
            serde_json::json!({ "password": "secret" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["step"], "authorized");
    assert_eq!(json["connected"], true);
}

#[test]
fn login_section_visible_on_settings_page() {
    let index = asset("index.html");
    assert!(
        index.contains("id=\"user-client-status\""),
        "settings page needs user-client status"
    );
    let settings_inbox = asset("js/settings/inbox.js");
    assert!(
        settings_inbox.contains("已登入。要開始收訊請按「套用並重啟」。"),
        "login success reminds the operator to apply and restart"
    );
    assert!(
        index.contains("登入成功後請按「套用並重啟」，收訊才會開始。"),
        "inbox login section states that apply-and-restart starts receive"
    );
    assert!(
        index.contains("data-section=\"inbox\""),
        "settings nav needs Inbox section"
    );
    assert!(
        index.contains("id=\"f-inbox.digest_times\""),
        "digest times editable in UI"
    );
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("setVal('f-uc.api_id'"),
        "settings page prefills api_id from inbox config"
    );
    assert!(
        settings_form.contains("setVal('f-uc.api_hash'"),
        "settings page prefills api_hash (masked) from inbox config"
    );
}

#[tokio::test]
async fn digest_times_editable_in_ui_via_config_api() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let router = router(state);
    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["inbox"] = serde_json::json!({
        "digest_times": ["09:00", "18:00"],
        "raw_retention_days": 30,
        "summary_retention_days": 60,
        "processed_retention_days": 7,
        "dm_whitelist": [{ "chat_id": 111, "label": "小美" }],
        "group_whitelist": [],
        "user_client_configured": false
    });
    let (status, resp) = call(
        router.clone(),
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{resp}");
    let (_, body) = call(router, get("/settings/api/config")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(
        json["config"]["inbox"]["digest_times"],
        serde_json::json!(["09:00", "18:00"])
    );
    assert_eq!(
        json["config"]["inbox"]["dm_whitelist"],
        serde_json::json!([{ "chat_id": 111, "label": "小美" }])
    );
}

#[test]
fn whitelist_editor_shows_id_and_label() {
    let index = asset("index.html");
    assert!(
        index.contains("dm-whitelist-rows"),
        "DM 白名單應為列編輯容器"
    );
    assert!(
        index.contains("group-whitelist-rows"),
        "群組白名單應為列編輯容器"
    );
    let settings_inbox = asset("js/settings/inbox.js");
    assert!(
        settings_inbox.contains("function addWhitelistRow"),
        "Whitelist editor shows id and label"
    );
    assert!(
        settings_inbox.contains("data-f=\"chat-id\""),
        "白名單列應有 chat id 欄"
    );
    assert!(
        settings_inbox.contains("collectWhitelist"),
        "Manual label edit persists via collectWhitelist"
    );
}

#[test]
fn pick_prefills_label_from_dialog_title() {
    let settings_inbox = asset("js/settings/inbox.js");
    assert!(
        settings_inbox.contains("addWhitelistId(kind, d.chat_id, d.title)"),
        "Pick prefills label from dialog title"
    );
}

#[tokio::test]
async fn recent_dialog_picker_requires_connected_client() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let router = router(state);
    let (status, body) = call(router, get("/settings/api/inbox/recent-dialogs")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["connected"], false);
    assert_eq!(json["dialogs"], serde_json::json!([]));
}

#[test]
fn page_html_最近對話挑選略過白名單且最多十筆() {
    let settings_inbox = asset("js/settings/inbox.js");
    assert!(
        settings_inbox.contains("whitelistIdSet"),
        "挑選應依表單白名單過濾"
    );
    assert!(
        settings_inbox.contains(".slice(0, 10)"),
        "挑選應最多顯示 10 筆"
    );
    assert!(
        settings_inbox.contains("d.is_group ? !group.has(id) : !dm.has(id)"),
        "群組／DM 應對應各自白名單過濾"
    );
}

#[tokio::test]
async fn pick_from_recent_dialogs_when_connected() {
    let mut config = minimal_with_free_port();
    config.inbox.user_client_configured = true;
    let (store, db_path) = connect_seeded(&config).await;
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let session = crate::inbox::session_file_path(&data_dir);
    crate::inbox::gate::write_session_file_for_tests(&session);
    let pool = store.pool().clone();
    let state = SettingsState {
        db_path: Arc::new(db_path),
        settings_pool: pool,
        bound_by_us: None,
        apply: unimplemented_apply(),
        runtime: Arc::new(Mutex::new(RuntimeStatus::running())),
        settings_pending_apply: Arc::new(std::sync::atomic::AtomicBool::new(false)),
        started_at: std::time::Instant::now(),
        store: None,
        login_backend_factory: super::default_login_backend_factory(),
        pending_user_login: Arc::new(Mutex::new(None)),
        recent_dialogs_provider: Arc::new(|| {
            vec![serde_json::json!({
                "chat_id": 42,
                "title": "小美",
                "is_group": false
            })]
        }),
        receive_health_provider: super::default_receive_health_provider(),
        inbox_actions: None,
        advice_discussion_handle: None,
        connector_suggester: None,
        events: super::EventHub::new(),
    };
    let router = router(state);
    let (status, body) = call(router, get("/settings/api/inbox/recent-dialogs")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["connected"], true);
    assert_eq!(json["dialogs"][0]["chat_id"], 42);
    let settings_inbox = asset("js/settings/inbox.js");
    assert!(settings_inbox.contains("addWhitelistId"));
}

#[tokio::test]
async fn todo_destination_defaults_to_mytodo_on_fresh_settings() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let router = router(state);
    let (_, body) = call(router, get("/settings/api/config")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["config"]["inbox"]["todo_destination"], "mytodo");
    assert_eq!(json["config"]["inbox"]["todo_mcp_url"], "");
    assert_eq!(json["config"]["inbox"]["todo_mcp_token"], "");
}

#[tokio::test]
async fn mcp_agent_without_url_is_rejected_and_previous_destination_unchanged() {
    let mut config = minimal_with_free_port();
    config.inbox.todo_destination = crate::config::TodoDestination::Mytodo;
    let state = seeded_state(&config).await;
    let router = router(state);
    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["inbox"]["todo_destination"] = serde_json::json!("mcp_agent");
    submitted["inbox"]["todo_mcp_name"] = serde_json::json!("notion");
    submitted["inbox"]["todo_mcp_url"] = serde_json::json!("");
    submitted["inbox"]["todo_mcp_token"] = serde_json::json!("secret-abc");
    let (status, resp) = call(
        router.clone(),
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{resp}");
    assert!(
        resp.contains("todo_mcp_url") || resp.contains("URL"),
        "{resp}"
    );
    let (_, body) = call(router, get("/settings/api/config")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["config"]["inbox"]["todo_destination"], "mytodo");
}

#[tokio::test]
async fn mcp_agent_without_token_is_rejected_when_no_stored_token() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let router = router(state);
    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["inbox"]["todo_destination"] = serde_json::json!("mcp_agent");
    submitted["inbox"]["todo_mcp_name"] = serde_json::json!("notion");
    submitted["inbox"]["todo_mcp_url"] = serde_json::json!("https://mcp.example/notion");
    submitted["inbox"]["todo_mcp_token"] = serde_json::json!("");
    let (status, resp) = call(router, json_req("PUT", "/settings/api/config", submitted)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{resp}");
    assert!(
        resp.contains("todo_mcp_token") || resp.contains("token"),
        "{resp}"
    );
}

#[tokio::test]
async fn mcp_agent_url_must_be_http_or_https() {
    let config = minimal_with_free_port();
    let state = seeded_state(&config).await;
    let router = router(state);
    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let base = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    for bad_url in ["notion.so/mcp", "stdio://x"] {
        let mut submitted = base.clone();
        submitted["inbox"]["todo_destination"] = serde_json::json!("mcp_agent");
        submitted["inbox"]["todo_mcp_name"] = serde_json::json!("notion");
        submitted["inbox"]["todo_mcp_url"] = serde_json::json!(bad_url);
        submitted["inbox"]["todo_mcp_token"] = serde_json::json!("secret-abc");
        let (status, resp) = call(
            router.clone(),
            json_req("PUT", "/settings/api/config", submitted),
        )
        .await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "url={bad_url} resp={resp}");
        assert!(
            resp.contains("todo_mcp_url") || resp.contains("http"),
            "url={bad_url} resp={resp}"
        );
    }
}

#[tokio::test]
async fn todo_mcp_token_is_masked_on_read_and_kept_on_masked_save() {
    let mut config = minimal_with_free_port();
    config.inbox.todo_destination = crate::config::TodoDestination::McpAgent;
    config.inbox.todo_mcp_name = "notion".into();
    config.inbox.todo_mcp_url = "https://mcp.example/notion".into();
    config.inbox.todo_mcp_token = "secret-abc".into();
    config.inbox.todo_instruction = "寫進收件匣資料庫".into();
    let state = seeded_state(&config).await;
    let pool = state.settings_pool.clone();
    let router = router(state);
    let (_, body) = call(router.clone(), get("/settings/api/config")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["config"]["inbox"]["todo_mcp_token"], SECRET_MASK);
    assert_eq!(json["config"]["inbox"]["todo_destination"], "mcp_agent");

    let mut submitted = json["config"].clone();
    submitted["inbox"]["todo_mcp_token"] = serde_json::json!(SECRET_MASK);
    submitted["inbox"]["todo_instruction"] = serde_json::json!("更新指示");
    let (status, resp) = call(
        router.clone(),
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{resp}");

    let (_, body) = call(router, get("/settings/api/config")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["config"]["inbox"]["todo_mcp_token"], SECRET_MASK);
    assert_eq!(json["config"]["inbox"]["todo_instruction"], "更新指示");

    let crate::db::settings::LoadOutcome::Loaded(reloaded) =
        crate::db::settings::load(&pool).await.unwrap()
    else {
        panic!("PUT 成功後應可載入設定");
    };
    assert_eq!(reloaded.inbox.todo_mcp_token, "secret-abc");
}

#[test]
fn settings_page_has_todo_destination_fields_with_masked_token_prefill() {
    let index = asset("index.html");
    assert!(
        index.contains("id=\"f-inbox.todo_destination\""),
        "destination type select"
    );
    assert!(
        index.contains("id=\"f-inbox.todo_mcp_name\""),
        "MCP name field"
    );
    assert!(
        index.contains("id=\"f-inbox.todo_mcp_url\""),
        "MCP URL field"
    );
    assert!(
        index.contains("id=\"f-inbox.todo_mcp_token\""),
        "MCP token field"
    );
    assert!(
        index.contains("id=\"f-inbox.todo_instruction\""),
        "instruction field"
    );
    assert!(
        index.contains("id=\"todo-mcp-fields\""),
        "mcp fields container for mytodo hide"
    );
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("setVal('f-inbox.todo_mcp_token'"),
        "token prefilled (masked) from inbox config"
    );
    assert!(
        settings_form.contains("syncTodoDestinationFields"),
        "mytodo hides mcp fields"
    );
}

#[tokio::test]
async fn advice_settings_omission_preserves_value() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.inbox.advice_enabled = true;
    let mut state = seeded_state(&config).await;
    state.bound_by_us = Some(("127.0.0.1".into(), config.mcp.port));
    let router_instance = router(state.clone());

    let (_, body) = call(router_instance.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted
        .get_mut("inbox")
        .unwrap()
        .as_object_mut()
        .unwrap()
        .remove("advice_enabled");

    let (status, resp) = call(
        router_instance,
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{resp}");

    let loaded = match crate::db::settings::load(&state.settings_pool)
        .await
        .unwrap()
    {
        crate::db::settings::LoadOutcome::Loaded(c) => c,
        other => panic!("expected Loaded, got {other:?}"),
    };
    assert!(loaded.inbox.advice_enabled);
}

#[tokio::test]
async fn advice_settings_page_toggle() {
    let index = asset("index.html");
    assert!(
        index.contains("id=\"f-inbox.advice_enabled\""),
        "HTML 應包含主動建議開關"
    );
    assert!(index.contains("主動討論建議"), "HTML 應包含開關標籤或說明");
    let settings_form = asset("js/settings/form.js");
    assert!(
        settings_form.contains("collect()") && settings_form.contains("f-inbox.advice_enabled"),
        "表單讀取應包含 advice_enabled"
    );

    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.inbox.advice_enabled = false;
    let mut state = seeded_state(&config).await;
    state.bound_by_us = Some(("127.0.0.1".into(), config.mcp.port));
    let router_instance = router(state.clone());

    let (_, body) = call(router_instance.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["inbox"]["advice_enabled"] = serde_json::json!(true);
    let (status, _) = call(
        router_instance.clone(),
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK);

    let loaded = match crate::db::settings::load(&state.settings_pool)
        .await
        .unwrap()
    {
        crate::db::settings::LoadOutcome::Loaded(c) => c,
        other => panic!("expected Loaded, got {other:?}"),
    };
    assert!(loaded.inbox.advice_enabled);

    let (_, body) = call(router_instance.clone(), get("/settings/api/config")).await;
    let mut submitted = serde_json::from_str::<serde_json::Value>(&body).unwrap()["config"].clone();
    submitted["inbox"]["advice_enabled"] = serde_json::json!(false);
    let (status, _) = call(
        router_instance,
        json_req("PUT", "/settings/api/config", submitted),
    )
    .await;
    assert_eq!(status, StatusCode::OK);

    let loaded = match crate::db::settings::load(&state.settings_pool)
        .await
        .unwrap()
    {
        crate::db::settings::LoadOutcome::Loaded(c) => c,
        other => panic!("expected Loaded, got {other:?}"),
    };
    assert!(!loaded.inbox.advice_enabled);
}

#[test]
fn advice_settings_api_omission_preserves_value() {
    advice_settings_omission_preserves_value();
}

#[tokio::test]
async fn api_todos_list_parsed_dates_and_unparseable() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let ud = crate::db::userdata::UserDataStore::new(state.store.as_ref().unwrap().pool().clone());
    ud.add_todo("牛奶", Some("2026-11-06 09:00")).await.unwrap();
    ud.add_todo("模糊", Some("next Friday")).await.unwrap();
    let (status, body) = call(router(state), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["timezone"], "Asia/Taipei");
    assert_eq!(json["truncated"], false);
    assert_eq!(json["external_destination"], serde_json::Value::Null);
    let todos = json["todos"].as_array().unwrap();
    assert_eq!(todos.len(), 2);
    let dated = todos.iter().find(|t| t["content"] == "牛奶").unwrap();
    assert_eq!(dated["due_date"], "2026-11-06");
    assert_eq!(dated["due_time"], "09:00");
    let fuzzy = todos.iter().find(|t| t["content"] == "模糊").unwrap();
    assert_eq!(fuzzy["due_at"], "next Friday");
    assert!(fuzzy["due_date"].is_null());
    assert!(fuzzy["due_time"].is_null());
    let expected_today = crate::schedules::local_today("Asia/Taipei", chrono::Utc::now()).unwrap();
    assert_eq!(json["today"], expected_today);
}

#[tokio::test]
async fn api_todos_completed_uses_scheduler_timezone_and_rejects_bad_ranges() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool.clone());

    let cross_day = ud.add_todo("跨日完成", None).await.unwrap();
    sqlx::query("UPDATE todos SET status = 'done', completed_at = ? WHERE id = ?")
        .bind("2026-11-17 17:30:00")
        .bind(cross_day)
        .execute(&pool)
        .await
        .unwrap();

    let later = ud.add_todo("同日較晚", None).await.unwrap();
    sqlx::query("UPDATE todos SET status = 'done', completed_at = ? WHERE id = ?")
        .bind("2026-11-18 02:00:00")
        .bind(later)
        .execute(&pool)
        .await
        .unwrap();

    let cancelled = ud.add_todo("已取消", None).await.unwrap();
    sqlx::query(
        "UPDATE todos SET status = 'cancelled', completed_at = ?, updated_at = ? WHERE id = ?",
    )
    .bind("2026-11-18 03:00:00")
    .bind("2026-11-18 03:00:00")
    .bind(cancelled)
    .execute(&pool)
    .await
    .unwrap();

    let missing_stamp = ud.add_todo("沒有完成時間", None).await.unwrap();
    sqlx::query("UPDATE todos SET status = 'done', completed_at = NULL WHERE id = ?")
        .bind(missing_stamp)
        .execute(&pool)
        .await
        .unwrap();

    let app = router(state);
    let (status, body) = call(
        app.clone(),
        get("/api/todos/completed?from=2026-11-18&to=2026-11-18"),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let todos = json["todos"].as_array().unwrap();
    assert_eq!(
        todos
            .iter()
            .map(|t| t["content"].as_str().unwrap())
            .collect::<Vec<_>>(),
        vec!["同日較晚", "跨日完成"]
    );
    let cross = todos.iter().find(|t| t["content"] == "跨日完成").unwrap();
    assert_eq!(cross["status"], "done");
    assert_eq!(cross["completed_at"], "2026-11-17 17:30:00");
    assert_eq!(cross["completed_date"], "2026-11-18");
    assert_eq!(cross["completed_time"], "01:30");
    assert!(cross["title"].is_null());
    assert!(cross.get("due_date").is_some());
    assert!(cross.get("source").is_some());
    assert!(
        todos
            .iter()
            .all(|t| t["content"] != "已取消" && t["content"] != "沒有完成時間")
    );

    let (status, body) = call(
        app.clone(),
        get("/api/todos/completed?from=2026-11-19&to=2026-11-18"),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(serde_json::from_str::<serde_json::Value>(&body).unwrap()["error"].is_string());

    let (status, _) = call(
        app.clone(),
        get("/api/todos/completed?from=2026-13-01&to=2026-11-18"),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        app.clone(),
        get("/api/todos/completed?from=2026-01-01&to=2026-02-11"),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, _) = call(
        app.clone(),
        get("/api/todos/completed?from=2026-01-01&to=2026-02-12"),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        router(empty_state().await),
        get("/api/todos/completed?from=2026-11-18&to=2026-11-18"),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);

    let cross_origin = Request::builder()
        .uri("/api/todos/completed?from=2026-11-18&to=2026-11-18")
        .header(header::HOST, "127.0.0.1:8765")
        .header(header::ORIGIN, "http://evil.example")
        .body(Body::empty())
        .unwrap();
    let (status, _) = call(app, cross_origin).await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn api_todos_external_destination_and_no_store() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.inbox.todo_destination = crate::config::TodoDestination::McpAgent;
    config.inbox.todo_mcp_name = "notion".into();
    config.inbox.todo_mcp_url = "https://mcp.example/notion".into();
    config.inbox.todo_mcp_token = "secret".into();
    let state = seeded_state_with_store(&config).await;
    let (status, body) = call(router(state), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["external_destination"], "notion");

    let (status, body) = call(router(empty_state().await), get("/api/todos")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
}

#[tokio::test]
async fn api_todos_write_create_patch_and_errors() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state);

    let (status, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "content": "買牛奶", "due_at": "2026-11-07" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED);
    let created: serde_json::Value = serde_json::from_str(&body).unwrap();
    let id = created["id"].as_i64().unwrap();

    let (_, list_body) = call(app.clone(), get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    let found = list["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == id)
        .unwrap();
    assert_eq!(found["due_date"], "2026-11-07");

    let (status, _) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "content": "買牛奶", "due_at": "2026-13-40" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        app.clone(),
        json_req("POST", "/api/todos", serde_json::json!({ "content": "  " })),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    let (status, _) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "done" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, _) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "done" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);

    let (status, _) = call(
        app.clone(),
        json_req(
            "PATCH",
            "/api/todos/999999",
            serde_json::json!({ "status": "done" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    let (status, body) = call(
        router(empty_state().await),
        json_req("POST", "/api/todos", serde_json::json!({ "content": "x" })),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["ok"],
        false
    );
}

#[tokio::test]
async fn api_todos_includes_doing_and_patch_accepts_doing() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool.clone());
    let id_open = ud.add_todo("未開始", Some("2026-11-06")).await.unwrap();
    let id_doing = ud.add_todo("進行中", Some("2026-11-06")).await.unwrap();
    ud.set_todo_status(id_doing, "doing", &utc_todo_clock())
        .await
        .unwrap();
    let id_done = ud.add_todo("已完成", Some("2026-11-06")).await.unwrap();
    ud.set_todo_status(id_done, "done", &utc_todo_clock())
        .await
        .unwrap();

    let app = router(state);
    let (status, body) = call(app.clone(), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK);
    let val: serde_json::Value = serde_json::from_str(&body).unwrap();
    let todos = val["todos"].as_array().unwrap();
    let ids: Vec<i64> = todos.iter().map(|t| t["id"].as_i64().unwrap()).collect();
    assert!(ids.contains(&id_open));
    assert!(ids.contains(&id_doing));
    assert!(!ids.contains(&id_done));

    let (status, _) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id_open}"),
            serde_json::json!({ "status": "doing" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);

    let (status, body) = call(app.clone(), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK);
    let val: serde_json::Value = serde_json::from_str(&body).unwrap();
    let updated = val["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|todo| todo["id"] == id_open)
        .expect("patched todo remains in the active list");
    assert_eq!(updated["status"], "doing");

    let (status, err_body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id_open}"),
            serde_json::json!({ "status": "invalid" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let err_val: serde_json::Value = serde_json::from_str(&err_body).unwrap();
    assert_eq!(
        err_val["error"],
        "status 須為 open、doing、done 或 cancelled"
    );
}

fn utc_todo_clock() -> crate::db::userdata::TodoClock {
    crate::db::userdata::TodoClock {
        timezone: "UTC".into(),
        now: chrono::Utc::now(),
    }
}

fn assert_taipei_minute(
    start: &str,
    before: chrono::DateTime<chrono::Utc>,
    after: chrono::DateTime<chrono::Utc>,
) {
    let naive = chrono::NaiveDateTime::parse_from_str(start, "%Y-%m-%d %H:%M")
        .unwrap_or_else(|_| panic!("開始時間應為 YYYY-MM-DD HH:MM，實際 {start}"));
    let tz: chrono_tz::Tz = "Asia/Taipei".parse().unwrap();
    let utc = tz
        .from_local_datetime(&naive)
        .single()
        .unwrap_or_else(|| panic!("無法解釋台北時間 {start}"))
        .with_timezone(&chrono::Utc);
    let lower = before - chrono::Duration::minutes(1);
    let upper = after + chrono::Duration::minutes(1);
    assert!(
        utc >= lower && utc <= upper,
        "開始時間 {start} 不在這次請求的台北分鐘內"
    );
}

async fn listed_todo(app: axum::Router, id: i64) -> serde_json::Value {
    let (status, body) = call(app, get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    json["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|todo| todo["id"] == id)
        .cloned()
        .unwrap_or_else(|| panic!("找不到待辦 {id}: {body}"))
}

#[tokio::test]
async fn todo_auto_start_api_patch_fills() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let id = ud
        .create_todo(crate::db::userdata::TodoDraft {
            title: "報價".into(),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    let app = router(state);
    let before = chrono::Utc::now();
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "doing" }),
        ),
    )
    .await;
    let after = chrono::Utc::now();
    assert_eq!(status, StatusCode::OK, "{body}");
    let todo = listed_todo(app, id).await;
    let start = todo["start_at"].as_str().expect("改成進行中應填入開始時間");
    assert_taipei_minute(start, before, after);
}

#[tokio::test]
async fn todo_auto_start_api_patch_fields_and_status() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let id = ud
        .create_todo(crate::db::userdata::TodoDraft {
            title: "報價".into(),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    let app = router(state);
    let before = chrono::Utc::now();
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "title": "新標題", "status": "doing" }),
        ),
    )
    .await;
    let after = chrono::Utc::now();
    assert_eq!(status, StatusCode::OK, "{body}");
    let todo = listed_todo(app, id).await;
    assert_eq!(todo["title"], "新標題");
    let start = todo["start_at"]
        .as_str()
        .expect("同時改標題與狀態時應填入開始時間");
    assert_taipei_minute(start, before, after);
}

#[tokio::test]
async fn todo_auto_start_api_keeps_existing_start() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let id = ud
        .create_todo(crate::db::userdata::TodoDraft {
            title: "報價".into(),
            start_at: Some("2026-11-10".into()),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "doing" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let todo = listed_todo(app, id).await;
    assert_eq!(todo["start_at"], "2026-11-10");
}

#[tokio::test]
async fn todo_auto_start_api_overdue_fills() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let id = ud
        .create_todo(crate::db::userdata::TodoDraft {
            title: "過期".into(),
            due_at: Some("2026-11-01".into()),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    let app = router(state);
    let before = chrono::Utc::now();
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "doing" }),
        ),
    )
    .await;
    let after = chrono::Utc::now();
    assert_eq!(status, StatusCode::OK, "{body}");
    let todo = listed_todo(app, id).await;
    assert_eq!(todo["status"], "doing");
    let start = todo["start_at"]
        .as_str()
        .expect("過期待辦改成進行中仍應填入開始時間");
    assert_taipei_minute(start, before, after);
}

#[tokio::test]
async fn todo_auto_start_api_reopen_keeps_start() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let id = ud
        .create_todo(crate::db::userdata::TodoDraft {
            title: "報價".into(),
            start_at: Some("2026-11-18 10:30".into()),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    let app = router(state);
    let (status, _) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "doing" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "status": "open" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let todo = listed_todo(app, id).await;
    assert_eq!(todo["status"], "open");
    assert_eq!(todo["start_at"], "2026-11-18 10:30");
}

#[tokio::test]
async fn api_todos_returns_title_type_and_start() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let type_id = ud.add_todo_type("工作").await.unwrap();
    let mut draft = crate::db::userdata::TodoDraft {
        title: "報價單".into(),
        ..crate::db::userdata::TodoDraft::default()
    };
    draft.type_id = Some(type_id);
    draft.start_at = Some("2026-11-20".into());
    ud.create_todo(draft).await.unwrap();

    let (status, body) = call(router(state), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let todo = json["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["title"] == "報價單")
        .expect("titled todo");
    assert_eq!(todo["type"]["name"], "工作");
    assert_eq!(todo["start_at"], "2026-11-20");
    assert_eq!(todo["start_date"], "2026-11-20");
    assert!(todo["start_time"].is_null());
    assert!(todo["source_type"].is_null());
    assert!(todo["source"].is_null());
    assert!(todo["completed_at"].is_null());
}

#[tokio::test]
async fn api_todos_content_only_post_stores_title_and_manual_source() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "content": "買牛奶" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let (_, list_body) = call(app, get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    let todo = &list["todos"][0];
    assert_eq!(todo["title"], "買牛奶");
    assert_eq!(todo["content"], "");
    assert_eq!(todo["source_type"], "manual");
    assert_eq!(todo["source"], serde_json::json!({}));
}

#[tokio::test]
async fn api_todos_post_title_and_reject_invalid_date() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "title": " 買牛奶 ", "due_at": "2026-11-07" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let created: serde_json::Value = serde_json::from_str(&body).unwrap();
    let id = created["id"].as_i64().unwrap();
    let (_, list_body) = call(app.clone(), get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    let found = list["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == id)
        .unwrap();
    assert_eq!(found["title"], "買牛奶");
    assert_eq!(found["due_date"], "2026-11-07");

    let (status, _) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "title": "買牛奶", "due_at": "2026-13-40" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (_, list_body) = call(app, get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    assert_eq!(list["todos"].as_array().unwrap().len(), 1);
}

#[tokio::test]
async fn api_todos_patch_title_and_clear_due_keeps_status() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "title": "買牛奶", "due_at": "2026-11-07" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "title": "買豆漿", "due_at": null }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let (_, list_body) = call(app, get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    let todo = list["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == id)
        .unwrap();
    assert_eq!(todo["title"], "買豆漿");
    assert!(todo["due_at"].is_null());
    assert!(todo["due_date"].is_null());
    assert_eq!(todo["status"], "open");
}

#[tokio::test]
async fn api_todos_patch_unknown_type_leaves_todo_unchanged() {
    let config = parse_and_validate(MINIMAL_VALID).unwrap();
    let state = seeded_state_with_store(&config).await;
    let app = router(state);
    let (_, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todos",
            serde_json::json!({ "title": "買牛奶", "content": "全脂" }),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app.clone(),
        json_req(
            "PATCH",
            &format!("/api/todos/{id}"),
            serde_json::json!({ "type_id": 999999 }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let err: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(err["error"].is_string());
    let (_, list_body) = call(app, get("/api/todos")).await;
    let list: serde_json::Value = serde_json::from_str(&list_body).unwrap();
    let todo = list["todos"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["id"] == id)
        .unwrap();
    assert_eq!(todo["title"], "買牛奶");
    assert_eq!(todo["content"], "全脂");
    assert!(todo["type"].is_null());
}

#[tokio::test]
async fn api_calendar_todo_returns_new_fields() {
    let (today, last_day, _) = calendar_window();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    let type_id = ud.add_todo_type("工作").await.unwrap();
    let mut draft = crate::db::userdata::TodoDraft {
        title: "報價單".into(),
        content: "附規格".into(),
        due_at: Some(today.clone()),
        ..crate::db::userdata::TodoDraft::default()
    };
    draft.type_id = Some(type_id);
    draft.start_at = Some(today.clone());
    ud.create_todo(draft).await.unwrap();

    let (status, body) = call(
        router(state),
        get(&format!("/api/calendar?from={today}&to={last_day}")),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let item = json["items"]
        .as_array()
        .unwrap()
        .iter()
        .find(|i| i["kind"] == "todo" && i["content"] == "附規格")
        .expect("calendar todo");
    assert_eq!(item["title"], "報價單");
    assert_eq!(item["type"]["name"], "工作");
    assert_eq!(item["start_at"], today);
    assert_eq!(item["start_date"], today);
    assert!(item["start_time"].is_null());
    assert_eq!(item["status"], "open");
}

#[tokio::test]
async fn todo_types_count_and_clear_on_delete() {
    let state = test_state_with_store().await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let app = router(state);
    let (status, body) = call(
        app.clone(),
        json_req(
            "POST",
            "/api/todo-types",
            serde_json::json!({ "name": "工作" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let type_id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let ud = crate::db::userdata::UserDataStore::new(pool);
    for title in ["甲", "乙", "丙"] {
        let mut draft = crate::db::userdata::TodoDraft {
            title: title.into(),
            ..crate::db::userdata::TodoDraft::default()
        };
        draft.type_id = Some(type_id);
        ud.create_todo(draft).await.unwrap();
    }
    let (_, body) = call(app.clone(), get("/api/todo-types")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let work = json["types"]
        .as_array()
        .unwrap()
        .iter()
        .find(|t| t["name"] == "工作")
        .unwrap();
    assert_eq!(work["todo_count"], 3);
    let (status, body) = call(
        app.clone(),
        Request::builder()
            .method("DELETE")
            .uri(format!("/api/todo-types/{type_id}"))
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let deleted: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(deleted["cleared"], 3);
    let rows = ud.list_todos(None, 10).await.unwrap();
    assert_eq!(rows.len(), 3);
    assert!(rows.iter().all(|row| row.type_id.is_none()));
}

/// 以台北今天為起點的行事曆範圍：(今天, 起點後 41 天, 起點後 42 天)；前兩者合法，第三者超過 42 天上限。
fn calendar_window() -> (String, String, String) {
    let today = crate::schedules::local_today("Asia/Taipei", chrono::Utc::now()).unwrap();
    let start = chrono::NaiveDate::parse_from_str(&today, "%Y-%m-%d").unwrap();
    let text = |date: chrono::NaiveDate| date.format("%Y-%m-%d").to_string();
    (
        today,
        text(start + chrono::Duration::days(41)),
        text(start + chrono::Duration::days(42)),
    )
}

#[tokio::test]
async fn api_calendar_range_and_broken_schedule() {
    let (today, last_day, too_far) = calendar_window();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool.clone());
    ud.add_todo("可見", Some(&format!("{today} 09:00")))
        .await
        .unwrap();
    ud.add_todo("完成", Some(&today)).await.unwrap();
    let done_id = ud
        .list_todos(Some("open"), 10)
        .await
        .unwrap()
        .into_iter()
        .find(|t| t.content == "完成")
        .unwrap()
        .id;
    ud.set_todo_status(done_id, "done", &utc_todo_clock())
        .await
        .unwrap();
    sqlx::query(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, chat_id, sphere) \
         VALUES ('壞的', 'agent', 'x', 'not-a-cron', 1, '2026-11-06 00:00:00', 'active', '1', 'personal')",
    )
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, chat_id, sphere) \
         VALUES ('平日七點', 'agent', 'x', '0 7 * * 1-5', 1, '2026-11-06 00:00:00', 'active', '1', 'personal')",
    )
    .execute(&pool)
    .await
    .unwrap();

    let app = router(state);
    let (status, body) = call(
        app.clone(),
        get(&format!("/api/calendar?from={today}&to={last_day}")),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["skipped_schedules"], 1);
    let items = json["items"].as_array().unwrap();
    assert!(
        items
            .iter()
            .any(|i| i["kind"] == "todo" && i["title"] == "可見" && i["status"] == "open")
    );
    assert!(
        items
            .iter()
            .any(|i| i["kind"] == "todo" && i["title"] == "完成" && i["status"] == "done")
    );
    assert!(
        items
            .iter()
            .any(|i| i["kind"] == "schedule" && i["title"] == "平日七點")
    );

    let (status, _) = call(
        app.clone(),
        get(&format!("/api/calendar?from={today}&to={too_far}")),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (status, _) = call(app, get("/api/calendar?from=2026-12-01&to=2026-11-01")).await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
}

#[tokio::test]
async fn api_calendar_不列出暫停中的排程() {
    let (today, last_day, _) = calendar_window();
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    for (title, paused) in [
        ("平日七點", None),
        ("暫停的七點", Some("2026-11-07 00:00:00")),
    ] {
        sqlx::query(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, status, chat_id, sphere, paused_at) \
             VALUES (?, 'static', 'x', '0 7 * * 1-5', 1, '2026-11-06 00:00:00', 'active', '1', 'personal', ?)",
        )
        .bind(title)
        .bind(paused)
        .execute(&pool)
        .await
        .unwrap();
    }

    let (status, body) = call(
        router(state),
        get(&format!("/api/calendar?from={today}&to={last_day}")),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let titles: Vec<&str> = json["items"]
        .as_array()
        .unwrap()
        .iter()
        .filter(|i| i["kind"] == "schedule")
        .map(|i| i["title"].as_str().unwrap())
        .collect();
    assert!(titles.contains(&"平日七點"));
    assert!(!titles.contains(&"暫停的七點"), "{titles:?}");
    assert_eq!(json["skipped_schedules"], 0);
}

#[tokio::test]
async fn api_calendar_four_todo_statuses() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool.clone());

    let id_open = ud.add_todo("待辦 open", Some("2026-11-06")).await.unwrap();
    let id_doing = ud
        .add_todo("待辦 doing", Some("2026-11-07 10:00"))
        .await
        .unwrap();
    ud.set_todo_status(id_doing, "doing", &utc_todo_clock())
        .await
        .unwrap();
    let id_done = ud.add_todo("待辦 done", Some("2026-11-08")).await.unwrap();
    ud.set_todo_status(id_done, "done", &utc_todo_clock())
        .await
        .unwrap();
    let id_cancelled = ud
        .add_todo("待辦 cancelled", Some("2026-11-09"))
        .await
        .unwrap();
    ud.set_todo_status(id_cancelled, "cancelled", &utc_todo_clock())
        .await
        .unwrap();

    let app = router(state);
    let (status, body) = call(app, get("/api/calendar?from=2026-11-01&to=2026-11-15")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let items = json["items"].as_array().unwrap();

    let open_item = items
        .iter()
        .find(|i| i["id"] == id_open && i["kind"] == "todo")
        .expect("open item should be present");
    assert_eq!(open_item["status"], "open");
    assert_eq!(open_item["date"], "2026-11-06");

    let doing_item = items
        .iter()
        .find(|i| i["id"] == id_doing && i["kind"] == "todo")
        .expect("doing item should be present");
    assert_eq!(doing_item["status"], "doing");
    assert_eq!(doing_item["date"], "2026-11-07");
    assert_eq!(doing_item["time"], "10:00");

    let done_item = items
        .iter()
        .find(|i| i["id"] == id_done && i["kind"] == "todo")
        .expect("done item should be present");
    assert_eq!(done_item["status"], "done");
    assert_eq!(done_item["date"], "2026-11-08");

    assert!(
        !items.iter().any(|i| i["id"] == id_cancelled),
        "cancelled todo must be excluded"
    );
}

#[tokio::test]
async fn api_followups_only_active_with_local_time() {
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    sqlx::query(
        "INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, interval_seconds, attempt_count, status) \
         VALUES ('進行中', 'p', '1', 'claude-code', '2026-11-06 07:30:00', 60, 2, 'active')",
    )
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, interval_seconds, attempt_count, status) \
         VALUES ('已完成', 'p', '1', 'claude-code', '2026-11-06 07:30:00', 60, 1, 'done')",
    )
    .execute(&pool)
    .await
    .unwrap();
    let (status, body) = call(router(state), get("/api/followups")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let list = json["followups"].as_array().unwrap();
    assert_eq!(list.len(), 1);
    assert_eq!(list[0]["title"], "進行中");
    assert_eq!(list[0]["attempt_count"], 2);
    assert_eq!(list[0]["next_run"], "2026-11-06 15:30");
}

// ---- Inbox API (GET /api/inbox) ----

#[tokio::test]
async fn inbox_api_disabled_returns_enabled_false() {
    let mut state = empty_state().await;
    state.inbox_actions = None;
    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["enabled"], false);
}

#[tokio::test]
async fn inbox_api_listing_ordering_expiration_and_dismissed_advice() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();

    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root.clone(),
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));

    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);

    // 建立 8 天前候選 (過期) 與今天候選 (未過期)
    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, created_at
        ) VALUES (
            1, -100, 'topic1', 101, '舊候選', '群組A', '話題1', '2026-11-06 10:00:00', '舊文字', 'pending', datetime('now', '-8 days')
        )",
    )
    .execute(&pool)
    .await
    .unwrap();

    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, created_at
        ) VALUES (
            2, -100, '', 102, '新候選', '群組B', NULL, '2026-11-14 10:00:00', '新文字', 'pending', datetime('now')
        )",
    )
    .execute(&pool)
    .await
    .unwrap();

    // 建立 3 則建議：
    // 1: sent 8 天前 (過期)
    // 2: sent 今天 (未過期)
    // 3: sent 且 dismissed (隱藏)
    let sample_result = serde_json::json!({
        "decision": "suggest",
        "summary": "討論摘要",
        "facts": ["事實A"],
        "questions": ["問題B"],
        "next_step": "下一步C",
        "reply_draft": "草稿D"
    })
    .to_string();

    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, created_at, updated_at
        ) VALUES (
            10, -200, 't1', '建議群1', '話題1', 'snap1', ?, 'sent', -100, datetime('now', '-8 days'), datetime('now', '-8 days'), datetime('now', '-8 days')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, created_at, updated_at
        ) VALUES (
            20, -200, '', '建議群2', NULL, 'snap2', ?, 'sent', -100, datetime('now'), datetime('now'), datetime('now')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, dismissed_at, created_at, updated_at
        ) VALUES (
            30, -200, '', '建議群3', NULL, 'snap3', ?, 'sent', -100, datetime('now'), datetime('now'), datetime('now'), datetime('now')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "回應應為 200: {body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);

    let candidates = json["candidates"].as_array().expect("candidates array");
    assert_eq!(candidates.len(), 2);
    // 新的排在前面
    assert_eq!(candidates[0]["id"], 2);
    assert_eq!(candidates[0]["expired"], false);
    assert_eq!(candidates[0]["thread_id"], serde_json::Value::Null);
    assert_eq!(candidates[1]["id"], 1);
    assert_eq!(candidates[1]["expired"], true);
    assert_eq!(candidates[1]["thread_id"], "topic1");

    let advice = json["advice"].as_array().expect("advice array");
    // 已略過的 batch 30 應被排除
    assert_eq!(advice.len(), 2);
    // 新的排在前面
    assert_eq!(advice[0]["id"], 20);
    assert_eq!(advice[0]["expired"], false);
    assert_eq!(advice[0]["summary"], "討論摘要");
    assert_eq!(advice[0]["reply_draft"], "草稿D");
    assert_eq!(advice[1]["id"], 10);
    assert_eq!(advice[1]["expired"], true);

    // pending_count 僅計算未過期的 candidate (id 2) 與未過期的 advice (id 20)
    assert_eq!(json["pending_count"], 2);
}

#[tokio::test]
async fn inbox_list_hides_candidate_surfaced_by_advice() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root,
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));
    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, input_snapshot, result_json,
            status, home_chat_id, sent_at
        ) VALUES (
            69, -1002769941535, '42', '廠商群', 'snap', ?, 'sent', -100, datetime('now')
        )",
    )
    .bind(r#"{"summary":"同一則","facts":[],"questions":[],"next_step":"看一下"}"#)
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO inbox_advice_inputs (
            batch_id, source_chat_id, source_thread_key, source_message_id
        ) VALUES (69, -1002769941535, '42', 1787)",
    )
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, text, status
        ) VALUES (9, -1002769941535, '42', 1787, '重複', '同一則', 'pending'),
                 (8, -100, '', 8, '另一則', '別的', 'pending')",
    )
    .execute(&pool)
    .await
    .unwrap();
    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let candidates = json["candidates"].as_array().unwrap();
    assert!(candidates.iter().all(|item| item["id"] != 9));
    assert!(candidates.iter().any(|item| item["id"] == 8));
    let advice = json["advice"].as_array().unwrap();
    assert!(advice.iter().any(|item| item["id"] == 69));
    let listed = candidates
        .iter()
        .filter(|item| item["expired"] != true)
        .count()
        + advice.iter().filter(|item| item["expired"] != true).count();
    assert_eq!(json["pending_count"], listed);
    assert_eq!(json["pending_count"], 2);
}

#[tokio::test]
async fn inbox_list_includes_advice_todo_ref() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root,
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));
    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
            home_chat_id, sent_at, todo_ref
        ) VALUES (70, -100, '', 'snap', ?, 'sent', -100, datetime('now'), '#42')",
    )
    .bind(r#"{"summary":"已加入","facts":[],"questions":[],"next_step":"完成"}"#)
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
            home_chat_id, sent_at
        ) VALUES (71, -100, '', 'snap', ?, 'sent', -100, datetime('now'))",
    )
    .bind(r#"{"summary":"尚未","facts":[],"questions":[],"next_step":"再看"}"#)
    .execute(&pool)
    .await
    .unwrap();
    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let advice = json["advice"].as_array().unwrap();
    let added = advice.iter().find(|item| item["id"] == 70).unwrap();
    assert_eq!(added["todo_ref"], "#42");
    let open = advice.iter().find(|item| item["id"] == 71).unwrap();
    assert!(open["todo_ref"].is_null());
}

#[tokio::test]
async fn inbox_action_endpoints_return_503_when_disabled_or_not_running() {
    let mut state = empty_state().await;
    state.inbox_actions = None;

    let endpoints = [
        "/api/inbox/candidates/1/accept",
        "/api/inbox/candidates/1/dismiss",
        "/api/inbox/candidates/1/restore",
        "/api/inbox/advice/1/accept",
        "/api/inbox/advice/1/dismiss",
        "/api/inbox/advice/1/restore",
    ];

    for ep in endpoints {
        let (status, body) =
            call(router(state.clone()), post_json(ep, serde_json::json!({}))).await;
        assert_eq!(
            status,
            StatusCode::SERVICE_UNAVAILABLE,
            "{ep} 應回 503: {body}"
        );
    }

    // 當在 Setup 模式時也應回 503
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root,
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));
    let mut setup_state = state_of(
        db_path,
        pool,
        Some(Arc::new(store)),
        RuntimeStatus::setup("test"),
    );
    setup_state.inbox_actions = Some(actions);

    for ep in endpoints {
        let (status, body) = call(
            router(setup_state.clone()),
            post_json(ep, serde_json::json!({})),
        )
        .await;
        assert_eq!(
            status,
            StatusCode::SERVICE_UNAVAILABLE,
            "Setup 模式 {ep} 應回 503: {body}"
        );
    }
}

#[tokio::test]
async fn inbox_candidate_actions_accept_dismiss_restore_and_error_codes() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();

    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root.clone(),
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));

    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);

    // 建立原始紀錄在 JSONL 中
    let rec1 = crate::inbox::record::InboxRecord {
        message_id: 101,
        chat_id: -100,
        thread_id: None,
        direction: crate::inbox::record::Direction::In,
        from: Some("Alice".into()),
        date: "2026-11-14T10:00:00Z".into(),
        chat_title: Some("生活群".into()),
        thread_title: None,
        text: Some("買牛奶".into()),
        media: None,
        reply_to: None,
        status: None,
    };
    crate::inbox::store::append_record(&root, &rec1).unwrap();

    let rec2 = crate::inbox::record::InboxRecord {
        message_id: 102,
        chat_id: -100,
        thread_id: Some("topic2".into()),
        direction: crate::inbox::record::Direction::In,
        from: Some("Bob".into()),
        date: "2026-11-14T10:05:00Z".into(),
        chat_title: Some("生活群".into()),
        thread_title: Some("修繕".into()),
        text: Some("修水管".into()),
        media: None,
        reply_to: None,
        status: Some("dismissed".into()),
    };
    crate::inbox::store::append_record(&root, &rec2).unwrap();

    // 候選 1: pending
    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, created_at
        ) VALUES (
            1, -100, '', 101, '買牛奶', '生活群', NULL, '2026-11-14 10:00:00', '買牛奶', 'pending', datetime('now')
        )",
    )
    .execute(&pool)
    .await
    .unwrap();

    // 候選 2: dismissed
    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, created_at
        ) VALUES (
            2, -100, 'topic2', 102, '修水管', '生活群', '修繕', '2026-11-14 10:05:00', '修水管', 'dismissed', datetime('now')
        )",
    )
    .execute(&pool)
    .await
    .unwrap();

    // 404: 不存在的候選
    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/999/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/999/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/999/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    // 400: 對 dismissed 的候選 2 accept 或 dismiss
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/2/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(body.contains("這則已處理過"), "body: {body}");

    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/2/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(body.contains("這則已處理過"), "body: {body}");

    // accept 候選 1
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/1/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "accept 應成功: {body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert!(json["ref"].is_string());

    // 再次操作候選 1 應回 400
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/1/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(body.contains("這則已處理過"));

    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/1/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    assert!(body.contains("這則已處理過"));

    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/1/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);

    // restore 候選 2 (dismissed -> pending)
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/2/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "restore 應成功: {body}");
    let cand2 = crate::inbox::candidate_store::get_candidate_by_id(&pool, 2)
        .await
        .unwrap()
        .unwrap();
    assert_eq!(
        cand2.status,
        crate::inbox::candidate_store::CandidateStatus::Pending
    );

    // dismiss 候選 2 (pending -> dismissed)
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/2/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "dismiss 應成功: {body}");
    let cand2 = crate::inbox::candidate_store::get_candidate_by_id(&pool, 2)
        .await
        .unwrap()
        .unwrap();
    assert_eq!(
        cand2.status,
        crate::inbox::candidate_store::CandidateStatus::Dismissed
    );
}

#[tokio::test]
async fn inbox_candidate_accept_sink_failure_and_timeout_and_accept_while_adding() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();

    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));

    // 使用不存在的 agent 讓 sink 必然失敗 (回 502)
    let actions_fail = Arc::new(crate::inbox::actions::InboxActions::new(
        root.clone(),
        pool.clone(),
        userdata.clone(),
        crate::config::TodoDestination::McpAgent,
        data_dir.to_string_lossy().into_owned(),
        "nonexistent-sink-agent".into(),
        "fake-mcp".into(),
        "http://127.0.0.1:9999".into(),
        "fake-token".into(),
        "instruction".into(),
    ));

    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions_fail);

    let rec3 = crate::inbox::record::InboxRecord {
        message_id: 103,
        chat_id: -100,
        thread_id: None,
        direction: crate::inbox::record::Direction::In,
        from: Some("Carol".into()),
        date: "2026-11-14T10:10:00Z".into(),
        chat_title: Some("生活群".into()),
        thread_title: None,
        text: Some("買咖啡".into()),
        media: None,
        reply_to: None,
        status: None,
    };
    crate::inbox::store::append_record(&root, &rec3).unwrap();

    sqlx::query(
        "INSERT INTO inbox_candidates (
            id, chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status, created_at
        ) VALUES (
            3, -100, '', 103, '買咖啡', '生活群', NULL, '2026-11-14 10:10:00', '買咖啡', 'pending', datetime('now')
        )",
    )
    .execute(&pool)
    .await
    .unwrap();

    // 1. Sink failure -> 502, candidate 仍維持 pending
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/3/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(
        status,
        StatusCode::BAD_GATEWAY,
        "sink failure 應回 502: {body}"
    );
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(json["error"].is_string());

    let cand3 = crate::inbox::candidate_store::get_candidate_by_id(&pool, 3)
        .await
        .unwrap()
        .unwrap();
    assert_eq!(
        cand3.status,
        crate::inbox::candidate_store::CandidateStatus::Pending,
        "sink 失敗候選應維持 pending"
    );

    // 換回正常 actions 以測試 409 與 504
    let actions_ok = Arc::new(crate::inbox::actions::InboxActions::new(
        root.clone(),
        pool.clone(),
        userdata.clone(),
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));
    state.inbox_actions = Some(actions_ok);

    // 2. Accept while adding -> 409
    // 手動佔住 inflight lock
    let guard =
        crate::inbox::confirm::hold_inflight_for_test(-100, None, 103).expect("begin inflight");
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/3/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::CONFLICT, "in-flight 應回 409: {body}");
    drop(guard);

    // 3. Timeout -> 504 (注入極短逾時 0s)
    state.runtime.lock().unwrap().inbox_accept_timeout = std::time::Duration::ZERO;
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/candidates/3/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::GATEWAY_TIMEOUT, "逾時應回 504: {body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
}

async fn sent_advice_with_sources(
    pool: &sqlx::SqlitePool,
    root: &std::path::Path,
    id: i64,
    messages: &[(i64, &str)],
) {
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
            input_snapshot, result_json, status, home_chat_id, sent_at
        ) VALUES (?, -1002809753968, '10', '客戶群', '權限', 'snap', ?, 'sent', -100, datetime('now'))",
    )
    .bind(id)
    .bind(r#"{"summary":"登入","facts":[],"questions":[],"next_step":"看錯誤"}"#)
    .execute(pool)
    .await
    .unwrap();
    for (message_id, text) in messages {
        crate::inbox::store::append_record(
            root,
            &crate::inbox::record::InboxRecord {
                message_id: *message_id,
                chat_id: -1002809753968,
                thread_id: Some("10".into()),
                direction: crate::inbox::record::Direction::In,
                from: Some("vendor".into()),
                date: "2026-11-18T01:00:00Z".into(),
                chat_title: Some("客戶群".into()),
                thread_title: Some("權限".into()),
                text: Some((*text).into()),
                media: None,
                reply_to: None,
                status: None,
            },
        )
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_inputs (
                batch_id, source_chat_id, source_thread_key, source_message_id
            ) VALUES (?, -1002809753968, '10', ?)",
        )
        .bind(id)
        .bind(message_id)
        .execute(pool)
        .await
        .unwrap();
    }
}

fn advice_actions(
    root: std::path::PathBuf,
    pool: sqlx::SqlitePool,
    data_dir: &std::path::Path,
    destination: crate::config::TodoDestination,
    agent: &str,
) -> Arc<crate::inbox::actions::InboxActions> {
    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    Arc::new(crate::inbox::actions::InboxActions::new(
        root,
        pool,
        userdata,
        destination,
        data_dir.to_string_lossy().into_owned(),
        agent.into(),
        "fake-mcp".into(),
        "http://127.0.0.1:9".into(),
        "fake-token".into(),
        "instruction".into(),
    ))
}

#[tokio::test]
async fn advice_accept_adds_latest_source_and_persists_ref() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    sent_advice_with_sources(&pool, &root, 70, &[(16728, "較早"), (16741, "最新來源")]).await;
    let actions = advice_actions(
        root,
        pool.clone(),
        &data_dir,
        crate::config::TodoDestination::Mytodo,
        "claude-code",
    );
    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/70/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let todo_ref = json["ref"].as_str().unwrap();
    let saved = crate::inbox::advice_store::get_batch(&pool, 70)
        .await
        .unwrap()
        .unwrap();
    assert_eq!(
        saved.status,
        crate::inbox::advice_store::AdviceBatchStatus::Sent
    );
    assert!(saved.dismissed_at.is_none());
    assert!(saved.resolved_at.is_none());
    assert_eq!(saved.todo_ref.as_deref(), Some(todo_ref));
    let content: String = sqlx::query_scalar("SELECT content FROM todos ORDER BY id DESC LIMIT 1")
        .fetch_one(&pool)
        .await
        .unwrap();
    assert!(content.contains("id: -1002809753968:10:16741"), "{content}");
    assert!(
        !content.contains("id: -1002809753968:10:16728"),
        "{content}"
    );
    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let listed: serde_json::Value = serde_json::from_str(&body).unwrap();
    let advice = listed["advice"].as_array().unwrap();
    assert_eq!(
        advice.iter().find(|item| item["id"] == 70).unwrap()["todo_ref"],
        todo_ref
    );
}

#[tokio::test]
async fn advice_accept_twice_is_400() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    sent_advice_with_sources(&pool, &root, 70, &[(16741, "最新來源")]).await;
    sqlx::query("UPDATE inbox_advice_batches SET todo_ref = '#42' WHERE id = 70")
        .execute(&pool)
        .await
        .unwrap();
    let actions = advice_actions(
        root,
        pool.clone(),
        &data_dir,
        crate::config::TodoDestination::Mytodo,
        "claude-code",
    );
    let mut state = state_of(
        db_path,
        pool,
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    let (status, body) = call(
        router(state),
        post_json("/api/inbox/advice/70/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
}

#[tokio::test]
async fn advice_accept_sink_failure_keeps_null_ref() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    sent_advice_with_sources(&pool, &root, 70, &[(16741, "最新來源")]).await;
    let actions = advice_actions(
        root,
        pool.clone(),
        &data_dir,
        crate::config::TodoDestination::McpAgent,
        "nonexistent-sink-agent",
    );
    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    let (status, body) = call(
        router(state),
        post_json("/api/inbox/advice/70/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
    let saved = crate::inbox::advice_store::get_batch(&pool, 70)
        .await
        .unwrap()
        .unwrap();
    assert!(saved.todo_ref.is_none());
    assert_eq!(
        saved.status,
        crate::inbox::advice_store::AdviceBatchStatus::Sent
    );
}

#[tokio::test]
async fn advice_accept_unknown_is_404() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    let actions = advice_actions(
        root,
        pool.clone(),
        &data_dir,
        crate::config::TodoDestination::Mytodo,
        "claude-code",
    );
    let mut state = state_of(
        db_path,
        pool,
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);
    let (status, _) = call(
        router(state),
        post_json("/api/inbox/advice/999/accept", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
}

#[tokio::test]
async fn inbox_advice_dismiss_and_restore_endpoints() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();

    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root.clone(),
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));

    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);

    let sample_result = serde_json::json!({
        "decision": "suggest",
        "summary": "測試建議",
        "facts": ["事實1"],
        "questions": [],
        "next_step": "下一步",
        "reply_draft": null
    })
    .to_string();

    // 建議 10: sent 且未略過
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, created_at, updated_at
        ) VALUES (
            10, -200, '', '建議群1', NULL, 'snap1', ?, 'sent', -100, datetime('now'), datetime('now'), datetime('now')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    // 建議 21: sent 且已結束
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, resolved_at, created_at, updated_at
        ) VALUES (
            21, -200, '', '建議群3', NULL, 'snap3', ?, 'sent', -100, datetime('now'), '2026-11-16 12:00:00', datetime('now'), datetime('now')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    // 建議 20: sent 且已略過
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title, input_snapshot, result_json, status, home_chat_id, sent_at, dismissed_at, created_at, updated_at
        ) VALUES (
            20, -200, '', '建議群2', NULL, 'snap2', ?, 'sent', -100, datetime('now'), datetime('now'), datetime('now'), datetime('now')
        )",
    )
    .bind(&sample_result)
    .execute(&pool)
    .await
    .unwrap();

    // 404: 不存在的建議
    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/999/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);
    let (status, _) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/999/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND);

    // 400: 已結束的建議 21 不可略過或復原
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/21/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "resolved dismiss: {body}");
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/21/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "resolved restore: {body}");

    // 400: 對已略過的建議 20 dismiss，或對未略過的建議 10 restore
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/20/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(
        status,
        StatusCode::BAD_REQUEST,
        "dismiss advice 20 should be 400: {body}"
    );

    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/10/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(
        status,
        StatusCode::BAD_REQUEST,
        "restore advice 10 should be 400: {body}"
    );

    // dismiss 建議 10
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/10/dismiss", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "dismiss advice 應成功: {body}");

    // restore 建議 20
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/20/restore", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "restore advice 應成功: {body}");

    // 確認 GET /api/inbox 現在列出建議 20
    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK);
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let advice = json["advice"].as_array().unwrap();
    assert_eq!(advice.len(), 1);
    assert_eq!(advice[0]["id"], 20);
}

#[tokio::test]
async fn inbox_api_hides_resolved_advice_and_shows_updated_content() {
    let config = minimal_with_free_port();
    let (store, db_path) = connect_seeded(&config).await;
    let pool = store.pool().clone();
    let data_dir = db_path.parent().unwrap().to_path_buf();
    let root = crate::inbox::inbox_root(&data_dir);
    std::fs::create_dir_all(&root).unwrap();
    let userdata = Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    let actions = Arc::new(crate::inbox::actions::InboxActions::new(
        root,
        pool.clone(),
        userdata,
        crate::config::TodoDestination::Mytodo,
        data_dir.to_string_lossy().into_owned(),
        "claude-code".into(),
        String::new(),
        String::new(),
        String::new(),
        String::new(),
    ));
    let mut state = state_of(
        db_path,
        pool.clone(),
        Some(Arc::new(store)),
        RuntimeStatus::running(),
    );
    state.inbox_actions = Some(actions);

    let updated = serde_json::json!({
        "decision": "suggest",
        "summary": "仍待確認",
        "facts": ["已回覆待查"],
        "questions": ["報價對象是誰？"],
        "next_step": "確認報價對象",
        "reply_draft": "我再確認對象"
    })
    .to_string();
    let previous = serde_json::json!({
        "decision": "suggest",
        "summary": "舊摘要",
        "facts": ["舊事實"],
        "questions": ["舊問題"],
        "next_step": "舊下一步",
        "reply_draft": "舊草稿"
    })
    .to_string();
    // sent_at 以執行當下回推：1 小時前仍在 7 天期限內，8 天前已過期。
    let fmt = "%Y-%m-%d %H:%M:%S";
    let recent_at = (chrono::Utc::now() - chrono::Duration::hours(1))
        .format(fmt)
        .to_string();
    let stale_at = (chrono::Utc::now() - chrono::Duration::days(8))
        .format(fmt)
        .to_string();
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
            input_snapshot, result_json, status, home_chat_id, sent_message_id, sent_at,
            created_at, updated_at
        ) VALUES (
            20, -100, '42', '客戶群', '報價', 'snap', ?, 'sent', -100, 9001, ?, ?, ?
        )",
    )
    .bind(&updated)
    .bind(&recent_at)
    .bind(&recent_at)
    .bind(&recent_at)
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
            input_snapshot, result_json, status, home_chat_id, sent_message_id, sent_at,
            created_at, updated_at
        ) VALUES (
            22, -100, '77', '舊群', NULL, 'snap', ?, 'sent', -100, 9003, ?, ?, ?
        )",
    )
    .bind(&updated)
    .bind(&stale_at)
    .bind(&stale_at)
    .bind(&stale_at)
    .execute(&pool)
    .await
    .unwrap();
    sqlx::query(
        "INSERT INTO inbox_advice_batches (
            id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
            home_chat_id, sent_message_id, sent_at, resolved_at, created_at, updated_at
        ) VALUES (
            21, -100, '42', 'snap', ?, 'sent', -100, 9002,
            '2026-11-16 09:00:00', '2026-11-16 10:00:00', '2026-11-16 09:00:00', '2026-11-16 10:00:00'
        )",
    )
    .bind(&previous)
    .execute(&pool)
    .await
    .unwrap();

    let (status, body) = call(router(state), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let advice = json["advice"].as_array().unwrap();
    let recent = advice
        .iter()
        .find(|a| a["id"] == 20)
        .expect("advice 20 listed");
    assert!(
        advice.iter().all(|a| a["id"] != 21),
        "resolved advice 21 must be hidden: {advice:?}"
    );
    assert_eq!(recent["next_step"], "確認報價對象");
    assert_eq!(recent["sent_at"], recent_at.as_str());
    assert_eq!(recent["expired"], false);
    let stale = advice.iter().find(|a| a["id"] == 22);
    assert!(
        stale.is_none_or(|a| a["expired"] == true),
        "advice sent 8 days ago must be expired or hidden: {stale:?}"
    );
    assert_eq!(json["pending_count"], 1);
}

#[tokio::test]
async fn advice_thread_api_scenarios() {
    let mut state = empty_state().await;
    let pool = state.settings_pool.clone();

    // 404 for unknown advice
    let (status, body) = call(router(state.clone()), get("/api/inbox/advice/999/thread")).await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");

    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/999/proposal/adopt",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");

    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/999/proposal/discard",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");

    // Seed advice 20 with draft "A" and status "sent"
    let sample_result = serde_json::json!({
        "decision": "suggest",
        "summary": "專案改動建議",
        "facts": ["已知事實 1"],
        "questions": ["問題 1"],
        "next_step": "等待確認",
        "reply_draft": "Draft A"
    })
    .to_string();

    sqlx::query(
        "INSERT INTO inbox_advice_batches \
         (id, source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot, result_json, proposal_json, answers_json) \
         VALUES (20, 100, -100, 42, 500, 'sent', '快照', ?, ?, ?)",
    )
    .bind(&sample_result)
    .bind(serde_json::json!({ "reply_draft": "Draft B", "created_at": "2026-11-14T20:00:00Z" }).to_string())
    .bind(serde_json::json!({ "0": "已確認週五" }).to_string())
    .execute(&pool)
    .await
    .unwrap();

    // Record two discussion messages for advice 20
    crate::inbox::advice_thread::record_discussion_message(
        &pool,
        20,
        "user",
        "使用者第一則",
        "telegram",
        -100,
        Some(42),
        Some(510),
    )
    .await
    .unwrap();
    crate::inbox::advice_thread::record_discussion_message(
        &pool,
        20,
        "brain",
        "大腦第二則",
        "telegram",
        -100,
        Some(42),
        Some(520),
    )
    .await
    .unwrap();

    // Scenario: Thread after a proposal
    let (status, body) = call(router(state.clone()), get("/api/inbox/advice/20/thread")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    let msgs = json["messages"].as_array().unwrap();
    assert_eq!(msgs.len(), 2);
    assert_eq!(msgs[0]["text"], "使用者第一則");
    assert_eq!(msgs[0]["role"], "user");
    assert_eq!(msgs[0]["via"], "telegram");
    assert_eq!(msgs[1]["text"], "大腦第二則");
    assert_eq!(msgs[1]["role"], "brain");
    assert_eq!(json["proposal"]["reply_draft"], "Draft B");
    assert_eq!(json["answers"]["0"], "已確認週五");
    assert_eq!(json["reply_draft"], "Draft A");

    // Scenario: Adopt proposal syncs with GET /api/inbox reply_draft
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/20/proposal/adopt", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");

    // Thread proposal is now null, reply_draft is "Draft B"
    let (status, body) = call(router(state.clone()), get("/api/inbox/advice/20/thread")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["proposal"], serde_json::Value::Null);
    assert_eq!(json["reply_draft"], "Draft B");

    // GET /api/inbox advice reply_draft sync
    let dir = std::env::temp_dir().join(format!("telebrain-test-inbox-{}", uuid::Uuid::new_v4()));
    let root = crate::inbox::inbox_root(&dir);
    std::fs::create_dir_all(&root).unwrap();
    let userdata = std::sync::Arc::new(crate::db::userdata::UserDataStore::new(pool.clone()));
    state.inbox_actions = Some(std::sync::Arc::new(
        crate::inbox::actions::InboxActions::new(
            root,
            pool.clone(),
            userdata,
            crate::config::TodoDestination::Mytodo,
            dir.to_string_lossy().into_owned(),
            "claude-code".into(),
            "".into(),
            "".into(),
            "".into(),
            "".into(),
        ),
    ));
    let (status, body) = call(router(state.clone()), get("/api/inbox")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let inbox_json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let advice_list = inbox_json["advice"].as_array().unwrap();
    let a20 = advice_list.iter().find(|a| a["id"] == 20).unwrap();
    assert_eq!(a20["reply_draft"], "Draft B");

    // Scenario: 400 when no proposal to adopt or discard
    let (status, body) = call(
        router(state.clone()),
        post_json("/api/inbox/advice/20/proposal/adopt", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");

    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/proposal/discard",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");

    // Seed another proposal then discard
    sqlx::query("UPDATE inbox_advice_batches SET proposal_json = ? WHERE id = 20")
        .bind(
            serde_json::json!({ "reply_draft": "Draft C", "created_at": "2026-11-14T20:30:00Z" })
                .to_string(),
        )
        .execute(&pool)
        .await
        .unwrap();

    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/proposal/discard",
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");

    let (status, body) = call(router(state.clone()), get("/api/inbox/advice/20/thread")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["proposal"], serde_json::Value::Null);
}

type SentCall = (i64, Option<i64>, i64, String);

struct MockAdviceDiscussionHandle {
    fail_send: bool,
    sent_calls: std::sync::Mutex<Vec<SentCall>>,
    queued: std::sync::Mutex<Vec<crate::chat::IncomingMessage>>,
}

impl MockAdviceDiscussionHandle {
    fn new(fail_send: bool) -> Self {
        Self {
            fail_send,
            sent_calls: std::sync::Mutex::new(Vec::new()),
            queued: std::sync::Mutex::new(Vec::new()),
        }
    }
}

#[async_trait::async_trait]
impl super::AdviceDiscussionHandle for MockAdviceDiscussionHandle {
    async fn send_bot_message(
        &self,
        chat_id: i64,
        thread_id: Option<i64>,
        reply_to_id: i64,
        text: &str,
    ) -> Result<i64, anyhow::Error> {
        if self.fail_send {
            return Err(anyhow::anyhow!("network boom"));
        }
        self.sent_calls
            .lock()
            .unwrap()
            .push((chat_id, thread_id, reply_to_id, text.to_string()));
        Ok(555)
    }

    fn queue_incoming(&self, msg: crate::chat::IncomingMessage) -> Result<(), anyhow::Error> {
        self.queued.lock().unwrap().push(msg);
        Ok(())
    }

    async fn is_busy(&self, _chat_id: i64, _thread_id: Option<i64>) -> bool {
        false
    }
}

#[tokio::test]
async fn advice_panel_send_discussion_message_tests() {
    let mut state = empty_state().await;
    let pool = state.settings_pool.clone();

    // 503 when handle is None
    state.advice_discussion_handle = None;
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/messages",
            serde_json::json!({ "text": "嗨" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "{body}");

    let handle = std::sync::Arc::new(MockAdviceDiscussionHandle::new(false));
    state.advice_discussion_handle = Some(handle.clone());

    // 404 for unknown advice
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/999/messages",
            serde_json::json!({ "text": "嗨" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");

    // Seed advice 20 (status: 'sent') and advice 21 (status: 'ready')
    sqlx::query(
        "INSERT INTO inbox_advice_batches \
         (id, source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot) \
         VALUES (20, 100, -100, 42, 500, 'sent', '快照 20'), \
                (21, 100, -100, 42, 500, 'ready', '快照 21')",
    )
    .execute(&pool)
    .await
    .unwrap();

    // 400 for non-sent advice
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/21/messages",
            serde_json::json!({ "text": "嗨" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");

    // 400 for empty or whitespace
    for invalid in ["", "   ", "\n\t  "] {
        let (status, body) = call(
            router(state.clone()),
            post_json(
                "/api/inbox/advice/20/messages",
                serde_json::json!({ "text": invalid }),
            ),
        )
        .await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    }

    // 400 for > 4000 characters
    let long_text = "a".repeat(4001);
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/messages",
            serde_json::json!({ "text": long_text }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");

    // Scenario: latest message selection falls back to sent_message_id (500)
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/messages",
            serde_json::json!({ "text": "第一則討論" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::ACCEPTED, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["message_id"], 555);

    let sent = handle.sent_calls.lock().unwrap().clone();
    assert_eq!(sent.len(), 1);
    assert_eq!(sent[0].0, -100);
    assert_eq!(sent[0].1, Some(42));
    assert_eq!(sent[0].2, 500); // reply_to is sent_message_id
    assert_eq!(sent[0].3, "（控制台）第一則討論");

    let queued = handle.queued.lock().unwrap().clone();
    assert_eq!(queued.len(), 1);
    assert_eq!(queued[0].text, "第一則討論");
    assert_eq!(queued[0].sender_id, "admin");
    assert_eq!(queued[0].reply_to_message_id.as_deref(), Some("555"));

    // Scenario: next message replies to latest discussion message (555)
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/messages",
            serde_json::json!({ "text": "舊版週五可以先給" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::ACCEPTED, "{body}");

    let sent2 = handle.sent_calls.lock().unwrap().clone();
    assert_eq!(sent2.len(), 2);
    assert_eq!(sent2[1].2, 555); // reply_to is previous discussion message
    assert_eq!(sent2[1].3, "（控制台）舊版週五可以先給");

    // Scenario: Send failure returns 502 and nothing recorded/queued
    let fail_handle = std::sync::Arc::new(MockAdviceDiscussionHandle::new(true));
    state.advice_discussion_handle = Some(fail_handle.clone());
    let (status, body) = call(
        router(state.clone()),
        post_json(
            "/api/inbox/advice/20/messages",
            serde_json::json!({ "text": "失敗測試" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    assert!(fail_handle.queued.lock().unwrap().is_empty());
    let msgs = crate::inbox::advice_thread::list_discussion_messages(&pool, 20)
        .await
        .unwrap();
    assert!(!msgs.iter().any(|m| m.text == "失敗測試"));
}

// ---- 首次設定的對話偵測（setup detect） ----

#[tokio::test]
async fn todo_types_無store回503() {
    let router = router(empty_state().await);
    for (method, uri, body) in [
        ("GET", "/api/todo-types", None),
        (
            "POST",
            "/api/todo-types",
            Some(serde_json::json!({ "name": "工作" })),
        ),
        (
            "PATCH",
            "/api/todo-types/1",
            Some(serde_json::json!({ "name": "公事" })),
        ),
        ("DELETE", "/api/todo-types/1", None),
    ] {
        let request = match body {
            Some(body) => json_req(method, uri, body),
            None => Request::builder()
                .method(method)
                .uri(uri)
                .header(header::HOST, "127.0.0.1")
                .body(Body::empty())
                .unwrap(),
        };
        let (status, text) = call(router.clone(), request).await;
        assert_eq!(
            status,
            StatusCode::SERVICE_UNAVAILABLE,
            "{method} {uri}：{text}"
        );
        let json: serde_json::Value = serde_json::from_str(&text).unwrap();
        assert_eq!(json["ok"], false);
    }
}

#[tokio::test]
async fn todo_types_新增列出改名排序與刪除() {
    let router = router(test_state_with_store().await);

    let (status, body) = call(router.clone(), get("/api/todo-types")).await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["types"].as_array().unwrap().len(), 0);

    let mut ids = Vec::new();
    for name in ["生活", "工作"] {
        let (status, body) = call(
            router.clone(),
            json_req(
                "POST",
                "/api/todo-types",
                serde_json::json!({ "name": name }),
            ),
        )
        .await;
        assert_eq!(status, StatusCode::CREATED, "實際：{body}");
        let json: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(json["ok"], true);
        ids.push(json["id"].as_i64().unwrap());
    }

    let (_, body) = call(router.clone(), get("/api/todo-types")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let names: Vec<&str> = json["types"]
        .as_array()
        .unwrap()
        .iter()
        .map(|t| t["name"].as_str().unwrap())
        .collect();
    assert_eq!(names, vec!["生活", "工作"]);
    assert_eq!(json["types"][0]["id"], ids[0]);
    assert!(json["types"][0]["sort_order"].is_i64());
    assert_eq!(json["types"][0]["todo_count"], 0);

    let (status, body) = call(
        router.clone(),
        json_req(
            "PATCH",
            &format!("/api/todo-types/{}", ids[1]),
            serde_json::json!({ "name": "公事", "sort_order": -1 }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let (_, body) = call(router.clone(), get("/api/todo-types")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["types"][0]["id"], ids[1]);
    assert_eq!(json["types"][0]["name"], "公事");
    assert_eq!(json["types"][1]["name"], "生活");

    let (status, body) = call(
        router.clone(),
        Request::builder()
            .method("DELETE")
            .uri(format!("/api/todo-types/{}", ids[0]))
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], true);
    assert_eq!(json["cleared"], 0);
    let (_, body) = call(router, get("/api/todo-types")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["types"].as_array().unwrap().len(), 1);
}

#[tokio::test]
async fn todo_types_名稱驗證失敗回400且重複不新增() {
    let router = router(test_state_with_store().await);
    let post = |name: String| {
        json_req(
            "POST",
            "/api/todo-types",
            serde_json::json!({ "name": name }),
        )
    };

    let (status, _) = call(router.clone(), post("工作".into())).await;
    assert_eq!(status, StatusCode::CREATED);
    for bad in [
        "   ".to_string(),
        "字".repeat(21),
        " 工作 ".to_string(),
        "工作".to_string(),
    ] {
        let (status, body) = call(router.clone(), post(bad.clone())).await;
        assert_eq!(status, StatusCode::BAD_REQUEST, "{bad:?}：{body}");
        let json: serde_json::Value = serde_json::from_str(&body).unwrap();
        assert_eq!(json["ok"], false);
        assert!(
            json["error"].as_str().is_some_and(|e| !e.is_empty()),
            "{body}"
        );
    }
    let (_, body) = call(router.clone(), get("/api/todo-types")).await;
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["types"].as_array().unwrap().len(), 1);

    let (status, _) = call(router.clone(), post("字".repeat(20))).await;
    assert_eq!(status, StatusCode::CREATED);
    let (status, _) = call(
        router,
        json_req(
            "PATCH",
            "/api/todo-types/1",
            serde_json::json!({ "name": "字".repeat(21) }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
}

#[tokio::test]
async fn todo_types_未知_id_回404() {
    let router = router(test_state_with_store().await);
    let (status, body) = call(
        router.clone(),
        json_req(
            "PATCH",
            "/api/todo-types/999",
            serde_json::json!({ "name": "x" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "實際：{body}");
    let (status, body) = call(
        router,
        Request::builder()
            .method("DELETE")
            .uri("/api/todo-types/999")
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "實際：{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
}

#[tokio::test]
async fn todo_types_跨源請求被擋() {
    let router = router(test_state_with_store().await);
    let request = Request::builder()
        .method("POST")
        .uri("/api/todo-types")
        .header("content-type", "application/json")
        .header("host", "127.0.0.1:8765")
        .header("origin", "http://evil.example")
        .body(Body::from(r#"{"name":"工作"}"#))
        .unwrap();
    let (status, _) = call(router, request).await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

mod setup_detect_tests {
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    use axum::Router;
    use axum::body::Body;
    use axum::extract::State;
    use axum::http::{Request, StatusCode};
    use serde_json::{Value, json};

    use super::super::handlers::router_with_telegram_api;
    use super::super::setup_detect::{DetectError, detect_chats, token_format_ok};
    use super::*;

    const TOKEN: &str = "123456789:AAFsecret_token-value_0123456789ab";
    const RUNNING_MESSAGE: &str = "bot 正在執行，偵測只在首次設定時可用";

    struct Plan {
        get_me: (u16, Value),
        get_updates: (u16, Value),
        updates_delay: Duration,
    }

    struct Mock {
        base: reqwest::Url,
        hits: Arc<Mutex<Vec<(String, Value)>>>,
        plan: Arc<Mutex<Plan>>,
    }

    #[derive(Clone)]
    struct Shared {
        hits: Arc<Mutex<Vec<(String, Value)>>>,
        plan: Arc<Mutex<Plan>>,
    }

    async fn mock_handler(
        State(shared): State<Shared>,
        req: Request<Body>,
    ) -> (StatusCode, axum::Json<Value>) {
        let path = req.uri().path().to_string();
        let bytes = axum::body::to_bytes(req.into_body(), usize::MAX)
            .await
            .unwrap();
        let body = serde_json::from_slice(&bytes).unwrap_or(Value::Null);
        shared.hits.lock().unwrap().push((path.clone(), body));
        let (status, payload, delay) = {
            let plan = shared.plan.lock().unwrap();
            if path.ends_with("/getMe") {
                (plan.get_me.0, plan.get_me.1.clone(), Duration::ZERO)
            } else {
                (
                    plan.get_updates.0,
                    plan.get_updates.1.clone(),
                    plan.updates_delay,
                )
            }
        };
        tokio::time::sleep(delay).await;
        (StatusCode::from_u16(status).unwrap(), axum::Json(payload))
    }

    fn message(update_id: i64, chat: Value, from: Value, date: i64) -> Value {
        json!({ "update_id": update_id, "message": { "message_id": update_id, "date": date, "chat": chat, "from": from, "text": "hi" } })
    }

    fn power() -> Value {
        json!({ "id": 10000001, "is_bot": false, "first_name": "Power" })
    }

    fn private_chat() -> Value {
        json!({ "id": 10000001, "type": "private", "first_name": "Power" })
    }

    fn home_group() -> Value {
        json!({ "id": -100200300, "type": "supergroup", "title": "家" })
    }

    fn ok_updates(updates: Vec<Value>) -> (u16, Value) {
        (200, json!({ "ok": true, "result": updates }))
    }

    async fn start_mock(updates: Vec<Value>) -> Mock {
        let hits = Arc::new(Mutex::new(Vec::new()));
        let plan = Arc::new(Mutex::new(Plan {
            get_me: (
                200,
                json!({ "ok": true, "result": { "id": 777, "is_bot": true, "username": "my_bot" } }),
            ),
            get_updates: ok_updates(updates),
            updates_delay: Duration::ZERO,
        }));
        let app = Router::new().fallback(mock_handler).with_state(Shared {
            hits: hits.clone(),
            plan: plan.clone(),
        });
        let listener = tokio::net::TcpListener::bind(("127.0.0.1", 0))
            .await
            .unwrap();
        let addr = listener.local_addr().unwrap();
        tokio::spawn(async move { axum::serve(listener, app).await.unwrap() });
        Mock {
            base: reqwest::Url::parse(&format!("http://{addr}")).unwrap(),
            hits,
            plan,
        }
    }

    fn client() -> reqwest::Client {
        reqwest::Client::builder()
            .no_proxy()
            .timeout(Duration::from_secs(5))
            .build()
            .unwrap()
    }

    fn detect_request(token: &str) -> Request<Body> {
        json_req(
            "POST",
            "/settings/api/setup/detect",
            json!({ "token": token }),
        )
    }

    async fn setup_app(mock: &Mock) -> Router {
        let (store, db_path) = connect_empty().await;
        let state = state_of(
            db_path,
            store.pool().clone(),
            None,
            RuntimeStatus::setup("尚未設定"),
        );
        router_with_telegram_api(state, mock.base.clone())
    }

    #[test]
    fn token_format_accepts_only_id_colon_secret() {
        for ok in [
            TOKEN,
            "123456:AAAAAAAAAAAAAAAAAAAA",
            "9876543210:abc_DEF-ghi0123456789",
        ] {
            assert!(token_format_ok(ok), "{ok}");
        }
        for bad in [
            "",
            "abc",
            "12345:AAAAAAAAAAAAAAAAAAAA",
            "123456:short",
            "123456789:AAAAAAAAAAAAAAAAAAA!",
            "123456789AAAAAAAAAAAAAAAAAAAAAA",
            " 123456789:AAAAAAAAAAAAAAAAAAAA",
            "x123456789:AAAAAAAAAAAAAAAAAAAA",
        ] {
            assert!(!token_format_ok(bad), "{bad:?}");
        }
    }

    #[tokio::test]
    async fn detect_calls_get_me_then_get_updates_without_offset() {
        let mock = start_mock(vec![message(1, private_chat(), power(), 1794114000)]).await;
        detect_chats(&client(), mock.base.clone(), TOKEN)
            .await
            .unwrap();
        let hits = mock.hits.lock().unwrap().clone();
        assert_eq!(hits.len(), 2);
        assert_eq!(hits[0].0, format!("/bot{TOKEN}/getMe"));
        assert_eq!(hits[1].0, format!("/bot{TOKEN}/getUpdates"));
        assert_eq!(
            hits[1].1,
            json!({ "limit": 100, "timeout": 0, "allowed_updates": ["message"] })
        );
        assert!(hits[1].1.get("offset").is_none());
    }

    #[tokio::test]
    async fn detect_dedupes_by_chat_keeps_latest_orders_newest_first_and_drops_channels() {
        let mock = start_mock(vec![
            message(1, private_chat(), power(), 1794114000),
            message(2, home_group(), power(), 1794114060),
            message(3, private_chat(), power(), 1794114120),
            message(
                4,
                json!({ "id": -1009, "type": "channel", "title": "公告" }),
                json!({}),
                1794114180,
            ),
        ])
        .await;
        let result = detect_chats(&client(), mock.base.clone(), TOKEN)
            .await
            .unwrap();
        assert_eq!(result.bot_username, "my_bot");
        let chats: Vec<Value> = result
            .chats
            .iter()
            .map(|c| serde_json::to_value(c).unwrap())
            .collect();
        assert_eq!(
            chats,
            vec![
                json!({ "chat_id": 10000001, "kind": "private", "title": "Power", "from_id": 10000001, "from_name": "Power", "last_at": "2026-11-08T05:02:00Z" }),
                json!({ "chat_id": -100200300, "kind": "supergroup", "title": "家", "from_id": 10000001, "from_name": "Power", "last_at": "2026-11-08T05:01:00Z" }),
            ]
        );
    }

    #[tokio::test]
    async fn detect_names_private_chats_after_the_counterpart() {
        let mock = start_mock(vec![
            message(1, json!({ "id": 11, "type": "private", "first_name": "Ada", "last_name": "Lovelace" }), json!({ "id": 11, "first_name": "Ada", "last_name": "Lovelace" }), 1794114000),
            message(2, json!({ "id": 12, "type": "private", "username": "only_handle" }), json!({ "id": 12, "username": "only_handle" }), 1794114060),
            message(3, json!({ "id": -5, "type": "group", "title": "讀書會" }), json!({ "id": 11, "first_name": "Ada", "last_name": "Lovelace" }), 1794114120),
        ])
        .await;
        let result = detect_chats(&client(), mock.base.clone(), TOKEN)
            .await
            .unwrap();
        let titles: Vec<(i64, &str, &str, &str)> = result
            .chats
            .iter()
            .map(|c| {
                (
                    c.chat_id,
                    c.kind.as_str(),
                    c.title.as_str(),
                    c.from_name.as_str(),
                )
            })
            .collect();
        assert_eq!(
            titles,
            vec![
                (-5, "group", "讀書會", "Ada Lovelace"),
                (12, "private", "only_handle", "only_handle"),
                (11, "private", "Ada Lovelace", "Ada Lovelace")
            ]
        );
    }

    #[tokio::test]
    async fn detect_hides_system_accounts_behind_anonymous_and_channel_senders() {
        let anonymous_bot = json!({ "id": 1087968824, "is_bot": true, "first_name": "Group" });
        let channel_forward = json!({ "id": 777000, "is_bot": false, "first_name": "Telegram" });
        let linked_channel = json!({ "id": -1009, "type": "channel", "title": "公告" });
        let mock = start_mock(vec![
            json!({ "update_id": 1, "message": { "message_id": 1, "date": 1794114000, "chat": home_group(), "from": anonymous_bot, "sender_chat": home_group(), "text": "hi" } }),
            json!({ "update_id": 2, "message": { "message_id": 2, "date": 1794114060, "chat": { "id": -200, "type": "supergroup", "title": "討論區" }, "from": channel_forward, "sender_chat": linked_channel, "is_automatic_forward": true, "text": "post" } }),
            json!({ "update_id": 3, "message": { "message_id": 3, "date": 1794114120, "chat": { "id": -300, "type": "group", "title": "機器人群" }, "from": { "id": 999, "is_bot": true, "first_name": "Helper" }, "text": "beep" } }),
        ])
        .await;
        let result = detect_chats(&client(), mock.base.clone(), TOKEN)
            .await
            .unwrap();
        let senders: Vec<(i64, Option<i64>, &str)> = result
            .chats
            .iter()
            .map(|c| (c.chat_id, c.from_id, c.from_name.as_str()))
            .collect();
        assert_eq!(
            senders,
            vec![(-300, None, ""), (-200, None, ""), (-100200300, None, "")]
        );
        let serialized = serde_json::to_value(&result.chats[0]).unwrap();
        assert_eq!(serialized["from_id"], Value::Null);
    }

    #[tokio::test]
    async fn detect_keeps_the_latest_human_sender_when_a_chat_also_has_anonymous_messages() {
        let anonymous = json!({ "id": 1087968824, "is_bot": true, "first_name": "Group" });
        let mock = start_mock(vec![
            message(1, home_group(), json!({ "id": 55, "is_bot": false, "first_name": "Ada" }), 1794114000),
            message(2, home_group(), power(), 1794114060),
            json!({ "update_id": 3, "message": { "message_id": 3, "date": 1794114120, "chat": home_group(), "from": anonymous, "sender_chat": home_group(), "text": "anon" } }),
        ])
        .await;
        let result = detect_chats(&client(), mock.base.clone(), TOKEN)
            .await
            .unwrap();
        assert_eq!(result.chats.len(), 1);
        let chat = &result.chats[0];
        assert_eq!(
            (chat.from_id, chat.from_name.as_str()),
            (Some(10000001), "Power")
        );
        assert_eq!(
            chat.last_at, "2026-11-08T05:02:00Z",
            "last_at follows the newest message"
        );
    }

    #[tokio::test]
    async fn detect_maps_telegram_failures() {
        let mock = start_mock(vec![]).await;
        assert_eq!(
            detect_chats(&client(), mock.base.clone(), TOKEN)
                .await
                .unwrap()
                .chats,
            vec![],
            "no messages is an empty list"
        );

        mock.plan.lock().unwrap().get_me = (
            401,
            json!({ "ok": false, "error_code": 401, "description": "Unauthorized" }),
        );
        assert_eq!(
            detect_chats(&client(), mock.base.clone(), TOKEN)
                .await
                .unwrap_err(),
            DetectError::InvalidToken
        );

        mock.plan.lock().unwrap().get_me = (
            200,
            json!({ "ok": true, "result": { "id": 1, "is_bot": true, "username": "my_bot" } }),
        );
        mock.plan.lock().unwrap().get_updates = (
            409,
            json!({ "ok": false, "error_code": 409, "description": "Conflict: can't use getUpdates method while webhook is active" }),
        );
        assert_eq!(
            detect_chats(&client(), mock.base.clone(), TOKEN)
                .await
                .unwrap_err(),
            DetectError::Webhook
        );

        mock.plan.lock().unwrap().get_updates = ok_updates(vec![]);
        mock.plan.lock().unwrap().updates_delay = Duration::from_secs(3);
        let quick = reqwest::Client::builder()
            .no_proxy()
            .timeout(Duration::from_millis(200))
            .build()
            .unwrap();
        assert_eq!(
            detect_chats(&quick, mock.base.clone(), TOKEN)
                .await
                .unwrap_err(),
            DetectError::Unreachable
        );

        let closed = {
            let listener = std::net::TcpListener::bind(("127.0.0.1", 0)).unwrap();
            let url =
                reqwest::Url::parse(&format!("http://{}", listener.local_addr().unwrap())).unwrap();
            drop(listener);
            url
        };
        assert_eq!(
            detect_chats(&client(), closed, TOKEN).await.unwrap_err(),
            DetectError::Unreachable
        );
    }

    #[tokio::test]
    async fn endpoint_refuses_when_runtime_is_running_without_calling_telegram() {
        let mock = start_mock(vec![message(1, private_chat(), power(), 1794114000)]).await;
        let state = empty_state().await;
        let (status, body) = call(
            router_with_telegram_api(state, mock.base.clone()),
            detect_request(TOKEN),
        )
        .await;
        assert_eq!(status, StatusCode::CONFLICT);
        assert_eq!(
            serde_json::from_str::<Value>(&body).unwrap(),
            json!({ "ok": false, "error": RUNNING_MESSAGE })
        );
        assert!(
            mock.hits.lock().unwrap().is_empty(),
            "no request reaches Telegram"
        );
        assert!(!body.contains(TOKEN));
    }

    #[tokio::test]
    async fn endpoint_rejects_bad_token_format_without_calling_telegram() {
        let mock = start_mock(vec![]).await;
        let app = setup_app(&mock).await;
        for bad in ["abc", ""] {
            let (status, body) = call(app.clone(), detect_request(bad)).await;
            assert_eq!(status, StatusCode::BAD_REQUEST);
            assert_eq!(
                serde_json::from_str::<Value>(&body).unwrap(),
                json!({ "ok": false, "error": "Bot token 格式不正確" })
            );
        }
        let (status, _) = call(
            app,
            json_req("POST", "/settings/api/setup/detect", json!({})),
        )
        .await;
        assert_eq!(status, StatusCode::BAD_REQUEST);
        assert!(mock.hits.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn endpoint_returns_bot_and_chats() {
        let mock = start_mock(vec![message(1, home_group(), power(), 1794114060)]).await;
        let (status, body) = call(setup_app(&mock).await, detect_request(TOKEN)).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(
            serde_json::from_str::<Value>(&body).unwrap(),
            json!({ "ok": true, "bot": { "username": "my_bot" }, "chats": [
                { "chat_id": -100200300, "kind": "supergroup", "title": "家", "from_id": 10000001, "from_name": "Power", "last_at": "2026-11-08T05:01:00Z" }
            ] })
        );
        assert!(!body.contains(TOKEN));
    }

    #[tokio::test]
    async fn endpoint_maps_errors_and_never_echoes_the_token() {
        let mock = start_mock(vec![]).await;
        let app = setup_app(&mock).await;
        let (status, body) = call(app.clone(), detect_request(TOKEN)).await;
        assert_eq!(
            (status, serde_json::from_str::<Value>(&body).unwrap()),
            (
                StatusCode::OK,
                json!({ "ok": true, "bot": { "username": "my_bot" }, "chats": [] })
            )
        );

        mock.plan.lock().unwrap().get_me = (
            401,
            json!({ "ok": false, "error_code": 401, "description": "Unauthorized" }),
        );
        let (status, body) = call(app.clone(), detect_request(TOKEN)).await;
        assert_eq!(
            (status, serde_json::from_str::<Value>(&body).unwrap()),
            (
                StatusCode::BAD_REQUEST,
                json!({ "ok": false, "error": "Bot token 無效，請到 @BotFather 確認" })
            )
        );
        assert!(!body.contains(TOKEN));

        mock.plan.lock().unwrap().get_me = (
            200,
            json!({ "ok": true, "result": { "username": "my_bot" } }),
        );
        mock.plan.lock().unwrap().get_updates = (
            409,
            json!({ "ok": false, "error_code": 409, "description": "Conflict" }),
        );
        let (status, body) = call(app.clone(), detect_request(TOKEN)).await;
        assert_eq!(
            (status, serde_json::from_str::<Value>(&body).unwrap()),
            (
                StatusCode::BAD_REQUEST,
                json!({ "ok": false, "error": "這個 bot 設定了 webhook，請先移除 webhook 再偵測" })
            )
        );
        assert!(!body.contains(TOKEN));

        mock.plan.lock().unwrap().get_updates = (
            500,
            json!({ "ok": false, "description": format!("boom {TOKEN}") }),
        );
        let (status, body) = call(app, detect_request(TOKEN)).await;
        assert_eq!(
            (status, serde_json::from_str::<Value>(&body).unwrap()),
            (
                StatusCode::BAD_GATEWAY,
                json!({ "ok": false, "error": "連不到 Telegram，請檢查網路後再試" })
            )
        );
        assert!(!body.contains(TOKEN));
    }

    #[tokio::test]
    async fn endpoint_uses_the_stored_token_for_the_mask_placeholder() {
        let mock = start_mock(vec![]).await;
        let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
        config.chat.token = TOKEN.to_string();
        let (store, db_path) = connect_seeded(&config).await;
        let state = state_of(
            db_path,
            store.pool().clone(),
            None,
            RuntimeStatus::setup("設定無法套用"),
        );
        let (status, body) = call(
            router_with_telegram_api(state, mock.base.clone()),
            detect_request(SECRET_MASK),
        )
        .await;
        assert_eq!(status, StatusCode::OK);
        assert!(!body.contains(TOKEN));
        assert_eq!(mock.hits.lock().unwrap()[0].0, format!("/bot{TOKEN}/getMe"));

        let empty = start_mock(vec![]).await;
        let (status, _) = call(setup_app(&empty).await, detect_request(SECRET_MASK)).await;
        assert_eq!(status, StatusCode::BAD_REQUEST);
        assert!(empty.hits.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn endpoint_applies_the_same_origin_check() {
        let mock = start_mock(vec![]).await;
        let req = Request::builder()
            .method("POST")
            .uri("/settings/api/setup/detect")
            .header(header::CONTENT_TYPE, "application/json")
            .header(header::HOST, "127.0.0.1:8765")
            .header(header::ORIGIN, "http://evil.example")
            .body(Body::from(json!({ "token": TOKEN }).to_string()))
            .unwrap();
        let (status, _) = call(setup_app(&mock).await, req).await;
        assert_eq!(status, StatusCode::FORBIDDEN);
        assert!(mock.hits.lock().unwrap().is_empty());
    }
}

fn patch_json(uri: &str, body: serde_json::Value) -> Request<Body> {
    Request::builder()
        .method("PATCH")
        .uri(uri)
        .header(header::HOST, "127.0.0.1")
        .header("content-type", "application/json")
        .body(Body::from(body.to_string()))
        .unwrap()
}

fn connector_status_map() -> serde_json::Value {
    serde_json::json!({
        "open": "未開始",
        "doing": "進行中",
        "done": "已完成",
        "cancelled": null
    })
}

fn connector_payload_with(
    name: &str,
    url: &str,
    token: &str,
    create_tool: &str,
    params: serde_json::Value,
) -> serde_json::Value {
    let mut body = connector_payload(name, url, token, create_tool);
    body["params"] = params;
    body
}

fn connector_payload(name: &str, url: &str, token: &str, create_tool: &str) -> serde_json::Value {
    serde_json::json!({
        "name": name,
        "enabled": true,
        "url": url,
        "token": token,
        "create_tool": create_tool,
        "create_args": {"name": "{{title}}", "status": "{{status}}"},
        "id_path": "id",
        "update_tool": "plain",
        "update_args": {"task_id": "{{external_id}}", "status": "{{status}}"},
        "status_map": connector_status_map(),
    })
}

async fn closed_port_url() -> String {
    let listener = std::net::TcpListener::bind("127.0.0.1:0").unwrap();
    let port = listener.local_addr().unwrap().port();
    drop(listener);
    format!("http://127.0.0.1:{port}/mcp")
}

#[tokio::test]
async fn todo_api_stores_and_merges_params() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todos",
            serde_json::json!({
                "title": "報價",
                "params": {"assignee": "wynne", "project": "TOP"}
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let (status, body) = call(app.clone(), get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let todo = &json["todos"][0];
    assert_eq!(todo["params"]["assignee"], "wynne");
    assert_eq!(todo["params"]["project"], "TOP");
    let id = todo["id"].as_i64().unwrap();
    let (status, body) = call(
        app.clone(),
        patch_json(
            &format!("/api/todos/{id}"),
            serde_json::json!({"title": "報價單"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let (status, body) = call(
        app.clone(),
        patch_json(
            &format!("/api/todos/{id}"),
            serde_json::json!({"params": {"project": ""}}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let (status, body) = call(app, get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["todos"][0]["title"], "報價單");
    assert_eq!(
        json["todos"][0]["params"],
        serde_json::json!({"assignee": "wynne"})
    );
}

#[tokio::test]
async fn todo_api_rejects_long_param_without_writing() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todos",
            serde_json::json!({
                "title": "報價",
                "params": {"note": "字".repeat(501)}
            }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
    let (status, listed) = call(app, get("/api/todos")).await;
    assert_eq!(status, StatusCode::OK, "{listed}");
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert!(json["todos"].as_array().unwrap().is_empty(), "{listed}");
}

#[tokio::test]
async fn suggest_returns_required_param_definition() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(serde_json::json!({
        "create_tool": "create_task",
        "create_args": {"project_id": "{{param.project_id}}"},
        "update_tool": null,
        "update_args": null,
        "id_path": "id",
        "status_map": connector_status_map(),
        "params": [{
            "name": "project_id",
            "label": "專案",
            "description": "",
            "required": true,
            "default": null
        }],
        "notes": "請確認專案",
    })
    .to_string())));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["params"][0]["name"], "project_id");
    assert_eq!(json["params"][0]["required"], true);
    assert!(json["params"][0]["default"].is_null());
    assert!(json.get("needs_input").is_none(), "{body}");
}

#[tokio::test]
async fn suggest_rejects_param_placeholder_without_definition() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(serde_json::json!({
        "create_tool": "create_task",
        "create_args": {"owner": "{{param.owner}}"},
        "update_tool": null,
        "update_args": null,
        "id_path": "id",
        "status_map": connector_status_map(),
        "params": [],
        "notes": "",
    })
    .to_string())));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].as_str().unwrap_or("").contains("param.owner"));
}

#[tokio::test]
async fn todo_type_ai_instruction_round_trip_and_limit() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json("/api/todo-types", serde_json::json!({"name": "工作"})),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let instruction = "專案一律填 MIR；指派人要先問使用者";
    let (status, body) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-types/{id}"),
            serde_json::json!({"ai_instruction": instruction}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let (status, body) = call(app.clone(), get("/api/todo-types")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    let work = json["types"]
        .as_array()
        .unwrap()
        .iter()
        .find(|row| row["name"] == "工作")
        .unwrap();
    assert_eq!(work["ai_instruction"], instruction);
    let (status, body) = call(
        app,
        patch_json(
            &format!("/api/todo-types/{id}"),
            serde_json::json!({"ai_instruction": "字".repeat(1001)}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
}

#[tokio::test]
async fn connector_params_round_trip() {
    let app = router(test_state_with_store().await);
    let params = serde_json::json!([{
        "name": "project",
        "label": "專案",
        "description": "Notion 專案",
        "required": true,
        "default": "MIR"
    }]);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload_with(
                "Notion 工作",
                "https://mcp.example/notion",
                "secret-abcd",
                "create_task",
                params.clone(),
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let (status, body) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["connectors"][0]["params"], params);
}

#[tokio::test]
async fn connector_params_reject_invalid_name() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors",
            connector_payload_with(
                "Notion 工作",
                "https://mcp.example/notion",
                "",
                "create_task",
                serde_json::json!([{
                    "name": "Project-ID",
                    "label": "專案",
                    "description": "",
                    "required": false,
                    "default": null
                }]),
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
}

#[tokio::test]
async fn connector_params_reject_duplicate_names() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors",
            connector_payload_with(
                "Notion 工作",
                "https://mcp.example/notion",
                "",
                "create_task",
                serde_json::json!([
                    {"name":"project","label":"專案","description":"","required":false,"default":null},
                    {"name":"project","label":"另一個","description":"","required":false,"default":null}
                ]),
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
}

#[tokio::test]
async fn connector_params_reject_more_than_ten() {
    let app = router(test_state_with_store().await);
    let params: Vec<_> = (0..11)
        .map(|i| {
            serde_json::json!({
                "name": format!("p{i}"),
                "label": format!("欄{i}"),
                "description": "",
                "required": false,
                "default": null
            })
        })
        .collect();
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors",
            connector_payload_with(
                "Notion 工作",
                "https://mcp.example/notion",
                "",
                "create_task",
                serde_json::Value::Array(params),
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
}

#[tokio::test]
async fn connector_params_patch_without_params_keeps_them() {
    let app = router(test_state_with_store().await);
    let params = serde_json::json!([{
        "name": "project",
        "label": "專案",
        "description": "",
        "required": false,
        "default": null
    }]);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload_with(
                "Notion 工作",
                "https://mcp.example/notion",
                "",
                "create_task",
                params.clone(),
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"name": "Notion 改名"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let (status, body) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["connectors"][0]["params"], params);
    assert_eq!(json["connectors"][0]["name"], "Notion 改名");
}

#[tokio::test]
async fn connector_rejects_undefined_param_placeholder() {
    let app = router(test_state_with_store().await);
    let mut body = connector_payload_with(
        "Notion 工作",
        "https://mcp.example/notion",
        "",
        "create_task",
        serde_json::json!([]),
    );
    body["create_args"] = serde_json::json!({"owner": "{{param.owner}}"});
    let (status, body) = call(app, post_json("/api/todo-connectors", body)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].as_str().unwrap_or("").contains("param.owner"));
}

#[tokio::test]
async fn connector_rejects_removing_a_referenced_param() {
    let app = router(test_state_with_store().await);
    let mut body = connector_payload_with(
        "Notion 工作",
        "https://mcp.example/notion",
        "",
        "create_task",
        serde_json::json!([{
            "name": "project",
            "label": "專案",
            "description": "",
            "required": false,
            "default": "MIR"
        }]),
    );
    body["create_args"] = serde_json::json!({"project": "{{param.project}}"});
    let (status, created) = call(app.clone(), post_json("/api/todo-connectors", body)).await;
    assert_eq!(status, StatusCode::CREATED, "{created}");
    let id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app,
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"params": []}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(
        json["error"]
            .as_str()
            .unwrap_or("")
            .contains("param.project")
    );
}

#[tokio::test]
async fn todo_connectors_token_is_never_returned_and_patch_keeps_it() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("Notion 工作", &fake.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED);
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(app.clone(), get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK);
    assert!(!body.contains("secret-abcd"), "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["connectors"][0]["token_set"], true);
    assert_eq!(json["connectors"][0]["token_hint"], "abcd");

    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"name": "Notion 工作"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, body) = call(
        app.clone(),
        post_json(
            &format!("/api/todo-connectors/{id}/tools"),
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert!(!body.contains("secret-abcd"), "{body}");
    let auths = fake.auths.lock().unwrap().clone();
    assert!(
        auths.iter().any(|header| header == "Bearer secret-abcd"),
        "{auths:?}"
    );
    let tools: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(
        tools["tools"]
            .as_array()
            .unwrap()
            .iter()
            .any(|tool| tool["name"] == "create_task")
    );
}

#[tokio::test]
async fn todo_connector_preview_does_not_contact_the_server() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (_, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("預覽", &fake.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    fake.auths.lock().unwrap().clear();
    fake.bodies.lock().unwrap().clear();
    let (status, body) = call(
        app,
        post_json(
            &format!("/api/todo-connectors/{id}/preview"),
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert!(fake.auths.lock().unwrap().is_empty());
    assert!(fake.bodies.lock().unwrap().is_empty());
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["create_args"]["name"], "範例待辦");
    assert!(!body.contains("secret-abcd"));
}

#[tokio::test]
async fn todo_connector_unreachable_server_is_502() {
    let app = router(test_state_with_store().await);
    let url = closed_port_url().await;
    let (_, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("拒絕", &url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app,
        post_json(
            &format!("/api/todo-connectors/{id}/tools"),
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
    assert!(!body.contains("secret-abcd"), "{body}");
}

#[tokio::test]
async fn probe_tools_without_saved_connector() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/tools",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let tools: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(
        tools["tools"]
            .as_array()
            .unwrap()
            .iter()
            .any(|tool| tool["name"] == "create_task")
    );
    let auths = fake.auths.lock().unwrap().clone();
    assert!(
        auths.iter().any(|header| header == "Bearer secret-abcd"),
        "{auths:?}"
    );
    let (status, listed) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{listed}");
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(json["connectors"].as_array().unwrap().len(), 0);
}

#[tokio::test]
async fn probe_tools_reuses_token_for_same_url() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (_, created) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("沿用", &fake.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    fake.auths.lock().unwrap().clear();
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/tools",
            serde_json::json!({ "url": &fake.url, "id": id }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let auths = fake.auths.lock().unwrap().clone();
    assert!(
        auths.iter().any(|header| header == "Bearer secret-abcd"),
        "{auths:?}"
    );
    assert!(!body.contains("secret-abcd"), "{body}");
}

#[tokio::test]
async fn probe_tools_drops_token_for_changed_url() {
    let saved = crate::todo_sync::fake::start().await;
    let other = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (_, created) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("換址", &saved.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    saved.auths.lock().unwrap().clear();
    other.auths.lock().unwrap().clear();
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/tools",
            serde_json::json!({ "url": &other.url, "id": id }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let auths = other.auths.lock().unwrap().clone();
    assert!(auths.iter().all(|header| header.is_empty()), "{auths:?}");
    assert!(!body.contains("secret-abcd"), "{body}");
    assert!(saved.auths.lock().unwrap().is_empty());
}

#[tokio::test]
async fn probe_tools_rejects_bad_url() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/tools",
            serde_json::json!({ "url": "ftp://mcp.example/notion", "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string());
    assert!(!body.contains("secret-abcd"), "{body}");
    let (status, listed) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{listed}");
    let listed: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(listed["connectors"].as_array().unwrap().len(), 0);
}

#[tokio::test]
async fn probe_tools_unknown_id_is_404() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/tools",
            serde_json::json!({ "url": &fake.url, "id": 999 }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["error"],
        "找不到該連接器"
    );
    assert!(fake.auths.lock().unwrap().is_empty());
}

struct ScriptedSuggester {
    result: Mutex<Result<String, String>>,
    prompts: Mutex<Vec<String>>,
    hang: bool,
    entered: AtomicBool,
}

impl ScriptedSuggester {
    fn returning(result: Result<String, String>) -> Self {
        Self {
            result: Mutex::new(result),
            prompts: Mutex::new(Vec::new()),
            hang: false,
            entered: AtomicBool::new(false),
        }
    }

    fn hang() -> Self {
        Self {
            result: Mutex::new(Err("不該回傳".into())),
            prompts: Mutex::new(Vec::new()),
            hang: true,
            entered: AtomicBool::new(false),
        }
    }

    async fn wait_entered(&self) {
        while !self.entered.load(Ordering::SeqCst) {
            tokio::task::yield_now().await;
        }
    }
}

#[async_trait]
impl crate::todo_sync::suggest::ConnectorSuggester for ScriptedSuggester {
    async fn suggest(&self, prompt: String) -> Result<String, String> {
        self.prompts.lock().unwrap().push(prompt);
        self.entered.store(true, Ordering::SeqCst);
        if self.hang {
            std::future::pending::<()>().await;
        }
        self.result.lock().unwrap().clone()
    }
}

fn with_suggester(
    mut state: SettingsState,
    suggester: Arc<dyn crate::todo_sync::suggest::ConnectorSuggester>,
) -> SettingsState {
    state.connector_suggester = Some(suggester);
    state
}

fn suggestion_json(create_tool: &str, create_args: serde_json::Value) -> String {
    serde_json::json!({
        "create_tool": create_tool,
        "create_args": create_args,
        "update_tool": "update_task",
        "update_args": {"task_id": "{{external_id}}"},
        "id_path": "id",
        "status_map": connector_status_map(),
        "params": [],
        "notes": "請確認專案",
    })
    .to_string()
}

async fn assert_connectors_empty(app: axum::Router) {
    let (status, listed) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{listed}");
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(json["connectors"].as_array().unwrap().len(), 0);
}

fn no_tool_call(fake: &crate::todo_sync::fake::FakeMcp) {
    let bodies = fake.bodies.lock().unwrap().clone();
    assert!(
        bodies.iter().any(|body| body.contains("tools/list")),
        "{bodies:?}"
    );
    assert!(
        bodies.iter().all(|body| !body.contains("tools/call")),
        "{bodies:?}"
    );
}

#[tokio::test]
async fn suggest_from_tool_list_returns_settings_without_saving() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["create_tool"], "create_task");
    assert_eq!(json["update_tool"], "update_task");
    assert!(!body.contains("secret-abcd"), "{body}");
    assert_connectors_empty(app).await;
}

#[tokio::test]
async fn suggest_unknown_tool_is_rejected() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "delete_everything",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(json["error"].is_string(), "{body}");
    assert!(!body.contains("secret-abcd"), "{body}");
    assert_connectors_empty(app).await;
}

#[tokio::test]
async fn suggest_invalid_template_is_rejected() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{titel}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert!(
        json["error"]
            .as_str()
            .unwrap_or("")
            .contains("未知的佔位符"),
        "{body}"
    );
    assert!(!body.contains("secret-abcd"), "{body}");
    assert_connectors_empty(app).await;
}

#[tokio::test]
async fn suggest_does_not_call_a_tool() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    no_tool_call(&fake);
}

#[tokio::test]
async fn suggest_analysis_times_out() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::hang());
    let app = router(with_suggester(
        test_state_with_store().await,
        suggester.clone(),
    ));
    tokio::time::pause();
    let url = fake.url.clone();
    let pending = tokio::spawn(async move {
        call(
            app,
            post_json(
                "/api/todo-connectors/suggest",
                serde_json::json!({ "url": url, "token": "secret-abcd" }),
            ),
        )
        .await
    });
    tokio::pin!(pending);
    let (status, body) = tokio::select! {
        result = &mut pending => result.unwrap(),
        _ = suggester.wait_entered() => {
            tokio::time::advance(crate::todo_sync::suggest::SUGGEST_TIMEOUT).await;
            pending.await.unwrap()
        }
    };
    assert_eq!(status, StatusCode::GATEWAY_TIMEOUT, "{body}");
    assert!(!body.contains("secret-abcd"), "{body}");
}

#[tokio::test]
async fn suggest_rejects_bad_url() {
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(
        test_state_with_store().await,
        suggester.clone(),
    ));
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": "ftp://mcp.example/notion", "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    assert!(serde_json::from_str::<serde_json::Value>(&body).unwrap()["error"].is_string());
    assert!(!body.contains("secret-abcd"), "{body}");
    assert!(suggester.prompts.lock().unwrap().is_empty());
    assert_connectors_empty(app).await;
}

#[tokio::test]
async fn suggest_unknown_id_is_404() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(
        test_state_with_store().await,
        suggester.clone(),
    ));
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "id": 999 }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::NOT_FOUND, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["error"],
        "找不到該連接器"
    );
    assert!(fake.auths.lock().unwrap().is_empty());
    assert!(suggester.prompts.lock().unwrap().is_empty());
}

#[tokio::test]
async fn suggest_reuses_stored_token() {
    let fake = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (_, created) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("沿用建議", &fake.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    fake.auths.lock().unwrap().clear();
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &fake.url, "id": id }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let auths = fake.auths.lock().unwrap().clone();
    assert!(
        auths.iter().any(|header| header == "Bearer secret-abcd"),
        "{auths:?}"
    );
    assert!(!body.contains("secret-abcd"), "{body}");
}

#[tokio::test]
async fn suggest_drops_token_when_url_changes() {
    let saved = crate::todo_sync::fake::start().await;
    let other = crate::todo_sync::fake::start().await;
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(test_state_with_store().await, suggester));
    let (_, created) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("換址建議", &saved.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    saved.auths.lock().unwrap().clear();
    other.auths.lock().unwrap().clear();
    let (status, body) = call(
        app,
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": &other.url, "id": id }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let auths = other.auths.lock().unwrap().clone();
    assert!(auths.iter().all(|header| header.is_empty()), "{auths:?}");
    assert!(!body.contains("secret-abcd"), "{body}");
    assert!(saved.auths.lock().unwrap().is_empty());
}

#[tokio::test]
async fn suggest_unreachable_server_is_502() {
    let suggester = Arc::new(ScriptedSuggester::returning(Ok(suggestion_json(
        "create_task",
        serde_json::json!({"name": "{{title}}"}),
    ))));
    let app = router(with_suggester(
        test_state_with_store().await,
        suggester.clone(),
    ));
    let url = closed_port_url().await;
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors/suggest",
            serde_json::json!({ "url": url, "token": "secret-abcd" }),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_GATEWAY, "{body}");
    assert!(serde_json::from_str::<serde_json::Value>(&body).unwrap()["error"].is_string());
    assert!(!body.contains("secret-abcd"), "{body}");
    assert!(suggester.prompts.lock().unwrap().is_empty());
    assert_connectors_empty(app).await;
}

#[tokio::test]
async fn todo_sync_interval_bounds_and_type_connector() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(app.clone(), get("/api/todo-sync/settings")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["interval_hours"],
        3
    );
    let (status, _) = call(
        app.clone(),
        patch_json(
            "/api/todo-sync/settings",
            serde_json::json!({"interval_hours": 0}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (status, body) = call(app.clone(), get("/api/todo-sync/settings")).await;
    assert_eq!(status, StatusCode::OK);
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["interval_hours"],
        3
    );

    let (_, created) = call(
        app.clone(),
        post_json("/api/todo-types", serde_json::json!({"name": "工作"})),
    )
    .await;
    let type_id = serde_json::from_str::<serde_json::Value>(&created).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-types/{type_id}"),
            serde_json::json!({"connector_id": 9999}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::BAD_REQUEST);
    let (_, listed) = call(app.clone(), get("/api/todo-types")).await;
    let types: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(types["types"][0]["name"], "工作");
    assert!(types["types"][0]["connector_id"].is_null());

    let (_, connector) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("Notion 工作", "https://example.test/mcp", "", "create_task"),
        ),
    )
    .await;
    let connector_id = serde_json::from_str::<serde_json::Value>(&connector).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-types/{type_id}"),
            serde_json::json!({"connector_id": connector_id}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, listed) = call(app.clone(), get("/api/todo-types")).await;
    let types: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(types["types"][0]["name"], "工作");
    assert_eq!(types["types"][0]["connector_id"], connector_id);

    let (status, _) = call(
        app.clone(),
        patch_json(
            "/api/todo-sync/settings",
            serde_json::json!({"default_connector_id": connector_id, "interval_hours": 3}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, _) = call(
        app.clone(),
        Request::builder()
            .method("DELETE")
            .uri(format!("/api/todo-connectors/{connector_id}"))
            .header(header::HOST, "127.0.0.1")
            .body(Body::empty())
            .unwrap(),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, listed) = call(app.clone(), get("/api/todo-types")).await;
    let types: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert!(types["types"][0]["connector_id"].is_null());
    let (_, settings) = call(app, get("/api/todo-sync/settings")).await;
    assert!(
        serde_json::from_str::<serde_json::Value>(&settings).unwrap()["default_connector_id"]
            .is_null()
    );
}

#[tokio::test]
async fn todo_connector_test_push_reads_id_and_rejects_plain_text() {
    let fake = crate::todo_sync::fake::start().await;
    let app = router(test_state_with_store().await);
    let (_, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload("試推", &fake.url, "secret-abcd", "create_task"),
        ),
    )
    .await;
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();
    let (status, body) = call(
        app.clone(),
        post_json(
            &format!("/api/todo-connectors/{id}/test-push"),
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["external_id"], "ext-9");
    assert_eq!(json["arguments"]["name"], "telebrain 連線測試");
    assert!(!body.contains("secret-abcd"), "{body}");
    assert!(
        fake.bodies
            .lock()
            .unwrap()
            .iter()
            .any(|raw| raw.contains("telebrain 連線測試"))
    );

    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"create_tool": "plain"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (status, body) = call(
        app,
        post_json(
            &format!("/api/todo-connectors/{id}/test-push"),
            serde_json::json!({}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["ok"], false);
    assert!(json["error"].as_str().unwrap().contains("無法讀取外部編號"));
    assert_eq!(json["result"], "已建立任務");
    assert!(!body.contains("secret-abcd"), "{body}");
}

#[tokio::test]
async fn todo_connector_unknown_placeholder_is_400() {
    let app = router(test_state_with_store().await);
    let mut payload = connector_payload("壞範本", "https://example.test/mcp", "", "create_task");
    payload["create_args"] = serde_json::json!({"name": "{{titel}}"});
    let (status, body) = call(app.clone(), post_json("/api/todo-connectors", payload)).await;
    assert_eq!(status, StatusCode::BAD_REQUEST, "{body}");
    assert!(body.contains("titel"), "{body}");
    let (status, body) = call(app, get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    assert_eq!(
        serde_json::from_str::<serde_json::Value>(&body).unwrap()["connectors"]
            .as_array()
            .unwrap()
            .len(),
        0
    );
}

#[tokio::test]
async fn todo_connectors_without_store_are_503() {
    let (status, body) = call(router(empty_state().await), get("/api/todo-connectors")).await;
    assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE, "{body}");
}

fn hosted(method: &str, uri: &str, host: Option<&str>, origin: Option<&str>) -> Request<Body> {
    let mut builder = Request::builder().method(method).uri(uri);
    if let Some(host) = host {
        builder = builder.header(header::HOST, host);
    }
    if let Some(origin) = origin {
        builder = builder.header(header::ORIGIN, origin);
    }
    builder.body(Body::empty()).unwrap()
}

#[tokio::test]
async fn settings_rebinding_host_is_rejected_in_running_and_setup() {
    for mode in [RuntimeStatus::running(), RuntimeStatus::setup("尚未設定")] {
        let (store, db_path) = connect_empty().await;
        let pool = store.pool().clone();
        let state = state_of(db_path, pool, Some(Arc::new(store)), mode);
        let (status, _) = call(
            router(state),
            hosted(
                "GET",
                "/api/todo-connectors",
                Some("evil.example:8766"),
                Some("http://evil.example:8766"),
            ),
        )
        .await;
        assert_eq!(status, StatusCode::FORBIDDEN);
    }
}

#[tokio::test]
async fn settings_loopback_host_is_accepted_and_missing_host_is_rejected() {
    let app = router(test_state_with_store().await);
    for (host, origin) in [
        ("127.0.0.1:8766", "http://127.0.0.1:8766"),
        ("LocalHost:8766", "http://LocalHost:8766"),
        ("[::1]:8766", "http://[::1]:8766"),
        ("127.0.0.1", "http://127.0.0.1"),
    ] {
        let (status, body) = call(
            app.clone(),
            hosted("GET", "/api/todo-connectors", Some(host), Some(origin)),
        )
        .await;
        assert_eq!(status, StatusCode::OK, "{host} {body}");
    }
    let (status, _) = call(app, hosted("GET", "/api/todo-connectors", None, None)).await;
    assert_eq!(status, StatusCode::FORBIDDEN);
}

#[tokio::test]
async fn connector_url_change_without_token_clears_it_and_same_url_keeps_it() {
    let app = router(test_state_with_store().await);
    let (status, body) = call(
        app.clone(),
        post_json(
            "/api/todo-connectors",
            connector_payload(
                "客戶",
                "https://a.example/mcp",
                "secret-abcd",
                "create_task",
            ),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::CREATED, "{body}");
    let id = serde_json::from_str::<serde_json::Value>(&body).unwrap()["id"]
        .as_i64()
        .unwrap();

    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"name": "客戶同步"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, listed) = call(app.clone(), get("/api/todo-connectors")).await;
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(json["connectors"][0]["token_set"], true);
    assert!(!listed.contains("secret-abcd"));

    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"url": "https://b.example/mcp"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, listed) = call(app.clone(), get("/api/todo-connectors")).await;
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(json["connectors"][0]["url"], "https://b.example/mcp");
    assert_eq!(json["connectors"][0]["token_set"], false);
    assert!(!listed.contains("secret-abcd"));

    let (status, _) = call(
        app.clone(),
        patch_json(
            &format!("/api/todo-connectors/{id}"),
            serde_json::json!({"url": "https://c.example/mcp", "token": "next-wxyz"}),
        ),
    )
    .await;
    assert_eq!(status, StatusCode::OK);
    let (_, listed) = call(app, get("/api/todo-connectors")).await;
    let json: serde_json::Value = serde_json::from_str(&listed).unwrap();
    assert_eq!(json["connectors"][0]["url"], "https://c.example/mcp");
    assert_eq!(json["connectors"][0]["token_set"], true);
    assert_eq!(json["connectors"][0]["token_hint"], "wxyz");
    assert!(!listed.contains("next-wxyz"));
}

#[tokio::test]
async fn todo_sync_manual_run_while_running_returns_409() {
    let state = test_state_with_store().await;
    let control = state.store.as_ref().unwrap().sync();
    assert!(control.try_begin());
    let (status, _) = call(
        router(state),
        post_json("/api/todo-sync/run", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::CONFLICT);
    control.end();
}

#[tokio::test]
async fn todo_sync_manual_run_returns_202() {
    let state = test_state_with_store().await;
    let control = state.store.as_ref().unwrap().sync();
    let (status, _) = call(
        router(state),
        post_json("/api/todo-sync/run", serde_json::json!({})),
    )
    .await;
    assert_eq!(status, StatusCode::ACCEPTED);
    let finished = tokio::time::timeout(std::time::Duration::from_secs(2), async {
        while control.is_running() {
            tokio::time::sleep(std::time::Duration::from_millis(20)).await;
        }
    })
    .await;
    assert!(finished.is_ok(), "立即同步應結束");
}

#[tokio::test]
async fn todo_sync_status_after_partial_failure() {
    let fake = crate::todo_sync::fake::start().await;
    let mut config = parse_and_validate(MINIMAL_VALID).unwrap();
    config.scheduler.timezone = "Asia/Taipei".into();
    let state = seeded_state_with_store(&config).await;
    let pool = state.store.as_ref().unwrap().pool().clone();
    let ud = crate::db::userdata::UserDataStore::new(pool.clone());
    let connector = ud
        .insert_connector(&crate::db::todo_sync::ConnectorWrite {
            name: "A".to_string(),
            enabled: true,
            url: fake.url.clone(),
            token: "tok".to_string(),
            create_tool: "create_task".to_string(),
            create_args: serde_json::json!({"name": "{{title}}"}),
            id_path: "id".to_string(),
            update_tool: None,
            update_args: None,
            status_map: crate::todo_sync::StatusMap {
                open: Some("未開始".to_string()),
                doing: Some("進行中".to_string()),
                done: Some("已完成".to_string()),
                cancelled: None,
            },
            params: Vec::new(),
        })
        .await
        .unwrap();
    let type_id = ud.add_todo_type("工作").await.unwrap();
    ud.update_todo_type(type_id, None, None, Some(Some(connector)))
        .await
        .unwrap();
    for title in ["成功一", "成功二", "這筆失敗"] {
        ud.create_todo(crate::db::userdata::TodoDraft {
            title: title.to_string(),
            type_id: Some(type_id),
            ..crate::db::userdata::TodoDraft::default()
        })
        .await
        .unwrap();
    }
    crate::todo_sync::engine::run_once(&pool, &crate::todo_sync::engine::SyncControl::production())
        .await
        .unwrap();
    sqlx::query(
        "UPDATE todo_sync_runs SET started_at = '2026-11-17 15:20:00', ended_at = '2026-11-17 15:20:00' WHERE connector_id = ?",
    )
    .bind(connector)
    .execute(&pool)
    .await
    .unwrap();
    let (status, body) = call(router(state), get("/api/todo-sync/status")).await;
    assert_eq!(status, StatusCode::OK, "{body}");
    let json: serde_json::Value = serde_json::from_str(&body).unwrap();
    assert_eq!(json["running"], false);
    assert_eq!(json["connectors"][0]["successes"], 2, "{body}");
    assert_eq!(json["connectors"][0]["failures"], 1, "{body}");
    assert_eq!(json["connectors"][0]["pending"], 1, "{body}");
    assert!(
        json["connectors"][0]["last_error"]
            .as_str()
            .unwrap_or("")
            .contains("建立失敗"),
        "{body}"
    );
    assert_eq!(
        json["connectors"][0]["ended_at"], "2026-11-17 23:20",
        "{body}"
    );
    assert!(!body.contains("tok"));
}
