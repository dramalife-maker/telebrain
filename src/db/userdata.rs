//! MCP server 那一側的 DB 存取：todos / schedules（完整 CRUD）/ projects（唯讀）/
//! project_proposals。
//!
//! 對應 Python 版 `db/userdata.py`。Python 版對 telebrain 主行程與 MCP server
//! 分別開一條 sqlite3 連線，是因為兩者是不同 process；Rust 版把 MCP server
//! 跑在同一個 tokio runtime 裡（見 `mcp/server.rs` 的說明），所以這裡直接共用
//! `db/store.rs` 開好的同一個 sqlx pool，不再另外 connect 一次。

use sqlx::sqlite::SqlitePool;
use sqlx::Row;

use super::store::{schedule_from_row, ScheduleRow};

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct TodoRow {
    pub id: i64,
    pub content: String,
    pub status: String,
    pub due_at: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct MemoryRow {
    pub id: i64,
    pub content: String,
}

/// 明確長期記憶寫入上限（程式常數，非 config）。
pub const MEMORY_MAX_CHARS: usize = 800;
pub const MEMORY_MAX_COUNT: i64 = 50;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum MemoryAddError {
    Empty,
    TooLong,
    AtLimit,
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

pub struct UserDataStore {
    pool: SqlitePool,
}

impl UserDataStore {
    pub fn new(pool: SqlitePool) -> Self {
        Self { pool }
    }

    // ---- todos ----

    pub async fn add_todo(&self, content: &str, due_at: Option<&str>) -> sqlx::Result<i64> {
        sqlx::query_scalar("INSERT INTO todos (content, due_at) VALUES (?, ?) RETURNING id")
            .bind(content)
            .bind(due_at)
            .fetch_one(&self.pool)
            .await
    }

    pub async fn list_todos(&self, status: Option<&str>, limit: i64) -> sqlx::Result<Vec<TodoRow>> {
        let rows = match status {
            Some(status) => {
                sqlx::query(
                    "SELECT id, content, status, due_at FROM todos WHERE status = ? \
                     ORDER BY due_at IS NULL, due_at, id LIMIT ?",
                )
                .bind(status)
                .bind(limit)
                .fetch_all(&self.pool)
                .await?
            }
            None => {
                sqlx::query(
                    "SELECT id, content, status, due_at FROM todos \
                     ORDER BY due_at IS NULL, due_at, id LIMIT ?",
                )
                .bind(limit)
                .fetch_all(&self.pool)
                .await?
            }
        };
        Ok(rows
            .into_iter()
            .map(|r| TodoRow { id: r.get("id"), content: r.get("content"), status: r.get("status"), due_at: r.get("due_at") })
            .collect())
    }

    pub async fn set_todo_status(&self, todo_id: i64, status: &str) -> sqlx::Result<bool> {
        let result = sqlx::query(
            "UPDATE todos SET status = ?, updated_at = datetime('now') WHERE id = ? AND status != ?",
        )
        .bind(status)
        .bind(todo_id)
        .bind(status)
        .execute(&self.pool)
        .await?;
        Ok(result.rows_affected() > 0)
    }

    pub async fn todo_exists(&self, todo_id: i64) -> sqlx::Result<bool> {
        let row: Option<i64> = sqlx::query_scalar("SELECT 1 FROM todos WHERE id = ?")
            .bind(todo_id)
            .fetch_optional(&self.pool)
            .await?;
        Ok(row.is_some())
    }

    // ---- memories ----

    pub async fn add_memory(&self, content: &str) -> Result<i64, MemoryAddError> {
        let content = content.trim();
        if content.is_empty() {
            return Err(MemoryAddError::Empty);
        }
        if content.chars().count() > MEMORY_MAX_CHARS {
            return Err(MemoryAddError::TooLong);
        }
        let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM memories")
            .fetch_one(&self.pool)
            .await
            .map_err(|e| MemoryAddError::Db(e.to_string()))?;
        if count >= MEMORY_MAX_COUNT {
            return Err(MemoryAddError::AtLimit);
        }
        sqlx::query_scalar("INSERT INTO memories (content) VALUES (?) RETURNING id")
            .bind(content)
            .fetch_one(&self.pool)
            .await
            .map_err(|e| MemoryAddError::Db(e.to_string()))
    }

    pub async fn list_memories(&self) -> sqlx::Result<Vec<MemoryRow>> {
        let rows = sqlx::query("SELECT id, content FROM memories ORDER BY id")
            .fetch_all(&self.pool)
            .await?;
        Ok(rows
            .into_iter()
            .map(|r| MemoryRow {
                id: r.get("id"),
                content: r.get("content"),
            })
            .collect())
    }

    pub async fn remove_memory(&self, id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query("DELETE FROM memories WHERE id = ?")
            .bind(id)
            .execute(&self.pool)
            .await?;
        Ok(result.rows_affected() > 0)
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
    ) -> sqlx::Result<i64> {
        sqlx::query_scalar(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model) \
             VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id",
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
        .fetch_one(&self.pool)
        .await
    }

    pub async fn get_schedule(&self, schedule_id: i64) -> sqlx::Result<Option<ScheduleRow>> {
        let row = sqlx::query(
            "SELECT id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model \
             FROM schedules WHERE id = ?",
        )
        .bind(schedule_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(schedule_from_row))
    }

    /// 部分更新一筆 active 排程；只有帶值的欄位會被改動。
    pub async fn update_schedule(&self, schedule_id: i64, update: &ScheduleUpdate) -> sqlx::Result<bool> {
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
        qb.push(" WHERE id = ").push_bind(schedule_id).push(" AND status = 'active'");
        let result = qb.build().execute(&self.pool).await?;
        Ok(result.rows_affected() > 0)
    }

    pub async fn list_schedules(&self, limit: i64) -> sqlx::Result<Vec<ScheduleRow>> {
        let rows = sqlx::query(
            "SELECT id, title, kind, prompt, cron, is_recurring, next_run, status, chat_id, \
             message_thread_id, sphere, project_id, agent_type, agent_model \
             FROM schedules ORDER BY status = 'done', next_run IS NULL, next_run LIMIT ?",
        )
        .bind(limit)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(schedule_from_row).collect())
    }

    /// 把 status 設為 done；列不存在或已是 done 時回 false。
    pub async fn cancel_schedule(&self, schedule_id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query("UPDATE schedules SET status = 'done' WHERE id = ? AND status = 'active'")
            .bind(schedule_id)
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

    pub async fn add_proposal(&self, name: &str, path: &str, description: &str, reason: &str) -> sqlx::Result<i64> {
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

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;

    async fn temp_userdata() -> UserDataStore {
        let dir = std::env::temp_dir().join(format!("telebrain-userdata-test-{}", uuid::Uuid::new_v4()));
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
        assert!(ud.set_todo_status(id, "done").await.unwrap());
        assert!(!ud.set_todo_status(id, "done").await.unwrap());
    }

    #[tokio::test]
    async fn todo_exists_有跟沒有() {
        let ud = temp_userdata().await;
        let id = ud.add_todo("x", None).await.unwrap();
        assert!(ud.todo_exists(id).await.unwrap());
        assert!(!ud.todo_exists(id + 1000).await.unwrap());
    }

    #[tokio::test]
    async fn memory_新增列出覆寫上限與刪除() {
        let ud = temp_userdata().await;
        assert_eq!(ud.add_memory("").await.unwrap_err(), MemoryAddError::Empty);
        assert_eq!(
            ud.add_memory(&"x".repeat(MEMORY_MAX_CHARS + 1)).await.unwrap_err(),
            MemoryAddError::TooLong
        );
        let id = ud.add_memory("回覆要短").await.unwrap();
        let listed = ud.list_memories().await.unwrap();
        assert_eq!(listed.len(), 1);
        assert_eq!(listed[0].id, id);
        assert_eq!(listed[0].content, "回覆要短");
        assert!(ud.remove_memory(id).await.unwrap());
        assert!(!ud.remove_memory(id).await.unwrap());
        assert!(ud.list_memories().await.unwrap().is_empty());
    }

    #[tokio::test]
    async fn memory_達條數上限拒絕() {
        let ud = temp_userdata().await;
        for i in 0..MEMORY_MAX_COUNT {
            ud.add_memory(&format!("m{i}")).await.unwrap();
        }
        assert_eq!(ud.add_memory("overflow").await.unwrap_err(), MemoryAddError::AtLimit);
    }

    #[tokio::test]
    async fn schedule_新增查詢與更新() {
        let ud = temp_userdata().await;
        let id = ud
            .add_schedule("提醒", "static", "起床", "0 9 * * *", true, "2026-08-02 01:00:00", "-100", None, "personal", None, None, None)
            .await
            .unwrap();
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.title, "提醒");

        let mut update = ScheduleUpdate::default();
        update.title = Some("新標題".to_string());
        assert!(ud.update_schedule(id, &update).await.unwrap());
        let row = ud.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.title, "新標題");
    }

    #[tokio::test]
    async fn schedule_取消後不能再更新() {
        let ud = temp_userdata().await;
        let id = ud
            .add_schedule("提醒", "static", "起床", "0 9 * * *", true, "2026-08-02 01:00:00", "-100", None, "personal", None, None, None)
            .await
            .unwrap();
        assert!(ud.cancel_schedule(id).await.unwrap());
        assert!(!ud.cancel_schedule(id).await.unwrap());
        let mut update = ScheduleUpdate::default();
        update.title = Some("改不了".to_string());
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
            .add_schedule("提醒", "agent", "跑", "0 9 * * *", true, "2026-08-02 01:00:00", "-100", None, "personal", Some(pid), Some("claude-code"), None)
            .await
            .unwrap();
        let mut update = ScheduleUpdate::default();
        update.project_id = Some(None);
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
        ud.add_proposal("newproj", "/srv/newproj", "desc", "because").await.unwrap();
        assert!(ud.has_pending_proposal("newproj").await.unwrap());
    }
}
