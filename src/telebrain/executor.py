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
"""狀態訊息的最小更新間隔，避免撞 Telegram rate limit。"""

TOPIC_TASK_CHARS = 10
"""topic 名稱裡任務描述的字數上限。前面還會加上 `#編號-專案 · `。"""

# ToolCall 的 kind → 動作分類。認不得的一律當 WRITE。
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


class Executor:
    def __init__(
        self,
        *,
        store: Store,
        chat: ChatAdapter,
        backends: dict[str, AgentBackend],
        group_id: str,
        self_repo: Path,
    ) -> None:
        self._store = store
        self._chat = chat
        self._backends = backends
        self._group_id = group_id
        self._self_repo = self_repo.resolve()
        self._cancelled: set[int] = set()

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

        # 接續的 run 帶著既有的 topic，不再開新的。
        thread_id = run.message_thread_id or await self._chat.open_thread(
            self._group_id,
            _topic_title(run.id, project.name if project else None, task),
        )
        status_id = await self._chat.send(
            self._group_id,
            f"已交給 {agent_name} · #{run.id}\n{task[:200]}",
            thread_id=thread_id,
        )
        self._store.attach_thread(
            run.id, message_thread_id=thread_id, status_message_id=status_id
        )

        is_self = self._is_self(project)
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
                    # 讀檔、搜尋對使用者沒有資訊量，只留個數字證明它在動。
                    reads += 1
                else:
                    label = event.command or event.title
                    # 每個工具會送兩次（開始、結束），標題相同。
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
                    _fit(f"{_header(run.id, agent_name, reads)}\n\n{''.join(transcript)}", 3500),
                )

        async def on_permission(ask: PermissionAsk) -> bool:
            action = _ACTION_BY_KIND.get(ask.kind.lower(), Action.WRITE)
            decision = decide(
                Context(
                    action=action,
                    trigger=trigger,
                    writable=bool(project and project.writable),
                    is_self=is_self,
                    in_scope=project is not None,
                )
            )
            detail = ask.command or ask.title or ask.kind
            log.info(
                "run #%s 權限：%s %s → %s",
                run.id, action.value, detail[:120], decision.value,
            )
            if decision is Decision.ALLOW:
                audit.append(f"[允許] {detail}")
                return True
            if decision is Decision.DENY:
                audit.append(f"[拒絕] {detail}")
                return False

            # decide() 保證排程觸發不會走到這裡。
            chosen = await self._chat.ask(
                self._group_id,
                f"#{run.id} 要執行：\n```\n{detail}\n```\n允許嗎？",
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
        report = _compose_report(run.id, status, body, audit)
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

        # 完成時發新訊息而不是編輯，才會有通知並落在對話底部（D8）。
        await self._chat.send(
            self._group_id,
            _fit(report, self._chat.max_message_length),
            thread_id=thread_id,
            reply_to_message_id=status_id,
        )
        # 不主動關 topic：使用者可能想在裡面接著問。要不要關由他決定。

    # ------------------------------------------------------------------

    def _is_self(self, project: Project | None) -> bool:
        """比對路徑而不是查 projects 表——表裡的設定是可以被改的。"""
        if project is None:
            return False
        try:
            return Path(project.path).resolve() == self._self_repo
        except OSError:
            return False


def _topic_title(run_id: int, project_name: str | None, task: str) -> str:
    """topic 名稱：`#編號-專案 · 任務`。

    只取任務的第一行——多行的話換行會跑進標題裡。
    """
    prefix = f"#{run_id}-{project_name}" if project_name else f"#{run_id}"
    lines = [line for line in task.strip().splitlines() if line.strip()]
    head = lines[0].strip() if lines else ""
    if len(head) > TOPIC_TASK_CHARS:
        head = head[: TOPIC_TASK_CHARS - 1] + "…"
    return f"{prefix} · {head}" if head else prefix


def _header(run_id: int, agent_name: str, reads: int) -> str:
    """讀取次數放在標題列。全部濾掉的話，只讀不寫的任務會看起來像卡住了。"""
    header = f"#{run_id} · {agent_name} 執行中"
    return f"{header}（讀取 {reads} 次）" if reads else header


def _compose_report(run_id: int, status: str, body: str, audit: list[str]) -> str:
    mark = {"ok": "完成", "failed": "失敗"}.get(status, status)
    parts = [f"#{run_id} {mark}", "", body]
    if audit:
        parts += ["", "— 執行過的動作 —", *audit]
    return "\n".join(parts)


def _fit(text: str, limit: int) -> str:
    """截到平台上限內。完整內容留在 runs.output。D18 定案後改這裡換成摘要。"""
    if len(text) <= limit:
        return text
    return text[: limit - 40] + "\n…（截斷，完整內容見 run 紀錄）"
