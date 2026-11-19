//! 把本地待辦推到已啟用的連接器。失敗只記在對照上，不讓本地待辦操作失敗。
//! 錯誤文字不得留下 token。

use std::collections::HashMap;
use std::sync::atomic::{AtomicBool, AtomicU32, Ordering};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use chrono::{NaiveDateTime, TimeZone};
use serde_json::Value;
use sqlx::{Row, SqlitePool};
use tokio::sync::Notify;

use crate::db::todo_sync::{ConnectorError, ConnectorRecord};
use crate::db::userdata::{TodoRow, UserDataStore};
use crate::todo_sync::client::call_remote_tool;
use crate::todo_sync::template::{
    StatusMap, TemplateFields, TemplateKind, extract_external_id, render_template,
    resolve_param_value, scrub_secret, split_when, truncate_chars,
};

/// 正式環境首輪等待：啟動後 5 分鐘。
pub fn production_initial() -> Duration {
    Duration::from_secs(5 * 60)
}

/// 正式環境 `interval_hours` 的一小時。
pub fn production_hour() -> Duration {
    Duration::from_secs(60 * 60)
}

pub struct SyncControl {
    running: AtomicBool,
    stop: AtomicBool,
    wake: Notify,
    idle: Notify,
    initial: Mutex<Duration>,
    hour: Mutex<Duration>,
    runs: AtomicU32,
}

impl SyncControl {
    pub fn production() -> Arc<Self> {
        Arc::new(Self {
            running: AtomicBool::new(false),
            stop: AtomicBool::new(false),
            wake: Notify::new(),
            idle: Notify::new(),
            initial: Mutex::new(production_initial()),
            hour: Mutex::new(production_hour()),
            runs: AtomicU32::new(0),
        })
    }

    pub fn set_pace(&self, initial: Duration, hour: Duration) {
        *self.initial.lock().expect("pace") = initial;
        *self.hour.lock().expect("pace") = hour;
    }

    pub fn initial(&self) -> Duration {
        *self.initial.lock().expect("pace")
    }

    pub fn try_begin(&self) -> bool {
        self.running
            .compare_exchange(false, true, Ordering::SeqCst, Ordering::SeqCst)
            .is_ok()
    }

    pub fn end(&self) {
        self.running.store(false, Ordering::SeqCst);
        self.idle.notify_one();
    }

    pub fn request_stop(&self) {
        self.stop.store(true, Ordering::SeqCst);
        self.wake.notify_one();
    }

    pub fn is_running(&self) -> bool {
        self.running.load(Ordering::SeqCst)
    }

    pub fn runs(&self) -> u32 {
        self.runs.load(Ordering::SeqCst)
    }

    fn hour_unit(&self) -> Duration {
        *self.hour.lock().expect("pace")
    }

    fn stopped(&self) -> bool {
        self.stop.load(Ordering::SeqCst)
    }

    async fn finish_shutdown(&self) {
        loop {
            let notified = self.idle.notified();
            if !self.is_running() {
                return;
            }
            notified.await;
        }
    }
}

struct RunGuard(Arc<SyncControl>);

impl Drop for RunGuard {
    fn drop(&mut self) {
        self.0.end();
    }
}

/// 已佔住同步旗標時才會啟動。呼叫端先 `try_begin`；這裡負責在結束時放開。
pub fn spawn_sync_run(control: Arc<SyncControl>, pool: SqlitePool) {
    tokio::spawn(async move {
        let _guard = RunGuard(control.clone());
        if let Err(err) = run_once(&pool, &control).await {
            tracing::error!(%err, "外部同步這一輪沒有完成");
        }
    });
}

struct LinkState {
    external_id: Option<String>,
    args_hash: String,
    active: bool,
    last_error: Option<String>,
}

#[derive(Default)]
struct Counters {
    successes: i64,
    failures: i64,
    last_error: Option<String>,
}

/// 同一組已渲染參數必須得到相同雜湊，程序重啟後也要相同。
fn args_hash(value: &Value) -> String {
    let text = serde_json::to_string(value).unwrap_or_default();
    let mut hash: u64 = 0xcbf29ce484222325;
    for byte in text.as_bytes() {
        hash ^= u64::from(*byte);
        hash = hash.wrapping_mul(0x100000001b3);
    }
    format!("{hash:016x}")
}

fn now_utc() -> String {
    chrono::Utc::now().format("%Y-%m-%d %H:%M:%S").to_string()
}

fn connector_db(err: ConnectorError) -> sqlx::Error {
    match err {
        ConnectorError::Db(err) => err,
        ConnectorError::Invalid(message) => sqlx::Error::Protocol(message),
        ConnectorError::NotFound => sqlx::Error::RowNotFound,
    }
}

fn todo_param_map(raw: Option<&str>) -> HashMap<String, String> {
    let Some(raw) = raw else {
        return HashMap::new();
    };
    let Ok(Value::Object(map)) = serde_json::from_str::<Value>(raw) else {
        return HashMap::new();
    };
    map.into_iter()
        .filter_map(|(key, value)| value.as_str().map(|text| (key, text.to_string())))
        .collect()
}

fn apply_param_values(fields: &mut TemplateFields, connector: &ConnectorRecord, todo: &TodoRow) {
    let stored = todo_param_map(todo.params.as_deref());
    for def in &connector.params {
        let value = resolve_param_value(
            stored.get(&def.name).map(String::as_str),
            def.default.as_deref(),
        );
        fields.param_values.insert(def.name.clone(), value);
    }
}

fn missing_required_message(
    connector: &ConnectorRecord,
    fields: &TemplateFields,
) -> Option<String> {
    let labels: Vec<&str> = connector
        .params
        .iter()
        .filter(|param| param.required)
        .filter(|param| {
            fields
                .param_values
                .get(&param.name)
                .is_none_or(|value| value.is_empty())
        })
        .map(|param| param.label.as_str())
        .collect();
    if labels.is_empty() {
        None
    } else {
        Some(format!("缺少參數：{}", labels.join("、")))
    }
}

async fn record_missing_params(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    todo_id: i64,
    connector_id: i64,
    message: &str,
) -> Result<(), sqlx::Error> {
    tracing::info!(todo_id, connector_id, %message, "外部同步因缺少參數略過");
    if links.contains_key(&(todo_id, connector_id)) {
        sqlx::query(
            "UPDATE todo_sync_links SET last_error = ? WHERE todo_id = ? AND connector_id = ?",
        )
        .bind(message)
        .bind(todo_id)
        .bind(connector_id)
        .execute(pool)
        .await?;
        if let Some(link) = links.get_mut(&(todo_id, connector_id)) {
            link.last_error = Some(message.to_string());
        }
        return Ok(());
    }
    sqlx::query(
        "INSERT INTO todo_sync_links \
         (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error) \
         VALUES (?, ?, NULL, '', NULL, 0, ?)",
    )
    .bind(todo_id)
    .bind(connector_id)
    .bind(message)
    .execute(pool)
    .await?;
    links.insert(
        (todo_id, connector_id),
        LinkState {
            external_id: None,
            args_hash: String::new(),
            active: false,
            last_error: Some(message.to_string()),
        },
    );
    Ok(())
}

fn fields_of(todo: &TodoRow) -> TemplateFields {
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

/// 狀態對應為 null 時這一輪不呼叫工具，已存的參數雜湊維持不變。
fn status_unsynced(map: &StatusMap, status: &str) -> bool {
    match status {
        "open" => map.open.is_none(),
        "doing" => map.doing.is_none(),
        "done" => map.done.is_none(),
        "cancelled" => map.cancelled.is_none(),
        _ => false,
    }
}

fn scrubbed(token: &str, message: &str) -> String {
    let message = message.trim();
    let message = if message.is_empty() {
        "外部同步失敗"
    } else {
        message
    };
    truncate_chars(&scrub_secret(message, token), 500)
}

fn active_connector(links: &HashMap<(i64, i64), LinkState>, todo_id: i64) -> Option<i64> {
    links.iter().find_map(|((todo, connector), link)| {
        (todo == &todo_id && link.active).then_some(*connector)
    })
}

async fn load_links(pool: &SqlitePool) -> Result<HashMap<(i64, i64), LinkState>, sqlx::Error> {
    let rows = sqlx::query(
        "SELECT todo_id, connector_id, external_id, args_hash, active, last_error \
         FROM todo_sync_links",
    )
    .fetch_all(pool)
    .await?;
    let mut links = HashMap::new();
    for row in rows {
        let todo_id: i64 = row.get("todo_id");
        let connector_id: i64 = row.get("connector_id");
        let active: i64 = row.get("active");
        links.insert(
            (todo_id, connector_id),
            LinkState {
                external_id: row.get("external_id"),
                args_hash: row.get("args_hash"),
                active: active != 0,
                last_error: row.get("last_error"),
            },
        );
    }
    Ok(links)
}

async fn set_inactive(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    todo_id: i64,
    connector_id: i64,
) -> Result<(), sqlx::Error> {
    sqlx::query(
        "UPDATE todo_sync_links SET active = 0 WHERE todo_id = ? AND connector_id = ? AND active = 1",
    )
    .bind(todo_id)
    .bind(connector_id)
    .execute(pool)
    .await?;
    if let Some(link) = links.get_mut(&(todo_id, connector_id)) {
        link.active = false;
    }
    Ok(())
}

fn note_failure(
    stats: &mut HashMap<i64, Counters>,
    connector_id: i64,
    todo_id: i64,
    message: &str,
) {
    tracing::warn!(connector_id, todo_id, error = %message, "外部同步呼叫失敗");
    if let Some(counters) = stats.get_mut(&connector_id) {
        counters.failures += 1;
        counters.last_error = Some(message.to_string());
    }
}

async fn record_create_failure(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    stats: &mut HashMap<i64, Counters>,
    todo_id: i64,
    connector_id: i64,
    message: &str,
) -> Result<(), sqlx::Error> {
    note_failure(stats, connector_id, todo_id, message);
    sqlx::query(
        "INSERT INTO todo_sync_links \
         (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error) \
         VALUES (?, ?, NULL, '', NULL, 0, ?) \
         ON CONFLICT(todo_id, connector_id) DO UPDATE SET \
         active = 0, last_error = excluded.last_error",
    )
    .bind(todo_id)
    .bind(connector_id)
    .bind(message)
    .execute(pool)
    .await?;
    links.insert(
        (todo_id, connector_id),
        LinkState {
            external_id: links
                .get(&(todo_id, connector_id))
                .and_then(|link| link.external_id.clone()),
            args_hash: links
                .get(&(todo_id, connector_id))
                .map(|link| link.args_hash.clone())
                .unwrap_or_default(),
            active: false,
            last_error: Some(message.to_string()),
        },
    );
    Ok(())
}

async fn activate_link(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    todo_id: i64,
    connector_id: i64,
    external_id: &str,
    hash: &str,
) -> Result<(), sqlx::Error> {
    let others: Vec<i64> = links
        .iter()
        .filter_map(|((todo, connector), link)| {
            (*todo == todo_id && *connector != connector_id && link.active).then_some(*connector)
        })
        .collect();
    for other in others {
        set_inactive(pool, links, todo_id, other).await?;
    }
    let pushed = now_utc();
    sqlx::query(
        "INSERT INTO todo_sync_links \
         (todo_id, connector_id, external_id, args_hash, last_push_at, active, last_error) \
         VALUES (?, ?, ?, ?, ?, 1, NULL) \
         ON CONFLICT(todo_id, connector_id) DO UPDATE SET \
         external_id = excluded.external_id, args_hash = excluded.args_hash, \
         last_push_at = excluded.last_push_at, active = 1, last_error = NULL",
    )
    .bind(todo_id)
    .bind(connector_id)
    .bind(external_id)
    .bind(hash)
    .bind(&pushed)
    .execute(pool)
    .await?;
    links.insert(
        (todo_id, connector_id),
        LinkState {
            external_id: Some(external_id.to_string()),
            args_hash: hash.to_string(),
            active: true,
            last_error: None,
        },
    );
    Ok(())
}

async fn record_update_failure(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    stats: &mut HashMap<i64, Counters>,
    todo_id: i64,
    connector_id: i64,
    message: &str,
) -> Result<(), sqlx::Error> {
    note_failure(stats, connector_id, todo_id, message);
    sqlx::query(
        "UPDATE todo_sync_links SET last_error = ? WHERE todo_id = ? AND connector_id = ? AND active = 1",
    )
    .bind(message)
    .bind(todo_id)
    .bind(connector_id)
    .execute(pool)
    .await?;
    if let Some(link) = links.get_mut(&(todo_id, connector_id)) {
        link.last_error = Some(message.to_string());
    }
    Ok(())
}

fn target_id(
    todo: &TodoRow,
    types: &HashMap<i64, Option<i64>>,
    default_connector: Option<i64>,
) -> Option<i64> {
    match todo.type_id {
        Some(type_id) => types.get(&type_id).copied().flatten(),
        None => default_connector,
    }
}

/// 對照上記的是下一次更新會送出的參數雜湊。建立成功後若有更新範本，以同一待辦渲染該範本。
fn hash_after_create(
    connector: &ConnectorRecord,
    fields: &TemplateFields,
    created: &Value,
) -> String {
    if let Some(update_args) = &connector.update_args
        && let Ok(rendered) = render_template(
            update_args,
            fields,
            &connector.status_map,
            TemplateKind::Update,
        )
    {
        return args_hash(&rendered);
    }
    args_hash(created)
}

async fn sync_todo(
    pool: &SqlitePool,
    connectors: &HashMap<i64, ConnectorRecord>,
    types: &HashMap<i64, Option<i64>>,
    default_connector: Option<i64>,
    links: &mut HashMap<(i64, i64), LinkState>,
    stats: &mut HashMap<i64, Counters>,
    todo: &TodoRow,
) -> Result<(), sqlx::Error> {
    let raw = target_id(todo, types, default_connector);
    let target = match raw {
        Some(id) => match connectors.get(&id) {
            Some(connector) if !connector.enabled => return Ok(()),
            Some(connector) => Some(connector.id),
            None => None,
        },
        None => None,
    };
    if let Some(active) = active_connector(links, todo.id)
        && Some(active) != target
    {
        set_inactive(pool, links, todo.id, active).await?;
    }
    let Some(connector_id) = target else {
        return Ok(());
    };
    let connector = &connectors[&connector_id];
    let linked = links
        .get(&(todo.id, connector_id))
        .is_some_and(|link| link.active);
    if !linked {
        create_todo(pool, links, stats, connector, todo).await
    } else if connector.update_tool.is_some() {
        update_todo(pool, links, stats, connector, todo).await
    } else {
        Ok(())
    }
}

async fn create_todo(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    stats: &mut HashMap<i64, Counters>,
    connector: &ConnectorRecord,
    todo: &TodoRow,
) -> Result<(), sqlx::Error> {
    if todo.status != "open" && todo.status != "doing" {
        return Ok(());
    }
    if status_unsynced(&connector.status_map, &todo.status) {
        return Ok(());
    }
    let mut fields = fields_of(todo);
    apply_param_values(&mut fields, connector, todo);
    if let Some(message) = missing_required_message(connector, &fields) {
        return record_missing_params(pool, links, todo.id, connector.id, &message).await;
    }
    let rendered = match render_template(
        &connector.create_args,
        &fields,
        &connector.status_map,
        TemplateKind::Create,
    ) {
        Ok(value) => value,
        Err(err) => {
            return record_create_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, &err.message),
            )
            .await;
        }
    };
    let called = call_remote_tool(
        &connector.url,
        &connector.token,
        &connector.create_tool,
        &rendered,
    )
    .await;
    let external_id = match called {
        Ok(output) if !output.is_error => {
            match extract_external_id(output.structured.as_ref(), &output.text, &connector.id_path)
            {
                Ok(id) => id,
                Err(err) => {
                    return record_create_failure(
                        pool,
                        links,
                        stats,
                        todo.id,
                        connector.id,
                        &scrubbed(&connector.token, &err.message),
                    )
                    .await;
                }
            }
        }
        Ok(output) => {
            let message = if output.text.is_empty() {
                "外部工具回報失敗"
            } else {
                output.text.as_str()
            };
            return record_create_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, message),
            )
            .await;
        }
        Err(err) => {
            return record_create_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, &err),
            )
            .await;
        }
    };
    fields.external_id = external_id.clone();
    let hash = hash_after_create(connector, &fields, &rendered);
    activate_link(pool, links, todo.id, connector.id, &external_id, &hash).await?;
    if let Some(counters) = stats.get_mut(&connector.id) {
        counters.successes += 1;
    }
    Ok(())
}

async fn update_todo(
    pool: &SqlitePool,
    links: &mut HashMap<(i64, i64), LinkState>,
    stats: &mut HashMap<i64, Counters>,
    connector: &ConnectorRecord,
    todo: &TodoRow,
) -> Result<(), sqlx::Error> {
    if status_unsynced(&connector.status_map, &todo.status) {
        return Ok(());
    }
    let (Some(tool), Some(template)) =
        (connector.update_tool.clone(), connector.update_args.clone())
    else {
        return Ok(());
    };
    let Some(external_id) = links
        .get(&(todo.id, connector.id))
        .and_then(|link| link.external_id.clone())
        .filter(|id| !id.is_empty())
    else {
        return Ok(());
    };
    let stored = links
        .get(&(todo.id, connector.id))
        .map(|link| link.args_hash.clone())
        .unwrap_or_default();
    let mut fields = fields_of(todo);
    fields.external_id = external_id;
    apply_param_values(&mut fields, connector, todo);
    if let Some(message) = missing_required_message(connector, &fields) {
        return record_missing_params(pool, links, todo.id, connector.id, &message).await;
    }
    let rendered = match render_template(
        &template,
        &fields,
        &connector.status_map,
        TemplateKind::Update,
    ) {
        Ok(value) => value,
        Err(err) => {
            return record_update_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, &err.message),
            )
            .await;
        }
    };
    let hash = args_hash(&rendered);
    if hash == stored {
        return Ok(());
    }
    let called = call_remote_tool(&connector.url, &connector.token, &tool, &rendered).await;
    match called {
        Ok(output) if !output.is_error => {
            let pushed = now_utc();
            sqlx::query(
                "UPDATE todo_sync_links SET args_hash = ?, last_push_at = ?, last_error = NULL \
                 WHERE todo_id = ? AND connector_id = ? AND active = 1",
            )
            .bind(&hash)
            .bind(&pushed)
            .bind(todo.id)
            .bind(connector.id)
            .execute(pool)
            .await?;
            if let Some(link) = links.get_mut(&(todo.id, connector.id)) {
                link.args_hash = hash;
                link.last_error = None;
            }
            if let Some(counters) = stats.get_mut(&connector.id) {
                counters.successes += 1;
            }
            Ok(())
        }
        Ok(output) => {
            let message = if output.text.is_empty() {
                "外部工具回報失敗"
            } else {
                output.text.as_str()
            };
            record_update_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, message),
            )
            .await
        }
        Err(err) => {
            record_update_failure(
                pool,
                links,
                stats,
                todo.id,
                connector.id,
                &scrubbed(&connector.token, &err),
            )
            .await
        }
    }
}

/// 一輪同步。不在本地新增或修改待辦時呼叫；單筆外部失敗不中斷其餘待辦。
/// 已 `request_stop` 時不再開始下一筆；進行中的那一次外部呼叫會跑完。已處理的計數仍寫入。
pub async fn run_once(pool: &SqlitePool, control: &SyncControl) -> Result<(), sqlx::Error> {
    let ud = UserDataStore::new(pool.clone());
    let connectors = ud.list_connectors().await.map_err(connector_db)?;
    let settings = ud.sync_settings().await?;
    let types = ud.list_todo_types().await?;
    // 含 done／cancelled，才能更新已對照的待辦，並略過沒有對照的已完成項目。
    let todos = ud.list_todos(None, 100_000).await?;
    let mut links = load_links(pool).await?;
    let type_connectors = types
        .iter()
        .map(|row| (row.id, row.connector_id))
        .collect::<HashMap<_, _>>();
    let connectors = connectors
        .into_iter()
        .map(|row| (row.id, row))
        .collect::<HashMap<_, _>>();
    let mut stats = connectors
        .values()
        .filter(|connector| connector.enabled)
        .map(|connector| (connector.id, Counters::default()))
        .collect::<HashMap<_, _>>();
    let started = now_utc();
    for todo in &todos {
        if control.stopped() {
            break;
        }
        sync_todo(
            pool,
            &connectors,
            &type_connectors,
            settings.default_connector_id,
            &mut links,
            &mut stats,
            todo,
        )
        .await?;
    }
    let ended = now_utc();
    for (connector_id, counters) in &stats {
        sqlx::query(
            "INSERT INTO todo_sync_runs \
             (connector_id, started_at, ended_at, successes, failures, last_error) \
             VALUES (?, ?, ?, ?, ?, ?) \
             ON CONFLICT(connector_id) DO UPDATE SET \
             started_at = excluded.started_at, ended_at = excluded.ended_at, \
             successes = excluded.successes, failures = excluded.failures, \
             last_error = excluded.last_error",
        )
        .bind(connector_id)
        .bind(&started)
        .bind(&ended)
        .bind(counters.successes)
        .bind(counters.failures)
        .bind(&counters.last_error)
        .execute(pool)
        .await?;
    }
    Ok(())
}

async fn read_interval(pool: &SqlitePool) -> i64 {
    let hours: Result<Option<i64>, _> =
        sqlx::query_scalar("SELECT interval_hours FROM todo_sync_settings WHERE id = 1")
            .fetch_optional(pool)
            .await;
    hours.ok().flatten().unwrap_or(3).clamp(1, 24)
}

async fn wait_pace(control: &SyncControl, delay: Duration) -> bool {
    let notified = control.wake.notified();
    tokio::pin!(notified);
    if control.stopped() {
        return false;
    }
    tokio::select! {
        _ = &mut notified => {}
        _ = tokio::time::sleep(delay) => {}
    }
    !control.stopped()
}

/// 啟動後先等首輪，之後每次等完都重讀 `interval_hours`。收工時停止等待，進行中的外部呼叫留到結束。
pub async fn run_sync_loop(control: Arc<SyncControl>, pool: SqlitePool) {
    if !wait_pace(&control, control.initial()).await {
        control.finish_shutdown().await;
        return;
    }
    loop {
        if control.stopped() {
            break;
        }
        if control.try_begin() {
            control.runs.fetch_add(1, Ordering::SeqCst);
            let guard = RunGuard(control.clone());
            if let Err(err) = run_once(&pool, &control).await {
                tracing::error!(%err, "外部同步這一輪沒有完成");
            }
            drop(guard);
        }
        if control.stopped() {
            break;
        }
        let hours = read_interval(&pool).await;
        let wait = control
            .hour_unit()
            .saturating_mul(u32::try_from(hours).unwrap_or(1));
        if !wait_pace(&control, wait).await {
            break;
        }
    }
    control.finish_shutdown().await;
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SyncConnectorStatus {
    pub id: i64,
    pub name: String,
    pub started_at: Option<String>,
    pub ended_at: Option<String>,
    pub successes: i64,
    pub failures: i64,
    pub last_error: Option<String>,
    pub pending: i64,
}

pub async fn load_sync_status(pool: &SqlitePool) -> Result<Vec<SyncConnectorStatus>, sqlx::Error> {
    let ud = UserDataStore::new(pool.clone());
    let connectors = ud.list_connectors().await.map_err(connector_db)?;
    let runs = sqlx::query(
        "SELECT connector_id, started_at, ended_at, successes, failures, last_error \
         FROM todo_sync_runs",
    )
    .fetch_all(pool)
    .await?;
    let mut by_id = HashMap::new();
    for row in runs {
        let id: i64 = row.get("connector_id");
        by_id.insert(id, row);
    }
    let pending_rows = sqlx::query(
        "SELECT connector_id, COUNT(*) AS pending FROM todo_sync_links \
         WHERE last_error IS NOT NULL AND (active = 1 OR (active = 0 AND external_id IS NULL)) \
         GROUP BY connector_id",
    )
    .fetch_all(pool)
    .await?;
    let mut pending = HashMap::new();
    for row in pending_rows {
        pending.insert(
            row.get::<i64, _>("connector_id"),
            row.get::<i64, _>("pending"),
        );
    }
    Ok(connectors
        .into_iter()
        .map(|connector| {
            let run = by_id.get(&connector.id);
            SyncConnectorStatus {
                id: connector.id,
                name: connector.name,
                started_at: run.and_then(|row| row.get("started_at")),
                ended_at: run.and_then(|row| row.get("ended_at")),
                successes: run.map(|row| row.get("successes")).unwrap_or(0),
                failures: run.map(|row| row.get("failures")).unwrap_or(0),
                last_error: run.and_then(|row| row.get("last_error")),
                pending: pending.get(&connector.id).copied().unwrap_or(0),
            }
        })
        .collect())
}

/// `raw` 是 UTC `YYYY-MM-DD HH:MM:SS`。回傳 `timezone` 的 `YYYY-MM-DD HH:MM`。
pub fn format_sync_time(raw: &str, timezone: &str) -> String {
    let Ok(naive) = NaiveDateTime::parse_from_str(raw, "%Y-%m-%d %H:%M:%S") else {
        return raw.to_string();
    };
    let tz: chrono_tz::Tz = timezone.parse().unwrap_or(chrono_tz::UTC);
    chrono::Utc
        .from_utc_datetime(&naive)
        .with_timezone(&tz)
        .format("%Y-%m-%d %H:%M")
        .to_string()
}

#[cfg(test)]
mod tests {
    use std::sync::atomic::{AtomicBool, Ordering};
    use std::sync::{Arc, Mutex};
    use std::time::Duration;

    use serde_json::json;
    use sqlx::Row;

    use super::*;
    use crate::db::store::Store;
    use crate::db::todo_sync::{ConnectorWrite, SyncSettings};
    use crate::db::userdata::{TodoClock, TodoDraft, TodoUpdate, UserDataStore};
    use crate::todo_sync::fake::{self, FakeMcp};
    use crate::todo_sync::template::StatusMap;

    fn sync_clock() -> TodoClock {
        TodoClock {
            timezone: "UTC".into(),
            now: chrono::Utc::now(),
        }
    }

    async fn setup() -> (UserDataStore, sqlx::SqlitePool) {
        let dir =
            std::env::temp_dir().join(format!("telebrain-sync-engine-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Store::connect(dir.join("t.db")).await.unwrap();
        let pool = store.pool().clone();
        (UserDataStore::new(pool.clone()), pool)
    }

    fn status_map(open: Option<&str>, cancelled: Option<&str>) -> StatusMap {
        StatusMap {
            open: open.map(str::to_string),
            doing: Some("進行中".to_string()),
            done: Some("已完成".to_string()),
            cancelled: cancelled.map(str::to_string),
        }
    }

    fn write_connector(
        name: &str,
        url: &str,
        token: &str,
        create_tool: &str,
        with_update: bool,
        map: StatusMap,
    ) -> ConnectorWrite {
        let update_args = json!({
            "task_id": "{{external_id}}",
            "name": "{{title}}",
            "status": "{{status}}"
        });
        ConnectorWrite {
            name: name.to_string(),
            enabled: true,
            url: url.to_string(),
            token: token.to_string(),
            create_tool: create_tool.to_string(),
            create_args: json!({"name": "{{title}}", "status": "{{status}}"}),
            id_path: "id".to_string(),
            update_tool: with_update.then(|| "create_task".to_string()),
            update_args: with_update.then_some(update_args),
            status_map: map,
            params: Vec::new(),
        }
    }

    async fn add_type(ud: &UserDataStore, name: &str, connector_id: i64) -> i64 {
        let id = ud.add_todo_type(name).await.unwrap();
        ud.update_todo_type(id, None, None, Some(Some(connector_id)))
            .await
            .unwrap();
        id
    }

    async fn add_todo(ud: &UserDataStore, title: &str, type_id: Option<i64>) -> i64 {
        ud.create_todo(TodoDraft {
            title: title.to_string(),
            content: String::new(),
            type_id,
            ..TodoDraft::default()
        })
        .await
        .unwrap()
    }

    async fn links(
        pool: &sqlx::SqlitePool,
        todo_id: i64,
    ) -> Vec<(i64, Option<String>, i64, Option<String>)> {
        let rows = sqlx::query(
            "SELECT connector_id, external_id, active, last_error FROM todo_sync_links \
             WHERE todo_id = ? ORDER BY connector_id",
        )
        .bind(todo_id)
        .fetch_all(pool)
        .await
        .unwrap();
        rows.into_iter()
            .map(|row| {
                (
                    row.get("connector_id"),
                    row.get("external_id"),
                    row.get("active"),
                    row.get("last_error"),
                )
            })
            .collect()
    }

    fn tool_calls(fake: &FakeMcp, name: &str) -> Vec<String> {
        fake.bodies
            .lock()
            .unwrap()
            .iter()
            .filter(|body| body.contains("tools/call") && body.contains(name))
            .cloned()
            .collect()
    }

    #[tokio::test]
    async fn missing_required_param_holds_push_until_filled() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let mut write = write_connector(
            "Notion",
            &fake.url,
            "secret-token",
            "create_task",
            false,
            status_map(Some("未開始"), None),
        );
        write.params = vec![crate::db::todo_sync::ConnectorParam {
            name: "assignee".to_string(),
            label: "指派人".to_string(),
            description: String::new(),
            required: true,
            default: None,
        }];
        write.create_args = json!({"name": "{{title}}", "assignee": "{{param.assignee}}"});
        let connector = ud.insert_connector(&write).await.unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let held = add_todo(&ud, "報價單", Some(type_id)).await;
        let other = add_todo(&ud, "另一筆", Some(type_id)).await;
        sqlx::query("UPDATE todos SET params = ? WHERE id = ?")
            .bind(r#"{"assignee":"wynne"}"#)
            .bind(other)
            .execute(&pool)
            .await
            .unwrap();

        run_once(&pool, &SyncControl::production()).await.unwrap();

        let calls = tool_calls(&fake, "create_task");
        assert!(
            calls.iter().all(|body| !body.contains("報價單")),
            "缺值不應呼叫工具：{calls:?}"
        );
        assert!(
            calls.iter().any(|body| body.contains("另一筆")),
            "其他待辦仍應推送：{calls:?}"
        );
        let held_links = links(&pool, held).await;
        assert_eq!(held_links.len(), 1);
        assert!(held_links[0].1.is_none(), "不應建立外部編號");
        assert_eq!(held_links[0].3.as_deref(), Some("缺少參數：指派人"));

        sqlx::query("UPDATE todos SET params = ? WHERE id = ?")
            .bind(r#"{"assignee":"wynne"}"#)
            .bind(held)
            .execute(&pool)
            .await
            .unwrap();
        run_once(&pool, &SyncControl::production()).await.unwrap();

        let calls = tool_calls(&fake, "create_task");
        assert!(
            calls
                .iter()
                .any(|body| body.contains("報價單") && body.contains("wynne")),
            "補值後應推送：{calls:?}"
        );
        let held_links = links(&pool, held).await;
        assert!(held_links[0].1.is_some(), "補值後應有外部編號");
        assert!(held_links[0].3.is_none(), "錯誤應清除：{held_links:?}");
    }

    #[tokio::test]
    async fn missing_required_params_join_labels() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let mut write = write_connector(
            "Notion",
            &fake.url,
            "secret-token",
            "create_task",
            false,
            status_map(Some("未開始"), None),
        );
        write.params = vec![
            crate::db::todo_sync::ConnectorParam {
                name: "assignee".to_string(),
                label: "指派人".to_string(),
                description: String::new(),
                required: true,
                default: None,
            },
            crate::db::todo_sync::ConnectorParam {
                name: "project".to_string(),
                label: "專案".to_string(),
                description: String::new(),
                required: true,
                default: None,
            },
        ];
        write.create_args = json!({"name": "{{title}}"});
        let connector = ud.insert_connector(&write).await.unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let held = add_todo(&ud, "報價單", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let calls = tool_calls(&fake, "create_task");
        assert!(calls.is_empty(), "{calls:?}");
        let held_links = links(&pool, held).await;
        assert_eq!(held_links[0].3.as_deref(), Some("缺少參數：指派人、專案"));
    }

    #[tokio::test]
    async fn sync_run_creates_open_and_doing_once_and_skips_without_target() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "secret-token",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let open_id = add_todo(&ud, "報價單", Some(type_id)).await;
        let doing_id = add_todo(&ud, "進行中的事", Some(type_id)).await;
        ud.update_todo(
            doing_id,
            TodoUpdate {
                status: Some("doing".to_string()),
                ..TodoUpdate::default()
            },
            &sync_clock(),
        )
        .await
        .unwrap();
        let untargeted = add_todo(&ud, "沒有類型", None).await;

        run_once(&pool, &SyncControl::production()).await.unwrap();

        let open = links(&pool, open_id).await;
        assert_eq!(open.len(), 1, "應有一筆對照: {open:?}");
        assert_eq!(open[0].0, connector);
        assert_eq!(open[0].1.as_deref(), Some("ext-9"));
        assert_eq!(open[0].2, 1);
        let doing = links(&pool, doing_id).await;
        assert_eq!(doing.len(), 1);
        assert_eq!(doing[0].2, 1);
        assert!(links(&pool, untargeted).await.is_empty());
        assert_eq!(tool_calls(&fake, "create_task").len(), 2);

        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert_eq!(
            tool_calls(&fake, "create_task").len(),
            2,
            "沒變的待辦不應再呼叫"
        );
    }

    #[tokio::test]
    async fn sync_run_uses_default_connector_when_todo_has_no_type() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "預設",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        ud.save_sync_settings(&SyncSettings {
            interval_hours: 3,
            default_connector_id: Some(connector),
        })
        .await
        .unwrap();
        let id = add_todo(&ud, "沒有類型但有預設", None).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let rows = links(&pool, id).await;
        assert_eq!(rows.len(), 1);
        assert_eq!(rows[0].1.as_deref(), Some("ext-9"));
        assert_eq!(rows[0].2, 1);
    }

    #[tokio::test]
    async fn sync_run_updates_done_todo_with_mapped_status() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let id = add_todo(&ud, "寫週報", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("done".to_string()),
                ..TodoUpdate::default()
            },
            &sync_clock(),
        )
        .await
        .unwrap();
        fake.bodies.lock().unwrap().clear();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let calls = tool_calls(&fake, "create_task");
        assert_eq!(calls.len(), 1, "完成應呼叫更新: {calls:?}");
        assert!(calls[0].contains("已完成"), "{}", calls[0]);
    }

    #[tokio::test]
    async fn sync_run_moves_type_without_calling_the_old_connector() {
        let a = fake::start().await;
        let b = fake::start().await;
        let (ud, pool) = setup().await;
        let a_id = ud
            .insert_connector(&write_connector(
                "A",
                &a.url,
                "tok-a",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let b_id = ud
            .insert_connector(&write_connector(
                "B",
                &b.url,
                "tok-b",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", a_id).await;
        let todo = add_todo(&ud, "改去別的連接器", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert_eq!(tool_calls(&a, "create_task").len(), 1);
        ud.update_todo_type(type_id, None, None, Some(Some(b_id)))
            .await
            .unwrap();
        a.bodies.lock().unwrap().clear();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert!(
            tool_calls(&a, "create_task").is_empty(),
            "舊連接器不應再被呼叫"
        );
        assert_eq!(tool_calls(&b, "create_task").len(), 1);
        let rows = links(&pool, todo).await;
        let old = rows.iter().find(|row| row.0 == a_id).unwrap();
        let new = rows.iter().find(|row| row.0 == b_id).unwrap();
        assert_eq!(old.2, 0, "舊對照應停用: {rows:?}");
        assert_eq!(new.2, 1, "新對照應啟用: {rows:?}");
        assert_eq!(new.1.as_deref(), Some("ext-9"));
    }

    #[tokio::test]
    async fn sync_run_does_not_create_done_todo_without_a_link() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let id = add_todo(&ud, "早就做完", Some(type_id)).await;
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("done".to_string()),
                ..TodoUpdate::default()
            },
            &sync_clock(),
        )
        .await
        .unwrap();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert!(tool_calls(&fake, "create_task").is_empty());
        assert!(links(&pool, id).await.is_empty());
    }

    #[tokio::test]
    async fn sync_run_retries_failed_create_on_the_next_run() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "missing-tool",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let id = add_todo(&ud, "稍後重試的待辦", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let failed = links(&pool, id).await;
        assert_eq!(failed.len(), 1, "失敗應留下待重試: {failed:?}");
        assert_eq!(failed[0].2, 0);
        assert!(failed[0].3.is_some(), "{failed:?}");
        sqlx::query("UPDATE todo_connectors SET create_tool = 'create_task' WHERE id = ?")
            .bind(connector)
            .execute(&pool)
            .await
            .unwrap();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let ok = links(&pool, id).await;
        assert_eq!(ok[0].1.as_deref(), Some("ext-9"), "{ok:?}");
        assert_eq!(ok[0].2, 1);
        assert!(ok[0].3.is_none(), "{ok:?}");
    }

    #[tokio::test]
    async fn sync_run_one_failure_does_not_stop_the_other() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                true,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let bad = add_todo(&ud, "這筆失敗", Some(type_id)).await;
        let good = add_todo(&ud, "這筆成功", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let bad_rows = links(&pool, bad).await;
        assert_eq!(bad_rows[0].2, 0);
        assert!(bad_rows[0].3.is_some());
        let good_rows = links(&pool, good).await;
        assert_eq!(good_rows[0].1.as_deref(), Some("ext-9"));
        assert_eq!(good_rows[0].2, 1);
    }

    #[tokio::test]
    async fn sync_run_skips_status_mapped_to_null() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                true,
                status_map(None, None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let open_id = add_todo(&ud, "未開始不同步", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert!(
            tool_calls(&fake, "create_task").is_empty(),
            "open 對應 null 不建立"
        );
        assert!(links(&pool, open_id).await.is_empty());

        sqlx::query("UPDATE todo_connectors SET status_map = ? WHERE id = ?")
            .bind(r#"{"open":"未開始","doing":"進行中","done":"已完成","cancelled":null}"#)
            .bind(connector)
            .execute(&pool)
            .await
            .unwrap();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert_eq!(links(&pool, open_id).await[0].2, 1);
        ud.update_todo(
            open_id,
            TodoUpdate {
                status: Some("cancelled".to_string()),
                ..TodoUpdate::default()
            },
            &sync_clock(),
        )
        .await
        .unwrap();
        fake.bodies.lock().unwrap().clear();
        run_once(&pool, &SyncControl::production()).await.unwrap();
        assert!(
            tool_calls(&fake, "create_task").is_empty(),
            "cancelled 對應 null 不更新"
        );
    }

    #[tokio::test]
    async fn sync_run_does_not_block_local_todo_create() {
        let fake = fake::start().await;
        fake.hold_calls();
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        add_todo(&ud, "同步中", Some(type_id)).await;
        let pool2 = pool.clone();
        let running =
            tokio::spawn(async move { run_once(&pool2, &SyncControl::production()).await });
        tokio::time::timeout(Duration::from_secs(2), fake.wait_entered())
            .await
            .expect("同步應進入外部呼叫");
        let created = tokio::time::timeout(
            Duration::from_secs(1),
            add_todo(&ud, "本地仍可新增", Some(type_id)),
        )
        .await
        .expect("本地新增不應被同步擋住");
        assert!(created > 0);
        fake.release_calls();
        running.await.unwrap().unwrap();
    }

    #[tokio::test(flavor = "current_thread")]
    async fn sync_run_error_and_log_omit_the_token() {
        let token = "sync-token-zz99";
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                token,
                "leak",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let id = add_todo(&ud, "不要留下 token", Some(type_id)).await;
        let logs = Arc::new(Mutex::new(String::new()));
        let writer = logs.clone();
        let subscriber = tracing_subscriber::fmt()
            .with_max_level(tracing::Level::INFO)
            .with_ansi(false)
            .with_writer(move || LogWriter(writer.clone()))
            .finish();
        let _guard = tracing::subscriber::set_default(subscriber);
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let rows = links(&pool, id).await;
        let error = rows[0].3.clone().unwrap_or_default();
        let recorded = logs.lock().unwrap().clone();
        assert!(!error.contains(token), "{error}");
        assert!(!recorded.contains(token), "{recorded}");
        assert!(!error.is_empty());
    }

    struct LogWriter(Arc<Mutex<String>>);

    impl std::io::Write for LogWriter {
        fn write(&mut self, data: &[u8]) -> std::io::Result<usize> {
            self.0
                .lock()
                .expect("log")
                .push_str(&String::from_utf8_lossy(data));
            Ok(data.len())
        }

        fn flush(&mut self) -> std::io::Result<()> {
            Ok(())
        }
    }

    #[tokio::test]
    async fn sync_status_reports_partial_failure() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        add_todo(&ud, "成功一", Some(type_id)).await;
        add_todo(&ud, "成功二", Some(type_id)).await;
        add_todo(&ud, "這筆失敗", Some(type_id)).await;
        run_once(&pool, &SyncControl::production()).await.unwrap();
        let status = load_sync_status(&pool).await.unwrap();
        let row = status.iter().find(|item| item.id == connector).unwrap();
        assert_eq!(row.successes, 2, "{row:?}");
        assert_eq!(row.failures, 1, "{row:?}");
        assert!(
            row.last_error.as_deref().unwrap_or("").contains("建立失敗"),
            "{row:?}"
        );
        assert_eq!(row.pending, 1, "{row:?}");
        assert!(row.started_at.is_some() && row.ended_at.is_some());
    }

    #[test]
    fn sync_time_uses_scheduler_timezone() {
        assert_eq!(
            format_sync_time("2026-11-17 15:20:00", "Asia/Taipei"),
            "2026-11-17 23:20"
        );
    }

    #[test]
    fn production_pace_is_five_minutes_then_hours() {
        assert_eq!(production_initial(), Duration::from_secs(5 * 60));
        assert_eq!(production_hour(), Duration::from_secs(60 * 60));
    }

    #[tokio::test]
    async fn sync_loop_waits_initial_delay_then_interval_from_settings() {
        let fake = fake::start().await;
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        add_todo(&ud, "排程", Some(type_id)).await;
        ud.save_sync_settings(&SyncSettings {
            interval_hours: 2,
            default_connector_id: None,
        })
        .await
        .unwrap();
        let control = SyncControl::production();
        control.set_pace(Duration::from_millis(80), Duration::from_millis(800));
        let running = control.clone();
        let loop_pool = pool.clone();
        let handle = tokio::spawn(async move { run_sync_loop(running, loop_pool).await });
        tokio::time::sleep(Duration::from_millis(30)).await;
        assert_eq!(control.runs(), 0, "首輪要等初始延遲");
        tokio::time::sleep(Duration::from_millis(1200)).await;
        assert_eq!(control.runs(), 1, "初始延遲後應跑一輪");
        tokio::time::sleep(Duration::from_millis(1800)).await;
        assert!(
            control.runs() >= 2,
            "間隔應依 interval_hours=2 再跑，實際 {}",
            control.runs()
        );
        control.request_stop();
        tokio::time::timeout(Duration::from_secs(2), handle)
            .await
            .expect("收工應停止等待")
            .unwrap();
    }

    #[tokio::test]
    async fn sync_loop_stop_waits_for_the_inflight_call() {
        let fake = fake::start().await;
        fake.hold_calls();
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        add_todo(&ud, "進行中的外部呼叫", Some(type_id)).await;
        let control = SyncControl::production();
        control.set_pace(Duration::from_millis(20), Duration::from_secs(3600));
        let finished = Arc::new(AtomicBool::new(false));
        let flag = finished.clone();
        let running = control.clone();
        let handle = tokio::spawn(async move {
            run_sync_loop(running, pool).await;
            flag.store(true, Ordering::SeqCst);
        });
        tokio::time::timeout(Duration::from_secs(2), fake.wait_entered())
            .await
            .expect("應進入外部呼叫");
        control.request_stop();
        tokio::time::sleep(Duration::from_millis(200)).await;
        assert!(
            !finished.load(Ordering::SeqCst),
            "進行中的外部呼叫不應被收工中斷"
        );
        fake.release_calls();
        tokio::time::timeout(Duration::from_secs(2), handle)
            .await
            .expect("外部呼叫結束後迴圈才離開")
            .unwrap();
    }

    #[tokio::test]
    async fn sync_loop_stop_finishes_only_the_inflight_call() {
        let fake = fake::start().await;
        fake.hold_calls();
        let (ud, pool) = setup().await;
        let connector = ud
            .insert_connector(&write_connector(
                "A",
                &fake.url,
                "tok",
                "create_task",
                false,
                status_map(Some("未開始"), None),
            ))
            .await
            .unwrap();
        let type_id = add_type(&ud, "工作", connector).await;
        let first = add_todo(&ud, "第一筆", Some(type_id)).await;
        let second = add_todo(&ud, "第二筆", Some(type_id)).await;
        let control = SyncControl::production();
        control.set_pace(Duration::from_millis(20), Duration::from_secs(3600));
        let running = control.clone();
        let loop_pool = pool.clone();
        let handle = tokio::spawn(async move { run_sync_loop(running, loop_pool).await });
        tokio::time::timeout(Duration::from_secs(2), fake.wait_entered())
            .await
            .expect("應進入第一筆外部呼叫");
        control.request_stop();
        fake.release_calls();
        tokio::time::timeout(Duration::from_secs(2), handle)
            .await
            .expect("第一筆結束後迴圈應退出")
            .unwrap();
        let calls = tool_calls(&fake, "create_task");
        assert_eq!(calls.len(), 1, "收工後不應再呼叫後續待辦: {calls:?}");
        assert_eq!(links(&pool, first).await.len(), 1);
        assert!(
            links(&pool, second).await.is_empty(),
            "未處理的待辦留待下一輪"
        );
        let status = load_sync_status(&pool).await.unwrap();
        let row = status.iter().find(|item| item.id == connector).unwrap();
        assert_eq!(row.successes, 1, "已完成的計數仍要寫入: {row:?}");
    }
}
