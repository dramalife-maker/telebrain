"""ACP backend 裡不需要真的起 agent 就能測的部分。

含設定套用驗證與 option 選取。
"""

from types import SimpleNamespace

import pytest

from telebrain.agents.acp import _pick_option, _resolve_command, _set_and_verify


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


class FakeConn:
    def __init__(self) -> None:
        self.calls: list[tuple] = []

    async def initialize(self, **kw):
        self.calls.append(("initialize",))
        return SimpleNamespace()

    async def new_session(self, **kw):
        self.calls.append(("new_session", kw.get("cwd")))
        return SimpleNamespace(session_id="brand-new")

    async def resume_session(self, **kw):
        self.calls.append(("resume_session", kw.get("session_id")))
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

    @contextlib.asynccontextmanager
    async def fake_spawn(client, command, *args):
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
        async def fake_spawn(client, command, *args):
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


class TestResolveCommand:
    def test_已經有副檔名就不動(self):
        assert _resolve_command("foo.cmd") == "foo.cmd"
        assert _resolve_command("foo.exe") == "foo.exe"
