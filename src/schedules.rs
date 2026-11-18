//! 排程的時間計算。MCP server 建排程（M6）和排程器推進時間都用這裡。
//!
//! 對應 Python 版 `schedules.py`。時間一律以 UTC 存進 DB，格式對齊 SQLite
//! 的 `datetime('now')`。`cron` 欄位身兼兩種語意：`is_recurring=true` 時為
//! cron 運算式，`false` 時為 once 的本地時間 ISO 字串（無時區則視為
//! `timezone` 參數）。

use std::str::FromStr;

use chrono::{DateTime, Duration, NaiveDate, NaiveDateTime, TimeZone, Utc};
use chrono_tz::Tz;
use croner::Cron;

pub const SQLITE_FORMAT: &str = "%Y-%m-%d %H:%M:%S";

/// 排程規格寫錯。
#[derive(Debug, thiserror::Error)]
#[error("{0}")]
pub struct BadSchedule(pub String);

/// 依時區把 UTC 瞬間換成本地 `YYYY-MM-DD`。
pub fn local_today(timezone: &str, now: DateTime<Utc>) -> Result<String, BadSchedule> {
    let tz = zone(timezone)?;
    Ok(now.with_timezone(&tz).format("%Y-%m-%d").to_string())
}

/// 依時區把 UTC 瞬間換成本地 `YYYY-MM-DD HH:MM`。
pub fn local_minute(timezone: &str, now: DateTime<Utc>) -> Result<String, BadSchedule> {
    let tz = zone(timezone)?;
    Ok(now.with_timezone(&tz).format("%Y-%m-%d %H:%M").to_string())
}

/// 解析待辦 `due_at`：只接受 `YYYY-MM-DD` 或 `YYYY-MM-DD HH:MM`（且為真實日期）。
/// 其他字串回 `(None, None)`；空／空白視為未排。
pub fn parse_todo_due_at(due_at: &str) -> (Option<String>, Option<String>) {
    let trimmed = due_at.trim();
    if trimmed.is_empty() {
        return (None, None);
    }
    if let Ok(date) = NaiveDate::parse_from_str(trimmed, "%Y-%m-%d") {
        return (Some(date.format("%Y-%m-%d").to_string()), None);
    }
    if let Ok(dt) = NaiveDateTime::parse_from_str(trimmed, "%Y-%m-%d %H:%M") {
        return (
            Some(dt.date().format("%Y-%m-%d").to_string()),
            Some(dt.format("%H:%M").to_string()),
        );
    }
    (None, None)
}

/// `due_at` 是否為可寫入的合法格式（空白＝未排，視為合法）。
pub fn is_valid_todo_due_at(due_at: &str) -> bool {
    let trimmed = due_at.trim();
    if trimmed.is_empty() {
        return true;
    }
    if NaiveDate::parse_from_str(trimmed, "%Y-%m-%d").is_ok() {
        return true;
    }
    NaiveDateTime::parse_from_str(trimmed, "%Y-%m-%d %H:%M").is_ok()
}

/// 排程在 `[from, to]`（含）本地日期範圍內、嚴格晚於 `now` 的每日第一次觸發。
///
/// 回傳 `(本地日期, HH:MM)`；每日最多一筆。無法計算時回 `BadSchedule`。
pub fn expand_schedule_occurrences(
    is_recurring: bool,
    cron: &str,
    timezone: &str,
    from: NaiveDate,
    to: NaiveDate,
    now: DateTime<Utc>,
) -> Result<Vec<(NaiveDate, String)>, BadSchedule> {
    if to < from {
        return Ok(Vec::new());
    }
    let tz = zone(timezone)?;
    let from_start = tz
        .from_local_datetime(&from.and_hms_opt(0, 0, 0).unwrap())
        .single()
        .ok_or_else(|| BadSchedule(format!("無法定位起始日 {from} @ {timezone}")))?;
    let mut after = if now > from_start.with_timezone(&Utc) {
        now
    } else {
        from_start.with_timezone(&Utc)
    };
    // next_after 對基準點採 exclusive；日界用前一秒讓當日 00:00 仍可命中。
    if after == from_start.with_timezone(&Utc) {
        after -= Duration::seconds(1);
    }

    let mut out = Vec::new();
    loop {
        let Some(utc_text) = next_after(is_recurring, cron, timezone, after)? else {
            break;
        };
        let utc = parse_sqlite(&utc_text)
            .map_err(|exc| BadSchedule(format!("展開結果不是合法 UTC 時間 {utc_text:?}：{exc}")))?;
        let local = utc.with_timezone(&tz);
        let date = local.date_naive();
        if date > to {
            break;
        }
        if date >= from {
            out.push((date, local.format("%H:%M").to_string()));
        }
        let next_day = date
            .succ_opt()
            .ok_or_else(|| BadSchedule("日期溢位".into()))?;
        let next_start = tz
            .from_local_datetime(&next_day.and_hms_opt(0, 0, 0).unwrap())
            .single()
            .ok_or_else(|| BadSchedule(format!("無法定位隔日 {next_day} @ {timezone}")))?;
        after = next_start.with_timezone(&Utc) - Duration::seconds(1);
        if !is_recurring {
            break;
        }
    }
    Ok(out)
}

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

    #[test]
    fn local_today_跟著時區換日() {
        assert_eq!(
            local_today("Asia/Taipei", at("2026-11-05 17:00")).unwrap(),
            "2026-11-06"
        );
        assert_eq!(
            local_today("UTC", at("2026-11-05 17:00")).unwrap(),
            "2026-11-05"
        );
    }

    #[test]
    fn parse_todo_due_at_合法與無法解析() {
        assert_eq!(
            parse_todo_due_at("2026-11-06 09:00"),
            (Some("2026-11-06".into()), Some("09:00".into()))
        );
        assert_eq!(
            parse_todo_due_at("2026-11-06"),
            (Some("2026-11-06".into()), None)
        );
        assert_eq!(parse_todo_due_at("next Friday"), (None, None));
        assert!(!is_valid_todo_due_at("2026-13-40"));
        assert!(is_valid_todo_due_at("2026-11-07"));
        assert!(is_valid_todo_due_at(""));
    }

    #[test]
    fn expand_平日_cron_只含實際執行日() {
        use chrono::NaiveDate;
        // 2026-11-06 週五～11-09 一；UTC 11-05 16:00 = Taipei 週五 00:00
        let from = NaiveDate::from_ymd_opt(2026, 11, 6).unwrap();
        let to = NaiveDate::from_ymd_opt(2026, 11, 9).unwrap();
        let got = expand_schedule_occurrences(
            true,
            "0 7 * * 1-5",
            "Asia/Taipei",
            from,
            to,
            at("2026-11-05 16:00"),
        )
        .unwrap();
        assert_eq!(
            got,
            vec![
                (
                    NaiveDate::from_ymd_opt(2026, 11, 6).unwrap(),
                    "07:00".into()
                ),
                (
                    NaiveDate::from_ymd_opt(2026, 11, 9).unwrap(),
                    "07:00".into()
                ),
            ]
        );
    }

    #[test]
    fn expand_每分鐘_cron_四十二天內每天一筆() {
        use chrono::NaiveDate;
        let from = NaiveDate::from_ymd_opt(2026, 11, 6).unwrap();
        let to = NaiveDate::from_ymd_opt(2026, 12, 17).unwrap();
        let got = expand_schedule_occurrences(
            true,
            "* * * * *",
            "Asia/Taipei",
            from,
            to,
            at("2026-11-05 16:00"),
        )
        .unwrap();
        assert_eq!(got.len(), 42);
        assert_eq!(got[0].0, from);
        assert_eq!(got[41].0, to);
        let days: std::collections::BTreeSet<_> = got.iter().map(|(d, _)| *d).collect();
        assert_eq!(days.len(), 42);
    }

    #[test]
    fn expand_單次排程_在範圍內才出現() {
        use chrono::NaiveDate;
        let from = NaiveDate::from_ymd_opt(2026, 11, 1).unwrap();
        let to = NaiveDate::from_ymd_opt(2026, 11, 10).unwrap();
        let got = expand_schedule_occurrences(
            false,
            "2026-11-07 09:30",
            "Asia/Taipei",
            from,
            to,
            at("2026-11-01 00:00"),
        )
        .unwrap();
        assert_eq!(
            got,
            vec![(
                NaiveDate::from_ymd_opt(2026, 11, 7).unwrap(),
                "09:30".into()
            )]
        );
        let past = expand_schedule_occurrences(
            false,
            "2026-11-07 09:30",
            "Asia/Taipei",
            from,
            to,
            at("2026-11-07 02:00"),
        )
        .unwrap();
        assert!(past.is_empty());
    }

    #[test]
    fn expand_不含現在之前的觸發_且跨時區換日() {
        use chrono::NaiveDate;
        // UTC 2026-11-05 17:00 = Taipei 週五 01:00 → 當日 07:00 仍會出現
        // UTC 2026-11-06 00:00 = Taipei 週五 08:00 → 當日 07:00 已過，下一次週一
        let from = NaiveDate::from_ymd_opt(2026, 11, 6).unwrap();
        let to = NaiveDate::from_ymd_opt(2026, 11, 9).unwrap();
        assert_eq!(
            expand_schedule_occurrences(
                true,
                "0 7 * * 1-5",
                "Asia/Taipei",
                from,
                to,
                at("2026-11-05 17:00"),
            )
            .unwrap(),
            vec![
                (
                    NaiveDate::from_ymd_opt(2026, 11, 6).unwrap(),
                    "07:00".into()
                ),
                (
                    NaiveDate::from_ymd_opt(2026, 11, 9).unwrap(),
                    "07:00".into()
                ),
            ]
        );
        assert_eq!(
            expand_schedule_occurrences(
                true,
                "0 7 * * 1-5",
                "Asia/Taipei",
                from,
                to,
                at("2026-11-06 00:00"),
            )
            .unwrap(),
            vec![(
                NaiveDate::from_ymd_opt(2026, 11, 9).unwrap(),
                "07:00".into()
            )]
        );
    }
}
