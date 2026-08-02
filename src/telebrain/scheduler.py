"""第二個觸發源：時間。

不執行工作，只送通知或往 runs 放一筆 pending 讓 executor 撿。
排程觸發的 run 一律 interactive=0。

兩個取捨都選「少做」：
  1. 先推進 next_run_at 再執行動作
  2. 遲到超過 max_lateness_minutes 就跳過
"""

from __future__ import annotations

import asyncio
import contextlib
import json
import logging
import sqlite3
from datetime import UTC, datetime, timedelta
from typing import Any

from .chat.base import ChatAdapter
from .config import SchedulerConfig
from .db.store import Store
from .schedules import SQLITE_FORMAT, BadSchedule, next_after, parse_sqlite

log = logging.getLogger(__name__)


class Scheduler:
    def __init__(
        self,
        *,
        store: Store,
        chat: ChatAdapter,
        group_id: str,
        config: SchedulerConfig,
    ) -> None:
        self._store = store
        self._chat = chat
        self._group_id = group_id
        self._config = config

    async def run_forever(self) -> None:
        while True:
            try:
                await self.tick()
            except Exception as exc:  # noqa: BLE001
                log.exception("排程器這一輪失敗")
                self._store.add_message(
                    thread_id=None, role="tool", content=f"[排程器錯誤] {exc!r}"
                )
            await asyncio.sleep(self._config.poll_interval_seconds)

    async def tick(self, now: datetime | None = None) -> None:
        now = now or datetime.now(UTC)
        for row in self._store.due_schedules(now.strftime(SQLITE_FORMAT)):
            try:
                await self._fire(row, now)
            except Exception as exc:  # noqa: BLE001
                await self._report(f"排程 #{row['id']} 觸發失敗：{exc!r}")

    # ------------------------------------------------------------------

    async def _fire(self, row: sqlite3.Row, now: datetime) -> None:
        due_at = row["next_run_at"]
        log.info(
            "排程 #%s 觸發：%s 原定 %s UTC", row["id"], row["action_type"], due_at
        )

        if not self._advance(row, now):
            return

        late = now - parse_sqlite(due_at)
        if late > timedelta(minutes=self._config.max_lateness_minutes):
            await self._report(
                f"排程 #{row['id']} 錯過了：原定 {due_at} UTC，"
                f"晚了 {_human(late)}，這次跳過。下次照常。"
            )
            return

        payload = _payload(row)
        if row["action_type"] == "notify":
            await self._report(f"⏰ 排程 #{row['id']}\n{payload.get('text', '')}")
            return

        await self._dispatch(row, payload)

    def _advance(self, row: sqlite3.Row, now: datetime) -> bool:
        """寫入下一次時間。回 False 代表這筆排程已經結束或壞掉。"""
        schedule_id = int(row["id"])

        if row["trigger_type"] == "once":
            self._store.disable_schedule(schedule_id)
            return True

        try:
            nxt = next_after(
                row["trigger_type"], row["trigger_spec"], row["timezone"], now
            )
        except BadSchedule as exc:
            log.warning("排程 #%s 規格壞掉，停用：%s", schedule_id, exc)
            self._store.disable_schedule(schedule_id)
            self._store.add_message(
                thread_id=None,
                role="tool",
                content=f"[排程 #{schedule_id} 已停用] {exc}",
            )
            return False

        self._store.set_next_run(schedule_id, nxt)
        return True

    async def _dispatch(self, row: sqlite3.Row, payload: dict[str, Any]) -> None:
        project_id = payload.get("project_id")
        project = self._store.get_project(project_id) if project_id else None
        if project is None:
            self._store.disable_schedule(int(row["id"]))
            await self._report(
                f"排程 #{row['id']} 已停用：它指向的專案不見了或被停用了。"
            )
            return

        run_id = self._store.create_run(
            source="schedule",
            schedule_id=int(row["id"]),
            project_id=project.id,
            origin_chat_id=self._group_id,
            action_type="agent",
            agent=payload.get("agent"),
            payload={"task": payload.get("task", "")},
            interactive=False,
        )
        await self._report(
            f"⏰ 排程 #{row['id']} 觸發 → run #{run_id}（{project.name}）"
        )

    async def _report(self, text: str) -> None:
        self._store.add_message(thread_id=None, role="assistant", content=text)
        with contextlib.suppress(Exception):
            await self._chat.send(self._group_id, text)


def _payload(row: sqlite3.Row) -> dict[str, Any]:
    with contextlib.suppress(ValueError, TypeError):
        loaded = json.loads(row["action_payload"] or "{}")
        if isinstance(loaded, dict):
            return loaded
    return {}


def _human(delta: timedelta) -> str:
    minutes = int(delta.total_seconds() // 60)
    if minutes < 60:
        return f"{minutes} 分鐘"
    hours, minutes = divmod(minutes, 60)
    if hours < 24:
        return f"{hours} 小時 {minutes} 分鐘"
    return f"{hours // 24} 天 {hours % 24} 小時"
