"""排程器。

驗證輪詢欄位、static/agent 路徑、失敗通知與 status 轉態。
"""

from datetime import UTC, datetime, timedelta

import pytest

from telebrain.agents.base import Finished, McpServerRef, SessionMode, TextChunk
from telebrain.config import AgentConfig, SchedulerConfig
from telebrain.db.store import Store
from telebrain.mcp.tools import MCP_SERVER_NAME
from telebrain.scheduler import Scheduler

TELEBRAIN_MCP = McpServerRef(
    name=MCP_SERVER_NAME,
    url="http://127.0.0.1:8765/mcp",
    token="test-token",
)


class FakeChat:
    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[tuple[str, str, str | None]] = []

    async def send(self, conversation_id, text, **kwargs):
        self.sent.append((conversation_id, text, kwargs.get("thread_id")))
        return "1"

    @property
    def texts(self) -> list[str]:
        return [t for _, t, _ in self.sent]


class FakeSession:
    def __init__(self, session_id: str, text: str = "done", *, boom: bool = False):
        self.session_id = session_id
        self._text = text
        self._boom = boom
        self.closed = False

    async def prompt(self, text: str) -> Finished:
        if self._boom:
            raise RuntimeError("agent exploded")
        return Finished(stop_reason="end_turn")

    async def cancel(self) -> None:
        return None

    async def close(self) -> None:
        self.closed = True


class FakeBackend:
    def __init__(self) -> None:
        self.opens: list[dict] = []
        self._n = 0
        self.boom = False
        self.reply = "agent 輸出"

    async def open_session(self, **kwargs):
        self._n += 1
        self.opens.append(kwargs)
        session = FakeSession(f"sess-{self._n}", boom=self.boom)

        async def on_event_pump():
            await kwargs["on_event"](TextChunk(self.reply))

        # 測試裡 prompt 前不會有事件；改在 prompt 時注入
        original_prompt = session.prompt

        async def prompt_with_event(text: str) -> Finished:
            if not self.boom:
                await kwargs["on_event"](TextChunk(self.reply))
            return await original_prompt(text)

        session.prompt = prompt_with_event  # type: ignore[method-assign]
        return session

    async def resume_session(self, session_id: str, **kwargs):
        raise AssertionError("排程觸發不得 resume")

    async def aclose(self) -> None:
        return None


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
def backend():
    return FakeBackend()


@pytest.fixture
def scheduler(store, chat, backend, tmp_path):
    return Scheduler(
        store=store,
        chat=chat,
        config=SchedulerConfig(max_lateness_minutes=30, timezone="Asia/Taipei"),
        backends={"claude-code": backend},
        agents={
            "claude-code": AgentConfig(
                command="claude-agent-acp", model="catalog-model"
            )
        },
        self_repo=tmp_path,
        mcp=TELEBRAIN_MCP,
    )


def add_schedule(
    store,
    *,
    title="提醒",
    kind="static",
    prompt="起床",
    cron="0 9 * * *",
    is_recurring=True,
    next_run="2026-08-02 01:00:00",
    chat_id="-100",
    message_thread_id=None,
    sphere="personal",
    project_id=None,
    agent_type=None,
    agent_model=None,
    status="active",
):
    cur = store._con.execute(
        "INSERT INTO schedules (title, kind, prompt, cron, is_recurring, next_run,"
        " status, chat_id, message_thread_id, sphere, project_id,"
        " agent_type, agent_model)"
        " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
        (
            title,
            kind,
            prompt,
            cron,
            int(is_recurring),
            next_run,
            status,
            chat_id,
            message_thread_id,
            sphere,
            project_id,
            agent_type,
            agent_model,
        ),
    )
    return int(cur.lastrowid)


def schedule_row(store, schedule_id):
    return store._con.execute(
        "SELECT * FROM schedules WHERE id = ?", (schedule_id,)
    ).fetchone()


class TestPolling:
    async def test_只挑出_active_且到期的排程(self, scheduler, store, chat):
        add_schedule(store, title="due", next_run="2026-08-02 01:00:00")
        add_schedule(
            store, title="future", prompt="未來", next_run="2026-08-03 01:00:00"
        )
        done_id = add_schedule(store, title="done", prompt="完成", next_run="2026-08-01 01:00:00")
        store._con.execute(
            "UPDATE schedules SET status = 'done' WHERE id = ?", (done_id,)
        )

        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert any("起床" in t for t in chat.texts)
        assert not any("未來" in t for t in chat.texts)
        assert not any("完成" in t for t in chat.texts)


class TestStatic:
    async def test_送出_prompt_原文且不碰_agent(self, scheduler, store, chat, backend):
        add_schedule(
            store,
            prompt="原文内容",
            chat_id="-42",
            message_thread_id="7",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert chat.sent == [("-42", "原文内容", "7")]
        assert backend.opens == []

    async def test_推進_next_run(self, scheduler, store, chat):
        sid = add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert schedule_row(store, sid)["next_run"] == "2026-08-03 01:00:00"

    async def test_同一輪不會重複觸發(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:00"))
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert len(chat.texts) == 1

    async def test_還沒到時間不會觸發(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 00:59"))
        assert chat.texts == []


class TestLateness:
    async def test_遲到太久就跳過但仍然告知(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 09:00"))

        assert any("錯過" in t and "跳過" in t for t in chat.texts)
        assert not any(t == "起床" for t in chat.texts)

    async def test_跳過之後時間照樣推進(self, scheduler, store):
        sid = add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 09:00"))
        assert schedule_row(store, sid)["next_run"] == "2026-08-03 01:00:00"

    async def test_只遲到一點還是照跑(self, scheduler, store, chat):
        add_schedule(store)
        await scheduler.tick(now=at("2026-08-02 01:20"))
        assert any(t == "起床" for t in chat.texts)


class TestOnce:
    async def test_觸發後_status_變_done(self, scheduler, store, chat):
        sid = add_schedule(
            store,
            is_recurring=False,
            cron="2026-08-02 09:00",
            next_run="2026-08-02 01:00:00",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        row = schedule_row(store, sid)
        assert row["status"] == "done"
        assert any(t == "起床" for t in chat.texts)

    async def test_done_後不再觸發(self, scheduler, store, chat):
        add_schedule(
            store,
            is_recurring=False,
            cron="2026-08-02 09:00",
            next_run="2026-08-02 01:00:00",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        await scheduler.tick(now=at("2026-08-02 01:01"))
        assert len(chat.texts) == 1


class TestAgent:
    async def test_使用_catalog_預設_model(self, scheduler, store, backend, chat):
        add_schedule(
            store,
            kind="agent",
            prompt="跑測試",
            agent_type="claude-code",
            agent_model=None,
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        assert len(backend.opens) == 1
        assert backend.opens[0]["model"] == "catalog-model"
        assert backend.opens[0]["mode"] is SessionMode.ASK
        assert store._con.execute("SELECT count(*) c FROM sessions").fetchone()["c"] == 0
        assert any("agent 輸出" in t for t in chat.texts)

    async def test_agent_session_附加_telebrain_mcp(self, scheduler, store, backend):
        """hybrid：open_session 的 mcp_servers 恰含 App 注入的 telebrain。"""
        add_schedule(
            store,
            kind="agent",
            prompt="跑測試",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))

        servers = backend.opens[0]["mcp_servers"]
        assert len(servers) == 1
        assert servers[0].name == TELEBRAIN_MCP.name
        assert servers[0].url == TELEBRAIN_MCP.url
        assert servers[0].token == TELEBRAIN_MCP.token

    async def test_排程放行_telebrain_與_user_scope_MCP(self, scheduler, store, backend):
        """hybrid：即使專案唯讀，telebrain／user-scope MCP（kind=other）仍 ALLOW。"""
        from telebrain.agents.base import PermissionAsk

        store._con.execute("UPDATE projects SET writable = 0 WHERE id = 1")
        add_schedule(
            store,
            kind="agent",
            prompt="晨報",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        gate = backend.opens[0]["on_permission"]

        assert await gate(
            PermissionAsk(kind="other", title="mcp__telebrain__mytodo_list")
        ) is True
        assert await gate(
            PermissionAsk(kind="other", title="mytodo_list")
        ) is True
        assert await gate(
            PermissionAsk(kind="other", title="mcp__notion-reporter__list_projects")
        ) is True
        assert await gate(
            PermissionAsk(kind="other", title="query_tasks_by_status")
        ) is True

    async def test_無專案排程也放行_MCP(self, scheduler, store, backend):
        from telebrain.agents.base import PermissionAsk

        add_schedule(
            store,
            kind="agent",
            prompt="晨報",
            agent_type="claude-code",
            project_id=None,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        gate = backend.opens[0]["on_permission"]
        assert await gate(
            PermissionAsk(kind="other", title="mcp__telebrain__mytodo_list")
        ) is True

    async def test_排程對唯讀專案仍拒_shell_寫入(self, scheduler, store, backend):
        from telebrain.agents.base import PermissionAsk

        store._con.execute("UPDATE projects SET writable = 0 WHERE id = 1")
        add_schedule(
            store,
            kind="agent",
            prompt="晨報",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        gate = backend.opens[0]["on_permission"]

        assert await gate(
            PermissionAsk(kind="execute", title="Bash", command="rm -rf /")
        ) is False
        assert await gate(
            PermissionAsk(kind="edit", title="Edit", command="foo.py")
        ) is False

    async def test_static_不開_session(self, scheduler, store, backend, chat):
        add_schedule(store, kind="static", prompt="早安")
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert backend.opens == []
        assert any(t == "早安" for t in chat.texts)

    async def test_agent_model_覆蓋_catalog(self, scheduler, store, backend):
        add_schedule(
            store,
            kind="agent",
            prompt="跑測試",
            agent_type="claude-code",
            agent_model="override-model",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert backend.opens[0]["model"] == "override-model"

    async def test_連續兩次觸發不共享_session(self, scheduler, store, backend):
        add_schedule(
            store,
            kind="agent",
            prompt="跑測試",
            agent_type="claude-code",
            project_id=1,
            next_run="2026-08-02 01:00:00",
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        # 推進後再到期
        store._con.execute(
            "UPDATE schedules SET next_run = '2026-08-03 01:00:00'"
        )
        await scheduler.tick(now=at("2026-08-03 01:00"))

        assert len(backend.opens) == 2
        assert store._con.execute("SELECT count(*) c FROM sessions").fetchone()["c"] == 0


class TestFailure:
    async def test_agent_例外會發失敗通知且標明排程(self, scheduler, store, chat, backend):
        backend.boom = True
        add_schedule(
            store,
            title="每日測試",
            kind="agent",
            prompt="x",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert any(
            "每日測試" in t and "失敗" in t for t in chat.texts
        )

    async def test_once_失敗後仍變_done(self, scheduler, store, backend):
        backend.boom = True
        sid = add_schedule(
            store,
            kind="agent",
            prompt="x",
            is_recurring=False,
            cron="2026-08-02 09:00",
            next_run="2026-08-02 01:00:00",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert schedule_row(store, sid)["status"] == "done"

    async def test_recurring_失敗後維持_active(self, scheduler, store, backend):
        backend.boom = True
        sid = add_schedule(
            store,
            kind="agent",
            prompt="x",
            agent_type="claude-code",
            project_id=1,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert schedule_row(store, sid)["status"] == "active"

    async def test_一筆壞掉不影響其他排程(self, scheduler, store, chat):
        add_schedule(store, cron="這不是 cron", prompt="壞的")
        add_schedule(store, prompt="第二筆")
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert any(t == "第二筆" for t in chat.texts)


class TestCancel:
    async def test_已取消的排程不會被撿走(self, scheduler, store, chat):
        sid = add_schedule(store)
        store.cancel_schedule(sid)
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert chat.texts == []


class TestCrashOrdering:
    async def test_先推進時間再執行動作(self, store, backend, tmp_path):
        sid = add_schedule(store)

        class Exploding(FakeChat):
            async def send(self, *a, **kw):
                raise RuntimeError("Telegram 掛了")

        scheduler = Scheduler(
            store=store,
            chat=Exploding(),
            config=SchedulerConfig(),
            backends={"claude-code": backend},
            self_repo=tmp_path,
            mcp=TELEBRAIN_MCP,
        )
        await scheduler.tick(now=at("2026-08-02 01:00"))
        assert schedule_row(store, sid)["next_run"] == "2026-08-03 01:00:00"


class TestPollDefaults:
    def test_預設值撐得住(self):
        c = SchedulerConfig()
        assert c.poll_interval_seconds > 0
        assert c.timezone == "Asia/Taipei"
        assert timedelta(minutes=c.max_lateness_minutes) > timedelta(
            seconds=c.poll_interval_seconds * 4
        )


class TestDueSchedulesStore:
    def test_due_schedules_只回_active_且到期(self, store):
        add_schedule(store, title="a", next_run="2026-08-02 01:00:00")
        add_schedule(store, title="b", next_run="2026-08-03 01:00:00")
        done = add_schedule(store, title="c", next_run="2026-08-01 01:00:00")
        store.cancel_schedule(done)

        rows = list(store.due_schedules("2026-08-02 01:00:00"))
        assert [r["title"] for r in rows] == ["a"]
