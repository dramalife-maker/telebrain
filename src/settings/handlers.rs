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
use crate::config::{Config, ConfigError, SECRET_MASK, SaveError, port_available};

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

/// GET 目前設定：讀檔成功則遮罩 secret 後回傳 `source: file`；檔案不存在
/// 或讀不到則回傳 first-run 範本與操作者提示（`ok` 仍為 true，表單可編）。
/// `ConfigError` 的 Display 可能含檔名，不得原樣進 `notice`。
async fn get_config(State(state): State<SettingsState>) -> Json<Value> {
    let path = state.config_path.display().to_string();
    match Config::load(state.config_path.as_ref()) {
        Ok(config) => {
            let config_json =
                serde_json::to_value(&config.masked()).expect("Config 可序列化為 JSON");
            Json(json!({
                "ok": true,
                "path": path,
                "source": "file",
                "notice": Value::Null,
                "config": config_json,
            }))
        }
        Err(err) => {
            let notice = match &err {
                ConfigError::NotFound(_) => "尚未建立設定，填好後按儲存即可",
                _ => "設定讀不到，填好後按儲存會建立新的設定",
            };
            tracing::warn!(error = %err, %path, "設定讀取失敗，回傳 first-run 範本");
            let config_json =
                serde_json::to_value(&Config::first_run_template()).expect("範本可序列化為 JSON");
            Json(json!({
                "ok": true,
                "path": path,
                "source": "template",
                "notice": notice,
                "config": config_json,
            }))
        }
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
