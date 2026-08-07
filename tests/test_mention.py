"""判斷訊息裡有沒有 @ 機器人自己。"""

from telebrain.chat.telegram import is_mentioned, strip_leading_mention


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


class TestStripLeadingMention:
    def test_剝除開頭的_mention(self):
        assert strip_leading_mention("@mybot /task foo", "mybot") == "/task foo"

    def test_大小寫不敏感(self):
        assert strip_leading_mention("@MyBot /task foo", "mybot") == "/task foo"

    def test_mention_前有多餘空白(self):
        assert strip_leading_mention("  @mybot /task foo", "mybot") == "/task foo"

    def test_沒有_mention_原樣回傳(self):
        assert strip_leading_mention("/task foo", "mybot") == "/task foo"

    def test_mention_別人不剝除(self):
        assert (
            strip_leading_mention("@someoneelse /task foo", "mybot")
            == "@someoneelse /task foo"
        )

    def test_mention_出現在中間不剝除(self):
        assert (
            strip_leading_mention("/task foo @mybot", "mybot")
            == "/task foo @mybot"
        )

    def test_bot_username_未知時原樣回傳(self):
        assert strip_leading_mention("@mybot /task foo", None) == "@mybot /task foo"

    def test_只有_mention_沒有其他文字(self):
        assert strip_leading_mention("@mybot", "mybot") == ""
