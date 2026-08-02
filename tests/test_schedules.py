"""排程時間計算。

這裡的錯誤是靜默的——算錯不會噴例外，只會在半夜什麼都沒發生。
所以測試盯的是「時區有沒有真的換算」跟「壞規格有沒有當場擋下」。
"""

from datetime import UTC, datetime

import pytest

from telebrain.schedules import BadSchedule, next_after


def at(text: str) -> datetime:
    return datetime.fromisoformat(text).replace(tzinfo=UTC)


class TestOnce:
    def test_未來的時間換算成_utc(self):
        # Asia/Taipei 是 UTC+8，早上九點就是前一天凌晨一點。
        assert (
            next_after("once", "2026-08-03 09:00", "Asia/Taipei", at("2026-08-01 00:00"))
            == "2026-08-03 01:00:00"
        )

    def test_已經過去的回_none(self):
        assert (
            next_after("once", "2026-08-01 09:00", "Asia/Taipei", at("2026-08-05 00:00"))
            is None
        )

    def test_規格自帶時區時不覆寫(self):
        assert (
            next_after("once", "2026-08-03T09:00:00+00:00", "Asia/Taipei", at("2026-08-01 00:00"))
            == "2026-08-03 09:00:00"
        )

    @pytest.mark.parametrize("spec", ["明天早上", "2026-13-01 09:00", ""])
    def test_看不懂的時間當場擋下(self, spec):
        with pytest.raises(BadSchedule):
            next_after("once", spec, "Asia/Taipei", at("2026-08-01 00:00"))


class TestCron:
    def test_每天九點算的是台北的九點(self):
        assert (
            next_after("cron", "0 9 * * *", "Asia/Taipei", at("2026-08-02 00:00"))
            == "2026-08-02 01:00:00"
        )

    def test_剛好在觸發時間上會給下一次(self):
        """回傳的一定是嚴格晚於 after 的時間，否則排程器會在同一秒重複觸發。"""
        assert (
            next_after("cron", "0 9 * * *", "Asia/Taipei", at("2026-08-02 01:00"))
            == "2026-08-03 01:00:00"
        )

    @pytest.mark.parametrize("spec", ["每天九點", "0 9 * *", "99 * * * *"])
    def test_壞的_cron_當場擋下(self, spec):
        with pytest.raises(BadSchedule):
            next_after("cron", spec, "Asia/Taipei", at("2026-08-01 00:00"))


class TestGuards:
    def test_認不得的時區(self):
        with pytest.raises(BadSchedule):
            next_after("cron", "0 9 * * *", "Mars/Olympus", at("2026-08-01 00:00"))

    def test_認不得的_trigger_type(self):
        with pytest.raises(BadSchedule):
            next_after("每小時", "0 9 * * *", "Asia/Taipei", at("2026-08-01 00:00"))
