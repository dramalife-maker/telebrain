"""排程時間計算。

驗證 is_recurring / cron 雙語意、時區換算與壞規格當場擋下。
"""

from datetime import UTC, datetime

import pytest

from telebrain.config import SchedulerConfig
from telebrain.schedules import BadSchedule, next_after


def at(text: str) -> datetime:
    return datetime.fromisoformat(text).replace(tzinfo=UTC)


class TestSchedulerTimezoneConfig:
    def test_預設時區為_asia_taipei(self):
        assert SchedulerConfig().timezone == "Asia/Taipei"

    def test_可由設定覆蓋(self):
        assert SchedulerConfig(timezone="UTC").timezone == "UTC"


class TestOnce:
    def test_未來的時間換算成_utc(self):
        # Asia/Taipei UTC+8：本地 09:00 → UTC 01:00。
        assert (
            next_after(False, "2026-08-03 09:00", "Asia/Taipei", at("2026-08-01 00:00"))
            == "2026-08-03 01:00:00"
        )

    def test_已經過去的回_none(self):
        assert (
            next_after(False, "2026-08-01 09:00", "Asia/Taipei", at("2026-08-05 00:00"))
            is None
        )

    def test_剛好等於參考時間回_none(self):
        assert (
            next_after(False, "2026-08-04 09:00", "Asia/Taipei", at("2026-08-04 01:00"))
            is None
        )

    def test_規格自帶時區時不覆寫(self):
        assert (
            next_after(
                False, "2026-08-03T09:00:00+00:00", "Asia/Taipei", at("2026-08-01 00:00")
            )
            == "2026-08-03 09:00:00"
        )

    @pytest.mark.parametrize("spec", ["明天早上", "2026-13-01 09:00", ""])
    def test_看不懂的時間當場擋下(self, spec):
        with pytest.raises(BadSchedule):
            next_after(False, spec, "Asia/Taipei", at("2026-08-01 00:00"))


class TestCron:
    def test_每天九點算的是台北的九點(self):
        assert (
            next_after(True, "0 9 * * *", "Asia/Taipei", at("2026-08-02 00:00"))
            == "2026-08-02 01:00:00"
        )

    def test_剛好在觸發時間上會給下一次(self):
        """spec Example: daily 09:00 cron after 2026-08-04T01:00:00Z → next day。"""
        assert (
            next_after(True, "0 9 * * *", "Asia/Taipei", at("2026-08-04 01:00"))
            == "2026-08-05 01:00:00"
        )

    @pytest.mark.parametrize("spec", ["每天九點", "0 9 * *", "99 * * * *"])
    def test_壞的_cron_當場擋下(self, spec):
        with pytest.raises(BadSchedule):
            next_after(True, spec, "Asia/Taipei", at("2026-08-01 00:00"))


class TestGuards:
    def test_認不得的時區(self):
        with pytest.raises(BadSchedule):
            next_after(True, "0 9 * * *", "Mars/Olympus", at("2026-08-01 00:00"))
