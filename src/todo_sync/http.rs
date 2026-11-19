//! 連接器與同步設定的 HTTP API。回應與錯誤不得包含 token。

use axum::Json;
use axum::extract::{Path, State};
use axum::http::StatusCode;
use axum::response::{IntoResponse, Response};
use serde_json::{Value, json};

use crate::db::todo_sync::{
    ConnectorError, ConnectorInput, ConnectorRecord, SyncSettings, normalize_connector,
};
use crate::db::userdata::UserDataStore;
use crate::settings::SettingsState;
use crate::todo_sync::client::{RemoteTool, call_remote_tool, list_remote_tools};
use crate::todo_sync::suggest::{SUGGEST_TIMEOUT, build_suggest_prompt, parse_suggestion};
use crate::todo_sync::template::{
    TemplateFields, TemplateKind, extract_external_id, render_template, scrub_secret, split_when,
    token_hint, valid_mcp_url,
};

fn store_of(state: &SettingsState) -> Option<UserDataStore> {
    state
        .store
        .as_ref()
        .map(|store| UserDataStore::new(store.pool().clone()))
}

fn unavailable() -> Response {
    (
        StatusCode::SERVICE_UNAVAILABLE,
        Json(json!({ "ok": false, "error": "服務未就緒，無法管理外部同步" })),
    )
        .into_response()
}

fn error_response(err: ConnectorError) -> Response {
    match err {
        ConnectorError::Invalid(message) => (
            StatusCode::BAD_REQUEST,
            Json(json!({ "ok": false, "error": message })),
        )
            .into_response(),
        ConnectorError::NotFound => (
            StatusCode::NOT_FOUND,
            Json(json!({ "ok": false, "error": "找不到該連接器" })),
        )
            .into_response(),
        ConnectorError::Db(err) => {
            tracing::error!(%err, "外部同步資料庫失敗");
            (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "外部同步資料庫失敗" })),
            )
                .into_response()
        }
    }
}

fn bad_body() -> Response {
    (
        StatusCode::BAD_REQUEST,
        Json(json!({ "ok": false, "error": "請求無法解析" })),
    )
        .into_response()
}

fn public_connector(record: &ConnectorRecord) -> Value {
    json!({
        "id": record.id,
        "name": record.name,
        "enabled": record.enabled,
        "url": record.url,
        "token_set": !record.token.is_empty(),
        "token_hint": token_hint(&record.token),
        "create_tool": record.create_tool,
        "create_args": record.create_args,
        "id_path": record.id_path,
        "update_tool": record.update_tool,
        "update_args": record.update_args,
        "status_map": record.status_map.to_json(),
        "params": record.params,
    })
}

fn object_body(
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Option<serde_json::Map<String, Value>> {
    match body {
        Ok(Json(Value::Object(map))) => Some(map),
        _ => None,
    }
}

fn require_str<'a>(map: &'a serde_json::Map<String, Value>, key: &str) -> Option<&'a str> {
    match map.get(key) {
        Some(Value::String(text)) => Some(text),
        _ => None,
    }
}

pub async fn list_todo_connectors(State(state): State<SettingsState>) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    match ud.list_connectors().await {
        Ok(rows) => Json(json!({
            "ok": true,
            "connectors": rows.iter().map(public_connector).collect::<Vec<_>>(),
        }))
        .into_response(),
        Err(err) => error_response(err),
    }
}

pub async fn create_todo_connector(
    State(state): State<SettingsState>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let Some(map) = object_body(body) else {
        return bad_body();
    };
    let Some(name) = require_str(&map, "name") else {
        return bad_body();
    };
    let Some(url) = require_str(&map, "url") else {
        return bad_body();
    };
    let Some(create_tool) = require_str(&map, "create_tool") else {
        return bad_body();
    };
    let Some(create_args) = map.get("create_args") else {
        return bad_body();
    };
    let Some(id_path) = require_str(&map, "id_path") else {
        return bad_body();
    };
    let Some(status_map) = map.get("status_map") else {
        return bad_body();
    };
    let enabled = match map.get("enabled") {
        None => true,
        Some(Value::Bool(value)) => *value,
        Some(_) => return bad_body(),
    };
    let token = match map.get("token") {
        None => "",
        Some(Value::String(text)) => text.as_str(),
        Some(_) => return bad_body(),
    };
    let update_tool = match map.get("update_tool") {
        None | Some(Value::Null) => None,
        Some(Value::String(text)) => Some(text.as_str()),
        Some(_) => return bad_body(),
    };
    let update_args = match map.get("update_args") {
        None | Some(Value::Null) => None,
        Some(value) => Some(value),
    };
    let params_owned = match map.get("params") {
        None => Value::Array(Vec::new()),
        Some(value) => value.clone(),
    };
    let write = match normalize_connector(ConnectorInput {
        name,
        enabled,
        url,
        token,
        create_tool,
        create_args,
        id_path,
        update_tool,
        update_args,
        status_map,
        params: &params_owned,
    }) {
        Ok(write) => write,
        Err(err) => return error_response(err),
    };
    match ud.insert_connector(&write).await {
        Ok(id) => (StatusCode::CREATED, Json(json!({ "ok": true, "id": id }))).into_response(),
        Err(err) => error_response(err),
    }
}

pub async fn update_todo_connector(
    State(state): State<SettingsState>,
    Path(id): Path<i64>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let Some(map) = object_body(body) else {
        return bad_body();
    };
    let current = match ud.get_connector(id).await {
        Ok(Some(row)) => row,
        Ok(None) => return error_response(ConnectorError::NotFound),
        Err(err) => return error_response(err),
    };
    let name = match map.get("name") {
        None => current.name.as_str(),
        Some(Value::String(text)) => text.as_str(),
        Some(_) => return bad_body(),
    };
    let url_in_body = match map.get("url") {
        None => None,
        Some(Value::String(text)) => Some(text.as_str()),
        Some(_) => return bad_body(),
    };
    let url = url_in_body.unwrap_or(current.url.as_str());
    let create_tool = match map.get("create_tool") {
        None => current.create_tool.as_str(),
        Some(Value::String(text)) => text.as_str(),
        Some(_) => return bad_body(),
    };
    let id_path = match map.get("id_path") {
        None => current.id_path.as_str(),
        Some(Value::String(text)) => text.as_str(),
        Some(_) => return bad_body(),
    };
    let enabled = match map.get("enabled") {
        None => current.enabled,
        Some(Value::Bool(value)) => *value,
        Some(_) => return bad_body(),
    };
    let token_in_body = match map.get("token") {
        None => None,
        Some(Value::String(text)) => Some(text.as_str()),
        Some(_) => return bad_body(),
    };
    let url_changed = url_in_body.is_some_and(|next| next.trim() != current.url);
    let token = token_in_body.unwrap_or(if url_changed {
        ""
    } else {
        current.token.as_str()
    });
    let create_args = map.get("create_args").unwrap_or(&current.create_args);
    let status_value = current.status_map.to_json();
    let status_map = map.get("status_map").unwrap_or(&status_value);
    let Some((update_tool, update_args_owned)) = patched_update(&current, &map) else {
        return bad_body();
    };
    let params_owned = match map.get("params") {
        None => serde_json::to_value(&current.params).unwrap_or(Value::Array(Vec::new())),
        Some(value) => value.clone(),
    };
    let write = match normalize_connector(ConnectorInput {
        name,
        enabled,
        url,
        token,
        create_tool,
        create_args,
        id_path,
        update_tool: update_tool.as_deref(),
        update_args: update_args_owned.as_ref(),
        status_map,
        params: &params_owned,
    }) {
        Ok(write) => write,
        Err(err) => return error_response(err),
    };
    match ud.replace_connector(id, &write).await {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(err) => error_response(err),
    }
}

fn patched_update(
    current: &ConnectorRecord,
    map: &serde_json::Map<String, Value>,
) -> Option<(Option<String>, Option<Value>)> {
    let tool = match map.get("update_tool") {
        None => current.update_tool.clone(),
        Some(Value::Null) => None,
        Some(Value::String(text)) => Some(text.clone()),
        Some(_) => return None,
    };
    let args = match map.get("update_args") {
        None => current.update_args.clone(),
        Some(Value::Null) => None,
        Some(value) => Some(value.clone()),
    };
    if tool.as_deref().map(str::trim).unwrap_or("").is_empty() {
        return Some((None, None));
    }
    Some((tool, args))
}

pub async fn delete_todo_connector(
    State(state): State<SettingsState>,
    Path(id): Path<i64>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    match ud.delete_connector(id).await {
        Ok(()) => Json(json!({ "ok": true })).into_response(),
        Err(err) => error_response(err),
    }
}

pub async fn probe_connector_tools(
    State(state): State<SettingsState>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let (token, tools) = match listed_tools(&state, body).await {
        Ok(listed) => listed,
        Err(response) => return response,
    };
    tools_response(&token, Ok(tools))
}

pub async fn suggest_connector_settings(
    State(state): State<SettingsState>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let (token, tools) = match listed_tools(&state, body).await {
        Ok(listed) => listed,
        Err(response) => return response,
    };
    let Some(suggester) = state.connector_suggester.clone() else {
        return unavailable();
    };
    let names: Vec<String> = tools.iter().map(|tool| tool.name.clone()).collect();
    let prompt = build_suggest_prompt(&tools);
    let analyzed = tokio::time::timeout(SUGGEST_TIMEOUT, suggester.suggest(prompt)).await;
    match analyzed {
        Err(_) => analysis_failure(&token, StatusCode::GATEWAY_TIMEOUT, "分析逾時"),
        Ok(Err(message)) => analysis_failure(&token, StatusCode::BAD_GATEWAY, &message),
        Ok(Ok(text)) => match parse_suggestion(&text, &names) {
            Ok(value) => Json(value).into_response(),
            Err(message) => analysis_failure(&token, StatusCode::BAD_GATEWAY, &message),
        },
    }
}

async fn listed_tools(
    state: &SettingsState,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Result<(String, Vec<RemoteTool>), Response> {
    let Some(ud) = store_of(state) else {
        return Err(unavailable());
    };
    let Some(map) = object_body(body) else {
        return Err(bad_body());
    };
    let (url, token) = resolve_probe_credentials(&ud, &map).await?;
    match list_remote_tools(&url, &token).await {
        Ok(tools) => Ok((token, tools)),
        Err(message) => Err(upstream_error(&token, &message)),
    }
}

async fn resolve_probe_credentials(
    ud: &UserDataStore,
    map: &serde_json::Map<String, Value>,
) -> Result<(String, String), Response> {
    let Some(raw_url) = require_str(map, "url") else {
        return Err(bad_body());
    };
    let url = raw_url.trim();
    if !valid_mcp_url(url) {
        return Err(error_response(ConnectorError::Invalid(
            "MCP 網址必須是 http 或 https".to_string(),
        )));
    }
    let supplied_token = match map.get("token") {
        None | Some(Value::Null) => None,
        Some(Value::String(text)) => Some(text.as_str()),
        Some(_) => return Err(bad_body()),
    };
    let id = match map.get("id") {
        None | Some(Value::Null) => None,
        Some(Value::Number(number)) => match number.as_i64() {
            Some(id) => Some(id),
            None => return Err(bad_body()),
        },
        Some(_) => return Err(bad_body()),
    };
    let stored = match id {
        None => None,
        Some(id) => match load_connector(ud, id).await {
            Ok(row) => Some(row),
            Err(response) => return Err(response),
        },
    };
    let token = if let Some(text) = supplied_token.filter(|text| !text.is_empty()) {
        text.to_string()
    } else if let Some(row) = stored.as_ref().filter(|row| row.url == url) {
        row.token.clone()
    } else {
        String::new()
    };
    Ok((url.to_string(), token))
}

fn analysis_failure(token: &str, status: StatusCode, message: &str) -> Response {
    (
        status,
        Json(json!({ "ok": false, "error": scrub_secret(message, token) })),
    )
        .into_response()
}

pub async fn list_connector_tools(
    State(state): State<SettingsState>,
    Path(id): Path<i64>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let record = match load_connector(&ud, id).await {
        Ok(row) => row,
        Err(response) => return response,
    };
    tools_response(
        &record.token,
        list_remote_tools(&record.url, &record.token).await,
    )
}

fn tools_response(
    token: &str,
    result: Result<Vec<crate::todo_sync::client::RemoteTool>, String>,
) -> Response {
    match result {
        Ok(tools) => Json(json!({
            "ok": true,
            "tools": tools.into_iter().map(|tool| json!({
                "name": tool.name,
                "description": tool.description,
                "input_schema": tool.input_schema,
            })).collect::<Vec<_>>(),
        }))
        .into_response(),
        Err(message) => upstream_error(token, &message),
    }
}

pub async fn preview_connector(
    State(state): State<SettingsState>,
    Path(id): Path<i64>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let record = match load_connector(&ud, id).await {
        Ok(row) => row,
        Err(response) => return response,
    };
    let todo_id = match body {
        Ok(Json(Value::Object(map))) => match map.get("todo_id") {
            None | Some(Value::Null) => None,
            Some(Value::Number(number)) => match number.as_i64() {
                Some(id) => Some(id),
                None => return bad_body(),
            },
            Some(_) => return bad_body(),
        },
        Ok(Json(Value::Null)) | Err(_) => None,
        Ok(Json(_)) => return bad_body(),
    };
    let fields = match todo_id {
        None => TemplateFields::sample(),
        Some(todo_id) => match ud.get_todo(todo_id).await {
            Ok(Some(todo)) => fields_of_todo(&todo),
            Ok(None) => {
                return (
                    StatusCode::NOT_FOUND,
                    Json(json!({ "ok": false, "error": "找不到該待辦" })),
                )
                    .into_response();
            }
            Err(err) => {
                tracing::error!(%err, "讀取待辦失敗");
                return (
                    StatusCode::INTERNAL_SERVER_ERROR,
                    Json(json!({ "ok": false, "error": "讀取待辦失敗" })),
                )
                    .into_response();
            }
        },
    };
    let create_args = match render_template(
        &record.create_args,
        &fields,
        &record.status_map,
        TemplateKind::Create,
    ) {
        Ok(value) => value,
        Err(err) => return error_response(ConnectorError::Invalid(err.message)),
    };
    let update_args = if record.update_tool.is_some() {
        match record.update_args.as_ref() {
            Some(template) => {
                match render_template(template, &fields, &record.status_map, TemplateKind::Update) {
                    Ok(value) => Some(value),
                    Err(err) => return error_response(ConnectorError::Invalid(err.message)),
                }
            }
            None => None,
        }
    } else {
        None
    };
    Json(json!({
        "ok": true,
        "create_args": create_args,
        "update_args": update_args,
    }))
    .into_response()
}

pub async fn test_push_connector(
    State(state): State<SettingsState>,
    Path(id): Path<i64>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let record = match load_connector(&ud, id).await {
        Ok(row) => row,
        Err(response) => return response,
    };
    let fields = TemplateFields::connection_test();
    let arguments = match render_template(
        &record.create_args,
        &fields,
        &record.status_map,
        TemplateKind::Create,
    ) {
        Ok(value) => value,
        Err(err) => return error_response(ConnectorError::Invalid(err.message)),
    };
    let called =
        match call_remote_tool(&record.url, &record.token, &record.create_tool, &arguments).await {
            Ok(output) => output,
            Err(message) => {
                return (
                    StatusCode::BAD_GATEWAY,
                    Json(json!({
                        "ok": false,
                        "error": scrub_secret(&message, &record.token),
                        "arguments": arguments,
                    })),
                )
                    .into_response();
            }
        };
    if called.is_error {
        let message = if called.text.is_empty() {
            "外部工具回報錯誤".to_string()
        } else {
            called.text.clone()
        };
        return (
            StatusCode::BAD_GATEWAY,
            Json(json!({
                "ok": false,
                "error": scrub_secret(&message, &record.token),
                "arguments": arguments,
                "result": called.text,
            })),
        )
            .into_response();
    }
    match extract_external_id(called.structured.as_ref(), &called.text, &record.id_path) {
        Ok(external_id) => Json(json!({
            "ok": true,
            "arguments": arguments,
            "result": called.text,
            "external_id": external_id,
        }))
        .into_response(),
        Err(err) => (
            StatusCode::OK,
            Json(json!({
                "ok": false,
                "error": scrub_secret(&err.message, &record.token),
                "arguments": arguments,
                "result": err.raw,
            })),
        )
            .into_response(),
    }
}

pub async fn get_todo_sync_settings(State(state): State<SettingsState>) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    match ud.sync_settings().await {
        Ok(settings) => Json(settings_json(&settings)).into_response(),
        Err(err) => error_response(ConnectorError::Db(err)),
    }
}

pub async fn patch_todo_sync_settings(
    State(state): State<SettingsState>,
    body: Result<Json<Value>, axum::extract::rejection::JsonRejection>,
) -> Response {
    let Some(ud) = store_of(&state) else {
        return unavailable();
    };
    let Some(map) = object_body(body) else {
        return bad_body();
    };
    let current = match ud.sync_settings().await {
        Ok(settings) => settings,
        Err(err) => return error_response(ConnectorError::Db(err)),
    };
    let mut next = current.clone();
    if let Some(value) = map.get("interval_hours") {
        match value.as_i64() {
            Some(hours) => next.interval_hours = hours,
            None => return bad_body(),
        }
    }
    if map.contains_key("default_connector_id") {
        next.default_connector_id = match map.get("default_connector_id") {
            Some(Value::Null) => None,
            Some(Value::Number(number)) => match number.as_i64() {
                Some(id) => Some(id),
                None => return bad_body(),
            },
            _ => return bad_body(),
        };
    }
    match ud.save_sync_settings(&next).await {
        Ok(()) => Json(settings_json(&next)).into_response(),
        Err(err) => error_response(err),
    }
}

fn settings_json(settings: &SyncSettings) -> Value {
    json!({
        "ok": true,
        "interval_hours": settings.interval_hours,
        "default_connector_id": settings.default_connector_id,
    })
}

async fn load_connector(ud: &UserDataStore, id: i64) -> Result<ConnectorRecord, Response> {
    match ud.get_connector(id).await {
        Ok(Some(row)) => Ok(row),
        Ok(None) => Err(error_response(ConnectorError::NotFound)),
        Err(err) => Err(error_response(err)),
    }
}

fn upstream_error(token: &str, message: &str) -> Response {
    (
        StatusCode::BAD_GATEWAY,
        Json(json!({ "ok": false, "error": scrub_secret(message, token) })),
    )
        .into_response()
}

pub async fn todo_sync_status(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.clone() else {
        return unavailable();
    };
    let timezone = scheduler_timezone(store.pool()).await;
    let running = store.sync().is_running();
    let rows = match crate::todo_sync::engine::load_sync_status(store.pool()).await {
        Ok(rows) => rows,
        Err(err) => {
            tracing::error!(%err, "讀取同步狀態失敗");
            return (
                StatusCode::INTERNAL_SERVER_ERROR,
                Json(json!({ "ok": false, "error": "讀取同步狀態失敗" })),
            )
                .into_response();
        }
    };
    let connectors = rows
        .iter()
        .map(|row| {
            json!({
                "id": row.id,
                "name": row.name,
                "started_at": row.started_at.as_deref().map(|text| crate::todo_sync::engine::format_sync_time(text, &timezone)),
                "ended_at": row.ended_at.as_deref().map(|text| crate::todo_sync::engine::format_sync_time(text, &timezone)),
                "successes": row.successes,
                "failures": row.failures,
                "last_error": row.last_error,
                "pending": row.pending,
            })
        })
        .collect::<Vec<_>>();
    Json(json!({ "ok": true, "running": running, "connectors": connectors })).into_response()
}

pub async fn run_todo_sync(State(state): State<SettingsState>) -> Response {
    let Some(store) = state.store.clone() else {
        return unavailable();
    };
    let control = store.sync();
    if !control.try_begin() {
        return (
            StatusCode::CONFLICT,
            Json(json!({ "ok": false, "error": "正在同步" })),
        )
            .into_response();
    }
    crate::todo_sync::engine::spawn_sync_run(control, store.pool().clone());
    (StatusCode::ACCEPTED, Json(json!({ "ok": true }))).into_response()
}

async fn scheduler_timezone(pool: &sqlx::SqlitePool) -> String {
    match crate::db::settings::load(pool).await {
        Ok(crate::db::settings::LoadOutcome::Loaded(config)) => config.scheduler.timezone,
        _ => "UTC".to_string(),
    }
}

fn fields_of_todo(todo: &crate::db::userdata::TodoRow) -> TemplateFields {
    let (due_date, due_time) = split_when(todo.due_at.as_deref());
    let (start_date, start_time) = split_when(todo.start_at.as_deref());
    TemplateFields {
        title: todo.display_title().to_string(),
        content: todo.content.clone(),
        status: todo.status.clone(),
        type_name: todo.type_name.clone().unwrap_or_default(),
        due_at: todo.due_at.clone().unwrap_or_default(),
        due_date,
        due_time,
        start_at: todo.start_at.clone().unwrap_or_default(),
        start_date,
        start_time,
        todo_id: Some(todo.id),
        external_id: String::new(),
        param_values: std::collections::HashMap::new(),
    }
}
