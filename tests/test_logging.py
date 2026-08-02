"""日誌。

白名單過濾是靜默的（D9 要求不回訊息給對方），所以本機 log 是唯一看得到
「訊息有沒有進來」的地方。少了它，設定填錯的症狀就是「bot 完全不理你」，
而且沒有任何線索。
"""

import logging

import pytest

from telebrain import logs
from telebrain.chat.telegram import TelegramAdapter

FAKE_TOKEN = "123456:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
GROUP = -1001234567890
USER = 42


class FakeMessage:
    def __init__(self, text: str, thread_id: int | None, user_id: int | None) -> None:
        self.message_id = 1
        self.text = text
        self.message_thread_id = thread_id
        self.from_user = None if user_id is None else FakeChat(user_id)
        self.reply_to_message = None


class FakeChat:
    def __init__(self, chat_id: int) -> None:
        self.id = chat_id


class FakeUpdate:
    def __init__(
        self,
        chat_id: int,
        text: str,
        thread_id: int | None = None,
        user_id: int | None = USER,
    ) -> None:
        self.effective_chat = FakeChat(chat_id)
        self.effective_message = FakeMessage(text, thread_id, user_id)


@pytest.fixture
def adapter():
    return TelegramAdapter(FAKE_TOKEN, [GROUP], [USER])


class TestWhitelistLogging:
    async def test_chat_被擋時要留下夠查的線索(self, adapter, caplog):
        with caplog.at_level(logging.WARNING):
            await adapter._on_message(FakeUpdate(-999, "嗨"), None)

        text = caplog.text
        assert "-999" in text, "要講是哪個 chat id 被擋"
        assert str(GROUP) in text, "要講白名單目前是什麼，才比對得出來"

    async def test_user_被擋時要印出那個人的_id(self, adapter, caplog):
        """使用者第一次設定時就是靠這一行知道自己的 user id。"""
        with caplog.at_level(logging.WARNING):
            await adapter._on_message(FakeUpdate(GROUP, "嗨", user_id=999), None)

        text = caplog.text
        assert "999" in text
        assert "allowed_user_ids" in text
        assert adapter._inbox.empty()

    async def test_匿名或頻道訊息一律擋下(self, adapter):
        """from_user 是 None 時認不出是誰，一律當成不在名單裡。"""
        await adapter._on_message(FakeUpdate(GROUP, "嗨", user_id=None), None)
        assert adapter._inbox.empty()

    async def test_丟棄的訊息不會進到收件匣(self, adapter):
        await adapter._on_message(FakeUpdate(-999, "嗨"), None)
        assert adapter._inbox.empty()

    async def test_白名單內的不會記成警告(self, adapter, caplog):
        with caplog.at_level(logging.WARNING):
            await adapter._on_message(FakeUpdate(GROUP, "嗨"), None)
        assert caplog.text == ""

    async def test_白名單內的會進收件匣(self, adapter):
        await adapter._on_message(FakeUpdate(GROUP, "嗨", thread_id=7), None)
        msg = adapter._inbox.get_nowait()
        assert msg.text == "嗨"
        assert msg.conversation_id == str(GROUP)
        assert msg.thread_id == "7"


class TestSetup:
    def test_預設是_info(self):
        logs.setup()
        assert logging.getLogger().level == logging.INFO

    def test_verbose_打開_debug(self):
        logs.setup(verbose=True)
        assert logging.getLogger().level == logging.DEBUG

    def test_吵的第三方套件被壓下來(self):
        """httpx 在 DEBUG 下會把每個請求都印出來，淹掉自己的訊息。"""
        logs.setup()
        assert logging.getLogger("httpx").level == logging.WARNING

    def test_可以重複呼叫(self):
        """MCP 子行程跟主行程各叫一次，不能第二次就沒作用。"""
        logs.setup(verbose=True)
        logs.setup(verbose=False)
        assert logging.getLogger().level == logging.INFO


class TestCliFlag:
    def test_verbose_旗標存在且預設關閉(self):
        from telebrain.__main__ import _build_parser

        assert getattr(_build_parser().parse_args([]), "verbose", False) is False
        assert _build_parser().parse_args(["-v"]).verbose is True
