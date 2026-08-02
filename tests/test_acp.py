"""ACP backend 裡不需要真的起 agent 就能測的部分。

設定套用失敗的錯誤訊息是重點：agent 回的是 `RequestError: Internal error`，
照原樣拋出去的話，使用者只會看到一個沒有任何線索的 traceback。
"""

from types import SimpleNamespace

import pytest

from telebrain.agents.acp import _pick_option, _resolve_command, _set_and_verify


class ExplodingConn:
    async def set_config_option(self, **_kw):
        raise RuntimeError("Internal error")


class SilentConn:
    """接受請求但實際上沒套用——社群回報過的靜默失敗。"""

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
        """只看有沒有丟例外的話，你會以為在燒 haiku，其實在燒 opus。"""
        with pytest.raises(RuntimeError, match="沒有套用"):
            await _set_and_verify(SilentConn("opus"), "s1", "model", "haiku")

    async def test_effort_失敗時要指出跟_model_的關係(self):
        """實測：haiku 不支援 extended thinking，任何 effort 值都會回 Internal error。"""
        with pytest.raises(RuntimeError) as exc:
            await _set_and_verify(
                ExplodingConn(), "s1", "effort", "low", model="haiku"
            )
        message = str(exc.value)
        assert "effort" in message and "low" in message
        assert "haiku" in message
        assert "sonnet" in message, "要講清楚怎麼修，不是只說壞了"

    async def test_其他設定失敗不要亂給_effort_的建議(self):
        with pytest.raises(RuntimeError) as exc:
            await _set_and_verify(ExplodingConn(), "s1", "model", "haiku")
        assert "extended thinking" not in str(exc.value)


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
        """allow_always 會在 telebrain 之外留下長期授權，等於讓出之後的判斷權。"""
        options = [self.opt("allow_always", "aa"), self.opt("reject_once", "r")]
        assert _pick_option(options, allow=True) is None

    def test_沒有可用選項時回_none(self):
        assert _pick_option([], allow=True) is None


class TestResolveCommand:
    def test_已經有副檔名就不動(self):
        assert _resolve_command("foo.cmd") == "foo.cmd"
        assert _resolve_command("foo.exe") == "foo.exe"
