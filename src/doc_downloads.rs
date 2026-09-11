//! Telegram document 下載記錄的保留期清理。

use std::io::ErrorKind;
use std::sync::Arc;
use std::time::Duration;

use chrono::{DateTime, Utc};

use crate::db::settings::{LoadOutcome, load};
use crate::db::store::Store;

/// 每 `poll` 重讀設定、清掉逾期未刪的下載檔。
pub async fn run_forever(store: Arc<Store>, poll: Duration) {
    loop {
        if let Ok(LoadOutcome::Loaded(cfg)) = load(store.pool()).await {
            let cutoff =
                Utc::now() - chrono::Duration::hours(cfg.brain.doc_download_retention_hours as i64);
            if let Err(err) = cleanup_expired(&store, cutoff).await {
                tracing::warn!(error = %err, "doc_downloads 清理失敗");
            }
        }
        tokio::time::sleep(poll).await;
    }
}

/// 依 cutoff 算出保留期對應的過期時間。
pub fn cutoff_for_retention_hours(now: DateTime<Utc>, retention_hours: u64) -> DateTime<Utc> {
    now - chrono::Duration::hours(retention_hours as i64)
}

/// 查出到期記錄，刪檔（或不存在）後標記 `deleted=1`。
pub async fn cleanup_expired(store: &Store, cutoff: DateTime<Utc>) -> sqlx::Result<()> {
    let rows = store.list_expired_doc_downloads(cutoff).await?;
    for row in rows {
        match tokio::fs::remove_file(&row.absolute_path).await {
            Ok(()) => {}
            Err(err) if err.kind() == ErrorKind::NotFound => {}
            Err(err) => {
                tracing::warn!(
                    id = row.id,
                    path = %row.absolute_path,
                    error = %err,
                    "doc_downloads 刪檔失敗，本輪跳過"
                );
                continue;
            }
        }
        store.mark_doc_download_deleted(row.id).await?;
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;
    use sqlx::Row;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-doc-downloads-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        Store::connect(dir.join("t.db")).await.unwrap()
    }

    async fn insert_with_downloaded_at(
        store: &Store,
        path: &str,
        downloaded_at: &str,
    ) -> i64 {
        sqlx::query_scalar(
            "INSERT INTO doc_downloads \
             (chat_id, thread_id, message_id, file_name, absolute_path, tg_file_id, downloaded_at) \
             VALUES ('c1', NULL, '1', '1_a.pdf', ?, 'fid', ?) \
             RETURNING id",
        )
        .bind(path)
        .bind(downloaded_at)
        .fetch_one(store.pool())
        .await
        .unwrap()
    }

    #[tokio::test]
    async fn expired_entry_is_cleaned_up() {
        let store = temp_store().await;
        let dir = std::env::temp_dir().join(format!("doc-clean-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("old.pdf");
        std::fs::write(&path, b"x").unwrap();
        let id = insert_with_downloaded_at(
            &store,
            &path.to_string_lossy(),
            "2020-01-01 00:00:00",
        )
        .await;
        let cutoff = Utc.with_ymd_and_hms(2026, 1, 1, 0, 0, 0).unwrap();
        cleanup_expired(&store, cutoff).await.unwrap();
        assert!(!path.exists());
        let deleted: i64 =
            sqlx::query_scalar("SELECT deleted FROM doc_downloads WHERE id = ?")
                .bind(id)
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(deleted, 1);
        let deleted_at: Option<String> =
            sqlx::query_scalar("SELECT deleted_at FROM doc_downloads WHERE id = ?")
                .bind(id)
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert!(deleted_at.is_some());
        let still: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM doc_downloads WHERE id = ?")
            .bind(id)
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(still, 1);
    }

    #[tokio::test]
    async fn missing_file_still_marks_deleted() {
        let store = temp_store().await;
        let missing = std::env::temp_dir().join(format!(
            "doc-missing-{}.pdf",
            uuid::Uuid::new_v4()
        ));
        let id = insert_with_downloaded_at(
            &store,
            &missing.to_string_lossy(),
            "2020-01-01 00:00:00",
        )
        .await;
        let cutoff = Utc.with_ymd_and_hms(2026, 1, 1, 0, 0, 0).unwrap();
        cleanup_expired(&store, cutoff).await.unwrap();
        let deleted: i64 =
            sqlx::query_scalar("SELECT deleted FROM doc_downloads WHERE id = ?")
                .bind(id)
                .fetch_one(store.pool())
                .await
                .unwrap();
        assert_eq!(deleted, 1);
    }

    #[tokio::test]
    async fn non_expired_entry_left_untouched() {
        let store = temp_store().await;
        let dir = std::env::temp_dir().join(format!("doc-fresh-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("fresh.pdf");
        std::fs::write(&path, b"y").unwrap();
        let id = insert_with_downloaded_at(
            &store,
            &path.to_string_lossy(),
            "2026-06-01 12:00:00",
        )
        .await;
        let cutoff = Utc.with_ymd_and_hms(2026, 1, 1, 0, 0, 0).unwrap();
        cleanup_expired(&store, cutoff).await.unwrap();
        assert!(path.exists());
        let row = sqlx::query("SELECT deleted, deleted_at FROM doc_downloads WHERE id = ?")
            .bind(id)
            .fetch_one(store.pool())
            .await
            .unwrap();
        assert_eq!(row.get::<i64, _>("deleted"), 0);
        assert!(row.get::<Option<String>, _>("deleted_at").is_none());
    }

    #[test]
    fn changed_retention_affects_cutoff() {
        let now = Utc.with_ymd_and_hms(2026, 9, 11, 12, 0, 0).unwrap();
        let short = cutoff_for_retention_hours(now, 24);
        let long = cutoff_for_retention_hours(now, 168);
        let downloaded = Utc.with_ymd_and_hms(2026, 9, 5, 12, 0, 0).unwrap();
        assert!(downloaded < short, "較短保留期應判定到期");
        assert!(downloaded > long, "較長保留期應尚未到期");
    }
}
