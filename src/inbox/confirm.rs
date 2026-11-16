//! Digest 確認清單：候選短標、主場訊息骨架、待辦內容模板、captured／dismissed 標記。

use crate::inbox::record::{InboxRecord, MediaMeta};
use crate::inbox::sink::TodoSink;
use crate::inbox::store::{chat_jsonl_path, find_record};
use std::collections::HashSet;
use std::fs::{self, OpenOptions};
use std::io::{BufRead, BufReader, Write};
use std::path::Path;
use std::sync::Mutex;

/// `[<chat_label>] <sender_label>: <excerpt>`；excerpt ≤100，整串 ≤150。
pub fn candidate_label(rec: &InboxRecord, chat_label: &str) -> String {
    let sender = sender_label(rec);
    let excerpt = excerpt_for(rec);
    let raw = format!("[{chat_label}] {sender}: {excerpt}");
    truncate_label(&raw, 150)
}

pub fn thread_label(thread_id: Option<&str>, thread_title: Option<&str>) -> String {
    if thread_id.is_none() {
        return "—".into();
    }
    thread_title
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .map(str::to_string)
        .unwrap_or_else(|| thread_id.unwrap().to_string())
}

/// `Inbox 待確認（<YYYY-MM-DD> <HHmm>–<HHmm> <timezone>）` 首行。
pub fn confirm_message_header(
    date: &str,
    start_hhmm: &str,
    end_hhmm: &str,
    timezone: &str,
) -> String {
    format!("Inbox 待確認（{date} {start_hhmm}–{end_hhmm} {timezone}）")
}

pub fn format_confirm_entry(index: usize, label: &str, thread_label: &str) -> String {
    format!("{index}. {label}\n   話題: {thread_label}")
}

/// 寫入待辦目的地的固定多行 content（含 record id 標記）。
pub fn mytodo_content(rec: &InboxRecord, chat_title: &str, thread_title: &str) -> String {
    let thread_line = match rec.thread_id.as_deref() {
        None => "thread: — (null)".to_string(),
        Some(tid) => format!("thread: {thread_title} ({tid})"),
    };
    let thread_key = rec.thread_id.as_deref().unwrap_or("_");
    format!(
        "[inbox] {chat_title} ({})\n\
         {thread_line}\n\
         from: {}\n\
         msg: {}\n\
         id: {}:{thread_key}:{}\n\
         ---\n\
         {}",
        rec.chat_id,
        sender_label(rec),
        rec.message_id,
        rec.chat_id,
        rec.message_id,
        body_for(rec),
    )
}

fn sender_label(rec: &InboxRecord) -> String {
    rec.from
        .as_deref()
        .map(str::trim)
        .filter(|s| !s.is_empty())
        .unwrap_or("未知")
        .to_string()
}

fn excerpt_for(rec: &InboxRecord) -> String {
    if let Some(text) = rec.text.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
        return truncate_chars(text, 100);
    }
    media_token(rec.media.as_ref())
}

fn media_token(media: Option<&MediaMeta>) -> String {
    match media {
        Some(m) if m.kind == "photo" => "[photo]".into(),
        Some(m) if m.kind == "video" => "[video]".into(),
        Some(m) if m.kind == "document" => {
            let name = m.file_name.as_deref().unwrap_or("");
            if name.is_empty() {
                "[document:]".into()
            } else {
                format!("[document:{name}]")
            }
        }
        Some(_) => "[media]".into(),
        None => "[media]".into(),
    }
}

fn body_for(rec: &InboxRecord) -> String {
    if let Some(text) = rec.text.as_deref().map(str::trim).filter(|s| !s.is_empty()) {
        return text.to_string();
    }
    media_token(rec.media.as_ref())
}

fn truncate_chars(s: &str, max: usize) -> String {
    let count = s.chars().count();
    if count <= max {
        return s.to_string();
    }
    let truncated: String = s.chars().take(max).collect();
    format!("{truncated}…")
}

fn truncate_label(s: &str, max: usize) -> String {
    let count = s.chars().count();
    if count <= max {
        return s.to_string();
    }
    let truncated: String = s.chars().take(max.saturating_sub(1)).collect();
    format!("{truncated}…")
}

/// 將 JSONL 中對應 `(chat_id, thread_id, message_id)` 標記為 status；已處理則冪等略過。
pub fn mark_status(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    message_id: i64,
    status: &str,
) -> std::io::Result<MarkOutcome> {
    let path = chat_jsonl_path(&inbox_root, chat_id);
    if !path.is_file() {
        return Ok(MarkOutcome::NotFound);
    }
    let file = fs::File::open(&path)?;
    let reader = BufReader::new(file);
    let mut lines = Vec::new();
    let mut outcome = MarkOutcome::NotFound;
    for line in reader.lines() {
        let line = line?;
        if line.trim().is_empty() {
            continue;
        }
        let Ok(mut rec) = InboxRecord::from_jsonl_line(&line) else {
            lines.push(line);
            continue;
        };
        let same = rec.message_id == message_id && rec.thread_id.as_deref() == thread_id;
        if !same {
            lines.push(line);
            continue;
        }
        if matches!(rec.status.as_deref(), Some("captured" | "dismissed")) {
            outcome = MarkOutcome::AlreadyProcessed;
            lines.push(line);
            continue;
        }
        rec.status = Some(status.to_string());
        lines.push(
            rec.to_jsonl_line()
                .map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))?,
        );
        outcome = MarkOutcome::Updated;
    }
    let mut out = OpenOptions::new()
        .write(true)
        .truncate(true)
        .create(true)
        .open(&path)?;
    for line in lines {
        writeln!(out, "{line}")?;
    }
    Ok(outcome)
}

/// 將 JSONL 中對應 `(chat_id, thread_id, message_id)` 的 status 清除為 None。
pub fn clear_status(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    message_id: i64,
) -> std::io::Result<MarkOutcome> {
    let path = chat_jsonl_path(&inbox_root, chat_id);
    if !path.is_file() {
        return Ok(MarkOutcome::NotFound);
    }
    let file = fs::File::open(&path)?;
    let reader = BufReader::new(file);
    let mut lines = Vec::new();
    let mut outcome = MarkOutcome::NotFound;
    for line in reader.lines() {
        let line = line?;
        if line.trim().is_empty() {
            continue;
        }
        let Ok(mut rec) = InboxRecord::from_jsonl_line(&line) else {
            lines.push(line);
            continue;
        };
        let same = rec.message_id == message_id && rec.thread_id.as_deref() == thread_id;
        if !same {
            lines.push(line);
            continue;
        }
        rec.status = None;
        lines.push(
            rec.to_jsonl_line()
                .map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))?,
        );
        outcome = MarkOutcome::Updated;
    }
    let mut out = OpenOptions::new()
        .write(true)
        .truncate(true)
        .create(true)
        .open(&path)?;
    for line in lines {
        writeln!(out, "{line}")?;
    }
    Ok(outcome)
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum MarkOutcome {
    Updated,
    AlreadyProcessed,
    NotFound,
    /// sink 仍在執行中（同筆重複點擊）。
    InFlight,
}

type InflightKey = (i64, Option<String>, i64);

static INFLIGHT: Mutex<Option<HashSet<InflightKey>>> = Mutex::new(None);

fn inflight_set() -> std::sync::MutexGuard<'static, Option<HashSet<InflightKey>>> {
    INFLIGHT.lock().unwrap()
}

fn inflight_key(rec: &InboxRecord) -> InflightKey {
    (rec.chat_id, rec.thread_id.clone(), rec.message_id)
}

/// 佔住 in-flight key；`Drop` 時自動釋放（含 future 取消／panic）。
struct InflightGuard {
    key: InflightKey,
}

impl Drop for InflightGuard {
    fn drop(&mut self) {
        if let Some(set) = inflight_set().as_mut() {
            set.remove(&self.key);
        }
    }
}

fn try_begin_inflight(key: InflightKey) -> Option<InflightGuard> {
    let mut guard = inflight_set();
    let set = guard.get_or_insert_with(HashSet::new);
    if set.insert(key.clone()) {
        Some(InflightGuard { key })
    } else {
        None
    }
}

#[cfg(test)]
pub fn hold_inflight_for_test(
    chat_id: i64,
    thread_id: Option<&str>,
    message_id: i64,
) -> Option<impl Drop> {
    try_begin_inflight((chat_id, thread_id.map(|s| s.to_string()), message_id))
}

/// 已佔住 in-flight 後：重讀 status，再呼叫 sink。
async fn confirm_add_holding_inflight(
    inbox_root: impl AsRef<Path>,
    rec: &InboxRecord,
    chat_title: &str,
    thread_title: &str,
    sink: &dyn TodoSink,
    _inflight: InflightGuard,
) -> Result<(MarkOutcome, Option<String>), String> {
    let Some(existing) = find_record(
        &inbox_root,
        rec.chat_id,
        rec.thread_id.as_deref(),
        rec.message_id,
    ) else {
        return Ok((MarkOutcome::NotFound, None));
    };
    if matches!(existing.status.as_deref(), Some("captured" | "dismissed")) {
        return Ok((MarkOutcome::AlreadyProcessed, None));
    }

    let content = mytodo_content(rec, chat_title, thread_title);
    let todo_ref = sink.add(rec, &content).await?;
    let outcome = mark_status(
        &inbox_root,
        rec.chat_id,
        rec.thread_id.as_deref(),
        rec.message_id,
        "captured",
    )
    .map_err(|e| e.to_string())?;
    match outcome {
        MarkOutcome::Updated => Ok((MarkOutcome::Updated, Some(todo_ref))),
        other => Ok((other, Some(todo_ref))),
    }
}

/// 先呼叫 sink；成功取得 `ref` 後才標記 `captured`。
pub async fn confirm_add(
    inbox_root: impl AsRef<Path>,
    rec: &InboxRecord,
    chat_title: &str,
    thread_title: &str,
    sink: &dyn TodoSink,
) -> Result<(MarkOutcome, Option<String>), String> {
    let Some(existing) = find_record(
        &inbox_root,
        rec.chat_id,
        rec.thread_id.as_deref(),
        rec.message_id,
    ) else {
        return Ok((MarkOutcome::NotFound, None));
    };
    if matches!(existing.status.as_deref(), Some("captured" | "dismissed")) {
        return Ok((MarkOutcome::AlreadyProcessed, None));
    }

    let Some(inflight) = try_begin_inflight(inflight_key(rec)) else {
        return Ok((MarkOutcome::InFlight, None));
    };
    confirm_add_holding_inflight(inbox_root, rec, chat_title, thread_title, sink, inflight).await
}

pub fn confirm_dismiss(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    message_id: i64,
) -> Result<MarkOutcome, String> {
    mark_status(inbox_root, chat_id, thread_id, message_id, "dismissed").map_err(|e| e.to_string())
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::record::{Direction, InboxRecord};
    use crate::inbox::store::append_record;
    use async_trait::async_trait;
    use std::sync::Arc;
    use std::sync::atomic::{AtomicI64, AtomicUsize, Ordering};
    use tokio::sync::{Mutex as AsyncMutex, oneshot};

    fn task_rec() -> InboxRecord {
        InboxRecord {
            message_id: 9001,
            chat_id: -100123,
            thread_id: Some("42".into()),
            direction: Direction::In,
            from: Some("小美".into()),
            date: "2026-09-05T12:00:00+08:00".into(),
            chat_title: Some("客戶群".into()),
            thread_title: Some("權限".into()),
            text: Some("請幫我改一下正式環境的權限設定謝謝".into()),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    /// 各測試獨有的 in-flight key，避免並行互撞。
    fn unique_rec() -> InboxRecord {
        static NEXT_MSG: AtomicI64 = AtomicI64::new(50_000);
        let mut rec = task_rec();
        rec.message_id = NEXT_MSG.fetch_add(1, Ordering::SeqCst);
        rec
    }

    struct OkSink {
        calls: AtomicUsize,
        content: Arc<AsyncMutex<String>>,
        r#ref: String,
    }

    #[async_trait]
    impl TodoSink for OkSink {
        async fn add(&self, _rec: &InboxRecord, content: &str) -> Result<String, String> {
            self.calls.fetch_add(1, Ordering::SeqCst);
            *self.content.lock().await = content.to_string();
            Ok(self.r#ref.clone())
        }
    }

    struct FailSink {
        calls: AtomicUsize,
    }

    #[async_trait]
    impl TodoSink for FailSink {
        async fn add(&self, _rec: &InboxRecord, _content: &str) -> Result<String, String> {
            self.calls.fetch_add(1, Ordering::SeqCst);
            Err("sink boom".into())
        }
    }

    struct BlockingSink {
        calls: AtomicUsize,
        release: AsyncMutex<Option<oneshot::Receiver<()>>>,
    }

    #[async_trait]
    impl TodoSink for BlockingSink {
        async fn add(&self, _rec: &InboxRecord, _content: &str) -> Result<String, String> {
            self.calls.fetch_add(1, Ordering::SeqCst);
            let rx = self.release.lock().await.take();
            if let Some(rx) = rx {
                let _ = rx.await;
            }
            Ok("blocked-ref".into())
        }
    }

    #[test]
    fn candidate_label_uses_title_and_excerpt() {
        let rec = task_rec();
        let label = candidate_label(&rec, "客戶群");
        assert!(label.starts_with("[客戶群] 小美: "));
        assert!(label.chars().count() <= 150);
        let excerpt = label.split(": ").nth(1).unwrap();
        assert!(excerpt.chars().count() <= 101);
    }

    #[test]
    fn confirm_list_header_prefix() {
        let h = confirm_message_header("2026-09-05", "1230", "2000", "Asia/Taipei");
        assert!(h.starts_with("Inbox 待確認（"));
        assert_eq!(h, "Inbox 待確認（2026-09-05 1230–2000 Asia/Taipei）");
    }

    #[test]
    fn mytodo_content_含_forum_topic_的_id_標記() {
        let rec = task_rec();
        let content = mytodo_content(&rec, "客戶群", "權限");
        assert!(
            content.contains("msg: 9001\nid: -100123:42:9001\n---\n"),
            "{content}"
        );
    }

    #[test]
    fn mytodo_content_null_thread_的_id_標記用底線() {
        let mut rec = task_rec();
        rec.chat_id = 111;
        rec.thread_id = None;
        rec.message_id = 5;
        let content = mytodo_content(&rec, "私聊", "—");
        assert!(content.contains("msg: 5\nid: 111:_:5\n---\n"), "{content}");
    }

    #[tokio::test]
    async fn add_writes_structured_mytodo_and_marks_captured() {
        let dir = std::env::temp_dir().join(format!("tb-cfm-{}", uuid::Uuid::new_v4()));
        let mut rec = unique_rec();
        rec.text = Some("請改權限".into());
        append_record(&dir, &rec).unwrap();

        let content = Arc::new(AsyncMutex::new(String::new()));
        let sink = OkSink {
            calls: AtomicUsize::new(0),
            content: content.clone(),
            r#ref: "12".into(),
        };
        let (outcome, todo_ref) = confirm_add(&dir, &rec, "客戶群", "權限", &sink)
            .await
            .unwrap();
        assert_eq!(outcome, MarkOutcome::Updated);
        assert_eq!(todo_ref.as_deref(), Some("12"));
        assert_eq!(sink.calls.load(Ordering::SeqCst), 1);
        let expected = format!(
            "[inbox] 客戶群 (-100123)\n\
             thread: 權限 (42)\n\
             from: 小美\n\
             msg: {}\n\
             id: -100123:42:{}\n\
             ---\n\
             請改權限",
            rec.message_id, rec.message_id
        );
        assert_eq!(content.lock().await.as_str(), expected);
        let line = fs::read_to_string(chat_jsonl_path(&dir, -100123)).unwrap();
        let parsed = InboxRecord::from_jsonl_line(line.trim()).unwrap();
        assert_eq!(parsed.status.as_deref(), Some("captured"));
    }

    #[tokio::test]
    async fn sink_失敗時不標記_captured() {
        let dir = std::env::temp_dir().join(format!("tb-cfm-fail-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let sink = FailSink {
            calls: AtomicUsize::new(0),
        };
        let err = confirm_add(&dir, &rec, "客戶群", "權限", &sink)
            .await
            .expect_err("sink fail");
        assert!(err.contains("sink boom"), "{err}");
        assert_eq!(sink.calls.load(Ordering::SeqCst), 1);
        let line = fs::read_to_string(chat_jsonl_path(&dir, -100123)).unwrap();
        let parsed = InboxRecord::from_jsonl_line(line.trim()).unwrap();
        assert_eq!(parsed.status, None);
    }

    #[tokio::test]
    async fn duplicate_callback_is_idempotent() {
        let dir = std::env::temp_dir().join(format!("tb-idemp-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let sink = OkSink {
            calls: AtomicUsize::new(0),
            content: Arc::new(AsyncMutex::new(String::new())),
            r#ref: "1".into(),
        };
        let _ = confirm_add(&dir, &rec, "客戶群", "權限", &sink)
            .await
            .unwrap();
        let (second, _) = confirm_add(&dir, &rec, "客戶群", "權限", &sink)
            .await
            .unwrap();
        assert_eq!(second, MarkOutcome::AlreadyProcessed);
        assert_eq!(sink.calls.load(Ordering::SeqCst), 1);
    }

    #[tokio::test]
    async fn inflight_第二次呼叫回報處理中且不重跑_sink() {
        let dir = std::env::temp_dir().join(format!("tb-inflight-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let (tx, rx) = oneshot::channel();
        let sink = Arc::new(BlockingSink {
            calls: AtomicUsize::new(0),
            release: AsyncMutex::new(Some(rx)),
        });
        let first = {
            let dir = dir.clone();
            let rec = rec.clone();
            let sink = sink.clone();
            tokio::spawn(async move {
                confirm_add(&dir, &rec, "客戶群", "權限", sink.as_ref()).await
            })
        };
        while sink.calls.load(Ordering::SeqCst) == 0 {
            tokio::task::yield_now().await;
        }
        let (second, _) = confirm_add(&dir, &rec, "客戶群", "權限", sink.as_ref())
            .await
            .unwrap();
        assert_eq!(second, MarkOutcome::InFlight);
        assert_eq!(sink.calls.load(Ordering::SeqCst), 1);
        let _ = tx.send(());
        let (first_outcome, first_ref) = first.await.unwrap().unwrap();
        assert_eq!(first_outcome, MarkOutcome::Updated);
        assert_eq!(first_ref.as_deref(), Some("blocked-ref"));
        assert_eq!(sink.calls.load(Ordering::SeqCst), 1);
    }

    #[tokio::test]
    async fn abort_inflight_future_後同筆可再次_add() {
        let dir = std::env::temp_dir().join(format!("tb-abort-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let (_tx, rx) = oneshot::channel();
        let sink = Arc::new(BlockingSink {
            calls: AtomicUsize::new(0),
            release: AsyncMutex::new(Some(rx)),
        });
        let handle = {
            let dir = dir.clone();
            let rec = rec.clone();
            let sink = sink.clone();
            tokio::spawn(async move {
                confirm_add(&dir, &rec, "客戶群", "權限", sink.as_ref()).await
            })
        };
        while sink.calls.load(Ordering::SeqCst) == 0 {
            tokio::task::yield_now().await;
        }
        handle.abort();
        let _ = handle.await;
        let ok = OkSink {
            calls: AtomicUsize::new(0),
            content: Arc::new(AsyncMutex::new(String::new())),
            r#ref: "after-abort".into(),
        };
        let (outcome, todo_ref) = confirm_add(&dir, &rec, "客戶群", "權限", &ok)
            .await
            .unwrap();
        assert_eq!(outcome, MarkOutcome::Updated);
        assert_eq!(todo_ref.as_deref(), Some("after-abort"));
        assert_eq!(ok.calls.load(Ordering::SeqCst), 1);
    }

    #[tokio::test]
    async fn begin_inflight_後若已處理則不呼叫_sink() {
        let dir = std::env::temp_dir().join(format!("tb-recheck-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let guard = try_begin_inflight(inflight_key(&rec)).expect("begin");
        mark_status(
            &dir,
            rec.chat_id,
            rec.thread_id.as_deref(),
            rec.message_id,
            "captured",
        )
        .unwrap();
        let sink = OkSink {
            calls: AtomicUsize::new(0),
            content: Arc::new(AsyncMutex::new(String::new())),
            r#ref: "should-not".into(),
        };
        let (outcome, todo_ref) =
            confirm_add_holding_inflight(&dir, &rec, "客戶群", "權限", &sink, guard)
                .await
                .unwrap();
        assert_eq!(outcome, MarkOutcome::AlreadyProcessed);
        assert_eq!(todo_ref, None);
        assert_eq!(sink.calls.load(Ordering::SeqCst), 0);
    }

    #[test]
    fn dismiss_marks_dismissed_without_mytodo() {
        let dir = std::env::temp_dir().join(format!("tb-dis-{}", uuid::Uuid::new_v4()));
        let rec = unique_rec();
        append_record(&dir, &rec).unwrap();
        let outcome =
            confirm_dismiss(&dir, rec.chat_id, rec.thread_id.as_deref(), rec.message_id).unwrap();
        assert_eq!(outcome, MarkOutcome::Updated);
        let line = fs::read_to_string(chat_jsonl_path(&dir, -100123)).unwrap();
        let parsed = InboxRecord::from_jsonl_line(line.trim()).unwrap();
        assert_eq!(parsed.status.as_deref(), Some("dismissed"));
    }
}
