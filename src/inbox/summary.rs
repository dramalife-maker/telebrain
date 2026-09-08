//! Per-thread digest summary：路徑與 Markdown 區塊。

use std::fs;
use std::path::{Path, PathBuf};

use crate::inbox::record::thread_key;

/// `inbox/summaries/<chat_id>/<thread_key>/<period_id>.md`（相對 inbox 根；絕對根為 `.brain/inbox`）。
pub fn summary_path(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    period_id: &str,
) -> PathBuf {
    inbox_root
        .as_ref()
        .join("summaries")
        .join(chat_id.to_string())
        .join(thread_key(thread_id))
        .join(format!("{period_id}.md"))
}

/// Summary 寫入所需欄位。
#[derive(Debug, Clone)]
pub struct SummaryInput {
    pub chat_id: i64,
    pub chat_title: String,
    pub thread_id: Option<String>,
    pub thread_title: String,
    pub period_start: String,
    pub period_end: String,
    pub timezone: String,
    pub generated_at: String,
    pub period_id: String,
    /// 時段摘要正文（可多行）。
    pub overview: String,
    /// 待確認請求列；空則寫 `（無）`。
    pub pending_lines: Vec<String>,
    /// 其他動態列；空則寫 `（無）`。
    pub other_lines: Vec<String>,
}

pub fn render_summary_markdown(input: &SummaryInput) -> String {
    let thread_id = input.thread_id.as_deref().unwrap_or("null");
    let pending = if input.pending_lines.is_empty() {
        "（無）".to_string()
    } else {
        input
            .pending_lines
            .iter()
            .map(|l| format!("- {l}"))
            .collect::<Vec<_>>()
            .join("\n")
    };
    let other = if input.other_lines.is_empty() {
        "（無）".to_string()
    } else {
        input
            .other_lines
            .iter()
            .map(|l| format!("- {l}"))
            .collect::<Vec<_>>()
            .join("\n")
    };
    format!(
        "# Inbox summary\n\
         \n\
         - chat_id: {}\n\
         - chat_title: {}\n\
         - thread_id: {thread_id}\n\
         - thread_title: {}\n\
         - period_start: {}\n\
         - period_end: {}\n\
         - timezone: {}\n\
         - generated_at: {}\n\
         \n\
         ## 時段摘要\n\
         \n\
         {}\n\
         \n\
         ## 待確認請求\n\
         \n\
         {pending}\n\
         \n\
         ## 其他動態\n\
         \n\
         {other}\n",
        input.chat_id,
        input.chat_title,
        input.thread_title,
        input.period_start,
        input.period_end,
        input.timezone,
        input.generated_at,
        input.overview,
    )
}

pub fn write_summary(
    inbox_root: impl AsRef<Path>,
    input: &SummaryInput,
) -> std::io::Result<PathBuf> {
    let path = summary_path(
        &inbox_root,
        input.chat_id,
        input.thread_id.as_deref(),
        &input.period_id,
    );
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)?;
    }
    fs::write(&path, render_summary_markdown(input))?;
    Ok(path)
}

pub fn read_summary(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    period_id: &str,
) -> Result<String, String> {
    let path = summary_path(inbox_root, chat_id, thread_id, period_id);
    fs::read_to_string(&path).map_err(|_| format!("找不到 summary：{}", path.display()))
}

/// 刪除早於 `cutoff` 的 summary `.md`（依檔案 mtime）。
pub fn prune_summaries(
    inbox_root: impl AsRef<Path>,
    cutoff: std::time::SystemTime,
) -> std::io::Result<usize> {
    let root = inbox_root.as_ref().join("summaries");
    if !root.is_dir() {
        return Ok(0);
    }
    let mut removed = 0usize;
    for chat_ent in fs::read_dir(&root)? {
        let chat_ent = chat_ent?;
        if !chat_ent.file_type()?.is_dir() {
            continue;
        }
        for thread_ent in fs::read_dir(chat_ent.path())? {
            let thread_ent = thread_ent?;
            if !thread_ent.file_type()?.is_dir() {
                continue;
            }
            for file_ent in fs::read_dir(thread_ent.path())? {
                let file_ent = file_ent?;
                let path = file_ent.path();
                if path.extension().and_then(|e| e.to_str()) != Some("md") {
                    continue;
                }
                let meta = file_ent.metadata()?;
                if meta.modified().ok().is_some_and(|m| m < cutoff) {
                    fs::remove_file(path)?;
                    removed += 1;
                }
            }
        }
    }
    Ok(removed)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::config::InboxConfig;

    fn sample(chat_id: i64, thread_id: Option<&str>, period_id: &str) -> SummaryInput {
        SummaryInput {
            chat_id,
            chat_title: "客戶群".into(),
            thread_id: thread_id.map(str::to_string),
            thread_title: thread_id.map(|_| "權限").unwrap_or("—").into(),
            period_start: "2026-09-05T12:30:00+08:00".into(),
            period_end: "2026-09-05T20:00:00+08:00".into(),
            timezone: "Asia/Taipei".into(),
            generated_at: "2026-09-05T20:00:01+08:00".into(),
            period_id: period_id.into(),
            overview: "時段內有一則權限請求。".into(),
            pending_lines: vec![
                "[客戶群] 小美: 請改權限 — from 小美; thread 權限; msg 9001".into(),
            ],
            other_lines: vec![],
        }
    }

    #[test]
    fn summary_file_created_for_a_dm_or_general_thread() {
        let dir = std::env::temp_dir().join(format!("tb-sum-{}", uuid::Uuid::new_v4()));
        let path = write_summary(&dir, &sample(111, None, "20260905-1230-2000")).unwrap();
        assert_eq!(
            path,
            dir.join("summaries")
                .join("111")
                .join("_")
                .join("20260905-1230-2000.md")
        );
        assert!(path.is_file());
    }

    #[test]
    fn two_forum_topics_get_separate_summary_files() {
        let dir = std::env::temp_dir().join(format!("tb-sum2-{}", uuid::Uuid::new_v4()));
        let a = write_summary(&dir, &sample(-100123, Some("42"), "20260905-1230-2000")).unwrap();
        let b = write_summary(&dir, &sample(-100123, Some("99"), "20260905-1230-2000")).unwrap();
        assert_ne!(a, b);
        assert!(a.is_file());
        assert!(b.is_file());
        assert_eq!(
            fs::read_to_string(&a).unwrap(),
            render_summary_markdown(&sample(-100123, Some("42"), "20260905-1230-2000"))
        );
    }

    #[test]
    fn summary_body_has_required_sections() {
        let body = render_summary_markdown(&sample(-100123, Some("42"), "20260905-1230-2000"));
        assert!(body.starts_with("# Inbox summary\n"));
        assert!(body.contains("- thread_id: 42\n"));
        assert!(body.contains("- thread_title: 權限\n"));
        let i1 = body.find("## 時段摘要").expect("時段摘要");
        let i2 = body.find("## 待確認請求").expect("待確認請求");
        let i3 = body.find("## 其他動態").expect("其他動態");
        assert!(i1 < i2 && i2 < i3);
        assert!(body.contains("（無）"));
    }

    #[test]
    fn mcp_can_read_a_summary() {
        let dir = std::env::temp_dir().join(format!("tb-sum3-{}", uuid::Uuid::new_v4()));
        write_summary(&dir, &sample(111, None, "20260905-1230-2000")).unwrap();
        let text = read_summary(&dir, 111, None, "20260905-1230-2000").unwrap();
        assert!(text.contains("# Inbox summary"));
        let err = read_summary(&dir, 111, Some("42"), "20260905-1230-2000").unwrap_err();
        assert!(err.contains("找不到"));
    }

    #[test]
    fn summary_kept_longer_than_raw_by_default() {
        let cfg = InboxConfig::default();
        assert!(cfg.summary_retention_days >= cfg.raw_retention_days);
        assert!(cfg.summary_retention_days >= 30);
    }
}
