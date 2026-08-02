"""D5 權限決策的測試。

這是專案裡唯一「錯了會讓一則 Telegram 訊息變成任意程式碼執行」的地方，
所以每一格都要有測試，包含那些看起來理所當然的。
"""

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
        """第一層防線：連讀取、連 writable 專案都不例外。"""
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
        """writable 就是完全信任——包含排程觸發時無人看管的情況。"""
        assert decide(ctx(action=action, trigger=trigger, writable=True)) is Decision.ALLOW


class TestReadOnlyProject:
    def test_唯讀專案不准改檔(self):
        assert decide(ctx(action=Action.WRITE)) is Decision.DENY

    def test_唯讀專案排程時不准改檔(self):
        assert decide(ctx(
            action=Action.WRITE, trigger=Trigger.SCHEDULE
        )) is Decision.DENY

    def test_唯讀專案聊天時跑指令要確認(self):
        """保留「想調查但先別改」的後路：人看一眼指令再放行。"""
        assert decide(ctx(action=Action.SHELL)) is Decision.ASK

    def test_唯讀專案排程時跑指令直接拒絕(self):
        """沒人在線，要確認等於卡到天亮。"""
        assert decide(ctx(
            action=Action.SHELL, trigger=Trigger.SCHEDULE
        )) is Decision.DENY


class TestSelfModification:
    @pytest.mark.parametrize("action", [Action.WRITE, Action.SHELL])
    @pytest.mark.parametrize("writable", [True, False])
    def test_改自己聊天時一律要確認(self, action, writable):
        """即使 writable=True 也不自動放行——這是硬編特例。

        因為「只開分支、不 merge、不自動重啟」全靠 shell 執行，
        自動放行等於那三條同時失效。
        """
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


class TestInvariants:
    @pytest.mark.parametrize("action", list(Action))
    @pytest.mark.parametrize("writable", [True, False])
    @pytest.mark.parametrize("is_self", [True, False])
    def test_排程觸發永遠不會產生需要人回答的決定(self, action, writable, is_self):
        """整體不變式：沒有人在線時，系統不該卡在等待。

        這條比個別規則重要——之後加新規則若違反它，這個測試會擋下來。
        """
        assert decide(ctx(
            action=action, trigger=Trigger.SCHEDULE, writable=writable, is_self=is_self
        )) is not Decision.ASK
