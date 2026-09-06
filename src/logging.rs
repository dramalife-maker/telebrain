//! 每日輪替 log 檔的保留天數清理。

use chrono::NaiveDate;
use std::path::Path;

/// 啟動時預設只留最近幾天的每日輪替 log。
pub const DEFAULT_RETAIN_DAYS: i64 = 7;

/// 主要 tracing 輸出的每日輪替檔名 prefix。
pub const TELEBRAIN_LOG_PREFIX: &str = "telebrain.log.";
/// `acp_shim` 落地 ACP agent 子行程 stderr 的每日輪替檔名 prefix。
pub const ACP_STDERR_LOG_PREFIX: &str = "acp-stderr.log.";

/// 從檔名解析每日 log 的日期；不是 `prefix` + `YYYY-MM-DD` 則回 `None`。
pub fn daily_log_date(file_name: &str, prefix: &str) -> Option<NaiveDate> {
    let suffix = file_name.strip_prefix(prefix)?;
    if suffix.len() != 10 {
        return None;
    }
    NaiveDate::parse_from_str(suffix, "%Y-%m-%d").ok()
}

/// 檔名對應日期相對 `today` 已滿 `retain_days` 天（含）則視為過期。
pub fn is_expired_daily_log(file_name: &str, prefix: &str, today: NaiveDate, retain_days: i64) -> bool {
    let Some(date) = daily_log_date(file_name, prefix) else {
        return false;
    };
    if retain_days <= 0 {
        return true;
    }
    (today - date).num_days() >= retain_days
}

/// 刪除 `dir` 內符合 `prefix` 的過期每日 log；略過無法解析日期的檔名。回傳刪除筆數。
pub fn purge_old_daily_logs(
    dir: &Path,
    prefix: &str,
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
        if !is_expired_daily_log(&name, prefix, today, retain_days) {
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
            daily_log_date("telebrain.log.2026-09-03", TELEBRAIN_LOG_PREFIX),
            Some(day(2026, 9, 3))
        );
    }

    #[test]
    fn daily_log_date_略過非每日檔() {
        assert_eq!(daily_log_date("telebrain.log", TELEBRAIN_LOG_PREFIX), None);
        assert_eq!(
            daily_log_date("other.log.2026-09-03", TELEBRAIN_LOG_PREFIX),
            None
        );
        assert_eq!(
            daily_log_date("telebrain.log.2026-9-3", TELEBRAIN_LOG_PREFIX),
            None
        );
    }

    #[test]
    fn daily_log_date_支援_acp_stderr_prefix() {
        assert_eq!(
            daily_log_date("acp-stderr.log.2026-09-06", ACP_STDERR_LOG_PREFIX),
            Some(day(2026, 9, 6))
        );
        assert_eq!(
            daily_log_date("telebrain.log.2026-09-06", ACP_STDERR_LOG_PREFIX),
            None
        );
    }

    #[test]
    fn 只留七天_邊界() {
        let today = day(2026, 9, 3);
        // Sep 3 往前 6 天 = Aug 28，仍保留；Aug 27 已滿 7 天 → 刪
        assert!(!is_expired_daily_log(
            "telebrain.log.2026-09-03",
            TELEBRAIN_LOG_PREFIX,
            today,
            7
        ));
        assert!(!is_expired_daily_log(
            "telebrain.log.2026-08-28",
            TELEBRAIN_LOG_PREFIX,
            today,
            7
        ));
        assert!(is_expired_daily_log(
            "telebrain.log.2026-08-27",
            TELEBRAIN_LOG_PREFIX,
            today,
            7
        ));
        assert!(is_expired_daily_log(
            "telebrain.log.2026-08-01",
            TELEBRAIN_LOG_PREFIX,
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

        let n = purge_old_daily_logs(&dir, TELEBRAIN_LOG_PREFIX, day(2026, 9, 3), 7).unwrap();
        assert_eq!(n, 1);
        assert!(keep.exists());
        assert!(!drop.exists());
        assert!(other.exists());
        let _ = std::fs::remove_dir_all(&dir);
    }

    #[test]
    fn purge_只清同一個_prefix_不動另一種log() {
        let dir = std::env::temp_dir().join(format!(
            "telebrain-log-purge-prefix-{}",
            uuid::Uuid::new_v4()
        ));
        std::fs::create_dir_all(&dir).unwrap();
        let old_acp = dir.join("acp-stderr.log.2026-08-20");
        let old_main = dir.join("telebrain.log.2026-08-20");
        std::fs::write(&old_acp, b"drop").unwrap();
        std::fs::write(&old_main, b"keep").unwrap();

        let n = purge_old_daily_logs(&dir, ACP_STDERR_LOG_PREFIX, day(2026, 9, 3), 7).unwrap();
        assert_eq!(n, 1);
        assert!(!old_acp.exists());
        assert!(old_main.exists(), "不應動到 telebrain.log prefix 的檔案");
        let _ = std::fs::remove_dir_all(&dir);
    }
}
