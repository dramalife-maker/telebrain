//! JSONL 檔案附加與保留裁切。

use std::collections::{HashMap, HashSet};
use std::fs::{self, OpenOptions};
use std::io::{BufRead, BufReader, Write};
use std::path::{Path, PathBuf};
use std::sync::{Mutex, OnceLock};

use chrono::{DateTime, Utc};

use super::record::InboxRecord;

pub fn chat_jsonl_path(inbox_root: impl AsRef<Path>, chat_id: i64) -> PathBuf {
    inbox_root
        .as_ref()
        .join("chats")
        .join(format!("{chat_id}.jsonl"))
}

/// `append_record` 是否真的寫入新列，或因重複 identity 被略過。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum AppendOutcome {
    Written,
    Skipped,
}

/// 單個 chat JSONL 內用於去重的識別鍵：`(thread_id, message_id)`。
type Identity = (Option<String>, i64);

/// 各 chat JSONL 路徑已寫入 identity 的程序內快取；每個路徑僅在首次遇到時從磁碟懶載入一次。
/// Process 重啟後此快取清空。
static SEEN_INDEX: OnceLock<Mutex<HashMap<PathBuf, HashSet<Identity>>>> = OnceLock::new();

fn seen_index() -> &'static Mutex<HashMap<PathBuf, HashSet<Identity>>> {
    SEEN_INDEX.get_or_init(|| Mutex::new(HashMap::new()))
}

/// 逐行解析既有 JSONL 建 identity set；壞行跳過，不阻斷建索引。
fn load_identities_from_disk(path: &Path) -> HashSet<Identity> {
    let mut set = HashSet::new();
    let Ok(file) = fs::File::open(path) else {
        return set;
    };
    for line in BufReader::new(file).lines() {
        let Ok(line) = line else { continue };
        if line.trim().is_empty() {
            continue;
        }
        let Ok(rec) = InboxRecord::from_jsonl_line(&line) else {
            continue;
        };
        set.insert((rec.thread_id, rec.message_id));
    }
    set
}

/// 對同一 chat 內既有的 `(thread_id, message_id)` 略過寫入；否則 append 一列。
///
/// 略過判定走程序內記憶體索引（該路徑首次遇到時懶載入自磁碟），之後的呼叫不再全檔掃描。
/// 寫檔失敗時不將 identity 插入索引。
pub fn append_record(
    inbox_root: impl AsRef<Path>,
    record: &InboxRecord,
) -> std::io::Result<AppendOutcome> {
    let path = chat_jsonl_path(&inbox_root, record.chat_id);
    let identity: Identity = (record.thread_id.clone(), record.message_id);

    let mut index = seen_index().lock().unwrap();
    let identities = index
        .entry(path.clone())
        .or_insert_with(|| load_identities_from_disk(&path));
    if identities.contains(&identity) {
        return Ok(AppendOutcome::Skipped);
    }

    if let Some(parent) = path.parent() {
        fs::create_dir_all(parent)?;
    }
    let mut file = OpenOptions::new().create(true).append(true).open(&path)?;
    let line = record
        .to_jsonl_line()
        .map_err(|e| std::io::Error::new(std::io::ErrorKind::InvalidData, e))?;
    writeln!(file, "{line}")?;

    identities.insert(identity);
    Ok(AppendOutcome::Written)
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

/// 在 `chat_id` 對應的 JSONL 裡找 `(thread_id, message_id)` 相符的那一列。
pub fn find_record(
    inbox_root: impl AsRef<Path>,
    chat_id: i64,
    thread_id: Option<&str>,
    message_id: i64,
) -> Option<InboxRecord> {
    let path = chat_jsonl_path(inbox_root, chat_id);
    let file = fs::File::open(path).ok()?;
    for line in BufReader::new(file).lines() {
        let line = line.ok()?;
        if line.trim().is_empty() {
            continue;
        }
        let Ok(rec) = InboxRecord::from_jsonl_line(&line) else {
            continue;
        };
        if rec.message_id == message_id && rec.thread_id.as_deref() == thread_id {
            return Some(rec);
        }
    }
    None
}

/// 掃描 `<inbox_root>/chats/*.jsonl`，回傳 `date` 落在 `(period_start, period_end]` 的列。
pub fn load_window_records(
    inbox_root: impl AsRef<Path>,
    period_start: DateTime<Utc>,
    period_end: DateTime<Utc>,
) -> Vec<InboxRecord> {
    let chats_dir = inbox_root.as_ref().join("chats");
    let mut out = Vec::new();
    let Ok(entries) = fs::read_dir(&chats_dir) else {
        return out;
    };
    for ent in entries.flatten() {
        let path = ent.path();
        if path.extension().and_then(|e| e.to_str()) != Some("jsonl") {
            continue;
        }
        let Ok(file) = fs::File::open(&path) else {
            continue;
        };
        for line in BufReader::new(file).lines() {
            let Ok(line) = line else { continue };
            if line.trim().is_empty() {
                continue;
            }
            let Ok(rec) = InboxRecord::from_jsonl_line(&line) else {
                continue;
            };
            let Some(dt) = parse_record_date(&rec.date) else {
                continue;
            };
            if dt > period_start && dt <= period_end {
                out.push(rec);
            }
        }
    }
    out.sort_by(|a, b| a.date.cmp(&b.date));
    out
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

    #[test]
    fn find_record_locates_matching_thread_and_message() {
        let root = temp_root();
        let rec = InboxRecord {
            message_id: 42,
            chat_id: -100123,
            thread_id: Some("7".into()),
            direction: Direction::In,
            from: Some("小美".into()),
            date: Utc::now().to_rfc3339(),
            chat_title: Some("客戶群".into()),
            thread_title: None,
            text: Some("請改權限".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &rec).unwrap();

        let found = find_record(&root, -100123, Some("7"), 42).unwrap();
        assert_eq!(found.text.as_deref(), Some("請改權限"));
        assert!(find_record(&root, -100123, Some("7"), 999).is_none());
        assert!(find_record(&root, -100123, None, 42).is_none());
    }

    fn identity_record(chat_id: i64, thread_id: Option<&str>, message_id: i64) -> InboxRecord {
        InboxRecord {
            message_id,
            chat_id,
            thread_id: thread_id.map(str::to_string),
            direction: Direction::In,
            from: None,
            date: Utc::now().to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some(format!("msg-{message_id}")),
            media: None,
            reply_to: None,
            status: None,
        }
    }

    #[test]
    fn retransmitted_identity_is_not_appended_twice() {
        let root = temp_root();
        let rec = identity_record(501, None, 100);
        assert_eq!(append_record(&root, &rec).unwrap(), AppendOutcome::Written);
        assert_eq!(append_record(&root, &rec).unwrap(), AppendOutcome::Skipped);
        let path = chat_jsonl_path(&root, 501);
        let text = fs::read_to_string(&path).unwrap();
        assert_eq!(text.lines().count(), 1);
    }

    #[test]
    fn different_message_ids_still_append() {
        let root = temp_root();
        let a = identity_record(502, None, 100);
        let b = identity_record(502, None, 101);
        assert_eq!(append_record(&root, &a).unwrap(), AppendOutcome::Written);
        assert_eq!(append_record(&root, &b).unwrap(), AppendOutcome::Written);
        let text = fs::read_to_string(chat_jsonl_path(&root, 502)).unwrap();
        assert_eq!(text.lines().count(), 2);
    }

    #[test]
    fn same_message_id_different_threads_appends_separately() {
        let root = temp_root();
        let a = identity_record(503, Some("2"), 50);
        let b = identity_record(503, Some("99"), 50);
        assert_eq!(append_record(&root, &a).unwrap(), AppendOutcome::Written);
        assert_eq!(append_record(&root, &b).unwrap(), AppendOutcome::Written);
        let text = fs::read_to_string(chat_jsonl_path(&root, 503)).unwrap();
        assert_eq!(text.lines().count(), 2);
    }

    #[test]
    fn hot_path_skip_does_not_depend_on_file_scan() {
        let root = temp_root();
        let rec = identity_record(504, None, 100);
        assert_eq!(append_record(&root, &rec).unwrap(), AppendOutcome::Written);
        let path = chat_jsonl_path(&root, 504);
        // 抹除磁碟證據：若略過判定仍需全檔掃描，這裡會因為掃不到重複而誤判為新寫入。
        fs::write(&path, "").unwrap();
        assert_eq!(append_record(&root, &rec).unwrap(), AppendOutcome::Skipped);
        assert!(fs::read_to_string(&path).unwrap().is_empty());
    }

    #[test]
    fn restart_respects_identities_already_on_disk() {
        let root = temp_root();
        let rec = identity_record(505, None, 100);
        let path = chat_jsonl_path(&root, 505);
        fs::create_dir_all(path.parent().unwrap()).unwrap();
        // 模擬「已在磁碟上」但本程序尚未對此路徑建過索引（無暖快取）。
        fs::write(&path, format!("{}\n", rec.to_jsonl_line().unwrap())).unwrap();
        assert_eq!(append_record(&root, &rec).unwrap(), AppendOutcome::Skipped);
        assert_eq!(fs::read_to_string(&path).unwrap().lines().count(), 1);
    }

    #[test]
    fn window_read_keeps_only_rows_inside_window_across_chats() {
        let root = temp_root();
        let period_start = Utc::now() - Duration::hours(8);
        let period_end = Utc::now();
        let inside_a = InboxRecord {
            message_id: 1,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: Some("小美".into()),
            date: (period_start + Duration::hours(1)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("inside a".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        let inside_b = InboxRecord {
            message_id: 2,
            chat_id: 222,
            thread_id: None,
            direction: Direction::In,
            from: Some("阿光".into()),
            date: period_end.to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("inside b, at end boundary".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        let before_window = InboxRecord {
            message_id: 3,
            chat_id: 111,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: (period_start - Duration::hours(1)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("too early".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        let after_window = InboxRecord {
            message_id: 4,
            chat_id: 222,
            thread_id: None,
            direction: Direction::In,
            from: None,
            date: (period_end + Duration::hours(1)).to_rfc3339(),
            chat_title: None,
            thread_title: None,
            text: Some("too late".into()),
            media: None,
            reply_to: None,
            status: None,
        };
        append_record(&root, &inside_a).unwrap();
        append_record(&root, &before_window).unwrap();
        append_record(&root, &inside_b).unwrap();
        append_record(&root, &after_window).unwrap();

        let rows = load_window_records(&root, period_start, period_end);
        let ids: Vec<i64> = rows.iter().map(|r| r.message_id).collect();
        assert_eq!(ids, vec![1, 2]);
    }
}
