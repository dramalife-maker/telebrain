//! Inbox 摘要候選持久化與狀態管理。
//!
//! 管理 `inbox_candidates` 資料表，提供摘要候選的 upsert、狀態修改與待處理列表。

use serde::{Deserialize, Serialize};
use sqlx::Row;
use sqlx::sqlite::SqlitePool;

/// 候選項目處理狀態。
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum CandidateStatus {
    Pending,
    Captured,
    Dismissed,
}

impl CandidateStatus {
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::Pending => "pending",
            Self::Captured => "captured",
            Self::Dismissed => "dismissed",
        }
    }

    #[allow(clippy::should_implement_trait)]
    pub fn from_str(s: &str) -> Option<Self> {
        match s {
            "pending" => Some(Self::Pending),
            "captured" => Some(Self::Captured),
            "dismissed" => Some(Self::Dismissed),
            _ => None,
        }
    }
}

/// 候選資料庫列紀錄。
#[derive(Debug, Clone, PartialEq, Eq, Serialize, Deserialize)]
pub struct CandidateRecord {
    pub id: i64,
    pub chat_id: i64,
    pub thread_key: String,
    pub message_id: i64,
    pub label: String,
    pub chat_title: Option<String>,
    pub thread_title: Option<String>,
    pub message_date: Option<String>,
    pub text: String,
    pub status: CandidateStatus,
    pub todo_ref: Option<String>,
    pub created_at: String,
    pub updated_at: String,
}

/// 寫入候選項目的輸入。
#[derive(Debug, Clone)]
pub struct NewCandidate<'a> {
    pub chat_id: i64,
    pub thread_key: &'a str,
    pub message_id: i64,
    pub label: &'a str,
    pub chat_title: Option<&'a str>,
    pub thread_title: Option<&'a str>,
    pub message_date: Option<&'a str>,
    pub text: &'a str,
}

fn truncate_chars(s: &str, limit: usize) -> String {
    s.chars().take(limit).collect()
}

fn row_to_candidate(row: sqlx::sqlite::SqliteRow) -> Option<CandidateRecord> {
    let status_str: String = row.get("status");
    let status = CandidateStatus::from_str(&status_str)?;
    Some(CandidateRecord {
        id: row.get("id"),
        chat_id: row.get("chat_id"),
        thread_key: row.get("thread_key"),
        message_id: row.get("message_id"),
        label: row.get("label"),
        chat_title: row.get("chat_title"),
        thread_title: row.get("thread_title"),
        message_date: row.get("message_date"),
        text: row.get("text"),
        status,
        todo_ref: row.get("todo_ref"),
        created_at: row.get("created_at"),
        updated_at: row.get("updated_at"),
    })
}

/// 寫入或更新候選；已存在者保留 status、todo_ref 與 created_at。
pub async fn upsert_candidate(pool: &SqlitePool, cand: &NewCandidate<'_>) -> sqlx::Result<()> {
    let truncated_text = truncate_chars(cand.text, 500);
    sqlx::query(
        "INSERT INTO inbox_candidates (
            chat_id, thread_key, message_id, label, chat_title, thread_title, message_date, text, status
        ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending')
        ON CONFLICT(chat_id, thread_key, message_id) DO UPDATE SET
            label = excluded.label,
            chat_title = excluded.chat_title,
            thread_title = excluded.thread_title,
            message_date = excluded.message_date,
            text = excluded.text,
            updated_at = datetime('now')",
    )
    .bind(cand.chat_id)
    .bind(cand.thread_key)
    .bind(cand.message_id)
    .bind(cand.label)
    .bind(cand.chat_title)
    .bind(cand.thread_title)
    .bind(cand.message_date)
    .bind(&truncated_text)
    .execute(pool)
    .await?;
    Ok(())
}

/// 依流水號讀取候選。
pub async fn get_candidate_by_id(
    pool: &SqlitePool,
    id: i64,
) -> sqlx::Result<Option<CandidateRecord>> {
    let row = sqlx::query("SELECT * FROM inbox_candidates WHERE id = ?")
        .bind(id)
        .fetch_optional(pool)
        .await?;
    Ok(row.and_then(row_to_candidate))
}

/// 依來源鍵讀取候選。
pub async fn get_candidate_by_key(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
    message_id: i64,
) -> sqlx::Result<Option<CandidateRecord>> {
    let row = sqlx::query(
        "SELECT * FROM inbox_candidates WHERE chat_id = ? AND thread_key = ? AND message_id = ?",
    )
    .bind(chat_id)
    .bind(thread_key)
    .bind(message_id)
    .fetch_optional(pool)
    .await?;
    Ok(row.and_then(row_to_candidate))
}

/// 依流水號設定候選狀態。
pub async fn set_candidate_status_by_id(
    pool: &SqlitePool,
    id: i64,
    status: CandidateStatus,
    todo_ref: Option<&str>,
) -> sqlx::Result<bool> {
    let res = sqlx::query(
        "UPDATE inbox_candidates \
         SET status = ?, todo_ref = ?, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(status.as_str())
    .bind(todo_ref)
    .bind(id)
    .execute(pool)
    .await?;
    Ok(res.rows_affected() > 0)
}

/// 依來源鍵設定候選狀態。
pub async fn set_candidate_status_by_key(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
    message_id: i64,
    status: CandidateStatus,
    todo_ref: Option<&str>,
) -> sqlx::Result<bool> {
    let res = sqlx::query(
        "UPDATE inbox_candidates \
         SET status = ?, todo_ref = ?, updated_at = datetime('now') \
         WHERE chat_id = ? AND thread_key = ? AND message_id = ?",
    )
    .bind(status.as_str())
    .bind(todo_ref)
    .bind(chat_id)
    .bind(thread_key)
    .bind(message_id)
    .execute(pool)
    .await?;
    Ok(res.rows_affected() > 0)
}

/// 列出 status='pending' 的候選，依 created_at 由新到舊。
pub async fn list_pending_candidates(pool: &SqlitePool) -> sqlx::Result<Vec<CandidateRecord>> {
    let rows = sqlx::query(
        "SELECT * FROM inbox_candidates \
         WHERE status = 'pending' \
         ORDER BY created_at DESC, id DESC",
    )
    .fetch_all(pool)
    .await?;
    Ok(rows.into_iter().filter_map(row_to_candidate).collect())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-cand-store-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        Store::connect(dir.join("test.db")).await.unwrap()
    }

    #[tokio::test]
    async fn repeated_digest_keeps_status() {
        let store = temp_store().await;
        let pool = store.pool();

        let cand1 = NewCandidate {
            chat_id: 100,
            thread_key: "thread_1",
            message_id: 9001,
            label: "任務一",
            chat_title: Some("群組A"),
            thread_title: Some("話題A"),
            message_date: Some("2026-11-14 08:00:00"),
            text: "原始文字",
        };
        upsert_candidate(pool, &cand1).await.unwrap();

        let rec = get_candidate_by_key(pool, 100, "thread_1", 9001)
            .await
            .unwrap()
            .expect("candidate exists");
        assert_eq!(rec.status, CandidateStatus::Pending);

        // 標記為 dismissed
        let updated = set_candidate_status_by_id(pool, rec.id, CandidateStatus::Dismissed, None)
            .await
            .unwrap();
        assert!(updated);

        // 再次 digest upsert 相同訊息
        let cand2 = NewCandidate {
            chat_id: 100,
            thread_key: "thread_1",
            message_id: 9001,
            label: "更新標籤",
            chat_title: Some("群組A"),
            thread_title: Some("話題A"),
            message_date: Some("2026-11-14 08:00:00"),
            text: "更新文字",
        };
        upsert_candidate(pool, &cand2).await.unwrap();

        let rec_after = get_candidate_by_id(pool, rec.id)
            .await
            .unwrap()
            .expect("candidate exists");
        assert_eq!(rec_after.status, CandidateStatus::Dismissed);
        assert_eq!(rec_after.label, "更新標籤");
        assert_eq!(rec_after.text, "更新文字");
    }

    #[tokio::test]
    async fn candidate_text_is_truncated_to_500_chars() {
        let store = temp_store().await;
        let pool = store.pool();

        let long_text = "哈".repeat(600);
        let cand = NewCandidate {
            chat_id: 200,
            thread_key: "",
            message_id: 555,
            label: "長文字任務",
            chat_title: None,
            thread_title: None,
            message_date: None,
            text: &long_text,
        };
        upsert_candidate(pool, &cand).await.unwrap();

        let rec = get_candidate_by_key(pool, 200, "", 555)
            .await
            .unwrap()
            .unwrap();
        assert_eq!(rec.text.chars().count(), 500);
    }
}
