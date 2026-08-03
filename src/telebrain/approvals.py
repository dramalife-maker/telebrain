"""大腦提議註冊專案，使用者在聊天軟體上確認。

大腦僅能 project_propose；寫入只發生於此，且一律唯讀。writable 僅能經指令切換。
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
        """處理一筆提議。回傳是否有處理到。

        詢問前不改 status；中斷後仍為 pending，重啟後再問。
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
            f"{result}\n\n要讓 agent 在這裡改檔或跑指令，自己打：\n"
            f"/project writable {row['name']} on",
        )
        return True


def _question(row: sqlite3.Row) -> str:
    """確認文案：路徑與權限置頂。"""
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
