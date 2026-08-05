"""ACP backend 裡不需要真的起 agent 就能測的部分。

含設定套用驗證與 option 選取。
"""

import logging
from types import SimpleNamespace

import pytest

from acp.connection import StreamDirection, StreamEvent
from telebrain.agents.acp import (
    RAW_LOG_TRUNCATE,
    _AcpClient,
    _ignore_event,
    _pick_option,
    _RawLogger,
    _resolve_command,
    _set_and_verify,
)


class ExplodingConn:
    async def set_config_option(self, **_kw):
        raise RuntimeError("Internal error")


class SilentConn:
    """接受請求但 currentValue 未變更。"""

    def __init__(self, actual: str) -> None:
        self._actual = actual

    async def set_config_option(self, *, session_id, config_id, value):
        return SimpleNamespace(
            config_options=[SimpleNamespace(id=config_id, current_value=self._actual)]
        )


class TestSetAndVerify:
    async def test_成功時不丟例外(self):
        await _set_and_verify(SilentConn("haiku"), "s1", "model", "haiku")

    async def test_靜默失敗要抓出來(self):
        """currentValue 不符時拋 RuntimeError。"""
        with pytest.raises(RuntimeError, match="沒有套用"):
            await _set_and_verify(SilentConn("opus"), "s1", "model", "haiku")

    async def test_effort_失敗時要指出跟_model_的關係(self):
        """effort 失敗訊息含 effort / model / 修復提示。"""
        with pytest.raises(RuntimeError) as exc:
            await _set_and_verify(
                ExplodingConn(), "s1", "effort", "low", model="haiku"
            )
        message = str(exc.value)
        assert "effort" in message and "low" in message
        assert "haiku" in message
        assert "sonnet" in message

    async def test_其他設定失敗不要亂給_effort_的建議(self):
        with pytest.raises(RuntimeError) as exc:
            await _set_and_verify(ExplodingConn(), "s1", "model", "haiku")
        assert "extended thinking" not in str(exc.value)


class TestRawLogger:
    """跟 agent process 之間的原始 JSON-RPC 往返記到 DEBUG log。"""

    def test_未開_debug_時不記錄(self, caplog):
        with caplog.at_level(logging.INFO, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(
                StreamEvent(StreamDirection.INCOMING, {"method": "session/update"})
            )
        assert caplog.text == ""

    def test_收到方向標成收到(self, caplog):
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(
                StreamEvent(StreamDirection.INCOMING, {"method": "session/update"})
            )
        assert "收到第 1 則" in caplog.text
        assert "[cursor]" in caplog.text

    def test_送出方向標成送出(self, caplog):
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(
                StreamEvent(StreamDirection.OUTGOING, {"method": "session/prompt"})
            )
        assert "送出第 1 則" in caplog.text

    def test_序號依呼叫次數遞增(self, caplog):
        logger = _RawLogger("cursor")
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            logger(StreamEvent(StreamDirection.INCOMING, {"method": "a"}))
            logger(StreamEvent(StreamDirection.INCOMING, {"method": "b"}))
        assert "第 1 則" in caplog.text
        assert "第 2 則" in caplog.text

    def test_過長內容會截斷(self, caplog):
        huge = {"method": "x", "params": {"blob": "a" * (RAW_LOG_TRUNCATE * 2)}}
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(StreamEvent(StreamDirection.INCOMING, huge))
        assert "truncated" in caplog.text
        # 截斷後單行長度仍遠短於原始 blob。
        line = next(line for line in caplog.text.splitlines() if "第 1 則" in line)
        assert len(line) < RAW_LOG_TRUNCATE * 2

    def test_session_update_摘要含_kind_與_status(self, caplog):
        message = {
            "method": "session/update",
            "params": {
                "sessionId": "sess-abc",
                "update": {"sessionUpdate": "tool_call", "status": "in_progress"},
            },
        }
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(StreamEvent(StreamDirection.INCOMING, message))
        assert "session_id=sess-abc" in caplog.text
        assert "sessionUpdate=tool_call" in caplog.text
        assert "status=in_progress" in caplog.text

    def test_沒有_method_的訊息不記摘要(self, caplog):
        """例如純 JSON-RPC response，只有原始行沒有摘要行。"""
        with caplog.at_level(logging.DEBUG, logger="telebrain.agents.acp"):
            _RawLogger("cursor")(
                StreamEvent(StreamDirection.INCOMING, {"id": 1, "result": {}})
            )
        assert "method=" not in caplog.text


class FakeConn:
    def __init__(self) -> None:
        self.calls: list[tuple] = []

    async def initialize(self, **kw):
        self.calls.append(("initialize",))
        return SimpleNamespace()

    async def authenticate(self, *, method_id, **kw):
        self.calls.append(("authenticate", method_id))
        return SimpleNamespace()

    async def new_session(self, **kw):
        self.calls.append(("new_session", kw.get("cwd")))
        return SimpleNamespace(session_id="brand-new")

    async def resume_session(self, **kw):
        self.calls.append(("resume_session", kw.get("session_id")))
        return SimpleNamespace()

    async def load_session(self, **kw):
        self.calls.append(("load_session", kw.get("session_id")))
        return SimpleNamespace()

    async def set_session_mode(self, *, session_id, mode_id):
        self.calls.append(("set_session_mode", session_id, mode_id))

    async def set_config_option(self, *, session_id, config_id, value):
        self.calls.append(("set_config_option", config_id, value))
        return SimpleNamespace(
            config_options=[SimpleNamespace(id=config_id, current_value=value)]
        )

    async def close_session(self, **kw): ...


@pytest.fixture
def conn(monkeypatch):
    import contextlib

    from telebrain.agents import acp

    fake = FakeConn()
    fake.spawn_args = ()

    @contextlib.asynccontextmanager
    async def fake_spawn(client, command, *args, **kwargs):
        fake.spawn_args = args
        fake.spawn_kwargs = kwargs
        yield fake, None

    monkeypatch.setattr(acp, "spawn_agent_process", fake_spawn)
    return fake


class TestSessionSetup:
    """new / resume 皆重新套用 mode 與 model。"""

    async def make(self, resume: str | None):
        from telebrain.agents.acp import AcpBackend
        from telebrain.agents.base import SessionMode

        async def on_event(e): ...

        async def on_permission(a):
            return False

        backend = AcpBackend("fake-agent")
        return await backend._start(
            resume=resume,
            cwd="D:/repo",
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            model="haiku",
            effort=None,
            mcp_servers=(),
        )

    async def test_開新的會設_mode_與_model(self, conn):
        session = await self.make(None)
        assert session.session_id == "brand-new"
        assert ("set_session_mode", "brand-new", "default") in conn.calls
        assert ("set_config_option", "model", "haiku") in conn.calls

    async def test_接回舊的一樣要重設_mode_與_model(self, conn):
        session = await self.make("old-session")
        assert session.session_id == "old-session"
        assert ("resume_session", "old-session") in conn.calls
        assert ("set_session_mode", "old-session", "default") in conn.calls
        assert ("set_config_option", "model", "haiku") in conn.calls

    async def test_接回時不會另外開新_session(self, conn):
        await self.make("old-session")
        assert not any(c[0] == "new_session" for c in conn.calls)

    async def test_設定套用完才開始轉發事件(self, conn):
        """設定完成前 on_event 為佔位 handler。"""
        from telebrain.agents.acp import _ignore_event

        got = []

        async def on_event(e):
            got.append(e)

        from telebrain.agents.acp import AcpBackend
        from telebrain.agents.base import SessionMode

        async def on_permission(a):
            return False

        backend = AcpBackend("fake-agent")
        captured = {}

        original = FakeConn.set_session_mode

        async def spy(self, *, session_id, mode_id):
            # 設定進行中：仍為佔位 handler。
            captured["during"] = client_ref[0].on_event
            await original(self, session_id=session_id, mode_id=mode_id)

        client_ref = []
        import contextlib

        from telebrain.agents import acp

        @contextlib.asynccontextmanager
        async def fake_spawn(client, command, *args, **kwargs):
            client_ref.append(client)
            yield conn, None

        monkey = pytest.MonkeyPatch()
        monkey.setattr(acp, "spawn_agent_process", fake_spawn)
        monkey.setattr(FakeConn, "set_session_mode", spy)
        try:
            await backend._start(
                resume="old",
                cwd="D:/repo",
                mode=SessionMode.ASK,
                on_event=on_event,
                on_permission=on_permission,
                model=None,
                effort=None,
                mcp_servers=(),
            )
        finally:
            monkey.undo()

        assert captured["during"] is _ignore_event
        assert client_ref[0].on_event is on_event


class TestProfileAppliesProtocolQuirks:
    """profile 決定 auth / mode id / resume RPC；Claude 路徑維持既有行為。"""

    async def make(self, profile, resume: str | None, *, model=None, effort=None):
        from telebrain.agents.acp import AcpBackend
        from telebrain.agents.base import SessionMode

        async def on_event(e): ...

        async def on_permission(a):
            return False

        backend = AcpBackend("fake-agent", ["acp"], profile=profile)
        return await backend._start(
            resume=resume,
            cwd="D:/repo",
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            model=model,
            effort=effort,
            mcp_servers=(),
        )

    async def test_claude_profile_不呼叫_authenticate(self, conn):
        from telebrain.agents.profiles import CLAUDE_CODE

        await self.make(CLAUDE_CODE, None)
        assert not any(c[0] == "authenticate" for c in conn.calls)
        assert ("set_session_mode", "brand-new", "default") in conn.calls

    async def test_claude_profile_resume_走_resume_session(self, conn):
        from telebrain.agents.profiles import CLAUDE_CODE

        await self.make(CLAUDE_CODE, "old-session")
        assert ("resume_session", "old-session") in conn.calls
        assert not any(c[0] == "load_session" for c in conn.calls)

    async def test_cursor_profile_開新_session_前先_authenticate(self, conn):
        from telebrain.agents.profiles import CURSOR

        await self.make(CURSOR, None)
        auth_index = next(i for i, c in enumerate(conn.calls) if c[0] == "authenticate")
        new_session_index = next(
            i for i, c in enumerate(conn.calls) if c[0] == "new_session"
        )
        assert conn.calls[auth_index] == ("authenticate", "cursor_login")
        assert auth_index < new_session_index

    async def test_cursor_profile_ask_對應_mode_id_agent(self, conn):
        from telebrain.agents.profiles import CURSOR

        session = await self.make(CURSOR, None)
        assert ("set_session_mode", session.session_id, "agent") in conn.calls

    async def test_cursor_profile_resume_走_load_session(self, conn):
        from telebrain.agents.profiles import CURSOR

        await self.make(CURSOR, "old-session")
        assert ("load_session", "old-session") in conn.calls
        assert not any(c[0] == "resume_session" for c in conn.calls)

    async def test_kiro_profile_model_走_cli_flag_不呼叫_set_config_option(self, conn):
        from telebrain.agents.profiles import KIRO

        await self.make(KIRO, None, model="claude-haiku-4.5", effort="low")
        assert conn.spawn_args == (
            "acp",
            "--model",
            "claude-haiku-4.5",
            "--effort",
            "low",
        )
        assert not any(c[0] == "set_config_option" for c in conn.calls)
        assert ("set_session_mode", "brand-new", "kiro_default") in conn.calls

    async def test_claude_profile_model_仍走_rpc_spawn_不加_flag(self, conn):
        from telebrain.agents.profiles import CLAUDE_CODE

        await self.make(CLAUDE_CODE, None, model="haiku", effort="low")
        assert conn.spawn_args == ("acp",)
        assert ("set_config_option", "model", "haiku") in conn.calls
        assert ("set_config_option", "effort", "low") in conn.calls


class TestCursorBlockingExtensions:
    """未實作的 blocking vendor extension 一律立即回覆，不掛住 agent。"""

    def client(self) -> _AcpClient:
        async def on_permission(ask):
            return False

        return _AcpClient(_ignore_event, on_permission)

    async def test_ask_question_立即回_skipped(self):
        result = await self.client().ext_method("cursor/ask_question", {})
        assert result == {"outcome": "skipped"}

    async def test_create_plan_立即回_rejected(self):
        result = await self.client().ext_method("cursor/create_plan", {})
        assert result == {"outcome": "rejected"}

    async def test_未知_blocking_extension_也立即回覆而不是拋例外(self):
        result = await self.client().ext_method("cursor/whatever_future_method", {})
        assert result == {"outcome": "cancelled"}

    async def test_notification_型_extension_是_no_op(self):
        result = await self.client().ext_notification("cursor/update_todos", {})
        assert result is None


class TestPickOption:
    def opt(self, kind: str, option_id: str):
        return SimpleNamespace(kind=kind, option_id=option_id)

    def test_允許時挑_allow_once(self):
        options = [self.opt("allow_once", "a"), self.opt("reject_once", "r")]
        assert _pick_option(options, allow=True) == "a"

    def test_拒絕時挑_reject_once(self):
        options = [self.opt("allow_once", "a"), self.opt("reject_once", "r")]
        assert _pick_option(options, allow=False) == "r"

    def test_絕不挑_always(self):
        """不選 allow_always / reject_always。"""
        options = [self.opt("allow_always", "aa"), self.opt("reject_once", "r")]
        assert _pick_option(options, allow=True) is None

    def test_沒有可用選項時回_none(self):
        assert _pick_option([], allow=True) is None

    def test_cursor_風格選項一樣走_once_語意且排除_always(self):
        """Cursor 的 PermissionOptionKind 與 Claude 共用同一組 ACP 列舉值。"""
        options = [
            self.opt("allow_always", "aa"),
            self.opt("allow_once", "a"),
            self.opt("reject_once", "r"),
            self.opt("reject_always", "ra"),
        ]
        assert _pick_option(options, allow=True) == "a"
        assert _pick_option(options, allow=False) == "r"


class TestResolveCommand:
    def test_已經有副檔名就不動(self):
        assert _resolve_command("foo.cmd") == "foo.cmd"
        assert _resolve_command("foo.exe") == "foo.exe"

    def test_windows_上無副檔名優先找_cmd(self, monkeypatch):
        from telebrain.agents import acp

        monkeypatch.setattr(acp, "IS_WINDOWS", True)
        monkeypatch.setattr(
            acp.shutil,
            "which",
            lambda name: "C:\\bin\\agent.cmd" if name == "agent.cmd" else None,
        )
        assert _resolve_command("agent") == "agent.cmd"

    def test_windows_上無_cmd_時用_exe(self, monkeypatch):
        from telebrain.agents import acp

        monkeypatch.setattr(acp, "IS_WINDOWS", True)
        monkeypatch.setattr(
            acp.shutil,
            "which",
            lambda name: "C:\\bin\\kiro-cli.exe" if name == "kiro-cli.exe" else None,
        )
        assert _resolve_command("kiro-cli") == "kiro-cli.exe"

    def test_windows_上皆找不到則保留原名(self, monkeypatch):
        from telebrain.agents import acp

        monkeypatch.setattr(acp, "IS_WINDOWS", True)
        monkeypatch.setattr(acp.shutil, "which", lambda name: None)
        assert _resolve_command("kiro-cli") == "kiro-cli"

    def test_windows_上完整檔名不受影響(self, monkeypatch):
        from telebrain.agents import acp

        monkeypatch.setattr(acp, "IS_WINDOWS", True)
        assert _resolve_command("agent.exe") == "agent.exe"
