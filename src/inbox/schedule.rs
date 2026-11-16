//! Inbox digest 內建時刻：依 `scheduler_timezone` 與 SQLite 時刻列表判定是否到期。
//!
//! 不寫入 `schedules` 表；到期狀態由呼叫端以 `last_completed_period_end` 持久化。

use std::str::FromStr;

use chrono::{DateTime, Datelike, Duration, NaiveTime, TimeZone, Timelike, Utc};
use chrono_tz::Tz;

use crate::config::InboxConfig;

/// 一次到期 digest 的分析視窗（UTC + period_id）。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct DigestWindow {
    pub period_start: DateTime<Utc>,
    pub period_end: DateTime<Utc>,
    /// `{YYYYMMDD}-{HHmm}-{HHmm}`，日期為視窗結束日（scheduler_timezone 本地）。
    pub period_id: String,
}

/// 解析錯誤：時區無法辨識，或時刻列表正規化後仍無合法 `HH:MM`。
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum DueDigestError {
    BadTimezone(String),
    NoValidTimes,
    /// `now` 未超過 `last_completed_period_end`（時鐘回撥等）。
    NotAfterLast,
}

/// 若 `now` 已過某個尚未完成的設定時刻，回傳該次 digest 視窗。
///
/// `last_completed_period_end`：上次成功 digest 的視窗結束（UTC）；`None` 表示尚無成功紀錄。
/// 無成功紀錄時只考慮「今天」已到期的最早設定時刻（首次視窗起點為前一個循環時刻）。
/// 有成功紀錄時，回補 `(last, now]` 內最早尚未完成的設定時刻。
pub fn due_digest_window(
    now: DateTime<Utc>,
    timezone: &str,
    digest_times: &[String],
    last_completed_period_end: Option<DateTime<Utc>>,
) -> Result<Option<DigestWindow>, DueDigestError> {
    let tz =
        Tz::from_str(timezone).map_err(|_| DueDigestError::BadTimezone(timezone.to_string()))?;
    let times = parse_digest_times(digest_times)?;
    let local_now = now.with_timezone(&tz);

    let due_end = match last_completed_period_end {
        None => earliest_slot_on_day(local_now.date_naive(), &tz, &times, now),
        Some(last) => slot_ends_after(last, now, &tz, &times).into_iter().next(),
    };

    let Some(period_end) = due_end else {
        return Ok(None);
    };

    let period_start = match last_completed_period_end {
        Some(last) if last < period_end => last,
        _ => previous_slot_start(period_end, &tz, &times),
    };

    Ok(Some(DigestWindow {
        period_id: format_period_id(period_start, period_end, &tz),
        period_start,
        period_end,
    }))
}

/// 強制視窗：不受 `digest_times` 是否到期約束。`period_end` 恆為 `now`；
/// `period_start` 沿用 `last_completed_period_end`（若有且早於 `now`），否則用
/// 與 [`due_digest_window`] 相同的「前一個循環時刻」規則。
pub fn force_digest_window(
    now: DateTime<Utc>,
    timezone: &str,
    digest_times: &[String],
    last_completed_period_end: Option<DateTime<Utc>>,
) -> Result<DigestWindow, DueDigestError> {
    let tz =
        Tz::from_str(timezone).map_err(|_| DueDigestError::BadTimezone(timezone.to_string()))?;
    let times = parse_digest_times(digest_times)?;

    if let Some(last) = last_completed_period_end
        && now <= last
    {
        return Err(DueDigestError::NotAfterLast);
    }

    let period_end = now;
    let period_start = match last_completed_period_end {
        Some(last) if last < period_end => last,
        _ => previous_slot_start(period_end, &tz, &times),
    };

    Ok(DigestWindow {
        period_id: format_period_id(period_start, period_end, &tz),
        period_start,
        period_end,
    })
}

/// 計算下一次 digest 時刻（UTC）；未設定時回傳 None。
pub fn next_digest_time(
    now: DateTime<Utc>,
    timezone: &str,
    digest_times: &[String],
) -> Option<DateTime<Utc>> {
    let tz = Tz::from_str(timezone).ok()?;
    let mut times: Vec<NaiveTime> = digest_times
        .iter()
        .map(|s| s.trim())
        .filter(|s| !s.is_empty())
        .filter_map(|s| NaiveTime::parse_from_str(s, "%H:%M").ok())
        .collect();
    times.sort();
    times.dedup();
    if times.is_empty() {
        return None;
    }
    let local_now = now.with_timezone(&tz);
    let today = local_now.date_naive();
    for t in &times {
        let naive = today.and_time(*t);
        if let Some(dt) = tz.from_local_datetime(&naive).single() {
            let utc = dt.with_timezone(&Utc);
            if utc > now {
                return Some(utc);
            }
        }
    }
    let tomorrow = today + Duration::days(1);
    for t in &times {
        let naive = tomorrow.and_time(*t);
        if let Some(dt) = tz.from_local_datetime(&naive).single() {
            let utc = dt.with_timezone(&Utc);
            if utc > now {
                return Some(utc);
            }
        }
    }
    None
}

fn earliest_slot_on_day(
    day: chrono::NaiveDate,
    tz: &Tz,
    times: &[NaiveTime],
    now: DateTime<Utc>,
) -> Option<DateTime<Utc>> {
    times.iter().find_map(|t| {
        let naive = day.and_time(*t);
        tz.from_local_datetime(&naive)
            .single()
            .map(|d| d.with_timezone(&Utc))
            .filter(|utc| *utc <= now)
    })
}

fn slot_ends_after(
    after: DateTime<Utc>,
    until: DateTime<Utc>,
    tz: &Tz,
    times: &[NaiveTime],
) -> Vec<DateTime<Utc>> {
    let local_after = after.with_timezone(tz);
    let local_until = until.with_timezone(tz);
    let mut day = local_after.date_naive();
    let end_day = local_until.date_naive();
    let mut ends = Vec::new();
    while day <= end_day {
        for t in times {
            let naive = day.and_time(*t);
            if let Some(dt) = tz.from_local_datetime(&naive).single() {
                let utc = dt.with_timezone(&Utc);
                if utc > after && utc <= until {
                    ends.push(utc);
                }
            }
        }
        day += Duration::days(1);
    }
    ends.sort();
    ends
}

fn parse_digest_times(digest_times: &[String]) -> Result<Vec<NaiveTime>, DueDigestError> {
    let normalized = InboxConfig::normalize_digest_times(digest_times.to_vec());
    let mut times: Vec<NaiveTime> = normalized
        .iter()
        .filter_map(|s| NaiveTime::parse_from_str(s.trim(), "%H:%M").ok())
        .collect();
    times.sort();
    times.dedup();
    if times.is_empty() {
        return Err(DueDigestError::NoValidTimes);
    }
    Ok(times)
}

fn previous_slot_start(period_end: DateTime<Utc>, tz: &Tz, times: &[NaiveTime]) -> DateTime<Utc> {
    let local_end = period_end.with_timezone(tz);
    let end_time = local_end.time();
    // 找嚴格早於 end_time 的最大時刻；若無則用前一日最後一個時刻。
    if let Some(prev) = times.iter().rev().find(|t| **t < end_time) {
        let naive = local_end.date_naive().and_time(*prev);
        return tz
            .from_local_datetime(&naive)
            .single()
            .map(|d| d.with_timezone(&Utc))
            .unwrap_or(period_end - Duration::hours(12));
    }
    let prev = *times.last().expect("times non-empty");
    let naive = (local_end.date_naive() - Duration::days(1)).and_time(prev);
    tz.from_local_datetime(&naive)
        .single()
        .map(|d| d.with_timezone(&Utc))
        .unwrap_or(period_end - Duration::hours(12))
}

fn format_period_id(start: DateTime<Utc>, end: DateTime<Utc>, tz: &Tz) -> String {
    let local_start = start.with_timezone(tz);
    let local_end = end.with_timezone(tz);
    format!(
        "{:04}{:02}{:02}-{:02}{:02}-{:02}{:02}",
        local_end.year(),
        local_end.month(),
        local_end.day(),
        local_start.hour(),
        local_start.minute(),
        local_end.hour(),
        local_end.minute()
    )
}

#[cfg(test)]
mod tests {
    use super::*;
    use chrono::TimeZone;

    fn taipei(ymd: &str, hm: &str) -> DateTime<Utc> {
        let naive = chrono::NaiveDateTime::parse_from_str(&format!("{ymd} {hm}"), "%Y-%m-%d %H:%M")
            .unwrap();
        chrono_tz::Asia::Taipei
            .from_local_datetime(&naive)
            .single()
            .unwrap()
            .with_timezone(&Utc)
    }

    #[test]
    fn default_times_fire_in_scheduler_timezone() {
        let now = taipei("2026-09-05", "12:30");
        let window = due_digest_window(now, "Asia/Taipei", &["12:30".into(), "20:00".into()], None)
            .unwrap()
            .expect("12:30 local should be due");
        assert_eq!(window.period_id, "20260905-2000-1230");
        assert_eq!(window.period_end, now);
        assert_eq!(window.period_start, taipei("2026-09-04", "20:00"));
    }

    #[test]
    fn updated_times_are_used_without_redeploying_code() {
        let at_1230 = taipei("2026-09-05", "12:30");
        let first = due_digest_window(
            at_1230,
            "Asia/Taipei",
            &["09:00".into(), "18:00".into()],
            None,
        )
        .unwrap()
        .expect("past 09:00 should still be due once");
        assert_eq!(first.period_id, "20260905-1800-0900");

        let after_0900 = due_digest_window(
            at_1230,
            "Asia/Taipei",
            &["09:00".into(), "18:00".into()],
            Some(first.period_end),
        )
        .unwrap();
        assert!(
            after_0900.is_none(),
            "12:30 is not a configured time after 09:00 completed"
        );

        let at_1800 = taipei("2026-09-05", "18:00");
        let second = due_digest_window(
            at_1800,
            "Asia/Taipei",
            &["09:00".into(), "18:00".into()],
            Some(first.period_end),
        )
        .unwrap()
        .expect("18:00 should fire");
        assert_eq!(second.period_id, "20260905-0900-1800");
        assert_eq!(second.period_start, first.period_end);
    }

    #[test]
    fn before_slot_is_not_due() {
        let now = taipei("2026-09-05", "12:29");
        let window = due_digest_window(
            now,
            "Asia/Taipei",
            &InboxConfig::default().digest_times,
            None,
        )
        .unwrap();
        assert!(window.is_none());
    }

    #[test]
    fn force_window_mid_afternoon_after_morning_completion() {
        let last = taipei("2026-09-07", "12:30");
        let now = taipei("2026-09-07", "14:00");
        let window = force_digest_window(
            now,
            "Asia/Taipei",
            &["12:30".into(), "20:00".into()],
            Some(last),
        )
        .unwrap();
        assert_eq!(window.period_start, last);
        assert_eq!(window.period_end, now);
    }

    #[test]
    fn force_window_first_run_uses_previous_slot_start() {
        let now = taipei("2026-09-05", "14:00");
        let window =
            force_digest_window(now, "Asia/Taipei", &["12:30".into(), "20:00".into()], None)
                .unwrap();
        assert_eq!(window.period_end, now);
        assert_eq!(window.period_start, taipei("2026-09-05", "12:30"));
    }

    #[test]
    fn force_window_now_not_after_last_is_error() {
        let last = taipei("2026-09-05", "14:00");
        let err = force_digest_window(
            last,
            "Asia/Taipei",
            &["12:30".into(), "20:00".into()],
            Some(last),
        )
        .unwrap_err();
        assert_eq!(err, DueDigestError::NotAfterLast);
    }

    #[test]
    fn empty_times_normalize_to_defaults() {
        let now = taipei("2026-09-05", "20:00");
        let window =
            due_digest_window(now, "Asia/Taipei", &[], Some(taipei("2026-09-05", "12:30")))
                .unwrap()
                .expect("empty list uses default 20:00");
        assert_eq!(window.period_id, "20260905-1230-2000");
        assert_eq!(window.period_start, taipei("2026-09-05", "12:30"));
        assert_eq!(window.period_end, now);
    }

    #[test]
    fn next_digest_time_calc() {
        let now = taipei("2026-09-05", "10:00");
        let times = vec!["12:30".to_string(), "20:00".to_string()];
        let next = next_digest_time(now, "Asia/Taipei", &times).unwrap();
        assert_eq!(next, taipei("2026-09-05", "12:30"));

        let now_after = taipei("2026-09-05", "21:00");
        let next_tomorrow = next_digest_time(now_after, "Asia/Taipei", &times).unwrap();
        assert_eq!(next_tomorrow, taipei("2026-09-06", "12:30"));

        assert_eq!(next_digest_time(now, "Asia/Taipei", &[]), None);
    }
}
