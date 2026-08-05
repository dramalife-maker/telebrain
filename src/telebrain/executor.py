"""runs 表的唯一消費者。

一次 run：領取 → 解析專案 → 開 topic → 起 agent session → 串流進度 → 收尾回報。

工人不掛 telebrain 的 MCP，手上只有它自己的檔案與指令工具。
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import time
from pathlib import Path

from .agents.base import (
    AgentBackend,
    AgentEvent,
    Finished,
    PermissionAsk,
    SessionMode,
    TextChunk,
    ToolEvent,
)
from .chat.base import ChatAdapter, Choice
from .db.store import Project, Run, Store
from .permissions import Action, Context, Decision, Trigger, decide

log = logging.getLogger(__name__)

POLL_INTERVAL = 2.0
STATUS_EDIT_INTERVAL = 3.0
"""狀態訊息最小更新間隔（秒）。"""

TOPIC_TASK_CHARS = 10
"""topic 名稱中任務描述的字數上限；前綴為 `#編號-專案 · `。"""

# ToolCall kind → Action；未知 kind 視為 WRITE。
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

# 這些 kind 不寫進進度內文；只有未知 kind（fallback WRITE）才印出。
_SILENT_KINDS = {"read", "search", "fetch", "think", "execute", "edit", "delete", "move"}


class Executor:
    def __init__(
        self,
        *,
        store: Store,
        chat: ChatAdapter,
        backends: dict[str, AgentBackend],
        group_id: str,
        self_repo: Path,
        bypass_default: bool = False,
    ) -> None:
        self._store = store
        self._chat = chat
        self._backends = backends
        self._group_id = group_id
        self._self_repo = self_repo.resolve()
        self._cancelled: set[int] = set()
        self._bypass = bypass_default

    @property
    def bypass(self) -> bool:
        return self._bypass

    def set_bypass(self, value: bool) -> None:
        """切換全域 bypass 旗標；只存記憶體，process 重開即消失。"""
        self._bypass = value

    async def run_forever(self) -> None:
        while True:
            run = self._store.claim_next_pending()
            if run is None:
                await asyncio.sleep(POLL_INTERVAL)
                continue
            try:
                await self._execute(run)
            except Exception as exc:  # noqa: BLE001
                log.exception("run #%s 未預期地失敗", run.id)
                self._store.finish_run(run.id, status="failed", error=repr(exc))
                with contextlib.suppress(Exception):
                    await self._chat.send(
                        run.origin_chat_id,
                        f"#{run.id} 執行時發生未預期的錯誤：{exc!r}",
                        thread_id=run.message_thread_id,
                    )

    # ------------------------------------------------------------------

    async def _execute(self, run: Run) -> None:
        project = self._store.get_project(run.project_id) if run.project_id else None
        task = str(run.payload.get("task", "")).strip()
        if not task:
            self._store.finish_run(run.id, status="failed", error="run 沒有 task 內容")
            return

        agent_name = run.agent or next(iter(self._backends))
        backend = self._backends.get(agent_name)
        if backend is None:
            self._store.finish_run(
                run.id, status="failed", error=f"找不到 agent {agent_name!r}"
            )
            return

        # 有 message_thread_id 則沿用，否則開新 topic。
        thread_id = run.message_thread_id or await self._chat.open_thread(
            self._group_id,
            _topic_title(run.id, project.name if project else None, task),
        )
        status_id = await self._chat.send(
            self._group_id,
            f"已交給 {agent_name} · "
            f"#{self._store.first_run_id_in_thread(thread_id) or run.id}\n"
            f"{task[:200]}",
            thread_id=thread_id,
        )
        self._store.attach_thread(
            run.id, message_thread_id=thread_id, status_message_id=status_id
        )
        # 對外顯示的編號是 topic 第一筆 run；attach 後新 topic 的最小值就是自己。
        display_id = self._store.first_run_id_in_thread(thread_id) or run.id

        is_self = self._is_self(project)
        # runs 僅來自 chat 派工；interactive=False 時沿用較嚴的 permission 路徑。
        trigger = Trigger.CHAT if run.interactive else Trigger.SCHEDULE
        log.info(
            "run #%s 開始：agent=%s 專案=%s(%s) 觸發=%s",
            run.id,
            agent_name,
            project.name if project else "無",
            "可寫" if project and project.writable else "唯讀",
            trigger.value,
        )
        audit: list[str] = []
        transcript: list[str] = []
        last_edit = 0.0
        last_tool = ""
        reads = 0

        async def on_event(event: AgentEvent) -> None:
            nonlocal last_edit, last_tool, reads
            if isinstance(event, TextChunk):
                transcript.append(event.text)
            elif isinstance(event, ToolEvent):
                action = _ACTION_BY_KIND.get(event.kind.lower(), Action.WRITE)
                log.debug("tool kind=%r title=%r → %s", event.kind, event.title, action)
                if action is Action.READ:
                    # READ 不寫進進度內文，只累計次數。
                    reads += 1
                elif event.kind.lower() in _SILENT_KINDS:
                    pass
                else:
                    label = event.command or event.title
                    # 同一工具開始/結束各送一次，標題相同則只記一次。
                    if label and label != last_tool:
                        last_tool = label
                        transcript.append(f"\n· {label}\n")
            now = time.monotonic()
            if now - last_edit < STATUS_EDIT_INTERVAL:
                return
            last_edit = now
            with contextlib.suppress(Exception):
                await self._chat.edit(
                    self._group_id,
                    status_id,
                    _fit(
                        f"{_header(display_id, agent_name, reads, bypass=self._bypass)}"
                        f"\n\n{''.join(transcript)}",
                        3500,
                    ),
                )

        async def on_permission(ask: PermissionAsk) -> bool:
            action = _ACTION_BY_KIND.get(ask.kind.lower(), Action.WRITE)
            base_ctx = dict(
                action=action,
                trigger=trigger,
                writable=bool(project and project.writable),
                is_self=is_self,
                in_scope=project is not None,
            )
            decision = decide(Context(**base_ctx, bypass=self._bypass))
            detail = ask.command or ask.title or ask.kind
            log.info(
                "run #%s 權限：%s %s → %s",
                run.id, action.value, detail[:120], decision.value,
            )
            if decision is Decision.ALLOW:
                # bypass 蓋掉的原本是 ASK：跟真的 ALLOW（writable/read）分開標記。
                was_ask = self._bypass and decide(Context(**base_ctx, bypass=False)) is Decision.ASK
                audit.append(f"[{'Bypass 允許' if was_ask else '允許'}] {detail}")
                return True
            if decision is Decision.DENY:
                audit.append(f"[拒絕] {detail}")
                return False

            # ASK 僅來自 CHAT 觸發；排程觸發不會落到這裡。
            chosen = await self._chat.ask(
                self._group_id,
                f"#{display_id} 要執行：\n```\n{detail}\n```\n允許嗎？",
                [Choice(id="allow", label="允許"), Choice(id="deny", label="拒絕")],
                thread_id=thread_id,
            )
            allowed = chosen == "allow"
            audit.append(f"[{'你允許' if allowed else '你拒絕' if chosen else '逾時拒絕'}] {detail}")
            return allowed

        mode = SessionMode.PLAN if run.action_type == "investigate" else SessionMode.ASK
        cwd = project.path if project else str(self._self_repo)
        if run.resume_session_id:
            log.info("run #%s 接回 session %s", run.id, run.resume_session_id)
            session = await backend.resume_session(
                run.resume_session_id,
                cwd=cwd,
                mode=mode,
                on_event=on_event,
                on_permission=on_permission,
            )
        else:
            session = await backend.open_session(
                cwd=cwd,
                mode=mode,
                on_event=on_event,
                on_permission=on_permission,
            )
        self._store.set_session(run.id, session.session_id)

        try:
            result: Finished = await session.prompt(task)
            status = "ok" if result.stop_reason in ("end_turn", "completed") else "failed"
        except asyncio.TimeoutError:
            await session.cancel()
            result = Finished(stop_reason="timeout")
            status = "failed"
        finally:
            await session.close()

        body = "".join(transcript).strip() or "（agent 沒有輸出文字）"
        report = _compose_report(display_id, status, body, audit)
        log.info(
            "run #%s 結束：%s stop_reason=%s tokens=%s",
            run.id, status, result.stop_reason, result.total_tokens,
        )

        self._store.finish_run(
            run.id,
            status=status,
            output=report,
            total_tokens=result.total_tokens,
        )

        # D8：完成時送新訊息（有通知），不編輯進度訊息。
        await self._chat.send(
            self._group_id,
            _fit(report, self._chat.max_message_length),
            thread_id=thread_id,
            reply_to_message_id=status_id,
        )
        # 不自動 close_thread。

    # ------------------------------------------------------------------

    def _is_self(self, project: Project | None) -> bool:
        """以路徑比對 self_repo；不依賴 projects 表欄位。"""
        if project is None:
            return False
        try:
            return Path(project.path).resolve() == self._self_repo
        except OSError:
            return False


def _topic_title(run_id: int, project_name: str | None, task: str) -> str:
    """topic 名稱：`#編號-專案 · 任務`；任務取第一行且截斷。"""
    prefix = f"#{run_id}-{project_name}" if project_name else f"#{run_id}"
    lines = [line for line in task.strip().splitlines() if line.strip()]
    head = lines[0].strip() if lines else ""
    if len(head) > TOPIC_TASK_CHARS:
        head = head[: TOPIC_TASK_CHARS - 1] + "…"
    return f"{prefix} · {head}" if head else prefix


def _header(run_id: int, agent_name: str, reads: int, bypass: bool = False) -> str:
    """進度訊息標題列；reads > 0 時附讀取次數，bypass 開啟時加警告前綴。"""
    header = f"#{run_id} · {agent_name} 執行中"
    if reads:
        header = f"{header}（讀取 {reads} 次）"
    return f"⚠️ Bypass · {header}" if bypass else header


def _compose_report(run_id: int, status: str, body: str, audit: list[str]) -> str:
    mark = {"ok": "完成", "failed": "失敗"}.get(status, status)
    parts = [f"#{run_id} {mark}", "", body]
    if audit:
        parts += ["", "— 執行過的動作 —", *audit]
    return "\n".join(parts)


def _fit(text: str, limit: int) -> str:
    """截到平台上限內；完整內容在 runs.output。"""
    if len(text) <= limit:
        return text
    return text[: limit - 40] + "\n…（截斷，完整內容見 run 紀錄）"
