//! Digest 確認清單：候選短標、主場訊息骨架、mytodo 模板、captured／dismissed 標記。

use crate::inbox::record::{InboxRecord, MediaMeta};
use crate::inbox::store::chat_jsonl_path;
use std::fs::{self, OpenOptions};
use std::io::{BufRead, BufReader, Write};
use std::path::Path;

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

/// 寫入 mytodo 的固定多行 content。
pub fn mytodo_content(rec: &InboxRecord, chat_title: &str, thread_title: &str) -> String {
    let thread_line = match rec.thread_id.as_deref() {
        None => "thread: — (null)".to_string(),
        Some(tid) => format!("thread: {thread_title} ({tid})"),
    };
    format!(
        "[inbox] {chat_title} ({})\n\
         {thread_line}\n\
         from: {}\n\
         msg: {}\n\
         ---\n\
         {}",
        rec.chat_id,
        sender_label(rec),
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

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum MarkOutcome {
    Updated,
    AlreadyProcessed,
    NotFound,
}

/// 進 todo：標記 captured；若已 processed 則不重複建立。
pub fn confirm_add(
    inbox_root: impl AsRef<Path>,
    rec: &InboxRecord,
    chat_title: &str,
    thread_title: &str,
    mut add_todo: impl FnMut(&str) -> Result<i64, String>,
) -> Result<(MarkOutcome, Option<i64>), String> {
    let outcome = mark_status(
        &inbox_root,
        rec.chat_id,
        rec.thread_id.as_deref(),
        rec.message_id,
        "captured",
    )
    .map_err(|e| e.to_string())?;
    match outcome {
        MarkOutcome::Updated => {
            let todo_id = add_todo(&mytodo_content(rec, chat_title, thread_title))?;
            Ok((MarkOutcome::Updated, Some(todo_id)))
        }
        other => Ok((other, None)),
    }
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
    use std::sync::atomic::{AtomicUsize, Ordering};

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
    fn add_writes_structured_mytodo_and_marks_captured() {
        let dir = std::env::temp_dir().join(format!("tb-cfm-{}", uuid::Uuid::new_v4()));
        let mut rec = task_rec();
        rec.text = Some("請改權限".into());
        append_record(&dir, &rec).unwrap();

        let calls = AtomicUsize::new(0);
        let mut content_seen = String::new();
        let (outcome, todo_id) = confirm_add(&dir, &rec, "客戶群", "權限", |c| {
            calls.fetch_add(1, Ordering::SeqCst);
            content_seen = c.to_string();
            Ok(12)
        })
        .unwrap();
        assert_eq!(outcome, MarkOutcome::Updated);
        assert_eq!(todo_id, Some(12));
        assert_eq!(calls.load(Ordering::SeqCst), 1);
        assert_eq!(
            content_seen,
            "[inbox] 客戶群 (-100123)\n\
             thread: 權限 (42)\n\
             from: 小美\n\
             msg: 9001\n\
             ---\n\
             請改權限"
        );
        let line = fs::read_to_string(chat_jsonl_path(&dir, -100123)).unwrap();
        let parsed = InboxRecord::from_jsonl_line(line.trim()).unwrap();
        assert_eq!(parsed.status.as_deref(), Some("captured"));
    }

    #[test]
    fn dismiss_marks_dismissed_without_mytodo() {
        let dir = std::env::temp_dir().join(format!("tb-dis-{}", uuid::Uuid::new_v4()));
        let rec = task_rec();
        append_record(&dir, &rec).unwrap();
        let outcome = confirm_dismiss(&dir, -100123, Some("42"), 9001).unwrap();
        assert_eq!(outcome, MarkOutcome::Updated);
        let line = fs::read_to_string(chat_jsonl_path(&dir, -100123)).unwrap();
        let parsed = InboxRecord::from_jsonl_line(line.trim()).unwrap();
        assert_eq!(parsed.status.as_deref(), Some("dismissed"));
    }

    #[test]
    fn duplicate_callback_is_idempotent() {
        let dir = std::env::temp_dir().join(format!("tb-idemp-{}", uuid::Uuid::new_v4()));
        let rec = task_rec();
        append_record(&dir, &rec).unwrap();
        let calls = AtomicUsize::new(0);
        let _ = confirm_add(&dir, &rec, "客戶群", "權限", |_| {
            calls.fetch_add(1, Ordering::SeqCst);
            Ok(1)
        })
        .unwrap();
        let (second, _) = confirm_add(&dir, &rec, "客戶群", "權限", |_| {
            calls.fetch_add(1, Ordering::SeqCst);
            Ok(2)
        })
        .unwrap();
        assert_eq!(second, MarkOutcome::AlreadyProcessed);
        assert_eq!(calls.load(Ordering::SeqCst), 1);
    }
}
