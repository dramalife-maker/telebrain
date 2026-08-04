"""D5 權限決策的測試。"""

import pytest

from telebrain.permissions import Action, Context, Decision, Trigger, decide


def ctx(**kwargs) -> Context:
    base = dict(action=Action.SHELL, trigger=Trigger.CHAT, writable=False)
    return Context(**{**base, **kwargs})


class TestScope:
    @pytest.mark.parametrize("action", list(Action))
    @pytest.mark.parametrize("trigger", list(Trigger))
    @pytest.mark.parametrize("writable", [True, False])
    def test_未註冊路徑一律拒絕(self, action, trigger, writable):
        """in_scope=False 時任何 action / trigger / writable 皆 DENY。"""
        assert decide(ctx(
            action=action, trigger=trigger, writable=writable, in_scope=False
        )) is Decision.DENY


class TestRead:
    @pytest.mark.parametrize("trigger", list(Trigger))
    @pytest.mark.parametrize("writable", [True, False])
    def test_讀取永遠放行(self, trigger, writable):
        assert decide(ctx(
            action=Action.READ, trigger=trigger, writable=writable
        )) is Decision.ALLOW


class TestWritableProject:
    @pytest.mark.parametrize("action", [Action.WRITE, Action.SHELL])
    @pytest.mark.parametrize("trigger", list(Trigger))
    def test_可寫專案自動放行(self, action, trigger):
        """writable=True 時 WRITE / SHELL 皆 ALLOW。"""
        assert decide(ctx(action=action, trigger=trigger, writable=True)) is Decision.ALLOW


class TestReadOnlyProject:
    def test_唯讀專案不准改檔(self):
        assert decide(ctx(action=Action.WRITE)) is Decision.DENY

    def test_唯讀專案排程時不准改檔(self):
        assert decide(ctx(
            action=Action.WRITE, trigger=Trigger.SCHEDULE
        )) is Decision.DENY

    def test_唯讀專案聊天時跑指令要確認(self):
        """CHAT + SHELL + writable=False → ASK。"""
        assert decide(ctx(action=Action.SHELL)) is Decision.ASK

    def test_唯讀專案排程時跑指令直接拒絕(self):
        """SCHEDULE + SHELL + writable=False → DENY。"""
        assert decide(ctx(
            action=Action.SHELL, trigger=Trigger.SCHEDULE
        )) is Decision.DENY


class TestSelfModification:
    @pytest.mark.parametrize("action", [Action.WRITE, Action.SHELL])
    @pytest.mark.parametrize("writable", [True, False])
    def test_改自己聊天時一律要確認(self, action, writable):
        """is_self + CHAT → ASK（不看 writable）。"""
        assert decide(ctx(
            action=action, writable=writable, is_self=True
        )) is Decision.ASK

    @pytest.mark.parametrize("action", [Action.WRITE, Action.SHELL])
    @pytest.mark.parametrize("writable", [True, False])
    def test_改自己排程時一律拒絕(self, action, writable):
        assert decide(ctx(
            action=action, trigger=Trigger.SCHEDULE, writable=writable, is_self=True
        )) is Decision.DENY

    def test_改自己仍可讀取(self):
        assert decide(ctx(action=Action.READ, is_self=True)) is Decision.ALLOW


class TestBypass:
    def test_bypass開啟時聊天跑指令原本要問的變放行(self):
        """writable=False + SHELL + CHAT 原本 ASK；WRITE 在 writable=False 時一律 DENY，不會落到 ASK。"""
        assert decide(ctx(
            action=Action.SHELL, writable=False, is_self=False, bypass=True
        )) is Decision.ALLOW

    def test_bypass開啟時改自己原本要問的變放行(self):
        assert decide(ctx(
            action=Action.WRITE, is_self=True, bypass=True
        )) is Decision.ALLOW

    def test_bypass不影響未註冊路徑的拒絕(self):
        assert decide(ctx(action=Action.WRITE, in_scope=False, bypass=True)) is Decision.DENY

    def test_bypass不影響改自己排程時的拒絕(self):
        assert decide(ctx(
            action=Action.WRITE, trigger=Trigger.SCHEDULE, is_self=True, bypass=True
        )) is Decision.DENY

    def test_bypass不影響唯讀專案寫入的拒絕(self):
        assert decide(ctx(
            action=Action.WRITE, writable=False, bypass=True
        )) is Decision.DENY

    def test_bypass不影響唯讀專案排程跑指令的拒絕(self):
        assert decide(ctx(
            action=Action.SHELL, trigger=Trigger.SCHEDULE, writable=False, bypass=True
        )) is Decision.DENY

    def test_bypass關閉時行為不變(self):
        assert decide(ctx(action=Action.SHELL, writable=False, bypass=False)) is Decision.ASK


class TestInvariants:
    @pytest.mark.parametrize("action", list(Action))
    @pytest.mark.parametrize("writable", [True, False])
    @pytest.mark.parametrize("is_self", [True, False])
    def test_排程觸發永遠不會產生需要人回答的決定(self, action, writable, is_self):
        """SCHEDULE 觸發永不回 ASK。"""
        assert decide(ctx(
            action=action, trigger=Trigger.SCHEDULE, writable=writable, is_self=is_self
        )) is not Decision.ASK
