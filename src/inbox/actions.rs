//! 共用收件匣候選與建議處理動作（Telegram 按鈕與設定 API 共用）。

use std::path::PathBuf;
use std::sync::Arc;

use sqlx::SqlitePool;

use crate::agents::base::McpServerRef;
use crate::chat::telegram::InboxActionResult;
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
}
