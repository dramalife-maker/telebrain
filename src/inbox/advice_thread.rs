use sqlx::{Row, SqlitePool};

/// 建議討論訊息列。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AdviceMessageRecord {
    pub id: i64,
    pub advice_id: i64,
    pub role: String,
    pub text: String,
    pub via: String,
    pub chat_id: i64,
    pub thread_id: Option<i64>,
    pub telegram_message_id: Option<i64>,
    pub created_at: String,
}

/// 寫入一則建議討論訊息並回傳 id。
#[allow(clippy::too_many_arguments)]
pub async fn record_discussion_message(
    pool: &SqlitePool,
    advice_id: i64,
    role: &str,
    text: &str,
    via: &str,
    chat_id: i64,
    thread_id: Option<i64>,
    telegram_message_id: Option<i64>,
) -> sqlx::Result<i64> {
    let row: (i64,) = sqlx::query_as(
        "INSERT INTO inbox_advice_messages \
         (advice_id, role, text, via, chat_id, thread_id, telegram_message_id) \
         VALUES (?, ?, ?, ?, ?, ?, ?) \
         RETURNING id",
    )
    .bind(advice_id)
    .bind(role)
    .bind(text)
    .bind(via)
    .bind(chat_id)
    .bind(thread_id)
    .bind(telegram_message_id)
    .fetch_one(pool)
    .await?;

    Ok(row.0)
}

/// 依 Telegram message id 查詢是否已記錄過討論訊息。
pub async fn has_discussion_message_by_tg_id(
    pool: &SqlitePool,
    telegram_message_id: i64,
) -> sqlx::Result<bool> {
    let row: Option<(i64,)> =
        sqlx::query_as("SELECT 1 FROM inbox_advice_messages WHERE telegram_message_id = ? LIMIT 1")
            .bind(telegram_message_id)
            .fetch_optional(pool)
            .await?;

    Ok(row.is_some())
}

/// 依建議 id 列出討論訊息，由舊到新排序。
pub async fn list_discussion_messages(
    pool: &SqlitePool,
    advice_id: i64,
) -> sqlx::Result<Vec<AdviceMessageRecord>> {
    let rows = sqlx::query(
        "SELECT id, advice_id, role, text, via, chat_id, thread_id, telegram_message_id, created_at \
         FROM inbox_advice_messages \
         WHERE advice_id = ? \
         ORDER BY id ASC",
    )
    .bind(advice_id)
    .fetch_all(pool)
    .await?;

    Ok(rows
        .into_iter()
        .map(|r| AdviceMessageRecord {
            id: r.get("id"),
            advice_id: r.get("advice_id"),
            role: r.get("role"),
            text: r.get("text"),
            via: r.get("via"),
            chat_id: r.get("chat_id"),
            thread_id: r.get("thread_id"),
            telegram_message_id: r.get("telegram_message_id"),
            created_at: r.get("created_at"),
        })
        .collect())
}

/// 先以建議訊息比對，再以討論訊息比對回覆目標。
pub async fn resolve_advice_for_reply(
    pool: &SqlitePool,
    chat_id: i64,
    thread_id: Option<i64>,
    reply_to_id: i64,
) -> sqlx::Result<Option<i64>> {
    if let Some(batch) =
        crate::inbox::advice_store::find_advice_by_delivery(pool, chat_id, thread_id, reply_to_id)
            .await?
    {
        return Ok(Some(batch.id));
    }

    let row: Option<(i64,)> = match thread_id {
        Some(tid) => {
            sqlx::query_as(
                "SELECT advice_id FROM inbox_advice_messages \
                 WHERE chat_id = ? AND thread_id = ? AND telegram_message_id = ? \
                 LIMIT 1",
            )
            .bind(chat_id)
            .bind(tid)
            .bind(reply_to_id)
            .fetch_optional(pool)
            .await?
        }
        None => {
            sqlx::query_as(
                "SELECT advice_id FROM inbox_advice_messages \
                 WHERE chat_id = ? AND thread_id IS NULL AND telegram_message_id = ? \
                 LIMIT 1",
            )
            .bind(chat_id)
            .bind(reply_to_id)
            .fetch_optional(pool)
            .await?
        }
    };

    Ok(row.map(|r| r.0))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;
    use sqlx::Row;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-advice-thread-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        Store::connect(dir.join("t.db")).await.unwrap()
    }

    #[tokio::test]
    async fn advice_thread_schema_migration_is_idempotent() {
        let store = temp_store().await;
        let pool = store.pool();

        let rows = sqlx::query("PRAGMA table_info(inbox_advice_batches)")
            .fetch_all(pool)
            .await
            .unwrap();
        let cols: Vec<String> = rows.into_iter().map(|r| r.get("name")).collect();
        assert!(cols.iter().any(|c| c == "proposal_json"));
        assert!(cols.iter().any(|c| c == "answers_json"));

        let msg_rows = sqlx::query("PRAGMA table_info(inbox_advice_messages)")
            .fetch_all(pool)
            .await
            .unwrap();
        assert!(!msg_rows.is_empty());
    }

    #[tokio::test]
    async fn resolve_advice_for_reply_matches_advice_delivery() {
        let store = temp_store().await;
        let pool = store.pool();

        sqlx::query(
            "INSERT INTO inbox_advice_batches \
             (source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot) \
             VALUES (1, -100, 42, 500, 'sent', 'snap')",
        )
        .execute(pool)
        .await
        .unwrap();

        let resolved = resolve_advice_for_reply(pool, -100, Some(42), 500)
            .await
            .unwrap();
        assert_eq!(resolved, Some(1));
    }

    #[tokio::test]
    async fn resolve_advice_for_reply_matches_discussion_message() {
        let store = temp_store().await;
        let pool = store.pool();

        sqlx::query(
            "INSERT INTO inbox_advice_batches \
             (source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot) \
             VALUES (1, -100, 42, 500, 'sent', 'snap')",
        )
        .execute(pool)
        .await
        .unwrap();

        record_discussion_message(pool, 1, "user", "hi", "telegram", -100, Some(42), Some(520))
            .await
            .unwrap();

        let resolved = resolve_advice_for_reply(pool, -100, Some(42), 520)
            .await
            .unwrap();
        assert_eq!(resolved, Some(1));
    }

    #[tokio::test]
    async fn resolve_advice_for_reply_unrelated_message_returns_none() {
        let store = temp_store().await;
        let pool = store.pool();

        let resolved = resolve_advice_for_reply(pool, -100, Some(42), 9999)
            .await
            .unwrap();
        assert_eq!(resolved, None);
    }

    #[tokio::test]
    async fn record_and_list_discussion_messages_and_duplicate_check() {
        let store = temp_store().await;
        let pool = store.pool();

        sqlx::query(
            "INSERT INTO inbox_advice_batches \
             (source_chat_id, home_chat_id, home_thread_id, sent_message_id, status, input_snapshot) \
             VALUES (1, -100, 42, 500, 'sent', 'snap')",
        )
        .execute(pool)
        .await
        .unwrap();

        let msg_id1 = record_discussion_message(
            pool,
            1,
            "user",
            "你好",
            "telegram",
            -100,
            Some(42),
            Some(520),
        )
        .await
        .unwrap();
        assert!(msg_id1 > 0);

        assert!(has_discussion_message_by_tg_id(pool, 520).await.unwrap());
        assert!(!has_discussion_message_by_tg_id(pool, 521).await.unwrap());

        let msg_id2 = record_discussion_message(
            pool,
            1,
            "brain",
            "我是大腦",
            "telegram",
            -100,
            Some(42),
            Some(521),
        )
        .await
        .unwrap();
        assert!(msg_id2 > msg_id1);

        let list = list_discussion_messages(pool, 1).await.unwrap();
        assert_eq!(list.len(), 2);
        assert_eq!(list[0].text, "你好");
        assert_eq!(list[0].role, "user");
        assert_eq!(list[1].text, "我是大腦");
        assert_eq!(list[1].role, "brain");
    }
}
