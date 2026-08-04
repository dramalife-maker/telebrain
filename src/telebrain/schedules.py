"""排程的時間計算。MCP server 建排程和排程器推進時間都用這裡。

時間一律以 UTC 存進 DB，格式對齊 SQLite 的 datetime('now')。
`cron` 欄位身兼兩種語意：is_recurring=True 時為 cron 運算式，
False 時為 once 的本地時間 ISO 字串（無 tzinfo 則視為 timezone 參數）。
"""

from __future__ import annotations

from datetime import UTC, datetime
from zoneinfo import ZoneInfo, ZoneInfoNotFoundError

from croniter import croniter
from croniter import CroniterBadCronError, CroniterBadDateError

SQLITE_FORMAT = "%Y-%m-%d %H:%M:%S"


class BadSchedule(ValueError):
    """排程規格寫錯。"""


def next_after(
    is_recurring: bool,
    cron: str,
    timezone: str,
    after: datetime | None = None,
) -> str | None:
    """算出 `after` 之後的下一次觸發時間（UTC 字串）。

    回 None 代表 once 的時間已過期（at or before `after`）。
    """
    tz = _zone(timezone)
    base = (after or datetime.now(UTC)).astimezone(tz)

    if not is_recurring:
        when = _parse_once(cron, tz)
        return _to_utc_text(when) if when > base else None

    try:
        return _to_utc_text(croniter(cron, base).get_next(datetime))
    except (CroniterBadCronError, CroniterBadDateError, ValueError) as exc:
        raise BadSchedule(f"cron 規格看不懂：{cron!r}（{exc}）") from exc


def parse_sqlite(text: str) -> datetime:
    """把 DB 裡的時間字串讀回來（一律是 UTC）。"""
    return datetime.strptime(text, SQLITE_FORMAT).replace(tzinfo=UTC)


def _zone(timezone: str) -> ZoneInfo:
    try:
        return ZoneInfo(timezone)
    except (ZoneInfoNotFoundError, ValueError) as exc:
        raise BadSchedule(f"認不得的時區 {timezone!r}") from exc


def _parse_once(spec: str, tz: ZoneInfo) -> datetime:
    try:
        when = datetime.fromisoformat(spec.strip())
    except ValueError as exc:
        raise BadSchedule(
            f"once 的時間要像 '2026-08-03 09:00'，收到 {spec!r}"
        ) from exc
    # 無時區則套用排程宣告時區（非伺服器本地）。
    return when.replace(tzinfo=tz) if when.tzinfo is None else when


def _to_utc_text(when: datetime) -> str:
    return when.astimezone(UTC).strftime(SQLITE_FORMAT)
