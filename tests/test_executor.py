"""Executor 精簡後：bypass 旗標與 kind 分類。"""

from pathlib import Path

import pytest

from telebrain.executor import _ACTION_BY_KIND, Executor, _compose_report, _fit
from telebrain.permissions import Action, Context, Decision, Trigger, decide
from telebrain.db.store import Store


def classify(kind: str) -> Action:
    return _ACTION_BY_KIND.get(kind.lower(), Action.WRITE)


class TestPermissionMatrixCorner:
    def test_writable_false_的_chat_shell_是詢問(self):
        """CHAT + SHELL + writable=False → ASK（與 test_permissions 一致）。"""
        decision = decide(
            Context(
                action=Action.SHELL,
                trigger=Trigger.CHAT,
                is_self=False,
                in_scope=True,
                writable=False,
            )
        )
        assert decision is Decision.ASK


class TestKindMap:
    def test_kind_other_仍然落到_write(self):
        assert classify("other") is Action.WRITE

    @pytest.mark.parametrize("kind", ["read", "search", "fetch", "think"])
    def test_無副作用的動作被歸類成_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["execute", "edit", "delete", "未知"])
    def test_有副作用的都留著(self, kind):
        assert classify(kind) is not Action.READ


class TestComposeReport:
    def test_組裝狀態與_audit(self):
        text = _compose_report("t1", "ok", "你好", ["[允許] echo"])
        assert "完成" in text
        assert "你好" in text
        assert "[允許] echo" in text

    def test_fit_截斷(self):
        assert "截斷" in _fit("x" * 100, 50)


@pytest.fixture
def store(tmp_path):
    s = Store(tmp_path / "t.db")
    yield s
    s.close()


class FakeChat:
    max_message_length = 4096

    async def send(self, *a, **k):
        return "1"


class FakeBackend:
    async def open_session(self, **kwargs):
        raise NotImplementedError

    async def resume_session(self, *a, **k):
        raise NotImplementedError

    async def aclose(self): ...


class TestBypassFlag:
    def test_bypass_屬性反映建構時的預設值(self, store):
        on = Executor(
            store=store,
            chat=FakeChat(),
            backends={"claude-code": FakeBackend()},
            group_id="-100",
            self_repo=Path("D:/x"),
            bypass_default=True,
        )
        off = Executor(
            store=store,
            chat=FakeChat(),
            backends={"claude-code": FakeBackend()},
            group_id="-100",
            self_repo=Path("D:/x"),
            bypass_default=False,
        )
        assert on.bypass is True
        assert off.bypass is False

    def test_set_bypass_可以切換(self, store):
        ex = Executor(
            store=store,
            chat=FakeChat(),
            backends={"claude-code": FakeBackend()},
            group_id="-100",
            self_repo=Path("D:/x"),
        )
        ex.set_bypass(True)
        assert ex.bypass is True
        ex.set_bypass(False)
        assert ex.bypass is False


class TestNoRunQueue:
    def test_沒有_run_forever_佇列消費(self):
        import inspect

        from telebrain import executor as mod

        assert not hasattr(Executor, "run_forever") or "claim_next" not in inspect.getsource(
            mod
        )
        source = inspect.getsource(mod)
        assert "claim_next_pending" not in source
