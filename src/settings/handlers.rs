use axum::extract::{Request, State};
use axum::http::{StatusCode, header};
use axum::middleware::{self, Next};
use axum::response::{Html, IntoResponse, Response};
use axum::routing::{get, post};
use axum::{Json, Router};
use serde::Deserialize;
use serde_json::{Value, json};

use super::PAGE_HTML;
use super::state::SettingsState;
use crate::config::{Config, SECRET_MASK, SaveError, port_available};

pub fn router(state: SettingsState) -> Router {
    Router::new()
        .route("/settings", get(settings_page))
        .route("/settings/api/config", get(get_config).put(put_config))
        .route("/settings/api/check-port", post(check_port))
        .route("/settings/api/apply", post(apply))
        .layer(middleware::from_fn(same_origin_guard))
        .with_state(state)
}

/// 瀏覽器導航 GET 不帶 Origin；fetch／表單 POST 會帶。帶了 Origin 就要求
/// 與 Host 同源，擋掉其他網站藉由使用者瀏覽器對 loopback 的跨站請求
/// （DNS rebinding／CSRF）。
async fn same_origin_guard(req: Request, next: Next) -> Response {
    if let (Some(origin), Some(host)) = (
        req.headers()
            .get(header::ORIGIN)
            .and_then(|v| v.to_str().ok()),
        req.headers()
            .get(header::HOST)
            .and_then(|v| v.to_str().ok()),
    ) {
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

async fn settings_page() -> Html<&'static str> {
    Html(PAGE_HTML)
}

/// GET 目前設定：讀檔 → 遮罩 secret 後回傳；讀取或解析失敗時回傳錯誤摘要，
/// 頁面据此進入「請修正設定檔後套用」的提示狀態。
async fn get_config(State(state): State<SettingsState>) -> Json<Value> {
    let path = state.config_path.display().to_string();
    match Config::load(state.config_path.as_ref()) {
        Ok(config) => {
            let masked = config.masked();
            match serde_json::to_value(&masked) {
                Ok(config_json) => Json(json!({ "ok": true, "config": config_json, "path": path })),
                Err(err) => Json(
                    json!({ "ok": false, "error": format!("設定序列化失敗：{err}"), "path": path }),
                ),
            }
        }
        Err(err) => Json(json!({ "ok": false, "error": err.to_string(), "path": path })),
    }
}

/// PUT 寫回設定：遮罩 secret 對照原檔保留原值，驗證（含 port 可用性）
/// 通過才寫檔；失敗回 400 與逐欄位錯誤，不動原檔。
async fn put_config(
    State(state): State<SettingsState>,
    body: Result<Json<Config>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Json(mut config) = match body {
        Ok(v) => v,
        Err(err) => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "general", "message": format!("設定內容無法解析：{err}") }] })),
            )
                .into_response();
        }
    };
    match Config::load(state.config_path.as_ref()) {
        Ok(original) => config.keep_masked_secrets(&original),
        Err(_) if config.chat.token == SECRET_MASK => {
            return (
                StatusCode::BAD_REQUEST,
                Json(json!({ "ok": false, "errors": [{ "field": "chat.token", "message": "原設定無法讀取，遮罩的 token 無從保留；請填入完整 token" }] })),
            )
                .into_response();
        }
        Err(_) => {}
    }
    let bound = state.bound_by_us.as_ref().map(|(h, p)| (h.as_str(), *p));
    match Config::save(state.config_path.as_ref(), &config, bound) {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(SaveError::Validation(errors)) => {
            (StatusCode::BAD_REQUEST, Json(json!({ "ok": false, "errors": errors }))).into_response()
        }
        Err(err) => {
            (StatusCode::INTERNAL_SERVER_ERROR, Json(json!({ "ok": false, "errors": [{ "field": "general", "message": err.to_string() }] }))).into_response()
        }
    }
}

#[derive(Debug, Deserialize)]
struct CheckPortRequest {
    host: String,
    port: u16,
}

async fn check_port(
    State(state): State<SettingsState>,
    Json(req): Json<CheckPortRequest>,
) -> Json<Value> {
    let exempt = state
        .bound_by_us
        .as_ref()
        .is_some_and(|(h, p)| h == &req.host && *p == req.port);
    Json(json!({ "available": exempt || port_available(&req.host, req.port) }))
}

async fn apply(State(state): State<SettingsState>) -> Json<Value> {
    match (state.apply)().await {
        Ok(()) => Json(json!({ "ok": true })),
        Err(message) => Json(json!({ "ok": false, "error": message })),
    }
}

/// 未接線的 apply：設定頁路由可先掛上，runtime 重建接線前套用一律回錯。
#[cfg(test)]
pub fn unimplemented_apply() -> super::ApplyCallback {
    std::sync::Arc::new(|| Box::pin(async { Err("apply 尚未接線".to_string()) }))
}
