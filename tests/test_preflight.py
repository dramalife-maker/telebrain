"""啟動時檢查群組設定。

這些錯誤原本都要等到第一次派工才會出現，而且長得像 agent 壞了
（「#1 執行時發生未預期的錯誤：BadRequest('Not enough rights to create a topic')」）。
"""

from types import SimpleNamespace

import pytest

from telebrain.chat.telegram import check_forum_rights

GROUP = "-1001234567890"


def chat(is_forum: bool = True):
    return SimpleNamespace(is_forum=is_forum)


def member(status: str = "administrator", can_manage_topics: bool = True):
    return SimpleNamespace(status=status, can_manage_topics=can_manage_topics)


class TestCheckForumRights:
    def test_設定正確時什麼都不做(self):
        check_forum_rights(chat(), member(), GROUP)

    def test_沒開_topics(self):
        with pytest.raises(RuntimeError, match="Topics"):
            check_forum_rights(chat(is_forum=False), member(), GROUP)

    @pytest.mark.parametrize("status", ["member", "left", "restricted"])
    def test_不是管理員(self, status):
        with pytest.raises(RuntimeError, match="管理員"):
            check_forum_rights(chat(), member(status=status), GROUP)

    def test_是管理員但沒有管理話題權限(self):
        """最容易踩到的一個：在開 Topics 之前就把 bot 設成管理員，
        那個開關預設是關的。"""
        with pytest.raises(RuntimeError) as exc:
            check_forum_rights(chat(), member(can_manage_topics=False), GROUP)
        message = str(exc.value)
        assert "管理話題" in message
        assert "群組設定" in message, "要講怎麼修，不是只說壞了"

    def test_錯誤訊息帶著群組_id(self):
        """多個群組時要知道是哪一個。"""
        with pytest.raises(RuntimeError, match=GROUP):
            check_forum_rights(chat(is_forum=False), member(), GROUP)

    def test_欄位缺席時當成沒有權限(self):
        """Telegram 對非管理員不會回 can_manage_topics 這個欄位。"""
        with pytest.raises(RuntimeError):
            check_forum_rights(SimpleNamespace(), SimpleNamespace(), GROUP)
