//! Inbox 主動建議資料庫存取與去重狀態。
//!
//! 管理 `inbox_advice_batches` 與 `inbox_advice_inputs` 兩張表。

use std::collections::HashSet;

use chrono::{DateTime, Duration, Utc};
use serde::{Deserialize, Serialize};
use sqlx::Row;
use sqlx::sqlite::SqlitePool;

/// 批次狀態轉換：
/// pending_analysis -> ignored (無建議)
/// pending_analysis -> ready -> sent
/// pending_analysis / ready -> failed (重試耗盡)
/// pending_analysis / ready -> expired (逾期或設定變更)
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "snake_case")]
pub enum AdviceBatchStatus {
    PendingAnalysis,
    Ignored,
    Ready,
    Sent,
    Failed,
    Expired,
}

impl AdviceBatchStatus {
    pub fn as_str(&self) -> &'static str {
        match self {
            Self::PendingAnalysis => "pending_analysis",
            Self::Ignored => "ignored",
            Self::Ready => "ready",
            Self::Sent => "sent",
            Self::Failed => "failed",
            Self::Expired => "expired",
        }
    }

    #[allow(clippy::should_implement_trait)]
    pub fn from_str(s: &str) -> Option<Self> {
        match s {
            "pending_analysis" => Some(Self::PendingAnalysis),
            "ignored" => Some(Self::Ignored),
            "ready" => Some(Self::Ready),
            "sent" => Some(Self::Sent),
            "failed" => Some(Self::Failed),
            "expired" => Some(Self::Expired),
            _ => None,
        }
    }
}

/// 來源訊息的識別三元組。
#[derive(Debug, Clone, PartialEq, Eq, Hash)]
pub struct SourceRef {
    pub chat_id: i64,
    pub thread_key: String,
    pub message_id: i64,
}

impl SourceRef {
    pub fn new(chat_id: i64, thread_id: Option<&str>, message_id: i64) -> Self {
        Self {
            chat_id,
            thread_key: thread_id.unwrap_or("").to_string(),
            message_id,
        }
    }
}

/// 批次資料庫列。
#[derive(Debug, Clone)]
pub struct AdviceBatchRecord {
    pub id: i64,
    pub source_chat_id: i64,
    pub source_thread_key: String,
    pub source_chat_title: Option<String>,
    pub source_thread_title: Option<String>,
    pub input_snapshot: String,
    pub result_json: Option<String>,
    pub status: AdviceBatchStatus,
    pub analysis_attempts: u32,
    pub delivery_attempts: u32,
    pub next_attempt_at: String,
    pub last_error: Option<String>,
    pub home_chat_id: i64,
    pub home_thread_id: Option<i64>,
    pub sent_message_id: Option<i64>,
    pub sent_at: Option<String>,
    pub dismissed_at: Option<String>,
    pub resolved_at: Option<String>,
    /// 再判斷已納入的最大來源 message id；空表示尚未回填。
    pub reeval_watermark: Option<i64>,
    pub reeval_attempts: u32,
    pub reeval_next_attempt_at: Option<String>,
    pub proposal_json: Option<String>,
    pub answers_json: Option<String>,
    /// 建議加入待辦後的 ref；空表示尚未加入。
    pub todo_ref: Option<String>,
    pub created_at: String,
    pub updated_at: String,
}

fn row_to_batch(row: sqlx::sqlite::SqliteRow) -> Option<AdviceBatchRecord> {
    let status_str: String = row.get("status");
    let status = AdviceBatchStatus::from_str(&status_str)?;
    let analysis_attempts: i64 = row.get("analysis_attempts");
    let delivery_attempts: i64 = row.get("delivery_attempts");
    Some(AdviceBatchRecord {
        id: row.get("id"),
        source_chat_id: row.get("source_chat_id"),
        source_thread_key: row.get("source_thread_key"),
        source_chat_title: row.get("source_chat_title"),
        source_thread_title: row.get("source_thread_title"),
        input_snapshot: row.get("input_snapshot"),
        result_json: row.get("result_json"),
        status,
        analysis_attempts: analysis_attempts.max(0) as u32,
        delivery_attempts: delivery_attempts.max(0) as u32,
        next_attempt_at: row.get("next_attempt_at"),
        last_error: row.get("last_error"),
        home_chat_id: row.get("home_chat_id"),
        home_thread_id: row.get("home_thread_id"),
        sent_message_id: row.get("sent_message_id"),
        sent_at: row
            .try_get::<Option<String>, _>("sent_at")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        dismissed_at: row
            .try_get::<Option<String>, _>("dismissed_at")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        resolved_at: row
            .try_get::<Option<String>, _>("resolved_at")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        reeval_watermark: row.try_get("reeval_watermark").ok().flatten(),
        reeval_attempts: row.try_get::<i64, _>("reeval_attempts").unwrap_or(0).max(0) as u32,
        reeval_next_attempt_at: row
            .try_get::<Option<String>, _>("reeval_next_attempt_at")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        proposal_json: row
            .try_get::<Option<String>, _>("proposal_json")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        answers_json: row
            .try_get::<Option<String>, _>("answers_json")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        todo_ref: row
            .try_get::<Option<String>, _>("todo_ref")
            .ok()
            .flatten()
            .filter(|s| !s.is_empty()),
        created_at: row.get("created_at"),
        updated_at: row.get("updated_at"),
    })
}

/// 在單一交易中建立待分析批次並鎖定來源訊息所有權。
/// `snapshot_max_message_id` 是實際寫進 snapshot 的紀錄 id 最大值，不是文字裡出現的 id。
/// context 紀錄計入水位，但不寫入 `inbox_advice_inputs`。
/// 若有任何來源已存在於 `inbox_advice_inputs`，回傳 None（表示已被其他批次持有）。
#[allow(clippy::too_many_arguments)]
pub async fn create_batch(
    pool: &SqlitePool,
    source_chat_id: i64,
    source_thread_key: &str,
    input_snapshot: &str,
    home_chat_id: i64,
    home_thread_id: Option<i64>,
    sources: &[SourceRef],
    snapshot_max_message_id: i64,
) -> sqlx::Result<Option<i64>> {
    let mut tx = pool.begin().await?;

    for src in sources {
        let exists: Option<(i64,)> = sqlx::query_as(
            "SELECT 1 FROM inbox_advice_inputs \
             WHERE source_chat_id = ? AND source_thread_key = ? AND source_message_id = ?",
        )
        .bind(src.chat_id)
        .bind(&src.thread_key)
        .bind(src.message_id)
        .fetch_optional(&mut *tx)
        .await?;

        if exists.is_some() {
            tx.rollback().await?;
            return Ok(None);
        }
    }

    let batch_id = sqlx::query(
        "INSERT INTO inbox_advice_batches \
         (source_chat_id, source_thread_key, input_snapshot, home_chat_id, home_thread_id, \
          status, analysis_attempts, delivery_attempts, next_attempt_at, reeval_watermark, \
          created_at, updated_at) \
         VALUES (?, ?, ?, ?, ?, 'pending_analysis', 0, 0, '1970-01-01 00:00:00', ?, datetime('now'), datetime('now'))",
    )
    .bind(source_chat_id)
    .bind(source_thread_key)
    .bind(input_snapshot)
    .bind(home_chat_id)
    .bind(home_thread_id)
    .bind(snapshot_max_message_id)
    .execute(&mut *tx)
    .await?
    .last_insert_rowid();

    for src in sources {
        sqlx::query(
            "INSERT INTO inbox_advice_inputs \
             (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) \
             VALUES (?, ?, ?, ?, datetime('now'))",
        )
        .bind(batch_id)
        .bind(src.chat_id)
        .bind(&src.thread_key)
        .bind(src.message_id)
        .execute(&mut *tx)
        .await?;
    }

    tx.commit().await?;
    Ok(Some(batch_id))
}

/// 檢查特定來源訊息是否已納入 Advice 批次。
pub async fn is_source_assigned(pool: &SqlitePool, source: &SourceRef) -> sqlx::Result<bool> {
    let row: Option<(i64,)> = sqlx::query_as(
        "SELECT 1 FROM inbox_advice_inputs \
         WHERE source_chat_id = ? AND source_thread_key = ? AND source_message_id = ?",
    )
    .bind(source.chat_id)
    .bind(&source.thread_key)
    .bind(source.message_id)
    .fetch_optional(pool)
    .await?;
    Ok(row.is_some())
}

/// 批次查詢某 chat/thread_key 下所有已被 Advice 指派的 message_id。
pub async fn list_assigned_source_message_ids(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
) -> sqlx::Result<HashSet<i64>> {
    let rows = sqlx::query(
        "SELECT source_message_id FROM inbox_advice_inputs \
         WHERE source_chat_id = ? AND source_thread_key = ?",
    )
    .bind(chat_id)
    .bind(thread_key)
    .fetch_all(pool)
    .await?;

    Ok(rows
        .into_iter()
        .map(|r| r.get("source_message_id"))
        .collect())
}

/// 取得單一批次資料。
pub async fn get_batch(
    pool: &SqlitePool,
    batch_id: i64,
) -> sqlx::Result<Option<AdviceBatchRecord>> {
    let row = sqlx::query("SELECT * FROM inbox_advice_batches WHERE id = ?")
        .bind(batch_id)
        .fetch_optional(pool)
        .await?;
    Ok(row.and_then(row_to_batch))
}

/// 分析判定為 skip（無需建議），批次轉為 ignored。
pub async fn record_analysis_skip(pool: &SqlitePool, batch_id: i64) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET status = 'ignored', last_error = NULL, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 分析成功產出 suggest，結果原子存入並轉為 ready。
pub async fn record_analysis_success(
    pool: &SqlitePool,
    batch_id: i64,
    result_json: &str,
) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET status = 'ready', result_json = ?, next_attempt_at = '1970-01-01 00:00:00', last_error = NULL, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(result_json)
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 記錄已預約分析的失敗結果；重試時間沿用預約值。
pub async fn record_analysis_failure(
    pool: &SqlitePool,
    batch_id: i64,
    error_message: &str,
    max_attempts: u32,
    _retry_delay_seconds: i64,
) -> sqlx::Result<AdviceBatchStatus> {
    let mut tx = pool.begin().await?;
    let (attempts,): (i64,) =
        sqlx::query_as("SELECT analysis_attempts FROM inbox_advice_batches WHERE id = ?")
            .bind(batch_id)
            .fetch_one(&mut *tx)
            .await?;
    let status = if attempts >= max_attempts as i64 {
        AdviceBatchStatus::Failed
    } else {
        AdviceBatchStatus::PendingAnalysis
    };
    sqlx::query("UPDATE inbox_advice_batches SET status = ?, last_error = ?, updated_at = datetime('now') WHERE id = ?")
        .bind(status.as_str()).bind(error_message).bind(batch_id).execute(&mut *tx).await?;
    tx.commit().await?;
    if status == AdviceBatchStatus::Failed {
        tracing::warn!(
            batch_id,
            error = error_message,
            "Inbox Advice 分析失敗次數耗盡"
        );
    }
    Ok(status)
}

/// 送達成功，記錄 sent_message_id 並轉為 sent。水位沿用建立批次時寫入的值；空值補 0。
pub async fn record_delivery_success(
    pool: &SqlitePool,
    batch_id: i64,
    sent_message_id: i64,
) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET status = 'sent', sent_message_id = ?, sent_at = datetime('now'), last_error = NULL, \
             reeval_watermark = COALESCE(reeval_watermark, 0), updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(sent_message_id)
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 同話題在 tick 前 24 小時內送出、尚未略過、尚未結束、且已有水位的 sent 建議（話題群組）。
/// 依 sent_at 由新到舊，最多 5 則。
pub async fn list_topic_group(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
    now: DateTime<Utc>,
) -> sqlx::Result<Vec<AdviceBatchRecord>> {
    let now_text = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let rows = sqlx::query(
        "SELECT * FROM inbox_advice_batches \
         WHERE source_chat_id = ? AND source_thread_key = ? \
           AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
           AND reeval_watermark IS NOT NULL AND sent_at IS NOT NULL \
           AND datetime(sent_at) >= datetime(?, '-24 hours') \
           AND datetime(sent_at) <= datetime(?) \
         ORDER BY datetime(sent_at) DESC, id DESC \
         LIMIT 5",
    )
    .bind(chat_id)
    .bind(thread_key)
    .bind(&now_text)
    .bind(&now_text)
    .fetch_all(pool)
    .await?;
    Ok(rows.into_iter().filter_map(row_to_batch).collect())
}

/// 同話題話題群組中最新的一則；無群組成員時為 None。
pub async fn find_merge_target(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
    now: DateTime<Utc>,
) -> sqlx::Result<Option<AdviceBatchRecord>> {
    Ok(list_topic_group(pool, chat_id, thread_key, now)
        .await?
        .into_iter()
        .next())
}

/// 初次分析可參考的未結案建議。summary 取自 `result_json`，尚未截斷。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct OpenSuggestion {
    pub id: i64,
    pub source_chat_title: Option<String>,
    pub source_thread_title: Option<String>,
    pub summary: String,
}

/// 最多 10 則：`ready`，或 7 天內送出且未略過、未結束的 `sent`。依建立時間由新到舊。
pub async fn list_open_suggestions(
    pool: &SqlitePool,
    now: DateTime<Utc>,
) -> sqlx::Result<Vec<OpenSuggestion>> {
    let now_text = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let rows = sqlx::query(
        "SELECT id, source_chat_title, source_thread_title, result_json \
         FROM inbox_advice_batches \
         WHERE dismissed_at IS NULL AND resolved_at IS NULL \
           AND (status = 'ready' \
             OR (status = 'sent' AND sent_at IS NOT NULL \
                 AND datetime(sent_at) >= datetime(?, '-7 days') \
                 AND datetime(sent_at) <= datetime(?))) \
         ORDER BY datetime(created_at) DESC, id DESC \
         LIMIT 10",
    )
    .bind(&now_text)
    .bind(&now_text)
    .fetch_all(pool)
    .await?;
    Ok(rows
        .into_iter()
        .map(|row| OpenSuggestion {
            id: row.get("id"),
            source_chat_title: row.get("source_chat_title"),
            source_thread_title: row.get("source_thread_title"),
            summary: summary_from_result(row.get("result_json")),
        })
        .collect())
}

fn summary_from_result(result_json: Option<String>) -> String {
    let Some(json) = result_json else {
        return String::new();
    };
    serde_json::from_str::<serde_json::Value>(&json)
        .ok()
        .and_then(|value| {
            value
                .get("summary")
                .and_then(|item| item.as_str())
                .map(str::to_string)
        })
        .unwrap_or_default()
}

/// 同話題是否已有尚未送出的 `pending_analysis` 或 `ready` 批次。
pub async fn topic_has_unsent_batch(
    pool: &SqlitePool,
    chat_id: i64,
    thread_key: &str,
) -> sqlx::Result<bool> {
    let row: Option<(i64,)> = sqlx::query_as(
        "SELECT 1 FROM inbox_advice_batches \
         WHERE source_chat_id = ? AND source_thread_key = ? \
           AND status IN ('pending_analysis', 'ready') \
         LIMIT 1",
    )
    .bind(chat_id)
    .bind(thread_key)
    .fetch_optional(pool)
    .await?;
    Ok(row.is_some())
}

/// 尚未略過、尚未結束、且已有水位的 sent 建議，依 sent_at 由舊到新。
pub async fn list_open_sent_advice(pool: &SqlitePool) -> sqlx::Result<Vec<AdviceBatchRecord>> {
    let rows = sqlx::query(
        "SELECT * FROM inbox_advice_batches \
         WHERE status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
           AND reeval_watermark IS NOT NULL \
         ORDER BY sent_at ASC, id ASC",
    )
    .fetch_all(pool)
    .await?;
    Ok(rows.into_iter().filter_map(row_to_batch).collect())
}

/// 再判斷前佔住一次嘗試。未到期、已結束、已略過或已達 3 次時回 false。
pub async fn reserve_reeval_attempt(
    pool: &SqlitePool,
    batch_id: i64,
    now: DateTime<Utc>,
    retry_delay_seconds: i64,
) -> sqlx::Result<bool> {
    let now_text = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let retry_at = (now + Duration::seconds(retry_delay_seconds))
        .format("%Y-%m-%d %H:%M:%S")
        .to_string();
    let result = sqlx::query(
        "UPDATE inbox_advice_batches \
         SET reeval_attempts = reeval_attempts + 1, reeval_next_attempt_at = ?, \
             updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
           AND reeval_attempts < 3 \
           AND (reeval_next_attempt_at IS NULL OR datetime(reeval_next_attempt_at) <= datetime(?))",
    )
    .bind(&retry_at)
    .bind(batch_id)
    .bind(&now_text)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() == 1)
}

/// 已佔滿 3 次且下次時間已到，但沒有完成結果。推進水位、嘗試次數歸零，不改建議內容。
pub async fn advance_exhausted_reeval(
    pool: &SqlitePool,
    batch_id: i64,
    triggering_message_id: i64,
) -> sqlx::Result<()> {
    tracing::error!(
        batch_id,
        triggering_message_id,
        "inbox advice re-evaluation attempt budget exhausted before completion"
    );
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
             updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
           AND reeval_attempts >= 3",
    )
    .bind(triggering_message_id)
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 再判斷失敗。同一水位滿 3 次時保留結果、推進水位並把嘗試次數歸零。
pub async fn record_reeval_failure(
    pool: &SqlitePool,
    batch_id: i64,
    error: &str,
    triggering_message_id: i64,
) -> sqlx::Result<()> {
    let attempts: i64 =
        sqlx::query_scalar("SELECT reeval_attempts FROM inbox_advice_batches WHERE id = ?")
            .bind(batch_id)
            .fetch_one(pool)
            .await?;
    if attempts >= 3 {
        tracing::error!(
            batch_id,
            error,
            triggering_message_id,
            "inbox advice re-evaluation attempt budget exhausted"
        );
        sqlx::query(
            "UPDATE inbox_advice_batches \
             SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
                 last_error = ?, updated_at = datetime('now') \
             WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(triggering_message_id)
        .bind(error)
        .bind(batch_id)
        .execute(pool)
        .await?;
    } else {
        tracing::error!(batch_id, error, "inbox advice re-evaluation failed");
        sqlx::query(
            "UPDATE inbox_advice_batches \
             SET last_error = ?, updated_at = datetime('now') \
             WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(error)
        .bind(batch_id)
        .execute(pool)
        .await?;
    }
    Ok(())
}

/// 寫入已結束，並在同一交易把觸發 inbound 歸給這則建議。列已略過或已結束時不改內容，回 false。
pub async fn commit_reeval_resolved(
    pool: &SqlitePool,
    batch_id: i64,
    resolved_at: &str,
    watermark: i64,
    inbound_refs: &[SourceRef],
) -> sqlx::Result<bool> {
    let mut tx = pool.begin().await?;
    let result = sqlx::query(
        "UPDATE inbox_advice_batches \
         SET resolved_at = ?, reeval_watermark = ?, reeval_attempts = 0, \
             reeval_next_attempt_at = NULL, last_error = NULL, updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
    )
    .bind(resolved_at)
    .bind(watermark)
    .bind(batch_id)
    .execute(&mut *tx)
    .await?;
    if result.rows_affected() != 1 {
        tx.rollback().await?;
        return Ok(false);
    }
    claim_triggering_inbounds(&mut tx, batch_id, inbound_refs).await?;
    tx.commit().await?;
    Ok(true)
}

/// 就地改寫結果，並在同一交易把觸發 inbound 歸給這則建議。不改 sent_at、sent_message_id、status。列已略過或已結束時回 false。
pub async fn commit_reeval_update(
    pool: &SqlitePool,
    batch_id: i64,
    result_json: &str,
    watermark: i64,
    inbound_refs: &[SourceRef],
) -> sqlx::Result<bool> {
    let mut tx = pool.begin().await?;
    let result = sqlx::query(
        "UPDATE inbox_advice_batches \
         SET result_json = ?, reeval_watermark = ?, reeval_attempts = 0, \
             reeval_next_attempt_at = NULL, last_error = NULL, updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
    )
    .bind(result_json)
    .bind(watermark)
    .bind(batch_id)
    .execute(&mut *tx)
    .await?;
    if result.rows_affected() != 1 {
        tx.rollback().await?;
        return Ok(false);
    }
    claim_triggering_inbounds(&mut tx, batch_id, inbound_refs).await?;
    tx.commit().await?;
    Ok(true)
}

/// 判定為另一件事。只推進水位並重設嘗試次數，不改結果、不取得來源所有權。
pub async fn commit_reeval_separate(
    pool: &SqlitePool,
    batch_id: i64,
    watermark: i64,
) -> sqlx::Result<bool> {
    let result = sqlx::query(
        "UPDATE inbox_advice_batches \
         SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
             last_error = NULL, updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
    )
    .bind(watermark)
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() == 1)
}

/// 群組再判斷成功提交所需的 null 歸屬新建批參數。
pub struct GroupNullBatch<'a> {
    pub source_chat_id: i64,
    pub source_thread_key: &'a str,
    pub input_snapshot: &'a str,
    pub home_chat_id: i64,
    pub home_thread_id: Option<i64>,
    pub sources: &'a [SourceRef],
    pub snapshot_max_message_id: i64,
    pub chat_title: Option<&'a str>,
    pub thread_title: Option<&'a str>,
}

/// 單一交易：寫入歸屬、可選新建 pending_analysis、update／resolved、全員水位前進。
/// 任一成員已略過或結案時整筆作廢，回 false。
pub async fn commit_group_reeval(
    pool: &SqlitePool,
    member_ids: &[i64],
    watermark: i64,
    assignments: &[(i64, Option<i64>)],
    updates: &[(i64, String)],
    resolutions: &[(i64, String)],
    null_batch: Option<GroupNullBatch<'_>>,
) -> sqlx::Result<bool> {
    let mut tx = pool.begin().await?;
    for id in member_ids {
        let open: Option<(i64,)> = sqlx::query_as(
            "SELECT 1 FROM inbox_advice_batches \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(id)
        .fetch_optional(&mut *tx)
        .await?;
        if open.is_none() {
            tx.rollback().await?;
            return Ok(false);
        }
    }

    let mut touched = HashSet::new();
    for (advice_id, result_json) in updates {
        let result = sqlx::query(
            "UPDATE inbox_advice_batches \
             SET result_json = ?, reeval_watermark = ?, reeval_attempts = 0, \
                 reeval_next_attempt_at = NULL, last_error = NULL, updated_at = datetime('now') \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(result_json)
        .bind(watermark)
        .bind(advice_id)
        .execute(&mut *tx)
        .await?;
        if result.rows_affected() != 1 {
            tx.rollback().await?;
            return Ok(false);
        }
        touched.insert(*advice_id);
    }
    for (advice_id, resolved_at) in resolutions {
        let result = sqlx::query(
            "UPDATE inbox_advice_batches \
             SET resolved_at = ?, reeval_watermark = ?, reeval_attempts = 0, \
                 reeval_next_attempt_at = NULL, last_error = NULL, updated_at = datetime('now') \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(resolved_at)
        .bind(watermark)
        .bind(advice_id)
        .execute(&mut *tx)
        .await?;
        if result.rows_affected() != 1 {
            tx.rollback().await?;
            return Ok(false);
        }
        touched.insert(*advice_id);
    }

    for id in member_ids {
        if touched.contains(id) {
            continue;
        }
        let result = sqlx::query(
            "UPDATE inbox_advice_batches \
             SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
                 last_error = NULL, updated_at = datetime('now') \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL",
        )
        .bind(watermark)
        .bind(id)
        .execute(&mut *tx)
        .await?;
        if result.rows_affected() != 1 {
            tx.rollback().await?;
            return Ok(false);
        }
    }

    for (message_id, advice_id) in assignments {
        let Some(owner) = advice_id else {
            continue;
        };
        let Some(member) = get_batch_in_tx(&mut tx, *owner).await? else {
            tx.rollback().await?;
            return Ok(false);
        };
        claim_triggering_inbounds(
            &mut tx,
            *owner,
            &[SourceRef::new(
                member.source_chat_id,
                if member.source_thread_key.is_empty() {
                    None
                } else {
                    Some(member.source_thread_key.as_str())
                },
                *message_id,
            )],
        )
        .await?;
    }

    if let Some(batch) = null_batch {
        for src in batch.sources {
            let exists: Option<(i64,)> = sqlx::query_as(
                "SELECT 1 FROM inbox_advice_inputs \
                 WHERE source_chat_id = ? AND source_thread_key = ? AND source_message_id = ?",
            )
            .bind(src.chat_id)
            .bind(&src.thread_key)
            .bind(src.message_id)
            .fetch_optional(&mut *tx)
            .await?;
            if exists.is_some() {
                tx.rollback().await?;
                return Ok(false);
            }
        }
        let batch_id = sqlx::query(
            "INSERT INTO inbox_advice_batches \
             (source_chat_id, source_thread_key, input_snapshot, home_chat_id, home_thread_id, \
              status, analysis_attempts, delivery_attempts, next_attempt_at, reeval_watermark, \
              source_chat_title, source_thread_title, created_at, updated_at) \
             VALUES (?, ?, ?, ?, ?, 'pending_analysis', 0, 0, '1970-01-01 00:00:00', ?, ?, ?, \
                     datetime('now'), datetime('now'))",
        )
        .bind(batch.source_chat_id)
        .bind(batch.source_thread_key)
        .bind(batch.input_snapshot)
        .bind(batch.home_chat_id)
        .bind(batch.home_thread_id)
        .bind(batch.snapshot_max_message_id)
        .bind(batch.chat_title)
        .bind(batch.thread_title)
        .execute(&mut *tx)
        .await?
        .last_insert_rowid();
        for src in batch.sources {
            sqlx::query(
                "INSERT INTO inbox_advice_inputs \
                 (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) \
                 VALUES (?, ?, ?, ?, datetime('now'))",
            )
            .bind(batch_id)
            .bind(src.chat_id)
            .bind(&src.thread_key)
            .bind(src.message_id)
            .execute(&mut *tx)
            .await?;
        }
    }

    tx.commit().await?;
    Ok(true)
}

async fn get_batch_in_tx(
    tx: &mut sqlx::Transaction<'_, sqlx::Sqlite>,
    batch_id: i64,
) -> sqlx::Result<Option<AdviceBatchRecord>> {
    let row = sqlx::query("SELECT * FROM inbox_advice_batches WHERE id = ?")
        .bind(batch_id)
        .fetch_optional(&mut **tx)
        .await?;
    Ok(row.and_then(row_to_batch))
}

/// 群組再判斷佔住：所有成員同步 +1；任一不可佔住則整組失敗。
pub async fn reserve_group_reeval_attempt(
    pool: &SqlitePool,
    member_ids: &[i64],
    now: DateTime<Utc>,
    retry_delay_seconds: i64,
) -> sqlx::Result<bool> {
    if member_ids.is_empty() {
        return Ok(false);
    }
    let now_text = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let retry_at = (now + Duration::seconds(retry_delay_seconds))
        .format("%Y-%m-%d %H:%M:%S")
        .to_string();
    let mut tx = pool.begin().await?;
    for id in member_ids {
        let result = sqlx::query(
            "UPDATE inbox_advice_batches \
             SET reeval_attempts = reeval_attempts + 1, reeval_next_attempt_at = ?, \
                 updated_at = datetime('now') \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
               AND reeval_attempts < 3 \
               AND (reeval_next_attempt_at IS NULL OR datetime(reeval_next_attempt_at) <= datetime(?))",
        )
        .bind(&retry_at)
        .bind(id)
        .bind(&now_text)
        .execute(&mut *tx)
        .await?;
        if result.rows_affected() != 1 {
            tx.rollback().await?;
            return Ok(false);
        }
    }
    tx.commit().await?;
    Ok(true)
}

/// 群組再判斷失敗。滿 3 次時推進所有成員水位並歸零嘗試次數。
pub async fn record_group_reeval_failure(
    pool: &SqlitePool,
    member_ids: &[i64],
    error: &str,
    triggering_message_id: i64,
) -> sqlx::Result<bool> {
    if member_ids.is_empty() {
        return Ok(false);
    }
    let attempts: i64 =
        sqlx::query_scalar("SELECT reeval_attempts FROM inbox_advice_batches WHERE id = ?")
            .bind(member_ids[0])
            .fetch_one(pool)
            .await?;
    let exhausted = attempts >= 3;
    if exhausted {
        tracing::error!(
            ?member_ids,
            error,
            triggering_message_id,
            "inbox advice group re-evaluation attempt budget exhausted"
        );
    } else {
        tracing::error!(
            ?member_ids,
            error,
            "inbox advice group re-evaluation failed"
        );
    }
    let mut tx = pool.begin().await?;
    for id in member_ids {
        if exhausted {
            sqlx::query(
                "UPDATE inbox_advice_batches \
                 SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
                     last_error = ?, updated_at = datetime('now') \
                 WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL",
            )
            .bind(triggering_message_id)
            .bind(error)
            .bind(id)
            .execute(&mut *tx)
            .await?;
        } else {
            sqlx::query(
                "UPDATE inbox_advice_batches \
                 SET last_error = ?, updated_at = datetime('now') \
                 WHERE id = ? AND dismissed_at IS NULL AND resolved_at IS NULL",
            )
            .bind(error)
            .bind(id)
            .execute(&mut *tx)
            .await?;
        }
    }
    tx.commit().await?;
    Ok(exhausted)
}

/// 已佔滿 3 次且下次時間已到：推進所有成員水位並歸零，不改建議內容。
pub async fn advance_exhausted_group_reeval(
    pool: &SqlitePool,
    member_ids: &[i64],
    triggering_message_id: i64,
) -> sqlx::Result<()> {
    tracing::error!(
        ?member_ids,
        triggering_message_id,
        "inbox advice group re-evaluation attempt budget exhausted before completion"
    );
    let mut tx = pool.begin().await?;
    for id in member_ids {
        sqlx::query(
            "UPDATE inbox_advice_batches \
             SET reeval_watermark = ?, reeval_attempts = 0, reeval_next_attempt_at = NULL, \
                 updated_at = datetime('now') \
             WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
               AND reeval_attempts >= 3",
        )
        .bind(triggering_message_id)
        .bind(id)
        .execute(&mut *tx)
        .await?;
    }
    tx.commit().await?;
    Ok(())
}

async fn claim_triggering_inbounds(
    tx: &mut sqlx::Transaction<'_, sqlx::Sqlite>,
    batch_id: i64,
    inbound_refs: &[SourceRef],
) -> sqlx::Result<()> {
    for src in inbound_refs {
        sqlx::query(
            "INSERT OR IGNORE INTO inbox_advice_inputs \
             (batch_id, source_chat_id, source_thread_key, source_message_id, created_at) \
             VALUES (?, ?, ?, ?, datetime('now'))",
        )
        .bind(batch_id)
        .bind(src.chat_id)
        .bind(&src.thread_key)
        .bind(src.message_id)
        .execute(&mut **tx)
        .await?;
    }
    Ok(())
}

#[derive(Clone, Copy)]
enum AttemptKind {
    Analysis,
    Delivery,
}

/// 分析前持久保存一次嘗試；已耗盡的批次轉為 failed。
pub async fn reserve_analysis_attempt(
    pool: &SqlitePool,
    batch_id: i64,
    now: DateTime<Utc>,
    max_attempts: u32,
    retry_delay_seconds: i64,
) -> sqlx::Result<bool> {
    reserve_attempt(
        pool,
        batch_id,
        now,
        max_attempts,
        retry_delay_seconds,
        AttemptKind::Analysis,
    )
    .await
}

/// 外部送達前持久保存一次嘗試；已耗盡的批次轉為 failed。
pub async fn reserve_delivery_attempt(
    pool: &SqlitePool,
    batch_id: i64,
    now: DateTime<Utc>,
    max_attempts: u32,
    retry_delay_seconds: i64,
) -> sqlx::Result<bool> {
    reserve_attempt(
        pool,
        batch_id,
        now,
        max_attempts,
        retry_delay_seconds,
        AttemptKind::Delivery,
    )
    .await
}

async fn reserve_attempt(
    pool: &SqlitePool,
    batch_id: i64,
    now: DateTime<Utc>,
    max_attempts: u32,
    retry_delay_seconds: i64,
    kind: AttemptKind,
) -> sqlx::Result<bool> {
    let (reserve_sql, exhausted_sql, pending_status) = match kind {
        AttemptKind::Analysis => (
            "UPDATE inbox_advice_batches SET analysis_attempts = analysis_attempts + 1, next_attempt_at = ?, last_error = 'attempt reserved; outcome unconfirmed', updated_at = datetime('now') WHERE id = ? AND status = ? AND analysis_attempts < ? AND datetime(next_attempt_at) <= datetime(?)",
            "UPDATE inbox_advice_batches SET status = 'failed', last_error = 'attempt budget exhausted; prior result could not be confirmed', updated_at = datetime('now') WHERE id = ? AND status = ? AND analysis_attempts >= ? AND datetime(next_attempt_at) <= datetime(?)",
            "pending_analysis",
        ),
        AttemptKind::Delivery => (
            "UPDATE inbox_advice_batches SET delivery_attempts = delivery_attempts + 1, next_attempt_at = ?, last_error = 'attempt reserved; outcome unconfirmed', updated_at = datetime('now') WHERE id = ? AND status = ? AND delivery_attempts < ? AND datetime(next_attempt_at) <= datetime(?)",
            "UPDATE inbox_advice_batches SET status = 'failed', last_error = 'attempt budget exhausted; prior result could not be confirmed', updated_at = datetime('now') WHERE id = ? AND status = ? AND delivery_attempts >= ? AND datetime(next_attempt_at) <= datetime(?)",
            "ready",
        ),
    };
    let now_text = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let retry_at = (now + Duration::seconds(retry_delay_seconds))
        .format("%Y-%m-%d %H:%M:%S")
        .to_string();
    let updated = sqlx::query(reserve_sql)
        .bind(retry_at)
        .bind(batch_id)
        .bind(pending_status)
        .bind(max_attempts as i64)
        .bind(&now_text)
        .execute(pool)
        .await?;
    if updated.rows_affected() == 1 {
        return Ok(true);
    }
    let exhausted = sqlx::query(exhausted_sql)
        .bind(batch_id)
        .bind(pending_status)
        .bind(max_attempts as i64)
        .bind(now_text)
        .execute(pool)
        .await?;
    if exhausted.rows_affected() != 0 {
        tracing::warn!(
            batch_id,
            stage = pending_status,
            "Inbox Advice 嘗試次數耗盡，先前結果未能確認"
        );
    }
    Ok(false)
}

/// 記錄已預約送達的失敗結果；重試時間沿用預約值。
pub async fn record_delivery_failure(
    pool: &SqlitePool,
    batch_id: i64,
    error_message: &str,
    max_attempts: u32,
    _retry_delay_seconds: i64,
) -> sqlx::Result<AdviceBatchStatus> {
    let mut tx = pool.begin().await?;

    let row = sqlx::query("SELECT delivery_attempts FROM inbox_advice_batches WHERE id = ?")
        .bind(batch_id)
        .fetch_one(&mut *tx)
        .await?;
    let attempts: i64 = row.get("delivery_attempts");
    let new_status = if attempts >= max_attempts as i64 {
        "failed"
    } else {
        "ready"
    };

    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET status = ?, last_error = ?, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(new_status)
    .bind(error_message)
    .bind(batch_id)
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;
    if new_status == "failed" {
        tracing::warn!(
            batch_id,
            error = error_message,
            "Inbox Advice 送達失敗次數耗盡"
        );
    }
    Ok(AdviceBatchStatus::from_str(new_status).unwrap())
}

/// 送達遇到 busy，不計失敗次數，保留 ready 狀態。
pub async fn record_delivery_busy(pool: &SqlitePool, batch_id: i64) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET delivery_attempts = MAX(delivery_attempts - 1, 0), \
         next_attempt_at = '1970-01-01 00:00:00', updated_at = datetime('now') \
         WHERE id = ? AND status = 'ready'",
    )
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 根據三元組 (home_chat_id, home_thread_id, sent_message_id) 查詢已送出的建議。
pub async fn find_advice_by_delivery(
    pool: &SqlitePool,
    home_chat_id: i64,
    home_thread_id: Option<i64>,
    sent_message_id: i64,
) -> sqlx::Result<Option<AdviceBatchRecord>> {
    let row = if let Some(thread_id) = home_thread_id {
        sqlx::query(
            "SELECT * FROM inbox_advice_batches \
             WHERE home_chat_id = ? AND home_thread_id = ? AND sent_message_id = ? AND status = 'sent'",
        )
        .bind(home_chat_id)
        .bind(thread_id)
        .bind(sent_message_id)
        .fetch_optional(pool)
        .await?
    } else {
        sqlx::query(
            "SELECT * FROM inbox_advice_batches \
             WHERE home_chat_id = ? AND home_thread_id IS NULL AND sent_message_id = ? AND status = 'sent'",
        )
        .bind(home_chat_id)
        .bind(sent_message_id)
        .fetch_optional(pool)
        .await?
    };

    Ok(row.and_then(row_to_batch))
}

/// 載入已到期的待分析批次（依建立時間升冪，新批次後於舊批次）。
pub async fn load_due_analysis_batches(
    pool: &SqlitePool,
    now: DateTime<Utc>,
    limit: usize,
) -> sqlx::Result<Vec<AdviceBatchRecord>> {
    let now_str = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let rows = sqlx::query(
        "SELECT * FROM inbox_advice_batches \
         WHERE status = 'pending_analysis' AND datetime(next_attempt_at) <= datetime(?) \
         ORDER BY created_at ASC LIMIT ?",
    )
    .bind(&now_str)
    .bind(limit as i64)
    .fetch_all(pool)
    .await?;

    Ok(rows.into_iter().filter_map(row_to_batch).collect())
}

/// 載入已到期的待送達批次（依建立時間升冪）。
pub async fn load_due_delivery_batches(
    pool: &SqlitePool,
    now: DateTime<Utc>,
    limit: usize,
) -> sqlx::Result<Vec<AdviceBatchRecord>> {
    let now_str = now.format("%Y-%m-%d %H:%M:%S").to_string();
    let rows = sqlx::query(
        "SELECT * FROM inbox_advice_batches \
         WHERE status = 'ready' AND datetime(next_attempt_at) <= datetime(?) \
         ORDER BY created_at ASC LIMIT ?",
    )
    .bind(&now_str)
    .bind(limit as i64)
    .fetch_all(pool)
    .await?;

    Ok(rows.into_iter().filter_map(row_to_batch).collect())
}

/// 將指定批次標記為 expired。
pub async fn mark_batch_expired(
    pool: &SqlitePool,
    batch_id: i64,
    reason: &str,
) -> sqlx::Result<()> {
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET status = 'expired', last_error = ?, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(reason)
    .bind(batch_id)
    .execute(pool)
    .await?;
    Ok(())
}

/// 檢查並標記逾期（>24小時）或設定不匹配（home 或白名單變更）的未送出批次。
pub async fn check_and_expire_batches(
    pool: &SqlitePool,
    now: DateTime<Utc>,
    current_home_chat_id: i64,
    current_home_thread_id: Option<i64>,
    whitelisted_chat_ids: &[i64],
) -> sqlx::Result<usize> {
    let cutoff = (now - Duration::hours(24))
        .format("%Y-%m-%d %H:%M:%S")
        .to_string();
    let rows = sqlx::query(
        "SELECT id, source_chat_id, home_chat_id, home_thread_id, created_at \
         FROM inbox_advice_batches \
         WHERE status IN ('pending_analysis', 'ready')",
    )
    .fetch_all(pool)
    .await?;

    let whitelist_set: HashSet<i64> = whitelisted_chat_ids.iter().copied().collect();
    let mut expired_count = 0;

    for row in rows {
        let id: i64 = row.get("id");
        let source_chat_id: i64 = row.get("source_chat_id");
        let home_chat_id: i64 = row.get("home_chat_id");
        let home_thread_id: Option<i64> = row.get("home_thread_id");
        let created_at: String = row.get("created_at");

        let mut expire_reason = None;
        if created_at < cutoff {
            expire_reason = Some("created over 24 hours ago without delivery");
        } else if home_chat_id != current_home_chat_id || home_thread_id != current_home_thread_id {
            expire_reason = Some("home destination changed");
        } else if !whitelist_set.contains(&source_chat_id) {
            expire_reason = Some("source chat removed from whitelist");
        }

        if let Some(reason) = expire_reason {
            mark_batch_expired(pool, id, reason).await?;
            expired_count += 1;
        }
    }

    Ok(expired_count)
}

/// 清理超過 30 天的終止狀態批次及關聯 inputs。
pub async fn prune_terminal_batches(
    pool: &SqlitePool,
    cutoff: DateTime<Utc>,
) -> sqlx::Result<usize> {
    let cutoff_str = cutoff.format("%Y-%m-%d %H:%M:%S").to_string();
    let mut tx = pool.begin().await?;

    // 刪除終止狀態（ignored, sent, failed, expired）且早於 cutoff 的批次
    let res = sqlx::query(
        "DELETE FROM inbox_advice_batches \
         WHERE status IN ('ignored', 'sent', 'failed', 'expired') \
           AND datetime(created_at) <= datetime(?)",
    )
    .bind(&cutoff_str)
    .execute(&mut *tx)
    .await?;

    // 清理孤立的 inputs（以防 foreign key cascade 關閉）
    sqlx::query(
        "DELETE FROM inbox_advice_inputs \
         WHERE batch_id NOT IN (SELECT id FROM inbox_advice_batches)",
    )
    .execute(&mut *tx)
    .await?;

    tx.commit().await?;
    Ok(res.rows_affected() as usize)
}

/// 補齊來源名稱；空白與缺值不覆寫已保存的名稱。
pub async fn set_source_titles(
    pool: &SqlitePool,
    id: i64,
    chat: Option<&str>,
    topic: Option<&str>,
) -> sqlx::Result<()> {
    sqlx::query("UPDATE inbox_advice_batches SET source_chat_title = COALESCE(NULLIF(trim(source_chat_title), ''), ?), source_thread_title = COALESCE(NULLIF(trim(source_thread_title), ''), ?) WHERE id = ?")
        .bind(chat.map(str::trim).filter(|s| !s.is_empty()))
        .bind(topic.map(str::trim).filter(|s| !s.is_empty()))
        .bind(id).execute(pool).await?;
    Ok(())
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AdviceActionResult {
    Ok,
    NotFound,
    InvalidState,
}

/// 寫入待辦 ref。只在 sent、未略過、未結束、且尚未有 ref 時成功。
pub async fn set_advice_todo_ref(pool: &SqlitePool, id: i64, todo_ref: &str) -> sqlx::Result<bool> {
    let result = sqlx::query(
        "UPDATE inbox_advice_batches \
         SET todo_ref = ?, updated_at = datetime('now') \
         WHERE id = ? AND status = 'sent' AND dismissed_at IS NULL \
           AND resolved_at IS NULL AND todo_ref IS NULL",
    )
    .bind(todo_ref)
    .bind(id)
    .execute(pool)
    .await?;
    Ok(result.rows_affected() == 1)
}

/// ready 或 sent 建議擁有的來源，含已略過與已結束的批次。
pub async fn list_surfaced_source_keys(
    pool: &SqlitePool,
) -> sqlx::Result<HashSet<(i64, String, i64)>> {
    let rows = sqlx::query(
        "SELECT i.source_chat_id, i.source_thread_key, i.source_message_id \
         FROM inbox_advice_inputs i \
         JOIN inbox_advice_batches b ON b.id = i.batch_id \
         WHERE b.status IN ('ready', 'sent')",
    )
    .fetch_all(pool)
    .await?;
    let mut keys = HashSet::new();
    for row in rows {
        keys.insert((
            row.get("source_chat_id"),
            row.get("source_thread_key"),
            row.get("source_message_id"),
        ));
    }
    Ok(keys)
}

/// 建議擁有的 inbound 來源裡 message id 最大的一則。`inbox_advice_inputs` 只記 inbound。
pub async fn latest_owned_inbound(
    pool: &SqlitePool,
    batch_id: i64,
) -> sqlx::Result<Option<SourceRef>> {
    let row = sqlx::query(
        "SELECT source_chat_id, source_thread_key, source_message_id \
         FROM inbox_advice_inputs \
         WHERE batch_id = ? \
         ORDER BY source_message_id DESC \
         LIMIT 1",
    )
    .bind(batch_id)
    .fetch_optional(pool)
    .await?;
    Ok(row.map(|row| SourceRef {
        chat_id: row.get("source_chat_id"),
        thread_key: row.get("source_thread_key"),
        message_id: row.get("source_message_id"),
    }))
}

/// 列出 status='sent'、尚未略過、且 resolved_at 為空的建議，依 sent_at 由新到舊。
pub async fn list_active_advice(pool: &SqlitePool) -> sqlx::Result<Vec<AdviceBatchRecord>> {
    let rows = sqlx::query(
        "SELECT * FROM inbox_advice_batches \
         WHERE status = 'sent' AND dismissed_at IS NULL AND resolved_at IS NULL \
         ORDER BY sent_at DESC, id DESC",
    )
    .fetch_all(pool)
    .await?;

    Ok(rows.into_iter().filter_map(row_to_batch).collect())
}

/// 略過建議（只允許 status='sent'、尚未略過、且 resolved_at 為空）。
pub async fn dismiss_advice(pool: &SqlitePool, id: i64) -> sqlx::Result<AdviceActionResult> {
    let batch = get_batch(pool, id).await?;
    let Some(batch) = batch else {
        return Ok(AdviceActionResult::NotFound);
    };
    if batch.status != AdviceBatchStatus::Sent
        || batch.dismissed_at.is_some()
        || batch.resolved_at.is_some()
    {
        return Ok(AdviceActionResult::InvalidState);
    }
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET dismissed_at = datetime('now'), updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(id)
    .execute(pool)
    .await?;
    Ok(AdviceActionResult::Ok)
}

/// 復原略過的建議（只允許 status='sent'、已略過、且 resolved_at 為空）。
pub async fn restore_advice(pool: &SqlitePool, id: i64) -> sqlx::Result<AdviceActionResult> {
    let batch = get_batch(pool, id).await?;
    let Some(batch) = batch else {
        return Ok(AdviceActionResult::NotFound);
    };
    if batch.status != AdviceBatchStatus::Sent
        || batch.dismissed_at.is_none()
        || batch.resolved_at.is_some()
    {
        return Ok(AdviceActionResult::InvalidState);
    }
    sqlx::query(
        "UPDATE inbox_advice_batches \
         SET dismissed_at = NULL, updated_at = datetime('now') \
         WHERE id = ?",
    )
    .bind(id)
    .execute(pool)
    .await?;
    Ok(AdviceActionResult::Ok)
}

#[cfg(test)]
pub mod tests {
    use super::*;
    use crate::db::store::Store;
    use sqlx::Row;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-advice-store-test-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("t.db");
        Store::connect(&path).await.unwrap()
    }

    #[tokio::test]
    async fn advice_duplicate_source_rejected_and_batch_resumed() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(100, None, 1);
        let s2 = SourceRef::new(100, None, 2);
        let sources = vec![s1.clone(), s2.clone()];

        let b1 = create_batch(pool, 100, "", "snapshot 1", -10, None, &sources, 2)
            .await
            .unwrap();
        assert!(b1.is_some());
        let batch_id = b1.unwrap();

        // 重複選入相同 source -> 交易回滾回傳 None
        let b2 = create_batch(
            pool,
            100,
            "",
            "snapshot 2",
            -10,
            None,
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap();
        assert!(b2.is_none());

        // 來源已被指派
        assert!(is_source_assigned(pool, &s1).await.unwrap());
        assert!(is_source_assigned(pool, &s2).await.unwrap());
        let unassigned = SourceRef::new(100, None, 3);
        assert!(!is_source_assigned(pool, &unassigned).await.unwrap());

        // 重啟載入批次狀態正常
        let loaded = get_batch(pool, batch_id)
            .await
            .unwrap()
            .expect("batch exists");
        assert_eq!(loaded.status, AdviceBatchStatus::PendingAnalysis);
        assert_eq!(loaded.input_snapshot, "snapshot 1");
    }

    #[tokio::test]
    async fn advice_skip_consumes_source_and_leaves_digest_untouched() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(200, Some("topic1"), 10);
        let b = create_batch(
            pool,
            200,
            "topic1",
            "snap",
            -10,
            Some(5),
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();

        record_analysis_skip(pool, b).await.unwrap();

        let loaded = get_batch(pool, b).await.unwrap().unwrap();
        assert_eq!(loaded.status, AdviceBatchStatus::Ignored);

        // 雖然 ignored，但來源仍被持有，不會再次被選入
        assert!(is_source_assigned(pool, &s1).await.unwrap());
        let dup = create_batch(
            pool,
            200,
            "topic1",
            "snap2",
            -10,
            Some(5),
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap();
        assert!(dup.is_none());
    }

    #[tokio::test]
    async fn advice_retry_limits() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(300, None, 1);
        let b = create_batch(
            pool,
            300,
            "",
            "snap",
            -10,
            None,
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();

        let analysis_now = Utc::now();
        assert!(
            reserve_analysis_attempt(pool, b, analysis_now, 3, 600)
                .await
                .unwrap()
        );
        let s_a1 = record_analysis_failure(pool, b, "err 1", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_a1, AdviceBatchStatus::PendingAnalysis);
        assert!(
            reserve_analysis_attempt(pool, b, analysis_now + Duration::minutes(10), 3, 600)
                .await
                .unwrap()
        );
        let s_a2 = record_analysis_failure(pool, b, "err 2", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_a2, AdviceBatchStatus::PendingAnalysis);
        // 第 3 次轉 failed
        assert!(
            reserve_analysis_attempt(pool, b, analysis_now + Duration::minutes(20), 3, 600)
                .await
                .unwrap()
        );
        let s_a3 = record_analysis_failure(pool, b, "err 3", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_a3, AdviceBatchStatus::Failed);

        let rec = get_batch(pool, b).await.unwrap().unwrap();
        assert_eq!(rec.analysis_attempts, 3);
        assert_eq!(rec.status, AdviceBatchStatus::Failed);

        // 測試送達失敗重試次數
        let s2 = SourceRef::new(300, None, 2);
        let b2 = create_batch(
            pool,
            300,
            "",
            "snap2",
            -10,
            None,
            std::slice::from_ref(&s2),
            s2.message_id,
        )
        .await
        .unwrap()
        .unwrap();
        record_analysis_success(pool, b2, r#"{"decision":"suggest"}"#)
            .await
            .unwrap();
        let ready_rec = get_batch(pool, b2).await.unwrap().unwrap();
        assert_eq!(ready_rec.status, AdviceBatchStatus::Ready);

        let now = Utc::now();
        assert!(
            reserve_delivery_attempt(pool, b2, now, 3, 600)
                .await
                .unwrap()
        );
        let s_d1 = record_delivery_failure(pool, b2, "send err 1", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_d1, AdviceBatchStatus::Ready);
        assert!(
            reserve_delivery_attempt(pool, b2, now + Duration::minutes(10), 3, 600)
                .await
                .unwrap()
        );
        let s_d2 = record_delivery_failure(pool, b2, "send err 2", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_d2, AdviceBatchStatus::Ready);
        assert!(
            reserve_delivery_attempt(pool, b2, now + Duration::minutes(20), 3, 600)
                .await
                .unwrap()
        );
        let s_d3 = record_delivery_failure(pool, b2, "send err 3", 3, 600)
            .await
            .unwrap();
        assert_eq!(s_d3, AdviceBatchStatus::Failed);

        let rec2 = get_batch(pool, b2).await.unwrap().unwrap();
        assert_eq!(rec2.delivery_attempts, 3);
    }

    #[tokio::test]
    async fn advice_busy_preserves_attempts() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(400, None, 1);
        let b = create_batch(
            pool,
            400,
            "",
            "snap",
            -10,
            None,
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();
        record_analysis_success(pool, b, "{}").await.unwrap();

        // 3 次 busy 不增加 delivery_attempts
        for _ in 0..3 {
            assert!(
                reserve_delivery_attempt(pool, b, Utc::now(), 3, 600)
                    .await
                    .unwrap()
            );
            record_delivery_busy(pool, b).await.unwrap();
        }

        let rec = get_batch(pool, b).await.unwrap().unwrap();
        assert_eq!(rec.delivery_attempts, 0);
        assert_eq!(rec.status, AdviceBatchStatus::Ready);
    }

    #[tokio::test]
    async fn advice_destination_change_expires() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(500, None, 1);
        let b = create_batch(
            pool,
            500,
            "",
            "snap",
            -10,
            None,
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();

        let now = Utc::now();
        // home_chat_id 變為 -20 -> expired
        let expired = check_and_expire_batches(pool, now, -20, None, &[500])
            .await
            .unwrap();
        assert_eq!(expired, 1);

        let rec = get_batch(pool, b).await.unwrap().unwrap();
        assert_eq!(rec.status, AdviceBatchStatus::Expired);
    }

    #[tokio::test]
    async fn advice_expiry_and_retention() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(600, None, 1);
        let b = create_batch(
            pool,
            600,
            "",
            "snap",
            -10,
            None,
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();

        // 手動將 created_at 改為 25 小時前
        let past = (Utc::now() - Duration::hours(25))
            .format("%Y-%m-%d %H:%M:%S")
            .to_string();
        sqlx::query("UPDATE inbox_advice_batches SET created_at = ? WHERE id = ?")
            .bind(&past)
            .bind(b)
            .execute(pool)
            .await
            .unwrap();

        let expired = check_and_expire_batches(pool, Utc::now(), -10, None, &[600])
            .await
            .unwrap();
        assert_eq!(expired, 1);

        let rec = get_batch(pool, b).await.unwrap().unwrap();
        assert_eq!(rec.status, AdviceBatchStatus::Expired);

        // 30 天清理
        let past_31d = Utc::now() - Duration::days(31);
        sqlx::query("UPDATE inbox_advice_batches SET created_at = ? WHERE id = ?")
            .bind(past_31d.format("%Y-%m-%d %H:%M:%S").to_string())
            .bind(b)
            .execute(pool)
            .await
            .unwrap();

        let pruned = prune_terminal_batches(pool, Utc::now() - Duration::days(30))
            .await
            .unwrap();
        assert_eq!(pruned, 1);
        assert!(get_batch(pool, b).await.unwrap().is_none());
        assert!(!is_source_assigned(pool, &s1).await.unwrap());
    }

    #[tokio::test]
    async fn advice_delivery_round_trip() {
        let store = temp_store().await;
        let pool = store.pool();

        let s1 = SourceRef::new(700, Some("topic7"), 77);
        let b = create_batch(
            pool,
            700,
            "topic7",
            "snap",
            -100,
            Some(42),
            std::slice::from_ref(&s1),
            s1.message_id,
        )
        .await
        .unwrap()
        .unwrap();
        record_analysis_success(pool, b, r#"{"decision":"suggest","summary":"test"}"#)
            .await
            .unwrap();
        record_delivery_success(pool, b, 8888).await.unwrap();

        // Exact match
        let found = find_advice_by_delivery(pool, -100, Some(42), 8888)
            .await
            .unwrap();
        assert!(found.is_some());
        assert_eq!(found.unwrap().id, b);

        // Wrong thread id
        let not_found = find_advice_by_delivery(pool, -100, Some(99), 8888)
            .await
            .unwrap();
        assert!(not_found.is_none());

        // Wrong chat id
        let not_found_chat = find_advice_by_delivery(pool, -999, Some(42), 8888)
            .await
            .unwrap();
        assert!(not_found_chat.is_none());
    }

    #[tokio::test]
    async fn resolved_advice_rejects_dismiss_and_restore() {
        let store = temp_store().await;
        let pool = store.pool();
        let source = SourceRef::new(-100, Some("42"), 500);
        let id = create_batch(
            pool,
            -100,
            "42",
            "snap",
            -10,
            None,
            std::slice::from_ref(&source),
            source.message_id,
        )
        .await
        .unwrap()
        .unwrap();
        record_analysis_success(pool, id, r#"{"decision":"suggest"}"#)
            .await
            .unwrap();
        record_delivery_success(pool, id, 20).await.unwrap();
        sqlx::query(
            "UPDATE inbox_advice_batches SET resolved_at = '2026-11-16 12:00:00' WHERE id = ?",
        )
        .bind(id)
        .execute(pool)
        .await
        .unwrap();

        assert_eq!(
            dismiss_advice(pool, id).await.unwrap(),
            AdviceActionResult::InvalidState
        );
        assert_eq!(
            restore_advice(pool, id).await.unwrap(),
            AdviceActionResult::InvalidState
        );

        let row =
            sqlx::query("SELECT dismissed_at, resolved_at FROM inbox_advice_batches WHERE id = ?")
                .bind(id)
                .fetch_one(pool)
                .await
                .unwrap();
        assert_eq!(row.get::<Option<String>, _>("dismissed_at"), None);
        assert_eq!(
            row.get::<Option<String>, _>("resolved_at"),
            Some("2026-11-16 12:00:00".to_string())
        );
    }

    async fn insert_sent_row(
        pool: &SqlitePool,
        id: i64,
        thread_key: &str,
        sent_at: &str,
        watermark: Option<i64>,
        dismissed_at: Option<&str>,
        resolved_at: Option<&str>,
    ) {
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
                home_chat_id, sent_message_id, sent_at, dismissed_at, resolved_at,
                reeval_watermark, created_at, updated_at
            ) VALUES (?, -100, ?, 'snap', ?, 'sent', -10, 1, ?, ?, ?, ?, ?, ?)",
        )
        .bind(id)
        .bind(thread_key)
        .bind(r#"{"decision":"suggest","summary":"s"}"#)
        .bind(sent_at)
        .bind(dismissed_at)
        .bind(resolved_at)
        .bind(watermark)
        .bind(sent_at)
        .bind(sent_at)
        .execute(pool)
        .await
        .unwrap();
    }

    #[tokio::test]
    async fn topic_group_is_newest_five_sent_suggestions_within_24_hours() {
        let store = temp_store().await;
        let pool = store.pool();
        let now = Utc::now();
        let stamp = |hours: i64| {
            (now - Duration::hours(hours))
                .format("%Y-%m-%d %H:%M:%S")
                .to_string()
        };
        let stale = stamp(30);
        let dismissed_sent = stamp(2);
        let resolved_sent = stamp(3);
        let older = stamp(5);
        let newer = stamp(1);

        insert_sent_row(pool, 10, "42", &stale, Some(100), None, None).await;
        assert!(
            list_topic_group(pool, -100, "42", now)
                .await
                .unwrap()
                .is_empty()
        );

        insert_sent_row(
            pool,
            11,
            "42",
            &dismissed_sent,
            Some(200),
            Some(&dismissed_sent),
            None,
        )
        .await;
        insert_sent_row(
            pool,
            12,
            "42",
            &resolved_sent,
            Some(300),
            None,
            Some(&resolved_sent),
        )
        .await;
        assert!(
            list_topic_group(pool, -100, "42", now)
                .await
                .unwrap()
                .is_empty()
        );

        insert_sent_row(pool, 13, "42", &older, Some(400), None, None).await;
        insert_sent_row(pool, 14, "42", &newer, Some(500), None, None).await;
        let group = list_topic_group(pool, -100, "42", now).await.unwrap();
        assert_eq!(group.iter().map(|b| b.id).collect::<Vec<_>>(), vec![14, 13]);
        assert_eq!(
            find_merge_target(pool, -100, "42", now)
                .await
                .unwrap()
                .map(|b| b.id),
            Some(14)
        );

        for hours in 6..=9 {
            insert_sent_row(
                pool,
                10 + hours,
                "42",
                &stamp(hours),
                Some(100 * hours),
                None,
                None,
            )
            .await;
        }
        let capped = list_topic_group(pool, -100, "42", now).await.unwrap();
        assert_eq!(capped.len(), 5);
        assert_eq!(
            capped.iter().map(|b| b.id).collect::<Vec<_>>(),
            vec![14, 13, 16, 17, 18]
        );

        let source = SourceRef::new(-100, Some("held"), 1);
        let held = create_batch(
            pool,
            -100,
            "held",
            "snap",
            -10,
            None,
            std::slice::from_ref(&source),
            1,
        )
        .await
        .unwrap()
        .unwrap();
        record_analysis_success(pool, held, r#"{"decision":"suggest","summary":"hold"}"#)
            .await
            .unwrap();
        assert!(topic_has_unsent_batch(pool, -100, "held").await.unwrap());
        assert!(!topic_has_unsent_batch(pool, -100, "42").await.unwrap());
    }

    #[tokio::test]
    async fn open_suggestions_keep_ten_newest_ready_or_recent_sent() {
        let store = temp_store().await;
        let pool = store.pool();
        let now = Utc::now();
        let stamp = |mins: i64| {
            (now - Duration::minutes(mins))
                .format("%Y-%m-%d %H:%M:%S")
                .to_string()
        };
        let recent = stamp(60);
        let stale = (now - Duration::days(8))
            .format("%Y-%m-%d %H:%M:%S")
            .to_string();
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
                input_snapshot, result_json, status, home_chat_id, sent_at, dismissed_at,
                resolved_at, created_at, updated_at
            ) VALUES (100, -100, '42', '舊群', '舊話題', 'snap', ?, 'sent', -10, ?, NULL, NULL, ?, ?)",
        )
        .bind(r#"{"summary":"八天前"}"#)
        .bind(&stale)
        .bind(&stale)
        .bind(&stale)
        .execute(pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
                home_chat_id, sent_at, dismissed_at, created_at, updated_at
            ) VALUES (101, -100, '', 'snap', ?, 'sent', -10, ?, ?, ?, ?)",
        )
        .bind(r#"{"summary":"已略過"}"#)
        .bind(&recent)
        .bind(&recent)
        .bind(&recent)
        .bind(&recent)
        .execute(pool)
        .await
        .unwrap();
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, source_thread_key, input_snapshot, result_json, status,
                home_chat_id, sent_at, resolved_at, created_at, updated_at
            ) VALUES (102, -100, '', 'snap', ?, 'sent', -10, ?, ?, ?, ?)",
        )
        .bind(r#"{"summary":"已結束"}"#)
        .bind(&recent)
        .bind(&recent)
        .bind(&recent)
        .bind(&recent)
        .execute(pool)
        .await
        .unwrap();
        for id in 1..=11 {
            let created = stamp(100 - i64::from(id));
            sqlx::query(
                "INSERT INTO inbox_advice_batches (
                    id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
                    input_snapshot, result_json, status, home_chat_id, created_at, updated_at
                ) VALUES (?, -100, '42', '客戶群', '報價', 'snap', ?, 'ready', -10, ?, ?)",
            )
            .bind(id)
            .bind(format!(r#"{{"summary":"摘要{id}"}}"#))
            .bind(&created)
            .bind(&created)
            .execute(pool)
            .await
            .unwrap();
        }
        let open = list_open_suggestions(pool, now).await.unwrap();
        assert_eq!(open.len(), 10);
        assert_eq!(
            open.iter().map(|item| item.id).collect::<Vec<_>>(),
            (2..=11).rev().collect::<Vec<_>>()
        );
        assert!(open.iter().all(|item| item.id < 100));
        assert_eq!(open[0].summary, "摘要11");
        assert_eq!(open[0].source_chat_title.as_deref(), Some("客戶群"));
        assert_eq!(open[0].source_thread_title.as_deref(), Some("報價"));
    }

    #[tokio::test]
    async fn todo_ref_writes_only_for_open_sent_advice() {
        let store = temp_store().await;
        let pool = store.pool();
        for (id, status, dismissed, resolved, existing) in [
            (1_i64, "pending_analysis", None, None, None),
            (2, "sent", Some("2026-11-18 00:00:00"), None, None),
            (3, "sent", None, Some("2026-11-18 00:00:00"), None),
            (4, "sent", None, None, Some("#1")),
            (5, "sent", None, None, None),
        ] {
            sqlx::query(
                "INSERT INTO inbox_advice_batches (
                    id, source_chat_id, source_thread_key, input_snapshot, status,
                    home_chat_id, dismissed_at, resolved_at, todo_ref
                ) VALUES (?, -100, '', 'snap', ?, -10, ?, ?, ?)",
            )
            .bind(id)
            .bind(status)
            .bind(dismissed)
            .bind(resolved)
            .bind(existing)
            .execute(pool)
            .await
            .unwrap();
        }
        assert!(!set_advice_todo_ref(pool, 1, "#9").await.unwrap());
        assert!(!set_advice_todo_ref(pool, 2, "#9").await.unwrap());
        assert!(!set_advice_todo_ref(pool, 3, "#9").await.unwrap());
        assert!(!set_advice_todo_ref(pool, 4, "#9").await.unwrap());
        assert!(set_advice_todo_ref(pool, 5, "#9").await.unwrap());
        assert!(!set_advice_todo_ref(pool, 5, "#10").await.unwrap());
        let saved = get_batch(pool, 5).await.unwrap().unwrap();
        assert_eq!(saved.todo_ref.as_deref(), Some("#9"));
    }

    #[tokio::test]
    async fn surfaced_sources_are_ready_or_sent_including_closed() {
        let store = temp_store().await;
        let pool = store.pool();
        for (id, status) in [
            (1_i64, "pending_analysis"),
            (2, "ignored"),
            (3, "failed"),
            (4, "expired"),
            (5, "ready"),
            (6, "sent"),
            (7, "sent"),
        ] {
            sqlx::query(
                "INSERT INTO inbox_advice_batches (
                    id, source_chat_id, source_thread_key, input_snapshot, status, home_chat_id,
                    dismissed_at, resolved_at
                ) VALUES (?, -100, '42', 'snap', ?, -10, ?, ?)",
            )
            .bind(id)
            .bind(status)
            .bind(if id == 6 {
                Some("2026-11-18 00:00:00")
            } else {
                None
            })
            .bind(if id == 7 {
                Some("2026-11-18 00:00:00")
            } else {
                None
            })
            .execute(pool)
            .await
            .unwrap();
            sqlx::query(
                "INSERT INTO inbox_advice_inputs (
                    batch_id, source_chat_id, source_thread_key, source_message_id
                ) VALUES (?, -100, '42', ?)",
            )
            .bind(id)
            .bind(1000 + id)
            .execute(pool)
            .await
            .unwrap();
        }
        let keys = list_surfaced_source_keys(pool).await.unwrap();
        assert!(keys.contains(&(-100, "42".into(), 1005)));
        assert!(keys.contains(&(-100, "42".into(), 1006)));
        assert!(keys.contains(&(-100, "42".into(), 1007)));
        for id in 1..=4 {
            assert!(!keys.contains(&(-100, "42".into(), 1000 + id)));
        }
        let latest = latest_owned_inbound(pool, 7).await.unwrap().unwrap();
        assert_eq!(latest.message_id, 1007);
    }
}
