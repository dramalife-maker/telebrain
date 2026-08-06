"""一般對話 session：每 (chat_id, thread_id) 一條 ACP session。

cwd 指向空目錄；工具只有 MCP。thread_id=None 代表主對話。
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import re
import time
from typing import Callable, Mapping
from urllib.parse import urlparse

from .agents.base import (
    AgentBackend,
    AgentEvent,
    AgentSession,
    EventHandler,
    McpServerRef,
    PermissionAsk,
    PermissionHandler,
    SessionMode,
    TextChunk,
)
from .chat.base import ChatAdapter, IncomingMessage, MessageFormat
from .config import AgentConfig, BrainConfig
from .db.store import Project, SessionRecord, Store
from .mcp.relay import fetch_relayed_reply
from .mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles
from .notion_reporter import NOTION_REPORTER_NAME
from .permissions import Action, Context, Decision, Trigger, decide
from .sessions import SessionRegistry, SessionSlot

log = logging.getLogger(__name__)

NO_REPLY_FALLBACK = "（沒有回應）"

_ACTION_BY_KIND = {
    "read": Action.READ,
    "search": Action.READ,
    "fetch": Action.READ,
    "think": Action.READ,
    "execute": Action.SHELL,
    "edit": Action.WRITE,
    "delete": Action.WRITE,
    "move": Action.WRITE,
}

_JSON_OBJECT_RE = re.compile(r"\{.*\}", re.DOTALL)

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
        backends: Mapping[str, AgentBackend] | None = None,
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
        # 預設 backend；backends 缺省時只含預設 agent。
        self._backends: dict[str, AgentBackend] = (
            dict(backends) if backends is not None else {agent_name: backend}
        )
        if agent_name not in self._backends:
            self._backends[agent_name] = backend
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
            slot.stream_buf = []
            try:
                await slot.session.prompt(_tag(msg) + msg.text)
                streamed = "".join(slot.stream_buf)
                reply, fmt = await self._take_reply(
                    chat_id, thread_id, streamed=streamed
                )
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
            finally:
                slot.stream_buf = None

            with contextlib.suppress(Exception):
                await self._chat.edit(
                    chat_id,
                    placeholder,
                    _fit(reply, self._chat.max_message_length),
                    format=fmt,
                )

    async def open_thread_session(
        self,
        chat_id: str,
        thread_id: str,
        project: Project | None = None,
        agent_name: str | None = None,
    ) -> None:
        """為 slash 指令開出的 topic 登記一條 session。"""
        await self._ensure_slot(
            chat_id, thread_id, project=project, agent_name=agent_name
        )

    async def extract_task(
        self, description: str
    ) -> tuple[Project | None, str]:
        """從 /task 說明抽出專案與濃縮標題；失敗時回退 (None, 截斷標題)。"""
        fallback = _task_fallback_title(description)
        if not description.strip():
            return None, fallback

        candidates = self._store.list_enabled_project_candidates()
        buf: list[str] = []

        async def on_event(event: AgentEvent) -> None:
            if isinstance(event, TextChunk) and event.text:
                buf.append(event.text)

        async def deny(_ask: PermissionAsk) -> bool:
            return False

        session = None
        try:
            session = await self._backend.open_session(
                cwd=self._workdir,
                mode=SessionMode.PLAN,
                on_event=on_event,
                on_permission=deny,
                model=self._config.model,
                effort=self._config.effort,
                mcp_servers=(),
            )
            await session.prompt(_extraction_prompt(candidates, description))
            project, title = self._parse_extraction("".join(buf), fallback)
            if project is not None:
                log.info("/task 比對到專案 %s title=%r", project.name, title)
            return project, title
        except Exception:  # noqa: BLE001
            log.warning("/task 專案抽取失敗，回退預設標題", exc_info=True)
            return None, fallback
        finally:
            if session is not None:
                with contextlib.suppress(Exception):
                    await session.close()

    async def run_in_thread(
        self, chat_id: str, thread_id: str, text: str
    ) -> None:
        """對已登記的 thread slot 執行一輪 prompt(text)，流程比照 handle()。"""
        slot = self._registry.get(chat_id, thread_id)
        if slot is None:
            log.warning(
                "run_in_thread 找不到 slot chat=%s thread=%s", chat_id, thread_id
            )
            return
        async with slot.lock:
            placeholder = await self._chat.send(
                chat_id, "…", thread_id=thread_id
            )
            slot.stream_buf = []
            try:
                await slot.session.prompt(text)
                streamed = "".join(slot.stream_buf)
                reply, fmt = await self._take_reply(
                    chat_id, thread_id, streamed=streamed
                )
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
            finally:
                slot.stream_buf = None

            with contextlib.suppress(Exception):
                await self._chat.edit(
                    chat_id,
                    placeholder,
                    _fit(reply, self._chat.max_message_length),
                    format=fmt,
                )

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
        try:
            await self._ensure_slot(chat_id, thread_id, force_new=True)
        except Exception as exc:  # noqa: BLE001
            log.exception("session 重載失敗 chat=%s thread=%s", chat_id, thread_id)
            return f"大腦重載失敗：{exc!r}"
        return "大腦 session 已重載。"

    async def set_system_prompt(
        self, chat_id: str, thread_id: str | None, text: str
    ) -> str:
        """設定目前 (chat_id, thread_id) 的 system prompt；非空時立刻送一輪 prompt。"""
        try:
            slot = await self._ensure_slot(chat_id, thread_id)
        except Exception as exc:  # noqa: BLE001
            log.exception(
                "設定 system prompt 時開 session 失敗 chat=%s thread=%s",
                chat_id,
                thread_id,
            )
            return f"設定 system prompt 失敗：{exc!r}"
        self._store.set_session_system_prompt(chat_id, thread_id, text)
        if text:
            await slot.session.prompt(text)
            return "system prompt 已更新。"
        return "system prompt 已清除。"

    async def switch_agent(
        self, chat_id: str, thread_id: str | None, agent_name: str
    ) -> str:
        """切換目前 session 的 agent 並強制 open 新 ACP；保留 project_id。"""
        if agent_name not in self._backends:
            return f"找不到 agent {agent_name!r}。"

        slot = self._registry.get(chat_id, thread_id)
        if slot is not None and slot.lock.locked():
            await slot.session.cancel()
            async with slot.lock:
                pass
        await self._close_slot(chat_id, thread_id)

        recorded = self._store.get_session(chat_id, thread_id)
        project_id = recorded.project_id if recorded is not None else None
        project = (
            self._store.get_project(project_id) if project_id is not None else None
        )
        cwd = project.path if project is not None else self._workdir
        on_permission = (
            self._gate if project is None else self._gate_for(project)
        )
        resolved_name, backend, model, effort = self._resolve_agent(
            agent_name, None
        )

        try:
            session = await backend.open_session(
                cwd=cwd,
                mode=SessionMode.ASK,
                on_event=self._event_handler_for(chat_id, thread_id),
                on_permission=on_permission,
                model=model,
                effort=effort,
                mcp_servers=self._mcp_servers(),
            )
        except Exception as exc:  # noqa: BLE001
            log.exception(
                "切換 agent 失敗 chat=%s thread=%s agent=%s",
                chat_id,
                thread_id,
                agent_name,
            )
            return f"切換 agent 失敗：{exc!r}"

        self._store.upsert_session(
            chat_id=chat_id,
            thread_id=thread_id,
            acp_session_id=session.session_id,
            agent=resolved_name,
            project_id=project_id,
            system_prompt=recorded.system_prompt if recorded else None,
        )
        await self._registry.put(chat_id, thread_id, session)
        await self._send_system_prompts(session, project, recorded)
        if thread_id is None:
            await session.prompt(
                _briefing(
                    self._catalog,
                    notion_enabled=self._notion_mcp is not None,
                )
            )
        log.info(
            "切換 agent → %s chat=%s thread=%s session=%s",
            resolved_name,
            chat_id,
            thread_id,
            session.session_id,
        )
        return f"已切換到 agent {resolved_name} 並重建 session。"

    async def switch_project(
        self, chat_id: str, thread_id: str | None, name: str
    ) -> str:
        """切換目前 session 的專案並強制 open 新 ACP；保留 agent 綁定。

        `name` 為 `none`（呼叫端已正規化）時清除專案綁定，cwd 退回 workdir。
        """
        if name.lower() == "none":
            project = None
            project_id = None
            label = "none（已清除專案綁定）"
        else:
            project = self._store.find_project(name)
            if project is None:
                return f"找不到專案 {name!r}。"
            project_id = project.id
            label = project.name

        slot = self._registry.get(chat_id, thread_id)
        if slot is not None and slot.lock.locked():
            await slot.session.cancel()
            async with slot.lock:
                pass
        await self._close_slot(chat_id, thread_id)

        recorded = self._store.get_session(chat_id, thread_id)
        cwd = project.path if project is not None else self._workdir
        on_permission = (
            self._gate if project is None else self._gate_for(project)
        )
        resolved_name, backend, model, effort = self._resolve_agent(
            None, recorded.agent if recorded is not None else None
        )

        try:
            session = await backend.open_session(
                cwd=cwd,
                mode=SessionMode.ASK,
                on_event=self._event_handler_for(chat_id, thread_id),
                on_permission=on_permission,
                model=model,
                effort=effort,
                mcp_servers=self._mcp_servers(),
            )
        except Exception as exc:  # noqa: BLE001
            log.exception(
                "切換專案失敗 chat=%s thread=%s project=%s",
                chat_id,
                thread_id,
                name,
            )
            return f"切換專案失敗：{exc!r}"

        self._store.upsert_session(
            chat_id=chat_id,
            thread_id=thread_id,
            acp_session_id=session.session_id,
            agent=resolved_name,
            project_id=project_id,
            system_prompt=recorded.system_prompt if recorded else None,
        )
        await self._registry.put(chat_id, thread_id, session)
        await self._send_system_prompts(session, project, recorded)
        if thread_id is None:
            await session.prompt(
                _briefing(
                    self._catalog,
                    notion_enabled=self._notion_mcp is not None,
                )
            )
        log.info(
            "切換專案 → %s chat=%s thread=%s session=%s agent=%s",
            label,
            chat_id,
            thread_id,
            session.session_id,
            resolved_name,
        )
        return f"已切換到專案 {label} 並重建 session。"

    # ------------------------------------------------------------------

    def _mcp_servers(self) -> list[McpServerRef]:
        servers = [self._mcp]
        if self._notion_mcp is not None:
            servers.append(self._notion_mcp)
        return servers

    def _resolve_agent(
        self,
        agent_name: str | None,
        recorded_agent: str | None,
    ) -> tuple[str, AgentBackend, str | None, str | None]:
        """決定本輪要用的 agent 名稱／backend／model／effort；失效則回退預設。"""
        candidate = agent_name if agent_name is not None else recorded_agent
        if candidate is not None and candidate in self._backends:
            cfg = self._catalog.get(candidate)
            if cfg is not None:
                return (
                    candidate,
                    self._backends[candidate],
                    cfg.model,
                    cfg.effort,
                )
            return (
                candidate,
                self._backends[candidate],
                self._config.model,
                self._config.effort,
            )
        return (
            self._agent_name,
            self._backend,
            self._config.model,
            self._config.effort,
        )

    async def _ensure_slot(
        self,
        chat_id: str,
        thread_id: str | None,
        project: Project | None = None,
        agent_name: str | None = None,
        *,
        force_new: bool = False,
    ) -> SessionSlot:
        """先查記憶體，再被動 resume，否則開新；成功後 upsert sessions。

        force_new=True（/reset）：略過 resume，強制開新底層 session，但仍從
        recorded 讀取 project_id／agent／system_prompt 綁定。
        """
        existing = self._registry.get(chat_id, thread_id)
        if existing is not None:
            expired = (
                time.monotonic() - existing.opened_at
                > self._config.session_reset_after_hours * 3600
            )
            if not expired and not force_new:
                return existing
            await self._close_slot(chat_id, thread_id)

        recorded = self._store.get_session(chat_id, thread_id)
        effective = project
        if effective is None and recorded is not None and recorded.project_id is not None:
            effective = self._store.get_project(recorded.project_id)
        cwd = effective.path if effective is not None else self._workdir
        on_permission = (
            self._gate if effective is None else self._gate_for(effective)
        )
        resolved_name, backend, model, effort = self._resolve_agent(
            agent_name,
            recorded.agent if recorded is not None else None,
        )

        session = None
        is_new = True
        if recorded is not None and not force_new:
            try:
                session = await backend.resume_session(
                    recorded.acp_session_id,
                    cwd=cwd,
                    mode=SessionMode.ASK,
                    on_event=self._event_handler_for(chat_id, thread_id),
                    on_permission=on_permission,
                    model=model,
                    effort=effort,
                    mcp_servers=self._mcp_servers(),
                )
                is_new = False
                log.info(
                    "resume session %s → %s chat=%s thread=%s agent=%s",
                    recorded.acp_session_id,
                    session.session_id,
                    chat_id,
                    thread_id,
                    resolved_name,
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
            session = await backend.open_session(
                cwd=cwd,
                mode=SessionMode.ASK,
                on_event=self._event_handler_for(chat_id, thread_id),
                on_permission=on_permission,
                model=model,
                effort=effort,
                mcp_servers=self._mcp_servers(),
            )
            log.info(
                "開了新 session %s chat=%s thread=%s agent=%s",
                session.session_id,
                chat_id,
                thread_id,
                resolved_name,
            )

        project_id = (
            project.id
            if project is not None
            else (recorded.project_id if recorded else None)
        )
        self._store.upsert_session(
            chat_id=chat_id,
            thread_id=thread_id,
            acp_session_id=session.session_id,
            agent=resolved_name,
            project_id=project_id,
            system_prompt=recorded.system_prompt if recorded else None,
        )
        slot = await self._registry.put(chat_id, thread_id, session)
        # 新建底層 session：先送專案／thread system prompt，再送一般對話 briefing。
        if is_new:
            await self._send_system_prompts(session, effective, recorded)
            if thread_id is None:
                await session.prompt(
                    _briefing(
                        self._catalog,
                        notion_enabled=self._notion_mcp is not None,
                    )
                )
        return slot

    async def _send_system_prompts(
        self,
        session: AgentSession,
        project: Project | None,
        recorded: SessionRecord | None,
    ) -> None:
        """對新建底層 session 依序送出專案預設與 thread 自己的 system prompt。"""
        layers: list[str] = []
        if project is not None and project.system_prompt:
            layers.append(project.system_prompt)
        if recorded is not None and recorded.system_prompt:
            layers.append(recorded.system_prompt)
        for text in layers:
            await session.prompt(text)

    async def _close_slot(self, chat_id: str, thread_id: str | None) -> None:
        slot = await self._registry.remove(chat_id, thread_id)
        if slot is None:
            return
        with contextlib.suppress(Exception):
            await slot.session.close()

    async def _take_reply(
        self,
        chat_id: str,
        thread_id: str | None,
        *,
        streamed: str = "",
    ) -> tuple[str, MessageFormat]:
        """優先 send_message relay；沒有則用本輪串流文字；再沒有才 fallback。"""
        relayed = await fetch_relayed_reply(
            base_url=self._mcp_base,
            token=self._mcp_token,
            chat_id=chat_id,
            thread_id=thread_id,
        )
        if relayed is not None:
            return relayed.text or NO_REPLY_FALLBACK, relayed.format  # type: ignore[return-value]
        text = streamed.strip()
        if text:
            return text, "plain"
        return NO_REPLY_FALLBACK, "plain"

    def _event_handler_for(
        self, chat_id: str, thread_id: str | None
    ) -> EventHandler:
        """綁定到特定 (chat_id, thread_id)，以便平行 topic 各自收集串流。"""

        async def on_event(event: AgentEvent) -> None:
            if isinstance(event, TextChunk) and event.text:
                slot = self._registry.get(chat_id, thread_id)
                if slot is not None and slot.stream_buf is not None:
                    slot.stream_buf.append(event.text)
            if self._on_event is not None:
                await self._on_event(event)

        return on_event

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

    def _gate_for(self, project: Project | None) -> PermissionHandler:
        """專案已知時以 writable + decide() 審核；否則等同 _gate。"""
        if project is None:
            return self._gate

        async def on_permission(ask: PermissionAsk) -> bool:
            if ask.title in self._allowed_titles:
                log.info("大腦呼叫 %s", ask.title)
                return True
            action = _ACTION_BY_KIND.get(ask.kind.lower(), Action.WRITE)
            decision = decide(
                Context(
                    action=action,
                    trigger=Trigger.CHAT,
                    writable=project.writable,
                    is_self=False,
                    in_scope=True,
                    bypass=self._bypass_source(),
                )
            )
            if decision is Decision.ALLOW:
                log.info(
                    "大腦專案放行：project=%s kind=%s %s",
                    project.name,
                    ask.kind,
                    ask.command or ask.title,
                )
                return True
            log.warning(
                "大腦專案越權被拒：project=%s kind=%s title=%s command=%s decision=%s",
                project.name,
                ask.kind,
                ask.title,
                ask.command,
                decision.value,
            )
            self._store.add_audit_log(
                f"[大腦越權被拒] {ask.kind} {ask.command or ask.title}"
            )
            return False

        return on_permission

    def _parse_extraction(
        self, text: str, fallback_title: str
    ) -> tuple[Project | None, str]:
        """從抽取回覆解析 (project, title)；解析失敗時回退。"""
        match = _JSON_OBJECT_RE.search(text)
        if match is None:
            log.warning("/task 抽取回覆無法解析為 JSON")
            return None, fallback_title
        try:
            data = json.loads(match.group(0))
        except json.JSONDecodeError:
            log.warning("/task 抽取回覆 JSON 解析失敗")
            return None, fallback_title
        if not isinstance(data, dict):
            return None, fallback_title

        raw_title = data.get("title")
        title = (
            str(raw_title).strip()
            if isinstance(raw_title, str) and raw_title.strip()
            else fallback_title
        )
        # 濃縮標題上限與既有 topic 標題規則一致。
        title = title[:128]

        raw_project = data.get("project")
        if raw_project is None or raw_project == "":
            return None, title
        if not isinstance(raw_project, str):
            return None, fallback_title
        project = self._store.find_project(raw_project.strip())
        if project is None:
            log.warning("/task 抽取到不存在的專案 %r，回退", raw_project)
            return None, fallback_title
        return project, title


def _task_fallback_title(description: str) -> str:
    return (description or "任務")[:128]


def _extraction_prompt(candidates: list, description: str) -> str:
    lines = [
        "從使用者的 /task 說明中抽出對應專案與濃縮 topic 標題。",
        "只回一段 JSON，格式：",
        '{"project": "<已註冊專案名稱或 null>", "title": "<濃縮標題>"}',
        "規則：",
        "- 只有說明明顯提到已知專案名稱或別名時才填 project；不確定就填 null。",
        "- title 要短，適合當聊天室 topic 標題；不要直接複製整段說明。",
        "- 不要執行任何工具，不要輸出 JSON 以外的說明。",
        "",
        "已知專案：",
    ]
    if not candidates:
        lines.append("（目前沒有已註冊專案）")
    else:
        for row in candidates:
            lines.append(
                f"- name={row['name']!r} description={row['description']!r}"
                f" aliases={row['aliases']}"
            )
    lines += ["", "使用者說明：", description]
    return "\n".join(lines)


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
