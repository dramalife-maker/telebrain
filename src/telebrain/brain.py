"""一般對話 session：每 (chat_id, thread_id) 一條 ACP session。

cwd 指向空目錄；工具只有 MCP。thread_id=None 代表主對話。
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import time
from typing import Callable, Mapping
from urllib.parse import urlparse

from .agents.base import (
    AgentBackend,
    AgentEvent,
    EventHandler,
    McpServerRef,
    PermissionAsk,
    SessionMode,
)
from .chat.base import ChatAdapter, IncomingMessage, MessageFormat
from .config import AgentConfig, BrainConfig
from .db.store import Store
from .mcp.relay import fetch_relayed_reply
from .mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles
from .notion_reporter import NOTION_REPORTER_NAME
from .sessions import SessionRegistry, SessionSlot

log = logging.getLogger(__name__)

NO_REPLY_FALLBACK = "（沒有回應）"

NOTION_ALLOWED_TOOLS = (
    "create_task",
    "query_tasks",
    "query_tasks_by_status",
    "get_status_options",
    "list_projects",
)


def notion_qualified_name(tool: str) -> str:
    return f"mcp__{NOTION_REPORTER_NAME}__{tool}"


def mcp_base_url(mcp_url: str) -> str:
    """從 streamable HTTP URL（…/mcp）取出 origin。"""
    parsed = urlparse(mcp_url)
    return f"{parsed.scheme}://{parsed.netloc}"


def _allowed_titles(*, notion_enabled: bool) -> frozenset[str]:
    titles: set[str] = set()
    for name in TOOL_NAMES:
        titles.update(permission_titles(MCP_SERVER_NAME, name))
    if notion_enabled:
        for name in NOTION_ALLOWED_TOOLS:
            titles.update(permission_titles(NOTION_REPORTER_NAME, name))
    return frozenset(titles)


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
        notion_mcp: McpServerRef | None = None,
        bypass_source: Callable[[], bool] = lambda: False,
        registry: SessionRegistry | None = None,
        agent_name: str = "claude-code",
    ) -> None:
        self._backend = backend
        self._chat = chat
        self._store = store
        self._config = config
        self._mcp = mcp
        self._notion_mcp = notion_mcp
        self._workdir = workdir
        self._catalog = agent_catalog
        self._allowed_titles = _allowed_titles(notion_enabled=notion_mcp is not None)
        self._bypass_source = bypass_source
        self._registry = registry if registry is not None else SessionRegistry()
        self._mcp_base = mcp_base_url(mcp.url)
        self._mcp_token = mcp.token
        self._agent_name = agent_name
        # 僅在 handle() 期間有值；briefing 輸出不轉發。
        self._on_event: EventHandler | None = None

    @property
    def registry(self) -> SessionRegistry:
        return self._registry

    def knows_session(self, chat_id: str, thread_id: str | None) -> bool:
        """記憶體或 sessions 表是否有該 key。"""
        if self._registry.get(chat_id, thread_id) is not None:
            return True
        return self._store.has_session(chat_id, thread_id)

    def is_busy(self, chat_id: str, thread_id: str | None) -> bool:
        slot = self._registry.get(chat_id, thread_id)
        return slot is not None and slot.lock.locked()

    # ------------------------------------------------------------------

    async def start(self) -> None:
        """啟動時驗證 model / effort 能開 session（不登記）。"""
        session = await self._backend.open_session(
            cwd=self._workdir,
            mode=SessionMode.ASK,
            on_event=self._dispatch_event,
            on_permission=self._gate,
            model=self._config.model,
            effort=self._config.effort,
            mcp_servers=self._mcp_servers(),
        )
        with contextlib.suppress(Exception):
            await session.close()

    async def handle(self, msg: IncomingMessage) -> None:
        """處理一則使用者訊息；依 (conversation_id, thread_id) 取用 session。"""
        chat_id = msg.conversation_id
        thread_id = msg.thread_id
        slot = await self._ensure_slot(chat_id, thread_id)
        async with slot.lock:
            placeholder = await self._chat.send(
                chat_id, "…", thread_id=thread_id
            )
            try:
                await slot.session.prompt(_tag(msg) + msg.text)
                reply, fmt = await self._take_reply(chat_id, thread_id)
            except asyncio.TimeoutError:
                log.warning("session 逾時 chat=%s thread=%s", chat_id, thread_id)
                await slot.session.cancel()
                reply, fmt = (
                    "大腦逾時了。可能是卡在等某個回應——這一輪先放棄。",
                    "plain",
                )
            except Exception as exc:  # noqa: BLE001
                log.exception("session 這一輪出錯 chat=%s", chat_id)
                reply, fmt = f"大腦出錯：{exc!r}", "plain"

            with contextlib.suppress(Exception):
                await self._chat.edit(
                    chat_id,
                    placeholder,
                    _fit(reply, self._chat.max_message_length),
                    format=fmt,
                )

    async def open_thread_session(
        self, chat_id: str, thread_id: str
    ) -> None:
        """為 slash 指令開出的 topic 登記一條 session。"""
        await self._ensure_slot(chat_id, thread_id)

    async def aclose(self) -> None:
        """關閉登記表中所有 session。"""
        keys = list(self._registry._slots.keys())
        for chat_id, thread_id in keys:
            await self._close_slot(chat_id, thread_id)

    async def reload_session(
        self, chat_id: str, thread_id: str | None = None
    ) -> str:
        """關閉並重開指定 (chat_id, thread_id) 的 session。"""
        slot = self._registry.get(chat_id, thread_id)
        if slot is not None and slot.lock.locked():
            await slot.session.cancel()
            async with slot.lock:
                pass
        await self._close_slot(chat_id, thread_id)
        self._store.delete_session(chat_id, thread_id)
        try:
            await self._ensure_slot(chat_id, thread_id)
        except Exception as exc:  # noqa: BLE001
            log.exception("session 重載失敗 chat=%s thread=%s", chat_id, thread_id)
            return f"大腦重載失敗：{exc!r}"
        return "大腦 session 已重載。"

    # ------------------------------------------------------------------

    def _mcp_servers(self) -> list[McpServerRef]:
        servers = [self._mcp]
        if self._notion_mcp is not None:
            servers.append(self._notion_mcp)
        return servers

    async def _ensure_slot(
        self, chat_id: str, thread_id: str | None
    ) -> SessionSlot:
        """先查記憶體，再被動 resume，否則開新；成功後 upsert sessions。"""
        existing = self._registry.get(chat_id, thread_id)
        if existing is not None:
            expired = (
                time.monotonic() - existing.opened_at
                > self._config.session_reset_after_hours * 3600
            )
            if not expired:
                return existing
            await self._close_slot(chat_id, thread_id)

        recorded = self._store.get_session(chat_id, thread_id)
        session = None
        is_new = True
        if recorded is not None:
            try:
                session = await self._backend.resume_session(
                    recorded.acp_session_id,
                    cwd=self._workdir,
                    mode=SessionMode.ASK,
                    on_event=self._dispatch_event,
                    on_permission=self._gate,
                    model=self._config.model,
                    effort=self._config.effort,
                    mcp_servers=self._mcp_servers(),
                )
                is_new = False
                log.info(
                    "resume session %s → %s chat=%s thread=%s",
                    recorded.acp_session_id,
                    session.session_id,
                    chat_id,
                    thread_id,
                )
            except Exception:  # noqa: BLE001
                log.warning(
                    "resume 失敗，改開新 session chat=%s thread=%s",
                    chat_id,
                    thread_id,
                    exc_info=True,
                )
                session = None

        if session is None:
            session = await self._backend.open_session(
                cwd=self._workdir,
                mode=SessionMode.ASK,
                on_event=self._dispatch_event,
                on_permission=self._gate,
                model=self._config.model,
                effort=self._config.effort,
                mcp_servers=self._mcp_servers(),
            )
            log.info(
                "開了新 session %s chat=%s thread=%s",
                session.session_id,
                chat_id,
                thread_id,
            )

        self._store.upsert_session(
            chat_id=chat_id,
            thread_id=thread_id,
            acp_session_id=session.session_id,
            agent=self._agent_name,
            project_id=recorded.project_id if recorded else None,
        )
        slot = await self._registry.put(chat_id, thread_id, session)
        # 一般對話開新才送 briefing；resume 成功或任務 topic 不送。
        if is_new and thread_id is None:
            await session.prompt(
                _briefing(
                    self._catalog,
                    notion_enabled=self._notion_mcp is not None,
                )
            )
        return slot

    async def _close_slot(self, chat_id: str, thread_id: str | None) -> None:
        slot = await self._registry.remove(chat_id, thread_id)
        if slot is None:
            return
        with contextlib.suppress(Exception):
            await slot.session.close()

    async def _take_reply(
        self, chat_id: str, thread_id: str | None
    ) -> tuple[str, MessageFormat]:
        relayed = await fetch_relayed_reply(
            base_url=self._mcp_base,
            token=self._mcp_token,
            chat_id=chat_id,
            thread_id=thread_id,
        )
        if relayed is None:
            return NO_REPLY_FALLBACK, "plain"
        return relayed.text or NO_REPLY_FALLBACK, relayed.format  # type: ignore[return-value]

    async def _dispatch_event(self, event: AgentEvent) -> None:
        if self._on_event is not None:
            await self._on_event(event)

    async def _gate(self, ask: PermissionAsk) -> bool:
        """白名單 MCP title 一律放行（不強制 kind）；其餘：
        kind 為 MCP-tool（other）則拒絕；其他 kind 看全域 bypass。
        """
        if ask.title in self._allowed_titles:
            log.info("大腦呼叫 %s", ask.title)
            return True
        if ask.kind != "other" and self._bypass_source():
            log.info("大腦直接執行（bypass）：kind=%s %s", ask.kind, ask.command or ask.title)
            return True
        log.warning(
            "大腦越權被拒：kind=%s title=%s command=%s",
            ask.kind, ask.title, ask.command,
        )
        self._store.add_audit_log(f"[大腦越權被拒] {ask.kind} {ask.command or ask.title}")
        return False


def _briefing(
    agents: Mapping[str, AgentConfig],
    *,
    notion_enabled: bool = False,
) -> str:
    """開場說明。每條 session 只送一次。"""
    lines = [
        "你是 telebrain 的協調者，透過 Telegram 跟唯一的使用者對話。",
        "",
        "你自己不讀檔、不改檔、不跑指令——你沒有那些工具，硬試只會被拒絕。",
        "真正要動到專案的工作，由使用者用 /task 指令在群組開新 topic；",
        "待辦跟排程則直接用對應的 MCP 工具完成。",
        "",
        "回覆使用者時務必呼叫 send_message，並帶上訊息前綴裡的 chat_id。"
        "一般對話的 thread 為空白：請省略 thread_id 或傳 null，不要發明舊的 topic id、"
        "也不要傳字串 'None' 或 '1'。",
        "format 可選 plain（預設）、markdown、html；每輪都要重新指定。",
        "",
        "使用者要你加新專案時用 project_propose，它只是送出一則待確認訊息，",
        "要等使用者按下允許才生效，而且一律註冊成唯讀。",
        "",
        "你改不了任何專案的權限。使用者問起怎麼讓 agent 能改檔時，",
        "請他自己在對話裡打：/project writable <名稱> on",
        "那是一則指令，不會經過你。",
        "",
        "每則使用者訊息前面都會有一段 `[chat_id=... thread=...]` 標記，",
        "那是這則訊息實際來源。呼叫 send_message 或 schedule_add 時，",
        "chat_id 參數要原樣帶入這段標記裡的 chat_id，不要自己編或延用別次對話的值。",
        "thread 非空時，send_message / schedule_add 的 thread 參數原樣帶入；",
        "thread 為空（一般對話）就不要帶 thread。",
        "使用者另外指定要送去哪裡時才不同。",
        "",
        "可用的 agent（開 topic 時可指定）：",
    ]
    for name, agent in agents.items():
        if agent.enabled:
            lines.append(f"  · {name}：{agent.good_at or '（沒有描述）'}")
    if notion_enabled:
        lines += [
            "",
            "待辦分流（依語意判斷，不要求使用者加標籤或手動指令）：",
            "  · 工作／公司事務（公司、專案、同事、會議、部署、客戶等）"
            "→ 呼叫 notion-reporter 的 create_task。",
            "  · 個人提醒（買東西、吃藥、私人行程等）→ 呼叫既有 mytodo_add。",
            "  · 無法判斷時先問使用者要記在哪裡，不要自行猜測寫錯位置。",
            "  · create_task 若需要專案，先 list_projects 或詢問使用者，不要臆造。",
        ]
    lines += [
        "",
        "回話簡短直接，這是手機上的聊天視窗。",
    ]
    return "\n".join(lines)


def _fit(text: str, limit: int) -> str:
    if len(text) <= limit:
        return text
    return text[: limit - 20] + "\n…（截斷）"


def _tag(msg: IncomingMessage) -> str:
    """機器可讀的來源標記，讓 agent 呼叫工具時能原樣帶出 chat_id。

    thread 空字串 = 一般對話（不要傳 thread_id）；避免寫成 thread=None 讓模型抄成字串。
    """
    thread = "" if msg.thread_id is None else msg.thread_id
    return f"[chat_id={msg.conversation_id} thread={thread}]\n"
