"""溝通軟體的抽象介面。核心不該知道 Telegram 存在。

介面上的三個平台差異：
  * 訊息長度上限各平台不同，所以 `max_message_length` 是 adapter 的屬性
  * `open_thread` 只承諾回傳一個能拿來定址的 id，不承諾底層形式
  * `close_thread` 允許實作成 no-op
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import AsyncIterator, Literal, Protocol, Sequence, runtime_checkable

MessageFormat = Literal["plain", "markdown", "html"]


@dataclass(frozen=True, slots=True)
class IncomingMessage:
    """使用者送進來的一則訊息。"""

    conversation_id: str
    """對話所在的容器（Telegram 的 chat_id / Slack 的 channel）。"""

    message_id: str
    sender_id: str
    text: str

    thread_id: str | None = None
    """屬於哪個 thread/topic。None 代表在主對話（Telegram 的 General）。"""

    reply_to_message_id: str | None = None

    mentioned: bool = False
    """訊息裡有沒有 @ 機器人。平台不支援判斷則固定 False。"""

    is_group: bool = False
    """對話容器是不是群組（相對私聊）。平台不支援判斷則固定 False。"""


@dataclass(frozen=True, slots=True)
class Choice:
    """給使用者按的選項。權限確認就是靠這個。"""

    id: str
    label: str


@runtime_checkable
class ChatAdapter(Protocol):
    """一個聊天平台的最小能力集合。"""

    max_message_length: int

    async def start(self) -> None:
        """連上平台並開始收訊息。每個平台都要連線，所以這是介面的一部分。"""
        ...

    async def stop(self) -> None:
        """斷線收工。"""
        ...

    async def preflight(self, conversation_id: str) -> None:
        """檢查對話容器是否可用；不可用則丟例外。

        Telegram：確認可開 topic。平台無可查則 no-op。
        """
        ...

    def listen(self) -> AsyncIterator[IncomingMessage]:
        """持續吐出收到的訊息。白名單由 adapter 負責（D9）。

        簽章非 async：實作為 async generator。
        """
        ...

    async def send(
        self,
        conversation_id: str,
        text: str,
        *,
        thread_id: str | None = None,
        reply_to_message_id: str | None = None,
        format: MessageFormat = "plain",
    ) -> str:
        """送一則訊息，回傳 message_id 供之後編輯。"""
        ...

    async def edit(
        self,
        conversation_id: str,
        message_id: str,
        text: str,
        *,
        format: MessageFormat = "plain",
    ) -> None:
        """就地改寫已送出的訊息。不發通知，用於進度更新（D8）。"""
        ...

    async def open_thread(self, conversation_id: str, title: str) -> str:
        """開一個新的 thread/topic，回傳之後定址用的 id（D22）。"""
        ...

    async def close_thread(self, conversation_id: str, thread_id: str) -> None:
        """收起 thread。平台不支援就實作成 no-op。"""
        ...

    async def ask(
        self,
        conversation_id: str,
        question: str,
        choices: Sequence[Choice],
        *,
        thread_id: str | None = None,
        timeout_seconds: float = 900.0,
    ) -> str | None:
        """問一個選擇題並等到使用者按下去，回傳被選中的 Choice.id。

        逾時回 None，呼叫端要把 None 當成拒絕。
        """
        ...
