"""排程器。

這裡的 bug 都不會當場報錯，只會在半夜安靜地做錯事——重跑一整輪、
在錯的時間動手、或什麼都沒發生。所以測試盯的是時間推進的順序跟邊界。
"""

from datetime import UTC, datetime, timedelta

import pytest

from telebrain.config import SchedulerConfig
from telebrain.db.store import Store
from telebrain.scheduler import Scheduler


class FakeChat:
    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[str] = []

    async def send(self, conversation_id, text, **kwargs):
        self.sent.append(text)
        return "1"


def at(text: str) -> datetime:
    return datetime.fromisoformat(text).replace(tzinfo=UTC)


@pytest.fixture
def store(tmp_path):
    s = Store(tmp_path / "t.db")
    s._con.execute(
        "INSERT INTO projects (name, path, writable) VALUES ('web', 'D:/repo/web', 1)"
    )
    yield s
    s.close()


@pytest.fixture
def chat():
    return FakeChat()


@pytest.fixture
def scheduler(store, chat):
    return Scheduler(
        store=store,
        chat=chat,
        group_id="-100",
        config=SchedulerConfig(max_lateness_minutes=30),
    )


def add_schedule(
    store,
    *,
    action="notify",
    payload='{"text": "起床"}',
    trigger_type="cron",
    spec="0 9 * * *",
    next_run_at="2026-08-02 01:00:00",
):
    cur = store._con.execute(
        "INSERT INTO schedules (trigger_type, trigger_spec, timezone, action_type,"
        " action_payload, next_run_at) VALUES (?, ?, 'Asia/Taipei', ?, ?, ?)",
        (trigger_type, spec, action, payload, next_run_at),
    )
    return int(cur.lastrowid)


def schedule_row(store, schedule_id):
    return store._con.execute(
        "SELECT * FROM schedules WHERE id = ?", (schedule_id,)
    ).fetchone()


class TestNotify:
    async def test_送出通知並推進時間(self, scheduler, store, chat):
        sid = add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert any("起床" in t for t in chat.sent)
        assert schedule_row(store, sid)["next_run_at"] == "2026-08-03 01:00:00"

    async def test_同一輪不會重複觸發(self, scheduler, store, chat):
        """時間沒推進的話，每 30 秒就會再送一次同樣的通知。"""
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:00"))
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert len(chat.sent) == 1

    async def test_還沒到時間不會觸發(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 00:59"))
        assert chat.sent == []


class TestLateness:
    async def test_遲到太久就跳過但仍然告知(self, scheduler, store, chat):
        """安靜略過比執行更糟——使用者會以為它跑過了。"""
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 09:00"))  # 晚了八小時

        assert any("錯過" in t and "跳過" in t for t in chat.sent)
        assert not any("起床" in t for t in chat.sent)

    async def test_跳過之後時間照樣推進(self, scheduler, store):
        """不推進的話下一輪還是遲到，會一路卡在同一筆上。"""
        sid = add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 09:00"))
        assert schedule_row(store, sid)["next_run_at"] == "2026-08-03 01:00:00"

    async def test_只遲到一點還是照跑(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:20"))
        assert any("起床" in t for t in chat.sent)


class TestOnce:
    async def test_跑完就停用而不是刪掉(self, scheduler, store, chat):
        sid = add_schedule(
            store, trigger_type="once", spec="2026-08-02 09:00",
            next_run_at="2026-08-02 01:00:00",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        row = schedule_row(store, sid)
        assert row is not None, "要留著讓使用者看得到它存在過"
        assert row["enabled"] == 0
        assert row["next_run_at"] is None
        assert any("起床" in t for t in chat.sent)

    async def test_停用後不再觸發(self, scheduler, store, chat):
        add_schedule(
            store, trigger_type="once", spec="2026-08-02 09:00",
            next_run_at="2026-08-02 01:00:00",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        await scheduler.tick(now=at("2026-08-02 01:01"))
        assert len(chat.sent) == 1


class TestAgentDispatch:
    async def test_建出一筆不可互動的_run(self, scheduler, store):
        add_schedule(
            store,
            action="agent",
            payload='{"task": "跑測試", "project_id": 1, "agent": "claude-code"}',
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        run = store.claim_next_pending()
        assert run is not None
        assert run.payload["task"] == "跑測試"
        assert run.source == "schedule"
        assert run.project_id == 1
        # 半夜沒有人可以回答權限徵詢。這個旗標讓 decide() 走 SCHEDULE 分支。
        assert run.interactive is False

    async def test_專案不見了就停用並告知(self, scheduler, store, chat):
        """照樣建 run 的話 executor 會拿到一個什麼都不能做的任務，白跑一趟。"""
        sid = add_schedule(
            store, action="agent", payload='{"task": "跑測試", "project_id": 99}'
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert schedule_row(store, sid)["enabled"] == 0
        assert any("專案" in t for t in chat.sent)
        assert store.claim_next_pending() is None


class TestResilience:
    async def test_壞掉的_cron_會停用而不是每輪重撞(self, scheduler, store):
        sid = add_schedule(store, spec="這不是 cron")
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert schedule_row(store, sid)["enabled"] == 0

    async def test_一筆壞掉不影響其他排程(self, scheduler, store, chat):
        add_schedule(store, spec="這不是 cron")
        add_schedule(store, payload='{"text": "第二筆"}')
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert any("第二筆" in t for t in chat.sent)

    async def test_停用的排程不會被撿走(self, scheduler, store, chat):
        sid = add_schedule(store)
        store.disable_schedule(sid)
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert chat.sent == []


class TestCrashOrdering:
    async def test_先推進時間再執行動作(self, store, chat):
        """順序反過來的話，執行途中掛掉會在開機後把同一筆重跑到死。

        少跑一次是可以接受的，無限重跑不是。
        """
        sid = add_schedule(store)

        class Exploding(FakeChat):
            async def send(self, *a, **kw):
                raise RuntimeError("Telegram 掛了")

        scheduler = Scheduler(
            store=store, chat=Exploding(), group_id="-100", config=SchedulerConfig()
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert schedule_row(store, sid)["next_run_at"] == "2026-08-03 01:00:00"


class TestSchemaGuard:
    def test_不能再建立_shell_排程(self, store):
        """schema 層面就擋掉。沒人產生也沒人執行的值只會變成陷阱。"""
        import sqlite3

        with pytest.raises(sqlite3.IntegrityError):
            store._con.execute(
                "INSERT INTO schedules (trigger_type, trigger_spec, action_type,"
                " action_payload) VALUES ('cron', '0 9 * * *', 'shell', '{}')"
            )


class TestPollDefaults:
    def test_預設值撐得住(self):
        c = SchedulerConfig()
        assert c.poll_interval_seconds > 0
        # 輪詢間隔必須遠小於容忍的遲到時間，否則正常運作也會被判成遲到。
        assert timedelta(minutes=c.max_lateness_minutes) > timedelta(
            seconds=c.poll_interval_seconds * 4
        )
