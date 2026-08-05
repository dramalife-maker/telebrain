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
from typing import Callable, Mapping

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
from .mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles
from .notion_reporter import NOTION_REPORTER_NAME

log = logging.getLogger(__name__)

REPLY_EDIT_INTERVAL = 2.0

NOTION_ALLOWED_TOOLS = (
    "create_task",
    "query_tasks",
    "query_tasks_by_status",
    "get_status_options",
    "list_projects",
)


def notion_qualified_name(tool: str) -> str:
    return f"mcp__{NOTION_REPORTER_NAME}__{tool}"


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

        self._session: AgentSession | None = None
        self._opened_at = 0.0
        self._lock = asyncio.Lock()
        self._chunks: list[str] = []
        # 僅在 handle() 期間有值；briefing 輸出不轉發。
        self._on_event: EventHandler | None = None

    # ------------------------------------------------------------------

    async def start(self) -> None:
        """啟動時開啟 session（含 model / effort 驗證）。"""
        async with self._lock:
            await self._ensure_session()

    async def handle(self, msg: IncomingMessage) -> None:
        """處理一則使用者訊息；經 _lock 序列化（單一 session）。"""
        async with self._lock:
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
                await session.prompt(_tag(msg) + msg.text)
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

            # 內容可能跟最後一次串流更新完全相同；Telegram 對這種「沒改變」的
            # edit 會回 BadRequest，此時畫面已經顯示正確內容，忽略即可。
            with contextlib.suppress(Exception):
                await self._chat.edit(
                    msg.conversation_id, placeholder, _fit(reply, self._chat.max_message_length)
                )

    async def aclose(self) -> None:
        if self._session is not None:
            with contextlib.suppress(Exception):
                await self._session.close()
            self._session = None

    async def reload_session(self) -> str:
        """關閉現行大腦 session（若有）並開新 session、重送 briefing。"""
        async with self._lock:
            await self.aclose()
            self._opened_at = 0.0
            try:
                await self._ensure_session()
            except Exception as exc:  # noqa: BLE001
                log.exception("大腦重載失敗")
                return f"大腦重載失敗：{exc!r}"
            return "大腦 session 已重載。"

    # ------------------------------------------------------------------

    def _mcp_servers(self) -> list[McpServerRef]:
        servers = [self._mcp]
        if self._notion_mcp is not None:
            servers.append(self._notion_mcp)
        return servers

    async def _ensure_session(self) -> AgentSession:
        """維持一條未過期的 session；新建時送 briefing。"""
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
                mcp_servers=self._mcp_servers(),
            )
            self._opened_at = time.monotonic()
            log.info("大腦開了新 session %s", self._session.session_id)
            await self._session.prompt(
                _briefing(
                    self._catalog,
                    notion_enabled=self._notion_mcp is not None,
                )
            )
            self._chunks = []
        return self._session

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

    def _text(self) -> str:
        return "".join(self._chunks).strip()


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
        "真正要動到專案的工作，一律用 dispatch 工具派給下面其中一個 agent；",
        "待辦跟排程則直接用對應的 MCP 工具完成，不需要派工。",
        "",
        "使用者接著追問同一件事、要你把後續工作派下去時，dispatch 帶上 resume_run，",
        "值填你上一次 dispatch 回報的那個 run 編號，工作就會回到同一個 topic、",
        "而且 agent 記得先前做過什麼。換一件事就不要帶，讓它另開一個 topic。",
        "",
        "使用者要你加新專案時用 project_propose，它只是送出一則待確認訊息，",
        "要等使用者按下允許才生效，而且一律註冊成唯讀。",
        "",
        "你改不了任何專案的權限。使用者問起怎麼讓 agent 能改檔時，",
        "請他自己在對話裡打：/project writable <名稱> on",
        "那是一則指令，不會經過你。",
        "",
        "每則使用者訊息前面都會有一段 `[chat_id=... thread=...]` 標記，",
        "那是這則訊息實際來源。呼叫 dispatch 或 schedule_add 時，",
        "chat_id 參數要原樣帶入這段標記裡的 chat_id，不要自己編或延用別次對話的值。",
        "schedule_add 的 message_thread_id 同理，預設也原樣帶入標記裡的 thread，",
        "讓排程回報在同一個 topic；使用者另外指定要送去哪裡時才不同。",
        "",
        "可以派工的 agent（括號裡是 dispatch 的 agent 參數要填的名字）：",
    ]
    # 列出的是 config 鍵名（dispatch 的 agent 參數）。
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
        "回話簡短直接，這是手機上的聊天視窗。派工之後只要說派給誰，",
        "結果會由系統另外回報，不用你等。",
    ]
    return "\n".join(lines)


def _fit(text: str, limit: int) -> str:
    if len(text) <= limit:
        return text
    return text[: limit - 20] + "\n…（截斷）"


def _tag(msg: IncomingMessage) -> str:
    """機器可讀的來源標記，讓 agent 呼叫 schedule_add 時能原樣帶出 chat_id。"""
    return f"[chat_id={msg.conversation_id} thread={msg.thread_id}]\n"
