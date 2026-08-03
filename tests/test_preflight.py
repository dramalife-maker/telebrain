"""啟動時檢查群組設定。

驗證 Topics、管理員與 can_manage_topics。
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
        """缺少 can_manage_topics 時錯誤訊息含修法指引。"""
        with pytest.raises(RuntimeError) as exc:
            check_forum_rights(chat(), member(can_manage_topics=False), GROUP)
        message = str(exc.value)
        assert "管理話題" in message
        assert "群組設定" in message

    def test_錯誤訊息帶著群組_id(self):
        """錯誤訊息含 conversation_id。"""
        with pytest.raises(RuntimeError, match=GROUP):
            check_forum_rights(chat(is_forum=False), member(), GROUP)

    def test_欄位缺席時當成沒有權限(self):
        """缺 can_manage_topics 欄位視為無權限。"""
        with pytest.raises(RuntimeError):
            check_forum_rights(SimpleNamespace(), SimpleNamespace(), GROUP)
