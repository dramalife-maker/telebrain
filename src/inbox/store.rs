//! JSONL 檔案附加與保留裁切。

use std::fs::{self, OpenOptions};
use std::io::{BufRead, BufReader, Write};
use std::path::{Path, PathBuf};

use chrono::{DateTime, Utc};

use super::record::InboxRecord;

pub fn chat_jsonl_path(inbox_root: impl AsRef<Path>, chat_id: i64) -> PathBuf {
    inbox_root
        .as_ref()
        .join("chats")
        .join(format!("{chat_id}.jsonl"))
}

pub fn append_record(inbox_root: impl AsRef<Path>, record: &InboxRecord) -> std::io::Result<()> {
    let path = chat_jsonl_path(&inbox_root, record.chat_id);
    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)?;
    }
    let mut file = OpenOptions::new().create(true).append(true).open(path)?;
    let line = record
        .to_jsonl_line()
        .map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))?;
    writeln!(file, "{line}")?;
    Ok(())
}

fn parse_record_date(date: &str) -> Option<DateTime<Utc>> {
    DateTime::parse_from_rfc3339(date)
        .ok()
        .map(|d| d.with_timezone(&Utc))
}

/// 刪除早於 `cutoff` 的 raw 列；已 `captured`／`dismissed` 且早於 `processed_cutoff` 也可刪。
pub fn prune_jsonl_file(
    path: impl AsRef<Path>,
    cutoff: DateTime<Utc>,
    processed_cutoff: DateTime<Utc>,
) -> std::io::Result<usize> {
    let path = path.as_ref();
    if !path.is_file() {
        return Ok(0);
    }
    let file = fs::File::open(path)?;
    let reader = BufReader::new(file);
    let mut kept = Vec::new();
    let mut removed = 0usize;
    for line in reader.lines() {
        let line = line?;
        if line.trim().is_empty() {
            continue;
        }
        let Ok(rec) = InboxRecord::from_jsonl_line(&line) else {
            kept.push(line);
            continue;
        };
        let Some(dt) = parse_record_date(&rec.date) else {
            kept.push(line);
            continue;
        };
        let processed = matches!(rec.status.as_deref(), Some("captured" | "dismissed"));
        let drop = if processed {
            dt < processed_cutoff
        } else {
            dt < cutoff
        };
        if drop {
            removed += 1;
        } else {
            kept.push(line);
        }
    }
    let mut out = OpenOptions::new()
        .write(true)
        .truncate(true)
        .create(true)
        .open(path)?;
    for line in kept {
        writeln!(out, "{line}")?;
    }
    Ok(removed)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::inbox::record::{Direction, InboxRecord};
    use chrono::Duration;

    fn temp_root() -> PathBuf {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-jsonl-{}",
            uuid::Uuid::new_v4()
        ));
        fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn append_and_prune_old_raw_row() {
        let root = temp_root();
        let old = InboxRecord {
            message_id: 1,
            chat_id: 42,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: (Utc::now() - Duration::days(40))
                .to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("old".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        let recent = InboxRecord {
            message_id: 2,
            chat_id: 42,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: Utc::now().to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("new".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &old).unwrap();
        append_record(&root, &recent).unwrap();
        let path = chat_jsonl_path(&root, 42);
        let removed = prune_jsonl_file(
            &path,
            Utc::now() - Duration::days(30),
            Utc::now() - Duration::days(7),
        )
        .unwrap();
        assert_eq!(removed, 1);
        let text = fs::read_to_string(&path).unwrap();
        assert!(text.contains("new"));
        assert!(!text.contains("\"old\""));
    }

    #[test]
    fn processed_row_can_prune_earlier() {
        let root = temp_root();
        let processed = InboxRecord {
            message_id: 9,
            chat_id: 7,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: (Utc::now() - Duration::days(10)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("done".into()),
            media: None,
            reply_to: None,
            status: Some("captured".into()),
        };
        append_record(&root, &processed).unwrap();
        let path = chat_jsonl_path(&root, 7);
        let removed = prune_jsonl_file(
            &path,
            Utc::now() - Duration::days(30),
            Utc::now() - Duration::days(7),
        )
        .unwrap();
        assert_eq!(removed, 1);
    }
}
