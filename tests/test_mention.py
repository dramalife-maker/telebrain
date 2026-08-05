"""判斷訊息裡有沒有 @ 機器人自己。"""

from telebrain.chat.telegram import is_mentioned


class TestIsMentioned:
    def test_有提及機器人自己(self):
        assert is_mentioned(["@mybot"], "mybot")

    def test_大小寫不敏感(self):
        assert is_mentioned(["@MyBot"], "mybot")

    def test_沒有任何提及(self):
        assert not is_mentioned([], "mybot")

    def test_提及別人不算(self):
        assert not is_mentioned(["@someoneelse"], "mybot")

    def test_bot_username_未知時一律不算(self):
        assert not is_mentioned(["@mybot"], None)
