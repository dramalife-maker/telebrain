"""日誌。

驗證白名單丟棄有 WARNING log，以及 setup() 行為。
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

    def parse_entities(self, _types):
        return {}


class FakeChat:
    def __init__(
        self,
        chat_id: int,
        type: str = "supergroup",
        *,
        is_forum: bool = False,
    ) -> None:
        self.id = chat_id
        self.type = type
        self.is_forum = is_forum


class FakeUpdate:
    def __init__(
        self,
        chat_id: int,
        text: str,
        thread_id: int | None = None,
        user_id: int | None = USER,
        *,
        is_forum: bool = False,
    ) -> None:
        self.effective_chat = FakeChat(chat_id, is_forum=is_forum)
        self.effective_message = FakeMessage(text, thread_id, user_id)


@pytest.fixture
def adapter():
    return TelegramAdapter(FAKE_TOKEN, {GROUP: [USER]})


@pytest.fixture
def adapter_thread_limited():
    return TelegramAdapter(
        FAKE_TOKEN,
        {GROUP: [USER]},
        allowed_thread_ids_by_chat={GROUP: [42]},
    )


@pytest.fixture
def adapter_general_and_topic():
    return TelegramAdapter(
        FAKE_TOKEN,
        {GROUP: [USER]},
        allowed_thread_ids_by_chat={GROUP: [None, 42]},
    )


class TestThreadAllowlist:
    """Inbound allowlist is chat, user, and optional thread。"""

    async def test_列內_topic_進收件匣(self, adapter_thread_limited):
        await adapter_thread_limited._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=42), None
        )
        msg = adapter_thread_limited._inbox.get_nowait()
        assert msg.thread_id == "42"

    async def test_列外_topic_丟棄並記警告(self, adapter_thread_limited, caplog):
        with caplog.at_level(logging.WARNING):
            await adapter_thread_limited._on_message(
                FakeUpdate(GROUP, "嗨", thread_id=99), None
            )
        assert adapter_thread_limited._inbox.empty()
        assert "99" in caplog.text or "thread" in caplog.text.lower()

    async def test_省略_thread_ids_時任意_topic_仍進(self, adapter):
        await adapter._on_message(FakeUpdate(GROUP, "嗨", thread_id=99), None)
        msg = adapter._inbox.get_nowait()
        assert msg.thread_id == "99"

    async def test_General_無_null_時丟棄(self, adapter_thread_limited):
        await adapter_thread_limited._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=None), None
        )
        assert adapter_thread_limited._inbox.empty()
        await adapter_thread_limited._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=1), None
        )
        assert adapter_thread_limited._inbox.empty()

    async def test_General_有_null_時放行(self, adapter_general_and_topic):
        await adapter_general_and_topic._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=None), None
        )
        msg = adapter_general_and_topic._inbox.get_nowait()
        assert msg.thread_id is None
        await adapter_general_and_topic._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=1), None
        )
        msg = adapter_general_and_topic._inbox.get_nowait()
        assert msg.thread_id is None

    async def test_新開_topic_不會自動加入白名單(self, adapter_thread_limited):
        """New topics are not automatically allowlisted。"""
        new_topic = 777
        assert new_topic not in adapter_thread_limited._allowed_thread_ids_by_chat[GROUP]
        await adapter_thread_limited._on_message(
            FakeUpdate(GROUP, "在新 topic", thread_id=new_topic), None
        )
        assert adapter_thread_limited._inbox.empty()
        assert new_topic not in adapter_thread_limited._allowed_thread_ids_by_chat[GROUP]


class TestWhitelistLogging:
    async def test_chat_被擋時要留下夠查的線索(self, adapter, caplog):
        with caplog.at_level(logging.WARNING):
            await adapter._on_message(FakeUpdate(-999, "嗨"), None)

        text = caplog.text
        assert "-999" in text
        assert str(GROUP) in text

    async def test_user_被擋時要印出那個人的_id(self, adapter, caplog):
        """user 被擋時 log 含 user id 與白名單。"""
        with caplog.at_level(logging.WARNING):
            await adapter._on_message(FakeUpdate(GROUP, "嗨", user_id=999), None)

        text = caplog.text
        assert "999" in text
        assert "白名單" in text
        assert adapter._inbox.empty()

    async def test_匿名或頻道訊息一律擋下(self, adapter):
        """from_user 為 None 時丟棄。"""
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

    async def test_forum_省略_thread_時維持_none(self, adapter):
        await adapter._on_message(
            FakeUpdate(GROUP, "嗨", thread_id=None, is_forum=True), None
        )
        msg = adapter._inbox.get_nowait()
        assert msg.thread_id is None


class TestSetup:
    def test_預設是_info(self):
        logs.setup()
        assert logging.getLogger().level == logging.INFO

    def test_verbose_打開_debug(self):
        logs.setup(verbose=True)
        assert logging.getLogger().level == logging.DEBUG

    def test_吵的第三方套件被壓下來(self):
        """預設下 httpx logger 為 WARNING。"""
        logs.setup()
        assert logging.getLogger("httpx").level == logging.WARNING

    def test_可以重複呼叫(self):
        """setup() 可重複呼叫。"""
        logs.setup(verbose=True)
        logs.setup(verbose=False)
        assert logging.getLogger().level == logging.INFO


class TestCliFlag:
    def test_verbose_旗標存在且預設關閉(self):
        from telebrain.__main__ import _build_parser

        assert getattr(_build_parser().parse_args([]), "verbose", False) is False
        assert _build_parser().parse_args(["-v"]).verbose is True
