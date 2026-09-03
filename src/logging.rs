//! 每日輪替 log 檔的保留天數清理。

use chrono::NaiveDate;
use std::path::Path;

/// 啟動時預設只留最近幾天的 `telebrain.log.YYYY-MM-DD`。
pub const DEFAULT_RETAIN_DAYS: i64 = 7;

const DAILY_LOG_PREFIX: &str = "telebrain.log.";

/// 從檔名解析每日 log 的日期；非此命名則回 `None`。
pub fn daily_log_date(file_name: &str) -> Option<NaiveDate> {
    let suffix = file_name.strip_prefix(DAILY_LOG_PREFIX)?;
    if suffix.len() != 10 {
        return None;
    }
    NaiveDate::parse_from_str(suffix, "%Y-%m-%d").ok()
}

/// 檔名對應日期相對 `today` 已滿 `retain_days` 天（含）則視為過期。
pub fn is_expired_daily_log(file_name: &str, today: NaiveDate, retain_days: i64) -> bool {
    let Some(date) = daily_log_date(file_name) else {
        return false;
    };
    if retain_days <= 0 {
        return true;
    }
    (today - date).num_days() >= retain_days
}

/// 刪除 `dir` 內過期的每日 log；略過無法解析日期的檔名。回傳刪除筆數。
pub fn purge_old_daily_logs(
    dir: &Path,
    today: NaiveDate,
    retain_days: i64,
) -> std::io::Result<usize> {
    if !dir.is_dir() {
        return Ok(0);
    }
    let mut deleted = 0usize;
    for entry in std::fs::read_dir(dir)? {
        let entry = entry?;
        let name = match entry.file_name().into_string() {
            Ok(s) => s,
            Err(_) => continue,
        };
        if !is_expired_daily_log(&name, today, retain_days) {
            continue;
        }
        match std::fs::remove_file(entry.path()) {
            Ok(()) => deleted += 1,
            Err(err) if err.kind() == std::io::ErrorKind::NotFound => {}
            Err(err) => return Err(err),
        }
    }
    Ok(deleted)
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::NaiveDate;

    fn day(y: i32, m: u32, d: u32) -> NaiveDate {
        NaiveDate::from_ymd_opt(y, m, d).unwrap()
    }

    #[test]
    fn daily_log_date_解析標準檔名() {
        assert_eq!(
            daily_log_date("telebrain.log.2026-09-03"),
            Some(day(2026, 9, 3))
        );
    }

    #[test]
    fn daily_log_date_略過非每日檔() {
        assert_eq!(daily_log_date("telebrain.log"), None);
        assert_eq!(daily_log_date("other.log.2026-09-03"), None);
        assert_eq!(daily_log_date("telebrain.log.2026-9-3"), None);
    }

    #[test]
    fn 只留七天_邊界() {
        let today = day(2026, 9, 3);
        // Sep 3 往前 6 天 = Aug 28，仍保留；Aug 27 已滿 7 天 → 刪
        assert!(!is_expired_daily_log(
            "telebrain.log.2026-09-03",
            today,
            7
        ));
        assert!(!is_expired_daily_log(
            "telebrain.log.2026-08-28",
            today,
            7
        ));
        assert!(is_expired_daily_log(
            "telebrain.log.2026-08-27",
            today,
            7
        ));
        assert!(is_expired_daily_log(
            "telebrain.log.2026-08-01",
            today,
            7
        ));
    }

    #[test]
    fn purge_刪過期檔並保留近期與無關檔() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-log-purge-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let keep = dir.join("telebrain.log.2026-09-01");
        let drop = dir.join("telebrain.log.2026-08-20");
        let other = dir.join("notes.txt");
        std::fs::write(&keep, b"keep").unwrap();
        std::fs::write(&drop, b"drop").unwrap();
        std::fs::write(&other, b"other").unwrap();

        let n = purge_old_daily_logs(&dir, day(2026, 9, 3), 7).unwrap();
        assert_eq!(n, 1);
        assert!(keep.exists());
        assert!(!drop.exists());
        assert!(other.exists());
        let _ = std::fs::remove_dir_all(&dir);
    }
}
