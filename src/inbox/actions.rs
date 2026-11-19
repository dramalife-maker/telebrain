//! 共用收件匣候選與建議處理動作（Telegram 按鈕與設定 API 共用）。

use std::path::PathBuf;
use std::sync::Arc;

use sqlx::SqlitePool;

use crate::agents::base::McpServerRef;
use crate::chat::telegram::{
    AdviceAcceptOutcome, AdviceCallbackAction, AdviceCallbackReply, AdvicePressState,
    InboxActionResult, advice_callback_reply, advice_done_reply,
};
use crate::config::TodoDestination;
use crate::db::userdata::UserDataStore;
use crate::inbox::candidate_store::{self, CandidateRecord, CandidateStatus};
use crate::inbox::confirm::{self, MarkOutcome};
use crate::inbox::sink::{McpAgentSink, MytodoSink};
use crate::inbox::store::find_record;

#[derive(Debug, Clone, PartialEq, Eq)]
pub enum RestoreOutcome {
    Ok,
    NotFound,
    NotDismissed,
}

pub struct InboxActions {
    inbox_root: PathBuf,
    pool: SqlitePool,
    userdata: Arc<UserDataStore>,
    todo_destination: TodoDestination,
    todo_cwd: String,
    agent_name: String,
    todo_mcp_name: String,
    todo_mcp_url: String,
    todo_mcp_token: String,
    todo_instruction: String,
}

impl InboxActions {
    #[allow(clippy::too_many_arguments)]
    pub fn new(
        inbox_root: PathBuf,
        pool: SqlitePool,
        userdata: Arc<UserDataStore>,
        todo_destination: TodoDestination,
        todo_cwd: String,
        agent_name: String,
        todo_mcp_name: String,
        todo_mcp_url: String,
        todo_mcp_token: String,
        todo_instruction: String,
    ) -> Self {
        Self {
            inbox_root,
            pool,
            userdata,
            todo_destination,
            todo_cwd,
            agent_name,
            todo_mcp_name,
            todo_mcp_url,
            todo_mcp_token,
            todo_instruction,
        }
    }

    pub fn pool(&self) -> &SqlitePool {
        &self.pool
    }

    pub fn inbox_root(&self) -> &std::path::Path {
        &self.inbox_root
    }

    pub async fn get_candidate(&self, id: i64) -> sqlx::Result<Option<CandidateRecord>> {
        candidate_store::get_candidate_by_id(&self.pool, id).await
    }

    pub async fn add(
        &self,
        chat_id: i64,
        thread_id: Option<&str>,
        message_id: i64,
    ) -> InboxActionResult {
        let thread_key = thread_id.unwrap_or("");
        if let Ok(Some(cand)) =
            candidate_store::get_candidate_by_key(&self.pool, chat_id, thread_key, message_id).await
            && cand.status != CandidateStatus::Pending
        {
            return InboxActionResult::AlreadyProcessed;
        }

        let Some(rec) = find_record(&self.inbox_root, chat_id, thread_id, message_id) else {
            return InboxActionResult::NotFound;
        };
        let chat_title = rec
            .chat_title
            .clone()
            .unwrap_or_else(|| rec.chat_id.to_string());
        let thread_title = rec.thread_title.clone().unwrap_or_else(|| "—".to_string());

        let outcome = match self.todo_destination {
            TodoDestination::Mytodo => {
                let sink = MytodoSink::new(self.userdata.clone());
                confirm::confirm_add(&self.inbox_root, &rec, &chat_title, &thread_title, &sink)
                    .await
            }
            TodoDestination::McpAgent => {
                match McpAgentSink::from_agent(
                    &self.pool,
                    &self.agent_name,
                    self.todo_cwd.clone(),
                    McpServerRef {
                        name: self.todo_mcp_name.clone(),
                        url: self.todo_mcp_url.clone(),
                        token: self.todo_mcp_token.clone(),
                    },
                    self.todo_instruction.clone(),
                )
                .await
                {
                    Ok(sink) => {
                        confirm::confirm_add(
                            &self.inbox_root,
                            &rec,
                            &chat_title,
                            &thread_title,
                            &sink,
                        )
                        .await
                    }
                    Err(reason) => {
                        return InboxActionResult::Failed { reason };
                    }
                }
            }
        };

        match outcome {
            Ok((MarkOutcome::Updated, Some(todo_ref))) => {
                let _ = candidate_store::set_candidate_status_by_key(
                    &self.pool,
                    chat_id,
                    thread_key,
                    message_id,
                    CandidateStatus::Captured,
                    Some(&todo_ref),
                )
                .await;
                InboxActionResult::Added { r#ref: todo_ref }
            }
            Ok((MarkOutcome::Updated, None)) => InboxActionResult::Failed {
                reason: "todo 未回傳 ref".into(),
            },
            Ok((MarkOutcome::AlreadyProcessed, _)) => InboxActionResult::AlreadyProcessed,
            Ok((MarkOutcome::InFlight, _)) => InboxActionResult::Processing,
            Ok((MarkOutcome::NotFound, _)) => InboxActionResult::NotFound,
            Err(reason) => InboxActionResult::Failed { reason },
        }
    }

    pub async fn dismiss(
        &self,
        chat_id: i64,
        thread_id: Option<&str>,
        message_id: i64,
    ) -> InboxActionResult {
        let thread_key = thread_id.unwrap_or("");
        if let Ok(Some(cand)) =
            candidate_store::get_candidate_by_key(&self.pool, chat_id, thread_key, message_id).await
            && cand.status != CandidateStatus::Pending
        {
            return InboxActionResult::AlreadyProcessed;
        }

        match confirm::confirm_dismiss(&self.inbox_root, chat_id, thread_id, message_id) {
            Ok(MarkOutcome::Updated) => {
                let _ = candidate_store::set_candidate_status_by_key(
                    &self.pool,
                    chat_id,
                    thread_key,
                    message_id,
                    CandidateStatus::Dismissed,
                    None,
                )
                .await;
                InboxActionResult::Dismissed
            }
            Ok(MarkOutcome::AlreadyProcessed) => InboxActionResult::AlreadyProcessed,
            Ok(MarkOutcome::NotFound) => InboxActionResult::NotFound,
            Ok(MarkOutcome::InFlight) => InboxActionResult::Processing,
            Err(reason) => InboxActionResult::Failed { reason },
        }
    }

    pub async fn restore_candidate(&self, candidate_id: i64) -> RestoreOutcome {
        let cand = match candidate_store::get_candidate_by_id(&self.pool, candidate_id).await {
            Ok(Some(c)) => c,
            Ok(None) => return RestoreOutcome::NotFound,
            Err(_) => return RestoreOutcome::NotFound,
        };

        if cand.status != CandidateStatus::Dismissed {
            return RestoreOutcome::NotDismissed;
        }

        let thread_id = if cand.thread_key.is_empty() {
            None
        } else {
            Some(cand.thread_key.as_str())
        };

        let _ = confirm::clear_status(&self.inbox_root, cand.chat_id, thread_id, cand.message_id);
        let _ = candidate_store::set_candidate_status_by_id(
            &self.pool,
            candidate_id,
            CandidateStatus::Pending,
            None,
        )
        .await;

        RestoreOutcome::Ok
    }

    /// 把建議的最新 inbound 來源加入待辦，並在成功時寫入 `todo_ref`。
    ///
    /// 已有 `todo_ref` 回 `AlreadyAdded` 且不再呼叫 sink。sink 失敗不寫 `todo_ref`。
    pub async fn accept_advice(&self, id: i64) -> Result<AdviceAcceptOutcome, sqlx::Error> {
        let Some(batch) = crate::inbox::advice_store::get_batch(&self.pool, id).await? else {
            return Ok(AdviceAcceptOutcome::NotFound);
        };
        if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent
            || batch.dismissed_at.is_some()
            || batch.resolved_at.is_some()
        {
            return Ok(AdviceAcceptOutcome::InvalidState);
        }
        if let Some(todo_ref) = batch.todo_ref {
            return Ok(AdviceAcceptOutcome::AlreadyAdded { r#ref: todo_ref });
        }
        let Some(source) = crate::inbox::advice_store::latest_owned_inbound(&self.pool, id).await?
        else {
            return Ok(AdviceAcceptOutcome::NoSource);
        };
        let thread_id = if source.thread_key.is_empty() {
            None
        } else {
            Some(source.thread_key.as_str())
        };
        match self.add(source.chat_id, thread_id, source.message_id).await {
            InboxActionResult::Added { r#ref } => {
                let wrote =
                    crate::inbox::advice_store::set_advice_todo_ref(&self.pool, id, &r#ref).await?;
                if wrote {
                    Ok(AdviceAcceptOutcome::Added { r#ref })
                } else {
                    Ok(AdviceAcceptOutcome::InvalidState)
                }
            }
            InboxActionResult::Processing => Ok(AdviceAcceptOutcome::Processing),
            InboxActionResult::Failed { reason } => Ok(AdviceAcceptOutcome::Failed { reason }),
            InboxActionResult::NotFound => Ok(AdviceAcceptOutcome::SourceMissing),
            InboxActionResult::AlreadyProcessed | InboxActionResult::Dismissed => {
                Ok(AdviceAcceptOutcome::InvalidState)
            }
        }
    }

    /// 狀態按鈕只看目前建議，不加入待辦。
    pub async fn advice_press_state(&self, id: i64) -> Result<AdvicePressState, sqlx::Error> {
        let Some(batch) = crate::inbox::advice_store::get_batch(&self.pool, id).await? else {
            return Ok(AdvicePressState::Missing);
        };
        if batch.status != crate::inbox::advice_store::AdviceBatchStatus::Sent
            || batch.dismissed_at.is_some()
            || batch.resolved_at.is_some()
        {
            return Ok(AdvicePressState::Inactive);
        }
        if let Some(todo_ref) = batch.todo_ref {
            return Ok(AdvicePressState::Added { todo_ref });
        }
        Ok(AdvicePressState::Open)
    }

    /// 建議按鈕必須按在該建議的主場通知上。不符時不加入待辦。
    pub async fn answer_advice_press(
        &self,
        advice_id: i64,
        action: AdviceCallbackAction,
        message_chat_id: i64,
        message_id: i64,
    ) -> AdviceCallbackReply {
        let matches = match self
            .advice_notice_matches(advice_id, message_chat_id, message_id)
            .await
        {
            Ok(matches) => matches,
            Err(err) => return advice_press_failure(&err.to_string()),
        };
        if !matches {
            return AdviceCallbackReply {
                text: "這個按鈕已失效".into(),
                show_alert: false,
                keyboard: None,
            };
        }
        match action {
            AdviceCallbackAction::Done => match self.advice_press_state(advice_id).await {
                Ok(state) => advice_done_reply(advice_id, &state),
                Err(err) => advice_press_failure(&err.to_string()),
            },
            AdviceCallbackAction::Add => match self.accept_advice(advice_id).await {
                Ok(AdviceAcceptOutcome::Failed { reason }) => advice_press_failure(&reason),
                Ok(outcome) => advice_callback_reply(advice_id, &outcome),
                Err(err) => advice_press_failure(&err.to_string()),
            },
        }
    }

    async fn advice_notice_matches(
        &self,
        advice_id: i64,
        message_chat_id: i64,
        message_id: i64,
    ) -> Result<bool, sqlx::Error> {
        let Some(batch) = crate::inbox::advice_store::get_batch(&self.pool, advice_id).await?
        else {
            return Ok(false);
        };
        Ok(batch.home_chat_id == message_chat_id && batch.sent_message_id == Some(message_id))
    }
}

fn advice_press_failure(reason: &str) -> AdviceCallbackReply {
    AdviceCallbackReply {
        text: crate::chat::telegram::visible_callback_failure(reason),
        show_alert: true,
        keyboard: None,
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;
    use crate::inbox::candidate_store::{NewCandidate, get_candidate_by_key, upsert_candidate};
    use crate::inbox::record::{Direction, InboxRecord};
    use crate::inbox::runtime::inbox_root;
    use crate::inbox::store::append_record;

    async fn setup_test_env() -> (PathBuf, InboxActions) {
        let dir = std::env::temp_dir().join(format!("tb-actions-test-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&dir).unwrap();
        let db_path = dir.join("test.db");
        let store = Store::connect(&db_path).await.unwrap();
        let userdata = Arc::new(UserDataStore::new(store.pool().clone()));
        let root = inbox_root(&dir);
        let actions = InboxActions::new(
            root.clone(),
            store.pool().clone(),
            userdata,
            TodoDestination::Mytodo,
            dir.to_string_lossy().into_owned(),
            "claude-code".into(),
            String::new(),
            String::new(),
            String::new(),
            String::new(),
        );
        (root, actions)
    }

    #[tokio::test]
    async fn handled_in_telegram_then_on_panel_syncs_status() {
        let (root, actions) = setup_test_env().await;

        let rec = InboxRecord {
            message_id: 101,
            chat_id: 500,
            thread_id: Some("topic1".into()),
            direction: Direction::In,
            from: Some("Alice".into()),
            date: "2026-11-14T10:00:00Z".into(),
            chat_title: Some("Group A".into()),
            thread_title: Some("Topic A".into()),
            text: Some("買咖啡".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        let cand = NewCandidate {
            chat_id: 500,
            thread_key: "topic1",
            message_id: 101,
            label: "任務一",
            chat_title: Some("Group A"),
            thread_title: Some("Topic A"),
            message_date: Some("2026-11-14T10:00:00Z"),
            text: "買咖啡",
        };
        upsert_candidate(actions.pool(), &cand).await.unwrap();

        // 1. 在 Telegram 按下「加入待辦」
        let res = actions.add(500, Some("topic1"), 101).await;
        match res {
            InboxActionResult::Added { r#ref } => {
                assert!(!r#ref.is_empty());
            }
            other => panic!("expected Added, got {other:?}"),
        }

        // 檢查 DB 中的候選已變為 captured
        let db_cand = get_candidate_by_key(actions.pool(), 500, "topic1", 101)
            .await
            .unwrap()
            .expect("candidate in db");
        assert_eq!(db_cand.status, CandidateStatus::Captured);

        // 2. 隨後在控制台按下「略過」-> 應判定已處理過
        let panel_dismiss = actions.dismiss(500, Some("topic1"), 101).await;
        assert_eq!(panel_dismiss, InboxActionResult::AlreadyProcessed);
    }

    #[tokio::test]
    async fn restore_dismissed_candidate_allows_adding() {
        let (root, actions) = setup_test_env().await;

        let rec = InboxRecord {
            message_id: 202,
            chat_id: 600,
            thread_id: None,
            direction: Direction::In,
            from: Some("Bob".into()),
            date: "2026-11-14T11:00:00Z".into(),
            chat_title: Some("Group B".into()),
            thread_title: None,
            text: Some("開會紀錄".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        let cand = NewCandidate {
            chat_id: 600,
            thread_key: "",
            message_id: 202,
            label: "任務二",
            chat_title: Some("Group B"),
            thread_title: None,
            message_date: Some("2026-11-14T11:00:00Z"),
            text: "開會紀錄",
        };
        upsert_candidate(actions.pool(), &cand).await.unwrap();

        // 略過候選
        let dismiss_res = actions.dismiss(600, None, 202).await;
        assert_eq!(dismiss_res, InboxActionResult::Dismissed);

        let cand_row = get_candidate_by_key(actions.pool(), 600, "", 202)
            .await
            .unwrap()
            .unwrap();
        assert_eq!(cand_row.status, CandidateStatus::Dismissed);

        // 控制台復原候選
        let restore_res = actions.restore_candidate(cand_row.id).await;
        assert_eq!(restore_res, RestoreOutcome::Ok);

        let restored_cand = get_candidate_by_key(actions.pool(), 600, "", 202)
            .await
            .unwrap()
            .unwrap();
        assert_eq!(restored_cand.status, CandidateStatus::Pending);

        // 復原後 Telegram 可以再次加入待辦
        let add_res = actions.add(600, None, 202).await;
        match add_res {
            InboxActionResult::Added { .. } => {}
            other => panic!("expected Added after restore, got {other:?}"),
        }
    }

    #[tokio::test]
    async fn legacy_button_without_candidate_row_updates_jsonl() {
        let (root, actions) = setup_test_env().await;

        let rec = InboxRecord {
            message_id: 303,
            chat_id: 700,
            thread_id: None,
            direction: Direction::In,
            from: Some("Carol".into()),
            date: "2026-11-14T12:00:00Z".into(),
            chat_title: Some("Group C".into()),
            thread_title: None,
            text: Some("舊訊息".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        // 無 inbox_candidates 列
        let dismiss_res = actions.dismiss(700, None, 303).await;
        assert_eq!(dismiss_res, InboxActionResult::Dismissed);

        let raw = find_record(&root, 700, None, 303).expect("record found");
        assert_eq!(raw.status.as_deref(), Some("dismissed"));
    }

    fn inbound(chat_id: i64, thread: Option<&str>, message_id: i64, text: &str) -> InboxRecord {
        InboxRecord {
            message_id,
            chat_id,
            thread_id: thread.map(str::to_string),
            direction: Direction::In,
            from: Some("vendor".into()),
            date: "2026-11-18T01:00:00Z".into(),
            chat_title: Some("客戶群".into()),
            thread_title: thread.map(|_| "權限".into()),
            text: Some(text.into()),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    async fn insert_sent_advice(
        pool: &SqlitePool,
        id: i64,
        chat_id: i64,
        thread_key: &str,
        messages: &[i64],
    ) {
        sqlx::query(
            "INSERT INTO inbox_advice_batches (
                id, source_chat_id, source_thread_key, source_chat_title, source_thread_title,
                input_snapshot, result_json, status, home_chat_id, sent_at
            ) VALUES (?, ?, ?, '客戶群', '權限', 'snap', ?, 'sent', -100, datetime('now'))",
        )
        .bind(id)
        .bind(chat_id)
        .bind(thread_key)
        .bind(r#"{"summary":"登入","facts":[],"questions":[],"next_step":"看錯誤"}"#)
        .execute(pool)
        .await
        .unwrap();
        for message_id in messages {
            sqlx::query(
                "INSERT INTO inbox_advice_inputs (
                    batch_id, source_chat_id, source_thread_key, source_message_id
                ) VALUES (?, ?, ?, ?)",
            )
            .bind(id)
            .bind(chat_id)
            .bind(thread_key)
            .bind(message_id)
            .execute(pool)
            .await
            .unwrap();
        }
    }

    #[tokio::test]
    async fn accept_advice_adds_latest_source_and_persists_ref() {
        let (root, actions) = setup_test_env().await;
        append_record(&root, &inbound(-1002809753968, Some("10"), 16728, "較早")).unwrap();
        append_record(
            &root,
            &inbound(-1002809753968, Some("10"), 16741, "最新來源"),
        )
        .unwrap();
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[16728, 16741]).await;

        let outcome = actions.accept_advice(70).await.unwrap();
        let AdviceAcceptOutcome::Added { r#ref } = outcome else {
            panic!("expected Added, got {outcome:?}");
        };
        assert!(!r#ref.is_empty());
        let saved = crate::inbox::advice_store::get_batch(actions.pool(), 70)
            .await
            .unwrap()
            .unwrap();
        assert_eq!(saved.todo_ref.as_deref(), Some(r#ref.as_str()));
        let content: String =
            sqlx::query_scalar("SELECT content FROM todos ORDER BY id DESC LIMIT 1")
                .fetch_one(actions.pool())
                .await
                .unwrap();
        assert!(content.contains("id: -1002809753968:10:16741"), "{content}");
        assert!(
            !content.contains("id: -1002809753968:10:16728"),
            "{content}"
        );
    }

    #[tokio::test]
    async fn accept_advice_already_added_does_not_add_again() {
        let (root, actions) = setup_test_env().await;
        append_record(
            &root,
            &inbound(-1002809753968, Some("10"), 16741, "最新來源"),
        )
        .unwrap();
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[16741]).await;
        sqlx::query("UPDATE inbox_advice_batches SET todo_ref = '42' WHERE id = 70")
            .execute(actions.pool())
            .await
            .unwrap();
        let before: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(actions.pool())
            .await
            .unwrap();

        let outcome = actions.accept_advice(70).await.unwrap();
        assert_eq!(
            outcome,
            AdviceAcceptOutcome::AlreadyAdded { r#ref: "42".into() }
        );
        let after: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(actions.pool())
            .await
            .unwrap();
        assert_eq!(after, before);
    }

    #[tokio::test]
    async fn accept_advice_resolved_is_invalid_state() {
        let (_root, actions) = setup_test_env().await;
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[16741]).await;
        sqlx::query("UPDATE inbox_advice_batches SET resolved_at = datetime('now') WHERE id = 70")
            .execute(actions.pool())
            .await
            .unwrap();
        let outcome = actions.accept_advice(70).await.unwrap();
        assert_eq!(outcome, AdviceAcceptOutcome::InvalidState);
    }

    #[tokio::test]
    async fn accept_advice_without_source_is_no_source() {
        let (_root, actions) = setup_test_env().await;
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[]).await;
        let outcome = actions.accept_advice(70).await.unwrap();
        assert_eq!(outcome, AdviceAcceptOutcome::NoSource);
    }

    #[tokio::test]
    async fn accept_advice_unknown_is_not_found() {
        let (_root, actions) = setup_test_env().await;
        let outcome = actions.accept_advice(999).await.unwrap();
        assert_eq!(outcome, AdviceAcceptOutcome::NotFound);
    }

    #[tokio::test]
    async fn accept_advice_missing_record_is_source_missing() {
        let (_root, actions) = setup_test_env().await;
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[16741]).await;
        let outcome = actions.accept_advice(70).await.unwrap();
        assert_eq!(outcome, AdviceAcceptOutcome::SourceMissing);
    }

    #[tokio::test]
    async fn accept_advice_sink_failure_does_not_write_ref() {
        let db_dir = std::env::temp_dir().join(format!("tb-actions-fail-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&db_dir).unwrap();
        let db_path = db_dir.join("test.db");
        let store = crate::db::store::Store::connect(&db_path).await.unwrap();
        let userdata = Arc::new(UserDataStore::new(store.pool().clone()));
        let inbox = inbox_root(&db_dir);
        std::fs::create_dir_all(&inbox).unwrap();
        let actions = InboxActions::new(
            inbox.clone(),
            store.pool().clone(),
            userdata,
            TodoDestination::McpAgent,
            db_dir.to_string_lossy().into_owned(),
            "nonexistent-sink-agent".into(),
            "fake-mcp".into(),
            "http://127.0.0.1:9".into(),
            "fake-token".into(),
            "instruction".into(),
        );
        append_record(
            &inbox,
            &inbound(-1002809753968, Some("10"), 16741, "最新來源"),
        )
        .unwrap();
        insert_sent_advice(actions.pool(), 70, -1002809753968, "10", &[16741]).await;

        let outcome = actions.accept_advice(70).await.unwrap();
        let AdviceAcceptOutcome::Failed { reason } = outcome else {
            panic!("expected Failed, got {outcome:?}");
        };
        assert!(!reason.is_empty());
        let saved = crate::inbox::advice_store::get_batch(actions.pool(), 70)
            .await
            .unwrap()
            .unwrap();
        assert!(saved.todo_ref.is_none());
    }

    #[tokio::test]
    async fn accept_advice_while_inflight_is_processing() {
        use crate::inbox::sink::TodoSink;
        use async_trait::async_trait;
        use std::sync::atomic::{AtomicUsize, Ordering};

        struct HoldSink {
            calls: AtomicUsize,
            release: tokio::sync::Mutex<Option<tokio::sync::oneshot::Receiver<()>>>,
        }

        #[async_trait]
        impl TodoSink for HoldSink {
            async fn add(&self, _: &InboxRecord, _: &str) -> Result<String, String> {
                self.calls.fetch_add(1, Ordering::SeqCst);
                if let Some(rx) = self.release.lock().await.take() {
                    let _ = rx.await;
                }
                Ok("held".into())
            }
        }

        let (root, actions) = setup_test_env().await;
        let message_id = 900_000 + (uuid::Uuid::new_v4().as_u128() % 50_000) as i64;
        let rec = inbound(424242, None, message_id, "處理中");
        append_record(&root, &rec).unwrap();
        insert_sent_advice(actions.pool(), 71, 424242, "", &[message_id]).await;
        let (tx, rx) = tokio::sync::oneshot::channel();
        let sink = Arc::new(HoldSink {
            calls: AtomicUsize::new(0),
            release: tokio::sync::Mutex::new(Some(rx)),
        });
        let held = {
            let root = root.clone();
            let rec = rec.clone();
            let sink = sink.clone();
            tokio::spawn(async move {
                crate::inbox::confirm::confirm_add(&root, &rec, "客戶群", "—", sink.as_ref()).await
            })
        };
        while sink.calls.load(Ordering::SeqCst) == 0 {
            tokio::task::yield_now().await;
        }
        let outcome = actions.accept_advice(71).await.unwrap();
        assert_eq!(outcome, AdviceAcceptOutcome::Processing);
        let _ = tx.send(());
        let _ = held.await;
    }

    async fn advice_with_notice(
        actions: &InboxActions,
        root: &std::path::Path,
        id: i64,
        sent_message_id: i64,
        source_message_id: i64,
    ) {
        append_record(
            root,
            &inbound(-1002809753968, Some("10"), source_message_id, "來源"),
        )
        .unwrap();
        insert_sent_advice(
            actions.pool(),
            id,
            -1002809753968,
            "10",
            &[source_message_id],
        )
        .await;
        sqlx::query(
            "UPDATE inbox_advice_batches SET home_chat_id = -100, sent_message_id = ? WHERE id = ?",
        )
        .bind(sent_message_id)
        .bind(id)
        .execute(actions.pool())
        .await
        .unwrap();
    }

    #[tokio::test]
    async fn forged_advice_callback_does_not_add() {
        let (root, actions) = setup_test_env().await;
        advice_with_notice(&actions, &root, 63, 900, 16700).await;
        advice_with_notice(&actions, &root, 70, 901, 16741).await;
        let before: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(actions.pool())
            .await
            .unwrap();
        let reply = actions
            .answer_advice_press(70, AdviceCallbackAction::Add, -100, 900)
            .await;
        assert_eq!(reply.text, "這個按鈕已失效");
        let after: i64 = sqlx::query_scalar("SELECT COUNT(*) FROM todos")
            .fetch_one(actions.pool())
            .await
            .unwrap();
        assert_eq!(after, before);
        let saved = crate::inbox::advice_store::get_batch(actions.pool(), 70)
            .await
            .unwrap()
            .unwrap();
        assert!(saved.todo_ref.is_none());
    }

    #[tokio::test]
    async fn allowed_advice_notice_still_adds() {
        let (root, actions) = setup_test_env().await;
        advice_with_notice(&actions, &root, 63, 900, 16741).await;
        let reply = actions
            .answer_advice_press(63, AdviceCallbackAction::Add, -100, 900)
            .await;
        assert!(reply.text.starts_with("已加入待辦 "));
        let saved = crate::inbox::advice_store::get_batch(actions.pool(), 63)
            .await
            .unwrap()
            .unwrap();
        assert!(saved.todo_ref.is_some());
    }

    #[tokio::test]
    async fn sink_error_text_stays_out_of_the_callback_answer() {
        let db_dir =
            std::env::temp_dir().join(format!("tb-actions-guard-{}", uuid::Uuid::new_v4()));
        std::fs::create_dir_all(&db_dir).unwrap();
        let store = crate::db::store::Store::connect(&db_dir.join("test.db"))
            .await
            .unwrap();
        let inbox = inbox_root(&db_dir);
        std::fs::create_dir_all(&inbox).unwrap();
        let actions = InboxActions::new(
            inbox.clone(),
            store.pool().clone(),
            Arc::new(UserDataStore::new(store.pool().clone())),
            TodoDestination::McpAgent,
            db_dir.to_string_lossy().into_owned(),
            "secret-sink-agent".into(),
            "fake-mcp".into(),
            "http://127.0.0.1:9".into(),
            "fake-token".into(),
            "instruction".into(),
        );
        advice_with_notice(&actions, &inbox, 63, 900, 16741).await;
        let reply = actions
            .answer_advice_press(63, AdviceCallbackAction::Add, -100, 900)
            .await;
        assert_eq!(reply.text, "加入待辦失敗，請到控制台查看");
        assert!(!reply.text.contains("secret-sink-agent"));
        let saved = crate::inbox::advice_store::get_batch(actions.pool(), 63)
            .await
            .unwrap()
            .unwrap();
        assert!(saved.todo_ref.is_none());
    }
}
