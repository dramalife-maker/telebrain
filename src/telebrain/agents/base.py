"""Agent backend 的抽象介面。介面不洩漏特定協定概念。

串流更新走 `on_event`（單向），權限徵詢走 `on_permission`（要回值）。
`open_session` 的 mode 必填（ACP 預設 auto 會略過權限徵詢）。
"""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum
from typing import Awaitable, Callable, Protocol, Sequence, runtime_checkable


class SessionMode(str, Enum):
    """ASK | PLAN；不含 auto / bypass 等值。"""

    ASK = "ask"
    """有副作用的動作需徵詢。"""

    PLAN = "plan"
    """不執行工具。"""


@dataclass(frozen=True, slots=True)
class PermissionAsk:
    kind: str
    """動作類別，例如 execute / edit / read。MCP 工具一律是 other。"""

    title: str
    """MCP 工具的格式是 `mcp__<server>__<工具>`。"""

    command: str | None = None
    """完整指令字串，來自 ACP 的 raw_input.command。"""

    raw: dict = field(default_factory=dict)


PermissionHandler = Callable[[PermissionAsk], Awaitable[bool]]
"""回 True 放行、False 拒絕。實作端負責翻譯成該協定的回應格式。"""


@dataclass(frozen=True, slots=True)
class TextChunk:
    text: str


@dataclass(frozen=True, slots=True)
class ToolEvent:
    kind: str
    title: str
    command: str | None = None


AgentEvent = TextChunk | ToolEvent
EventHandler = Callable[[AgentEvent], Awaitable[None]]


@dataclass(frozen=True, slots=True)
class Finished:
    stop_reason: str
    total_tokens: int | None = None


@dataclass(frozen=True, slots=True)
class McpServerRef:
    name: str
    """決定 agent 那端看到的工具前綴 `mcp__<name>__`。"""

    url: str
    token: str


@runtime_checkable
class AgentSession(Protocol):
    session_id: str

    async def prompt(self, text: str) -> Finished:
        """送一輪對話並等它跑完。"""
        ...

    async def cancel(self) -> None: ...

    async def close(self) -> None:
        """關閉 session 並收掉底下的 agent 行程。"""
        ...


@runtime_checkable
class AgentBackend(Protocol):
    async def open_session(
        self,
        *,
        cwd: str,
        mode: SessionMode,
        on_event: EventHandler,
        on_permission: PermissionHandler,
        model: str | None = None,
        effort: str | None = None,
        mcp_servers: Sequence[McpServerRef] = (),
    ) -> AgentSession: ...

    async def resume_session(
        self,
        session_id: str,
        *,
        cwd: str,
        mode: SessionMode,
        on_event: EventHandler,
        on_permission: PermissionHandler,
        model: str | None = None,
        effort: str | None = None,
        mcp_servers: Sequence[McpServerRef] = (),
    ) -> AgentSession:
        """接回一條先前的 session。

        實作端必須重新套用 mode / model / effort（resume 後會回到 agent 預設）。
        """
        ...

    async def aclose(self) -> None: ...
