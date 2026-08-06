"""TelegramAdapter send/edit 的 parse_mode 與 forum thread_id。"""

from __future__ import annotations

from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from telegram.constants import ParseMode

from telebrain.chat.telegram import (
    TelegramAdapter,
    api_message_thread_id,
    incoming_thread_id,
)

FAKE_TOKEN = "123456:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
GROUP = -1001234567890
USER = 42


@pytest.fixture
def adapter():
    a = TelegramAdapter(FAKE_TOKEN, {GROUP: [USER]})
    bot = SimpleNamespace(
        send_message=AsyncMock(return_value=SimpleNamespace(message_id=99)),
        edit_message_text=AsyncMock(),
    )
    a._app = SimpleNamespace(bot=bot)
    return a


@pytest.mark.asyncio
async def test_send_markdown_uses_markdown_v2(adapter):
    await adapter.send(str(GROUP), "hi", format="markdown")
    kwargs = adapter._app.bot.send_message.await_args.kwargs
    assert kwargs["parse_mode"] == ParseMode.MARKDOWN_V2


@pytest.mark.asyncio
async def test_send_html_uses_html(adapter):
    await adapter.send(str(GROUP), "hi", format="html")
    kwargs = adapter._app.bot.send_message.await_args.kwargs
    assert kwargs["parse_mode"] == ParseMode.HTML


@pytest.mark.asyncio
async def test_send_plain_omits_parse_mode(adapter):
    await adapter.send(str(GROUP), "hi", format="plain")
    kwargs = adapter._app.bot.send_message.await_args.kwargs
    assert "parse_mode" not in kwargs


@pytest.mark.asyncio
async def test_edit_markdown_uses_markdown_v2(adapter):
    await adapter.edit(str(GROUP), "1", "hi", format="markdown")
    kwargs = adapter._app.bot.edit_message_text.await_args.kwargs
    assert kwargs["parse_mode"] == ParseMode.MARKDOWN_V2


@pytest.mark.asyncio
async def test_send_general_topic_omits_message_thread_id(adapter):
    """General（None / '1'）不能帶 message_thread_id，否則 Message thread not found。"""
    await adapter.send(str(GROUP), "hi", thread_id="1")
    assert adapter._app.bot.send_message.await_args.kwargs["message_thread_id"] is None
    await adapter.send(str(GROUP), "hi", thread_id=None)
    assert adapter._app.bot.send_message.await_args.kwargs["message_thread_id"] is None


@pytest.mark.asyncio
async def test_send_real_topic_keeps_message_thread_id(adapter):
    await adapter.send(str(GROUP), "hi", thread_id="42")
    assert adapter._app.bot.send_message.await_args.kwargs["message_thread_id"] == 42


class TestIncomingThreadId:
    def test_explicit_topic_id_preserved(self):
        assert incoming_thread_id(42) == "42"

    def test_omitted_stays_none(self):
        """Forum General 省略欄位 → sessions.thread_id 為 NULL。"""
        assert incoming_thread_id(None) is None

    def test_api_general_one_maps_to_none(self):
        """Telegram General 的 message_thread_id=1 → 內部 None。"""
        assert incoming_thread_id(1) is None

    def test_api_general_maps_one_to_none(self):
        assert api_message_thread_id("1") is None
        assert api_message_thread_id(None) is None
        assert api_message_thread_id("9") == 9


class TestIsThreadAllowed:
    def test_無限制時一律通過(self):
        from telebrain.chat.telegram import is_thread_allowed

        assert is_thread_allowed("99", None) is True
        assert is_thread_allowed(None, None) is True

    def test_比對內部表示與設定集合(self):
        from telebrain.chat.telegram import is_thread_allowed

        allowed = frozenset({None, 42})
        assert is_thread_allowed("42", allowed) is True
        assert is_thread_allowed(None, allowed) is True
        assert is_thread_allowed("99", allowed) is False
