"""TelegramAdapter send/edit 的 parse_mode 對應。"""

from __future__ import annotations

from types import SimpleNamespace
from unittest.mock import AsyncMock

import pytest
from telegram.constants import ParseMode

from telebrain.chat.telegram import TelegramAdapter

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
