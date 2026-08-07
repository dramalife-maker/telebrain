"""第二個觸發源：時間。

排程觸發不建立 runs，直接送通知或開一輪全新 agent session。

約束：
  1. 先推進 next_run / status 再執行動作
  2. 遲到超過 max_lateness_minutes 則跳過
  3. agent 觸發固定 bypass=True，且不接續 session
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import sqlite3
from datetime import UTC, datetime, timedelta
from pathlib import Path

from .agents.base import (
    AgentBackend,
    AgentEvent,
    Finished,
    McpServerRef,
    PermissionAsk,
    SessionMode,
    TextChunk,
)
from .chat.base import ChatAdapter
from .config import AgentConfig, SchedulerConfig
from .db.store import Store
from .mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles
from .permissions import Action, Context, Decision, Trigger, decide
from .schedules import SQLITE_FORMAT, BadSchedule, next_after, parse_sqlite

log = logging.getLogger(__name__)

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


def _telebrain_mcp_titles() -> frozenset[str]:
    titles: set[str] = set()
    for name in TOOL_NAMES:
        titles.update(permission_titles(MCP_SERVER_NAME, name))
    return frozenset(titles)


_TELEBRAIN_MCP_TITLES = _telebrain_mcp_titles()


class Scheduler:
    def __init__(
        self,
        *,
        store: Store,
        chat: ChatAdapter,
        config: SchedulerConfig,
        mcp: McpServerRef,
        backends: dict[str, AgentBackend] | None = None,
        agents: dict[str, AgentConfig] | None = None,
        self_repo: Path | None = None,
    ) -> None:
        self._store = store
        self._chat = chat
        self._config = config
        self._mcp = mcp
        self._backends = backends or {}
        self._agents = agents or {}
        self._self_repo = self_repo.resolve() if self_repo else Path.cwd()

    async def run_forever(self) -> None:
        while True:
            try:
                await self.tick()
            except Exception as exc:  # noqa: BLE001
                log.exception("排程器這一輪失敗")
                self._store.add_audit_log(f"[排程器錯誤] {exc!r}")
            await asyncio.sleep(self._config.poll_interval_seconds)

    async def tick(self, now: datetime | None = None) -> None:
        now = now or datetime.now(UTC)
        for row in self._store.due_schedules(now.strftime(SQLITE_FORMAT)):
            try:
                await self._fire(row, now)
            except Exception as exc:  # noqa: BLE001
                await self._report_failure(row, exc)
                # once 已在 _advance 轉 done；recurring 維持 active。
                # 外層例外也不得中斷其餘排程。

    # ------------------------------------------------------------------

    async def _fire(self, row: sqlite3.Row, now: datetime) -> None:
        due_at = row["next_run"]
        label = _label(row)
        log.info("排程 #%s 觸發：%s 原定 %s UTC", row["id"], row["kind"], due_at)

        if not self._advance(row, now):
            return

        late = now - parse_sqlite(due_at)
        if late > timedelta(minutes=self._config.max_lateness_minutes):
            await self._report(
                row,
                f"排程 #{row['id']}（{label}）錯過了：原定 {due_at} UTC，"
                f"晚了 {_human(late)}，這次跳過。下次照常。",
            )
            return

        try:
            if row["kind"] == "static":
                await self._report(row, row["prompt"])
                return
            await self._run_agent(row)
        except Exception as exc:  # noqa: BLE001
            await self._report_failure(row, exc)

    def _advance(self, row: sqlite3.Row, now: datetime) -> bool:
        """寫入下一次時間或轉 done。回 False 代表規格壞掉已取消。"""
        schedule_id = int(row["id"])
        is_recurring = bool(row["is_recurring"])

        if not is_recurring:
            self._store.cancel_schedule(schedule_id)
            return True

        try:
            nxt = next_after(
                True, row["cron"], self._config.timezone, now
            )
        except BadSchedule as exc:
            log.warning("排程 #%s 規格壞掉，取消：%s", schedule_id, exc)
            self._store.cancel_schedule(schedule_id)
            self._store.add_audit_log(f"[排程 #{schedule_id} 已取消] {exc}")
            return False

        self._store.set_next_run(schedule_id, nxt)
        return True

    async def _run_agent(self, row: sqlite3.Row) -> None:
        agent_type = row["agent_type"]
        if not agent_type or agent_type not in self._backends:
            raise RuntimeError(f"找不到 agent catalog 項目 {agent_type!r}")

        catalog = self._agents.get(agent_type)
        backend = self._backends[agent_type]
        model = row["agent_model"] or (catalog.model if catalog else None)
        effort = catalog.effort if catalog else None

        project = None
        if row["project_id"] is not None:
            project = self._store.get_project(int(row["project_id"]))
            if project is None:
                raise RuntimeError(
                    f"排程 #{row['id']} 指向的專案不見了或被停用了"
                )

        cwd = project.path if project else str(self._self_repo)
        writable = bool(project and project.writable)
        is_self = bool(
            project
            and Path(project.path).resolve() == self._self_repo
        )
        transcript: list[str] = []

        async def on_event(event: AgentEvent) -> None:
            if isinstance(event, TextChunk):
                transcript.append(event.text)

        async def on_permission(ask: PermissionAsk) -> bool:
            # hybrid：telebrain MCP（注入白名單）+ user-scope MCP（kind=other）
            # 一律放行；檔案／shell 仍走 decide（排程固定 bypass）。
            if ask.title in _TELEBRAIN_MCP_TITLES or ask.kind == "other":
                log.info("排程 MCP 放行：%s", ask.title)
                return True
            action = _ACTION_BY_KIND.get(ask.kind.lower(), Action.WRITE)
            decision = decide(
                Context(
                    action=action,
                    trigger=Trigger.SCHEDULE,
                    writable=writable,
                    is_self=is_self,
                    in_scope=project is not None or not is_self,
                    bypass=True,
                )
            )
            return decision is Decision.ALLOW

        session = await backend.open_session(
            cwd=cwd,
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            model=model,
            effort=effort,
            mcp_servers=[self._mcp],
        )
        try:
            result: Finished = await session.prompt(row["prompt"])
        finally:
            await session.close()

        body = "".join(transcript).strip() or "（agent 沒有輸出文字）"
        status = "ok" if result.stop_reason in ("end_turn", "completed") else "failed"
        await self._report(
            row,
            f"⏰ 排程 #{row['id']}（{_label(row)}）{status}\n{body}",
        )

    async def _report_failure(self, row: sqlite3.Row, exc: BaseException) -> None:
        log.exception("排程 #%s 執行失敗", row["id"])
        await self._report(
            row,
            f"排程 #{row['id']}（{_label(row)}）觸發失敗：{exc!r}",
        )

    async def _report(self, row: sqlite3.Row, text: str) -> None:
        with contextlib.suppress(Exception):
            await self._chat.send(
                row["chat_id"],
                text,
                thread_id=row["message_thread_id"],
            )


def _label(row: sqlite3.Row) -> str:
    return row["title"] or f"#{row['id']}"


def _human(delta: timedelta) -> str:
    minutes = int(delta.total_seconds() // 60)
    if minutes < 60:
        return f"{minutes} 分鐘"
    hours, minutes = divmod(minutes, 60)
    if hours < 24:
        return f"{hours} 小時 {minutes} 分鐘"
    return f"{hours // 24} 天 {hours % 24} 小時"
