use std::collections::HashMap;
use std::io::{Read, Seek, SeekFrom};
use std::path::{Path, PathBuf};
use std::str::FromStr;
use std::sync::Arc;
use std::sync::atomic::Ordering;

use std::convert::Infallible;
use std::time::Duration;

use axum::extract::{Path as PathParam, Query, Request, State};
use axum::http::{StatusCode, header};
use axum::middleware::{self, Next};
use axum::response::sse::{Event, KeepAlive, Sse};
use axum::response::{IntoResponse, Response};
use axum::routing::{get, patch, post, put};
use axum::{Json, Router};
use futures::stream;
use serde::Deserialize;
use serde_json::{Value, json};
use sqlx::{Row, SqlitePool};
use tokio::sync::broadcast;

use rust_embed::Embed;

use super::state::SettingsState;

#[derive(Embed)]
#[folder = "src/static/"]
pub(crate) struct Assets;
use crate::config::{AgentProfileName, Config, SECRET_MASK, SaveError, port_available};
use crate::db::settings::LoadOutcome;
use crate::db::store::Store;
use crate::db::userdata::{
    MemoryAddError, MemoryUpdateError, ScheduleUpdate, TodoClock, TodoDraft, TodoRow,
    TodoTypeError, TodoUpdate, TodoWriteError, UserDataStore,
};
use crate::projects::{self, ProjectWrite};
use crate::schedule_templates::{self, ScheduleTemplate, TEMPLATES};

/// 紀錄 API 回傳的檔尾上限；截斷可能落在非 UTF-8 邊界，以 lossy 解碼。
const LOG_TAIL_MAX_BYTES: u64 = 64 * 1024;

pub fn router(state: SettingsState) -> Router {
    router_with_telegram_api(
        state,
        reqwest::Url::parse(super::setup_detect::TELEGRAM_API_URL).expect("內建 Telegram API 網址"),
    )
}

/// `api_url` 為首次設定偵測呼叫的 Telegram Bot API 基底網址。
/// 注入網址的入口，僅供 `tests/setup_detect_logs.rs` 使用；正式路徑走 `router`。
pub fn router_with_telegram_api(state: SettingsState, api_url: reqwest::Url) -> Router {
    Router::new()
        .route(
            "/settings/api/setup/detect",
            post(
                move |State(state): State<SettingsState>,
                      body: Result<Json<DetectBody>, axum::extract::rejection::JsonRejection>| {
                    detect_setup_chats(state, api_url.clone(), body)
                },
            ),
        )
        .route("/", get(settings_page))
        .route("/settings", get(settings_page))
        .route("/static/{*path}", get(static_asset))
        .route("/api/status", get(get_status))
        .route("/api/changelog", get(get_changelog))
        .route("/api/brain", get(get_brain))
        .route("/api/events", get(get_events))
        .route("/api/todos", get(list_todos).post(create_todo))
        .route("/api/todos/completed", get(list_completed_todos))
        .route("/api/todos/{id}", patch(update_todo_status))
        .route("/api/calendar", get(get_calendar))
        .route("/api/followups", get(list_followups))
        .route("/api/logs", get(get_logs))
        .route("/api/memories", get(list_memories).post(create_memory))
        .route(
            "/api/memories/{id}",
            put(update_memory).delete(delete_memory),
        )
        .route("/api/projects", get(list_projects).post(create_project))
        .route(
            "/api/projects/{id}",
            put(update_project).delete(delete_project),
        )
        .route(
            "/api/todo-types",
            get(list_todo_types).post(create_todo_type),
        )
        .route(
            "/api/todo-types/{id}",
            patch(update_todo_type).delete(delete_todo_type),
        )
        .route(
            "/api/todo-connectors",
            get(crate::todo_sync::http::list_todo_connectors)
                .post(crate::todo_sync::http::create_todo_connector),
        )
        .route(
            "/api/todo-connectors/tools",
            post(crate::todo_sync::http::probe_connector_tools),
        )
        .route(
            "/api/todo-connectors/suggest",
            post(crate::todo_sync::http::suggest_connector_settings),
        )
        .route(
            "/api/todo-connectors/{id}",
            patch(crate::todo_sync::http::update_todo_connector)
                .delete(crate::todo_sync::http::delete_todo_connector),
        )
        .route(
            "/api/todo-connectors/{id}/tools",
            post(crate::todo_sync::http::list_connector_tools),
        )
        .route(
            "/api/todo-connectors/{id}/preview",
            post(crate::todo_sync::http::preview_connector),
        )
        .route(
            "/api/todo-connectors/{id}/test-push",
            post(crate::todo_sync::http::test_push_connector),
        )
        .route(
            "/api/todo-sync/settings",
            get(crate::todo_sync::http::get_todo_sync_settings)
                .patch(crate::todo_sync::http::patch_todo_sync_settings),
        )
        .route(
            "/api/todo-sync/status",
            get(crate::todo_sync::http::todo_sync_status),
        )
        .route(
            "/api/todo-sync/run",
            post(crate::todo_sync::http::run_todo_sync),
        )
        .route("/api/sessions", get(list_sessions))
        .route("/api/schedules", get(list_schedules).post(create_schedule_handler))
        .route("/api/schedules/preview", post(preview_schedule))
        .route("/api/schedules/draft", post(draft_schedule))
        .route(
            "/api/schedules/{id}",
            get(get_schedule).put(update_schedule).delete(delete_schedule),
        )
        .route("/api/schedules/{id}/pause", post(pause_schedule))
        .route("/api/schedules/{id}/resume", post(resume_schedule))
        .route("/api/schedule-templates", get(list_schedule_templates))
        .route(
            "/api/schedule-templates/{id}/apply",
            post(apply_schedule_template_handler),
        )
        .route("/api/models", get(get_models))
        .route("/api/models/toggle", put(toggle_model))
        .route("/api/inbox", get(get_inbox))
        .route(
            "/api/inbox/candidates/{id}/accept",
            post(accept_inbox_candidate),
        )
        .route(
            "/api/inbox/candidates/{id}/dismiss",
            post(dismiss_inbox_candidate),
        )
        .route(
            "/api/inbox/candidates/{id}/restore",
            post(restore_inbox_candidate),
        )
        .route(
            "/api/inbox/advice/{id}/accept",
            post(accept_inbox_advice),
        )
        .route(
            "/api/inbox/advice/{id}/dismiss",
            post(dismiss_inbox_advice),
        )
        .route(
            "/api/inbox/advice/{id}/restore",
            post(restore_inbox_advice),
        )
        .route(
            "/api/inbox/advice/{id}/thread",
            get(get_inbox_advice_thread),
        )
        .route(
            "/api/inbox/advice/{id}/messages",
            post(send_inbox_advice_message),
        )
        .route(
            "/api/inbox/advice/{id}/proposal/adopt",
            post(adopt_inbox_advice_proposal),
        )
        .route(
            "/api/inbox/advice/{id}/proposal/discard",
            post(discard_inbox_advice_proposal),
        )
        .route("/settings/api/config", get(get_config).put(put_config))
        .route("/settings/api/check-port", post(check_port))
        .route("/settings/api/apply", post(apply))
        .route("/settings/api/user-client/status", get(user_client_status))
        .route("/settings/api/user-client/start", post(user_client_start))
        .route("/settings/api/user-client/code", post(user_client_code))
        .route(
            "/settings/api/user-client/password",
            post(user_client_password),
        )
        .route(
            "/settings/api/inbox/recent-dialogs",
            get(inbox_recent_dialogs),
        )
        .layer(middleware::from_fn(same_origin_guard))
        .with_state(state)
}

/// 設定 API 的請求檢查。Host 必須是 127.0.0.1、localhost 或 [::1]，可帶 port，不分大小寫；缺 Host 拒絕。
/// 帶了 Origin 時，Origin 的 authority 必須與 Host 相同。
pub(crate) async fn same_origin_guard(req: Request, next: Next) -> Response {
    let Some(host) = req
        .headers()
        .get(header::HOST)
        .and_then(|value| value.to_str().ok())
    else {
        return (StatusCode::FORBIDDEN, "loopback host required").into_response();
    };
    if !loopback_host(host) {
        tracing::warn!(%host, "擋下非本機 Host 的設定頁請求");
        return (StatusCode::FORBIDDEN, "loopback host required").into_response();
    }
    if let Some(origin) = req
        .headers()
        .get(header::ORIGIN)
        .and_then(|value| value.to_str().ok())
    {
        let origin_authority = origin
            .strip_prefix("http://")
            .or_else(|| origin.strip_prefix("https://"))
            .unwrap_or(origin);
        if origin_authority != host {
            tracing::warn!(%origin, %host, "擋下跨源的設定頁請求");
            return (StatusCode::FORBIDDEN, "cross-origin request rejected").into_response();
        }
    }
    next.run(req).await
}

fn loopback_host(host: &str) -> bool {
    let Some(name) = host_without_port(host.trim()) else {
        return false;
    };
    name.eq_ignore_ascii_case("127.0.0.1")
        || name.eq_ignore_ascii_case("localhost")
        || name.eq_ignore_ascii_case("[::1]")
}

fn host_without_port(host: &str) -> Option<&str> {
    if host.is_empty() {
        return None;
    }
    if host.starts_with('[') {
        let end = host.find(']')?;
        let name = &host[..=end];
        let after = &host[end + 1..];
        if after.is_empty() {
            return Some(name);
        }
        let port = after.strip_prefix(':')?;
        return port_ok(port).then_some(name);
    }
    match host.rsplit_once(':') {
        Some((name, port)) => port_ok(port).then_some(name),
        None => Some(host),
    }
}

fn port_ok(port: &str) -> bool {
    !port.is_empty() && port.chars().all(|ch| ch.is_ascii_digit())
}

async fn settings_page() -> Response {
    match Assets::get("index.html") {
        Some(file) => (
            StatusCode::OK,
            [
                (header::CONTENT_TYPE, "text/html; charset=utf-8"),
                (header::CACHE_CONTROL, "no-cache"),
            ],
            file.data,
        )
            .into_response(),
        None => (
            StatusCode::INTERNAL_SERVER_ERROR,
            [
                (header::CONTENT_TYPE, "text/plain; charset=utf-8"),
                (header::CACHE_CONTROL, "no-cache"),
            ],
            "index.html not found",
        )
            .into_response(),
    }
}

async fn static_asset(PathParam(path): PathParam<String>) -> Response {
    if path.contains("..") || path.contains('\\') || path.starts_with('/') {
        return (
            StatusCode::NOT_FOUND,
            [(header::CACHE_CONTROL, "no-cache")],
            "not found",
        )
            .into_response();
    }
    match Assets::get(&path) {
        Some(file) => {
            let mime = file.metadata.mimetype();
            (
                StatusCode::OK,
                [
                    (header::CONTENT_TYPE, mime),
                    (header::CACHE_CONTROL, "no-cache"),
                ],
                file.data,
            )
                .into_response()
        }
        None => (
            StatusCode::NOT_FOUND,
            [(header::CACHE_CONTROL, "no-cache")],
            "not found",
        )
            .into_response(),
    }
}

async fn get_status(State(state): State<SettingsState>) -> Json<Value> {
    let snap = state.runtime.lock().unwrap().clone();
    Json(json!({
        "ok": true,
        "mode": snap.mode,
        "reason": snap.reason,
        "version": env!("CARGO_PKG_VERSION"),
        "uptime_seconds": state.started_at.elapsed().as_secs(),
        "settings_pending_apply": state.settings_pending_apply.load(Ordering::SeqCst),
    }))
}

async fn get_changelog() -> Json<crate::changelog::ChangelogResponse> {
    Json(crate::changelog::changelog_payload())
}

/// SSE 訂閱者計數守衛；連線結束時遞減。
struct SseSubscriberGuard(Arc<super::EventHub>);

impl Drop for SseSubscriberGuard {
    fn drop(&mut self) {
        self.0.remove_subscriber();
    }
}

async fn get_events(
    State(state): State<SettingsState>,
) -> Result<Sse<impl futures::Stream<Item = Result<Event, Infallible>> + Send>, StatusCode> {
    if !state.events.try_add_subscriber() {
        return Err(StatusCode::SERVICE_UNAVAILABLE);
    }
    let guard = SseSubscriberGuard(state.events.clone());
    let rx = state.events.subscribe();
    let stream = stream::unfold((true, rx, guard), |(first, mut rx, guard)| async move {
        if first {
            let event = Event::default().event("hello").data("{}");
            return Some((Ok::<_, Infallible>(event), (false, rx, guard)));
        }
        match rx.recv().await {
            Ok(topic) => {
                let event = Event::default().event(topic).data("{}");
                Some((Ok(event), (false, rx, guard)))
            }
            Err(broadcast::error::RecvError::Lagged(_)) => {
                let event = Event::default().event("resync").data("{}");
                Some((Ok(event), (false, rx, guard)))
            }
            Err(broadcast::error::RecvError::Closed) => None,
        }
    });
    Ok(Sse::new(stream).keep_alive(
        KeepAlive::new()
            .interval(Duration::from_secs(25))
            .text("ping"),
    ))
}

async fn get_brain(State(state): State<SettingsState>) -> Response {
    use crate::db::settings::{LoadAgentError, load_enabled_agent};

    let Some(store) = state.store.as_ref() else {
        return Json(json!({"ok": true, "agent": null, "model": null, "source": null}))
            .into_response();
    };
    let result: anyhow::Result<Value> = async {
        let settings = sqlx::query(
            "SELECT chat_group_id, chat_home_thread_id, brain_agent, brain_model FROM app_settings WHERE id = 1",
        ).fetch_optional(&state.settings_pool).await?
            .ok_or_else(|| anyhow::anyhow!("尚未建立設定"))?;
        let chat_id = settings.try_get::<i64, _>("chat_group_id")?.to_string();
        let thread_id = settings.try_get::<Option<i64>, _>("chat_home_thread_id")?.map(|id| id.to_string());
        let configured_agent: String = settings.try_get("brain_agent")?;
        let configured_model: Option<String> = settings.try_get("brain_model")?;
        let session = store.get_session(&chat_id, thread_id.as_deref()).await?;
        let (agent, source) = match session {
            Some(record) => (record.agent, "session"),
            None => (configured_agent.clone(), "config"),
        };
        let model = match load_enabled_agent(store.pool(), &agent).await {
            Ok(row) => row.model,
            Err(LoadAgentError::NotFound(_) | LoadAgentError::Disabled(_)) => {
                if agent == configured_agent { configured_model } else { None }
            }
            Err(error) => return Err(error.into()),
        };
        Ok(json!({"ok": true, "agent": agent, "model": model, "source": source}))
    }.await;
    match result {
        Ok(body) => Json(body).into_response(),
        Err(error) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({"ok": false, "error": error.to_string()})),
        )
            .into_response(),
    }
}

fn logs_dir(db_path: &Path) -> PathBuf {
    db_path
        .parent()
        .unwrap_or_else(|| Path::new("."))
        .join("logs")
}

fn today_log_path(db_path: &Path) -> PathBuf {
    let date = chrono::Local::now().format("%Y-%m-%d");
    logs_dir(db_path).join(format!("telebrain.log.{date}"))
}

fn read_log_tail(path: &Path) -> std::io::Result<String> {
    let mut file = std::fs::File::open(path)?;
    let len = file.metadata()?.len();
    let start = len.saturating_sub(LOG_TAIL_MAX_BYTES);
    file.seek(SeekFrom::Start(start))?;
    let mut buf = Vec::new();
    file.read_to_end(&mut buf)?;
    Ok(String::from_utf8_lossy(&buf).into_owned())
}

async fn get_logs(State(state): State<SettingsState>) -> Json<Value> {
    let dir = logs_dir(state.db_path.as_ref());
    if !dir.is_dir() {
        let notice = if dir.exists() {
            "紀錄讀取失敗"
        } else {
            "目前沒有紀錄檔；前景模式的紀錄會顯示在終端機"
        };
        return Json(json!({
            "ok": true,
            "source": "none",
            "notice": notice,
            "text": "",
        }));
    }
    let path = today_log_path(state.db_path.as_ref());
    match read_log_tail(&path) {
        Ok(text) => Json(json!({
            "ok": true,
            "source": "file",
            "notice": Value::Null,
            "text": text,
        })),
        Err(err) if err.kind() == std::io::ErrorKind::NotFound => Json(json!({
            "ok": true,
            "source": "none",
            "notice": "尚無今日紀錄",
            "text": "",
        })),
        Err(err) => {
            tracing::warn!(error = %err, path = %path.display(), "讀取紀錄檔失敗");
            Json(json!({
                "ok": true,
                "source": "none",
                "notice": "紀錄讀取失敗",
                "text": "",
            }))
        }
    }
}

/// GET 回應頂層唯讀預設；不寫入 `app_settings`。
fn settings_defaults_payload() -> Value {
    json!({
        "brain_briefing": crate::brain::default_brain_briefing_template(),
    })
}

/// GET 目前設定：讀得到且驗證通過則遮罩 secret 後回傳 `source: store`；
/// 尚無設定列或讀不到則回傳 first-run 範本與操作者提示（`ok` 仍為 true，表單可編）。
/// notice 文字不得含 yaml／檔名字樣。
async fn get_config(State(state): State<SettingsState>) -> Json<Value> {
    match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(config)) => {
            let config_json =
                serde_json::to_value(config.masked()).expect("Config 可序列化為 JSON");
            Json(json!({
                "ok": true,
                "source": "store",
                "notice": Value::Null,
                "config": config_json,
                "defaults": settings_defaults_payload(),
                "secret_hints": config.secret_hints(),
            }))
        }
        Ok(LoadOutcome::Empty) => {
            let config = Config::first_run_template();
            let config_json = serde_json::to_value(config.masked()).expect("範本可序列化為 JSON");
            Json(json!({
                "ok": true,
                "source": "template",
                "notice": "尚未建立設定，填好後按儲存即可",
                "config": config_json,
                "defaults": settings_defaults_payload(),
                "secret_hints": config.secret_hints(),
            }))
        }
        Ok(LoadOutcome::Invalid(msg)) => {
            tracing::warn!(error = %msg, "設定讀取失敗，回傳 first-run 範本");
            let config = Config::first_run_template();
            let config_json = serde_json::to_value(config.masked()).expect("範本可序列化為 JSON");
            Json(json!({
                "ok": true,
                "source": "template",
                "notice": "設定讀不到，填好後按儲存會建立新的設定",
                "config": config_json,
                "defaults": settings_defaults_payload(),
                "secret_hints": config.secret_hints(),
            }))
        }
        Err(err) => {
            tracing::error!(%err, "讀取設定資料庫失敗，回傳 first-run 範本");
            let config = Config::first_run_template();
            let config_json = serde_json::to_value(config.masked()).expect("範本可序列化為 JSON");
            Json(json!({
                "ok": true,
                "source": "template",
                "notice": "設定讀不到，填好後按儲存會建立新的設定",
                "config": config_json,
                "defaults": settings_defaults_payload(),
                "secret_hints": config.secret_hints(),
            }))
        }
    }
}

/// PUT 寫回設定：遮罩 secret 對照原設定保留原值，驗證（含 port 可用性）
/// 通過才以一個交易寫入三表；失敗回 400 與逐欄位錯誤，不動原設定。
/// 請求體可含唯讀 `defaults`（會剝除，不持久化）。
async fn put_config(
    State(state): State<SettingsState>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Json(mut raw) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "general", "message": format!("設定內容無法解析：{err}") }] })),
            )
                .into_response();
        }
    };
    if let Some(obj) = raw.as_object_mut() {
        obj.remove("defaults");
    }
    let payload_has_heartbeat = raw.get("heartbeat").is_some();
    let payload_has_advice_enabled = raw
        .get("inbox")
        .and_then(|i| i.get("advice_enabled"))
        .is_some();
    let mut config: Config = match serde_json::from_value(raw) {
        Ok(c) => c,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "general", "message": format!("設定內容無法解析：{err}") }] })),
            )
                .into_response();
        }
    };
    match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(original)) => {
            config.keep_masked_secrets(&original);
            if !payload_has_heartbeat {
                config.heartbeat = original.heartbeat.clone();
            }
            if !payload_has_advice_enabled {
                config.inbox.advice_enabled = original.inbox.advice_enabled;
            }
            // mcp.token 不由設定頁管理：有既有列時一律沿用原值。
            config.mcp.token = original.mcp.token.clone();
        }
        Ok(_) if config.chat.token == SECRET_MASK => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "chat.token", "message": "原設定無法讀取，遮罩的 token 無從保留；請填入完整 token" }] })),
            )
                .into_response();
        }
        Ok(_) => {
            if config.mcp.token == SECRET_MASK {
                config.mcp.token = uuid::Uuid::new_v4().simple().to_string();
            }
        }
        Err(_) if config.chat.token == SECRET_MASK => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "chat.token", "message": "原設定無法讀取，遮罩的 token 無從保留；請填入完整 token" }] })),
            )
                .into_response();
        }
        Err(_) => {
            if config.mcp.token == SECRET_MASK {
                config.mcp.token = uuid::Uuid::new_v4().simple().to_string();
            }
        }
    }
    let bound = state.bound_by_us.as_ref().map(|(h, p)| (h.as_str(), *p));
    match crate::db::settings::save(&state.settings_pool, &config, bound).await {
        Ok(()) => {
            state.settings_pending_apply.store(true, Ordering::SeqCst);
            Json(json!({ "ok": true })).into_response()
        }
        Err(SaveError::Validation(errors)) => {
            (StatusCode::BAD_REQUEST, Json(json!({ "ok": false, "errors": errors }))).into_response()
        }
        Err(err) => {
            (StatusCode::INTERNAL_SERVER_ERROR, Json(json!({ "ok": false, "errors": [{ "field": "general", "message": err.to_string() }] }))).into_response()
        }
    }
}

fn user_client_data_dir(db_path: &Path) -> PathBuf {
    db_path
        .parent()
        .unwrap_or_else(|| Path::new("."))
        .to_path_buf()
}

async fn user_client_status(State(state): State<SettingsState>) -> Json<Value> {
    let session_path =
        crate::inbox::session_file_path(user_client_data_dir(state.db_path.as_ref()));
    let configured = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(c)) => c.inbox.user_client_configured,
        _ => false,
    };
    let connected = configured && crate::inbox::gate::is_grammers_session_file(&session_path);
    let pending_step = {
        let guard = state.pending_user_login.lock().unwrap();
        guard.as_ref().map(|_| "in_progress")
    };
    let health = (state.receive_health_provider)();
    Json(json!({
        "ok": true,
        "connected": connected,
        "user_client_configured": configured,
        "pending": pending_step,
        "receive_active": health["receive_active"],
        "last_update_at": health["last_update_at"],
        "stall_reconnect_count": health["stall_reconnect_count"],
        // 刻意不回傳 session 內容或路徑位元組。
    }))
}

async fn inbox_recent_dialogs(State(state): State<SettingsState>) -> Json<Value> {
    let session_path =
        crate::inbox::session_file_path(user_client_data_dir(state.db_path.as_ref()));
    let configured = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(c)) => c.inbox.user_client_configured,
        _ => false,
    };
    let connected = configured && crate::inbox::gate::is_grammers_session_file(&session_path);
    let dialogs = if connected {
        (state.recent_dialogs_provider)()
    } else {
        Vec::new()
    };
    Json(json!({
        "ok": true,
        "connected": connected,
        "dialogs": dialogs,
    }))
}

#[derive(Debug, Deserialize)]
struct UserClientStartRequest {
    api_id: i32,
    api_hash: String,
    phone: String,
}

async fn user_client_start(
    State(state): State<SettingsState>,
    Json(req): Json<UserClientStartRequest>,
) -> Response {
    let mut api_hash = req.api_hash.trim().to_string();
    if api_hash == SECRET_MASK {
        api_hash = match crate::db::settings::load(&state.settings_pool).await {
            Ok(LoadOutcome::Loaded(c)) => c.inbox.user_client_api_hash.clone(),
            _ => String::new(),
        };
        if api_hash.is_empty() || api_hash == SECRET_MASK {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "api_hash 必填" })),
            )
                .into_response();
        }
    }
    let session_path =
        crate::inbox::session_file_path(user_client_data_dir(state.db_path.as_ref()));
    let mut backend = (state.login_backend_factory)();
    backend.prepare_session_path(session_path);
    if let Err(err) = backend
        .request_code(req.api_id, &api_hash, &req.phone)
        .await
    {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response();
    }
    *state.pending_user_login.lock().unwrap() = Some(crate::settings::PendingUserLogin {
        backend,
        api_id: req.api_id,
        api_hash,
    });
    Json(json!({ "ok": true, "step": "need_code" })).into_response()
}

#[derive(Debug, Deserialize)]
struct UserClientCodeRequest {
    code: String,
}

async fn finish_user_client_authorized(state: &SettingsState) -> Result<(), String> {
    let session_path =
        crate::inbox::session_file_path(user_client_data_dir(state.db_path.as_ref()));
    let pending = {
        let mut guard = state.pending_user_login.lock().unwrap();
        guard.take().ok_or_else(|| "沒有進行中的登入".to_string())?
    };
    if let Err(err) = pending.backend.finalize_session(&session_path).await {
        *state.pending_user_login.lock().unwrap() = Some(pending);
        return Err(err.to_string());
    }

    let mut config = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(c)) => *c,
        Ok(LoadOutcome::Empty) => Config::first_run_template(),
        Ok(LoadOutcome::Invalid(msg)) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            return Err(msg);
        }
        Err(e) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            return Err(e.to_string());
        }
    };
    config.inbox.user_client_configured = true;
    config.inbox.user_client_api_id = Some(pending.api_id);
    config.inbox.user_client_api_hash = pending.api_hash.clone();
    let bound = state.bound_by_us.as_ref().map(|(h, p)| (h.as_str(), *p));
    // first-run 可能尚未通過完整 validate；用 write_unchecked 只更新旗標時
    // 若已有合法列則走 save。
    match crate::db::settings::save(&state.settings_pool, &config, bound).await {
        Ok(()) => {}
        Err(SaveError::Validation(_)) => {
            if let Err(e) =
                crate::db::settings::write_unchecked(&state.settings_pool, &config).await
            {
                *state.pending_user_login.lock().unwrap() = Some(pending);
                return Err(e.to_string());
            }
        }
        Err(e) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            return Err(e.to_string());
        }
    }
    // pending drop：釋放 grammers runner。
    Ok(())
}

async fn user_client_code(
    State(state): State<SettingsState>,
    Json(req): Json<UserClientCodeRequest>,
) -> Response {
    let mut pending = {
        let mut guard = state.pending_user_login.lock().unwrap();
        match guard.take() {
            Some(p) => p,
            None => {
                return (
                    StatusCode::BAD_REQUEST,
                    Json(json!({ "ok": false, "error": "沒有進行中的登入" })),
                )
                    .into_response();
            }
        }
    };
    let result = pending.backend.submit_code(&req.code).await;
    match result {
        Ok(crate::telegram_user::SignInOutcome::PasswordRequired) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            Json(json!({ "ok": true, "step": "need_password" })).into_response()
        }
        Ok(crate::telegram_user::SignInOutcome::Authorized) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            match finish_user_client_authorized(&state).await {
                Ok(()) => Json(json!({ "ok": true, "step": "authorized", "connected": true }))
                    .into_response(),
                Err(err) => (
                    StatusCode::INTERNAL_SERVER_ERROR,
                    Json(json!({ "ok": false, "error": err })),
                )
                    .into_response(),
            }
        }
        Err(err) => {
            *state.pending_user_login.lock().unwrap() = Some(pending);
            (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct UserClientPasswordRequest {
    password: String,
}

async fn user_client_password(
    State(state): State<SettingsState>,
    Json(req): Json<UserClientPasswordRequest>,
) -> Response {
    let mut pending = {
        let mut guard = state.pending_user_login.lock().unwrap();
        match guard.take() {
            Some(p) => p,
            None => {
                return (
                    StatusCode::BAD_REQUEST,
                    Json(json!({ "ok": false, "error": "沒有進行中的登入" })),
                )
                    .into_response();
            }
        }
    };
    if let Err(err) = pending.backend.submit_password(&req.password).await {
        *state.pending_user_login.lock().unwrap() = Some(pending);
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response();
    }
    *state.pending_user_login.lock().unwrap() = Some(pending);
    match finish_user_client_authorized(&state).await {
        Ok(()) => {
            Json(json!({ "ok": true, "step": "authorized", "connected": true })).into_response()
        }
        Err(err) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err })),
        )
            .into_response(),
    }
}

#[derive(Debug, Deserialize)]
struct CheckPortRequest {
    port: u16,
}

/// MCP／設定 listener 固定綁 127.0.0.1，可用性一律以 loopback 為準。
async fn check_port(
    State(state): State<SettingsState>,
    Json(req): Json<CheckPortRequest>,
) -> Json<Value> {
    let exempt = state
        .bound_by_us
        .as_ref()
        .is_some_and(|(_, p)| *p == req.port);
    Json(json!({ "available": exempt || port_available("127.0.0.1", req.port) }))
}

#[derive(Debug, Deserialize)]
struct DetectBody {
    #[serde(default)]
    token: String,
}

fn detect_failure(status: StatusCode, message: &str) -> Response {
    (status, Json(json!({ "ok": false, "error": message }))).into_response()
}

/// 首次設定偵測對話；只在設定模式開放（執行中的 bot 以長輪詢佔用 `getUpdates`）。
async fn detect_setup_chats(
    state: SettingsState,
    api_url: reqwest::Url,
    body: Result<Json<DetectBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    use super::setup_detect::{DetectError, detect_chats, token_format_ok};

    if state.runtime.lock().unwrap().mode == super::state::RuntimeMode::Running {
        return detect_failure(StatusCode::CONFLICT, "bot 正在執行，偵測只在首次設定時可用");
    }
    let mut token = match body {
        Ok(Json(body)) => body.token.trim().to_string(),
        Err(_) => String::new(),
    };
    if token == SECRET_MASK {
        token = match crate::db::settings::load(&state.settings_pool).await {
            Ok(LoadOutcome::Loaded(config)) => config.chat.token,
            _ => String::new(),
        };
    }
    if !token_format_ok(&token) {
        tracing::warn!("偵測對話被拒：token 格式不正確");
        return detect_failure(
            DetectError::InvalidFormat.status(),
            DetectError::InvalidFormat.message(),
        );
    }
    let client = match reqwest::Client::builder()
        .timeout(std::time::Duration::from_secs(10))
        .build()
    {
        Ok(client) => client,
        Err(_) => {
            return detect_failure(
                DetectError::Unreachable.status(),
                DetectError::Unreachable.message(),
            );
        }
    };
    match detect_chats(&client, api_url, &token).await {
        Ok(result) => {
            tracing::info!(chats = result.chats.len(), "偵測對話完成");
            Json(json!({
                "ok": true,
                "bot": { "username": result.bot_username },
                "chats": result.chats,
            }))
            .into_response()
        }
        Err(err) => {
            tracing::warn!(reason = ?err, "偵測對話失敗");
            detect_failure(err.status(), err.message())
        }
    }
}

async fn apply(State(state): State<SettingsState>) -> Json<Value> {
    match (state.apply)().await {
        Ok(()) => Json(json!({ "ok": true })),
        Err(message) => Json(json!({ "ok": false, "error": message })),
    }
}

fn memory_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法管理記憶",
        })),
    )
        .into_response()
}

fn userdata_from(state: &SettingsState) -> Option<UserDataStore> {
    state
        .store
        .as_ref()
        .map(|store| UserDataStore::new(store.pool().clone()))
}

/// `chat_allowed.label`：空字串／NULL 不進 map。
async fn chat_labels_by_id(pool: &SqlitePool) -> sqlx::Result<HashMap<i64, String>> {
    let rows = sqlx::query("SELECT chat_id, label FROM chat_allowed")
        .fetch_all(pool)
        .await?;
    let mut map = HashMap::new();
    for row in rows {
        let chat_id: i64 = row.get("chat_id");
        if let Some(label) = row.get::<Option<String>, _>("label") {
            let trimmed = label.trim();
            if !trimmed.is_empty() {
                map.insert(chat_id, trimmed.to_string());
            }
        }
    }
    Ok(map)
}

async fn list_memories(State(state): State<SettingsState>) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return memory_store_unavailable();
    };
    let labels = match chat_labels_by_id(&state.settings_pool).await {
        Ok(m) => m,
        Err(err) => {
            tracing::error!(%err, "讀取 chat_allowed label 失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出記憶失敗" })),
            )
                .into_response();
        }
    };
    match ud.list_all_memories().await {
        Ok(rows) => {
            let memories: Vec<Value> = rows
                .into_iter()
                .map(|r| {
                    let chat_label = r.chat_id.as_ref().and_then(|cid| {
                        cid.parse::<i64>()
                            .ok()
                            .and_then(|id| labels.get(&id).cloned())
                    });
                    json!({
                        "id": r.id,
                        "content": r.content,
                        "chat_id": r.chat_id,
                        "message_thread_id": r.message_thread_id,
                        "is_global": r.is_global,
                        "chat_label": chat_label,
                    })
                })
                .collect();
            Json(json!({ "ok": true, "memories": memories })).into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出記憶失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出記憶失敗" })),
            )
                .into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct CreateMemoryRequest {
    content: String,
    #[serde(default)]
    chat_id: Option<String>,
    #[serde(default)]
    message_thread_id: Option<String>,
}

async fn create_memory(
    State(state): State<SettingsState>,
    body: Result<Json<CreateMemoryRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return memory_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };
    let chat_id = req.chat_id.as_deref().filter(|s| !s.is_empty());
    let thread_id = req.message_thread_id.as_deref().filter(|s| !s.is_empty());
    match ud.add_memory(&req.content, chat_id, thread_id).await {
        Ok(id) => Json(json!({ "ok": true, "id": id })).into_response(),
        Err(err @ (MemoryAddError::Empty | MemoryAddError::TooLong | MemoryAddError::AtLimit)) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": memory_add_error_message(&err) })),
        )
            .into_response(),
        Err(MemoryAddError::Db(err)) => {
            tracing::error!(%err, "新增記憶失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "新增記憶失敗" })),
            )
                .into_response()
        }
    }
}

fn memory_add_error_message(err: &MemoryAddError) -> &'static str {
    match err {
        MemoryAddError::Empty => "記憶內容不可為空",
        MemoryAddError::TooLong => "記憶內容超過字數上限",
        MemoryAddError::AtLimit => "此範圍記憶筆數已達上限",
        MemoryAddError::Db(_) => "新增記憶失敗",
    }
}

#[derive(Debug, Deserialize)]
struct UpdateMemoryRequest {
    content: String,
}

async fn update_memory(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    body: Result<Json<UpdateMemoryRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return memory_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };
    match ud.update_memory(id, &req.content).await {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(MemoryUpdateError::Empty) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "記憶內容不可為空" })),
        )
            .into_response(),
        Err(MemoryUpdateError::TooLong) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "記憶內容超過字數上限" })),
        )
            .into_response(),
        Err(MemoryUpdateError::NotFound) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到該記憶" })),
        )
            .into_response(),
        Err(MemoryUpdateError::Db(err)) => {
            tracing::error!(%err, "更新記憶失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "更新記憶失敗" })),
            )
                .into_response()
        }
    }
}

async fn delete_memory(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return memory_store_unavailable();
    };
    match ud.remove_memory_by_id(id).await {
        Ok(true) => Json(json!({ "ok": true })).into_response(),
        Ok(false) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到該記憶" })),
        )
            .into_response(),
        Err(err) => {
            tracing::error!(%err, "刪除記憶失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "刪除記憶失敗" })),
            )
                .into_response()
        }
    }
}

fn todo_type_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法管理待辦類型",
        })),
    )
        .into_response()
}

fn todo_type_error_response(err: TodoTypeError, action: &str) -> Response {
    let (status, message) = match err {
        TodoTypeError::Empty => (StatusCode::BAD_REQUEST, "類型名稱不可為空".to_string()),
        TodoTypeError::TooLong => (
            StatusCode::BAD_REQUEST,
            format!(
                "類型名稱不可超過 {} 字",
                crate::db::userdata::TODO_TYPE_NAME_MAX_CHARS
            ),
        ),
        TodoTypeError::InstructionTooLong => (
            StatusCode::BAD_REQUEST,
            format!(
                "給大腦的說明不可超過 {} 字",
                crate::db::userdata::TODO_TYPE_INSTRUCTION_MAX_CHARS
            ),
        ),
        TodoTypeError::Duplicate => (StatusCode::BAD_REQUEST, "已有同名的類型".to_string()),
        TodoTypeError::NotFound => (StatusCode::NOT_FOUND, "找不到該類型".to_string()),
        TodoTypeError::UnknownConnector => (StatusCode::BAD_REQUEST, "找不到該連接器".to_string()),
        TodoTypeError::Db(err) => {
            tracing::error!(%err, "{action}待辦類型失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                format!("{action}待辦類型失敗"),
            )
        }
    };
    (status, Json(json!({ "ok": false, "error": message }))).into_response()
}

fn todo_type_bad_body(err: axum::extract::rejection::JsonRejection) -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
    )
        .into_response()
}

async fn list_todo_types(State(state): State<SettingsState>) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return todo_type_store_unavailable();
    };
    match ud.list_todo_types().await {
        Ok(types) => Json(json!({
            "ok": true,
            "types": types
                .iter()
                .map(|t| json!({
                    "id": t.id,
                    "name": t.name,
                    "sort_order": t.sort_order,
                    "todo_count": t.todo_count,
                    "connector_id": t.connector_id,
                    "ai_instruction": t.ai_instruction,
                }))
                .collect::<Vec<_>>(),
        }))
        .into_response(),
        Err(err) => todo_type_error_response(TodoTypeError::Db(err), "讀取"),
    }
}

#[derive(Debug, Deserialize)]
struct CreateTodoTypeRequest {
    name: String,
}

async fn create_todo_type(
    State(state): State<SettingsState>,
    body: Result<Json<CreateTodoTypeRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return todo_type_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => return todo_type_bad_body(err),
    };
    match ud.add_todo_type(&req.name).await {
        Ok(id) => (StatusCode::CREATED, Json(json!({ "ok": true, "id": id }))).into_response(),
        Err(err) => todo_type_error_response(err, "新增"),
    }
}

#[derive(Debug, Deserialize)]
struct UpdateTodoTypeRequest {
    #[serde(default)]
    name: Option<String>,
    #[serde(default)]
    sort_order: Option<i64>,
    #[serde(default, deserialize_with = "optional_connector_id")]
    connector_id: Option<Option<i64>>,
    #[serde(default)]
    ai_instruction: Option<String>,
}

fn optional_connector_id<'de, D>(deserializer: D) -> Result<Option<Option<i64>>, D::Error>
where
    D: serde::Deserializer<'de>,
{
    // 欄位缺席時 serde 用 default，不會進這裡。null → 清除，數字 → 設定。
    Ok(Some(Option::<i64>::deserialize(deserializer)?))
}

async fn update_todo_type(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    body: Result<Json<UpdateTodoTypeRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return todo_type_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => return todo_type_bad_body(err),
    };
    if let Err(err) = ud
        .update_todo_type(id, req.name.as_deref(), req.sort_order, req.connector_id)
        .await
    {
        return todo_type_error_response(err, "更新");
    }
    if let Some(instruction) = req.ai_instruction.as_deref()
        && let Err(err) = ud.set_todo_type_instruction(id, instruction).await
    {
        return todo_type_error_response(err, "更新");
    }
    Json(json!({ "ok": true })).into_response()
}

async fn delete_todo_type(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(ud) = userdata_from(&state) else {
        return todo_type_store_unavailable();
    };
    match ud.delete_todo_type(id).await {
        Ok(cleared) => Json(json!({ "ok": true, "cleared": cleared })).into_response(),
        Err(err) => todo_type_error_response(err, "刪除"),
    }
}

fn project_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法管理專案",
        })),
    )
        .into_response()
}

fn pool_from(state: &SettingsState) -> Option<sqlx::sqlite::SqlitePool> {
    state.store.as_ref().map(|store| store.pool().clone())
}

#[derive(Debug, Deserialize)]
struct ProjectBody {
    name: String,
    path: String,
    #[serde(default)]
    writable: Option<bool>,
    #[serde(default)]
    enabled: Option<bool>,
    #[serde(default)]
    description: Option<String>,
    #[serde(default)]
    aliases: Option<Vec<String>>,
    #[serde(default)]
    system_prompt: Option<String>,
}

impl ProjectBody {
    fn into_write(self, default_writable: bool, default_enabled: bool) -> ProjectWrite {
        let prompt = self
            .system_prompt
            .map(|s| s.trim().to_string())
            .filter(|s| !s.is_empty());
        ProjectWrite {
            name: self.name,
            path: self.path,
            writable: self.writable.unwrap_or(default_writable),
            enabled: self.enabled.unwrap_or(default_enabled),
            description: self.description.unwrap_or_default(),
            aliases: self.aliases.unwrap_or_default(),
            system_prompt: prompt,
        }
    }
}

fn project_json(row: &projects::ProjectRow) -> Value {
    json!({
        "id": row.id,
        "name": row.name,
        "path": row.path,
        "aliases": row.aliases,
        "writable": row.writable,
        "enabled": row.enabled,
        "description": row.description,
        "system_prompt": row.system_prompt,
    })
}

fn project_err_response(err: projects::ProjectError) -> Response {
    if err.is_not_found() {
        return (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response();
    }
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": err.to_string() })),
    )
        .into_response()
}

async fn list_projects(State(state): State<SettingsState>) -> Response {
    let Some(pool) = pool_from(&state) else {
        return project_store_unavailable();
    };
    match projects::list_all(&pool).await {
        Ok(rows) => {
            let list: Vec<Value> = rows.iter().map(project_json).collect();
            Json(json!({ "ok": true, "projects": list })).into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出專案失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出專案失敗" })),
            )
                .into_response()
        }
    }
}

async fn create_project(
    State(state): State<SettingsState>,
    body: Result<Json<ProjectBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(pool) = pool_from(&state) else {
        return project_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };
    let write = req.into_write(false, true);
    match projects::create(&pool, &write).await {
        Ok(id) => Json(json!({ "ok": true, "id": id })).into_response(),
        Err(err) => project_err_response(err),
    }
}

async fn update_project(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    body: Result<Json<ProjectBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(pool) = pool_from(&state) else {
        return project_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };
    let write = req.into_write(false, true);
    match projects::update(&pool, id, &write).await {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(err) => project_err_response(err),
    }
}

async fn delete_project(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(pool) = pool_from(&state) else {
        return project_store_unavailable();
    };
    match projects::remove_by_id(&pool, id).await {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(err) => project_err_response(err),
    }
}

fn session_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法瀏覽 session",
        })),
    )
        .into_response()
}

async fn list_sessions(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.as_ref() else {
        return session_store_unavailable();
    };
    match store.list_all_sessions().await {
        Ok(rows) => {
            let list: Vec<Value> = rows
                .iter()
                .map(|r| {
                    json!({
                        "chat_id": r.chat_id,
                        "thread_id": r.thread_id,
                        "acp_session_id": r.acp_session_id,
                        "agent": r.agent,
                        "project_name": r.project_name,
                        "summary": r.summary,
                        "updated_at": r.updated_at,
                    })
                })
                .collect();
            Json(json!({ "ok": true, "sessions": list })).into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出 session 失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出 session 失敗" })),
            )
                .into_response()
        }
    }
}

fn schedule_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法瀏覽排程",
        })),
    )
        .into_response()
}

fn todo_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法管理待辦",
        })),
    )
        .into_response()
}

fn followup_store_unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({
            "ok": false,
            "error": "服務未就緒，無法讀取進行中工作",
        })),
    )
        .into_response()
}

const TODO_LIST_LIMIT: i64 = 500;

async fn load_scheduler_timezone(store: &Store) -> Result<String, Response> {
    match crate::db::settings::load(store.pool()).await {
        Ok(LoadOutcome::Loaded(config)) => Ok(config.scheduler.timezone),
        Ok(LoadOutcome::Empty) => Ok("UTC".into()),
        Ok(LoadOutcome::Invalid(msg)) => Err((
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": format!("設定無效：{msg}") })),
        )
            .into_response()),
        Err(err) => {
            tracing::error!(%err, "讀取設定失敗");
            Err((
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取設定失敗" })),
            )
                .into_response())
        }
    }
}

async fn load_inbox_external_destination(store: &Store) -> Result<Option<String>, Response> {
    match crate::db::settings::load(store.pool()).await {
        Ok(LoadOutcome::Loaded(config)) => Ok(
            if config.inbox.todo_destination == crate::config::TodoDestination::McpAgent {
                let name = config.inbox.todo_mcp_name.trim();
                if name.is_empty() {
                    None
                } else {
                    Some(name.to_string())
                }
            } else {
                None
            },
        ),
        Ok(LoadOutcome::Empty | LoadOutcome::Invalid(_)) => Ok(None),
        Err(err) => {
            tracing::error!(%err, "讀取設定失敗");
            Err((
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取設定失敗" })),
            )
                .into_response())
        }
    }
}

fn when_parts(raw: Option<&str>) -> (Option<String>, Option<String>) {
    raw.map(crate::schedules::parse_todo_due_at)
        .unwrap_or((None, None))
}

/// `source` 只存識別 JSON。解析失敗時原樣回傳字串。
fn source_value(source: &Option<String>) -> Value {
    match source
        .as_deref()
        .map(str::trim)
        .filter(|text| !text.is_empty())
    {
        None => Value::Null,
        Some(text) => serde_json::from_str(text).unwrap_or_else(|_| json!(text)),
    }
}

/// completed_at 必須是 UTC 的 `YYYY-MM-DD HH:MM:SS`。回傳 scheduler 時區的本地日期與 `HH:MM`。
fn completed_local(completed_at: &str, tz: chrono_tz::Tz) -> Option<(chrono::NaiveDate, String)> {
    let utc = crate::schedules::parse_sqlite(completed_at.trim()).ok()?;
    let local = utc.with_timezone(&tz);
    Some((local.date_naive(), local.format("%H:%M").to_string()))
}

fn completed_todo_json(row: &TodoRow, date: &str, time: &str) -> Value {
    let mut value = todo_json(row);
    if let Some(obj) = value.as_object_mut() {
        obj.insert("completed_date".into(), json!(date));
        obj.insert("completed_time".into(), json!(time));
    }
    value
}

fn todo_json(row: &TodoRow) -> Value {
    let (due_date, due_time) = when_parts(row.due_at.as_deref());
    let (start_date, start_time) = when_parts(row.start_at.as_deref());
    let title = {
        let title = row.title.trim();
        if title.is_empty() {
            Value::Null
        } else {
            json!(title)
        }
    };
    let type_json = match (row.type_id, row.type_name.as_deref()) {
        (Some(id), Some(name)) => json!({ "id": id, "name": name }),
        _ => Value::Null,
    };
    json!({
        "id": row.id,
        "title": title,
        "content": row.content,
        "status": row.status,
        "due_at": row.due_at,
        "due_date": due_date,
        "due_time": due_time,
        "start_at": row.start_at,
        "start_date": start_date,
        "start_time": start_time,
        "type": type_json,
        "completed_at": row.completed_at,
        "source_type": row.source_type,
        "source": source_value(&row.source),
        "params": todo_params_value(row.params.as_deref()),
    })
}

fn todo_params_value(raw: Option<&str>) -> Value {
    match raw.and_then(|text| serde_json::from_str::<Value>(text).ok()) {
        Some(Value::Object(map)) => Value::Object(map),
        _ => Value::Null,
    }
}

fn todo_write_response(err: TodoWriteError) -> Response {
    match err {
        TodoWriteError::Db(err) => {
            tracing::error!(%err, "寫入待辦失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "寫入待辦失敗" })),
            )
                .into_response()
        }
        TodoWriteError::NotFound => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到待辦" })),
        )
            .into_response(),
        TodoWriteError::BlankTitle => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "標題不能空白" })),
        )
            .into_response(),
        TodoWriteError::TitleTooLong => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "標題不可超過 200 字" })),
        )
            .into_response(),
        TodoWriteError::BadDate => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "日期格式須為 YYYY-MM-DD 或 YYYY-MM-DD HH:MM" })),
        )
            .into_response(),
        TodoWriteError::StartAfterDue => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "開始時間不可晚於期限" })),
        )
            .into_response(),
        TodoWriteError::BadTimezone => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "認不得的時區" })),
        )
            .into_response(),
        TodoWriteError::UnknownType => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "找不到這個類型" })),
        )
            .into_response(),
        TodoWriteError::InvalidStatus => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "status 須為 open、doing、done 或 cancelled" })),
        )
            .into_response(),
    }
}

/// JSON null 仍是有送值，用來和省略欄位分開。
fn deserialize_present<'de, D>(deserializer: D) -> Result<Option<Value>, D::Error>
where
    D: serde::Deserializer<'de>,
{
    Value::deserialize(deserializer).map(Some)
}

fn field_error(message: &'static str) -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": message })),
    )
        .into_response()
}

/// 省略不改；null 清除；字串寫入。
fn clearable_text(value: Option<Value>) -> Result<Option<Option<String>>, &'static str> {
    match value {
        None => Ok(None),
        Some(Value::Null) => Ok(Some(None)),
        Some(Value::String(text)) => Ok(Some(Some(text))),
        Some(_) => Err("欄位須為字串或 null"),
    }
}

/// 省略的 type_id 不改；null 或空字串清除。
fn clearable_type_id(value: Option<Value>) -> Result<Option<Option<i64>>, &'static str> {
    let Some(value) = value else {
        return Ok(None);
    };
    match value {
        Value::Null => Ok(Some(None)),
        Value::String(text) if text.trim().is_empty() => Ok(Some(None)),
        Value::Number(number) => match number.as_i64() {
            Some(id) => Ok(Some(Some(id))),
            None => Err("找不到這個類型"),
        },
        Value::String(text) => match text.trim().parse::<i64>() {
            Ok(id) => Ok(Some(Some(id))),
            Err(_) => Err("找不到這個類型"),
        },
        _ => Err("找不到這個類型"),
    }
}

async fn list_completed_todos(
    State(state): State<SettingsState>,
    Query(query): Query<CalendarQuery>,
) -> Response {
    use chrono::NaiveDate;

    let Some(store) = state.store.as_ref() else {
        return todo_store_unavailable();
    };
    let from = match NaiveDate::parse_from_str(query.from.trim(), "%Y-%m-%d") {
        Ok(d) => d,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "from 須為 YYYY-MM-DD" })),
            )
                .into_response();
        }
    };
    let to = match NaiveDate::parse_from_str(query.to.trim(), "%Y-%m-%d") {
        Ok(d) => d,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "to 須為 YYYY-MM-DD" })),
            )
                .into_response();
        }
    };
    if from > to {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "from 不可晚於 to" })),
        )
            .into_response();
    }
    let span_days = (to - from).num_days() + 1;
    if span_days > 42 {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "日期範圍不可超過 42 天" })),
        )
            .into_response();
    }
    let timezone = match load_scheduler_timezone(store).await {
        Ok(tz) => tz,
        Err(resp) => return resp,
    };
    let tz = match chrono_tz::Tz::from_str(&timezone) {
        Ok(tz) => tz,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("認不得的時區 {timezone:?}") })),
            )
                .into_response();
        }
    };
    let ud = UserDataStore::new(store.pool().clone());
    let rows = match ud.list_done_todos_with_completed_at().await {
        Ok(rows) => rows,
        Err(err) => {
            tracing::error!(%err, "列出已完成待辦失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出已完成待辦失敗" })),
            )
                .into_response();
        }
    };
    let mut todos = Vec::new();
    for row in rows {
        let Some(raw) = row.completed_at.as_deref() else {
            continue;
        };
        let Some((date, time)) = completed_local(raw, tz) else {
            continue;
        };
        if date < from || date > to {
            continue;
        }
        todos.push(completed_todo_json(
            &row,
            &date.format("%Y-%m-%d").to_string(),
            &time,
        ));
    }
    Json(json!({ "ok": true, "todos": todos })).into_response()
}

async fn list_todos(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.as_ref() else {
        return todo_store_unavailable();
    };
    let timezone = match load_scheduler_timezone(store).await {
        Ok(tz) => tz,
        Err(resp) => return resp,
    };
    let external_destination = match load_inbox_external_destination(store).await {
        Ok(dest) => dest,
        Err(resp) => return resp,
    };
    let today = match crate::schedules::local_today(&timezone, chrono::Utc::now()) {
        Ok(day) => day,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };
    let ud = UserDataStore::new(store.pool().clone());
    match ud.list_active_todos(TODO_LIST_LIMIT + 1).await {
        Ok(rows) => {
            let truncated = rows.len() as i64 > TODO_LIST_LIMIT;
            let todos: Vec<Value> = rows
                .into_iter()
                .take(TODO_LIST_LIMIT as usize)
                .map(|row| todo_json(&row))
                .collect();
            Json(json!({
                "ok": true,
                "today": today,
                "timezone": timezone,
                "external_destination": external_destination,
                "truncated": truncated,
                "todos": todos,
            }))
            .into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出待辦失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出待辦失敗" })),
            )
                .into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct CreateTodoBody {
    #[serde(default)]
    title: Option<String>,
    #[serde(default)]
    content: Option<String>,
    #[serde(default)]
    type_id: Option<i64>,
    #[serde(default)]
    start_at: Option<String>,
    #[serde(default)]
    due_at: Option<String>,
    #[serde(default)]
    params: Option<std::collections::HashMap<String, String>>,
}

async fn create_todo(
    State(state): State<SettingsState>,
    Json(body): Json<CreateTodoBody>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return todo_store_unavailable();
    };
    let content_text = body.content.unwrap_or_default();
    let title_text = body.title.unwrap_or_default();
    // 只送 content 時，content 就是標題，內文留空。
    let (title, content) = if title_text.trim().is_empty() {
        if content_text.trim().is_empty() {
            return todo_write_response(TodoWriteError::BlankTitle);
        }
        (content_text, String::new())
    } else {
        (title_text, content_text)
    };
    let params = match body.params.as_ref() {
        Some(patch) => match crate::db::userdata::merge_todo_params(None, patch) {
            Ok(map) => Some(map),
            Err(message) => return param_limit_error(message),
        },
        None => None,
    };
    let draft = TodoDraft {
        title,
        content,
        type_id: body.type_id,
        start_at: body.start_at,
        due_at: body.due_at,
        source_type: Some("manual".into()),
        source: Some("{}".into()),
    };
    let ud = UserDataStore::new(store.pool().clone());
    match ud.create_todo(draft).await {
        Ok(id) => {
            if let Some(params) = params.as_ref()
                && let Err(err) = ud.replace_todo_params(id, params).await
            {
                return todo_write_response(err);
            }
            (StatusCode::CREATED, Json(json!({ "ok": true, "id": id }))).into_response()
        }
        Err(err) => todo_write_response(err),
    }
}

fn param_limit_error(message: String) -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": message })),
    )
        .into_response()
}

#[derive(Debug, Deserialize)]
struct UpdateTodoBody {
    #[serde(default)]
    status: Option<String>,
    #[serde(default, deserialize_with = "deserialize_present")]
    title: Option<Value>,
    #[serde(default, deserialize_with = "deserialize_present")]
    content: Option<Value>,
    #[serde(default, deserialize_with = "deserialize_present")]
    type_id: Option<Value>,
    #[serde(default, deserialize_with = "deserialize_present")]
    start_at: Option<Value>,
    #[serde(default, deserialize_with = "deserialize_present")]
    due_at: Option<Value>,
    #[serde(default)]
    params: Option<std::collections::HashMap<String, String>>,
}

async fn update_todo_status(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    Json(body): Json<UpdateTodoBody>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return todo_store_unavailable();
    };
    let title = match clearable_text(body.title) {
        Ok(None) => None,
        Ok(Some(value)) if value.as_deref().unwrap_or("").trim().is_empty() => {
            return todo_write_response(TodoWriteError::BlankTitle);
        }
        Ok(Some(value)) => value,
        Err(message) => return field_error(message),
    };
    let content = match clearable_text(body.content) {
        Ok(content) => content,
        Err(message) => return field_error(message),
    };
    let type_id = match clearable_type_id(body.type_id) {
        Ok(type_id) => type_id,
        Err(message) => return field_error(message),
    };
    let start_at = match clearable_text(body.start_at) {
        Ok(start_at) => start_at,
        Err(message) => return field_error(message),
    };
    let due_at = match clearable_text(body.due_at) {
        Ok(due_at) => due_at,
        Err(message) => return field_error(message),
    };
    let ud = UserDataStore::new(store.pool().clone());
    let merged_params = if let Some(patch) = body.params.as_ref() {
        let current = match ud.get_todo(id).await {
            Ok(Some(row)) => row.params,
            Ok(None) => return todo_write_response(TodoWriteError::NotFound),
            Err(err) => return todo_write_response(TodoWriteError::Db(err)),
        };
        match crate::db::userdata::merge_todo_params(current.as_deref(), patch) {
            Ok(map) => Some(map),
            Err(message) => return param_limit_error(message),
        }
    } else {
        None
    };
    let patch = TodoUpdate {
        title,
        content,
        type_id,
        start_at,
        due_at,
        status: body.status.map(|status| status.trim().to_string()),
    };
    let timezone = match load_scheduler_timezone(store).await {
        Ok(timezone) => timezone,
        Err(resp) => return resp,
    };
    let clock = TodoClock {
        timezone,
        now: chrono::Utc::now(),
    };
    match ud.update_todo(id, patch, &clock).await {
        Ok(()) => {
            if let Some(params) = merged_params.as_ref()
                && let Err(err) = ud.replace_todo_params(id, params).await
            {
                return todo_write_response(err);
            }
            Json(json!({ "ok": true })).into_response()
        }
        Err(err) => todo_write_response(err),
    }
}

#[derive(Debug, Deserialize)]
struct CalendarQuery {
    from: String,
    to: String,
}

async fn get_calendar(
    State(state): State<SettingsState>,
    Query(query): Query<CalendarQuery>,
) -> Response {
    use chrono::NaiveDate;

    let Some(store) = state.store.as_ref() else {
        return todo_store_unavailable();
    };
    let from = match NaiveDate::parse_from_str(query.from.trim(), "%Y-%m-%d") {
        Ok(d) => d,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "from 須為 YYYY-MM-DD" })),
            )
                .into_response();
        }
    };
    let to = match NaiveDate::parse_from_str(query.to.trim(), "%Y-%m-%d") {
        Ok(d) => d,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "to 須為 YYYY-MM-DD" })),
            )
                .into_response();
        }
    };
    if from > to {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "from 不可晚於 to" })),
        )
            .into_response();
    }
    let span_days = (to - from).num_days() + 1;
    if span_days > 42 {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "日期範圍不可超過 42 天" })),
        )
            .into_response();
    }
    let timezone = match load_scheduler_timezone(store).await {
        Ok(tz) => tz,
        Err(resp) => return resp,
    };
    let today = match crate::schedules::local_today(&timezone, chrono::Utc::now()) {
        Ok(day) => day,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };
    let ud = UserDataStore::new(store.pool().clone());
    let mut items: Vec<Value> = Vec::new();
    let from_str = from.format("%Y-%m-%d").to_string();
    let to_str = to.format("%Y-%m-%d").to_string();

    let active_todos = match ud.list_active_todos(TODO_LIST_LIMIT).await {
        Ok(rows) => rows,
        Err(err) => {
            tracing::error!(%err, "列出未完成待辦失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出待辦失敗" })),
            )
                .into_response();
        }
    };
    let done_todos = match ud.list_done_todos_in_range(&from_str, &to_str).await {
        Ok(rows) => rows,
        Err(err) => {
            tracing::error!(%err, "列出已完成待辦失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出待辦失敗" })),
            )
                .into_response();
        }
    };

    for row in active_todos.into_iter().chain(done_todos) {
        let Some(due_at) = row.due_at.as_deref() else {
            continue;
        };
        let (Some(due_date), due_time) = crate::schedules::parse_todo_due_at(due_at) else {
            continue;
        };
        let Ok(date) = NaiveDate::parse_from_str(&due_date, "%Y-%m-%d") else {
            continue;
        };
        if date < from || date > to {
            continue;
        }
        let mut item = todo_json(&row);
        item["kind"] = json!("todo");
        item["title"] = json!(row.display_title());
        item["date"] = json!(due_date);
        item["time"] = due_time.map(Value::String).unwrap_or(Value::Null);
        items.push(item);
    }

    let mut skipped_schedules = 0u32;
    match store.list_all_schedules().await {
        Ok(rows) => {
            let now = chrono::Utc::now();
            for row in rows
                .into_iter()
                .filter(|r| r.status == "active" && r.paused_at.is_none())
            {
                match crate::schedules::expand_schedule_occurrences(
                    row.is_recurring,
                    &row.cron,
                    &timezone,
                    from,
                    to,
                    now,
                ) {
                    Ok(occurrences) => {
                        for (date, time) in occurrences {
                            items.push(json!({
                                "kind": "schedule",
                                "id": row.id,
                                "title": row.title,
                                "date": date.format("%Y-%m-%d").to_string(),
                                "time": time,
                            }));
                        }
                    }
                    Err(err) => {
                        tracing::warn!(
                            schedule_id = row.id,
                            %err,
                            "月曆略過無法計算的排程"
                        );
                        skipped_schedules += 1;
                    }
                }
            }
        }
        Err(err) => {
            tracing::error!(%err, "列出排程失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出排程失敗" })),
            )
                .into_response();
        }
    }

    items.sort_by(|a, b| {
        let da = a["date"].as_str().unwrap_or("");
        let db = b["date"].as_str().unwrap_or("");
        da.cmp(db)
            .then_with(|| {
                a["time"]
                    .as_str()
                    .unwrap_or("")
                    .cmp(b["time"].as_str().unwrap_or(""))
            })
            .then_with(|| a["id"].as_i64().cmp(&b["id"].as_i64()))
    });

    Json(json!({
        "ok": true,
        "today": today,
        "skipped_schedules": skipped_schedules,
        "items": items,
    }))
    .into_response()
}

async fn list_followups(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.as_ref() else {
        return followup_store_unavailable();
    };
    let timezone = match load_scheduler_timezone(store).await {
        Ok(tz) => tz,
        Err(resp) => return resp,
    };
    let ud = UserDataStore::new(store.pool().clone());
    let tz = match chrono_tz::Tz::from_str(&timezone) {
        Ok(tz) => tz,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("認不得的時區 {timezone:?}") })),
            )
                .into_response();
        }
    };
    match ud.list_followups(200).await {
        Ok(rows) => {
            let followups: Vec<Value> = rows
                .into_iter()
                .filter(|r| r.status == "active")
                .map(|r| {
                    let local = match crate::schedules::parse_sqlite(&r.next_run) {
                        Ok(utc) => utc.with_timezone(&tz).format("%Y-%m-%d %H:%M").to_string(),
                        Err(_) => r.next_run.clone(),
                    };
                    json!({
                        "id": r.id,
                        "title": r.title,
                        "next_run": local,
                        "attempt_count": r.attempt_count,
                    })
                })
                .collect();
            Json(json!({ "ok": true, "followups": followups })).into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出 followups 失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出進行中工作失敗" })),
            )
                .into_response()
        }
    }
}

/// 套用一筆範本：寫入 `kind='agent'` 排程並記錄 `template_id`。
async fn apply_schedule_template(
    store: &Store,
    template: &ScheduleTemplate,
) -> Result<i64, (StatusCode, String)> {
    let config = match crate::db::settings::load(store.pool()).await {
        Ok(LoadOutcome::Loaded(config)) => config,
        Ok(LoadOutcome::Empty) => {
            return Err((StatusCode::BAD_REQUEST, "尚未完成設定，無法套用範本".into()));
        }
        Ok(LoadOutcome::Invalid(msg)) => {
            return Err((StatusCode::BAD_REQUEST, format!("設定無效：{msg}")));
        }
        Err(err) => {
            tracing::error!(%err, "讀取設定失敗");
            return Err((StatusCode::INTERNAL_SERVER_ERROR, "讀取設定失敗".into()));
        }
    };

    let existing: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM schedules WHERE template_id = ?")
        .bind(template.id)
        .fetch_one(store.pool())
        .await
        .map_err(|err| {
            tracing::error!(%err, "查詢已套用範本失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                "查詢已套用範本失敗".into(),
            )
        })?;
    if existing > 0 {
        return Err((StatusCode::CONFLICT, "這個範本已經套用過了".into()));
    }

    let next_run = match crate::schedules::next_after(
        template.is_recurring,
        template.cron,
        &config.scheduler.timezone,
        chrono::Utc::now(),
    ) {
        Ok(Some(next)) => next,
        Ok(None) => {
            return Err((StatusCode::BAD_REQUEST, "排程時間已經過期，無法套用".into()));
        }
        Err(err) => {
            return Err((StatusCode::BAD_REQUEST, err.to_string()));
        }
    };

    let chat_id = config.chat.group_id.to_string();
    let thread_owned = config.chat.home_thread_id.map(|id| id.to_string());
    let ud = UserDataStore::new(store.pool().clone());
    ud.add_schedule(
        template.title,
        "agent",
        template.prompt,
        template.cron,
        template.is_recurring,
        &next_run,
        &chat_id,
        thread_owned.as_deref(),
        template.sphere,
        None,
        None,
        None,
        Some(template.id),
    )
    .await
    .map_err(|err| {
        tracing::error!(%err, "套用範本寫入排程失敗");
        (StatusCode::INTERNAL_SERVER_ERROR, "套用範本失敗".into())
    })
}

async fn list_schedule_templates(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let applied: std::collections::HashSet<i64> = match store.list_all_schedules().await {
        Ok(rows) => rows.into_iter().filter_map(|r| r.template_id).collect(),
        Err(err) => {
            tracing::error!(%err, "列出排程以推導已套用狀態失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出範本失敗" })),
            )
                .into_response();
        }
    };
    let templates: Vec<Value> = TEMPLATES
        .iter()
        .map(|t| {
            json!({
                "id": t.id,
                "title": t.title,
                "description": t.description,
                "schedule_summary": t.schedule_summary,
                "prompt": t.prompt,
                "sphere": t.sphere,
                "applied": applied.contains(&t.id),
            })
        })
        .collect();
    Json(json!({ "ok": true, "templates": templates })).into_response()
}

async fn apply_schedule_template_handler(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let Some(template) = schedule_templates::find_template(id) else {
        return (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到範本" })),
        )
            .into_response();
    };
    match apply_schedule_template(store, template).await {
        Ok(schedule_id) => Json(json!({ "ok": true, "schedule_id": schedule_id })).into_response(),
        Err((status, error)) => {
            (status, Json(json!({ "ok": false, "error": error }))).into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct SchedulesQuery {
    #[serde(default)]
    status: Option<String>,
}

/// `status` 篩選：`active`＝進行中且未暫停，`paused`＝進行中且已暫停，
/// `failed`＝進行中、未暫停且上次失敗，`done`＝已結束；其他值不符合任何排程。
fn schedule_matches_status(row: &crate::db::store::ScheduleSummary, filter: &str) -> bool {
    let paused = row.paused_at.is_some();
    match filter {
        "active" => row.status == "active" && !paused,
        "paused" => row.status == "active" && paused,
        "failed" => {
            row.status == "active" && !paused && row.last_result.as_deref() == Some("failed")
        }
        "done" => row.status == "done",
        _ => false,
    }
}

async fn list_schedules(
    State(state): State<SettingsState>,
    Query(query): Query<SchedulesQuery>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let status_filter = query
        .status
        .as_deref()
        .filter(|s| !s.is_empty() && *s != "all");
    match store.list_all_schedules().await {
        Ok(rows) => {
            let list: Vec<Value> = rows
                .iter()
                .filter(|r| status_filter.is_none_or(|f| schedule_matches_status(r, f)))
                .map(|r| {
                    json!({
                        "id": r.id,
                        "title": r.title,
                        "kind": r.kind,
                        "cron": r.cron,
                        "is_recurring": r.is_recurring,
                        "next_run": r.next_run,
                        "status": r.status,
                        "chat_id": r.chat_id,
                        "message_thread_id": r.message_thread_id,
                        "sphere": r.sphere,
                        "project_name": r.project_name,
                        "agent_type": r.agent_type,
                        "agent_model": r.agent_model,
                        "template_id": r.template_id,
                        "paused_at": r.paused_at,
                        "last_run_at": r.last_run_at,
                        "last_result": r.last_result,
                        "last_error": r.last_error,
                    })
                })
                .collect();
            Json(json!({ "ok": true, "schedules": list })).into_response()
        }
        Err(err) => {
            tracing::error!(%err, "列出排程失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "列出排程失敗" })),
            )
                .into_response()
        }
    }
}

async fn get_schedule(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    match store.get_schedule(id).await {
        Ok(Some(r)) => Json(json!({
            "ok": true,
            "schedule": {
                "id": r.id,
                "title": r.title,
                "kind": r.kind,
                "prompt": r.prompt,
                "cron": r.cron,
                "is_recurring": r.is_recurring,
                "next_run": r.next_run,
                "status": r.status,
                "chat_id": r.chat_id,
                "message_thread_id": r.message_thread_id,
                "sphere": r.sphere,
                "project_id": r.project_id,
                "agent_type": r.agent_type,
                "agent_model": r.agent_model,
                "paused_at": r.paused_at,
                "last_run_at": r.last_run_at,
                "last_result": r.last_result,
                "last_error": r.last_error,
            },
        }))
        .into_response(),
        Ok(None) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "排程不存在" })),
        )
            .into_response(),
        Err(err) => {
            tracing::error!(%err, "讀取排程失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取排程失敗" })),
            )
                .into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct ScheduleRuleBody {
    cron: String,
    is_recurring: bool,
}

#[derive(Debug, Deserialize)]
struct CreateScheduleBody {
    title: String,
    kind: String,
    prompt: String,
    cron: String,
    is_recurring: bool,
    sphere: String,
    chat_id: String,
    #[serde(default)]
    message_thread_id: Option<String>,
    #[serde(default)]
    agent_type: Option<String>,
    #[serde(default)]
    agent_model: Option<String>,
    #[serde(default)]
    project: Option<String>,
}

#[derive(Debug, Deserialize)]
struct DraftScheduleBody {
    sentence: String,
}

async fn preview_schedule(
    State(state): State<SettingsState>,
    body: Result<Json<ScheduleRuleBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let Json(body) = match body {
        Ok(body) => body,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":"請提供 cron 與 is_recurring"})),
            )
                .into_response();
        }
    };
    let timezone = match load_scheduler_timezone(store).await {
        Ok(value) => value,
        Err(response) => return response,
    };
    match crate::schedules::next_after(body.is_recurring, &body.cron, &timezone, chrono::Utc::now()) {
        Ok(Some(next_run)) => Json(json!({"ok":true,"next_run":next_run})).into_response(),
        Ok(None) => (StatusCode::BAD_REQUEST, Json(json!({"ok":false,"error":format!("{:?} 已經過去了，排這個時間永遠不會觸發。", body.cron)}))).into_response(),
        Err(error) => (StatusCode::BAD_REQUEST, Json(json!({"ok":false,"error":error.to_string()}))).into_response(),
    }
}

async fn create_schedule_handler(
    State(state): State<SettingsState>,
    body: Result<Json<CreateScheduleBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let Json(body) = match body {
        Ok(body) => body,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":"排程資料格式錯誤"})),
            )
                .into_response();
        }
    };
    let config = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(config)) => config,
        Ok(LoadOutcome::Empty) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":"尚未完成設定"})),
            )
                .into_response();
        }
        Ok(LoadOutcome::Invalid(error)) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":format!("設定無效：{error}")})),
            )
                .into_response();
        }
        Err(error) => {
            tracing::error!(%error, "讀取設定失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({"ok":false,"error":"讀取設定失敗"})),
            )
                .into_response();
        }
    };
    if !config
        .chat
        .allowed
        .keys()
        .any(|id| id.to_string() == body.chat_id)
    {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({"ok":false,"error":"chat_id 不在允許清單內"})),
        )
            .into_response();
    }
    let agents: Vec<String> = config
        .enabled_agents()
        .keys()
        .map(|name| name.to_string())
        .collect();
    let data = crate::schedule_create::NewSchedule {
        title: &body.title,
        kind: &body.kind,
        prompt: &body.prompt,
        cron: &body.cron,
        is_recurring: body.is_recurring,
        sphere: &body.sphere,
        chat_id: &body.chat_id,
        message_thread_id: body.message_thread_id.as_deref(),
        project: body.project.as_deref(),
        agent_type: body.agent_type.as_deref(),
        agent_model: body.agent_model.as_deref(),
    };
    let userdata = UserDataStore::new(store.pool().clone());
    let validated = match crate::schedule_create::validate_new_schedule(
        data,
        &userdata,
        &agents,
        &config.scheduler.timezone,
        chrono::Utc::now(),
    )
    .await
    {
        Ok(schedule) => schedule,
        Err(error) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":error})),
            )
                .into_response();
        }
    };
    let id = match crate::schedule_create::create_schedule(&userdata, &validated).await {
        Ok(id) => id,
        Err(error) => {
            tracing::error!(%error, "建立排程失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({"ok":false,"error":error})),
            )
                .into_response();
        }
    };
    match store.get_schedule(id).await {
        Ok(Some(row)) => (StatusCode::CREATED, Json(json!({"ok":true,"schedule":{
            "id":row.id,"title":row.title,"kind":row.kind,"prompt":row.prompt,"cron":row.cron,
            "is_recurring":row.is_recurring,"next_run":row.next_run,"status":row.status,
            "chat_id":row.chat_id,"message_thread_id":row.message_thread_id,"sphere":row.sphere,
            "project_id":row.project_id,"agent_type":row.agent_type,"agent_model":row.agent_model,
            "paused_at":row.paused_at,"last_run_at":row.last_run_at,"last_result":row.last_result,"last_error":row.last_error
        }}))).into_response(),
        Ok(None) => (StatusCode::INTERNAL_SERVER_ERROR, Json(json!({"ok":false,"error":"建立後無法讀取排程"}))).into_response(),
        Err(error) => { tracing::error!(%error, "讀取新排程失敗"); (StatusCode::INTERNAL_SERVER_ERROR, Json(json!({"ok":false,"error":"讀取新排程失敗"}))).into_response() }
    }
}

struct DraftRequestGuard(Arc<std::sync::atomic::AtomicBool>);

impl Drop for DraftRequestGuard {
    fn drop(&mut self) {
        self.0.store(false, Ordering::SeqCst);
    }
}

fn schedule_draft_runtime(
    state: &SettingsState,
) -> (
    Option<Arc<dyn crate::schedule_draft::ScheduleDrafter>>,
    Arc<std::sync::atomic::AtomicBool>,
    std::time::Duration,
) {
    let runtime = state.runtime.lock().unwrap();
    (
        runtime.schedule_drafter.clone(),
        runtime.schedule_draft_running.clone(),
        runtime.schedule_draft_timeout,
    )
}

async fn draft_schedule(
    State(state): State<SettingsState>,
    body: Result<Json<DraftScheduleBody>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let Json(body) = match body {
        Ok(body) => body,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({"ok":false,"error":"請提供 sentence"})),
            )
                .into_response();
        }
    };
    let sentence = body.sentence.trim();
    if sentence.is_empty() {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({"ok":false,"error":"sentence 不能是空的"})),
        )
            .into_response();
    }
    let (drafter, schedule_draft_running, schedule_draft_timeout) = schedule_draft_runtime(&state);
    let Some(drafter) = drafter else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({"ok":false,"error":"大腦整理尚未就緒"})),
        )
            .into_response();
    };
    if schedule_draft_running
        .compare_exchange(false, true, Ordering::SeqCst, Ordering::SeqCst)
        .is_err()
    {
        return (
            StatusCode::CONFLICT,
            Json(json!({"ok":false,"error":"已有一個排程正在整理"})),
        )
            .into_response();
    }
    let _draft_guard = DraftRequestGuard(schedule_draft_running);
    let config = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(config)) => config,
        Ok(LoadOutcome::Empty) => {
            return (
                StatusCode::SERVICE_UNAVAILABLE,
                Json(json!({"ok":false,"error":"大腦整理尚未就緒"})),
            )
                .into_response();
        }
        Ok(LoadOutcome::Invalid(error)) => {
            return (
                StatusCode::SERVICE_UNAVAILABLE,
                Json(json!({"ok":false,"error":error})),
            )
                .into_response();
        }
        Err(error) => {
            tracing::error!(%error, "讀取設定失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({"ok":false,"error":"讀取設定失敗"})),
            )
                .into_response();
        }
    };
    let agents: Vec<String> = config
        .enabled_agents()
        .keys()
        .map(|name| name.to_string())
        .collect();
    let userdata = UserDataStore::new(store.pool().clone());
    let projects = match userdata.list_projects().await {
        Ok(rows) => rows.into_iter().map(|row| row.name).collect(),
        Err(error) => {
            tracing::error!(%error,"讀取專案失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({"ok":false,"error":"讀取專案失敗"})),
            )
                .into_response();
        }
    };
    let allowed_chats = config
        .chat
        .allowed
        .iter()
        .map(|(id, access)| (id.to_string(), access.label.clone().unwrap_or_default()))
        .collect();
    let tz: chrono_tz::Tz = config.scheduler.timezone.parse().unwrap_or(chrono_tz::UTC);
    let context = crate::schedule_draft::DraftContext {
        local_now: chrono::Utc::now()
            .with_timezone(&tz)
            .format("%Y-%m-%d %H:%M")
            .to_string(),
        timezone: config.scheduler.timezone.clone(),
        allowed_chats,
        home_chat_id: config.chat.group_id.to_string(),
        home_thread_id: config.chat.home_thread_id.map(|id| id.to_string()),
        agents: agents.clone(),
        brain_agent: config.brain.agent.clone(),
        projects,
    };
    let draft =
        match tokio::time::timeout(schedule_draft_timeout, drafter.draft(sentence, &context)).await
        {
            Err(_) => {
                return (
                    StatusCode::GATEWAY_TIMEOUT,
                    Json(json!({"ok":false,"error":"大腦整理逾時，請再試一次或換個說法"})),
                )
                    .into_response();
            }
            Ok(Err(crate::schedule_draft::DraftError::Declined(error))) => {
                return (
                    StatusCode::UNPROCESSABLE_ENTITY,
                    Json(json!({"ok":false,"error":format!("大腦沒有整理出可用的排程：{error}")})),
                )
                    .into_response();
            }
            Ok(Err(crate::schedule_draft::DraftError::Failed(error))) => {
                tracing::error!(%error,"大腦排程整理失敗");
                return (
                    StatusCode::BAD_GATEWAY,
                    Json(json!({"ok":false,"error":"大腦執行失敗"})),
                )
                    .into_response();
            }
            Ok(Ok(draft)) => draft,
        };
    if !config
        .chat
        .allowed
        .keys()
        .any(|id| id.to_string() == draft.chat_id)
    {
        return (
            StatusCode::UNPROCESSABLE_ENTITY,
            Json(json!({"ok":false,"error":"大腦沒有整理出可用的排程：chat_id 不在允許清單內"})),
        )
            .into_response();
    }
    let thread = if draft.chat_id == config.chat.group_id.to_string() {
        config.chat.home_thread_id.map(|id| id.to_string())
    } else {
        None
    };
    let agent_type = if draft.kind == "agent" && draft.agent_type.is_none() {
        Some(config.brain.agent.clone())
    } else {
        draft.agent_type.clone()
    };
    let userdata = UserDataStore::new(store.pool().clone());
    let validated = match crate::schedule_create::validate_new_schedule(
        crate::schedule_create::NewSchedule {
            title: &draft.title,
            kind: &draft.kind,
            prompt: &draft.prompt,
            cron: &draft.cron,
            is_recurring: draft.is_recurring,
            sphere: &draft.sphere,
            chat_id: &draft.chat_id,
            message_thread_id: thread.as_deref(),
            project: draft.project.as_deref(),
            agent_type: agent_type.as_deref(),
            agent_model: None,
        },
        &userdata,
        &agents,
        &config.scheduler.timezone,
        chrono::Utc::now(),
    )
    .await
    {
        Ok(value) => value,
        Err(error) => {
            return (
                StatusCode::UNPROCESSABLE_ENTITY,
                Json(json!({"ok":false,"error":format!("大腦沒有整理出可用的排程：{error}")})),
            )
                .into_response();
        }
    };
    Json(json!({"ok":true,"draft":{
        "title":validated.title,"kind":validated.kind,"prompt":validated.prompt,"is_recurring":validated.is_recurring,
        "cron":validated.cron,"sphere":validated.sphere,"chat_id":validated.chat_id,"message_thread_id":validated.message_thread_id,
        "agent_type":validated.agent_type,"project":draft.project,"agent_model":null,"next_run":validated.next_run
    }})).into_response()
}

const SCHEDULE_SPHERES: &[&str] = &["personal", "work"];

#[derive(Debug, Deserialize)]
struct UpdateScheduleAgentFields {
    agent_type: String,
    #[serde(default)]
    agent_model: Option<String>,
    #[serde(default)]
    project_id: Option<i64>,
}

/// `agent` 欄位有帶代表這筆排程 `kind = agent`；省略代表 `kind = static`
/// （static 排程不能設定 agent_type / agent_model / project）。
#[derive(Debug, Deserialize)]
struct UpdateScheduleRequest {
    title: String,
    prompt: String,
    sphere: String,
    chat_id: String,
    #[serde(default)]
    message_thread_id: Option<String>,
    #[serde(default)]
    agent: Option<UpdateScheduleAgentFields>,
    #[serde(default)]
    cron: Option<String>,
    #[serde(default)]
    is_recurring: Option<bool>,
}

async fn update_schedule(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    body: Result<Json<UpdateScheduleRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };

    let title = req.title.trim();
    if title.is_empty() {
        return schedule_bad_request("標題不可為空");
    }
    let prompt = req.prompt.trim();
    if prompt.is_empty() {
        return schedule_bad_request("prompt 不可為空");
    }
    if !SCHEDULE_SPHERES.contains(&req.sphere.as_str()) {
        return schedule_bad_request(&format!("sphere 只能是 {SCHEDULE_SPHERES:?}"));
    }
    let chat_id = req.chat_id.trim();
    if chat_id.is_empty() {
        return schedule_bad_request("chat_id 不可為空");
    }

    let Some(row) = (match store.get_schedule(id).await {
        Ok(Some(row)) => Some(row),
        Ok(None) => return schedule_not_found(),
        Err(err) => {
            tracing::error!(%err, "讀取排程失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取排程失敗" })),
            )
                .into_response();
        }
    }) else {
        return schedule_not_found();
    };

    if row.status != "active" {
        return schedule_bad_request("排程已結束，無法編輯");
    }

    let mut update = ScheduleUpdate {
        title: Some(title.to_string()),
        prompt: Some(prompt.to_string()),
        sphere: Some(req.sphere.clone()),
        chat_id: Some(chat_id.to_string()),
        message_thread_id: Some(
            req.message_thread_id
                .as_deref()
                .map(str::trim)
                .filter(|s| !s.is_empty())
                .map(str::to_string),
        ),
        ..Default::default()
    };

    let (rule_cron, rule_recurring) = match (&req.cron, req.is_recurring) {
        (Some(c), Some(r)) => (Some(c), Some(r)),
        (None, None) => (None, None),
        _ => return schedule_bad_request("請同時提供 cron 與 is_recurring"),
    };
    if let (Some(cron), Some(is_recurring)) = (rule_cron, rule_recurring) {
        let timezone = match load_scheduler_timezone(store).await {
            Ok(value) => value,
            Err(resp) => return resp,
        };
        let (valid_cron, next_run) = match crate::schedule_create::validate_schedule_rule(
            cron,
            is_recurring,
            &timezone,
            chrono::Utc::now(),
        ) {
            Ok(pair) => pair,
            Err(msg) => return schedule_bad_request(&msg),
        };
        update.cron = Some(valid_cron);
        update.is_recurring = Some(is_recurring);
        update.next_run = Some(next_run);
    }

    if let Some(agent) = &req.agent {
        let agent_type = agent.agent_type.trim();
        if agent_type.is_empty() {
            return schedule_bad_request("agent_type 不可為空");
        }
        match crate::db::settings::load(store.pool()).await {
            Ok(LoadOutcome::Loaded(config)) if !config.agents.contains_key(agent_type) => {
                return schedule_bad_request(&format!("沒有 {agent_type:?} 這個 agent"));
            }
            _ => {}
        }
        if let Some(project_id) = agent.project_id {
            match projects::list_all(store.pool()).await {
                Ok(rows) if !rows.iter().any(|p| p.id == project_id) => {
                    return schedule_bad_request("找不到專案");
                }
                Err(err) => {
                    tracing::error!(%err, "驗證專案失敗");
                    return (
                        StatusCode::INTERNAL_SERVER_ERROR,
                        Json(json!({ "ok": false, "error": "驗證專案失敗" })),
                    )
                        .into_response();
                }
                _ => {}
            }
        }
        update.kind = Some("agent".to_string());
        update.agent_type = Some(Some(agent_type.to_string()));
        update.agent_model = Some(
            agent
                .agent_model
                .as_deref()
                .map(str::trim)
                .filter(|s| !s.is_empty())
                .map(str::to_string),
        );
        update.project_id = Some(agent.project_id);
    } else {
        update.kind = Some("static".to_string());
        update.agent_type = Some(None);
        update.agent_model = Some(None);
        update.project_id = Some(None);
    }

    let ud = UserDataStore::new(store.pool().clone());
    match ud.update_schedule(id, &update).await {
        Ok(true) => Json(json!({ "ok": true })).into_response(),
        Ok(false) => schedule_bad_request("沒有帶任何要改的欄位"),
        Err(err) => {
            tracing::error!(%err, "更新排程失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "更新排程失敗" })),
            )
                .into_response()
        }
    }
}

fn schedule_not_found() -> Response {
    (
        StatusCode::NOT_FOUND,
        Json(json!({ "ok": false, "error": "排程不存在" })),
    )
        .into_response()
}

fn schedule_server_error(action: &str, err: sqlx::Error) -> Response {
    tracing::error!(%err, "{action}排程失敗");
    (
        StatusCode::INTERNAL_SERVER_ERROR,
        Json(json!({ "ok": false, "error": format!("{action}排程失敗") })),
    )
        .into_response()
}

async fn pause_schedule(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    use crate::db::userdata::SchedulePause;

    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let ud = UserDataStore::new(store.pool().clone());
    match ud.pause_schedule(id, chrono::Utc::now()).await {
        Ok(SchedulePause::Paused | SchedulePause::AlreadyPaused) => {
            Json(json!({ "ok": true })).into_response()
        }
        Ok(SchedulePause::Done) => schedule_bad_request("排程已結束，無法暫停"),
        Ok(SchedulePause::NotFound) => schedule_not_found(),
        Err(err) => schedule_server_error("暫停", err),
    }
}

async fn resume_schedule(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    use crate::db::userdata::{SCHEDULE_EXPIRED_MESSAGE, ScheduleResume};

    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let timezone = match load_scheduler_timezone(store).await {
        Ok(timezone) => timezone,
        Err(response) => return response,
    };
    let ud = UserDataStore::new(store.pool().clone());
    match ud.resume_schedule(id, &timezone, chrono::Utc::now()).await {
        Ok(ScheduleResume::Resumed(next_run)) => {
            Json(json!({ "ok": true, "next_run": next_run })).into_response()
        }
        Ok(ScheduleResume::NotPaused(next_run)) => {
            Json(json!({ "ok": true, "next_run": next_run })).into_response()
        }
        Ok(ScheduleResume::Expired) => schedule_bad_request(SCHEDULE_EXPIRED_MESSAGE),
        Ok(ScheduleResume::Bad(message)) => schedule_bad_request(&message),
        Ok(ScheduleResume::Done) => schedule_bad_request("排程已結束，無法恢復"),
        Ok(ScheduleResume::NotFound) => schedule_not_found(),
        Err(err) => schedule_server_error("恢復", err),
    }
}

async fn delete_schedule(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return schedule_store_unavailable();
    };
    let ud = UserDataStore::new(store.pool().clone());
    match ud.delete_schedule(id).await {
        Ok(true) => Json(json!({ "ok": true })).into_response(),
        Ok(false) => schedule_not_found(),
        Err(err) => schedule_server_error("刪除", err),
    }
}

fn schedule_bad_request(error: &str) -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": error })),
    )
        .into_response()
}

const KNOWN_PROFILES: &[&str] = &["claude-code", "cursor", "kiro", "codex", "agy"];

fn agent_profile_str(profile: AgentProfileName) -> &'static str {
    match profile {
        AgentProfileName::ClaudeCode => "claude-code",
        AgentProfileName::Cursor => "cursor",
        AgentProfileName::Kiro => "kiro",
        AgentProfileName::Codex => "codex",
        AgentProfileName::Agy => "agy",
    }
}

#[derive(Debug, Deserialize)]
struct ModelsQuery {
    profile: Option<String>,
    #[serde(default)]
    refresh: Option<String>,
}

async fn get_models(
    State(state): State<SettingsState>,
    Query(query): Query<ModelsQuery>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "服務未就緒" })),
        )
            .into_response();
    };

    let Some(profile_name) = query.profile.as_deref().filter(|s| !s.is_empty()) else {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "缺少 profile 參數" })),
        )
            .into_response();
    };

    if !KNOWN_PROFILES.contains(&profile_name) {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": format!("未知的 profile：{profile_name}") })),
        )
            .into_response();
    }

    let mut notice: Option<String> = None;
    let do_refresh = query.refresh.as_deref() == Some("1");

    // CLI-backed profiles: if cache empty or refresh=1, attempt refresh
    if profile_name != "claude-code" {
        let models = store.list_models(profile_name).await.unwrap_or_default();
        if models.is_empty() || do_refresh {
            match crate::agents::profiles::get_profile(profile_name) {
                Ok(profile) => {
                    // 使用者可能把這個 profile 的 command 設定成自訂路徑
                    // （例如 CLI 不在 PATH 上）；沒對到任何 agent 才退回 profile 預設值。
                    let configured_cmd = match crate::db::settings::load(store.pool()).await {
                        Ok(LoadOutcome::Loaded(config)) => config
                            .agents
                            .values()
                            .find(|a| a.enabled && agent_profile_str(a.profile) == profile_name)
                            .map(|a| a.effective_command().to_string()),
                        _ => None,
                    };
                    let default_cmd = configured_cmd.unwrap_or_else(|| {
                        match profile_name {
                            "kiro" => AgentProfileName::Kiro.default_command(),
                            "cursor" => AgentProfileName::Cursor.default_command(),
                            "codex" => AgentProfileName::Codex.default_command(),
                            "agy" => AgentProfileName::Agy.default_command(),
                            _ => profile_name,
                        }
                        .to_string()
                    });
                    match profile.list_models(&default_cmd).await {
                        Ok(entries) => {
                            let pairs: Vec<(String, String)> =
                                entries.into_iter().map(|e| (e.id, e.label)).collect();
                            if let Err(e) = store.refresh_cli_models(profile_name, &pairs).await {
                                tracing::warn!(%e, "寫入 cli 快取失敗");
                                notice = Some("寫入快取失敗".to_string());
                            }
                        }
                        Err(e) => {
                            tracing::debug!(%e, profile = profile_name, "CLI 刷新失敗");
                            notice = Some(format!("CLI 刷新失敗：{e}"));
                        }
                    }
                }
                Err(e) => {
                    notice = Some(format!("profile 錯誤：{e}"));
                }
            }
        }
    }

    match store.list_models(profile_name).await {
        Ok(models) => {
            let list: Vec<Value> = models
                .iter()
                .map(|m| {
                    json!({
                        "id": m.model_id,
                        "label": m.label,
                        "source": m.source,
                        "enabled": m.enabled,
                    })
                })
                .collect();
            Json(json!({
                "ok": true,
                "profile": profile_name,
                "models": list,
                "notice": notice,
            }))
            .into_response()
        }
        Err(err) => {
            tracing::error!(%err, "讀取模型快取失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取模型快取失敗" })),
            )
                .into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct ToggleModelRequest {
    profile: String,
    model_id: String,
    enabled: bool,
}

async fn toggle_model(
    State(state): State<SettingsState>,
    body: Result<Json<ToggleModelRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(store) = state.store.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "服務未就緒" })),
        )
            .into_response();
    };
    let Json(req) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": format!("請求無法解析：{err}") })),
            )
                .into_response();
        }
    };
    if !KNOWN_PROFILES.contains(&req.profile.as_str()) {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": format!("未知的 profile：{}", req.profile) })),
        )
            .into_response();
    }
    if req.model_id.is_empty() {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "model_id 不可為空" })),
        )
            .into_response();
    }
    match store
        .set_model_enabled(&req.profile, &req.model_id, req.enabled)
        .await
    {
        Ok(true) => Json(json!({ "ok": true })).into_response(),
        Ok(false) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到該模型" })),
        )
            .into_response(),
        Err(err) => {
            tracing::error!(%err, "更新模型啟用狀態失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "更新模型啟用狀態失敗" })),
            )
                .into_response()
        }
    }
}

async fn get_inbox(State(state): State<SettingsState>) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::OK,
            Json(json!({ "ok": true, "enabled": false })),
        )
            .into_response();
    };

    let is_running = state
        .runtime
        .lock()
        .map(|r| r.mode == crate::settings::RuntimeMode::Running)
        .unwrap_or(false);

    if !is_running {
        return (
            StatusCode::OK,
            Json(json!({ "ok": true, "enabled": false })),
        )
            .into_response();
    }

    let last_digest_path = actions.inbox_root().join("last_digest_end.utc");
    let last_digest_at = std::fs::read_to_string(&last_digest_path)
        .ok()
        .and_then(|text| crate::schedules::parse_sqlite(text.trim()).ok())
        .map(|dt| dt.format(crate::schedules::SQLITE_FORMAT).to_string());

    let (tz, digest_times) = match crate::db::settings::load(&state.settings_pool).await {
        Ok(LoadOutcome::Loaded(c)) => (c.scheduler.timezone, c.inbox.digest_times),
        _ => ("UTC".to_string(), Vec::new()),
    };
    let now = chrono::Utc::now();
    let next_digest_at = crate::inbox::schedule::next_digest_time(now, &tz, &digest_times)
        .map(|dt| dt.format(crate::schedules::SQLITE_FORMAT).to_string());

    let pending_candidates = crate::inbox::candidate_store::list_pending_candidates(actions.pool())
        .await
        .unwrap_or_default();
    let surfaced = crate::inbox::advice_store::list_surfaced_source_keys(actions.pool())
        .await
        .unwrap_or_default();

    let candidates: Vec<Value> = pending_candidates
        .into_iter()
        .filter(|c| !surfaced.contains(&(c.chat_id, c.thread_key.clone(), c.message_id)))
        .map(|c| {
            let expired = crate::schedules::parse_sqlite(&c.created_at)
                .map(|dt| (now - dt) > chrono::Duration::days(7))
                .unwrap_or(false);
            json!({
                "id": c.id,
                "chat_id": c.chat_id,
                "thread_id": if c.thread_key.is_empty() { Value::Null } else { Value::String(c.thread_key) },
                "message_id": c.message_id,
                "label": c.label,
                "chat_title": c.chat_title,
                "thread_title": c.thread_title,
                "message_date": c.message_date,
                "text": c.text,
                "created_at": c.created_at,
                "expired": expired,
            })
        })
        .collect();

    let active_advice = crate::inbox::advice_store::list_active_advice(actions.pool())
        .await
        .unwrap_or_default();

    let advice: Vec<Value> = active_advice
        .into_iter()
        .map(|b| {
            let expired = b
                .sent_at
                .as_deref()
                .and_then(|s| crate::schedules::parse_sqlite(s).ok())
                .map(|dt| (now - dt) > chrono::Duration::days(7))
                .unwrap_or(false);
            let analysis: Option<crate::inbox::advice::AdviceAnalysisResult> = b
                .result_json
                .as_deref()
                .and_then(|s| serde_json::from_str(s).ok());
            let (summary, facts, questions, next_step, reply_draft) = match analysis {
                Some(res) => (
                    res.summary,
                    res.facts,
                    res.questions,
                    res.next_step,
                    res.reply_draft,
                ),
                None => (String::new(), Vec::new(), Vec::new(), String::new(), None),
            };
            json!({
                "id": b.id,
                "chat_title": b.source_chat_title.unwrap_or_else(|| format!("Chat {}", b.source_chat_id)),
                "thread_title": b.source_thread_title,
                "summary": summary,
                "facts": facts,
                "next_step": next_step,
                "questions": questions,
                "reply_draft": reply_draft,
                "sent_at": b.sent_at,
                "todo_ref": b.todo_ref,
                "expired": expired,
            })
        })
        .collect();

    let pending_count = candidates
        .iter()
        .filter(|c| !c["expired"].as_bool().unwrap_or(false))
        .count()
        + advice
            .iter()
            .filter(|a| !a["expired"].as_bool().unwrap_or(false))
            .count();

    (
        StatusCode::OK,
        Json(json!({
            "ok": true,
            "last_digest_at": last_digest_at,
            "next_digest_at": next_digest_at,
            "pending_count": pending_count,
            "candidates": candidates,
            "advice": advice,
        })),
    )
        .into_response()
}

async fn accept_inbox_advice(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };
    let (is_running, timeout_dur) = match state.runtime.lock() {
        Ok(r) => (
            r.mode == crate::settings::RuntimeMode::Running,
            r.inbox_accept_timeout,
        ),
        Err(_) => (false, std::time::Duration::from_secs(120)),
    };
    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    let actions = actions.clone();
    let task = tokio::spawn(async move { actions.accept_advice(id).await });

    match tokio::time::timeout(timeout_dur, task).await {
        Ok(Ok(Ok(outcome))) => match outcome {
            crate::chat::telegram::AdviceAcceptOutcome::Added { r#ref } => {
                (StatusCode::OK, Json(json!({ "ok": true, "ref": r#ref }))).into_response()
            }
            crate::chat::telegram::AdviceAcceptOutcome::AlreadyAdded { .. }
            | crate::chat::telegram::AdviceAcceptOutcome::InvalidState => (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "狀態不符" })),
            )
                .into_response(),
            crate::chat::telegram::AdviceAcceptOutcome::Processing => (
                StatusCode::CONFLICT,
                Json(json!({ "ok": false, "error": "處理中" })),
            )
                .into_response(),
            crate::chat::telegram::AdviceAcceptOutcome::NoSource => (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "沒有可加入的來源訊息" })),
            )
                .into_response(),
            crate::chat::telegram::AdviceAcceptOutcome::NotFound => (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到建議" })),
            )
                .into_response(),
            crate::chat::telegram::AdviceAcceptOutcome::SourceMissing => (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到來源訊息" })),
            )
                .into_response(),
            crate::chat::telegram::AdviceAcceptOutcome::Failed { reason } => (
                StatusCode::BAD_GATEWAY,
                Json(json!({ "ok": false, "error": reason })),
            )
                .into_response(),
        },
        Ok(Ok(Err(err))) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response(),
        Ok(Err(join_err)) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": join_err.to_string() })),
        )
            .into_response(),
        Err(_) => (
            StatusCode::GATEWAY_TIMEOUT,
            Json(json!({ "ok": false, "error": "逾時" })),
        )
            .into_response(),
    }
}

async fn accept_inbox_candidate(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };

    let (is_running, timeout_dur) = match state.runtime.lock() {
        Ok(r) => (
            r.mode == crate::settings::RuntimeMode::Running,
            r.inbox_accept_timeout,
        ),
        Err(_) => (false, std::time::Duration::from_secs(120)),
    };

    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    let cand = match actions.get_candidate(id).await {
        Ok(Some(c)) => c,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到候選" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    if cand.status != crate::inbox::candidate_store::CandidateStatus::Pending {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "這則已處理過" })),
        )
            .into_response();
    }

    let actions = actions.clone();
    let chat_id = cand.chat_id;
    let thread_key = cand.thread_key.clone();
    let message_id = cand.message_id;

    let task = tokio::spawn(async move {
        let thread_id = if thread_key.is_empty() {
            None
        } else {
            Some(thread_key.as_str())
        };
        actions.add(chat_id, thread_id, message_id).await
    });

    match tokio::time::timeout(timeout_dur, task).await {
        Ok(Ok(result)) => match result {
            crate::chat::telegram::InboxActionResult::Added { r#ref } => {
                (StatusCode::OK, Json(json!({ "ok": true, "ref": r#ref }))).into_response()
            }
            crate::chat::telegram::InboxActionResult::Processing => (
                StatusCode::CONFLICT,
                Json(json!({ "ok": false, "error": "處理中" })),
            )
                .into_response(),
            crate::chat::telegram::InboxActionResult::AlreadyProcessed => (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "這則已處理過" })),
            )
                .into_response(),
            crate::chat::telegram::InboxActionResult::NotFound => (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到候選" })),
            )
                .into_response(),
            crate::chat::telegram::InboxActionResult::Failed { reason } => (
                StatusCode::BAD_GATEWAY,
                Json(json!({ "ok": false, "error": reason })),
            )
                .into_response(),
            crate::chat::telegram::InboxActionResult::Dismissed => (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "狀態不符" })),
            )
                .into_response(),
        },
        Ok(Err(join_err)) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": join_err.to_string() })),
        )
            .into_response(),
        Err(_) => (
            StatusCode::GATEWAY_TIMEOUT,
            Json(json!({ "ok": false, "error": "逾時" })),
        )
            .into_response(),
    }
}

async fn dismiss_inbox_candidate(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };

    let is_running = state
        .runtime
        .lock()
        .map(|r| r.mode == crate::settings::RuntimeMode::Running)
        .unwrap_or(false);

    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    let cand = match actions.get_candidate(id).await {
        Ok(Some(c)) => c,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到候選" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    if cand.status != crate::inbox::candidate_store::CandidateStatus::Pending {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "這則已處理過" })),
        )
            .into_response();
    }

    let thread_id = if cand.thread_key.is_empty() {
        None
    } else {
        Some(cand.thread_key.as_str())
    };

    match actions
        .dismiss(cand.chat_id, thread_id, cand.message_id)
        .await
    {
        crate::chat::telegram::InboxActionResult::Dismissed => {
            (StatusCode::OK, Json(json!({ "ok": true }))).into_response()
        }
        crate::chat::telegram::InboxActionResult::AlreadyProcessed => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "這則已處理過" })),
        )
            .into_response(),
        crate::chat::telegram::InboxActionResult::Processing => (
            StatusCode::CONFLICT,
            Json(json!({ "ok": false, "error": "處理中" })),
        )
            .into_response(),
        crate::chat::telegram::InboxActionResult::NotFound => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到候選" })),
        )
            .into_response(),
        crate::chat::telegram::InboxActionResult::Failed { reason } => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": reason })),
        )
            .into_response(),
        crate::chat::telegram::InboxActionResult::Added { .. } => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "狀態不符" })),
        )
            .into_response(),
    }
}

async fn restore_inbox_candidate(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };

    let is_running = state
        .runtime
        .lock()
        .map(|r| r.mode == crate::settings::RuntimeMode::Running)
        .unwrap_or(false);

    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    match actions.restore_candidate(id).await {
        crate::inbox::actions::RestoreOutcome::Ok => {
            (StatusCode::OK, Json(json!({ "ok": true }))).into_response()
        }
        crate::inbox::actions::RestoreOutcome::NotFound => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到候選" })),
        )
            .into_response(),
        crate::inbox::actions::RestoreOutcome::NotDismissed => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "只有已略過的候選可以復原" })),
        )
            .into_response(),
    }
}

async fn dismiss_inbox_advice(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };

    let is_running = state
        .runtime
        .lock()
        .map(|r| r.mode == crate::settings::RuntimeMode::Running)
        .unwrap_or(false);

    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    match crate::inbox::advice_store::dismiss_advice(actions.pool(), id).await {
        Ok(crate::inbox::advice_store::AdviceActionResult::Ok) => {
            (StatusCode::OK, Json(json!({ "ok": true }))).into_response()
        }
        Ok(crate::inbox::advice_store::AdviceActionResult::NotFound) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到建議" })),
        )
            .into_response(),
        Ok(crate::inbox::advice_store::AdviceActionResult::InvalidState) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "狀態不符" })),
        )
            .into_response(),
        Err(err) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response(),
    }
}

async fn restore_inbox_advice(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let Some(actions) = state.inbox_actions.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    };

    let is_running = state
        .runtime
        .lock()
        .map(|r| r.mode == crate::settings::RuntimeMode::Running)
        .unwrap_or(false);

    if !is_running {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "收件匣未在執行中" })),
        )
            .into_response();
    }

    match crate::inbox::advice_store::restore_advice(actions.pool(), id).await {
        Ok(crate::inbox::advice_store::AdviceActionResult::Ok) => {
            (StatusCode::OK, Json(json!({ "ok": true }))).into_response()
        }
        Ok(crate::inbox::advice_store::AdviceActionResult::NotFound) => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到建議" })),
        )
            .into_response(),
        Ok(crate::inbox::advice_store::AdviceActionResult::InvalidState) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "狀態不符" })),
        )
            .into_response(),
        Err(err) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response(),
    }
}

async fn get_inbox_advice_thread(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let batch = match crate::inbox::advice_store::get_batch(&state.settings_pool, id).await {
        Ok(Some(b)) => b,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到建議" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    let msgs = crate::inbox::advice_thread::list_discussion_messages(&state.settings_pool, id)
        .await
        .unwrap_or_default();
    let messages: Vec<Value> = msgs
        .into_iter()
        .map(|m| {
            json!({
                "id": m.id,
                "role": m.role,
                "text": m.text,
                "via": m.via,
                "created_at": m.created_at,
            })
        })
        .collect();

    let proposal = batch
        .proposal_json
        .as_deref()
        .and_then(|s| serde_json::from_str::<Value>(s).ok());

    let answers = batch
        .answers_json
        .as_deref()
        .and_then(|s| serde_json::from_str::<Value>(s).ok())
        .unwrap_or_else(|| json!({}));

    let reply_draft = batch
        .result_json
        .as_deref()
        .and_then(|s| serde_json::from_str::<Value>(s).ok())
        .and_then(|v| {
            v.get("reply_draft")
                .and_then(|d| d.as_str())
                .map(str::to_string)
        });

    let busy = if let Some(handle) = &state.advice_discussion_handle {
        handle
            .is_busy(batch.home_chat_id, batch.home_thread_id)
            .await
    } else {
        false
    };

    (
        StatusCode::OK,
        Json(json!({
            "ok": true,
            "messages": messages,
            "proposal": proposal,
            "answers": answers,
            "reply_draft": reply_draft,
            "busy": busy,
        })),
    )
        .into_response()
}

async fn adopt_inbox_advice_proposal(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let batch = match crate::inbox::advice_store::get_batch(&state.settings_pool, id).await {
        Ok(Some(b)) => b,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到建議" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "建議狀態非 sent" })),
        )
            .into_response();
    }

    let Some(prop_json) = &batch.proposal_json else {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "無待處理的草稿提議" })),
        )
            .into_response();
    };

    let Ok(val) = serde_json::from_str::<Value>(prop_json) else {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "提議格式無效" })),
        )
            .into_response();
    };

    let Some(new_draft) = val.get("reply_draft").and_then(|v| v.as_str()) else {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "提議無 reply_draft" })),
        )
            .into_response();
    };

    let mut res_val: Value = batch
        .result_json
        .as_deref()
        .and_then(|s| serde_json::from_str(s).ok())
        .unwrap_or_else(|| json!({}));
    res_val["reply_draft"] = json!(new_draft);
    let updated_result_json = serde_json::to_string(&res_val).unwrap_or_default();

    match sqlx::query(
        "UPDATE inbox_advice_batches \
         SET result_json = ?, proposal_json = NULL, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(updated_result_json)
    .bind(id)
    .execute(&state.settings_pool)
    .await
    {
        Ok(_) => (StatusCode::OK, Json(json!({ "ok": true }))).into_response(),
        Err(err) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response(),
    }
}

async fn discard_inbox_advice_proposal(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
) -> Response {
    let batch = match crate::inbox::advice_store::get_batch(&state.settings_pool, id).await {
        Ok(Some(b)) => b,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到建議" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    if batch.proposal_json.is_none() {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "無待處理的草稿提議" })),
        )
            .into_response();
    }

    match sqlx::query(
        "UPDATE inbox_advice_batches \
         SET proposal_json = NULL, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(id)
    .execute(&state.settings_pool)
    .await
    {
        Ok(_) => (StatusCode::OK, Json(json!({ "ok": true }))).into_response(),
        Err(err) => (
            StatusCode::INTERNAL_SERVER_ERROR,
            Json(json!({ "ok": false, "error": err.to_string() })),
        )
            .into_response(),
    }
}

#[derive(Debug, Deserialize)]
struct SendDiscussionMessageRequest {
    text: String,
}

async fn send_inbox_advice_message(
    State(state): State<SettingsState>,
    PathParam(id): PathParam<i64>,
    body: Result<Json<SendDiscussionMessageRequest>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Json(req) = match body {
        Ok(b) => b,
        Err(_) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "error": "無效的請求內容" })),
            )
                .into_response();
        }
    };

    let trimmed = req.text.trim();
    if trimmed.is_empty() || trimmed.chars().count() > 4000 {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "訊息文字須介於 1 到 4000 字元" })),
        )
            .into_response();
    }

    let Some(handle) = state.advice_discussion_handle.as_ref() else {
        return (
            StatusCode::SERVICE_UNAVAILABLE,
            Json(json!({ "ok": false, "error": "建議討論服務未在執行中" })),
        )
            .into_response();
    };

    let batch = match crate::inbox::advice_store::get_batch(&state.settings_pool, id).await {
        Ok(Some(b)) => b,
        Ok(None) => {
            return (
                StatusCode::NOT_FOUND,
                Json(json!({ "ok": false, "error": "找不到建議" })),
            )
                .into_response();
        }
        Err(err) => {
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": err.to_string() })),
            )
                .into_response();
        }
    };

    if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent {
        return (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": "建議狀態非 sent" })),
        )
            .into_response();
    }

    let reply_target = match sqlx::query_scalar::<_, i64>(
        "SELECT telegram_message_id FROM inbox_advice_messages \
         WHERE advice_id = ? AND telegram_message_id IS NOT NULL \
         ORDER BY id DESC LIMIT 1",
    )
    .bind(id)
    .fetch_optional(&state.settings_pool)
    .await
    {
        Ok(Some(tg_id)) => tg_id,
        _ => match batch.sent_message_id {
            Some(tg_id) => tg_id,
            None => {
                return (
                    StatusCode::BAD_REQUEST,
                    Json(json!({ "ok": false, "error": "建議尚未在 Telegram 送出" })),
                )
                    .into_response();
            }
        },
    };

    let display_text = format!("（控制台）{}", trimmed);
    let sent_msg_id = match handle
        .send_bot_message(
            batch.home_chat_id,
            batch.home_thread_id,
            reply_target,
            &display_text,
        )
        .await
    {
        Ok(msg_id) => msg_id,
        Err(err) => {
            tracing::error!("bot 送出控制台討論訊息失敗: {err}");
            return (
                StatusCode::BAD_GATEWAY,
                Json(json!({ "ok": false, "error": "Telegram 訊息送出失敗" })),
            )
                .into_response();
        }
    };

    if let Err(err) = crate::inbox::advice_thread::record_discussion_message(
        &state.settings_pool,
        id,
        "user",
        trimmed,
        "console",
        batch.home_chat_id,
        batch.home_thread_id,
        Some(sent_msg_id),
    )
    .await
    {
        tracing::error!("記錄控制台討論訊息失敗: {err}");
    }

    let incoming = crate::chat::IncomingMessage {
        conversation_id: batch.home_chat_id.to_string(),
        message_id: sent_msg_id.to_string(),
        sender_id: "admin".to_string(),
        text: trimmed.to_string(),
        thread_id: batch.home_thread_id.map(|t| t.to_string()),
        reply_to_message_id: Some(sent_msg_id.to_string()),
        mentioned: false,
        is_group: batch.home_chat_id < 0,
        attachment: None,
    };
    if let Err(err) = handle.queue_incoming(incoming) {
        tracing::error!("排入大腦討論佇列失敗: {err}");
    }

    (
        StatusCode::ACCEPTED,
        Json(json!({ "ok": true, "message_id": sent_msg_id })),
    )
        .into_response()
}

/// 未接線的 apply：設定頁路由可先掛上，runtime 重建接線前套用一律回錯。
#[cfg(test)]
pub fn unimplemented_apply() -> super::ApplyCallback {
    std::sync::Arc::new(|| Box::pin(async { Err("apply 尚未接線".to_string()) }))
}
