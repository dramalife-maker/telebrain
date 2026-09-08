//! 生產用 `RequestClassifier`：每次判定開一個獨立、短生命週期 ACP session
//! （`SessionMode::Bypass`，與 scheduler／followup 無人值守路徑相同；不掛 MCP tool、不徵詢任何權限），問完即關。
//!
//! 刻意不經過 `SessionRegistry`／`brain.rs` 管理的日常對話 session，也不把
//! inbox 原文 append 進那個 transcript——每次呼叫都是全新、互相獨立的
//! session，用完即丟。Agent／profile 名稱沿用 DB `agents` 表既有列，走與
//! `scheduler::run_agent` 相同的 `resolve_enabled_agent` 解析路徑；呼叫端在
//! 建構時指定要用哪個 agent name（不與日常 brain agent 共用同一個 session）。

use std::sync::{Arc, Mutex};

use async_trait::async_trait;
use sqlx::sqlite::SqlitePool;

use crate::agents::base::{
    AgentEvent, EventSink, OpenSessionOptions, PermissionAsk, PermissionGate, SessionMode,
};
use crate::agents::resolve::resolve_enabled_agent;
use crate::inbox::candidates::RequestClassifier;
use crate::inbox::record::InboxRecord;

struct TranscriptSink {
    transcript: Arc<Mutex<Vec<String>>>,
}

#[async_trait]
impl EventSink for TranscriptSink {
    async fn on_event(&self, event: AgentEvent) {
        if let AgentEvent::TextChunk { text } = event {
            self.transcript.lock().unwrap().push(text);
        }
    }
}

/// 分類呼叫不執行任何工具，權限徵詢一律拒絕（理論上不會被問到）。
struct DenyAllPermissions;

#[async_trait]
impl PermissionGate for DenyAllPermissions {
    async fn on_permission(&self, _ask: PermissionAsk) -> bool {
        false
    }
}

fn classify_prompt(record: &InboxRecord) -> String {
    let text = record.text.as_deref().unwrap_or("（無文字，附件訊息）");
    format!(
        "你要判斷一則收件匣訊息是不是「請求或待辦任務」（需要對方後續處理／回覆的事項）。\
         只回答 yes 或 no，不要其他文字。\n\n訊息內容：\n{text}"
    )
}

fn parse_yes_no(transcript: &str) -> Result<bool, String> {
    let normalized = transcript.trim().to_lowercase();
    if normalized.contains("yes") {
        Ok(true)
    } else if normalized.contains("no") {
        Ok(false)
    } else {
        Err(format!("classifier 回應無法判讀：{transcript:?}"))
    }
}

/// 生產用分類器：每次判定都走 `resolve_enabled_agent` 開一個全新 ephemeral session。
pub struct AcpRequestClassifier {
    pool: SqlitePool,
    agent_name: String,
    cwd: String,
}

impl AcpRequestClassifier {
    pub fn new(pool: SqlitePool, agent_name: String, cwd: String) -> Self {
        Self {
            pool,
            agent_name,
            cwd,
        }
    }

    async fn classify_async(&self, record: &InboxRecord) -> Result<bool, String> {
        let resolved = resolve_enabled_agent(&self.pool, &self.agent_name)
            .await
            .map_err(|e| e.to_string())?;
        let transcript = Arc::new(Mutex::new(Vec::<String>::new()));
        let session = resolved
            .backend
            .open_session(OpenSessionOptions {
                cwd: self.cwd.clone(),
                mode: SessionMode::Bypass,
                on_event: Arc::new(TranscriptSink {
                    transcript: transcript.clone(),
                }),
                on_permission: Arc::new(DenyAllPermissions),
                model: resolved.config.model.clone(),
                effort: resolved.config.effort.clone(),
                mcp_servers: vec![],
            })
            .await
            .map_err(|e| e.to_string())?;
        let result = session.prompt(&classify_prompt(record)).await;
        let _ = session.close().await;
        result.map_err(|e| e.to_string())?;
        let joined = transcript.lock().unwrap().concat();
        parse_yes_no(&joined)
    }
}

impl RequestClassifier for AcpRequestClassifier {
    fn is_request_or_task(&mut self, record: &InboxRecord) -> Result<bool, String> {
        tokio::task::block_in_place(|| {
            tokio::runtime::Handle::current().block_on(self.classify_async(record))
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::db::store::Store;
    use crate::inbox::candidates::select_candidates;
    use crate::inbox::record::Direction;

    async fn temp_store() -> Store {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-inbox-classifier-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        Store::connect(&dir.join("t.db")).await.unwrap()
    }

    fn rec() -> InboxRecord {
        InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: None,
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    #[tokio::test(flavor = "multi_thread")]
    async fn missing_agent_row_yields_error_not_panic() {
        let store = temp_store().await;
        let mut clf = AcpRequestClassifier::new(
            store.pool().clone(),
            "inbox-classifier".to_string(),
            ".".to_string(),
        );
        let err = tokio::task::spawn_blocking(move || clf.is_request_or_task(&rec()))
            .await
            .unwrap()
            .expect_err("沒有這個 agent 列時應該回錯，不能 panic");
        assert!(err.contains("inbox-classifier"), "{err}");
    }

    #[tokio::test(flavor = "multi_thread")]
    async fn classifier_failure_propagates_as_analysis_failed_via_select_candidates() {
        let store = temp_store().await;
        let mut clf = AcpRequestClassifier::new(
            store.pool().clone(),
            "inbox-classifier".to_string(),
            ".".to_string(),
        );
        let records = vec![rec()];
        let result = tokio::task::spawn_blocking(move || select_candidates(&records, &mut clf))
            .await
            .unwrap();
        assert!(
            result.is_err(),
            "分類失敗應讓 select_candidates 回 Err（管線再轉成 AnalysisFailed）"
        );
    }

    #[test]
    fn yes_no_parsing_is_case_insensitive_and_rejects_unclear_replies() {
        assert_eq!(parse_yes_no("Yes"), Ok(true));
        assert_eq!(parse_yes_no("  no \n"), Ok(false));
        assert!(parse_yes_no("嗯我不確定").is_err());
    }
}
