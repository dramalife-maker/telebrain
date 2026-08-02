"""大腦：常駐的一條 ACP session（D16）。

跟工人的差別只有三個：
  1. cwd 指向一個空目錄
  2. 工具只有 MCP
  3. 常駐，不是用完就丟
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import time
from typing import Mapping

from .agents.base import (
    AgentBackend,
    AgentEvent,
    AgentSession,
    EventHandler,
    McpServerRef,
    PermissionAsk,
    SessionMode,
    TextChunk,
)
from .chat.base import ChatAdapter, IncomingMessage
from .config import AgentConfig, BrainConfig
from .db.store import Store
from .mcp.tools import TOOL_NAMES, qualified_name

log = logging.getLogger(__name__)

REPLY_EDIT_INTERVAL = 2.0

_ALLOWED_TITLES = frozenset(qualified_name(n) for n in TOOL_NAMES)


class Brain:
    def __init__(
        self,
        *,
        backend: AgentBackend,
        chat: ChatAdapter,
        store: Store,
        config: BrainConfig,
        mcp: McpServerRef,
        workdir: str,
        agent_catalog: Mapping[str, AgentConfig],
    ) -> None:
        self._backend = backend
        self._chat = chat
        self._store = store
        self._config = config
        self._mcp = mcp
        self._workdir = workdir
        self._catalog = agent_catalog

        self._session: AgentSession | None = None
        self._opened_at = 0.0
        self._lock = asyncio.Lock()
        self._chunks: list[str] = []
        # 只在處理訊息期間有值；開場 briefing 的輸出不轉發給使用者。
        self._on_event: EventHandler | None = None

    # ------------------------------------------------------------------

    async def start(self) -> None:
        """啟動時就把 session 開起來。

        不先開的話，設定錯誤（例如 model 與 effort 的組合無效）要等到使用者
        講第一句話才浮現，症狀是「bot 說它起來了然後完全不理人」。
        """
        async with self._lock:
            await self._ensure_session()

    async def handle(self, msg: IncomingMessage) -> None:
        """處理一則使用者訊息。整段序列化——大腦只有一條 session。"""
        async with self._lock:
            self._store.add_message(
                thread_id=msg.thread_id, role="user", content=msg.text
            )
            session = await self._ensure_session()

            placeholder = await self._chat.send(
                msg.conversation_id, "…", thread_id=msg.thread_id
            )
            self._chunks = []
            last_edit = 0.0

            async def on_event(event: AgentEvent) -> None:
                nonlocal last_edit
                if not isinstance(event, TextChunk):
                    return
                self._chunks.append(event.text)
                now = time.monotonic()
                if now - last_edit < REPLY_EDIT_INTERVAL:
                    return
                last_edit = now
                with contextlib.suppress(Exception):
                    await self._chat.edit(
                        msg.conversation_id, placeholder, _fit(self._text(), 3500)
                    )

            self._on_event = on_event
            try:
                await session.prompt(msg.text)
                reply = self._text() or "（沒有回應）"
            except asyncio.TimeoutError:
                log.warning("大腦逾時，取消這一輪")
                await session.cancel()
                reply = "大腦逾時了。可能是卡在等某個回應——這一輪先放棄。"
            except Exception as exc:  # noqa: BLE001
                log.exception("大腦這一輪出錯")
                reply = f"大腦出錯：{exc!r}"
            finally:
                self._on_event = None

            await self._chat.edit(
                msg.conversation_id, placeholder, _fit(reply, self._chat.max_message_length)
            )
            self._store.add_message(
                thread_id=msg.thread_id, role="assistant", content=reply
            )

    async def aclose(self) -> None:
        if self._session is not None:
            with contextlib.suppress(Exception):
                await self._session.close()
            self._session = None

    # ------------------------------------------------------------------

    async def _ensure_session(self) -> AgentSession:
        """到期就重開一條，記憶靠 briefing 帶過去。"""
        expired = (
            self._session is not None
            and time.monotonic() - self._opened_at
            > self._config.session_reset_after_hours * 3600
        )
        if expired:
            await self.aclose()

        if self._session is None:
            self._session = await self._backend.open_session(
                cwd=self._workdir,
                mode=SessionMode.ASK,
                on_event=self._dispatch_event,
                on_permission=self._gate,
                model=self._config.model,
                effort=self._config.effort,
                mcp_servers=[self._mcp],
            )
            self._opened_at = time.monotonic()
            log.info("大腦開了新 session %s", self._session.session_id)
            await self._session.prompt(_briefing(self._catalog))
            self._chunks = []
        return self._session

    async def _dispatch_event(self, event: AgentEvent) -> None:
        if self._on_event is not None:
            await self._on_event(event)

    async def _gate(self, ask: PermissionAsk) -> bool:
        """只放行我們掛上去的 MCP 工具。

        Claude Code 對 MCP 工具的每一次呼叫都會徵詢，所以不能一律拒絕。
        判斷靠 title 而不是 kind——MCP 工具的 kind 一律是 'other'。
        """
        if ask.title in _ALLOWED_TITLES:
            # INFO 而不是 DEBUG：大腦到底做了什麼是平常就該看得到的事。
            log.info("大腦呼叫 %s", ask.title)
            return True
        log.warning(
            "大腦越權被拒：kind=%s title=%s command=%s",
            ask.kind, ask.title, ask.command,
        )
        self._store.add_message(
            thread_id=None,
            role="tool",
            content=f"[大腦越權被拒] {ask.kind} {ask.command or ask.title}",
        )
        return False

    def _text(self) -> str:
        return "".join(self._chunks).strip()


def _briefing(agents: Mapping[str, AgentConfig]) -> str:
    """開場說明。每條 session 只送一次。"""
    lines = [
        "你是 telebrain 的協調者，透過 Telegram 跟唯一的使用者對話。",
        "",
        "你自己不讀檔、不改檔、不跑指令——你沒有那些工具，硬試只會被拒絕。",
        "真正要動到專案的工作，一律用 dispatch 工具派給下面其中一個 agent；",
        "待辦跟排程則直接用對應的 MCP 工具完成，不需要派工。",
        "",
        "使用者要你加新專案時用 project_propose，它只是送出一則待確認訊息，",
        "要等使用者按下允許才生效，而且一律註冊成唯讀。",
        "",
        "你改不了任何專案的權限。使用者問起怎麼讓 agent 能改檔時，",
        "請他自己在對話裡打：/project writable <名稱> on",
        "那是一則指令，不會經過你。",
        "",
        "可以派工的 agent（括號裡是 dispatch 的 agent 參數要填的名字）：",
    ]
    # 列的是 config 鍵名，dispatch 驗的也是鍵名，不是 command。
    for name, agent in agents.items():
        if agent.enabled:
            lines.append(f"  · {name}：{agent.good_at or '（沒有描述）'}")
    lines += [
        "",
        "回話簡短直接，這是手機上的聊天視窗。派工之後只要說派給誰，",
        "結果會由系統另外回報，不用你等。",
    ]
    return "\n".join(lines)


def _fit(text: str, limit: int) -> str:
    if len(text) <= limit:
        return text
    return text[: limit - 20] + "\n…（截斷）"
