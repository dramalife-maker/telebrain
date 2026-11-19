//! MCP server 那一側的 DB 存取：todos / schedules（完整 CRUD）/ projects（唯讀）/
//! project_proposals。
//!
//! 對應 Python 版 `db/userdata.py`。Python 版對 telebrain 主行程與 MCP server
//! 分別開一條 sqlite3 連線，是因為兩者是不同 process；Rust 版把 MCP server
//! 跑在同一個 tokio runtime 裡（見 `mcp/server.rs` 的說明），所以這裡直接共用
//! `db/store.rs` 開好的同一個 sqlx pool，不再另外 connect 一次。

use chrono::{DateTime, Utc};
use sqlx::Row;
use sqlx::sqlite::SqlitePool;

use super::store::{FollowupRow, ScheduleRow, followup_from_row, schedule_from_row};
use crate::schedules::{BadSchedule, SQLITE_FORMAT, next_after};

/// 全域寫入時強制 thread 也為 NULL；有 chat 時保留 thread（可為 None＝該 chat 的 General）。
fn normalize_memory_scope<'a>(
    chat_id: Option<&'a str>,
    thread_id: Option<&'a str>,
) -> (Option<&'a str>, Option<&'a str>) {
    match chat_id {
        None => (None, None),
        Some(cid) => (Some(cid), thread_id),
    }
}

fn memory_row_from(r: sqlx::sqlite::SqliteRow) -> MemoryRow {
    let chat_id: Option<String> = r.get("chat_id");
    MemoryRow {
        id: r.get("id"),
        content: r.get("content"),
        is_global: chat_id.is_none(),
        message_thread_id: r.get("message_thread_id"),
        chat_id,
    }
}

fn memory_visible_to(
    mem: &MemoryRow,
    viewer_chat_id: Option<&str>,
    viewer_thread_id: Option<&str>,
) -> bool {
    if mem.is_global {
        return true;
    }
    mem.chat_id.as_deref() == viewer_chat_id && mem.message_thread_id.as_deref() == viewer_thread_id
}

pub const TODO_TITLE_MAX_CHARS: usize = 200;
pub const TODO_PARAM_VALUE_MAX_CHARS: usize = 500;
pub const TODO_PARAM_MAX_KEYS: usize = 20;

/// 把 patch 合併進既有參數。空字串刪除該鍵。超過上限時不回傳可寫入的結果。
pub fn merge_todo_params(
    current: Option<&str>,
    patch: &std::collections::HashMap<String, String>,
) -> Result<serde_json::Map<String, serde_json::Value>, String> {
    let mut map =
        match current.and_then(|text| serde_json::from_str::<serde_json::Value>(text).ok()) {
            Some(serde_json::Value::Object(existing)) => existing,
            _ => serde_json::Map::new(),
        };
    for (key, value) in patch {
        if value.is_empty() {
            map.remove(key);
            continue;
        }
        if value.chars().count() > TODO_PARAM_VALUE_MAX_CHARS {
            return Err(format!("參數值不可超過 {TODO_PARAM_VALUE_MAX_CHARS} 字"));
        }
        map.insert(key.clone(), serde_json::Value::String(value.clone()));
    }
    if map.len() > TODO_PARAM_MAX_KEYS {
        return Err(format!("參數最多 {TODO_PARAM_MAX_KEYS} 個"));
    }
    Ok(map)
}

macro_rules! todo_sql {
    ($tail:literal) => {
        concat!(
            "SELECT t.id, t.title, t.content, t.status, t.due_at, t.start_at, \
             t.type_id, y.name AS type_name, t.completed_at, t.source_type, t.source, t.params \
             FROM todos t LEFT JOIN todo_types y ON y.id = t.type_id ",
            $tail
        )
    };
}

fn todo_from_row(row: sqlx::sqlite::SqliteRow) -> TodoRow {
    TodoRow {
        id: row.get("id"),
        title: row.get("title"),
        content: row.get("content"),
        status: row.get("status"),
        due_at: row.get("due_at"),
        start_at: row.get("start_at"),
        type_id: row.get("type_id"),
        type_name: row.get("type_name"),
        completed_at: row.get("completed_at"),
        source_type: row.get("source_type"),
        source: row.get("source"),
        params: row.get("params"),
    }
}

fn clean_todo_title(title: &str) -> Result<String, TodoWriteError> {
    let title = title.trim();
    if title.is_empty() {
        return Err(TodoWriteError::BlankTitle);
    }
    if title.chars().count() > TODO_TITLE_MAX_CHARS {
        return Err(TodoWriteError::TitleTooLong);
    }
    Ok(title.to_string())
}

fn blank_to_none(value: Option<&str>) -> Option<String> {
    value
        .map(str::trim)
        .filter(|text| !text.is_empty())
        .map(str::to_string)
}

fn normalize_todo_when(value: Option<&str>) -> Result<Option<String>, TodoWriteError> {
    let Some(value) = value.map(str::trim).filter(|text| !text.is_empty()) else {
        return Ok(None);
    };
    if !crate::schedules::is_valid_todo_due_at(value) {
        return Err(TodoWriteError::BadDate);
    }
    Ok(Some(value.to_string()))
}

fn is_todo_status(status: &str) -> bool {
    matches!(status, "open" | "doing" | "done" | "cancelled")
}

/// 從其他狀態變成 `doing` 且開始時間為空時，填入 `clock` 的本地分鐘。
/// 已有開始時間不變；離開 `doing` 不清除。自動填入的值不經開始與期限的先後檢查。
fn start_when_becoming_doing(
    previous_status: &str,
    next_status: &str,
    start_at: Option<String>,
    clock: &TodoClock,
) -> Result<Option<String>, TodoWriteError> {
    let empty = start_at.as_deref().unwrap_or("").trim().is_empty();
    if next_status == "doing" && previous_status != "doing" && empty {
        let local = crate::schedules::local_minute(&clock.timezone, clock.now)
            .map_err(|_| TodoWriteError::BadTimezone)?;
        return Ok(Some(local));
    }
    if empty { Ok(None) } else { Ok(start_at) }
}

/// 任一邊沒有時間時只比日期。
fn start_after_due(start: &str, due: &str) -> bool {
    let (start_date, start_time) = crate::schedules::parse_todo_due_at(start);
    let (due_date, due_time) = crate::schedules::parse_todo_due_at(due);
    let (Some(start_date), Some(due_date)) = (start_date, due_date) else {
        return false;
    };
    if start_date != due_date {
        return start_date > due_date;
    }
    match (start_time, due_time) {
        (Some(start_time), Some(due_time)) => start_time > due_time,
        _ => false,
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TodoRow {
    pub id: i64,
    pub title: String,
    pub content: String,
    pub status: String,
    pub due_at: Option<String>,
    pub start_at: Option<String>,
    pub type_id: Option<i64>,
    pub type_name: Option<String>,
    pub completed_at: Option<String>,
    pub source_type: Option<String>,
    pub source: Option<String>,
    /// JSON 物件。鍵是參數名稱，值是字串。`None` 表示尚未寫過。
    pub params: Option<String>,
}

impl TodoRow {
    /// 顯示標題。title 為空時用 content。
    pub fn display_title(&self) -> &str {
        let title = self.title.trim();
        if title.is_empty() {
            self.content.as_str()
        } else {
            title
        }
    }
}

/// 新待辦。title 必填；content 可為空字串。
#[derive(Debug, Clone, Default)]
pub struct TodoDraft {
    pub title: String,
    pub content: String,
    pub type_id: Option<i64>,
    pub start_at: Option<String>,
    pub due_at: Option<String>,
    pub source_type: Option<String>,
    pub source: Option<String>,
}

/// 狀態變成 `doing` 且開始時間為空時，用來填本地 `YYYY-MM-DD HH:MM`。
#[derive(Debug, Clone)]
pub struct TodoClock {
    pub timezone: String,
    pub now: DateTime<Utc>,
}

/// 部分更新。外層 None 表示不改；內層 None 表示清除。
#[derive(Debug, Clone, Default)]
pub struct TodoUpdate {
    pub title: Option<String>,
    pub content: Option<Option<String>>,
    pub type_id: Option<Option<i64>>,
    pub start_at: Option<Option<String>>,
    pub due_at: Option<Option<String>>,
    pub status: Option<String>,
}

#[derive(Debug)]
pub enum TodoWriteError {
    BlankTitle,
    TitleTooLong,
    BadDate,
    StartAfterDue,
    BadTimezone,
    UnknownType,
    InvalidStatus,
    NotFound,
    Db(sqlx::Error),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct MemoryRow {
    pub id: i64,
    pub content: String,
    pub chat_id: Option<String>,
    pub message_thread_id: Option<String>,
    pub is_global: bool,
}

/// 明確長期記憶寫入上限（程式常數，非 config）。
pub const MEMORY_MAX_CHARS: usize = 1200;
pub const MEMORY_MAX_COUNT: i64 = 100;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum MemoryAddError {
    Empty,
    TooLong,
    AtLimit,
    Db(String),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum MemoryUpdateError {
    Empty,
    TooLong,
    NotFound,
    Db(String),
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ProjectListingRow {
    pub id: i64,
    pub name: String,
    pub path: String,
    pub writable: bool,
    pub description: String,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ProjectRef {
    pub id: i64,
    pub name: String,
    pub path: String,
    pub writable: bool,
}

/// `schedule_edit` 部分更新用；每個欄位 `None` = 不動，`Some(_)` = 設成這個值
/// （`project_id`/`agent_type`/`agent_model`/`message_thread_id` 用巢狀 `Option`
/// 表達「設成 NULL」跟「不動」的差異）。
#[derive(Debug, Clone, Default)]
pub struct ScheduleUpdate {
    pub title: Option<String>,
    pub kind: Option<String>,
    pub prompt: Option<String>,
    pub cron: Option<String>,
    pub is_recurring: Option<bool>,
    pub next_run: Option<String>,
    pub chat_id: Option<String>,
    pub message_thread_id: Option<Option<String>>,
    pub sphere: Option<String>,
    pub project_id: Option<Option<i64>>,
    pub agent_type: Option<Option<String>>,
    pub agent_model: Option<Option<String>>,
}

impl ScheduleUpdate {
    fn is_empty(&self) -> bool {
        self.title.is_none()
            && self.kind.is_none()
            && self.prompt.is_none()
            && self.cron.is_none()
            && self.is_recurring.is_none()
            && self.next_run.is_none()
            && self.chat_id.is_none()
            && self.message_thread_id.is_none()
            && self.sphere.is_none()
            && self.project_id.is_none()
            && self.agent_type.is_none()
            && self.agent_model.is_none()
    }
}

/// `pause_schedule` 的結果。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum SchedulePause {
    Paused,
    AlreadyPaused,
    Done,
    NotFound,
}

/// `resume_schedule` 的結果。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum ScheduleResume {
    /// 已恢復，帶新的 `next_run`。
    Resumed(String),
    /// 本來就沒有暫停，帶目前的 `next_run`。
    NotPaused(Option<String>),
    Done,
    NotFound,
    /// 一次性排程的時間已過，維持暫停。
    Expired,
    /// 排程規格無法解析。
    Bad(String),
}

/// 一次性排程恢復時時間已過的錯誤訊息。
pub const SCHEDULE_EXPIRED_MESSAGE: &str = "這個一次性排程的時間已過，請先修改時間";

pub struct UserDataStore {
    pool: SqlitePool,
}

impl UserDataStore {
    pub fn new(pool: SqlitePool) -> Self {
        Self { pool }
    }

    pub fn pool(&self) -> &SqlitePool {
        &self.pool
    }

    // ---- todos ----

    pub async fn add_todo(&self, content: &str, due_at: Option<&str>) -> sqlx::Result<i64> {
        sqlx::query_scalar("INSERT INTO todos (content, due_at) VALUES (?, ?) RETURNING id")
            .bind(content)
            .bind(due_at)
            .fetch_one(&self.pool)
            .await
    }

    /// 新增帶標題的待辦。空白標題拒絕寫入。
    pub async fn create_todo(&self, draft: TodoDraft) -> Result<i64, TodoWriteError> {
        let title = clean_todo_title(&draft.title)?;
        let content = draft.content.trim().to_string();
        let start_at = normalize_todo_when(draft.start_at.as_deref())?;
        let due_at = normalize_todo_when(draft.due_at.as_deref())?;
        if let (Some(start), Some(due)) = (start_at.as_deref(), due_at.as_deref())
            && start_after_due(start, due)
        {
            return Err(TodoWriteError::StartAfterDue);
        }
        if let Some(type_id) = draft.type_id {
            self.require_todo_type(type_id).await?;
        }
        let source_type = blank_to_none(draft.source_type.as_deref());
        let source = blank_to_none(draft.source.as_deref());
        sqlx::query_scalar(
            "INSERT INTO todos (title, content, type_id, start_at, due_at, source_type, source) \
             VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id",
        )
        .bind(title)
        .bind(content)
        .bind(draft.type_id)
        .bind(start_at)
        .bind(due_at)
        .bind(source_type)
        .bind(source)
        .fetch_one(&self.pool)
        .await
        .map_err(TodoWriteError::Db)
    }

    pub async fn replace_todo_params(
        &self,
        todo_id: i64,
        params: &serde_json::Map<String, serde_json::Value>,
    ) -> Result<(), TodoWriteError> {
        let stored = if params.is_empty() {
            None
        } else {
            Some(serde_json::Value::Object(params.clone()).to_string())
        };
        let result =
            sqlx::query("UPDATE todos SET params = ?, updated_at = datetime('now') WHERE id = ?")
                .bind(stored)
                .bind(todo_id)
                .execute(&self.pool)
                .await
                .map_err(TodoWriteError::Db)?;
        if result.rows_affected() == 0 {
            return Err(TodoWriteError::NotFound);
        }
        Ok(())
    }

    pub async fn get_todo(&self, todo_id: i64) -> sqlx::Result<Option<TodoRow>> {
        let row = sqlx::query(todo_sql!("WHERE t.id = ?"))
            .bind(todo_id)
            .fetch_optional(&self.pool)
            .await?;
        Ok(row.map(todo_from_row))
    }

    /// 改標題、內文、類型、時間或狀態。驗證失敗時不寫入。
    /// `clock` 只在狀態變成 `doing` 且開始時間為空時使用。
    pub async fn update_todo(
        &self,
        todo_id: i64,
        patch: TodoUpdate,
        clock: &TodoClock,
    ) -> Result<(), TodoWriteError> {
        let Some(current) = self.get_todo(todo_id).await.map_err(TodoWriteError::Db)? else {
            return Err(TodoWriteError::NotFound);
        };
        let title = match patch.title {
            Some(title) => clean_todo_title(&title)?,
            None => current.title.clone(),
        };
        let content = match patch.content {
            Some(value) => value.unwrap_or_default().trim().to_string(),
            None => current.content.clone(),
        };
        let type_id = match patch.type_id {
            Some(value) => value,
            None => current.type_id,
        };
        let start_at = match patch.start_at {
            Some(value) => normalize_todo_when(value.as_deref())?,
            None => current.start_at.clone(),
        };
        let due_at = match patch.due_at {
            Some(value) => normalize_todo_when(value.as_deref())?,
            None => current.due_at.clone(),
        };
        let status = match patch.status {
            Some(status) if is_todo_status(&status) => status,
            Some(_) => return Err(TodoWriteError::InvalidStatus),
            None => current.status.clone(),
        };
        if let (Some(start), Some(due)) = (start_at.as_deref(), due_at.as_deref())
            && start_after_due(start, due)
        {
            return Err(TodoWriteError::StartAfterDue);
        }
        let start_at = start_when_becoming_doing(&current.status, &status, start_at, clock)?;
        if let Some(type_id) = type_id {
            self.require_todo_type(type_id).await?;
        }
        let completed_mode = if status == "done" && current.status == "done" {
            "keep"
        } else if status == "done" {
            "now"
        } else {
            "clear"
        };
        sqlx::query(
            "UPDATE todos SET title = ?, content = ?, type_id = ?, start_at = ?, due_at = ?, \
             status = ?, completed_at = CASE WHEN ? = 'keep' THEN completed_at \
             WHEN ? = 'now' THEN datetime('now') ELSE NULL END, updated_at = datetime('now') \
             WHERE id = ?",
        )
        .bind(title)
        .bind(content)
        .bind(type_id)
        .bind(start_at)
        .bind(due_at)
        .bind(status)
        .bind(completed_mode)
        .bind(completed_mode)
        .bind(todo_id)
        .execute(&self.pool)
        .await
        .map_err(TodoWriteError::Db)?;
        Ok(())
    }

    pub async fn list_todos(&self, status: Option<&str>, limit: i64) -> sqlx::Result<Vec<TodoRow>> {
        let rows = match status {
            Some(status) => {
                sqlx::query(todo_sql!(
                    "WHERE t.status = ? ORDER BY t.due_at IS NULL, t.due_at, t.id LIMIT ?"
                ))
                .bind(status)
                .bind(limit)
                .fetch_all(&self.pool)
                .await?
            }
            None => {
                sqlx::query(todo_sql!(
                    "ORDER BY t.due_at IS NULL, t.due_at, t.id LIMIT ?"
                ))
                .bind(limit)
                .fetch_all(&self.pool)
                .await?
            }
        };
        Ok(rows.into_iter().map(todo_from_row).collect())
    }

    /// 列出 status 為 open 或 doing 的待辦。
    pub async fn list_active_todos(&self, limit: i64) -> sqlx::Result<Vec<TodoRow>> {
        let rows = sqlx::query(todo_sql!(
            "WHERE t.status IN ('open', 'doing') \
             ORDER BY t.due_at IS NULL, t.due_at, t.id LIMIT ?"
        ))
        .bind(limit)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(todo_from_row).collect())
    }

    /// status 為 done 且 completed_at 非空白。completed_at 是 UTC 的 `YYYY-MM-DD HH:MM:SS`。
    /// 依 completed_at 由新到舊，相同時間再依 id 由大到小。
    pub async fn list_done_todos_with_completed_at(&self) -> sqlx::Result<Vec<TodoRow>> {
        let rows = sqlx::query(todo_sql!(
            "WHERE t.status = 'done' AND t.completed_at IS NOT NULL AND trim(t.completed_at) != '' \
             ORDER BY t.completed_at DESC, t.id DESC"
        ))
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(todo_from_row).collect())
    }

    /// 依 due_at 範圍查詢已完成（done）的待辦。
    pub async fn list_done_todos_in_range(
        &self,
        from_date: &str,
        to_date: &str,
    ) -> sqlx::Result<Vec<TodoRow>> {
        let rows = sqlx::query(todo_sql!(
            "WHERE t.status = 'done' AND t.due_at IS NOT NULL \
               AND substr(t.due_at, 1, 10) >= ? AND substr(t.due_at, 1, 10) <= ? \
             ORDER BY t.due_at, t.id"
        ))
        .bind(from_date)
        .bind(to_date)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(todo_from_row).collect())
    }

    pub async fn set_todo_status(
        &self,
        todo_id: i64,
        status: &str,
        clock: &TodoClock,
    ) -> Result<bool, TodoWriteError> {
        let Some(current) = self.get_todo(todo_id).await.map_err(TodoWriteError::Db)? else {
            return Ok(false);
        };
        if current.status == status {
            return Ok(false);
        }
        let start_at =
            start_when_becoming_doing(&current.status, status, current.start_at.clone(), clock)?;
        let result = sqlx::query(
            "UPDATE todos SET status = ?, start_at = ?, \
             completed_at = CASE WHEN ? = 'done' THEN datetime('now') ELSE NULL END, \
             updated_at = datetime('now') WHERE id = ? AND status != ?",
        )
        .bind(status)
        .bind(start_at)
        .bind(status)
        .bind(todo_id)
        .bind(status)
        .execute(&self.pool)
        .await
        .map_err(TodoWriteError::Db)?;
        Ok(result.rows_affected() > 0)
    }

    async fn require_todo_type(&self, type_id: i64) -> Result<(), TodoWriteError> {
        let exists: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todo_types WHERE id = ?")
            .bind(type_id)
            .fetch_optional(&self.pool)
            .await
            .map_err(TodoWriteError::Db)?;
        if exists.is_none() {
            Err(TodoWriteError::UnknownType)
        } else {
            Ok(())
        }
    }

    pub async fn todo_exists(&self, todo_id: i64) -> sqlx::Result<bool> {
        let row: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todos WHERE id = ?")
            .bind(todo_id)
            .fetch_optional(&self.pool)
            .await?;
        Ok(row.is_some())
    }

    // ---- memories ----

    /// `chat_id`/`thread_id` 皆為 `None` → 全域；否則成對寫入 thread-scoped。
    pub async fn add_memory(
        &self,
        content: &str,
        chat_id: Option<&str>,
        thread_id: Option<&str>,
    ) -> Result<i64, MemoryAddError> {
        let content = content.trim();
        if content.is_empty() {
            return Err(MemoryAddError::Empty);
        }
        if content.chars().count() > MEMORY_MAX_CHARS {
            return Err(MemoryAddError::TooLong);
        }
        let (chat_id, thread_id) = normalize_memory_scope(chat_id, thread_id);
        let count = self
            .count_memories_in_scope(chat_id, thread_id)
            .await
            .map_err(|e| MemoryAddError::Db(e.to_string()))?;
        if count >= MEMORY_MAX_COUNT {
            return Err(MemoryAddError::AtLimit);
        }
        sqlx::query_scalar(
            "INSERT INTO memories (content, chat_id, message_thread_id) VALUES (?, ?, ?) RETURNING id",
        )
        .bind(content)
        .bind(chat_id)
        .bind(thread_id)
        .fetch_one(&self.pool)
        .await
        .map_err(|e| MemoryAddError::Db(e.to_string()))
    }

    /// 以 `id` 覆寫既有 memory 的 `content`；成功時僅改 content，保留原 scope。
    /// 無可見性限制（桌面管理端）。
    pub async fn update_memory(&self, id: i64, content: &str) -> Result<(), MemoryUpdateError> {
        let content = content.trim();
        if content.is_empty() {
            return Err(MemoryUpdateError::Empty);
        }
        if content.chars().count() > MEMORY_MAX_CHARS {
            return Err(MemoryUpdateError::TooLong);
        }
        let n = sqlx::query("UPDATE memories SET content = ? WHERE id = ?")
            .bind(content)
            .bind(id)
            .execute(&self.pool)
            .await
            .map_err(|e| MemoryUpdateError::Db(e.to_string()))?
            .rows_affected();
        if n == 0 {
            return Err(MemoryUpdateError::NotFound);
        }
        Ok(())
    }

    /// 依可見性規則覆寫 content；成功時僅改 content，保留原 scope，並回傳更新後的列。
    ///
    /// - `exact_scope_only = true`：僅可更新與 viewer scope 完全相符的非全域列（MCP）。
    /// - `exact_scope_only = false`：可更新 `memory_visible_to` 可見的列（slash `/remember update`）。
    ///
    /// 找不到或不在允許範圍時回 `NotFound`。
    pub async fn update_memory_scoped(
        &self,
        id: i64,
        content: &str,
        viewer_chat_id: Option<&str>,
        viewer_thread_id: Option<&str>,
        exact_scope_only: bool,
    ) -> Result<MemoryRow, MemoryUpdateError> {
        let content = content.trim();
        if content.is_empty() {
            return Err(MemoryUpdateError::Empty);
        }
        if content.chars().count() > MEMORY_MAX_CHARS {
            return Err(MemoryUpdateError::TooLong);
        }

        let (viewer_chat_id, viewer_thread_id) =
            normalize_memory_scope(viewer_chat_id, viewer_thread_id);
        let row = sqlx::query(
            "SELECT id, content, chat_id, message_thread_id FROM memories WHERE id = ?",
        )
        .bind(id)
        .fetch_optional(&self.pool)
        .await
        .map_err(|e| MemoryUpdateError::Db(e.to_string()))?;
        let Some(row) = row else {
            return Err(MemoryUpdateError::NotFound);
        };
        let mut mem = memory_row_from(row);
        let allowed = if exact_scope_only {
            !mem.is_global
                && mem.chat_id.as_deref() == viewer_chat_id
                && mem.message_thread_id.as_deref() == viewer_thread_id
        } else {
            memory_visible_to(&mem, viewer_chat_id, viewer_thread_id)
        };
        if !allowed {
            return Err(MemoryUpdateError::NotFound);
        }

        let n = sqlx::query("UPDATE memories SET content = ? WHERE id = ?")
            .bind(content)
            .bind(id)
            .execute(&self.pool)
            .await
            .map_err(|e| MemoryUpdateError::Db(e.to_string()))?
            .rows_affected();
        if n == 0 {
            return Err(MemoryUpdateError::NotFound);
        }
        mem.content = content.to_string();
        Ok(mem)
    }

    /// 回傳全域列，加上與 `chat_id`/`thread_id` 完全相符的 thread-scoped 列。
    pub async fn list_memories(
        &self,
        chat_id: Option<&str>,
        thread_id: Option<&str>,
    ) -> sqlx::Result<Vec<MemoryRow>> {
        let (chat_id, thread_id) = normalize_memory_scope(chat_id, thread_id);
        let rows = match (chat_id, thread_id) {
            (None, _) => {
                sqlx::query(
                    "SELECT id, content, chat_id, message_thread_id FROM memories \
                     WHERE chat_id IS NULL ORDER BY id",
                )
                .fetch_all(&self.pool)
                .await?
            }
            (Some(cid), None) => {
                sqlx::query(
                    "SELECT id, content, chat_id, message_thread_id FROM memories \
                     WHERE chat_id IS NULL \
                        OR (chat_id = ? AND message_thread_id IS NULL) \
                     ORDER BY id",
                )
                .bind(cid)
                .fetch_all(&self.pool)
                .await?
            }
            (Some(cid), Some(tid)) => {
                sqlx::query(
                    "SELECT id, content, chat_id, message_thread_id FROM memories \
                     WHERE chat_id IS NULL \
                        OR (chat_id = ? AND message_thread_id = ?) \
                     ORDER BY id",
                )
                .bind(cid)
                .bind(tid)
                .fetch_all(&self.pool)
                .await?
            }
        };
        Ok(rows.into_iter().map(memory_row_from).collect())
    }

    /// 全部 memories 列，不分 scope，`ORDER BY id`。
    pub async fn list_all_memories(&self) -> sqlx::Result<Vec<MemoryRow>> {
        let rows =
            sqlx::query("SELECT id, content, chat_id, message_thread_id FROM memories ORDER BY id")
                .fetch_all(&self.pool)
                .await?;
        Ok(rows.into_iter().map(memory_row_from).collect())
    }

    /// `exact_scope_only=true`（MCP）：僅刪與 viewer scope 完全相符的非全域列。
    /// `exact_scope_only=false`（slash）：可見範圍（全域或相符 scope）內可刪。
    pub async fn remove_memory(
        &self,
        id: i64,
        viewer_chat_id: Option<&str>,
        viewer_thread_id: Option<&str>,
        exact_scope_only: bool,
    ) -> sqlx::Result<bool> {
        let (viewer_chat_id, viewer_thread_id) =
            normalize_memory_scope(viewer_chat_id, viewer_thread_id);
        let row = sqlx::query(
            "SELECT id, content, chat_id, message_thread_id FROM memories WHERE id = ?",
        )
        .bind(id)
        .fetch_optional(&self.pool)
        .await?;
        let Some(row) = row else {
            return Ok(false);
        };
        let mem = memory_row_from(row);
        let allowed = if exact_scope_only {
            !mem.is_global
                && mem.chat_id.as_deref() == viewer_chat_id
                && mem.message_thread_id.as_deref() == viewer_thread_id
        } else {
            memory_visible_to(&mem, viewer_chat_id, viewer_thread_id)
        };
        if !allowed {
            return Ok(false);
        }
        let result = sqlx::query("DELETE FROM memories WHERE id = ?")
            .bind(id)
            .execute(&self.pool)
            .await?;
        Ok(result.rows_affected() > 0)
    }

    /// 按 id 刪除任意列（含全域）；桌面管理員用。未知 id 回 false。
    pub async fn remove_memory_by_id(&self, id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query("DELETE FROM memories WHERE id = ?")
            .bind(id)
            .execute(&self.pool)
            .await?;
        Ok(result.rows_affected() > 0)
    }

    async fn count_memories_in_scope(
        &self,
        chat_id: Option<&str>,
        thread_id: Option<&str>,
    ) -> sqlx::Result<i64> {
        match (chat_id, thread_id) {
            (None, _) => {
                sqlx::query_scalar("SELECT COUNT(*) FROM memories WHERE chat_id IS NULL")
                    .fetch_one(&self.pool)
                    .await
            }
            (Some(cid), None) => {
                sqlx::query_scalar(
                    "SELECT COUNT(*) FROM memories WHERE chat_id = ? AND message_thread_id IS NULL",
                )
                .bind(cid)
                .fetch_one(&self.pool)
                .await
            }
            (Some(cid), Some(tid)) => {
                sqlx::query_scalar(
                    "SELECT COUNT(*) FROM memories WHERE chat_id = ? AND message_thread_id = ?",
                )
                .bind(cid)
                .bind(tid)
                .fetch_one(&self.pool)
                .await
            }
        }
    }

    // ---- schedules ----

    #[allow(clippy::too_many_arguments)]
    pub async fn add_schedule(
        &self,
        title: &str,
        kind: &str,
        prompt: &str,
        cron: &str,
        is_recurring: bool,
        next_run: &str,
        chat_id: &str,
        message_thread_id: Option<&str>,
        sphere: &str,
        project_id: Option<i64>,
        agent_type: Option<&str>,
        agent_model: Option<&str>,
        template_id: Option<i64>,
    ) -> sqlx::Result<i64> {
        sqlx::query_scalar(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model, template_id) \
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
        )
        .bind(title)
        .bind(kind)
        .bind(prompt)
        .bind(cron)
        .bind(is_recurring as i64)
        .bind(next_run)
        .bind(chat_id)
        .bind(message_thread_id)
        .bind(sphere)
        .bind(project_id)
        .bind(agent_type)
        .bind(agent_model)
        .bind(template_id)
        .fetch_one(&self.pool)
        .await
    }

    pub async fn get_schedule(&self, schedule_id: i64) -> sqlx::Result<Option<ScheduleRow>> {
        let row = sqlx::query(
            "SELECT id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model, template_id, \
             paused_at, last_run_at, last_result, last_error \
             FROM schedules WHERE id = ?",
        )
        .bind(schedule_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(schedule_from_row))
    }

    /// 部分更新一筆 active 排程；只有帶值的欄位會被改動。
    pub async fn update_schedule(
        &self,
        schedule_id: i64,
        update: &ScheduleUpdate,
    ) -> sqlx::Result<bool> {
        if update.is_empty() {
            return Ok(false);
        }
        let mut qb = sqlx::QueryBuilder::new("UPDATE schedules SET ");
        let mut first = true;
        macro_rules! set_field {
            ($col:literal, $value:expr) => {
                if !first {
                    qb.push(", ");
                }
                first = false;
                qb.push($col).push(" = ").push_bind($value);
            };
        }
        if let Some(v) = &update.title {
            set_field!("title", v.clone());
        }
        if let Some(v) = &update.kind {
            set_field!("kind", v.clone());
        }
        if let Some(v) = &update.prompt {
            set_field!("prompt", v.clone());
        }
        if let Some(v) = &update.cron {
            set_field!("cron", v.clone());
        }
        if let Some(v) = update.is_recurring {
            set_field!("is_recurring", v as i64);
        }
        if let Some(v) = &update.next_run {
            set_field!("next_run", v.clone());
        }
        if let Some(v) = &update.chat_id {
            set_field!("chat_id", v.clone());
        }
        if let Some(v) = &update.message_thread_id {
            set_field!("message_thread_id", v.clone());
        }
        if let Some(v) = &update.sphere {
            set_field!("sphere", v.clone());
        }
        if let Some(v) = &update.project_id {
            set_field!("project_id", *v);
        }
        if let Some(v) = &update.agent_type {
            set_field!("agent_type", v.clone());
        }
        if let Some(v) = &update.agent_model {
            set_field!("agent_model", v.clone());
        }
        let _ = first;
        qb.push(" WHERE id = ")
            .push_bind(schedule_id)
            .push(" AND status = 'active'");
        let result = qb.build().execute(&self.pool).await?;
        Ok(result.rows_affected() > 0)
    }

    pub async fn list_schedules(&self, limit: i64) -> sqlx::Result<Vec<ScheduleRow>> {
        let rows = sqlx::query(
            "SELECT id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model, template_id, \
             paused_at, last_run_at, last_result, last_error \
             FROM schedules ORDER BY status = 'done', next_run IS NULL, next_run LIMIT ?",
        )
        .bind(limit)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(schedule_from_row).collect())
    }

    /// 暫停一筆 active 排程：寫入 `paused_at`、保留 `next_run`。已暫停時不變。
    pub async fn pause_schedule(
        &self,
        schedule_id: i64,
        now: DateTime<Utc>,
    ) -> sqlx::Result<SchedulePause> {
        let Some(row) = self.get_schedule(schedule_id).await? else {
            return Ok(SchedulePause::NotFound);
        };
        if row.status != "active" {
            return Ok(SchedulePause::Done);
        }
        if row.paused_at.is_some() {
            return Ok(SchedulePause::AlreadyPaused);
        }
        let result = sqlx::query(
            "UPDATE schedules SET paused_at = ? \
             WHERE id = ? AND status = 'active' AND paused_at IS NULL",
        )
        .bind(now.format(SQLITE_FORMAT).to_string())
        .bind(schedule_id)
        .execute(&self.pool)
        .await?;
        if result.rows_affected() > 0 {
            return Ok(SchedulePause::Paused);
        }
        // 讀取與更新之間狀態被改掉：以現況回報。
        match self.get_schedule(schedule_id).await? {
            None => Ok(SchedulePause::NotFound),
            Some(row) if row.status != "active" => Ok(SchedulePause::Done),
            Some(row) if row.paused_at.is_some() => Ok(SchedulePause::AlreadyPaused),
            Some(_) => Err(sqlx::Error::RowNotFound),
        }
    }

    /// 恢復暫停中的排程：清掉 `paused_at`，`next_run` 從 `now` 往後算，不補跑暫停期間錯過的時間。
    pub async fn resume_schedule(
        &self,
        schedule_id: i64,
        timezone: &str,
        now: DateTime<Utc>,
    ) -> sqlx::Result<ScheduleResume> {
        let Some(row) = self.get_schedule(schedule_id).await? else {
            return Ok(ScheduleResume::NotFound);
        };
        if row.status != "active" {
            return Ok(ScheduleResume::Done);
        }
        if row.paused_at.is_none() {
            return Ok(ScheduleResume::NotPaused(row.next_run));
        }
        let next = match next_after(row.is_recurring, &row.cron, timezone, now) {
            Ok(Some(next)) => next,
            Ok(None) => return Ok(ScheduleResume::Expired),
            Err(BadSchedule(message)) => return Ok(ScheduleResume::Bad(message)),
        };
        let result = sqlx::query(
            "UPDATE schedules SET paused_at = NULL, next_run = ? \
             WHERE id = ? AND status = 'active' AND paused_at IS NOT NULL",
        )
        .bind(&next)
        .bind(schedule_id)
        .execute(&self.pool)
        .await?;
        if result.rows_affected() > 0 {
            return Ok(ScheduleResume::Resumed(next));
        }
        // 讀取與更新之間狀態被改掉：以現況回報。
        match self.get_schedule(schedule_id).await? {
            None => Ok(ScheduleResume::NotFound),
            Some(row) if row.status != "active" => Ok(ScheduleResume::Done),
            Some(row) if row.paused_at.is_none() => Ok(ScheduleResume::NotPaused(row.next_run)),
            Some(_) => Err(sqlx::Error::RowNotFound),
        }
    }

    /// 從資料庫移除一筆排程（不分狀態）；列不存在時回 false。
    pub async fn delete_schedule(&self, schedule_id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query("DELETE FROM schedules WHERE id = ?")
            .bind(schedule_id)
            .execute(&self.pool)
            .await?;
        Ok(result.rows_affected() > 0)
    }

    /// 把 status 設為 done；列不存在或已是 done 時回 false。
    pub async fn cancel_schedule(&self, schedule_id: i64) -> sqlx::Result<bool> {
        let result =
            sqlx::query("UPDATE schedules SET status = 'done' WHERE id = ? AND status = 'active'")
                .bind(schedule_id)
                .execute(&self.pool)
                .await?;
        Ok(result.rows_affected() > 0)
    }

    // ---- followups ----

    /// `sessions` 表裡該 chat_id 若剛好只有一筆 active session，回傳它的 thread_id；
    /// 沒有或有多筆（同 chat 多 thread 並存）一律回傳 `None`。只用來補漏帶的參數，
    /// 不應覆蓋呼叫端明確傳入的值。
    pub async fn sole_active_thread(&self, chat_id: &str) -> sqlx::Result<Option<Option<String>>> {
        let rows = sqlx::query("SELECT DISTINCT thread_id FROM sessions WHERE chat_id = ?")
            .bind(chat_id)
            .fetch_all(&self.pool)
            .await?;
        Ok(match rows.as_slice() {
            [row] => Some(row.get("thread_id")),
            _ => None,
        })
    }

    #[allow(clippy::too_many_arguments)]
    pub async fn add_followup(
        &self,
        title: &str,
        prompt: &str,
        chat_id: &str,
        message_thread_id: Option<&str>,
        agent_type: &str,
        agent_model: Option<&str>,
        project_id: Option<i64>,
        next_run: &str,
        interval_seconds: i64,
    ) -> sqlx::Result<i64> {
        sqlx::query_scalar(
            "INSERT INTO followups (title, prompt, chat_id, message_thread_id, agent_type, \
             agent_model, project_id, next_run, interval_seconds, attempt_count, status, \
             brain_notified) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 'active', 0) RETURNING id",
        )
        .bind(title)
        .bind(prompt)
        .bind(chat_id)
        .bind(message_thread_id)
        .bind(agent_type)
        .bind(agent_model)
        .bind(project_id)
        .bind(next_run)
        .bind(interval_seconds)
        .fetch_one(&self.pool)
        .await
    }

    pub async fn get_followup(&self, followup_id: i64) -> sqlx::Result<Option<FollowupRow>> {
        let row = sqlx::query(
            "SELECT id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified FROM followups WHERE id = ?",
        )
        .bind(followup_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(followup_from_row))
    }

    pub async fn list_followups(&self, limit: i64) -> sqlx::Result<Vec<FollowupRow>> {
        let rows = sqlx::query(
            "SELECT id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified FROM followups \
             ORDER BY status = 'done', status = 'abandoned', next_run LIMIT ?",
        )
        .bind(limit)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(followup_from_row).collect())
    }

    /// 將 active followup 標為 done（取消，不再 due）。
    pub async fn cancel_followup(&self, followup_id: i64) -> sqlx::Result<bool> {
        let result =
            sqlx::query("UPDATE followups SET status = 'done' WHERE id = ? AND status = 'active'")
                .bind(followup_id)
                .execute(&self.pool)
                .await?;
        Ok(result.rows_affected() > 0)
    }

    /// 僅 active → done，寫入 `result_summary`；`brain_notified` 維持 0。
    pub async fn complete_followup(
        &self,
        followup_id: i64,
        result_summary: &str,
    ) -> sqlx::Result<Option<FollowupRow>> {
        let row = sqlx::query(
            "UPDATE followups SET status = 'done', result_summary = ? \
             WHERE id = ? AND status = 'active' \
             RETURNING id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified",
        )
        .bind(result_summary)
        .bind(followup_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(followup_from_row))
    }

    pub async fn mark_followup_brain_notified(&self, followup_id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query(
            "UPDATE followups SET brain_notified = 1 \
             WHERE id = ? AND status = 'done' AND brain_notified = 0",
        )
        .bind(followup_id)
        .execute(&self.pool)
        .await?;
        Ok(result.rows_affected() > 0)
    }

    // ---- projects（只讀；註冊由人手動用 /project 完成）----

    pub async fn list_projects(&self) -> sqlx::Result<Vec<ProjectListingRow>> {
        let rows = sqlx::query(
            "SELECT id, name, path, writable, description FROM projects WHERE enabled = 1 ORDER BY name",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|r| ProjectListingRow {
                id: r.get("id"),
                name: r.get("name"),
                path: r.get("path"),
                writable: r.get::<i64, _>("writable") != 0,
                description: r.get("description"),
            })
            .collect())
    }

    pub async fn find_project(&self, name: &str) -> sqlx::Result<Option<ProjectRef>> {
        let row = sqlx::query(
            "SELECT id, name, path, writable FROM projects WHERE enabled = 1 AND lower(name) = lower(?)",
        )
        .bind(name)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(|r| ProjectRef {
            id: r.get("id"),
            name: r.get("name"),
            path: r.get("path"),
            writable: r.get::<i64, _>("writable") != 0,
        }))
    }

    pub async fn add_proposal(
        &self,
        name: &str,
        path: &str,
        description: &str,
        reason: &str,
    ) -> sqlx::Result<i64> {
        sqlx::query_scalar(
            "INSERT INTO project_proposals (name, path, description, reason) VALUES (?, ?, ?, ?) RETURNING id",
        )
        .bind(name)
        .bind(path)
        .bind(description)
        .bind(reason)
        .fetch_one(&self.pool)
        .await
    }

    pub async fn has_pending_proposal(&self, name: &str) -> sqlx::Result<bool> {
        let row: Option<i64> = sqlx::query_scalar(
            "SELECT 1 FROM project_proposals WHERE status = 'pending' AND lower(name) = lower(?)",
        )
        .bind(name)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.is_some())
    }
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TodoTypeRow {
    pub id: i64,
    pub name: String,
    pub sort_order: i64,
    pub todo_count: i64,
    pub connector_id: Option<i64>,
    /// 給大腦的說明。空白表示沒有額外指示。
    pub ai_instruction: String,
}

#[derive(Debug)]
pub enum TodoTypeError {
    Empty,
    TooLong,
    InstructionTooLong,
    Duplicate,
    NotFound,
    UnknownConnector,
    Db(sqlx::Error),
}

impl From<sqlx::Error> for TodoTypeError {
    fn from(err: sqlx::Error) -> Self {
        Self::Db(err)
    }
}

/// 待辦類型名稱上限（Unicode 字元數）。
pub const TODO_TYPE_NAME_MAX_CHARS: usize = 20;

/// 給大腦的說明上限（Unicode 字元數）。
pub const TODO_TYPE_INSTRUCTION_MAX_CHARS: usize = 1000;

fn clean_todo_type_name(name: &str) -> Result<String, TodoTypeError> {
    let name = name.trim();
    if name.is_empty() {
        return Err(TodoTypeError::Empty);
    }
    if name.chars().count() > TODO_TYPE_NAME_MAX_CHARS {
        return Err(TodoTypeError::TooLong);
    }
    Ok(name.to_string())
}

fn todo_type_write_error(err: sqlx::Error) -> TodoTypeError {
    if err
        .as_database_error()
        .is_some_and(|db| db.is_unique_violation())
    {
        TodoTypeError::Duplicate
    } else {
        TodoTypeError::Db(err)
    }
}

impl UserDataStore {
    /// 依 `sort_order`、`id` 排序列出類型與各自被待辦引用的筆數。
    pub async fn list_todo_types(&self) -> sqlx::Result<Vec<TodoTypeRow>> {
        let rows = sqlx::query(
            "SELECT y.id, y.name, y.sort_order, y.connector_id, y.ai_instruction, \
                    (SELECT COUNT(*) FROM todos t WHERE t.type_id = y.id) AS todo_count \
             FROM todo_types y ORDER BY y.sort_order, y.id",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|row| TodoTypeRow {
                id: row.get("id"),
                name: row.get("name"),
                sort_order: row.get("sort_order"),
                todo_count: row.get("todo_count"),
                connector_id: row.get("connector_id"),
                ai_instruction: row.get("ai_instruction"),
            })
            .collect())
    }

    /// 新增類型並排在清單最後。
    pub async fn add_todo_type(&self, name: &str) -> Result<i64, TodoTypeError> {
        let name = clean_todo_type_name(name)?;
        sqlx::query_scalar(
            "INSERT INTO todo_types (name, sort_order) \
             VALUES (?, (SELECT COALESCE(MAX(sort_order), -1) + 1 FROM todo_types)) RETURNING id",
        )
        .bind(name)
        .fetch_one(&self.pool)
        .await
        .map_err(todo_type_write_error)
    }

    /// 設定給大腦的說明。超過 1000 字元時不寫入。
    pub async fn set_todo_type_instruction(
        &self,
        id: i64,
        instruction: &str,
    ) -> Result<(), TodoTypeError> {
        if instruction.chars().count() > TODO_TYPE_INSTRUCTION_MAX_CHARS {
            return Err(TodoTypeError::InstructionTooLong);
        }
        let result = sqlx::query("UPDATE todo_types SET ai_instruction = ? WHERE id = ?")
            .bind(instruction)
            .bind(id)
            .execute(&self.pool)
            .await?;
        if result.rows_affected() == 0 {
            return Err(TodoTypeError::NotFound);
        }
        Ok(())
    }

    /// 改名與／或設定 `sort_order`；兩者皆為 `None` 時只確認類型存在。
    /// `connector_id` 外層 `None` 表示不改；內層 `None` 表示清除。
    pub async fn update_todo_type(
        &self,
        id: i64,
        name: Option<&str>,
        sort_order: Option<i64>,
        connector_id: Option<Option<i64>>,
    ) -> Result<(), TodoTypeError> {
        let name = name.map(clean_todo_type_name).transpose()?;
        let mut tx = self.pool.begin().await?;
        let exists: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todo_types WHERE id = ?")
            .bind(id)
            .fetch_optional(&mut *tx)
            .await?;
        if exists.is_none() {
            return Err(TodoTypeError::NotFound);
        }
        if let Some(name) = name {
            sqlx::query("UPDATE todo_types SET name = ? WHERE id = ?")
                .bind(name)
                .bind(id)
                .execute(&mut *tx)
                .await
                .map_err(todo_type_write_error)?;
        }
        if let Some(sort_order) = sort_order {
            sqlx::query("UPDATE todo_types SET sort_order = ? WHERE id = ?")
                .bind(sort_order)
                .bind(id)
                .execute(&mut *tx)
                .await?;
        }
        if let Some(connector_id) = connector_id {
            if let Some(connector_id) = connector_id {
                let connector: Option<i64> =
                    sqlx::query_scalar("SELECT 1 FROM todo_connectors WHERE id = ?")
                        .bind(connector_id)
                        .fetch_optional(&mut *tx)
                        .await?;
                if connector.is_none() {
                    return Err(TodoTypeError::UnknownConnector);
                }
            }
            sqlx::query("UPDATE todo_types SET connector_id = ? WHERE id = ?")
                .bind(connector_id)
                .bind(id)
                .execute(&mut *tx)
                .await?;
        }
        tx.commit().await?;
        Ok(())
    }

    /// 刪除類型，並清空引用它的待辦的類型；回傳被清空的待辦筆數。
    pub async fn delete_todo_type(&self, id: i64) -> Result<i64, TodoTypeError> {
        let mut tx = self.pool.begin().await?;
        let exists: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todo_types WHERE id = ?")
            .bind(id)
            .fetch_optional(&mut *tx)
            .await?;
        if exists.is_none() {
            return Err(TodoTypeError::NotFound);
        }
        let cleared = sqlx::query(
            "UPDATE todos SET type_id = NULL, updated_at = datetime('now') WHERE type_id = ?",
        )
        .bind(id)
        .execute(&mut *tx)
        .await?
        .rows_affected() as i64;
        sqlx::query("DELETE FROM todo_types WHERE id = ?")
            .bind(id)
            .execute(&mut *tx)
            .await?;
        tx.commit().await?;
        Ok(cleared)
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::{FOLLOWUP_DEFAULT_INTERVAL_SECS, Store};

    async fn temp_userdata() -> UserDataStore {
        let dir =
            std::env::temp_dir().join(format!("telebrain-userdata-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let store = Store::connect(dir.join("test.db")).await.unwrap();
        UserDataStore::new(store.pool().clone())
    }

    #[tokio::test]
    async fn todo_加入後可以照狀態列出() {
        let ud = temp_userdata().await;
        let id = ud.add_todo("買菜", None).await.unwrap();
        let open = ud.list_todos(Some("open"), 50).await.unwrap();
        assert_eq!(open.len(), 1);
        assert_eq!(open[0].id, id);
        assert_eq!(open[0].content, "買菜");
    }

    #[tokio::test]
    async fn set_todo_status_成功與已是該狀態的差異() {
        let ud = temp_userdata().await;
        let id = ud.add_todo("買菜", None).await.unwrap();
        assert!(ud.set_todo_status(id, "done", &utc_clock()).await.unwrap());
        assert!(!ud.set_todo_status(id, "done", &utc_clock()).await.unwrap());
    }

    #[tokio::test]
    async fn todo_exists_有跟沒有() {
        let ud = temp_userdata().await;
        let id = ud.add_todo("x", None).await.unwrap();
        assert!(ud.todo_exists(id).await.unwrap());
        assert!(!ud.todo_exists(id + 1000).await.unwrap());
    }

    #[tokio::test]
    async fn list_active_todos_只回傳_open_與_doing() {
        let ud = temp_userdata().await;
        let id_open = ud.add_todo("未開始", None).await.unwrap();
        let id_doing = ud.add_todo("進行中", None).await.unwrap();
        ud.set_todo_status(id_doing, "doing", &utc_clock())
            .await
            .unwrap();
        let id_done = ud.add_todo("已完成", None).await.unwrap();
        ud.set_todo_status(id_done, "done", &utc_clock())
            .await
            .unwrap();
        let id_cancelled = ud.add_todo("已取消", None).await.unwrap();
        ud.set_todo_status(id_cancelled, "cancelled", &utc_clock())
            .await
            .unwrap();

        let active = ud.list_active_todos(50).await.unwrap();
        let ids: Vec<i64> = active.iter().map(|t| t.id).collect();
        assert_eq!(ids, vec![id_open, id_doing]);
        assert_eq!(active[0].status, "open");
        assert_eq!(active[1].status, "doing");
    }

    #[tokio::test]
    async fn memory_remove_by_id_可刪全域與scoped() {
        let ud = temp_userdata().await;
        let g = ud.add_memory("全域列", None, None).await.unwrap();
        let t = ud
            .add_memory("thread列", Some("C"), Some("T"))
            .await
            .unwrap();
        assert!(ud.remove_memory_by_id(g).await.unwrap());
        assert!(ud.remove_memory_by_id(t).await.unwrap());
        assert!(!ud.remove_memory_by_id(g).await.unwrap());
        assert!(ud.list_all_memories().await.unwrap().is_empty());
    }

    #[tokio::test]
    async fn memory_list_all_含多scope() {
        let ud = temp_userdata().await;
        let g = ud.add_memory("G", None, None).await.unwrap();
        let a = ud.add_memory("A", Some("C"), Some("T1")).await.unwrap();
        let b = ud.add_memory("B", Some("C"), Some("T2")).await.unwrap();
        let all = ud.list_all_memories().await.unwrap();
        assert_eq!(all.len(), 3);
        assert!(all.iter().any(|r| r.id == g && r.content == "G"));
        assert!(all.iter().any(|r| r.id == a && r.content == "A"));
        assert!(all.iter().any(|r| r.id == b && r.content == "B"));
        let ids: Vec<i64> = all.iter().map(|r| r.id).collect();
        let mut sorted = ids.clone();
        sorted.sort();
        assert_eq!(ids, sorted);
    }

    #[tokio::test]
    async fn memory_update_scoped_exact_只改自己的thread列() {
        let ud = temp_userdata().await;
        let g = ud.add_memory("全域", None, None).await.unwrap();
        let t1 = ud
            .add_memory("t1約定", Some("c1"), Some("t1"))
            .await
            .unwrap();
        let t2 = ud
            .add_memory("t2約定", Some("c1"), Some("t2"))
            .await
            .unwrap();

        ud.update_memory_scoped(t1, "回覆要更短", Some("c1"), Some("t1"), true)
            .await
            .unwrap();
        let listed = ud.list_memories(Some("c1"), Some("t1")).await.unwrap();
        let row = listed.iter().find(|r| r.id == t1).unwrap();
        assert_eq!(row.content, "回覆要更短");
        assert_eq!(row.chat_id.as_deref(), Some("c1"));
        assert_eq!(row.message_thread_id.as_deref(), Some("t1"));

        assert_eq!(
            ud.update_memory_scoped(g, "改全域", Some("c1"), Some("t1"), true)
                .await
                .unwrap_err(),
            MemoryUpdateError::NotFound
        );
        assert_eq!(
            ud.update_memory_scoped(t2, "改他thread", Some("c1"), Some("t1"), true)
                .await
                .unwrap_err(),
            MemoryUpdateError::NotFound
        );
        assert_eq!(
            ud.update_memory_scoped(t1 + 999, "無此id", Some("c1"), Some("t1"), true)
                .await
                .unwrap_err(),
            MemoryUpdateError::NotFound
        );
        assert_eq!(
            ud.list_memories(None, None)
                .await
                .unwrap()
                .iter()
                .find(|r| r.id == g)
                .unwrap()
                .content,
            "全域"
        );
        assert_eq!(
            ud.list_memories(Some("c1"), Some("t2"))
                .await
                .unwrap()
                .iter()
                .find(|r| r.id == t2)
                .unwrap()
                .content,
            "t2約定"
        );
    }

    #[tokio::test]
    async fn memory_update_scoped_可見範圍可改全域且驗證空與過長() {
        let ud = temp_userdata().await;
        let g = ud.add_memory("全域", None, None).await.unwrap();
        let t1 = ud
            .add_memory("t1約定", Some("c1"), Some("t1"))
            .await
            .unwrap();

        ud.update_memory_scoped(g, "新全域", Some("c1"), Some("t1"), false)
            .await
            .unwrap();
        assert_eq!(
            ud.list_memories(None, None)
                .await
                .unwrap()
                .iter()
                .find(|r| r.id == g)
                .unwrap()
                .content,
            "新全域"
        );

        assert_eq!(
            ud.update_memory_scoped(t1, "   ", Some("c1"), Some("t1"), true)
                .await
                .unwrap_err(),
            MemoryUpdateError::Empty
        );
        assert_eq!(
            ud.update_memory_scoped(
                t1,
                &"x".repeat(MEMORY_MAX_CHARS + 1),
                Some("c1"),
                Some("t1"),
                true
            )
            .await
            .unwrap_err(),
            MemoryUpdateError::TooLong
        );
        assert_eq!(
            ud.list_memories(Some("c1"), Some("t1"))
                .await
                .unwrap()
                .iter()
                .find(|r| r.id == t1)
                .unwrap()
                .content,
            "t1約定"
        );
    }

    #[tokio::test]
    async fn memory_update_成功只改content() {
        let ud = temp_userdata().await;
        let id = ud.add_memory("短回覆", Some("C"), Some("T")).await.unwrap();
        ud.update_memory(id, "回覆要更短").await.unwrap();
        let listed = ud.list_memories(Some("C"), Some("T")).await.unwrap();
        let row = listed.iter().find(|r| r.id == id).unwrap();
        assert_eq!(row.content, "回覆要更短");
        assert_eq!(row.chat_id.as_deref(), Some("C"));
        assert_eq!(row.message_thread_id.as_deref(), Some("T"));
        assert!(!row.is_global);
    }

    #[tokio::test]
    async fn memory_update_空與過長與不存在拒絕() {
        let ud = temp_userdata().await;
        let id = ud.add_memory("短回覆", Some("C"), Some("T")).await.unwrap();
        assert_eq!(
            ud.update_memory(id, "   ").await.unwrap_err(),
            MemoryUpdateError::Empty
        );
        assert_eq!(
            ud.update_memory(id, &"x".repeat(MEMORY_MAX_CHARS + 1))
                .await
                .unwrap_err(),
            MemoryUpdateError::TooLong
        );
        let listed = ud.list_memories(Some("C"), Some("T")).await.unwrap();
        assert_eq!(
            listed.iter().find(|r| r.id == id).unwrap().content,
            "短回覆"
        );
        assert_eq!(
            ud.update_memory(id + 999, "新內容").await.unwrap_err(),
            MemoryUpdateError::NotFound
        );
    }

    #[tokio::test]
    async fn memory_新增列出覆寫上限與刪除() {
        let ud = temp_userdata().await;
        assert_eq!(
            ud.add_memory("", None, None).await.unwrap_err(),
            MemoryAddError::Empty
        );
        assert_eq!(
            ud.add_memory(&"x".repeat(MEMORY_MAX_CHARS + 1), None, None)
                .await
                .unwrap_err(),
            MemoryAddError::TooLong
        );
        let id = ud.add_memory("回覆要短", None, None).await.unwrap();
        let listed = ud.list_memories(Some("c1"), Some("t1")).await.unwrap();
        assert_eq!(listed.len(), 1);
        assert_eq!(listed[0].id, id);
        assert_eq!(listed[0].content, "回覆要短");
        assert!(listed[0].is_global);
        assert!(
            ud.remove_memory(id, Some("c1"), Some("t1"), false)
                .await
                .unwrap()
        );
        assert!(
            !ud.remove_memory(id, Some("c1"), Some("t1"), false)
                .await
                .unwrap()
        );
        assert!(
            ud.list_memories(Some("c1"), Some("t1"))
                .await
                .unwrap()
                .is_empty()
        );
    }

    #[tokio::test]
    async fn memory_scope_寫入與過濾() {
        let ud = temp_userdata().await;
        let g = ud.add_memory("全域", None, None).await.unwrap();
        let t1 = ud
            .add_memory("t1約定", Some("c1"), Some("t1"))
            .await
            .unwrap();
        let _t2 = ud
            .add_memory("t2約定", Some("c1"), Some("t2"))
            .await
            .unwrap();

        let listed = ud.list_memories(Some("c1"), Some("t1")).await.unwrap();
        assert_eq!(listed.len(), 2);
        assert!(listed.iter().any(|r| r.id == g && r.is_global));
        assert!(listed.iter().any(|r| r.id == t1 && !r.is_global));
        assert!(!listed.iter().any(|r| r.content == "t2約定"));

        let g_row = ud.add_memory("g2", None, None).await.unwrap();
        assert!(
            ud.remove_memory(g_row, Some("c1"), Some("t1"), false)
                .await
                .unwrap()
        );
        assert!(
            !ud.remove_memory(t1, Some("c1"), Some("t2"), false)
                .await
                .unwrap()
        );
        assert!(
            ud.remove_memory(t1, Some("c1"), Some("t1"), true)
                .await
                .unwrap()
        );
        assert!(
            !ud.remove_memory(g, Some("c1"), Some("t1"), true)
                .await
                .unwrap()
        );
    }

    #[tokio::test]
    async fn memory_達條數上限拒絕() {
        let ud = temp_userdata().await;
        for i in 0..MEMORY_MAX_COUNT {
            ud.add_memory(&format!("m{i}"), None, None).await.unwrap();
        }
        assert_eq!(
            ud.add_memory("overflow", None, None).await.unwrap_err(),
            MemoryAddError::AtLimit
        );
        // 全域滿不影響其他 scope
        ud.add_memory("thread-ok", Some("c1"), Some("t1"))
            .await
            .unwrap();
    }

    #[tokio::test]
    async fn memory_per_scope_上限互不排擠() {
        let ud = temp_userdata().await;
        for i in 0..MEMORY_MAX_COUNT {
            ud.add_memory(&format!("g{i}"), None, None).await.unwrap();
        }
        assert_eq!(
            ud.add_memory("g-overflow", None, None).await.unwrap_err(),
            MemoryAddError::AtLimit
        );
        for i in 0..MEMORY_MAX_COUNT {
            ud.add_memory(&format!("t{i}"), Some("c1"), Some("t1"))
                .await
                .unwrap();
        }
        assert_eq!(
            ud.add_memory("t-overflow", Some("c1"), Some("t1"))
                .await
                .unwrap_err(),
            MemoryAddError::AtLimit
        );
        ud.add_memory("other-thread", Some("c1"), Some("t2"))
            .await
            .unwrap();
    }

    #[tokio::test]
    async fn schedule_新增查詢與更新() {
        let ud = temp_userdata().await;
        let id = ud
            .add_schedule(
                "提醒",
                "static",
                "起床",
                "0 9 * * *",
                true,
                "2026-08-02 01:00:00",
                "-100",
                None,
                "personal",
                None,
                None,
                None,
                None,
            )
            .await
            .unwrap();
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.title, "提醒");
        assert_eq!(row.template_id, None);

        let update = ScheduleUpdate {
            title: Some("新標題".to_string()),
            ..Default::default()
        };
        assert!(ud.update_schedule(id, &update).await.unwrap());
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.title, "新標題");
    }

    #[tokio::test]
    async fn schedule_帶_template_id_寫入後可讀回() {
        let ud = temp_userdata().await;
        let id = ud
            .add_schedule(
                "範本排程",
                "agent",
                "跑任務",
                "0 8 * * *",
                true,
                "2026-08-02 00:00:00",
                "-100",
                None,
                "work",
                None,
                None,
                None,
                Some(7),
            )
            .await
            .unwrap();
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.template_id, Some(7));
    }

    async fn add_paused_candidate(
        ud: &UserDataStore,
        cron: &str,
        is_recurring: bool,
        next_run: &str,
    ) -> i64 {
        ud.add_schedule(
            "排程",
            "static",
            "x",
            cron,
            is_recurring,
            next_run,
            "-100",
            None,
            "personal",
            None,
            None,
            None,
            None,
        )
        .await
        .unwrap()
    }

    fn utc(text: &str) -> DateTime<Utc> {
        chrono::NaiveDateTime::parse_from_str(text, "%Y-%m-%d %H:%M:%S")
            .unwrap()
            .and_utc()
    }

    #[tokio::test]
    async fn schedule_暫停寫入_paused_at_並保留_next_run() {
        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;

        assert_eq!(
            ud.pause_schedule(id, utc("2026-11-08 02:00:00"))
                .await
                .unwrap(),
            SchedulePause::Paused
        );
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.paused_at.as_deref(), Some("2026-11-08 02:00:00"));
        assert_eq!(row.next_run.as_deref(), Some("2026-11-08 23:00:00"));
        assert_eq!(row.status, "active");

        assert_eq!(
            ud.pause_schedule(id, utc("2026-11-09 00:00:00"))
                .await
                .unwrap(),
            SchedulePause::AlreadyPaused
        );
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(
            row.paused_at.as_deref(),
            Some("2026-11-08 02:00:00"),
            "已暫停時不變"
        );

        assert_eq!(
            ud.pause_schedule(9999, utc("2026-11-08 02:00:00"))
                .await
                .unwrap(),
            SchedulePause::NotFound
        );
        ud.cancel_schedule(id).await.unwrap();
        assert_eq!(
            ud.pause_schedule(id, utc("2026-11-08 02:00:00"))
                .await
                .unwrap(),
            SchedulePause::Done
        );
    }

    #[tokio::test]
    async fn schedule_恢復不補跑_週期性從現在往後算() {
        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-05 23:00:00").await;
        ud.pause_schedule(id, utc("2026-11-05 03:00:00"))
            .await
            .unwrap();

        // 暫停三天後，台北時間 11/8 10:00 恢復；下一次是台北 11/9 07:00＝UTC 11/8 23:00。
        let resumed = ud
            .resume_schedule(id, "Asia/Taipei", utc("2026-11-08 02:00:00"))
            .await
            .unwrap();
        assert_eq!(
            resumed,
            ScheduleResume::Resumed("2026-11-08 23:00:00".into())
        );
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.paused_at, None);
        assert_eq!(row.next_run.as_deref(), Some("2026-11-08 23:00:00"));
        assert_eq!(row.status, "active");

        assert_eq!(
            ud.resume_schedule(id, "Asia/Taipei", utc("2026-11-08 03:00:00"))
                .await
                .unwrap(),
            ScheduleResume::NotPaused(Some("2026-11-08 23:00:00".into())),
            "沒有暫停時不變"
        );
    }

    #[tokio::test]
    async fn schedule_一次性已過期不能恢復_改時間後可以() {
        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "2026-11-07 09:00", false, "2026-11-07 01:00:00").await;
        ud.pause_schedule(id, utc("2026-11-06 00:00:00"))
            .await
            .unwrap();

        let now = utc("2026-11-08 02:00:00");
        assert_eq!(
            ud.resume_schedule(id, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::Expired
        );
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(
            row.paused_at.as_deref(),
            Some("2026-11-06 00:00:00"),
            "維持暫停"
        );
        assert_eq!(row.next_run.as_deref(), Some("2026-11-07 01:00:00"));

        let update = ScheduleUpdate {
            cron: Some("2026-11-20 09:00".into()),
            next_run: Some("2026-11-20 01:00:00".into()),
            ..Default::default()
        };
        assert!(ud.update_schedule(id, &update).await.unwrap());
        assert!(
            ud.get_schedule(id)
                .await
                .unwrap()
                .unwrap()
                .paused_at
                .is_some(),
            "編輯不會自動恢復"
        );
        assert_eq!(
            ud.resume_schedule(id, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::Resumed("2026-11-20 01:00:00".into())
        );
    }

    #[tokio::test]
    async fn schedule_恢復_已結束與不存在與壞規格() {
        let ud = temp_userdata().await;
        let done = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        ud.cancel_schedule(done).await.unwrap();
        let now = utc("2026-11-08 02:00:00");
        assert_eq!(
            ud.resume_schedule(done, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::Done
        );
        assert_eq!(
            ud.resume_schedule(9999, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::NotFound
        );

        let broken = add_paused_candidate(&ud, "not-a-cron", true, "2026-11-08 23:00:00").await;
        ud.pause_schedule(broken, now).await.unwrap();
        assert!(matches!(
            ud.resume_schedule(broken, "Asia/Taipei", now)
                .await
                .unwrap(),
            ScheduleResume::Bad(_)
        ));
        assert!(
            ud.get_schedule(broken)
                .await
                .unwrap()
                .unwrap()
                .paused_at
                .is_some()
        );
    }

    /// 讓 `paused_at` 的更新被略過（0 列）並先把排程改成指定狀態，模擬讀取與更新之間被別人改掉。
    async fn race_on_paused_at(ud: &UserDataStore, set_clause: &str) {
        sqlx::query(sqlx::AssertSqlSafe(format!(
            "CREATE TRIGGER race BEFORE UPDATE OF paused_at ON schedules \
             BEGIN UPDATE schedules SET {set_clause} WHERE id = OLD.id; SELECT RAISE(IGNORE); END"
        )))
        .execute(&ud.pool)
        .await
        .unwrap();
    }

    #[tokio::test]
    async fn schedule_暫停更新零列時重讀並回傳實際狀態() {
        let now = utc("2026-11-08 02:00:00");
        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        race_on_paused_at(&ud, "status = 'done'").await;
        assert_eq!(
            ud.pause_schedule(id, now).await.unwrap(),
            SchedulePause::Done
        );

        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        race_on_paused_at(&ud, "paused_at = '2026-11-07 00:00:00'").await;
        assert_eq!(
            ud.pause_schedule(id, now).await.unwrap(),
            SchedulePause::AlreadyPaused
        );

        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        sqlx::query("DELETE FROM schedules WHERE id = ?")
            .bind(id)
            .execute(&ud.pool)
            .await
            .unwrap();
        assert_eq!(
            ud.pause_schedule(id, now).await.unwrap(),
            SchedulePause::NotFound
        );
    }

    #[tokio::test]
    async fn schedule_恢復更新零列時重讀並回傳實際狀態() {
        let now = utc("2026-11-08 02:00:00");
        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        ud.pause_schedule(id, utc("2026-11-07 00:00:00"))
            .await
            .unwrap();
        race_on_paused_at(&ud, "status = 'done'").await;
        assert_eq!(
            ud.resume_schedule(id, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::Done,
            "讀取後被改成 done：回錯誤而不是成功"
        );
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.status, "done");
        assert_eq!(
            row.next_run.as_deref(),
            Some("2026-11-08 23:00:00"),
            "沒有寫入新的 next_run"
        );

        let ud = temp_userdata().await;
        let id = add_paused_candidate(&ud, "0 7 * * *", true, "2026-11-08 23:00:00").await;
        ud.pause_schedule(id, utc("2026-11-07 00:00:00"))
            .await
            .unwrap();
        race_on_paused_at(&ud, "paused_at = NULL").await;
        assert_eq!(
            ud.resume_schedule(id, "Asia/Taipei", now).await.unwrap(),
            ScheduleResume::NotPaused(Some("2026-11-08 23:00:00".into())),
            "別人先恢復了"
        );
    }

    #[tokio::test]
    async fn schedule_取消後不能再更新() {
        let ud = temp_userdata().await;
        let id = ud
            .add_schedule(
                "提醒",
                "static",
                "起床",
                "0 9 * * *",
                true,
                "2026-08-02 01:00:00",
                "-100",
                None,
                "personal",
                None,
                None,
                None,
                None,
            )
            .await
            .unwrap();
        assert!(ud.cancel_schedule(id).await.unwrap());
        assert!(!ud.cancel_schedule(id).await.unwrap());
        let update = ScheduleUpdate {
            title: Some("改不了".to_string()),
            ..Default::default()
        };
        assert!(!ud.update_schedule(id, &update).await.unwrap());
    }

    #[tokio::test]
    async fn schedule_edit_可以把_project_id_設回_null() {
        let ud = temp_userdata().await;
        let pid: i64 = sqlx::query_scalar(
            "INSERT INTO projects (name, path, writable) VALUES ('p', '/tmp', 1) RETURNING id",
        )
        .fetch_one(&ud.pool)
        .await
        .unwrap();
        let id = ud
            .add_schedule(
                "提醒",
                "agent",
                "跑",
                "0 9 * * *",
                true,
                "2026-08-02 01:00:00",
                "-100",
                None,
                "personal",
                Some(pid),
                Some("claude-code"),
                None,
                None,
            )
            .await
            .unwrap();
        let update = ScheduleUpdate {
            project_id: Some(None),
            ..Default::default()
        };
        ud.update_schedule(id, &update).await.unwrap();
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.project_id, None);
    }

    #[tokio::test]
    async fn project_listing_find_與_proposal() {
        let ud = temp_userdata().await;
        sqlx::query("INSERT INTO projects (name, path, writable, description) VALUES ('demo', '/srv/demo', 0, 'x')")
            .execute(&ud.pool)
            .await
            .unwrap();
        let listed = ud.list_projects().await.unwrap();
        assert_eq!(listed.len(), 1);
        let found = ud.find_project("DEMO").await.unwrap().unwrap();
        assert_eq!(found.name, "demo");
        assert!(!found.writable);

        assert!(!ud.has_pending_proposal("newproj").await.unwrap());
        ud.add_proposal("newproj", "/srv/newproj", "desc", "because")
            .await
            .unwrap();
        assert!(ud.has_pending_proposal("newproj").await.unwrap());
    }

    #[tokio::test]
    async fn followup_建列後不會出現在_list_schedules() {
        let ud = temp_userdata().await;
        let id = ud
            .add_followup(
                "查 session",
                "用 get_status 查 job-1；完成後 followup_complete",
                "-100",
                Some("42"),
                "claude-code",
                None,
                None,
                "2026-09-06 12:05:00",
                FOLLOWUP_DEFAULT_INTERVAL_SECS,
            )
            .await
            .unwrap();
        let row = ud.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.status, "active");
        assert_eq!(row.attempt_count, 0);
        assert_eq!(row.interval_seconds, FOLLOWUP_DEFAULT_INTERVAL_SECS);
        assert_eq!(row.title, "查 session");
        assert_eq!(row.message_thread_id.as_deref(), Some("42"));

        let schedules = ud.list_schedules(50).await.unwrap();
        assert!(
            schedules.is_empty(),
            "followup 列不得出現在 list_schedules：{schedules:?}"
        );

        ud.add_schedule(
            "提醒",
            "static",
            "起床",
            "0 9 * * *",
            true,
            "2026-08-02 01:00:00",
            "-100",
            None,
            "personal",
            None,
            None,
            None,
            None,
        )
        .await
        .unwrap();
        let schedules = ud.list_schedules(50).await.unwrap();
        assert_eq!(schedules.len(), 1);
        assert_eq!(schedules[0].title, "提醒");
        let followups = ud.list_followups(50).await.unwrap();
        assert_eq!(followups.len(), 1);
        assert_eq!(followups[0].id, id);
    }

    // ---- todo_types ----

    #[tokio::test]
    async fn todo_types_新增依序排列_名稱_trim_並拒絕重複() {
        let ud = temp_userdata().await;
        assert!(ud.list_todo_types().await.unwrap().is_empty());

        let life = ud.add_todo_type(" 生活 ").await.unwrap();
        let work = ud.add_todo_type("工作").await.unwrap();
        let types = ud.list_todo_types().await.unwrap();
        assert_eq!(
            types.iter().map(|t| t.name.as_str()).collect::<Vec<_>>(),
            vec!["生活", "工作"]
        );
        assert_eq!(types[0].id, life);
        assert_eq!(types[1].id, work);
        assert!(types[0].sort_order < types[1].sort_order);
        assert!(types.iter().all(|t| t.todo_count == 0));

        assert!(matches!(
            ud.add_todo_type(" 工作 ").await,
            Err(TodoTypeError::Duplicate)
        ));
        assert_eq!(ud.list_todo_types().await.unwrap().len(), 2);
    }

    #[tokio::test]
    async fn todo_types_名稱驗證() {
        let ud = temp_userdata().await;
        assert!(matches!(
            ud.add_todo_type("   ").await,
            Err(TodoTypeError::Empty)
        ));
        assert!(matches!(
            ud.add_todo_type(&"字".repeat(21)).await,
            Err(TodoTypeError::TooLong)
        ));
        assert!(ud.add_todo_type(&"字".repeat(20)).await.is_ok());
    }

    #[tokio::test]
    async fn todo_types_改名與調整順序() {
        let ud = temp_userdata().await;
        let life = ud.add_todo_type("生活").await.unwrap();
        let work = ud.add_todo_type("工作").await.unwrap();

        ud.update_todo_type(work, None, Some(-1), None)
            .await
            .unwrap();
        let names: Vec<String> = ud
            .list_todo_types()
            .await
            .unwrap()
            .into_iter()
            .map(|t| t.name)
            .collect();
        assert_eq!(names, vec!["工作", "生活"]);

        ud.update_todo_type(work, Some(" 公事 "), None, None)
            .await
            .unwrap();
        let types = ud.list_todo_types().await.unwrap();
        assert_eq!(types[0].id, work);
        assert_eq!(types[0].name, "公事");

        ud.update_todo_type(work, Some("公事"), None, None)
            .await
            .unwrap();
        assert!(matches!(
            ud.update_todo_type(work, Some("生活"), None, None).await,
            Err(TodoTypeError::Duplicate)
        ));
        assert!(matches!(
            ud.update_todo_type(9999, Some("x"), None, None).await,
            Err(TodoTypeError::NotFound)
        ));
        assert!(matches!(
            ud.update_todo_type(life, Some(""), None, None).await,
            Err(TodoTypeError::Empty)
        ));
    }

    #[tokio::test]
    async fn todo_types_刪除回傳清除筆數且未知_id_為_not_found() {
        let ud = temp_userdata().await;
        let id = ud.add_todo_type("工作").await.unwrap();
        assert_eq!(ud.delete_todo_type(id).await.unwrap(), 0);
        assert!(ud.list_todo_types().await.unwrap().is_empty());
        assert!(matches!(
            ud.delete_todo_type(id).await,
            Err(TodoTypeError::NotFound)
        ));
    }

    #[tokio::test]
    async fn todo_types_todos_有_type_id_欄位時計數並於刪除時清空() {
        let ud = temp_userdata().await;
        let work = ud.add_todo_type("工作").await.unwrap();
        let life = ud.add_todo_type("生活").await.unwrap();
        for (content, type_id) in [
            ("a", Some(work)),
            ("b", Some(work)),
            ("c", Some(life)),
            ("d", None),
        ] {
            let todo = ud.add_todo(content, None).await.unwrap();
            sqlx::query("UPDATE todos SET type_id = ? WHERE id = ?")
                .bind(type_id)
                .bind(todo)
                .execute(ud.pool())
                .await
                .unwrap();
        }

        let counts: Vec<(String, i64)> = ud
            .list_todo_types()
            .await
            .unwrap()
            .into_iter()
            .map(|t| (t.name, t.todo_count))
            .collect();
        assert_eq!(
            counts,
            vec![("工作".to_string(), 2), ("生活".to_string(), 1)]
        );

        assert_eq!(ud.delete_todo_type(work).await.unwrap(), 2);
        let remaining: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(ud.pool())
            .await
            .unwrap();
        assert_eq!(remaining, 4, "待辦本身不刪除");
        let cleared: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos WHERE type_id IS NULL")
            .fetch_one(ud.pool())
            .await
            .unwrap();
        assert_eq!(cleared, 3);
    }

    fn titled(title: &str) -> TodoDraft {
        TodoDraft {
            title: title.into(),
            ..TodoDraft::default()
        }
    }

    fn taipei_example() -> TodoClock {
        TodoClock {
            timezone: "Asia/Taipei".into(),
            now: DateTime::parse_from_rfc3339("2026-11-18T02:30:00Z")
                .unwrap()
                .with_timezone(&Utc),
        }
    }

    fn utc_clock() -> TodoClock {
        TodoClock {
            timezone: "UTC".into(),
            now: Utc::now(),
        }
    }

    #[tokio::test]
    async fn legacy_todo_display_title_falls_back_to_content() {
        let ud = temp_userdata().await;
        let id = ud.add_todo("買牛奶", None).await.unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.title, "");
        assert_eq!(row.content, "買牛奶");
        assert_eq!(row.display_title(), "買牛奶");
    }

    #[tokio::test]
    async fn blank_title_is_rejected() {
        let ud = temp_userdata().await;
        let err = ud.create_todo(titled("  ")).await.unwrap_err();
        assert!(matches!(err, TodoWriteError::BlankTitle));
        let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(ud.pool())
            .await
            .unwrap();
        assert_eq!(count, 0);
    }

    #[tokio::test]
    async fn deleting_type_clears_it_from_todos() {
        let ud = temp_userdata().await;
        let work = ud.add_todo_type("工作").await.unwrap();
        let mut first = titled("甲");
        first.type_id = Some(work);
        let mut second = titled("乙");
        second.type_id = Some(work);
        ud.create_todo(first).await.unwrap();
        ud.create_todo(second).await.unwrap();
        assert_eq!(ud.delete_todo_type(work).await.unwrap(), 2);
        let rows = ud.list_todos(None, 10).await.unwrap();
        assert_eq!(rows.len(), 2);
        assert!(rows.iter().all(|row| row.type_id.is_none()));
    }

    #[tokio::test]
    async fn start_after_due_is_rejected() {
        let ud = temp_userdata().await;
        let mut draft = titled("報價");
        draft.start_at = Some("2026-11-20".into());
        draft.due_at = Some("2026-11-18".into());
        let err = ud.create_todo(draft).await.unwrap_err();
        assert!(matches!(err, TodoWriteError::StartAfterDue));
        let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(ud.pool())
            .await
            .unwrap();
        assert_eq!(count, 0);
    }

    #[tokio::test]
    async fn same_day_start_time_and_date_due_is_accepted() {
        let ud = temp_userdata().await;
        let mut draft = titled("報價");
        draft.start_at = Some("2026-11-20 14:00".into());
        draft.due_at = Some("2026-11-20".into());
        let id = ud.create_todo(draft).await.unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.start_at.as_deref(), Some("2026-11-20 14:00"));
        assert_eq!(row.due_at.as_deref(), Some("2026-11-20"));
    }

    #[tokio::test]
    async fn todo_auto_start_fills_empty_start() {
        let ud = temp_userdata().await;
        let id = ud.create_todo(titled("報價")).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("doing".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.status, "doing", "狀態應變成進行中: {row:?}");
        assert_eq!(
            row.start_at.as_deref(),
            Some("2026-11-18 10:30"),
            "Asia/Taipei 的 2026-11-18T02:30:00Z 應寫成開始時間: {row:?}"
        );
    }

    #[tokio::test]
    async fn todo_auto_start_keeps_existing_start() {
        let ud = temp_userdata().await;
        let mut draft = titled("報價");
        draft.start_at = Some("2026-11-10".into());
        let id = ud.create_todo(draft).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("doing".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.start_at.as_deref(), Some("2026-11-10"));
    }

    #[tokio::test]
    async fn todo_auto_start_overdue_still_fills() {
        let ud = temp_userdata().await;
        let mut draft = titled("過期");
        draft.due_at = Some("2026-11-01".into());
        let id = ud.create_todo(draft).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("doing".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.status, "doing");
        assert_eq!(row.start_at.as_deref(), Some("2026-11-18 10:30"));
    }

    #[tokio::test]
    async fn todo_auto_start_reopening_keeps_start() {
        let ud = temp_userdata().await;
        let mut draft = titled("報價");
        draft.start_at = Some("2026-11-18 10:30".into());
        let id = ud.create_todo(draft).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("doing".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                status: Some("open".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.status, "open");
        assert_eq!(row.start_at.as_deref(), Some("2026-11-18 10:30"));
    }

    #[tokio::test]
    async fn todo_auto_start_fields_and_status_fill_empty_start() {
        let ud = temp_userdata().await;
        let id = ud.create_todo(titled("報價")).await.unwrap();
        ud.update_todo(
            id,
            TodoUpdate {
                title: Some("新標題".into()),
                status: Some("doing".into()),
                ..TodoUpdate::default()
            },
            &taipei_example(),
        )
        .await
        .unwrap();
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.title, "新標題");
        assert_eq!(row.start_at.as_deref(), Some("2026-11-18 10:30"));
    }

    #[tokio::test]
    async fn todo_auto_start_set_status_fills_empty_start() {
        let ud = temp_userdata().await;
        let id = ud.create_todo(titled("報價")).await.unwrap();
        assert!(
            ud.set_todo_status(id, "doing", &taipei_example())
                .await
                .unwrap()
        );
        let row = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(row.status, "doing");
        assert_eq!(row.start_at.as_deref(), Some("2026-11-18 10:30"));
    }

    #[tokio::test]
    async fn reopening_clears_completed_at() {
        let ud = temp_userdata().await;
        let id = ud.create_todo(titled("買牛奶")).await.unwrap();
        assert!(ud.set_todo_status(id, "done", &utc_clock()).await.unwrap());
        let done = ud.get_todo(id).await.unwrap().unwrap();
        assert!(done.completed_at.is_some());
        let kept = done.completed_at.clone();
        assert!(!ud.set_todo_status(id, "done", &utc_clock()).await.unwrap());
        let again = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(again.completed_at, kept);
        assert!(ud.set_todo_status(id, "open", &utc_clock()).await.unwrap());
        let open = ud.get_todo(id).await.unwrap().unwrap();
        assert_eq!(open.completed_at, None);
    }

    #[tokio::test]
    async fn create_todo_records_manual_and_inbox_candidate_source() {
        let ud = temp_userdata().await;
        let mut manual = titled("買牛奶");
        manual.source_type = Some("manual".into());
        manual.source = Some("{}".into());
        let manual_id = ud.create_todo(manual).await.unwrap();
        let manual_row = ud.get_todo(manual_id).await.unwrap().unwrap();
        assert_eq!(manual_row.source_type.as_deref(), Some("manual"));
        assert_eq!(manual_row.source.as_deref(), Some("{}"));

        let mut candidate = titled("回覆");
        candidate.source_type = Some("inbox_candidate".into());
        candidate.source = Some(r#"{"chat_id":-100,"thread_id":"42","message_id":500}"#.into());
        let candidate_id = ud.create_todo(candidate).await.unwrap();
        let row = ud.get_todo(candidate_id).await.unwrap().unwrap();
        assert_eq!(row.source_type.as_deref(), Some("inbox_candidate"));
        assert!(row.source.unwrap().contains("\"message_id\":500"));
    }
}
