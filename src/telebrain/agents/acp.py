"""ACP 實作的 AgentBackend。

幾個實測得到的約束，改動時要留意：

* Windows 上無副檔名時：PATH 有 `.cmd` 用 `.cmd`，否則有 `.exe` 用 `.exe`，
  否則保留原名交 OS/PATH（避免把僅有 `.exe` 的 CLI 硬補成不存在的 `.cmd`）。
* `new_session` 的預設 mode 是 `auto`，永遠不會呼叫 `request_permission`，
  所以開完 session 一定要顯式設 mode。
* 權限回應格式是 `{"outcome": "selected", "optionId": <id>}`；
  `{"outcome": "cancelled"}` 是「使用者關掉對話框」。格式錯 agent 會無聲掛住。
* SDK 收尾時會撞 "message queue already closed"。
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import platform
import shutil
from typing import Any, Sequence

from acp import PROTOCOL_VERSION, spawn_agent_process, text_block
from acp.connection import StreamDirection, StreamEvent
from acp.schema import (
    ClientCapabilities,
    FileSystemCapabilities,
    RequestPermissionResponse,
)

from .base import (
    AgentSession,
    EventHandler,
    Finished,
    McpServerRef,
    PermissionAsk,
    PermissionHandler,
    SessionMode,
    TextChunk,
    ToolEvent,
)
from .profiles import CLAUDE_CODE, AgentProfile

IS_WINDOWS = platform.system() == "Windows"

DEFAULT_PROMPT_TIMEOUT = 1800.0

log = logging.getLogger(__name__)

RAW_LOG_TRUNCATE = 800
"""單則原始 JSON-RPC 訊息在 DEBUG log 裡最多印出的字元數。"""


class _RawLogger:
    """把跟 agent process 之間的原始 JSON-RPC 往返記到 DEBUG log；除錯用。

    只在 verbose（DEBUG）時才組字串，避免正常執行時的序列化開銷。
    """

    def __init__(self, label: str) -> None:
        self._label = label
        self._seq = 0

    def __call__(self, event: StreamEvent) -> None:
        if not log.isEnabledFor(logging.DEBUG):
            return
        self._seq += 1
        direction = "收到" if event.direction is StreamDirection.INCOMING else "送出"
        raw = json.dumps(event.message, ensure_ascii=False)
        truncated = (
            raw if len(raw) <= RAW_LOG_TRUNCATE
            else raw[:RAW_LOG_TRUNCATE] + f"…(truncated，原長 {len(raw)})"
        )
        log.debug(
            "[%s] %s第 %d 則: %s", self._label, direction, self._seq, truncated
        )
        self._log_summary(event.message)

    def _log_summary(self, message: dict[str, Any]) -> None:
        method = message.get("method")
        if not method:
            return
        log.debug("[%s] method=%s", self._label, method)
        params = message.get("params")
        if not isinstance(params, dict):
            return
        session_id = params.get("sessionId")
        if session_id:
            log.debug("[%s]   └─ session_id=%s", self._label, session_id)
        update = params.get("update")
        if isinstance(update, dict):
            kind = update.get("sessionUpdate")
            status = update.get("status")
            if kind:
                log.debug(
                    "[%s]   └─ sessionUpdate=%s status=%s", self._label, kind, status
                )

# vendor extension method（Cursor 等）的 blocking outcome；未列出的一律 cancelled。
_EXTENSION_OUTCOMES = {
    "cursor/ask_question": "skipped",
    "cursor/create_plan": "rejected",
}


async def _ignore_event(event) -> None:
    """resume 期間的佔位事件處理器。"""


class _AcpClient:
    """ACP 的 client 側。把 agent 回傳的東西轉成我們的抽象事件。"""

    def __init__(self, on_event: EventHandler, on_permission: PermissionHandler) -> None:
        self.on_event = on_event
        self._on_permission = on_permission

    async def request_permission(self, session_id, tool_call, options, **kwargs):
        ask = PermissionAsk(
            kind=str(getattr(tool_call, "kind", "") or ""),
            title=str(getattr(tool_call, "title", "") or ""),
            command=_extract_command(getattr(tool_call, "raw_input", None)),
            raw=dict(getattr(tool_call, "raw_input", None) or {}),
        )
        allowed = await self._on_permission(ask)
        option_id = _pick_option(options, allow=allowed)
        if option_id is None:
            return RequestPermissionResponse.model_validate(
                {"outcome": {"outcome": "cancelled"}}
            )
        return RequestPermissionResponse.model_validate(
            {"outcome": {"outcome": "selected", "optionId": option_id}}
        )

    async def session_update(self, session_id, update, **kwargs):
        name = type(update).__name__
        if "AgentMessageChunk" in name:
            text = _extract_text(update)
            if text:
                await self.on_event(TextChunk(text=text))
        elif "ToolCall" in name:
            raw = getattr(update, "raw_input", None)
            await self.on_event(
                ToolEvent(
                    kind=str(getattr(update, "kind", "") or ""),
                    title=str(getattr(update, "title", "") or ""),
                    command=_extract_command(raw),
                )
            )

    # client 不宣告 fs / terminal；以下為協定所需 stub。
    async def read_text_file(self, session_id, path, line=None, limit=None, **kwargs):
        raise NotImplementedError("telebrain 不提供 client 端檔案讀取")

    async def write_text_file(self, session_id, path, content, **kwargs):
        raise NotImplementedError("telebrain 不提供 client 端檔案寫入")

    async def ext_method(self, name: str, payload: dict[str, Any]) -> dict[str, str]:
        """未實作的 blocking vendor extension；一律立即回覆，不讓 agent 卡在等待。"""
        return {"outcome": _EXTENSION_OUTCOMES.get(name, "cancelled")}

    async def ext_notification(self, name: str, payload: dict[str, Any]) -> None:
        """notification 型 vendor extension；no-op。"""


class AcpSession:
    """一條 agent session，行程的生命週期綁在它身上。"""

    def __init__(
        self,
        conn: Any,
        session_id: str,
        timeout: float,
        stack: contextlib.AsyncExitStack,
    ) -> None:
        self._conn = conn
        self.session_id = session_id
        self._timeout = timeout
        self._stack = stack

    async def prompt(self, text: str) -> Finished:
        result = await asyncio.wait_for(
            self._conn.prompt(session_id=self.session_id, prompt=[text_block(text)]),
            timeout=self._timeout,
        )
        return Finished(
            stop_reason=str(getattr(result, "stop_reason", "") or "unknown"),
            total_tokens=_extract_total_tokens(getattr(result, "usage", None)),
        )

    async def cancel(self) -> None:
        with contextlib.suppress(Exception):
            await self._conn.cancel(session_id=self.session_id)

    async def close(self) -> None:
        with contextlib.suppress(Exception):
            await self._conn.close_session(session_id=self.session_id)
        try:
            await self._stack.aclose()
        except RuntimeError as exc:
            if "queue already closed" not in str(exc):
                raise


class AcpBackend:
    """一個 backend 對應一種 agent CLI，每次 open_session 起一個新行程。"""

    def __init__(
        self,
        command: str,
        args: Sequence[str] = (),
        *,
        profile: AgentProfile = CLAUDE_CODE,
        prompt_timeout: float = DEFAULT_PROMPT_TIMEOUT,
    ) -> None:
        self._command = _resolve_command(command)
        self._args = list(args)
        self._profile = profile
        self._timeout = prompt_timeout
        self._sessions: list[AcpSession] = []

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
    ) -> AgentSession:
        return await self._start(
            resume=None,
            cwd=cwd,
            mode=mode,
            on_event=on_event,
            on_permission=on_permission,
            model=model,
            effort=effort,
            mcp_servers=mcp_servers,
        )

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
        return await self._start(
            resume=session_id,
            cwd=cwd,
            mode=mode,
            on_event=on_event,
            on_permission=on_permission,
            model=model,
            effort=effort,
            mcp_servers=mcp_servers,
        )

    async def _start(
        self,
        *,
        resume: str | None,
        cwd: str,
        mode: SessionMode,
        on_event: EventHandler,
        on_permission: PermissionHandler,
        model: str | None,
        effort: str | None,
        mcp_servers: Sequence[McpServerRef],
    ) -> AgentSession:
        # 設定套用前先用佔位 handler；完成後再接上 on_event。
        client = _AcpClient(_ignore_event, on_permission)
        stack = contextlib.AsyncExitStack()
        spawn_args = _spawn_args(
            self._args,
            model=model,
            effort=effort,
            via=self._profile.session_config_via,
        )
        try:
            conn, _proc = await stack.enter_async_context(
                spawn_agent_process(
                    client,
                    self._command,
                    *spawn_args,
                    observers=[_RawLogger(self._profile.name)],
                )
            )

            await conn.initialize(
                protocol_version=PROTOCOL_VERSION,
                client_capabilities=ClientCapabilities(
                    fs=FileSystemCapabilities(
                        read_text_file=False, write_text_file=False
                    ),
                    terminal=False,
                ),
            )

            if self._profile.auth_method_id:
                await conn.authenticate(method_id=self._profile.auth_method_id)

            payload = [_mcp_payload(m) for m in mcp_servers]
            if resume:
                resume_call = getattr(conn, self._profile.resume_kind)
                await resume_call(session_id=resume, cwd=cwd, mcp_servers=payload)
                session_id = resume
            else:
                session_id = (
                    await conn.new_session(cwd=cwd, mcp_servers=payload)
                ).session_id

            # new / resume 後預設 mode 為 auto；必須顯式設定。
            await conn.set_session_mode(
                session_id=session_id, mode_id=self._profile.mode_ids[mode]
            )

            if self._profile.session_config_via == "rpc":
                if model:
                    await _set_and_verify(conn, session_id, "model", model)
                if effort:
                    await _set_and_verify(
                        conn, session_id, "effort", effort, model=model
                    )
        except BaseException:
            with contextlib.suppress(Exception):
                await stack.aclose()
            raise

        client.on_event = on_event
        live = AcpSession(conn, session_id, self._timeout, stack)
        self._sessions.append(live)
        return live

    async def aclose(self) -> None:
        for session in list(self._sessions):
            with contextlib.suppress(Exception):
                await session.close()
        self._sessions.clear()


def _spawn_args(
    base: Sequence[str],
    *,
    model: str | None,
    effort: str | None,
    via: str,
) -> list[str]:
    """cli via 時把 model / effort 併入 spawn 參數；rpc 則原樣回傳 base。"""
    args = list(base)
    if via != "cli":
        return args
    if model:
        args.extend(("--model", model))
    if effort:
        args.extend(("--effort", effort))
    return args


async def _set_and_verify(
    conn: Any,
    session_id: str,
    config_id: str,
    value: str,
    *,
    model: str | None = None,
) -> None:
    """設定 config 並比對回傳的 currentValue；靜默失敗時以實際值為準。

    無效的 model/effort 組合由呼叫例外判定（config_options 清單不反映相容性）。
    """
    try:
        resp = await conn.set_config_option(
            session_id=session_id, config_id=config_id, value=value
        )
    except Exception as exc:
        raise RuntimeError(
            f"agent 拒絕了設定 {config_id}={value!r}"
            + (f"（目前 model={model!r}）" if model else "")
            + f"：{exc}。"
            + (
                " effort 只有支援 extended thinking 的 model 吃得下，"
                "haiku 不行——把 brain.effort 拿掉，或把 model 換成 sonnet 以上。"
                if config_id == "effort"
                else ""
            )
        ) from exc

    actual = _current_value(resp, config_id)
    if actual != value:
        raise RuntimeError(
            f"agent 沒有套用 {config_id}={value!r}（目前是 {actual!r}）。"
        )


def _resolve_command(command: str) -> str:
    if not IS_WINDOWS or command.lower().endswith((".exe", ".cmd", ".bat")):
        return command
    cmd = f"{command}.cmd"
    if shutil.which(cmd) is not None:
        return cmd
    exe = f"{command}.exe"
    if shutil.which(exe) is not None:
        return exe
    return command


def _mcp_payload(ref: McpServerRef) -> dict[str, Any]:
    return {
        "type": "http",
        "name": ref.name,
        "url": ref.url,
        "headers": [{"name": "Authorization", "value": f"Bearer {ref.token}"}],
    }


def _pick_option(options: Sequence[Any], *, allow: bool) -> str | None:
    """option_id 由 agent 每次產生，不能寫死。一律排除 `always` 類選項。"""
    wanted = "allow_once" if allow else "reject_once"
    for opt in options:
        if str(getattr(opt, "kind", "")) == wanted:
            return getattr(opt, "option_id", None)
    prefix = "allow" if allow else "reject"
    for opt in options:
        kind = str(getattr(opt, "kind", ""))
        if kind.startswith(prefix) and "always" not in kind:
            return getattr(opt, "option_id", None)
    return None


def _extract_command(raw_input: Any) -> str | None:
    if isinstance(raw_input, dict):
        value = raw_input.get("command")
        if isinstance(value, str):
            return value
    return None


def _extract_text(update: Any) -> str:
    content = getattr(update, "content", None)
    for candidate in (getattr(content, "text", None), getattr(update, "text", None)):
        if isinstance(candidate, str):
            return candidate
    return ""


def _extract_total_tokens(usage: Any) -> int | None:
    for name in ("total_tokens", "totalTokens"):
        value = getattr(usage, name, None)
        if isinstance(value, int):
            return value
    return None


def _current_value(resp: Any, config_id: str) -> Any:
    # 欄位名可能是 snake 或 camel。
    for opt in getattr(resp, "config_options", None) or []:
        if getattr(opt, "id", None) == config_id:
            return getattr(opt, "current_value", None)
    return None
