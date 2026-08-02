"""大腦提議註冊專案，使用者在聊天軟體上確認。

大腦只能提議（MCP 的 project_propose），實際寫入永遠發生在這裡，而且只寫唯讀專案。
放開 writable 仍然只能從指令列做——那條路完全不經過模型。
"""

from __future__ import annotations

import asyncio
import contextlib
import logging
import sqlite3

from . import projects
from .chat.base import ChatAdapter, Choice
from .db.store import Store

log = logging.getLogger(__name__)

POLL_INTERVAL = 5.0
ASK_TIMEOUT = 3600.0


class Approvals:
    def __init__(
        self,
        *,
        con: sqlite3.Connection,
        store: Store,
        chat: ChatAdapter,
        group_id: str,
    ) -> None:
        self._con = con
        self._store = store
        self._chat = chat
        self._group_id = group_id

    async def run_forever(self) -> None:
        while True:
            try:
                handled = await self.tick()
            except Exception:  # noqa: BLE001
                log.exception("處理專案提議時失敗")
                handled = False
            if not handled:
                await asyncio.sleep(POLL_INTERVAL)

    async def tick(self) -> bool:
        """處理一筆提議。回傳有沒有處理到東西。

        刻意不預先標記狀態：詢問中途 telebrain 掛掉的話，提議留在 pending，
        重開之後會再問一次。重問比默默消失好。
        """
        row = projects.next_proposal(self._con)
        if row is None:
            return False

        proposal_id = int(row["id"])
        log.info("詢問是否註冊專案 %s → %s", row["name"], row["path"])

        chosen = await self._chat.ask(
            self._group_id,
            _question(row),
            [Choice(id="allow", label="允許"), Choice(id="deny", label="拒絕")],
            timeout_seconds=ASK_TIMEOUT,
        )

        if chosen != "allow":
            status = "rejected" if chosen else "expired"
            projects.decide_proposal(self._con, proposal_id, status)
            log.info("提議 #%s %s", proposal_id, status)
            with contextlib.suppress(Exception):
                await self._chat.send(
                    self._group_id,
                    f"沒有註冊 {row['name']}（{'你拒絕了' if chosen else '逾時'}）。",
                )
            return True

        try:
            result = projects.add(
                self._con,
                name=row["name"],
                path=row["path"],
                writable=False,
                description=row["description"],
            )
        except projects.ProjectError as exc:
            projects.decide_proposal(self._con, proposal_id, "rejected")
            log.warning("提議 #%s 無法套用：%s", proposal_id, exc)
            await self._chat.send(self._group_id, f"註冊失敗：{exc}")
            return True

        projects.decide_proposal(self._con, proposal_id, "approved")
        log.info("提議 #%s 已註冊", proposal_id)
        await self._chat.send(
            self._group_id,
            f"{result}\n\n要讓 agent 在這裡改檔或跑指令，"
            f"得自己在指令列執行：\n"
            f"telebrain project writable {row['name']} on",
        )
        return True


def _question(row: sqlite3.Row) -> str:
    """路徑跟權限要放在最顯眼的地方——那是使用者真正在同意的東西。"""
    lines = [
        "大腦想註冊一個新專案：",
        "",
        f"名稱：{row['name']}",
        f"路徑：{row['path']}",
        "權限：唯讀",
        "",
        f"它給的理由：{row['reason']}",
        "",
        "允許之後 agent 就讀得到這個目錄底下的所有檔案。",
    ]
    if row["description"]:
        lines.insert(4, f"說明：{row['description']}")
    return "\n".join(lines)
