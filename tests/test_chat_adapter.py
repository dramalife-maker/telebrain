"""ChatAdapter format 參數傳遞。"""

from __future__ import annotations

import inspect

import pytest

from telebrain.chat.base import ChatAdapter


def test_chat_adapter_send_accepts_format():
    """Protocol send() 簽章含 format 參數。"""
    params = inspect.signature(ChatAdapter.send).parameters
    assert "format" in params
    assert params["format"].default == "plain"


def test_chat_adapter_edit_accepts_format():
    """Protocol edit() 簽章含 format 參數。"""
    params = inspect.signature(ChatAdapter.edit).parameters
    assert "format" in params
    assert params["format"].default == "plain"


class RecordingChat:
    """記錄 send/edit 收到的 format。"""

    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[dict] = []
        self.edited: list[dict] = []

    async def start(self) -> None:
        return None

    async def stop(self) -> None:
        return None

    async def preflight(self, conversation_id: str) -> None:
        return None

    def listen(self):
        raise NotImplementedError

    async def send(
        self,
        conversation_id: str,
        text: str,
        *,
        thread_id: str | None = None,
        reply_to_message_id: str | None = None,
        format: str = "plain",
    ) -> str:
        self.sent.append(
            {
                "conversation_id": conversation_id,
                "text": text,
                "thread_id": thread_id,
                "format": format,
            }
        )
        return "1"

    async def edit(
        self,
        conversation_id: str,
        message_id: str,
        text: str,
        *,
        format: str = "plain",
    ) -> None:
        self.edited.append(
            {
                "conversation_id": conversation_id,
                "message_id": message_id,
                "text": text,
                "format": format,
            }
        )

    async def open_thread(self, conversation_id: str, title: str) -> str:
        return "t1"

    async def close_thread(self, conversation_id: str, thread_id: str) -> None:
        return None

    async def ask(self, conversation_id, question, choices, **kwargs):
        return None


@pytest.mark.asyncio
async def test_send_passes_format():
    chat: ChatAdapter = RecordingChat()
    await chat.send("c1", "hello", format="markdown")
    assert chat.sent[-1]["format"] == "markdown"


@pytest.mark.asyncio
async def test_send_defaults_to_plain():
    chat: ChatAdapter = RecordingChat()
    await chat.send("c1", "hello")
    assert chat.sent[-1]["format"] == "plain"


@pytest.mark.asyncio
async def test_edit_passes_format():
    chat: ChatAdapter = RecordingChat()
    await chat.edit("c1", "m1", "updated", format="html")
    assert chat.edited[-1]["format"] == "html"
