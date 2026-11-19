//! telebrain 這一側的 SQLite 存取：sessions / audit_log，外加 schedules.next_run。
//!
//! 對應 Python 版 `db/store.py`。使用者資料（todos / schedules / projects）
//! 由 MCP server 那一側寫（Rust 版對應模組留到 M6），兩個行程同時寫，
//! 所以 schema 裡的 WAL + busy_timeout 是必要的——這點跟 Python 版一致，
//! schema.sql 原封不動沿用。

use std::collections::{HashMap, HashSet};
use std::path::Path;
use std::sync::Arc;
use std::time::Duration;

use sqlx::Row;
use sqlx::sqlite::{SqliteConnectOptions, SqliteJournalMode, SqlitePool, SqlitePoolOptions};

use crate::settings::EventHub;

pub const SCHEMA_SQL: &str = include_str!("schema.sql");

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Project {
    pub id: i64,
    pub name: String,
    pub path: String,
    pub writable: bool,
    pub description: String,
    pub system_prompt: Option<String>,
}

#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SessionRecord {
    pub chat_id: String,
    pub thread_id: Option<String>,
    pub acp_session_id: String,
    pub agent: String,
    pub project_id: Option<i64>,
    pub system_prompt: Option<String>,
    pub summary: Option<String>,
}

/// `/task` 抽取用的候選專案：name / description / aliases。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ProjectCandidate {
    pub name: String,
    pub description: String,
    pub aliases: String,
}

/// 設定頁「Session」分頁瀏覽用；比 `SessionRecord` 多帶 `project_name` 與 `updated_at`。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct SessionSummary {
    pub chat_id: String,
    pub thread_id: Option<String>,
    pub acp_session_id: String,
    pub agent: String,
    pub project_name: Option<String>,
    pub summary: Option<String>,
    pub updated_at: String,
}

/// 設定頁「排程」分頁瀏覽用；比 `ScheduleRow` 多帶 `project_name`，省略 `prompt`。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ScheduleSummary {
    pub id: i64,
    pub title: String,
    pub kind: String,
    pub cron: String,
    pub is_recurring: bool,
    pub next_run: Option<String>,
    pub status: String,
    pub chat_id: String,
    pub message_thread_id: Option<String>,
    pub sphere: String,
    pub project_name: Option<String>,
    pub agent_type: Option<String>,
    pub agent_model: Option<String>,
    pub template_id: Option<i64>,
    pub paused_at: Option<String>,
    pub last_run_at: Option<String>,
    pub last_result: Option<String>,
    pub last_error: Option<String>,
}

pub struct Store {
    pool: SqlitePool,
    /// 同一時間只跑一輪外部同步。設定 API 與背景迴圈共用這一把。
    sync: std::sync::Arc<crate::todo_sync::engine::SyncControl>,
}

impl Store {
    /// 開啟主資料庫；不安裝 update hook（測試／CLI／暫時讀取用）。
    pub async fn connect(path: impl AsRef<Path>) -> sqlx::Result<Self> {
        Self::connect_with_events(path, None).await
    }

    /// 開啟主資料庫；若提供 `events`，以 `after_connect` 為每條連線安裝 update hook。
    pub async fn connect_with_events(
        path: impl AsRef<Path>,
        events: Option<Arc<EventHub>>,
    ) -> sqlx::Result<Self> {
        let options = SqliteConnectOptions::new()
            .filename(path.as_ref())
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal)
            .foreign_keys(true)
            .busy_timeout(Duration::from_millis(5000));
        let mut pool_opts = SqlitePoolOptions::new().max_connections(5);
        if let Some(hub) = events {
            pool_opts = pool_opts.after_connect(move |conn, _meta| {
                let hub = Arc::clone(&hub);
                Box::pin(async move { crate::settings::install_update_hook(conn, hub).await })
            });
        }
        let pool = pool_opts.connect_with(options).await?;
        apply_schema(&pool).await?;
        seed_models(&pool).await?;
        let _ = crate::db::settings::import_yaml_if_empty(&pool, path.as_ref()).await?;
        Ok(Self {
            pool,
            sync: crate::todo_sync::engine::SyncControl::production(),
        })
    }

    pub async fn close(&self) {
        self.pool.close().await;
    }

    /// 底層連線池；`/project` 指令走同一個 pool（sqlx pool 本身處理併發，
    /// 不像 Python 版 sqlite3 module 需要另開一條連線）。
    pub fn pool(&self) -> &SqlitePool {
        &self.pool
    }

    pub fn sync(&self) -> std::sync::Arc<crate::todo_sync::engine::SyncControl> {
        self.sync.clone()
    }

    // ---- projects ----

    pub async fn get_project(&self, project_id: i64) -> sqlx::Result<Option<Project>> {
        let row = sqlx::query(
            "SELECT id, name, path, writable, description, system_prompt \
             FROM projects WHERE id = ? AND enabled = 1",
        )
        .bind(project_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(project_from_row))
    }

    pub async fn find_project(&self, name: &str) -> sqlx::Result<Option<Project>> {
        let row = sqlx::query(
            "SELECT id, name, path, writable, description, system_prompt \
             FROM projects WHERE enabled = 1 AND lower(name) = lower(?)",
        )
        .bind(name)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(project_from_row))
    }

    /// enabled 專案的 name / description / aliases，供 /task 抽取用。
    pub async fn list_enabled_project_candidates(&self) -> sqlx::Result<Vec<ProjectCandidate>> {
        let rows = sqlx::query(
            "SELECT name, description, aliases FROM projects \
             WHERE enabled = 1 ORDER BY name",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|row| ProjectCandidate {
                name: row.get("name"),
                description: row.get("description"),
                aliases: row.get("aliases"),
            })
            .collect())
    }

    // ---- sessions ----

    /// 寫入或覆寫一筆 session；一般對話（`thread_id` 為 `None`）每個 chat 至多一筆。
    pub async fn upsert_session(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        acp_session_id: &str,
        agent: &str,
        project_id: Option<i64>,
        system_prompt: Option<&str>,
    ) -> sqlx::Result<()> {
        match thread_id {
            None => {
                let existing: Option<i64> = sqlx::query_scalar(
                    "SELECT rowid FROM sessions WHERE chat_id = ? AND thread_id IS NULL",
                )
                .bind(chat_id)
                .fetch_optional(&self.pool)
                .await?;
                if let Some(rowid) = existing {
                    sqlx::query(
                        "UPDATE sessions SET acp_session_id = ?, agent = ?, \
                         project_id = ?, system_prompt = ?, updated_at = datetime('now') \
                         WHERE rowid = ?",
                    )
                    .bind(acp_session_id)
                    .bind(agent)
                    .bind(project_id)
                    .bind(system_prompt)
                    .bind(rowid)
                    .execute(&self.pool)
                    .await?;
                } else {
                    sqlx::query(
                        "INSERT INTO sessions \
                         (chat_id, thread_id, acp_session_id, agent, project_id, system_prompt) \
                         VALUES (?, NULL, ?, ?, ?, ?)",
                    )
                    .bind(chat_id)
                    .bind(acp_session_id)
                    .bind(agent)
                    .bind(project_id)
                    .bind(system_prompt)
                    .execute(&self.pool)
                    .await?;
                }
            }
            Some(thread_id) => {
                sqlx::query(
                    "INSERT INTO sessions \
                     (chat_id, thread_id, acp_session_id, agent, project_id, system_prompt) \
                     VALUES (?, ?, ?, ?, ?, ?) \
                     ON CONFLICT(chat_id, thread_id) DO UPDATE SET \
                     acp_session_id = excluded.acp_session_id, \
                     agent = excluded.agent, \
                     project_id = excluded.project_id, \
                     system_prompt = excluded.system_prompt, \
                     updated_at = datetime('now')",
                )
                .bind(chat_id)
                .bind(thread_id)
                .bind(acp_session_id)
                .bind(agent)
                .bind(project_id)
                .bind(system_prompt)
                .execute(&self.pool)
                .await?;
            }
        }
        Ok(())
    }

    /// 只更新 `sessions.system_prompt`；空字串／`None` 存 `NULL`。
    pub async fn set_session_system_prompt(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        text: Option<&str>,
    ) -> sqlx::Result<()> {
        let value = text.filter(|s| !s.is_empty());
        match thread_id {
            None => {
                sqlx::query(
                    "UPDATE sessions SET system_prompt = ?, updated_at = datetime('now') \
                     WHERE chat_id = ? AND thread_id IS NULL",
                )
                .bind(value)
                .bind(chat_id)
                .execute(&self.pool)
                .await?;
            }
            Some(thread_id) => {
                sqlx::query(
                    "UPDATE sessions SET system_prompt = ?, updated_at = datetime('now') \
                     WHERE chat_id = ? AND thread_id = ?",
                )
                .bind(value)
                .bind(chat_id)
                .bind(thread_id)
                .execute(&self.pool)
                .await?;
            }
        }
        Ok(())
    }

    /// 只更新 `sessions.summary`；空字串／`None` 存 `NULL`。
    pub async fn set_session_summary(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        text: Option<&str>,
    ) -> sqlx::Result<()> {
        let value = text.filter(|s| !s.is_empty());
        match thread_id {
            None => {
                sqlx::query(
                    "UPDATE sessions SET summary = ?, updated_at = datetime('now') \
                     WHERE chat_id = ? AND thread_id IS NULL",
                )
                .bind(value)
                .bind(chat_id)
                .execute(&self.pool)
                .await?;
            }
            Some(thread_id) => {
                sqlx::query(
                    "UPDATE sessions SET summary = ?, updated_at = datetime('now') \
                     WHERE chat_id = ? AND thread_id = ?",
                )
                .bind(value)
                .bind(chat_id)
                .bind(thread_id)
                .execute(&self.pool)
                .await?;
            }
        }
        Ok(())
    }

    pub async fn get_session(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
    ) -> sqlx::Result<Option<SessionRecord>> {
        let row = match thread_id {
            None => {
                sqlx::query(
                    "SELECT chat_id, thread_id, acp_session_id, agent, project_id, system_prompt, summary \
                     FROM sessions WHERE chat_id = ? AND thread_id IS NULL",
                )
                .bind(chat_id)
                .fetch_optional(&self.pool)
                .await?
            }
            Some(thread_id) => {
                sqlx::query(
                    "SELECT chat_id, thread_id, acp_session_id, agent, project_id, system_prompt, summary \
                     FROM sessions WHERE chat_id = ? AND thread_id = ?",
                )
                .bind(chat_id)
                .bind(thread_id)
                .fetch_optional(&self.pool)
                .await?
            }
        };
        Ok(row.map(session_from_row))
    }

    pub async fn delete_session(&self, chat_id: &str, thread_id: Option<&str>) -> sqlx::Result<()> {
        match thread_id {
            None => {
                sqlx::query("DELETE FROM sessions WHERE chat_id = ? AND thread_id IS NULL")
                    .bind(chat_id)
                    .execute(&self.pool)
                    .await?;
            }
            Some(thread_id) => {
                sqlx::query("DELETE FROM sessions WHERE chat_id = ? AND thread_id = ?")
                    .bind(chat_id)
                    .bind(thread_id)
                    .execute(&self.pool)
                    .await?;
            }
        }
        Ok(())
    }

    pub async fn has_session(&self, chat_id: &str, thread_id: Option<&str>) -> sqlx::Result<bool> {
        Ok(self.get_session(chat_id, thread_id).await?.is_some())
    }

    /// 設定頁「Session」分頁用；依 `updated_at` 新到舊排序。
    pub async fn list_all_sessions(&self) -> sqlx::Result<Vec<SessionSummary>> {
        let rows = sqlx::query(
            "SELECT s.chat_id, s.thread_id, s.acp_session_id, s.agent, \
             p.name AS project_name, s.summary, s.updated_at \
             FROM sessions s LEFT JOIN projects p ON p.id = s.project_id \
             ORDER BY s.updated_at DESC",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|row| SessionSummary {
                chat_id: row.get("chat_id"),
                thread_id: row.get("thread_id"),
                acp_session_id: row.get("acp_session_id"),
                agent: row.get("agent"),
                project_name: row.get("project_name"),
                summary: row.get("summary"),
                updated_at: row.get("updated_at"),
            })
            .collect())
    }

    // ---- agent_models ----

    pub async fn list_models(&self, profile: &str) -> sqlx::Result<Vec<ModelRow>> {
        let rows = sqlx::query(
            "SELECT profile, model_id, label, source, enabled FROM agent_models \
             WHERE profile = ? ORDER BY rowid",
        )
        .bind(profile)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(model_row_from_row).collect())
    }

    /// CLI 刷新成功：保留既有 `enabled`，upsert 新列，刪除新清單裡沒有的舊 `cli` 列。
    pub async fn refresh_cli_models(
        &self,
        profile: &str,
        models: &[(String, String)],
    ) -> sqlx::Result<()> {
        replace_models_preserving_enabled(&self.pool, profile, "cli", models).await
    }

    /// 更新指定模型的啟用狀態；回傳是否真的有列被更新。
    pub async fn set_model_enabled(
        &self,
        profile: &str,
        model_id: &str,
        enabled: bool,
    ) -> sqlx::Result<bool> {
        let result =
            sqlx::query("UPDATE agent_models SET enabled = ? WHERE profile = ? AND model_id = ?")
                .bind(i64::from(enabled))
                .bind(profile)
                .bind(model_id)
                .execute(&self.pool)
                .await?;
        Ok(result.rows_affected() > 0)
    }

    // ---- audit_log ----

    pub async fn add_audit_log(&self, content: &str) -> sqlx::Result<()> {
        sqlx::query("INSERT INTO audit_log (content) VALUES (?)")
            .bind(content)
            .execute(&self.pool)
            .await?;
        Ok(())
    }

    pub async fn recent_audit_log(&self, limit: i64) -> sqlx::Result<Vec<String>> {
        let rows = sqlx::query("SELECT content FROM audit_log ORDER BY id DESC LIMIT ?")
            .bind(limit)
            .fetch_all(&self.pool)
            .await?;
        let mut contents: Vec<String> = rows.into_iter().map(|r| r.get("content")).collect();
        contents.reverse();
        Ok(contents)
    }

    // ---- schedules ----

    /// 到期（`status = 'active'` 且 `next_run <= now_iso`）的排程；`now_iso` 為
    /// `SQLITE_FORMAT` 格式的 UTC 字串。
    pub async fn due_schedules(&self, now_iso: &str) -> sqlx::Result<Vec<ScheduleRow>> {
        let rows = sqlx::query(
            "SELECT id, title, kind, prompt, cron, is_recurring, next_run, status, \
             chat_id, message_thread_id, sphere, project_id, agent_type, agent_model, \
             template_id, paused_at, last_run_at, last_result, last_error \
             FROM schedules WHERE status = 'active' AND paused_at IS NULL \
             AND next_run IS NOT NULL AND next_run <= ? ORDER BY id",
        )
        .bind(now_iso)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(schedule_from_row).collect())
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

    pub async fn set_next_run(&self, schedule_id: i64, next_run: Option<&str>) -> sqlx::Result<()> {
        sqlx::query("UPDATE schedules SET next_run = ? WHERE id = ?")
            .bind(next_run)
            .bind(schedule_id)
            .execute(&self.pool)
            .await?;
        Ok(())
    }

    /// 寫入最近一次執行紀錄；`result` 為 `ok`、`failed` 或 `skipped`，`error` 在 `ok`／`skipped` 時為 `None`。
    pub async fn record_schedule_run(
        &self,
        schedule_id: i64,
        run_at: &str,
        result: &str,
        error: Option<&str>,
    ) -> sqlx::Result<()> {
        sqlx::query(
            "UPDATE schedules SET last_run_at = ?, last_result = ?, last_error = ? WHERE id = ?",
        )
        .bind(run_at)
        .bind(result)
        .bind(error)
        .bind(schedule_id)
        .execute(&self.pool)
        .await?;
        Ok(())
    }

    /// 將排程標為 done（終態）。
    pub async fn cancel_schedule(&self, schedule_id: i64) -> sqlx::Result<()> {
        sqlx::query("UPDATE schedules SET status = 'done' WHERE id = ?")
            .bind(schedule_id)
            .execute(&self.pool)
            .await?;
        Ok(())
    }

    /// 設定頁「排程」分頁用；依 `status`（active 優先）再依 `next_run` 排序。
    pub async fn list_all_schedules(&self) -> sqlx::Result<Vec<ScheduleSummary>> {
        let rows = sqlx::query(
            "SELECT s.id, s.title, s.kind, s.cron, s.is_recurring, s.next_run, s.status, \
             s.chat_id, s.message_thread_id, s.sphere, p.name AS project_name, \
             s.agent_type, s.agent_model, s.template_id, s.paused_at, s.last_run_at, \
             s.last_result, s.last_error \
             FROM schedules s LEFT JOIN projects p ON p.id = s.project_id \
             ORDER BY s.status = 'done', s.next_run IS NULL, s.next_run",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows
            .into_iter()
            .map(|row| ScheduleSummary {
                id: row.get("id"),
                title: row.get("title"),
                kind: row.get("kind"),
                cron: row.get("cron"),
                is_recurring: row.get::<i64, _>("is_recurring") != 0,
                next_run: row.get("next_run"),
                status: row.get("status"),
                chat_id: row.get("chat_id"),
                message_thread_id: row.get("message_thread_id"),
                sphere: row.get("sphere"),
                project_name: row.get("project_name"),
                agent_type: row.get("agent_type"),
                agent_model: row.get("agent_model"),
                template_id: row.get("template_id"),
                paused_at: row.get("paused_at"),
                last_run_at: row.get("last_run_at"),
                last_result: row.get("last_result"),
                last_error: row.get("last_error"),
            })
            .collect())
    }

    // ---- followups ----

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

    /// 到期（`status = 'active'` 且 `next_run <= now_iso`）的 followup。
    pub async fn due_followups(&self, now_iso: &str) -> sqlx::Result<Vec<FollowupRow>> {
        let rows = sqlx::query(
            "SELECT id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified FROM followups WHERE status = 'active' AND next_run <= ? \
             ORDER BY id",
        )
        .bind(now_iso)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(followup_from_row).collect())
    }

    /// `attempt_count += 1` 並設定下次 `next_run`；僅 active 列。
    pub async fn advance_incomplete(
        &self,
        followup_id: i64,
        next_run: &str,
    ) -> sqlx::Result<Option<FollowupRow>> {
        let row = sqlx::query(
            "UPDATE followups SET attempt_count = attempt_count + 1, next_run = ? \
             WHERE id = ? AND status = 'active' \
             RETURNING id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified",
        )
        .bind(next_run)
        .bind(followup_id)
        .fetch_optional(&self.pool)
        .await?;
        Ok(row.map(followup_from_row))
    }

    /// `attempt_count >= FOLLOWUP_MAX_ATTEMPTS` 的 active 列轉 `abandoned`。
    pub async fn abandon_at_limit(&self, followup_id: i64) -> sqlx::Result<bool> {
        let result = sqlx::query(
            "UPDATE followups SET status = 'abandoned' \
             WHERE id = ? AND status = 'active' AND attempt_count >= ?",
        )
        .bind(followup_id)
        .bind(FOLLOWUP_MAX_ATTEMPTS)
        .execute(&self.pool)
        .await?;
        Ok(result.rows_affected() > 0)
    }

    /// 完成後待 silent notify 的列（`done` 且 `brain_notified = 0`）。
    pub async fn pending_followup_notifies(&self) -> sqlx::Result<Vec<FollowupRow>> {
        let rows = sqlx::query(
            "SELECT id, title, prompt, chat_id, message_thread_id, agent_type, agent_model, \
             project_id, next_run, interval_seconds, attempt_count, status, result_summary, \
             brain_notified FROM followups WHERE status = 'done' AND brain_notified = 0 \
             ORDER BY id",
        )
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(followup_from_row).collect())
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

    /// 記錄一筆成功的 Telegram document 下載。
    pub async fn record_doc_download(
        &self,
        chat_id: &str,
        thread_id: Option<&str>,
        message_id: &str,
        file_name: &str,
        absolute_path: &str,
        tg_file_id: &str,
    ) -> sqlx::Result<()> {
        sqlx::query(
            "INSERT INTO doc_downloads \
             (chat_id, thread_id, message_id, file_name, absolute_path, tg_file_id) \
             VALUES (?, ?, ?, ?, ?, ?)",
        )
        .bind(chat_id)
        .bind(thread_id)
        .bind(message_id)
        .bind(file_name)
        .bind(absolute_path)
        .bind(tg_file_id)
        .execute(&self.pool)
        .await?;
        Ok(())
    }

    /// `deleted=0` 且 `downloaded_at` 早於 cutoff 的下載記錄。
    pub async fn list_expired_doc_downloads(
        &self,
        cutoff: chrono::DateTime<chrono::Utc>,
    ) -> sqlx::Result<Vec<DocDownloadRecord>> {
        let cutoff_text = cutoff.format(crate::schedules::SQLITE_FORMAT).to_string();
        let rows = sqlx::query(
            "SELECT id, chat_id, thread_id, message_id, file_name, absolute_path, \
             tg_file_id, downloaded_at, deleted, deleted_at \
             FROM doc_downloads \
             WHERE deleted = 0 AND downloaded_at < ? \
             ORDER BY id",
        )
        .bind(cutoff_text)
        .fetch_all(&self.pool)
        .await?;
        Ok(rows.into_iter().map(doc_download_from_row).collect())
    }

    /// 標記下載記錄已清檔。
    pub async fn mark_doc_download_deleted(&self, id: i64) -> sqlx::Result<()> {
        sqlx::query(
            "UPDATE doc_downloads \
             SET deleted = 1, deleted_at = datetime('now') \
             WHERE id = ?",
        )
        .bind(id)
        .execute(&self.pool)
        .await?;
        Ok(())
    }
}

/// 一筆 `doc_downloads` 表紀錄。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DocDownloadRecord {
    pub id: i64,
    pub chat_id: String,
    pub thread_id: Option<String>,
    pub message_id: String,
    pub file_name: String,
    pub absolute_path: String,
    pub tg_file_id: String,
    pub downloaded_at: String,
    pub deleted: bool,
    pub deleted_at: Option<String>,
}

fn doc_download_from_row(row: sqlx::sqlite::SqliteRow) -> DocDownloadRecord {
    DocDownloadRecord {
        id: row.get("id"),
        chat_id: row.get("chat_id"),
        thread_id: row.get("thread_id"),
        message_id: row.get("message_id"),
        file_name: row.get("file_name"),
        absolute_path: row.get("absolute_path"),
        tg_file_id: row.get("tg_file_id"),
        downloaded_at: row.get("downloaded_at"),
        deleted: row.get::<i64, _>("deleted") != 0,
        deleted_at: row.get("deleted_at"),
    }
}

/// 一筆 `agent_models` 表紀錄。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ModelRow {
    pub profile: String,
    pub model_id: String,
    pub label: String,
    pub source: String,
    pub enabled: bool,
}

/// 一筆 `schedules` 表紀錄。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ScheduleRow {
    pub id: i64,
    pub title: String,
    pub kind: String,
    pub prompt: String,
    pub cron: String,
    pub is_recurring: bool,
    pub next_run: Option<String>,
    pub status: String,
    pub chat_id: String,
    pub message_thread_id: Option<String>,
    pub sphere: String,
    pub project_id: Option<i64>,
    pub agent_type: Option<String>,
    pub agent_model: Option<String>,
    pub template_id: Option<i64>,
    /// UTC；`Some` 表示暫停中（`status` 仍為 `active`）。
    pub paused_at: Option<String>,
    /// 最近一次觸發或手動執行的 UTC 時間。
    pub last_run_at: Option<String>,
    /// `ok`、`failed` 或 `skipped`；`None` 表示從未執行。
    pub last_result: Option<String>,
    pub last_error: Option<String>,
}

/// Followup 預設再查間隔（秒）。
pub const FOLLOWUP_DEFAULT_INTERVAL_SECS: i64 = 300;
/// Followup 間隔下限（秒）。
pub const FOLLOWUP_MIN_INTERVAL_SECS: i64 = 60;
/// Followup 未完成最大嘗試次數；達此值後 abandoned。
pub const FOLLOWUP_MAX_ATTEMPTS: i64 = 24;

/// 一筆 `followups` 表紀錄。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct FollowupRow {
    pub id: i64,
    pub title: String,
    pub prompt: String,
    pub chat_id: String,
    pub message_thread_id: Option<String>,
    pub agent_type: String,
    pub agent_model: Option<String>,
    pub project_id: Option<i64>,
    pub next_run: String,
    pub interval_seconds: i64,
    pub attempt_count: i64,
    pub status: String,
    pub result_summary: Option<String>,
    pub brain_notified: bool,
}

pub(crate) fn schedule_from_row(row: sqlx::sqlite::SqliteRow) -> ScheduleRow {
    ScheduleRow {
        id: row.get("id"),
        title: row.get("title"),
        kind: row.get("kind"),
        prompt: row.get("prompt"),
        cron: row.get("cron"),
        is_recurring: row.get::<i64, _>("is_recurring") != 0,
        next_run: row.get("next_run"),
        status: row.get("status"),
        chat_id: row.get("chat_id"),
        message_thread_id: row.get("message_thread_id"),
        sphere: row.get("sphere"),
        project_id: row.get("project_id"),
        agent_type: row.get("agent_type"),
        agent_model: row.get("agent_model"),
        template_id: row.get("template_id"),
        paused_at: row.get("paused_at"),
        last_run_at: row.get("last_run_at"),
        last_result: row.get("last_result"),
        last_error: row.get("last_error"),
    }
}

pub(crate) fn followup_from_row(row: sqlx::sqlite::SqliteRow) -> FollowupRow {
    FollowupRow {
        id: row.get("id"),
        title: row.get("title"),
        prompt: row.get("prompt"),
        chat_id: row.get("chat_id"),
        message_thread_id: row.get("message_thread_id"),
        agent_type: row.get("agent_type"),
        agent_model: row.get("agent_model"),
        project_id: row.get("project_id"),
        next_run: row.get("next_run"),
        interval_seconds: row.get("interval_seconds"),
        attempt_count: row.get("attempt_count"),
        status: row.get("status"),
        result_summary: row.get("result_summary"),
        brain_notified: row.get::<i64, _>("brain_notified") != 0,
    }
}

fn model_row_from_row(row: sqlx::sqlite::SqliteRow) -> ModelRow {
    ModelRow {
        profile: row.get("profile"),
        model_id: row.get("model_id"),
        label: row.get("label"),
        source: row.get("source"),
        enabled: row.get::<i64, _>("enabled") != 0,
    }
}

fn project_from_row(row: sqlx::sqlite::SqliteRow) -> Project {
    Project {
        id: row.get("id"),
        name: row.get("name"),
        path: row.get("path"),
        writable: row.get::<i64, _>("writable") != 0,
        description: row.get("description"),
        system_prompt: row.get("system_prompt"),
    }
}

fn session_from_row(row: sqlx::sqlite::SqliteRow) -> SessionRecord {
    SessionRecord {
        chat_id: row.get("chat_id"),
        thread_id: row.get("thread_id"),
        acp_session_id: row.get("acp_session_id"),
        agent: row.get("agent"),
        project_id: row.get("project_id"),
        system_prompt: row.get("system_prompt"),
        summary: row.get("summary"),
    }
}

/// 套用 schema.sql，並對既有庫補上可空的 system_prompt 欄位
/// （schema.sql 本身已經內含這兩欄，這裡是給更舊的既有 db 檔案的遷移路徑）。
async fn apply_schema(pool: &SqlitePool) -> sqlx::Result<()> {
    sqlx::raw_sql(SCHEMA_SQL).execute(pool).await?;
    ensure_column(pool, "projects", "system_prompt", "TEXT").await?;
    ensure_column(pool, "sessions", "system_prompt", "TEXT").await?;
    ensure_column(pool, "sessions", "summary", "TEXT").await?;
    ensure_column(pool, "memories", "chat_id", "TEXT").await?;
    ensure_column(pool, "memories", "message_thread_id", "TEXT").await?;
    ensure_column(
        pool,
        "agent_models",
        "enabled",
        "INTEGER NOT NULL DEFAULT 1",
    )
    .await?;
    ensure_column(pool, "chat_allowed", "label", "TEXT").await?;
    ensure_column(pool, "app_settings", "brain_briefing", "TEXT").await?;
    ensure_column(pool, "app_settings", "operator_salutation", "TEXT").await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_digest_times_json",
        "TEXT NOT NULL DEFAULT '[\"12:30\",\"20:00\"]'",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_raw_retention_days",
        "INTEGER NOT NULL DEFAULT 30",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_summary_retention_days",
        "INTEGER NOT NULL DEFAULT 60",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_processed_retention_days",
        "INTEGER NOT NULL DEFAULT 7",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_user_client_configured",
        "INTEGER NOT NULL DEFAULT 0",
    )
    .await?;
    ensure_column(pool, "app_settings", "inbox_user_client_api_id", "INTEGER").await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_user_client_api_hash",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_todo_destination",
        "TEXT NOT NULL DEFAULT 'mytodo'",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_todo_mcp_name",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_todo_mcp_url",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_todo_mcp_token",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_todo_instruction",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(pool, "inbox_advice_batches", "source_chat_title", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "source_thread_title", "TEXT").await?;
    ensure_column(
        pool,
        "app_settings",
        "inbox_advice_enabled",
        "INTEGER NOT NULL DEFAULT 0",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "brain_doc_download_retention_hours",
        "INTEGER NOT NULL DEFAULT 168",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "heartbeat_enabled",
        "INTEGER NOT NULL DEFAULT 0",
    )
    .await?;
    ensure_column(
        pool,
        "app_settings",
        "heartbeat_interval_minutes",
        "INTEGER NOT NULL DEFAULT 30",
    )
    .await?;
    ensure_column(pool, "app_settings", "heartbeat_active_hours", "TEXT").await?;
    ensure_column(pool, "inbox_whitelist", "label", "TEXT").await?;
    ensure_column(pool, "schedules", "template_id", "INTEGER").await?;
    ensure_column(pool, "schedules", "paused_at", "TEXT").await?;
    ensure_column(pool, "schedules", "last_run_at", "TEXT").await?;
    ensure_column(pool, "schedules", "last_result", "TEXT").await?;
    ensure_column(pool, "schedules", "last_error", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "sent_at", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "dismissed_at", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "resolved_at", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "reeval_watermark", "INTEGER").await?;
    ensure_column(
        pool,
        "inbox_advice_batches",
        "reeval_attempts",
        "INTEGER NOT NULL DEFAULT 0",
    )
    .await?;
    ensure_column(
        pool,
        "inbox_advice_batches",
        "reeval_next_attempt_at",
        "TEXT",
    )
    .await?;
    ensure_column(pool, "inbox_advice_batches", "proposal_json", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "answers_json", "TEXT").await?;
    ensure_column(pool, "inbox_advice_batches", "todo_ref", "TEXT").await?;
    drop_column_if_exists(pool, "app_settings", "permissions_bypass_default").await?;
    migrate_inbox_whitelist_from_legacy(pool).await?;
    ensure_todos_allow_doing(pool).await?;
    ensure_column(pool, "todos", "title", "TEXT NOT NULL DEFAULT ''").await?;
    ensure_column(pool, "todos", "type_id", "INTEGER").await?;
    ensure_column(pool, "todos", "start_at", "TEXT").await?;
    ensure_column(pool, "todos", "completed_at", "TEXT").await?;
    ensure_column(pool, "todos", "source_type", "TEXT").await?;
    ensure_column(pool, "todos", "source", "TEXT").await?;
    ensure_column(pool, "todos", "params", "TEXT").await?;
    ensure_column(pool, "todo_types", "connector_id", "INTEGER").await?;
    ensure_column(
        pool,
        "todo_types",
        "ai_instruction",
        "TEXT NOT NULL DEFAULT ''",
    )
    .await?;
    ensure_column(
        pool,
        "todo_connectors",
        "params",
        "TEXT NOT NULL DEFAULT '[]'",
    )
    .await?;
    backfill_todo_completed_at(pool).await?;
    backfill_inbox_advice_sent_at(pool).await?;
    backfill_inbox_advice_reeval_watermark(pool).await?;
    Ok(())
}

/// 既有 done 且尚未有完成時間的待辦，以 updated_at 回填一次。
async fn backfill_todo_completed_at(pool: &SqlitePool) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE todos SET completed_at = updated_at \
         WHERE status = 'done' AND completed_at IS NULL",
    )
    .execute(pool)
    .await?;
    Ok(())
}

/// 將 status='sent' 且 sent_at 為空的建議批次以 updated_at 回填 sent_at。
async fn backfill_inbox_advice_sent_at(pool: &SqlitePool) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET sent_at = updated_at \
         WHERE status = 'sent' AND sent_at IS NULL",
    )
    .execute(pool)
    .await?;
    Ok(())
}

/// 將 status='sent' 且水位為空的批次，以 inbox_advice_inputs 的最大 source_message_id 回填；沒有來源列時為 0。
async fn backfill_inbox_advice_reeval_watermark(pool: &SqlitePool) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET reeval_watermark = COALESCE(( \
                 SELECT MAX(source_message_id) FROM inbox_advice_inputs \
                 WHERE batch_id = inbox_advice_batches.id \
             ), 0), \
             reeval_attempts = 0 \
         WHERE status = 'sent' AND reeval_watermark IS NULL",
    )
    .execute(pool)
    .await?;
    Ok(())
}

/// 放寬 todos.status CHECK 約束至包含 doing；單一交易內完成重建，已包含則略過。
async fn ensure_todos_allow_doing(pool: &SqlitePool) -> sqlx::Result<()> {
    let sql: Option<String> =
        sqlx::query_scalar("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'todos'")
            .fetch_optional(pool)
            .await?;

    let Some(create_sql) = sql else {
        return Ok(());
    };

    if create_sql.contains("'doing'") {
        return Ok(());
    }

    let mut tx = pool.begin().await?;
    sqlx::query(
        "CREATE TABLE todos_new (
            id          INTEGER PRIMARY KEY,
            content     TEXT    NOT NULL,
            status      TEXT    NOT NULL DEFAULT 'open'
                        CHECK (status IN ('open', 'doing', 'done', 'cancelled')),
            due_at      TEXT,
            created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
            updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
        )",
    )
    .execute(&mut *tx)
    .await?;

    sqlx::query(
        "INSERT INTO todos_new (id, content, status, due_at, created_at, updated_at) \
         SELECT id, content, status, due_at, created_at, updated_at FROM todos",
    )
    .execute(&mut *tx)
    .await?;

    sqlx::query("DROP TABLE todos").execute(&mut *tx).await?;
    sqlx::query("ALTER TABLE todos_new RENAME TO todos")
        .execute(&mut *tx)
        .await?;
    tx.commit().await?;

    Ok(())
}

async fn table_exists(pool: &SqlitePool, name: &str) -> sqlx::Result<bool> {
    let count: i64 =
        sqlx::query_scalar("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?")
            .bind(name)
            .fetch_one(pool)
            .await?;
    Ok(count > 0)
}

/// 將舊 `inbox_dm_whitelist`／`inbox_group_whitelist` 搬入 `inbox_whitelist` 後 DROP。
/// 同一 chat_id 同時出現於兩舊表時回錯誤且不 DROP。
async fn migrate_inbox_whitelist_from_legacy(pool: &SqlitePool) -> sqlx::Result<()> {
    let has_dm = table_exists(pool, "inbox_dm_whitelist").await?;
    let has_group = table_exists(pool, "inbox_group_whitelist").await?;
    if !has_dm && !has_group {
        return Ok(());
    }

    let dm_ids: Vec<i64> = if has_dm {
        sqlx::query_scalar("SELECT chat_id FROM inbox_dm_whitelist ORDER BY chat_id")
            .fetch_all(pool)
            .await?
    } else {
        Vec::new()
    };
    let group_ids: Vec<i64> = if has_group {
        sqlx::query_scalar("SELECT chat_id FROM inbox_group_whitelist ORDER BY chat_id")
            .fetch_all(pool)
            .await?
    } else {
        Vec::new()
    };

    for &chat_id in &dm_ids {
        if group_ids.contains(&chat_id) {
            return Err(sqlx::Error::Protocol(format!(
                "inbox whitelist 遷移失敗：chat_id {chat_id} 同時出現在 inbox_dm_whitelist 與 inbox_group_whitelist"
            )));
        }
    }

    let mut tx = pool.begin().await?;
    for chat_id in &dm_ids {
        sqlx::query("INSERT OR IGNORE INTO inbox_whitelist (chat_id, kind) VALUES (?, 'dm')")
            .bind(chat_id)
            .execute(&mut *tx)
            .await?;
    }
    for chat_id in &group_ids {
        sqlx::query("INSERT OR IGNORE INTO inbox_whitelist (chat_id, kind) VALUES (?, 'group')")
            .bind(chat_id)
            .execute(&mut *tx)
            .await?;
    }
    if has_dm {
        sqlx::query("DROP TABLE inbox_dm_whitelist")
            .execute(&mut *tx)
            .await?;
    }
    if has_group {
        sqlx::query("DROP TABLE inbox_group_whitelist")
            .execute(&mut *tx)
            .await?;
    }
    tx.commit().await?;
    Ok(())
}

const CLAUDE_CODE_SEEDS: &[(&str, &str)] = &[
    ("haiku", "Haiku"),
    ("sonnet", "Sonnet"),
    ("opus", "Opus"),
    ("fable", "Fable"),
    ("claude-haiku-4-5", "Claude Haiku 4.5"),
    ("claude-sonnet-4-5", "Claude Sonnet 4.5"),
    ("claude-sonnet-4-6", "Claude Sonnet 4.6"),
    ("claude-sonnet-5", "Claude Sonnet 5"),
    ("claude-opus-4-6", "Claude Opus 4.6"),
    ("claude-opus-4-7", "Claude Opus 4.7"),
    ("claude-opus-4-8", "Claude Opus 4.8"),
    ("claude-opus-5", "Claude Opus 5"),
    ("claude-fable-5", "Claude Fable 5"),
];

/// 公開 seed 清單供 profile 直接引用（不經 DB 路徑）。
pub fn claude_code_seed_entries() -> Vec<(String, String)> {
    CLAUDE_CODE_SEEDS
        .iter()
        .map(|(id, label)| (id.to_string(), label.to_string()))
        .collect()
}

async fn replace_models_preserving_enabled(
    pool: &SqlitePool,
    profile: &str,
    source: &str,
    new_rows: &[(String, String)],
) -> sqlx::Result<()> {
    let mut tx = pool.begin().await?;
    let existing =
        sqlx::query("SELECT model_id, enabled FROM agent_models WHERE profile = ? AND source = ?")
            .bind(profile)
            .bind(source)
            .fetch_all(&mut *tx)
            .await?;
    let enabled_map: HashMap<String, bool> = existing
        .iter()
        .map(|row| {
            (
                row.get::<String, _>("model_id"),
                row.get::<i64, _>("enabled") != 0,
            )
        })
        .collect();
    let new_ids: HashSet<&str> = new_rows.iter().map(|(id, _)| id.as_str()).collect();
    for old_id in enabled_map.keys() {
        if !new_ids.contains(old_id.as_str()) {
            sqlx::query(
                "DELETE FROM agent_models WHERE profile = ? AND model_id = ? AND source = ?",
            )
            .bind(profile)
            .bind(old_id)
            .bind(source)
            .execute(&mut *tx)
            .await?;
        }
    }
    for (id, label) in new_rows {
        let enabled = enabled_map.get(id).copied().unwrap_or(true);
        sqlx::query(
            "INSERT OR REPLACE INTO agent_models \
             (profile, model_id, label, source, enabled, fetched_at) \
             VALUES (?, ?, ?, ?, ?, datetime('now'))",
        )
        .bind(profile)
        .bind(id)
        .bind(label)
        .bind(source)
        .bind(i64::from(enabled))
        .execute(&mut *tx)
        .await?;
    }
    tx.commit().await?;
    Ok(())
}

async fn seed_models(pool: &SqlitePool) -> sqlx::Result<()> {
    let rows: Vec<(String, String)> = CLAUDE_CODE_SEEDS
        .iter()
        .map(|(id, label)| (id.to_string(), label.to_string()))
        .collect();
    replace_models_preserving_enabled(pool, "claude-code", "seed", &rows).await
}

async fn drop_column_if_exists(pool: &SqlitePool, table: &str, column: &str) -> sqlx::Result<()> {
    let rows = sqlx::query(sqlx::AssertSqlSafe(format!("PRAGMA table_info({table})")))
        .fetch_all(pool)
        .await?;
    let has_column = rows.iter().any(|row| {
        let name: String = row.get("name");
        name == column
    });
    if has_column {
        sqlx::query(sqlx::AssertSqlSafe(format!(
            "ALTER TABLE {table} DROP COLUMN {column}"
        )))
        .execute(pool)
        .await?;
    }
    Ok(())
}

async fn ensure_column(
    pool: &SqlitePool,
    table: &str,
    column: &str,
    decl: &str,
) -> sqlx::Result<()> {
    let rows = sqlx::query(sqlx::AssertSqlSafe(format!("PRAGMA table_info({table})")))
        .fetch_all(pool)
        .await?;
    let has_column = rows.iter().any(|row| {
        let name: String = row.get("name");
        name == column
    });
    if !has_column {
        sqlx::query(sqlx::AssertSqlSafe(format!(
            "ALTER TABLE {table} ADD COLUMN {column} {decl}"
        )))
        .execute(pool)
        .await?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;
    use sqlx::Row;

    async fn temp_store() -> Store {
        let dir =
            std::env::temp_dir().join(format!("telebrain-store-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("test.db");
        Store::connect(&path).await.unwrap()
    }

    #[tokio::test]
    async fn advice_title_migration_preserves_legacy_batch() {
        let store = temp_store().await;
        let pool = store.pool();
        sqlx::query("ALTER TABLE inbox_advice_batches DROP COLUMN source_chat_title")
            .execute(pool)
            .await
            .unwrap();
        sqlx::query("ALTER TABLE inbox_advice_batches DROP COLUMN source_thread_title")
            .execute(pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO inbox_advice_batches (source_chat_id, source_thread_key, input_snapshot, home_chat_id, status, analysis_attempts, delivery_attempts) VALUES (111, '6', 'snapshot', -100, 'ready', 2, 1)")
            .execute(pool).await.unwrap();
        apply_schema(pool).await.unwrap();
        apply_schema(pool).await.unwrap();
        let batch = crate::inbox::advice_store::get_batch(pool, 1)
            .await
            .unwrap()
            .unwrap();
        assert_eq!(batch.input_snapshot, "snapshot");
        assert_eq!(
            batch.status,
            crate::inbox::advice_store::AdviceBatchStatus::Ready
        );
        assert_eq!((batch.analysis_attempts, batch.delivery_attempts), (2, 1));
        assert!(batch.source_chat_title.is_none());
        assert!(batch.source_thread_title.is_none());
    }

    async fn app_settings_column_names(pool: &SqlitePool) -> Vec<String> {
        let rows = sqlx::query("PRAGMA table_info(app_settings)")
            .fetch_all(pool)
            .await
            .unwrap();
        rows.iter()
            .map(|row| row.get::<String, _>("name"))
            .collect()
    }

    #[tokio::test]
    async fn 新庫_app_settings_不含_permissions_bypass_default() {
        let store = temp_store().await;
        let cols = app_settings_column_names(store.pool()).await;
        assert!(
            !cols.iter().any(|c| c == "permissions_bypass_default"),
            "實際欄位：{cols:?}"
        );
    }

    #[tokio::test]
    async fn apply_schema_會_drop_舊的_permissions_bypass_default_欄位() {
        let dir = std::env::temp_dir().join(format!("telebrain-drop-col-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();
        sqlx::query(
            "CREATE TABLE app_settings (
                id INTEGER PRIMARY KEY CHECK (id = 1),
                chat_token TEXT NOT NULL DEFAULT '',
                permissions_bypass_default INTEGER NOT NULL DEFAULT 0
            )",
        )
        .execute(&pool)
        .await
        .unwrap();
        let before = app_settings_column_names(&pool).await;
        assert!(before.iter().any(|c| c == "permissions_bypass_default"));
        apply_schema(&pool).await.unwrap();
        let after = app_settings_column_names(&pool).await;
        assert!(
            !after.iter().any(|c| c == "permissions_bypass_default"),
            "實際欄位：{after:?}"
        );
    }

    #[tokio::test]
    async fn apply_schema_對已遷移庫重複執行是_no_op() {
        let store = temp_store().await;
        apply_schema(store.pool()).await.unwrap();
        apply_schema(store.pool()).await.unwrap();
        let cols = app_settings_column_names(store.pool()).await;
        assert!(!cols.iter().any(|c| c == "permissions_bypass_default"));
    }

    #[tokio::test]
    async fn advice_schema_migration_is_idempotent() {
        let store = temp_store().await;
        apply_schema(store.pool()).await.unwrap();
        apply_schema(store.pool()).await.unwrap();
        let cols = app_settings_column_names(store.pool()).await;
        assert!(cols.iter().any(|c| c == "inbox_advice_enabled"));
    }

    #[tokio::test]
    async fn 新的_session_可以寫入並讀回() {
        let store = temp_store().await;
        store
            .upsert_session("chat1", Some("thread1"), "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        let record = store
            .get_session("chat1", Some("thread1"))
            .await
            .unwrap()
            .unwrap();
        assert_eq!(record.acp_session_id, "acp-1");
        assert_eq!(record.agent, "claude-code");
        assert_eq!(record.project_id, None);
    }

    #[tokio::test]
    async fn 一般對話的_session_每個_chat_至多一筆() {
        let store = temp_store().await;
        store
            .upsert_session("chat1", None, "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store
            .upsert_session("chat1", None, "acp-2", "cursor", None, None)
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.acp_session_id, "acp-2");
        assert_eq!(record.agent, "cursor");
    }

    #[tokio::test]
    async fn upsert_session_對已存在的_thread_覆蓋() {
        let store = temp_store().await;
        let project_id: i64 = sqlx::query_scalar(
            "INSERT INTO projects (name, path, writable, description) VALUES ('p', '/tmp', 1, '') RETURNING id",
        )
        .fetch_one(&store.pool)
        .await
        .unwrap();
        store
            .upsert_session("chat1", Some("t1"), "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store
            .upsert_session(
                "chat1",
                Some("t1"),
                "acp-2",
                "cursor",
                Some(project_id),
                Some("hi"),
            )
            .await
            .unwrap();
        let record = store
            .get_session("chat1", Some("t1"))
            .await
            .unwrap()
            .unwrap();
        assert_eq!(record.acp_session_id, "acp-2");
        assert_eq!(record.agent, "cursor");
        assert_eq!(record.project_id, Some(project_id));
        assert_eq!(record.system_prompt, Some("hi".to_string()));
    }

    #[tokio::test]
    async fn set_session_system_prompt_可以清除() {
        let store = temp_store().await;
        store
            .upsert_session(
                "chat1",
                Some("t1"),
                "acp-1",
                "claude-code",
                None,
                Some("hi"),
            )
            .await
            .unwrap();
        store
            .set_session_system_prompt("chat1", Some("t1"), Some(""))
            .await
            .unwrap();
        let record = store
            .get_session("chat1", Some("t1"))
            .await
            .unwrap()
            .unwrap();
        assert_eq!(record.system_prompt, None);
    }

    #[tokio::test]
    async fn set_session_summary_可寫入並覆寫() {
        let store = temp_store().await;
        store
            .upsert_session("chat1", None, "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store
            .set_session_summary("chat1", None, Some("first summary"))
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.summary, Some("first summary".to_string()));
        store
            .set_session_summary("chat1", None, Some("second summary"))
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.summary, Some("second summary".to_string()));
    }

    #[tokio::test]
    async fn upsert_session_保留既有_summary() {
        let store = temp_store().await;
        store
            .upsert_session("chat1", None, "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store
            .set_session_summary("chat1", None, Some("keep me"))
            .await
            .unwrap();
        store
            .upsert_session("chat1", None, "acp-2", "cursor", None, None)
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.acp_session_id, "acp-2");
        assert_eq!(record.summary, Some("keep me".to_string()));
    }

    #[tokio::test]
    async fn delete_session_移除指定紀錄() {
        let store = temp_store().await;
        store
            .upsert_session("chat1", Some("t1"), "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store.delete_session("chat1", Some("t1")).await.unwrap();
        assert!(!store.has_session("chat1", Some("t1")).await.unwrap());
    }

    async fn insert_schedule(store: &Store, title: &str, next_run: &str) -> i64 {
        sqlx::query_scalar(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run, \
             status, chat_id, sphere) VALUES (?, 'static', 'x', '0 9 * * *', 1, ?, 'active', \
             '-100', 'personal') RETURNING id",
        )
        .bind(title)
        .bind(next_run)
        .fetch_one(&store.pool)
        .await
        .unwrap()
    }

    #[tokio::test]
    async fn due_schedules_只回_active_且到期() {
        let store = temp_store().await;
        insert_schedule(&store, "a", "2026-08-02 01:00:00").await;
        insert_schedule(&store, "b", "2026-08-03 01:00:00").await;
        let done_id = insert_schedule(&store, "c", "2026-08-01 01:00:00").await;
        store.cancel_schedule(done_id).await.unwrap();

        let rows = store.due_schedules("2026-08-02 01:00:00").await.unwrap();
        let titles: Vec<&str> = rows.iter().map(|r| r.title.as_str()).collect();
        assert_eq!(titles, vec!["a"]);
    }

    #[tokio::test]
    async fn due_schedules_不含暫停中的排程且恢復後再次入列() {
        let store = temp_store().await;
        let paused = insert_schedule(&store, "暫停", "2026-08-02 01:00:00").await;
        insert_schedule(&store, "進行中", "2026-08-02 02:00:00").await;
        sqlx::query("UPDATE schedules SET paused_at = '2026-08-01 00:00:00' WHERE id = ?")
            .bind(paused)
            .execute(&store.pool)
            .await
            .unwrap();

        let rows = store.due_schedules("2026-08-03 00:00:00").await.unwrap();
        let titles: Vec<&str> = rows.iter().map(|r| r.title.as_str()).collect();
        assert_eq!(titles, vec!["進行中"]);

        sqlx::query("UPDATE schedules SET paused_at = NULL WHERE id = ?")
            .bind(paused)
            .execute(&store.pool)
            .await
            .unwrap();
        let rows = store.due_schedules("2026-08-03 00:00:00").await.unwrap();
        assert_eq!(rows.len(), 2);
    }

    async fn insert_followup(store: &Store, title: &str, next_run: &str) -> i64 {
        sqlx::query_scalar(
            "INSERT INTO followups (title, prompt, chat_id, agent_type, next_run, \
             interval_seconds, attempt_count, status, brain_notified) \
             VALUES (?, 'check', '-100', 'claude-code', ?, 300, 0, 'active', 0) RETURNING id",
        )
        .bind(title)
        .bind(next_run)
        .fetch_one(&store.pool)
        .await
        .unwrap()
    }

    #[tokio::test]
    async fn followups_空庫可建列且_due_查詢獨立於_schedules() {
        let store = temp_store().await;
        let id = insert_followup(&store, "追進度", "2026-09-06 12:00:00").await;
        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.title, "追進度");
        assert_eq!(row.status, "active");

        insert_schedule(&store, "排程A", "2026-09-06 12:00:00").await;
        let due_f = store.due_followups("2026-09-06 12:00:00").await.unwrap();
        assert_eq!(due_f.len(), 1);
        assert_eq!(due_f[0].id, id);
        let due_s = store.due_schedules("2026-09-06 12:00:00").await.unwrap();
        assert_eq!(due_s.len(), 1);
        assert_eq!(due_s[0].title, "排程A");
    }

    #[tokio::test]
    async fn advance_incomplete_attempt_0_到_1_且_next_run_推進() {
        let store = temp_store().await;
        let id = insert_followup(&store, "追進度", "2026-09-06 12:00:00").await;
        let advanced = store
            .advance_incomplete(id, "2026-09-06 12:05:00")
            .await
            .unwrap()
            .expect("應仍為 active");
        assert_eq!(advanced.attempt_count, 1);
        assert_eq!(advanced.next_run, "2026-09-06 12:05:00");
        assert_eq!(advanced.status, "active");
    }

    #[tokio::test]
    async fn abandon_at_limit_第_24_次轉_abandoned() {
        let store = temp_store().await;
        let id = insert_followup(&store, "追進度", "2026-09-06 12:00:00").await;
        for i in 0..FOLLOWUP_MAX_ATTEMPTS {
            let next = format!("2026-09-06 12:{:02}:00", (i + 1) % 60);
            let row = store
                .advance_incomplete(id, &next)
                .await
                .unwrap()
                .expect("尚未 abandoned 前應可 advance");
            assert_eq!(row.attempt_count, i + 1);
        }
        assert!(store.abandon_at_limit(id).await.unwrap());
        let row = store.get_followup(id).await.unwrap().unwrap();
        assert_eq!(row.status, "abandoned");
        assert_eq!(row.attempt_count, FOLLOWUP_MAX_ATTEMPTS);
        assert!(!store.abandon_at_limit(id).await.unwrap());
    }

    #[tokio::test]
    async fn find_project_大小寫不敏感且只找_enabled() {
        let store = temp_store().await;
        sqlx::query(
            "INSERT INTO projects (name, path, writable, description) VALUES (?, ?, 1, 'x')",
        )
        .bind("CRM-Tool")
        .bind("/srv/crm")
        .execute(&store.pool)
        .await
        .unwrap();
        let found = store.find_project("crm-tool").await.unwrap().unwrap();
        assert_eq!(found.name, "CRM-Tool");
        assert!(found.writable);
    }

    #[tokio::test]
    async fn find_project_查無時回_none() {
        let store = temp_store().await;
        assert!(store.find_project("nope").await.unwrap().is_none());
    }

    #[tokio::test]
    async fn add_audit_log_與_recent_audit_log_依時間先後回傳() {
        let store = temp_store().await;
        store.add_audit_log("first").await.unwrap();
        store.add_audit_log("second").await.unwrap();
        let logs = store.recent_audit_log(10).await.unwrap();
        assert_eq!(logs, vec!["first".to_string(), "second".to_string()]);
    }

    #[tokio::test]
    async fn connect後claude_code有seed列() {
        let store = temp_store().await;
        let models = store.list_models("claude-code").await.unwrap();
        let ids: Vec<&str> = models.iter().map(|m| m.model_id.as_str()).collect();
        for expected in [
            "haiku",
            "sonnet",
            "opus",
            "fable",
            "claude-haiku-4-5",
            "claude-sonnet-4-5",
            "claude-sonnet-4-6",
            "claude-sonnet-5",
            "claude-opus-4-6",
            "claude-opus-4-7",
            "claude-opus-4-8",
            "claude-opus-5",
            "claude-fable-5",
        ] {
            assert!(
                ids.contains(&expected),
                "缺少 seed id {expected}，實際：{ids:?}"
            );
        }
        for m in &models {
            assert_eq!(m.source, "seed");
            assert!(m.enabled, "{} 預設應啟用", m.model_id);
        }
    }

    #[tokio::test]
    async fn seeder重跑保留enabled狀態且新列預設啟用() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-seeder-enabled-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("test.db");

        let store = Store::connect(&path).await.unwrap();
        store
            .set_model_enabled("claude-code", "haiku", false)
            .await
            .unwrap();
        store.close().await;

        let store = Store::connect(&path).await.unwrap();
        let haiku = store
            .list_models("claude-code")
            .await
            .unwrap()
            .into_iter()
            .find(|m| m.model_id == "haiku")
            .unwrap();
        assert!(!haiku.enabled, "seeder 重跑不應重設 enabled");
        let sonnet = store
            .list_models("claude-code")
            .await
            .unwrap()
            .into_iter()
            .find(|m| m.model_id == "sonnet")
            .unwrap();
        assert!(sonnet.enabled);
    }

    #[tokio::test]
    async fn refresh_cli_models保留enabled且清除消失列() {
        let store = temp_store().await;
        store
            .refresh_cli_models(
                "kiro",
                &[
                    ("model-a".into(), "A".into()),
                    ("model-b".into(), "B".into()),
                ],
            )
            .await
            .unwrap();
        store
            .set_model_enabled("kiro", "model-a", false)
            .await
            .unwrap();

        store
            .refresh_cli_models("kiro", &[("model-a".into(), "A".into())])
            .await
            .unwrap();
        let models = store.list_models("kiro").await.unwrap();
        let ids: Vec<&str> = models.iter().map(|m| m.model_id.as_str()).collect();
        assert_eq!(ids, vec!["model-a"]);
        let a = models.iter().find(|m| m.model_id == "model-a").unwrap();
        assert!(!a.enabled, "refresh 應保留 enabled");
    }

    #[tokio::test]
    async fn set_model_enabled_命中與未命中() {
        let store = temp_store().await;
        assert!(
            store
                .set_model_enabled("claude-code", "haiku", false)
                .await
                .unwrap()
        );
        let haiku = store
            .list_models("claude-code")
            .await
            .unwrap()
            .into_iter()
            .find(|m| m.model_id == "haiku")
            .unwrap();
        assert!(!haiku.enabled);
        assert!(
            !store
                .set_model_enabled("claude-code", "no-such-model", false)
                .await
                .unwrap()
        );
    }

    #[tokio::test]
    async fn 既有沒有_enabled_欄位的_db_檔會自動補上() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-agent-models-enabled-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_schema = SCHEMA_SQL.replace("    enabled     INTEGER NOT NULL DEFAULT 1,\n", "");
        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema))
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query(
            "INSERT INTO agent_models (profile, model_id, label, source) \
             VALUES ('claude-code', 'haiku', 'Haiku', 'seed')",
        )
        .execute(&legacy_pool)
        .await
        .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        let haiku = store
            .list_models("claude-code")
            .await
            .unwrap()
            .into_iter()
            .find(|m| m.model_id == "haiku")
            .unwrap();
        assert!(haiku.enabled);
    }

    #[tokio::test]
    async fn 舊庫開啟後補上_heartbeat_欄位且其他設定不變() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-heartbeat-columns-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_schema: String = SCHEMA_SQL
            .lines()
            .filter(|line| !line.contains("heartbeat_") && !line.contains("-- 心跳"))
            .collect::<Vec<_>>()
            .join(
                "
",
            );
        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema))
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO app_settings (id, mcp_port) VALUES (1, 4321)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        let row = sqlx::query(
            "SELECT mcp_port, heartbeat_enabled, heartbeat_interval_minutes,              heartbeat_active_hours FROM app_settings WHERE id = 1",
        )
        .fetch_one(store.pool())
        .await
        .unwrap();
        assert_eq!(row.get::<i64, _>("mcp_port"), 4321);
        assert_eq!(row.get::<i64, _>("heartbeat_enabled"), 0);
        assert_eq!(row.get::<i64, _>("heartbeat_interval_minutes"), 30);
        assert_eq!(row.get::<Option<String>, _>("heartbeat_active_hours"), None);
    }

    #[tokio::test]
    async fn seeder再跑會更新seed列且不刪cli列() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-seeder-rerun-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("test.db");

        let store = Store::connect(&path).await.unwrap();
        // 插入一筆 cli 列
        store
            .refresh_cli_models("claude-code", &[("custom-x".into(), "Custom X".into())])
            .await
            .unwrap();
        store.close().await;

        // 再次 connect（seeder 再跑）
        let store = Store::connect(&path).await.unwrap();
        let models = store.list_models("claude-code").await.unwrap();
        let ids: Vec<&str> = models.iter().map(|m| m.model_id.as_str()).collect();
        assert!(ids.contains(&"custom-x"), "cli 列應保留，實際：{ids:?}");
        assert!(ids.contains(&"haiku"), "seed 列應存在，實際：{ids:?}");
        let custom = models.iter().find(|m| m.model_id == "custom-x").unwrap();
        assert_eq!(custom.source, "cli");
    }

    #[tokio::test]
    async fn cli刷新失敗時既有cli列仍在() {
        let store = temp_store().await;
        store
            .refresh_cli_models("kiro", &[("old-model".into(), "Old".into())])
            .await
            .unwrap();
        // 模擬刷新失敗：不呼叫 refresh_cli_models
        let models = store.list_models("kiro").await.unwrap();
        let ids: Vec<&str> = models.iter().map(|m| m.model_id.as_str()).collect();
        assert!(ids.contains(&"old-model"), "失敗時既有 cli 列應保留");
    }

    #[tokio::test]
    async fn legacy_db_gains_connector_todo_and_type_param_columns() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-store-param-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let legacy_schema = SCHEMA_SQL
            .replace("    params       TEXT    NOT NULL DEFAULT '[]',\n", "")
            .replace("    params      TEXT,\n", "")
            .replace("    ai_instruction TEXT    NOT NULL DEFAULT '',\n", "");
        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema))
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        for (table, column) in [
            ("todo_connectors", "params"),
            ("todos", "params"),
            ("todo_types", "ai_instruction"),
        ] {
            let rows = sqlx::query(sqlx::AssertSqlSafe(format!("PRAGMA table_info({table})")))
                .fetch_all(store.pool())
                .await
                .unwrap();
            let names: Vec<String> = rows.iter().map(|row| row.get("name")).collect();
            assert!(names.iter().any(|name| name == column), "{table} {names:?}");
        }
    }

    #[tokio::test]
    async fn 既有沒有_system_prompt_欄位的_db_檔會自動補上() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-store-migrate-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        // 模擬「舊版沒有 system_prompt 欄位」的 schema。
        let legacy_schema = SCHEMA_SQL
            .replace("    system_prompt TEXT,\n", "")
            .replace("    system_prompt  TEXT,\n", "");
        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema))
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        // 用正式的 Store::connect 開啟，應該自動補欄位、不報錯。
        let store = Store::connect(&path).await.unwrap();
        store
            .upsert_session("chat1", None, "acp-1", "claude-code", None, Some("hi"))
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.system_prompt, Some("hi".to_string()));
    }

    #[tokio::test]
    async fn 既有沒有_summary_欄位的_db_檔會自動補上() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-store-summary-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_schema = SCHEMA_SQL.replace("    summary        TEXT,\n", "");
        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema))
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        store
            .upsert_session("chat1", None, "acp-1", "claude-code", None, None)
            .await
            .unwrap();
        store
            .set_session_summary("chat1", None, Some("kept"))
            .await
            .unwrap();
        let record = store.get_session("chat1", None).await.unwrap().unwrap();
        assert_eq!(record.summary, Some("kept".to_string()));
    }

    #[tokio::test]
    async fn 空庫連線後存在設定三表且_app_settings_無資料庫路徑欄位() {
        let store = temp_store().await;
        for table in ["app_settings", "chat_allowed", "agents"] {
            let rows = sqlx::query(sqlx::AssertSqlSafe(format!("PRAGMA table_info({table})")))
                .fetch_all(store.pool())
                .await
                .unwrap();
            assert!(!rows.is_empty(), "資料表 {table} 應存在");
        }
        let columns = sqlx::query("PRAGMA table_info(app_settings)")
            .fetch_all(store.pool())
            .await
            .unwrap();
        assert!(
            columns.iter().all(|row| {
                let name: String = row.get("name");
                name != "db_path" && name != "database"
            }),
            "app_settings 不得有資料庫路徑欄位"
        );
    }

    #[tokio::test]
    async fn 空庫_chat_allowed_有_label_欄位() {
        let store = temp_store().await;
        let columns = sqlx::query("PRAGMA table_info(chat_allowed)")
            .fetch_all(store.pool())
            .await
            .unwrap();
        assert!(
            columns
                .iter()
                .any(|row| row.get::<String, _>("name") == "label"),
            "chat_allowed 應有可選 label 欄位"
        );
    }

    #[tokio::test]
    async fn 空庫連線後_app_settings_有_brain_briefing_欄位() {
        let store = temp_store().await;
        let cols = app_settings_column_names(store.pool()).await;
        assert!(
            cols.iter().any(|c| c == "brain_briefing"),
            "app_settings 應有 brain_briefing 欄位，實際：{cols:?}"
        );
    }

    #[tokio::test]
    async fn 空庫連線後_app_settings_有_operator_salutation_欄位() {
        let store = temp_store().await;
        let cols = app_settings_column_names(store.pool()).await;
        assert!(
            cols.iter().any(|c| c == "operator_salutation"),
            "app_settings 應有 operator_salutation 欄位，實際：{cols:?}"
        );
    }

    #[tokio::test]
    async fn 空庫連線後_app_settings_有_inbox_欄位且白名單表存在() {
        let store = temp_store().await;
        let cols = app_settings_column_names(store.pool()).await;
        for name in [
            "inbox_digest_times_json",
            "inbox_raw_retention_days",
            "inbox_summary_retention_days",
            "inbox_processed_retention_days",
            "inbox_user_client_configured",
            "inbox_user_client_api_id",
            "inbox_user_client_api_hash",
            "inbox_todo_destination",
            "inbox_todo_mcp_name",
            "inbox_todo_mcp_url",
            "inbox_todo_mcp_token",
            "inbox_todo_instruction",
        ] {
            assert!(
                cols.iter().any(|c| c == name),
                "app_settings 應有 {name}，實際：{cols:?}"
            );
        }
        for table in ["inbox_whitelist"] {
            let exists: i64 = sqlx::query_scalar(
                "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
            )
            .bind(table)
            .fetch_one(store.pool())
            .await
            .unwrap();
            assert_eq!(exists, 1, "應有資料表 {table}");
        }
        let cols = sqlx::query("PRAGMA table_info(inbox_whitelist)")
            .fetch_all(store.pool())
            .await
            .unwrap();
        let names: Vec<String> = cols
            .iter()
            .map(|row| row.get::<String, _>("name"))
            .collect();
        assert!(
            names.iter().any(|c| c == "label"),
            "inbox_whitelist 應有 label，實際：{names:?}"
        );
    }

    #[tokio::test]
    async fn legacy_inbox_whitelist_rows_gain_nullable_label() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-inbox-wl-label-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::query(
            "CREATE TABLE inbox_whitelist (
                chat_id INTEGER PRIMARY KEY,
                kind TEXT NOT NULL CHECK (kind IN ('dm', 'group'))
            )",
        )
        .execute(&legacy_pool)
        .await
        .unwrap();
        sqlx::query("INSERT INTO inbox_whitelist (chat_id, kind) VALUES (111, 'dm')")
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        let cols = sqlx::query("PRAGMA table_info(inbox_whitelist)")
            .fetch_all(store.pool())
            .await
            .unwrap();
        assert!(
            cols.iter()
                .any(|row| row.get::<String, _>("name") == "label")
        );
        let chat_id: i64 =
            sqlx::query_scalar("SELECT chat_id FROM inbox_whitelist WHERE chat_id = 111")
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(chat_id, 111);
        let label: Option<String> =
            sqlx::query_scalar("SELECT label FROM inbox_whitelist WHERE chat_id = 111")
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert!(label.is_none());
    }

    #[tokio::test]
    async fn legacy_whitelist_tables_migrate_into_inbox_whitelist() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-inbox-wl-migrate-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::query("CREATE TABLE inbox_dm_whitelist (chat_id INTEGER PRIMARY KEY)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("CREATE TABLE inbox_group_whitelist (chat_id INTEGER PRIMARY KEY)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO inbox_dm_whitelist (chat_id) VALUES (111)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO inbox_group_whitelist (chat_id) VALUES (-100222)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let store = Store::connect(&path).await.unwrap();
        let rows = sqlx::query("SELECT chat_id, kind FROM inbox_whitelist ORDER BY chat_id")
            .fetch_all(store.pool())
            .await
            .unwrap();
        assert_eq!(rows.len(), 2);
        assert_eq!(rows[0].get::<i64, _>("chat_id"), -100222);
        assert_eq!(rows[0].get::<String, _>("kind"), "group");
        assert_eq!(rows[1].get::<i64, _>("chat_id"), 111);
        assert_eq!(rows[1].get::<String, _>("kind"), "dm");

        for table in ["inbox_dm_whitelist", "inbox_group_whitelist"] {
            let exists: i64 = sqlx::query_scalar(
                "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
            )
            .bind(table)
            .fetch_one(store.pool())
            .await
            .unwrap();
            assert_eq!(exists, 0, "舊表 {table} 應已 DROP");
        }
    }

    #[tokio::test]
    async fn conflicting_legacy_whitelist_chat_id_blocks_startup() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-inbox-wl-conflict-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");

        let legacy_pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(
                SqliteConnectOptions::new()
                    .filename(&path)
                    .create_if_missing(true),
            )
            .await
            .unwrap();
        sqlx::query("CREATE TABLE inbox_dm_whitelist (chat_id INTEGER PRIMARY KEY)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("CREATE TABLE inbox_group_whitelist (chat_id INTEGER PRIMARY KEY)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO inbox_dm_whitelist (chat_id) VALUES (42)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        sqlx::query("INSERT INTO inbox_group_whitelist (chat_id) VALUES (42)")
            .execute(&legacy_pool)
            .await
            .unwrap();
        legacy_pool.close().await;

        let err = match Store::connect(&path).await {
            Ok(_) => panic!("衝突應讓 connect 失敗"),
            Err(e) => e,
        };
        let message = err.to_string();
        assert!(
            message.contains("42"),
            "錯誤應含衝突 chat_id，實際：{message}"
        );

        let inspect = SqlitePoolOptions::new()
            .max_connections(1)
            .connect_with(SqliteConnectOptions::new().filename(&path))
            .await
            .unwrap();
        for table in ["inbox_dm_whitelist", "inbox_group_whitelist"] {
            let exists: i64 = sqlx::query_scalar(
                "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?",
            )
            .bind(table)
            .fetch_one(&inspect)
            .await
            .unwrap();
            assert_eq!(exists, 1, "衝突時舊表 {table} 應保留");
        }
        inspect.close().await;
    }

    #[tokio::test]
    async fn apply_schema_對舊庫補上_brain_briefing_欄位() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-brain-briefing-col-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();
        sqlx::query(
            "CREATE TABLE app_settings (
                id INTEGER PRIMARY KEY CHECK (id = 1),
                chat_token TEXT NOT NULL DEFAULT ''
            )",
        )
        .execute(&pool)
        .await
        .unwrap();
        let before = app_settings_column_names(&pool).await;
        assert!(!before.iter().any(|c| c == "brain_briefing"));
        apply_schema(&pool).await.unwrap();
        let after = app_settings_column_names(&pool).await;
        assert!(
            after.iter().any(|c| c == "brain_briefing"),
            "實際欄位：{after:?}"
        );
    }

    #[tokio::test]
    async fn apply_schema_對舊庫補上排程暫停與上次執行欄位且資料不變() {
        let store = temp_store().await;
        let pool = store.pool();
        for column in ["paused_at", "last_run_at", "last_result", "last_error"] {
            sqlx::query(sqlx::AssertSqlSafe(format!(
                "ALTER TABLE schedules DROP COLUMN {column}"
            )))
            .execute(pool)
            .await
            .unwrap();
        }
        let id = insert_schedule(&store, "舊排程", "2026-11-09 01:00:00").await;
        apply_schema(pool).await.unwrap();
        apply_schema(pool).await.unwrap();

        let columns = sqlx::query("PRAGMA table_info(schedules)")
            .fetch_all(pool)
            .await
            .unwrap();
        for name in ["paused_at", "last_run_at", "last_result", "last_error"] {
            let column = columns
                .iter()
                .find(|row| row.get::<String, _>("name") == name)
                .unwrap_or_else(|| panic!("schedules 應有 {name} 欄位"));
            assert_eq!(column.get::<String, _>("type"), "TEXT", "{name}");
            assert!(
                column.get::<Option<String>, _>("dflt_value").is_none(),
                "{name}"
            );
        }
        let status_sql: String =
            sqlx::query_scalar("SELECT sql FROM sqlite_master WHERE name = 'schedules'")
                .fetch_one(pool)
                .await
                .unwrap();
        assert!(status_sql.contains("CHECK (status IN ('active', 'done'))"));
        let row = store.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(
            (
                row.title.as_str(),
                row.status.as_str(),
                row.next_run.as_deref()
            ),
            ("舊排程", "active", Some("2026-11-09 01:00:00"))
        );
        assert_eq!(
            (
                row.paused_at,
                row.last_run_at,
                row.last_result,
                row.last_error
            ),
            (None, None, None, None)
        );
    }

    #[tokio::test]
    async fn 排程列與摘要帶出暫停與上次執行欄位() {
        let store = temp_store().await;
        let id = insert_schedule(&store, "有紀錄", "2026-11-09 01:00:00").await;
        sqlx::query(
            "UPDATE schedules SET paused_at = '2026-11-08 15:00:00', \
             last_run_at = '2026-11-08 07:00:00', last_result = 'failed', last_error = 'boom' \
             WHERE id = ?",
        )
        .bind(id)
        .execute(&store.pool)
        .await
        .unwrap();
        let plain = insert_schedule(&store, "沒紀錄", "2026-11-10 01:00:00").await;

        let row = store.get_schedule(id).await.unwrap().unwrap();
        assert_eq!(row.paused_at.as_deref(), Some("2026-11-08 15:00:00"));
        assert_eq!(row.last_run_at.as_deref(), Some("2026-11-08 07:00:00"));
        assert_eq!(row.last_result.as_deref(), Some("failed"));
        assert_eq!(row.last_error.as_deref(), Some("boom"));

        let summaries = store.list_all_schedules().await.unwrap();
        let with = summaries.iter().find(|s| s.id == id).unwrap();
        assert_eq!(with.paused_at.as_deref(), Some("2026-11-08 15:00:00"));
        assert_eq!(with.last_result.as_deref(), Some("failed"));
        assert_eq!(with.last_error.as_deref(), Some("boom"));
        let without = summaries.iter().find(|s| s.id == plain).unwrap();
        assert_eq!(
            (
                &without.paused_at,
                &without.last_run_at,
                &without.last_result,
                &without.last_error
            ),
            (&None, &None, &None, &None)
        );
    }

    #[tokio::test]
    async fn apply_schema_對舊庫補上_template_id_欄位() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-template-id-col-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();
        sqlx::query(
            "CREATE TABLE schedules (
                id INTEGER PRIMARY KEY,
                title TEXT NOT NULL,
                kind TEXT NOT NULL,
                prompt TEXT NOT NULL,
                cron TEXT NOT NULL,
                is_recurring INTEGER NOT NULL,
                next_run TEXT,
                status TEXT NOT NULL DEFAULT 'active',
                chat_id TEXT NOT NULL,
                message_thread_id TEXT,
                sphere TEXT NOT NULL,
                project_id INTEGER,
                agent_type TEXT,
                agent_model TEXT,
                created_at TEXT NOT NULL DEFAULT (datetime('now'))
            )",
        )
        .execute(&pool)
        .await
        .unwrap();
        let before = sqlx::query("PRAGMA table_info(schedules)")
            .fetch_all(&pool)
            .await
            .unwrap();
        let before_names: Vec<String> = before
            .iter()
            .map(|row| row.get::<String, _>("name"))
            .collect();
        assert!(!before_names.iter().any(|c| c == "template_id"));
        apply_schema(&pool).await.unwrap();
        let after = sqlx::query("PRAGMA table_info(schedules)")
            .fetch_all(&pool)
            .await
            .unwrap();
        let template_col = after
            .iter()
            .find(|row| row.get::<String, _>("name") == "template_id")
            .expect("schedules 應有 template_id 欄位");
        assert_eq!(template_col.get::<String, _>("type"), "INTEGER");
        // SQLite PRAGMA dflt_value：未設 DEFAULT 時為 NULL
        assert!(
            template_col
                .get::<Option<String>, _>("dflt_value")
                .is_none()
        );
    }

    #[tokio::test]
    async fn apply_schema_對舊庫補上_operator_salutation_欄位() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-operator-salutation-col-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();
        sqlx::query(
            "CREATE TABLE app_settings (
                id INTEGER PRIMARY KEY CHECK (id = 1),
                chat_token TEXT NOT NULL DEFAULT '',
                brain_briefing TEXT
            )",
        )
        .execute(&pool)
        .await
        .unwrap();
        let before = app_settings_column_names(&pool).await;
        assert!(!before.iter().any(|c| c == "operator_salutation"));
        apply_schema(&pool).await.unwrap();
        let after = app_settings_column_names(&pool).await;
        assert!(
            after.iter().any(|c| c == "operator_salutation"),
            "實際欄位：{after:?}"
        );
        assert!(
            after.iter().any(|c| c == "brain_briefing"),
            "既有欄位應保留：{after:?}"
        );
    }

    #[tokio::test]
    async fn apply_schema_對舊庫補上_todo_destination_欄位且預設_mytodo() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-todo-dest-col-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();
        // 模擬升級前完整 schema，但尚未有 todo destination 五欄。
        let legacy_schema: String = SCHEMA_SQL
            .lines()
            .filter(|line| {
                !line.contains("inbox_todo_destination")
                    && !line.contains("inbox_todo_mcp_name")
                    && !line.contains("inbox_todo_mcp_url")
                    && !line.contains("inbox_todo_mcp_token")
                    && !line.contains("inbox_todo_instruction")
                    && !line.contains("確認加入待辦的目的地")
                    && !line.contains("inbox_advice_enabled")
            })
            .map(|line| {
                // 去掉五欄後，api_hash 列需改為表結尾（無尾隨逗號）。
                if line.contains("inbox_user_client_api_hash") {
                    "    inbox_user_client_api_hash       TEXT    NOT NULL DEFAULT ''"
                } else {
                    line
                }
            })
            .collect::<Vec<_>>()
            .join("\n");
        assert!(
            !legacy_schema.contains("inbox_todo_destination"),
            "legacy_schema 不應含 todo destination 欄位"
        );
        sqlx::raw_sql(sqlx::AssertSqlSafe(legacy_schema.clone()))
            .execute(&pool)
            .await
            .unwrap_or_else(|e| panic!("legacy schema 失敗：{e}\n---\n{legacy_schema}"));
        let before = app_settings_column_names(&pool).await;
        assert!(
            !before.iter().any(|c| c == "inbox_todo_destination"),
            "升級前不應有 inbox_todo_destination，實際：{before:?}"
        );
        sqlx::query(
            "INSERT INTO app_settings (id, chat_token, mcp_token) VALUES (1, 'tok', 'mcp')",
        )
        .execute(&pool)
        .await
        .unwrap();
        apply_schema(&pool).await.unwrap();
        let after = app_settings_column_names(&pool).await;
        for name in [
            "inbox_todo_destination",
            "inbox_todo_mcp_name",
            "inbox_todo_mcp_url",
            "inbox_todo_mcp_token",
            "inbox_todo_instruction",
        ] {
            assert!(
                after.iter().any(|c| c == name),
                "升級後應有 {name}，實際：{after:?}"
            );
        }
        let dest: String =
            sqlx::query_scalar("SELECT inbox_todo_destination FROM app_settings WHERE id = 1")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(dest, "mytodo");
        let token: String =
            sqlx::query_scalar("SELECT inbox_todo_mcp_token FROM app_settings WHERE id = 1")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(token, "");
        assert_eq!(
            crate::config::TodoDestination::parse(&dest),
            Some(crate::config::TodoDestination::Mytodo)
        );
        pool.close().await;
        let store = Store::connect(&path).await.unwrap();
        let dest_after: String =
            sqlx::query_scalar("SELECT inbox_todo_destination FROM app_settings WHERE id = 1")
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(dest_after, "mytodo");
    }

    #[tokio::test]
    async fn record_doc_download_寫入可查回() {
        let store = temp_store().await;
        store
            .record_doc_download(
                "100",
                None,
                "12345",
                "12345_report.pdf",
                r"E:\proj\.brain\temp\12345_report.pdf",
                "BQACAgQAAxkBAAI",
            )
            .await
            .unwrap();
        let row = sqlx::query(
            "SELECT chat_id, thread_id, message_id, file_name, absolute_path, \
             tg_file_id, deleted FROM doc_downloads",
        )
        .fetch_one(store.pool())
        .await
        .unwrap();
        assert_eq!(row.get::<String, _>("chat_id"), "100");
        assert!(row.get::<Option<String>, _>("thread_id").is_none());
        assert_eq!(row.get::<String, _>("message_id"), "12345");
        assert_eq!(row.get::<String, _>("file_name"), "12345_report.pdf");
        assert_eq!(
            row.get::<String, _>("absolute_path"),
            r"E:\proj\.brain\temp\12345_report.pdf"
        );
        assert_eq!(row.get::<String, _>("tg_file_id"), "BQACAgQAAxkBAAI");
        assert_eq!(row.get::<i64, _>("deleted"), 0);
    }

    #[tokio::test]
    async fn list_expired_doc_downloads_只回到期未刪() {
        let store = temp_store().await;
        store
            .record_doc_download("c", None, "1", "a.pdf", "/tmp/a.pdf", "f1")
            .await
            .unwrap();
        store
            .record_doc_download("c", None, "2", "b.pdf", "/tmp/b.pdf", "f2")
            .await
            .unwrap();
        sqlx::query(
            "UPDATE doc_downloads SET downloaded_at = '2020-01-01 00:00:00' WHERE message_id = '1'",
        )
        .execute(store.pool())
        .await
        .unwrap();
        sqlx::query(
            "UPDATE doc_downloads SET downloaded_at = '2099-01-01 00:00:00' WHERE message_id = '2'",
        )
        .execute(store.pool())
        .await
        .unwrap();
        let cutoff = chrono::Utc.with_ymd_and_hms(2026, 1, 1, 0, 0, 0).unwrap();
        let expired = store.list_expired_doc_downloads(cutoff).await.unwrap();
        assert_eq!(expired.len(), 1);
        assert_eq!(expired[0].message_id, "1");
        store
            .mark_doc_download_deleted(expired[0].id)
            .await
            .unwrap();
        let again = store.list_expired_doc_downloads(cutoff).await.unwrap();
        assert!(again.is_empty());
    }

    #[tokio::test]
    async fn ensure_todos_allow_doing_放寬check且保留既有資料與時間() {
        let dir =
            std::env::temp_dir().join(format!("telebrain-todos-check-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("legacy_todos.db");
        let opts = SqliteConnectOptions::new()
            .filename(&path)
            .create_if_missing(true)
            .journal_mode(SqliteJournalMode::Wal);
        let pool = SqlitePoolOptions::new().connect_with(opts).await.unwrap();

        // 建立舊 schema 的 todos 資料表（未含 doing）
        sqlx::query(
            "CREATE TABLE todos (
                id          INTEGER PRIMARY KEY,
                content     TEXT    NOT NULL,
                status      TEXT    NOT NULL DEFAULT 'open'
                            CHECK (status IN ('open', 'done', 'cancelled')),
                due_at      TEXT,
                created_at  TEXT    NOT NULL DEFAULT (datetime('now')),
                updated_at  TEXT    NOT NULL DEFAULT (datetime('now'))
            )",
        )
        .execute(&pool)
        .await
        .unwrap();

        sqlx::query(
            "INSERT INTO todos (id, content, status, due_at, created_at, updated_at) \
             VALUES (1, '買菜', 'open', '2026-11-06 10:00', '2026-11-01 08:00:00', '2026-11-01 08:30:00')",
        )
        .execute(&pool)
        .await
        .unwrap();

        sqlx::query(
            "INSERT INTO todos (id, content, status, due_at, created_at, updated_at) \
             VALUES (2, '交報告', 'done', '2026-11-05', '2026-11-02 09:00:00', '2026-11-05 12:00:00')",
        )
        .execute(&pool)
        .await
        .unwrap();

        sqlx::query(
            "INSERT INTO todos (id, content, status, due_at, created_at, updated_at) \
             VALUES (3, '去健身', 'cancelled', NULL, '2026-11-03 10:00:00', '2026-11-03 11:00:00')",
        )
        .execute(&pool)
        .await
        .unwrap();

        // 舊 CHECK 下寫入 doing 應失敗
        let insert_doing =
            sqlx::query("INSERT INTO todos (content, status) VALUES ('寫測試', 'doing')")
                .execute(&pool)
                .await;
        assert!(insert_doing.is_err());

        // 套用 apply_schema 重建 todos 放寬 CHECK
        apply_schema(&pool).await.unwrap();

        // 既有 3 筆的 id、content、status、due_at、created_at、updated_at 原樣保留
        let rows = sqlx::query(
            "SELECT id, content, status, due_at, created_at, updated_at FROM todos ORDER BY id",
        )
        .fetch_all(&pool)
        .await
        .unwrap();
        assert_eq!(rows.len(), 3);

        assert_eq!(rows[0].get::<i64, _>("id"), 1);
        assert_eq!(rows[0].get::<String, _>("content"), "買菜");
        assert_eq!(rows[0].get::<String, _>("status"), "open");
        assert_eq!(
            rows[0].get::<Option<String>, _>("due_at"),
            Some("2026-11-06 10:00".to_string())
        );
        assert_eq!(
            rows[0].get::<String, _>("created_at"),
            "2026-11-01 08:00:00"
        );
        assert_eq!(
            rows[0].get::<String, _>("updated_at"),
            "2026-11-01 08:30:00"
        );

        assert_eq!(rows[1].get::<i64, _>("id"), 2);
        assert_eq!(rows[1].get::<String, _>("content"), "交報告");
        assert_eq!(rows[1].get::<String, _>("status"), "done");
        assert_eq!(
            rows[1].get::<Option<String>, _>("due_at"),
            Some("2026-11-05".to_string())
        );
        assert_eq!(
            rows[1].get::<String, _>("created_at"),
            "2026-11-02 09:00:00"
        );
        assert_eq!(
            rows[1].get::<String, _>("updated_at"),
            "2026-11-05 12:00:00"
        );

        assert_eq!(rows[2].get::<i64, _>("id"), 3);
        assert_eq!(rows[2].get::<String, _>("content"), "去健身");
        assert_eq!(rows[2].get::<String, _>("status"), "cancelled");
        assert_eq!(rows[2].get::<Option<String>, _>("due_at"), None);
        assert_eq!(
            rows[2].get::<String, _>("created_at"),
            "2026-11-03 10:00:00"
        );
        assert_eq!(
            rows[2].get::<String, _>("updated_at"),
            "2026-11-03 11:00:00"
        );

        // 可寫入 doing
        sqlx::query("INSERT INTO todos (id, content, status) VALUES (4, '寫測試', 'doing')")
            .execute(&pool)
            .await
            .unwrap();
        let doing_row = sqlx::query("SELECT status FROM todos WHERE id = 4")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(doing_row.get::<String, _>("status"), "doing");

        // 重跑 apply_schema 冪等，不再重建
        apply_schema(&pool).await.unwrap();
        let count: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(count, 4);
    }

    #[tokio::test]
    async fn migration_inbox_candidates_and_advice_sent_at_backfill() {
        let pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();

        // 建立舊版 schema（包含舊版 inbox_advice_batches，但不含 sent_at / dismissed_at 與 inbox_candidates）
        sqlx::raw_sql(
            "CREATE TABLE inbox_advice_batches (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                source_chat_id INTEGER NOT NULL,
                source_thread_key TEXT NOT NULL DEFAULT '',
                source_chat_title TEXT,
                source_thread_title TEXT,
                input_snapshot TEXT NOT NULL,
                result_json TEXT,
                status TEXT NOT NULL DEFAULT 'pending_analysis',
                analysis_attempts INTEGER NOT NULL DEFAULT 0,
                delivery_attempts INTEGER NOT NULL DEFAULT 0,
                next_attempt_at TEXT NOT NULL DEFAULT (datetime('now')),
                last_error TEXT,
                home_chat_id INTEGER NOT NULL,
                home_thread_id INTEGER,
                sent_message_id INTEGER,
                created_at TEXT NOT NULL DEFAULT '2026-11-10 10:00:00',
                updated_at TEXT NOT NULL DEFAULT '2026-11-10 12:00:00'
            );
            INSERT INTO inbox_advice_batches (
                id, source_chat_id, input_snapshot, home_chat_id, status, updated_at
            ) VALUES (1, 100, 'snap', 200, 'sent', '2026-11-10 12:00:00');
            INSERT INTO inbox_advice_batches (
                id, source_chat_id, input_snapshot, home_chat_id, status, updated_at
            ) VALUES (2, 100, 'snap', 200, 'ignored', '2026-11-10 12:00:00');",
        )
        .execute(&pool)
        .await
        .unwrap();

        // 執行遷移
        apply_schema(&pool).await.unwrap();

        // 驗證 sent_at 回填（status='sent' 回填 updated_at，ignored 不回填）
        let row1 =
            sqlx::query("SELECT sent_at, dismissed_at FROM inbox_advice_batches WHERE id = 1")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(
            row1.get::<Option<String>, _>("sent_at"),
            Some("2026-11-10 12:00:00".to_string())
        );
        assert_eq!(row1.get::<Option<String>, _>("dismissed_at"), None);

        let row2 =
            sqlx::query("SELECT sent_at, dismissed_at FROM inbox_advice_batches WHERE id = 2")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(row2.get::<Option<String>, _>("sent_at"), None);
        assert_eq!(row2.get::<Option<String>, _>("dismissed_at"), None);

        // 驗證 inbox_candidates 表已建立且唯一鍵與約束生效
        sqlx::query(
            "INSERT INTO inbox_candidates (chat_id, thread_key, message_id, label, text) \
             VALUES (10, 't1', 101, '任務A', '測試文字')",
        )
        .execute(&pool)
        .await
        .unwrap();

        let cand = sqlx::query(
            "SELECT label, status FROM inbox_candidates WHERE chat_id = 10 AND message_id = 101",
        )
        .fetch_one(&pool)
        .await
        .unwrap();
        assert_eq!(cand.get::<String, _>("label"), "任務A");
        assert_eq!(cand.get::<String, _>("status"), "pending");

        // 重跑 apply_schema 冪等
        apply_schema(&pool).await.unwrap();
    }

    #[tokio::test]
    async fn migration_backfills_reeval_watermark_for_sent_advice() {
        let pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();

        let snapshot = "[2026-11-10T12:00:00+08:00] from 小美(ID: 99999999, (ID: 120, inbound): 請看 (ID: 99999999,\n\
             [2026-11-10T12:05:00+08:00] from me (ID: 500, outbound): 收到";
        sqlx::raw_sql(
            "CREATE TABLE inbox_advice_batches (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                source_chat_id INTEGER NOT NULL,
                source_thread_key TEXT NOT NULL DEFAULT '',
                input_snapshot TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'pending_analysis',
                analysis_attempts INTEGER NOT NULL DEFAULT 0,
                delivery_attempts INTEGER NOT NULL DEFAULT 0,
                next_attempt_at TEXT NOT NULL DEFAULT (datetime('now')),
                home_chat_id INTEGER NOT NULL,
                home_thread_id INTEGER,
                sent_message_id INTEGER,
                created_at TEXT NOT NULL DEFAULT '2026-11-10 10:00:00',
                updated_at TEXT NOT NULL DEFAULT '2026-11-10 12:00:00'
            );",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, input_snapshot, home_chat_id, status, updated_at
            ) VALUES (1, 100, ?, 200, 'sent', '2026-11-10 12:00:00')",
        )
        .bind(snapshot)
        .execute(&pool)
        .await
        .unwrap();
        sqlx::raw_sql(
            "CREATE TABLE inbox_advice_inputs (
                batch_id INTEGER NOT NULL,
                source_chat_id INTEGER NOT NULL,
                source_thread_key TEXT NOT NULL DEFAULT '',
                source_message_id INTEGER NOT NULL,
                created_at TEXT NOT NULL DEFAULT '2026-11-10 12:00:00',
                PRIMARY KEY (source_chat_id, source_thread_key, source_message_id)
            );",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_inputs (batch_id, source_chat_id, source_message_id) VALUES (1, 100, 80), (1, 100, 120)",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, input_snapshot, home_chat_id, status, updated_at
            ) VALUES (2, 100, '(ID: 900, inbound)', 200, 'ignored', '2026-11-10 12:00:00')",
        )
        .execute(&pool)
        .await
        .unwrap();

        apply_schema(&pool).await.unwrap();

        let sent =
            sqlx::query("SELECT sent_at, resolved_at, reeval_watermark, reeval_attempts FROM inbox_advice_batches WHERE id = 1")
                .fetch_one(&pool)
                .await
                .unwrap();
        assert_eq!(
            sent.get::<Option<String>, _>("sent_at"),
            Some("2026-11-10 12:00:00".to_string())
        );
        assert_eq!(sent.get::<Option<String>, _>("resolved_at"), None);
        assert_eq!(sent.get::<Option<i64>, _>("reeval_watermark"), Some(120));
        assert_eq!(sent.get::<i64, _>("reeval_attempts"), 0);

        let ignored = sqlx::query("SELECT reeval_watermark FROM inbox_advice_batches WHERE id = 2")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(ignored.get::<Option<i64>, _>("reeval_watermark"), None);

        apply_schema(&pool).await.unwrap();
        let again = sqlx::query("SELECT reeval_watermark FROM inbox_advice_batches WHERE id = 1")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(again.get::<Option<i64>, _>("reeval_watermark"), Some(120));
    }

    #[tokio::test]
    async fn migration_adds_advice_todo_ref_column() {
        let pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();
        sqlx::raw_sql(
            "CREATE TABLE inbox_advice_batches (
                id INTEGER PRIMARY KEY AUTOINCREMENT,
                source_chat_id INTEGER NOT NULL,
                source_thread_key TEXT NOT NULL DEFAULT '',
                source_chat_title TEXT,
                source_thread_title TEXT,
                input_snapshot TEXT NOT NULL,
                result_json TEXT,
                status TEXT NOT NULL DEFAULT 'pending_analysis',
                analysis_attempts INTEGER NOT NULL DEFAULT 0,
                delivery_attempts INTEGER NOT NULL DEFAULT 0,
                next_attempt_at TEXT NOT NULL DEFAULT (datetime('now')),
                last_error TEXT,
                home_chat_id INTEGER NOT NULL,
                home_thread_id INTEGER,
                sent_message_id INTEGER,
                created_at TEXT NOT NULL DEFAULT '2026-11-10 10:00:00',
                updated_at TEXT NOT NULL DEFAULT '2026-11-10 12:00:00'
            );",
        )
        .execute(&pool)
        .await
        .unwrap();
        apply_schema(&pool).await.unwrap();
        let rows = sqlx::query("PRAGMA table_info(inbox_advice_batches)")
            .fetch_all(&pool)
            .await
            .unwrap();
        assert!(
            rows.iter()
                .any(|row| row.get::<String, _>("name") == "todo_ref")
        );
    }

    #[tokio::test]
    async fn migration_backfills_completed_at_and_leaves_legacy_title_empty() {
        let pool = SqlitePoolOptions::new()
            .max_connections(1)
            .connect("sqlite::memory:")
            .await
            .unwrap();
        sqlx::raw_sql(
            "CREATE TABLE todos (
                id INTEGER PRIMARY KEY,
                content TEXT NOT NULL,
                status TEXT NOT NULL DEFAULT 'open',
                due_at TEXT,
                created_at TEXT NOT NULL DEFAULT '2026-11-01 08:00:00',
                updated_at TEXT NOT NULL DEFAULT '2026-11-01 08:00:00'
            );",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO todos (id, content, status, updated_at) VALUES (1, '買牛奶', 'done', '2026-11-10 12:00:00')",
        )
        .execute(&pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO todos (id, content, status, updated_at) VALUES (2, '買麵包', 'open', '2026-11-11 09:00:00')",
        )
        .execute(&pool)
        .await
        .unwrap();

        apply_schema(&pool).await.unwrap();

        let done = sqlx::query("SELECT title, content, completed_at FROM todos WHERE id = 1")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(done.get::<String, _>("title"), "");
        assert_eq!(done.get::<String, _>("content"), "買牛奶");
        assert_eq!(
            done.get::<Option<String>, _>("completed_at"),
            Some("2026-11-10 12:00:00".to_string())
        );
        let open = sqlx::query("SELECT title, completed_at FROM todos WHERE id = 2")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(open.get::<String, _>("title"), "");
        assert_eq!(open.get::<Option<String>, _>("completed_at"), None);

        apply_schema(&pool).await.unwrap();
        let again = sqlx::query("SELECT completed_at FROM todos WHERE id = 1")
            .fetch_one(&pool)
            .await
            .unwrap();
        assert_eq!(
            again.get::<Option<String>, _>("completed_at"),
            Some("2026-11-10 12:00:00".to_string())
        );
    }
}
