//! 排程的時間計算。MCP server 建排程（M6）和排程器推進時間都用這裡。
//!
//! 對應 Python 版 `schedules.py`。時間一律以 UTC 存進 DB，格式對齊 SQLite
//! 的 `datetime('now')`。`cron` 欄位身兼兩種語意：`is_recurring=true` 時為
//! cron 運算式，`false` 時為 once 的本地時間 ISO 字串（無時區則視為
//! `timezone` 參數）。

use std::str::FromStr;

use chrono::{DateTime, NaiveDateTime, TimeZone, Utc};
use chrono_tz::Tz;
use croner::Cron;

pub const SQLITE_FORMAT: &str = "%Y-%m-%d %H:%M:%S";

/// 排程規格寫錯。
#[derive(Debug, thiserror::Error)]
#[error("{0}")]
pub struct BadSchedule(pub String);

/// 算出 `after` 之後的下一次觸發時間（UTC 字串）。
///
/// 回 `Ok(None)` 代表 once 的時間已過期（at or before `after`）。
pub fn next_after(
    is_recurring: bool,
    cron: &str,
    timezone: &str,
    after: DateTime<Utc>,
) -> Result<Option<String>, BadSchedule> {
    let tz = zone(timezone)?;
    let base = after.with_timezone(&tz);

    if !is_recurring {
        let when = parse_once(cron, &tz)?;
        return Ok(if when > base {
            Some(to_utc_text(when))
        } else {
            None
        });
    }

    let parsed = Cron::from_str(cron)
        .map_err(|exc| BadSchedule(format!("cron 規格看不懂：{cron:?}（{exc}）")))?;
    let next = parsed
        .find_next_occurrence(&base, false)
        .map_err(|exc| BadSchedule(format!("cron 規格看不懂：{cron:?}（{exc}）")))?;
    Ok(Some(to_utc_text(next)))
}

/// 把 DB 裡的時間字串讀回來（一律是 UTC）。
pub fn parse_sqlite(text: &str) -> Result<DateTime<Utc>, chrono::ParseError> {
    let naive = NaiveDateTime::parse_from_str(text, SQLITE_FORMAT)?;
    Ok(Utc.from_utc_datetime(&naive))
}

fn zone(timezone: &str) -> Result<Tz, BadSchedule> {
    Tz::from_str(timezone).map_err(|_| BadSchedule(format!("認不得的時區 {timezone:?}")))
}

fn parse_once(spec: &str, tz: &Tz) -> Result<DateTime<Tz>, BadSchedule> {
    let trimmed = spec.trim();
    let err = || BadSchedule(format!("once 的時間要像 '2026-08-03 09:00'，收到 {spec:?}"));

    // 先試著解析含時區資訊的 ISO 8601（rfc3339 需要秒數與 offset）。
    let rfc3339_candidate = trimmed.replacen(' ', "T", 1);
    if let Ok(dt) = DateTime::parse_from_rfc3339(&rfc3339_candidate) {
        return Ok(dt.with_timezone(tz));
    }

    // 再試常見的 naive 格式，套用宣告時區（非伺服器本地）。
    const FORMATS: &[&str] = &[
        "%Y-%m-%d %H:%M:%S",
        "%Y-%m-%d %H:%M",
        "%Y-%m-%dT%H:%M:%S",
        "%Y-%m-%dT%H:%M",
    ];
    for fmt in FORMATS {
        if let Ok(naive) = NaiveDateTime::parse_from_str(trimmed, fmt) {
            return tz.from_local_datetime(&naive).single().ok_or_else(err);
        }
    }
    Err(err())
}

fn to_utc_text<Tz: TimeZone>(when: DateTime<Tz>) -> String {
    when.with_timezone(&Utc).format(SQLITE_FORMAT).to_string()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn at(text: &str) -> DateTime<Utc> {
        NaiveDateTime::parse_from_str(text, "%Y-%m-%d %H:%M")
            .unwrap()
            .and_utc()
    }

    #[test]
    fn once_未來的時間換算成_utc() {
        // Asia/Taipei UTC+8：本地 09:00 → UTC 01:00。
        assert_eq!(
            next_after(
                false,
                "2026-08-03 09:00",
                "Asia/Taipei",
                at("2026-08-01 00:00")
            )
            .unwrap(),
            Some("2026-08-03 01:00:00".to_string())
        );
    }

    #[test]
    fn once_已經過去的回_none() {
        assert_eq!(
            next_after(
                false,
                "2026-08-01 09:00",
                "Asia/Taipei",
                at("2026-08-05 00:00")
            )
            .unwrap(),
            None
        );
    }

    #[test]
    fn once_剛好等於參考時間回_none() {
        assert_eq!(
            next_after(
                false,
                "2026-08-04 09:00",
                "Asia/Taipei",
                at("2026-08-04 01:00")
            )
            .unwrap(),
            None
        );
    }

    #[test]
    fn once_規格自帶時區時不覆寫() {
        assert_eq!(
            next_after(
                false,
                "2026-08-03T09:00:00+00:00",
                "Asia/Taipei",
                at("2026-08-01 00:00"),
            )
            .unwrap(),
            Some("2026-08-03 09:00:00".to_string())
        );
    }

    #[test]
    fn once_看不懂的時間當場擋下() {
        for spec in ["明天早上", "2026-13-01 09:00", ""] {
            assert!(next_after(false, spec, "Asia/Taipei", at("2026-08-01 00:00")).is_err());
        }
    }

    #[test]
    fn cron_每天九點算的是台北的九點() {
        assert_eq!(
            next_after(true, "0 9 * * *", "Asia/Taipei", at("2026-08-02 00:00")).unwrap(),
            Some("2026-08-02 01:00:00".to_string())
        );
    }

    #[test]
    fn cron_剛好在觸發時間上會給下一次() {
        assert_eq!(
            next_after(true, "0 9 * * *", "Asia/Taipei", at("2026-08-04 01:00")).unwrap(),
            Some("2026-08-05 01:00:00".to_string())
        );
    }

    #[test]
    fn cron_壞的規格當場擋下() {
        for spec in ["每天九點", "0 9 * *", "99 * * * *"] {
            assert!(
                next_after(true, spec, "Asia/Taipei", at("2026-08-01 00:00")).is_err(),
                "spec {spec:?} 應該要壞掉"
            );
        }
    }

    #[test]
    fn 認不得的時區當場擋下() {
        assert!(next_after(true, "0 9 * * *", "Mars/Olympus", at("2026-08-01 00:00")).is_err());
    }

    #[test]
    fn parse_sqlite_讀回_utc_時間() {
        let dt = parse_sqlite("2026-08-02 01:00:00").unwrap();
        assert_eq!(dt.to_string(), "2026-08-02 01:00:00 UTC");
    }
}
