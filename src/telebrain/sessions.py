"""(chat_id, thread_id) → ACP session 登記表（主 process 記憶體，不持久化）。"""

from __future__ import annotations

import asyncio
import time
from dataclasses import dataclass, field

from .agents.base import AgentSession

SessionKey = tuple[str, str | None]


@dataclass
class SessionSlot:
    """登記表中一筆存活 session。"""

    session: AgentSession
    opened_at: float = field(default_factory=time.monotonic)
    lock: asyncio.Lock = field(default_factory=asyncio.Lock)
    # handle() 進行中才非 None；收集本輪 agent_message_chunk。
    stream_buf: list[str] | None = None


class SessionRegistry:
    """以 (chat_id, thread_id) 為 key；thread_id=None 代表一般對話。"""

    def __init__(self) -> None:
        self._slots: dict[SessionKey, SessionSlot] = {}
        self._guard = asyncio.Lock()

    def get(self, chat_id: str, thread_id: str | None) -> SessionSlot | None:
        return self._slots.get((chat_id, thread_id))

    async def put(
        self, chat_id: str, thread_id: str | None, session: AgentSession
    ) -> SessionSlot:
        key: SessionKey = (chat_id, thread_id)
        async with self._guard:
            slot = SessionSlot(session=session)
            self._slots[key] = slot
            return slot

    async def remove(
        self, chat_id: str, thread_id: str | None
    ) -> SessionSlot | None:
        key: SessionKey = (chat_id, thread_id)
        async with self._guard:
            return self._slots.pop(key, None)

    def __contains__(self, key: SessionKey) -> bool:
        return key in self._slots

    def __len__(self) -> int:
        return len(self._slots)
