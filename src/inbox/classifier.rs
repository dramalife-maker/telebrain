//! 生產用 `RequestClassifier`：每次判定開一個獨立、短生命週期 ACP session
//! （`SessionMode::Auto`，不掛 MCP 並拒絕權限徵詢；cwd 使用 session 結束後清除的暫存目錄），問完即關。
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
    AgentEvent, AgentSession, EventSink, OpenSessionOptions, PermissionAsk, PermissionGate,
    SessionMode,
};
use crate::agents::resolve::resolve_enabled_agent;
use crate::agents::scratch_dir::ScratchDir;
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
    let normalized = transcript
        .trim_matches(is_answer_wrapper)
        .trim_end_matches(is_answer_suffix)
        .trim_matches(is_answer_wrapper)
        .to_lowercase();
    match normalized.as_str() {
        "yes" | "是" => Ok(true),
        "no" | "否" => Ok(false),
        _ => {
            let answer = transcript.chars().take(200).collect::<String>();
            Err(format!(
                "classifier 回應無法判讀（最多 200 字）：{answer:?}"
            ))
        }
    }
}

fn is_answer_wrapper(character: char) -> bool {
    character.is_whitespace()
        || matches!(
            character,
            '"' | '\'' | '`' | '*' | '“' | '”' | '‘' | '’' | '「' | '」' | '『' | '』'
        )
}

fn is_answer_suffix(character: char) -> bool {
    character.is_whitespace()
        || character.is_ascii_punctuation()
        || matches!(
            character,
            '。' | '！' | '？' | '，' | '；' | '：' | '、' | '…'
        )
}

/// 生產用分類器：每次判定都走 `resolve_enabled_agent` 開一個全新 ephemeral session。
pub struct AcpRequestClassifier {
    pool: SqlitePool,
    agent_name: String,
    _cwd: String,
}

impl AcpRequestClassifier {
    pub fn new(pool: SqlitePool, agent_name: String, cwd: String) -> Self {
        Self {
            pool,
            agent_name,
            _cwd: cwd,
        }
    }

    async fn classify_async(&self, record: &InboxRecord) -> Result<bool, String> {
        let resolved = resolve_enabled_agent(&self.pool, &self.agent_name)
            .await
            .map_err(|e| e.to_string())?;
        let result = classify_with_backend(
            resolved.backend.as_ref(),
            record,
            resolved.config.model.clone(),
            resolved.config.effort.clone(),
        )
        .await;
        let result_label = match &result {
            Ok(true) => "yes",
            Ok(false) => "no",
            Err(_) => "error",
        };
        tracing::debug!(
            message_id = record.message_id,
            result = result_label,
            "inbox request classifier result"
        );
        result
    }
}

fn classifier_session_options(
    scratch_dir: &ScratchDir,
    model: Option<String>,
    effort: Option<String>,
    on_event: Arc<dyn EventSink>,
) -> OpenSessionOptions {
    OpenSessionOptions {
        cwd: scratch_dir.path().to_string_lossy().into_owned(),
        mode: SessionMode::Auto,
        on_event,
        on_permission: Arc::new(DenyAllPermissions),
        model,
        effort,
        mcp_servers: vec![],
    }
}

struct ClassifierSessionGuard {
    session: Option<Box<dyn AgentSession>>,
    scratch_dir: Option<ScratchDir>,
}

impl ClassifierSessionGuard {
    fn new(session: Box<dyn AgentSession>, scratch_dir: ScratchDir) -> Self {
        Self {
            session: Some(session),
            scratch_dir: Some(scratch_dir),
        }
    }

    async fn close(&mut self) {
        if let Some(session) = self.session.as_mut() {
            let _ = session.close().await;
        }
        self.session.take();
        self.scratch_dir.take();
    }
}

impl Drop for ClassifierSessionGuard {
    fn drop(&mut self) {
        let session = self.session.take();
        let scratch_dir = self.scratch_dir.take();
        if let Some(session) = session
            && let Ok(handle) = tokio::runtime::Handle::try_current()
        {
            handle.spawn(async move {
                let _ = session.cancel().await;
                let _ = session.close().await;
                drop(scratch_dir);
            });
            return;
        }
        drop(scratch_dir);
    }
}

enum ClassifierAttemptError {
    Session(String),
    Unreadable(String),
}

async fn classify_with_backend(
    backend: &dyn crate::agents::base::AgentBackend,
    record: &InboxRecord,
    model: Option<String>,
    effort: Option<String>,
) -> Result<bool, String> {
    match classify_once(backend, record, model.clone(), effort.clone()).await {
        Ok(result) => Ok(result),
        Err(ClassifierAttemptError::Session(error)) => Err(error),
        Err(ClassifierAttemptError::Unreadable(_)) => {
            match classify_once(backend, record, model, effort).await {
                Ok(result) => Ok(result),
                Err(
                    ClassifierAttemptError::Session(error)
                    | ClassifierAttemptError::Unreadable(error),
                ) => Err(error),
            }
        }
    }
}

async fn classify_once(
    backend: &dyn crate::agents::base::AgentBackend,
    record: &InboxRecord,
    model: Option<String>,
    effort: Option<String>,
) -> Result<bool, ClassifierAttemptError> {
    let scratch_dir =
        ScratchDir::new().map_err(|error| ClassifierAttemptError::Session(error.to_string()))?;
    let transcript = Arc::new(Mutex::new(Vec::<String>::new()));
    let session = backend
        .open_session(classifier_session_options(
            &scratch_dir,
            model,
            effort,
            Arc::new(TranscriptSink {
                transcript: transcript.clone(),
            }),
        ))
        .await
        .map_err(|error| ClassifierAttemptError::Session(error.to_string()))?;
    let mut guard = ClassifierSessionGuard::new(session, scratch_dir);
    let result = guard
        .session
        .as_ref()
        .unwrap()
        .prompt(&classify_prompt(record))
        .await;
    guard.close().await;
    result.map_err(|error| ClassifierAttemptError::Session(error.to_string()))?;
    let joined = transcript.lock().unwrap().concat();
    parse_yes_no(&joined).map_err(ClassifierAttemptError::Unreadable)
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
    use crate::agents::base::{AgentBackend, AgentError, AgentResult, AgentSession, Finished};
    use crate::db::store::Store;
    use crate::inbox::candidates::select_candidates;
    use crate::inbox::record::Direction;
    use std::{
        collections::VecDeque,
        sync::atomic::{AtomicUsize, Ordering},
    };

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

    #[derive(Clone)]
    struct CapturedOptions {
        cwd: String,
        mode: SessionMode,
        mcp_count: usize,
        empty: bool,
    }

    struct FakeBackend {
        prompt_fails: bool,
        opened: Arc<Mutex<Option<CapturedOptions>>>,
        closed: Arc<Mutex<bool>>,
    }

    #[async_trait]
    impl AgentBackend for FakeBackend {
        async fn open_session(
            &self,
            options: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            let path = std::path::PathBuf::from(&options.cwd);
            let empty = path.is_dir() && std::fs::read_dir(&path).unwrap().next().is_none();
            *self.opened.lock().unwrap() = Some(CapturedOptions {
                cwd: options.cwd.clone(),
                mode: options.mode,
                mcp_count: options.mcp_servers.len(),
                empty,
            });
            Ok(Box::new(FakeSession {
                cwd: options.cwd,
                on_event: options.on_event,
                prompt_fails: self.prompt_fails,
                closed: self.closed.clone(),
            }))
        }

        async fn resume_session(
            &self,
            _session_id: &str,
            _options: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            unreachable!()
        }

        async fn aclose(&self) {}
    }

    struct FakeSession {
        cwd: String,
        on_event: Arc<dyn EventSink>,
        prompt_fails: bool,
        closed: Arc<Mutex<bool>>,
    }

    #[async_trait]
    impl AgentSession for FakeSession {
        fn session_id(&self) -> &str {
            "classifier-test"
        }

        async fn prompt(&self, _text: &str) -> AgentResult<Finished> {
            if self.prompt_fails {
                return Err(AgentError::Other(anyhow::anyhow!("mock prompt failure")));
            }
            self.on_event
                .on_event(AgentEvent::TextChunk { text: "yes".into() })
                .await;
            Ok(Finished {
                stop_reason: "end_turn".into(),
                total_tokens: None,
            })
        }

        async fn cancel(&self) -> AgentResult<()> {
            Ok(())
        }

        async fn close(&self) -> AgentResult<()> {
            assert!(std::path::Path::new(&self.cwd).is_dir());
            *self.closed.lock().unwrap() = true;
            Ok(())
        }
    }

    fn fake_backend(prompt_fails: bool) -> FakeBackend {
        FakeBackend {
            prompt_fails,
            opened: Arc::new(Mutex::new(None)),
            closed: Arc::new(Mutex::new(false)),
        }
    }

    #[tokio::test]
    async fn classifier_uses_restricted_session_and_removes_scratch_dir_after_success() {
        let backend = fake_backend(false);

        assert_eq!(
            classify_with_backend(&backend, &rec(), None, None).await,
            Ok(true)
        );

        let opened = backend.opened.lock().unwrap().clone().unwrap();
        assert_eq!(opened.mode, SessionMode::Auto);
        assert_eq!(opened.mcp_count, 0);
        assert!(opened.empty);
        assert!(!std::path::Path::new(&opened.cwd).exists());
        assert!(*backend.closed.lock().unwrap());
    }

    #[tokio::test]
    async fn classifier_removes_scratch_dir_after_prompt_error() {
        let backend = fake_backend(true);

        assert!(
            classify_with_backend(&backend, &rec(), None, None)
                .await
                .unwrap_err()
                .contains("mock prompt failure")
        );

        let opened = backend.opened.lock().unwrap().clone().unwrap();
        assert_eq!(opened.mode, SessionMode::Auto);
        assert_eq!(opened.mcp_count, 0);
        assert!(opened.empty);
        assert!(!std::path::Path::new(&opened.cwd).exists());
        assert!(*backend.closed.lock().unwrap());
    }

    struct RetryBackend {
        answers: Mutex<VecDeque<String>>,
        opens: AtomicUsize,
        paths: Mutex<Vec<String>>,
    }

    impl RetryBackend {
        fn new(answers: &[&str]) -> Self {
            Self {
                answers: Mutex::new(answers.iter().map(|answer| (*answer).into()).collect()),
                opens: AtomicUsize::new(0),
                paths: Mutex::new(Vec::new()),
            }
        }
    }

    #[async_trait]
    impl AgentBackend for RetryBackend {
        async fn open_session(
            &self,
            options: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            self.opens.fetch_add(1, Ordering::SeqCst);
            self.paths.lock().unwrap().push(options.cwd.clone());
            let answer = self.answers.lock().unwrap().pop_front().unwrap_or_default();
            Ok(Box::new(RetrySession {
                cwd: options.cwd,
                answer,
                on_event: options.on_event,
            }))
        }

        async fn resume_session(
            &self,
            _session_id: &str,
            _options: OpenSessionOptions,
        ) -> AgentResult<Box<dyn AgentSession>> {
            unreachable!()
        }

        async fn aclose(&self) {}
    }

    struct RetrySession {
        cwd: String,
        answer: String,
        on_event: Arc<dyn EventSink>,
    }

    #[async_trait]
    impl AgentSession for RetrySession {
        fn session_id(&self) -> &str {
            "classifier-retry-test"
        }

        async fn prompt(&self, _text: &str) -> AgentResult<Finished> {
            self.on_event
                .on_event(AgentEvent::TextChunk {
                    text: self.answer.clone(),
                })
                .await;
            Ok(Finished {
                stop_reason: "end_turn".into(),
                total_tokens: None,
            })
        }

        async fn cancel(&self) -> AgentResult<()> {
            Ok(())
        }

        async fn close(&self) -> AgentResult<()> {
            assert!(std::path::Path::new(&self.cwd).is_dir());
            Ok(())
        }
    }

    #[tokio::test]
    async fn unreadable_answer_retries_in_a_new_session() {
        let backend = RetryBackend::new(&["I cannot access that", "yes"]);

        assert_eq!(
            classify_with_backend(&backend, &rec(), None, None).await,
            Ok(true)
        );

        assert_eq!(backend.opens.load(Ordering::SeqCst), 2);
        let paths = backend.paths.lock().unwrap();
        assert_ne!(paths[0], paths[1]);
        assert!(
            paths
                .iter()
                .all(|path| !std::path::Path::new(path).exists())
        );
    }

    #[tokio::test]
    async fn two_unreadable_answers_return_the_second_answer() {
        let backend = RetryBackend::new(&["no idea, maybe yes", "still unclear"]);

        let error = classify_with_backend(&backend, &rec(), None, None)
            .await
            .unwrap_err();

        assert!(error.contains("still unclear"));
        assert_eq!(backend.opens.load(Ordering::SeqCst), 2);
        assert!(
            backend
                .paths
                .lock()
                .unwrap()
                .iter()
                .all(|path| !std::path::Path::new(path).exists())
        );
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
        let result = tokio::task::spawn_blocking(move || {
            select_candidates(&records, &mut clf, &std::collections::HashSet::new())
        })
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

    #[test]
    fn parse_yes_no_accepts_normalized_exact_answers() {
        for (answer, expected) in [
            ("yes", true),
            ("Yes.", true),
            ("**no**", false),
            ("\"no\"", false),
            ("是", true),
            ("否", false),
        ] {
            assert_eq!(parse_yes_no(answer), Ok(expected), "{answer:?}");
        }
    }

    #[test]
    fn parse_yes_no_rejects_substrings_and_empty_answers() {
        for answer in ["I cannot access that", "no idea, maybe yes", ""] {
            assert!(parse_yes_no(answer).is_err(), "{answer:?}");
        }
    }

    #[test]
    fn parse_yes_no_error_truncates_answer_to_200_characters() {
        let answer = "x".repeat(250);
        let error = parse_yes_no(&answer).unwrap_err();

        assert!(error.contains(&"x".repeat(200)));
        assert!(!error.contains(&"x".repeat(201)));
    }
}
