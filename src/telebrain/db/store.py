"""telebrain 這一側的 SQLite 存取：runs / audit_log，外加 schedules.next_run。

使用者資料（todos / schedules / projects）由 MCP server 那一側寫，見 userdata.py。
兩個行程同時寫，所以 schema 裡的 WAL + busy_timeout 是必要的。

方法都是同步的。單使用者、每次操作在毫秒以下。
"""

from __future__ import annotations

import contextlib
import json
import sqlite3
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Iterable

SCHEMA_PATH = Path(__file__).with_name("schema.sql")


@dataclass(frozen=True, slots=True)
class Project:
    id: int
    name: str
    path: str
    writable: bool
    description: str


@dataclass(frozen=True, slots=True)
class Run:
    id: int
    source: str
    project_id: int | None
    origin_chat_id: str
    message_thread_id: str | None
    status_message_id: str | None
    interactive: bool
    action_type: str
    status: str
    agent: str | None
    acp_session_id: str | None
    """這筆 run 實際用的 session。接續對話要接回它。"""

    resume_session_id: str | None
    """這筆 run 是接回哪一條 session 開始的。"""

    payload: dict[str, Any]


class Store:
    def __init__(self, path: str | Path) -> None:
        self._path = Path(path)
        self._con = sqlite3.connect(self._path, isolation_level=None)
        self._con.row_factory = sqlite3.Row
        self._con.executescript(SCHEMA_PATH.read_text(encoding="utf-8"))

    def close(self) -> None:
        self._con.close()

    # ---- projects ----

    def get_project(self, project_id: int) -> Project | None:
        row = self._con.execute(
            "SELECT id, name, path, writable, description FROM projects"
            " WHERE id = ? AND enabled = 1",
            (project_id,),
        ).fetchone()
        return _project(row) if row else None

    def find_project(self, name: str) -> Project | None:
        row = self._con.execute(
            "SELECT id, name, path, writable, description FROM projects"
            " WHERE enabled = 1 AND lower(name) = lower(?)",
            (name,),
        ).fetchone()
        return _project(row) if row else None

    # ---- runs ----

    def create_run(
        self,
        *,
        source: str,
        origin_chat_id: str,
        action_type: str,
        payload: dict[str, Any],
        project_id: int | None = None,
        schedule_id: int | None = None,
        agent: str | None = None,
        interactive: bool = True,
        message_thread_id: str | None = None,
        resume_session_id: str | None = None,
    ) -> int:
        cur = self._con.execute(
            "INSERT INTO runs (source, schedule_id, project_id, origin_chat_id,"
            " interactive, action_type, agent, status, payload,"
            " message_thread_id, resume_session_id)"
            " VALUES (?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?)",
            (
                source,
                schedule_id,
                project_id,
                origin_chat_id,
                int(interactive),
                action_type,
                agent,
                json.dumps(payload, ensure_ascii=False),
                message_thread_id,
                resume_session_id,
            ),
        )
        return int(cur.lastrowid)

    def claim_next_pending(self) -> Run | None:
        """原子地將最舊 pending 標成 running 並取出。"""
        row = self._con.execute(
            "UPDATE runs SET status = 'running', started_at = datetime('now')"
            " WHERE id = (SELECT id FROM runs WHERE status = 'pending'"
            "             ORDER BY id LIMIT 1)"
            " RETURNING *"
        ).fetchone()
        return _run(row) if row else None

    def attach_thread(
        self, run_id: int, *, message_thread_id: str, status_message_id: str
    ) -> None:
        self._con.execute(
            "UPDATE runs SET message_thread_id = ?, status_message_id = ? WHERE id = ?",
            (message_thread_id, status_message_id, run_id),
        )

    def active_run_in_thread(self, thread_id: str) -> int | None:
        """這個 topic 是不是某筆還在跑的 run 的工作區。"""
        row = self._con.execute(
            "SELECT id FROM runs WHERE message_thread_id = ?"
            " AND status IN ('pending', 'running', 'waiting_input')"
            " ORDER BY id DESC LIMIT 1",
            (thread_id,),
        ).fetchone()
        return int(row["id"]) if row else None

    def latest_run_in_thread(self, thread_id: str) -> Run | None:
        """這個 topic 最後一筆 run，不論狀態。接續對話要接回它的 session。"""
        row = self._con.execute(
            "SELECT * FROM runs WHERE message_thread_id = ? ORDER BY id DESC LIMIT 1",
            (thread_id,),
        ).fetchone()
        return _run(row) if row else None

    def first_run_id_in_thread(self, thread_id: str) -> int | None:
        """這個 topic 第一筆 run 的編號，也就是對外顯示用的編號。"""
        row = self._con.execute(
            "SELECT min(id) AS first_id FROM runs WHERE message_thread_id = ?",
            (thread_id,),
        ).fetchone()
        return int(row["first_id"]) if row and row["first_id"] is not None else None

    def set_session(self, run_id: int, session_id: str) -> None:
        self._con.execute(
            "UPDATE runs SET acp_session_id = ? WHERE id = ?", (session_id, run_id)
        )

    def finish_run(
        self,
        run_id: int,
        *,
        status: str,
        output: str | None = None,
        error: str | None = None,
        total_tokens: int | None = None,
    ) -> None:
        self._con.execute(
            "UPDATE runs SET status = ?, output = ?, error = ?, total_tokens = ?,"
            " finished_at = datetime('now') WHERE id = ?",
            (status, output, error, total_tokens, run_id),
        )

    def reset_interrupted(self) -> list[int]:
        """啟動時：將未完成 run（running / pending / waiting_input）標成 interrupted。"""
        rows = self._con.execute(
            "UPDATE runs SET status = 'interrupted', finished_at = datetime('now'),"
            " error = 'telebrain 重啟時中斷'"
            " WHERE status IN ('running', 'pending', 'waiting_input')"
            " RETURNING id"
        ).fetchall()
        return [int(r["id"]) for r in rows]

    # ---- audit_log ----

    def add_audit_log(self, content: str) -> None:
        self._con.execute(
            "INSERT INTO audit_log (content) VALUES (?)",
            (content,),
        )

    def recent_audit_log(self, limit: int = 40) -> list[sqlite3.Row]:
        rows = self._con.execute(
            "SELECT content FROM audit_log ORDER BY id DESC LIMIT ?",
            (limit,),
        ).fetchall()
        return list(reversed(rows))

    # ---- schedules ----

    def due_schedules(self, now_iso: str) -> Iterable[sqlite3.Row]:
        return self._con.execute(
            "SELECT * FROM schedules WHERE status = 'active' AND next_run IS NOT NULL"
            " AND next_run <= ?",
            (now_iso,),
        ).fetchall()

    def set_next_run(self, schedule_id: int, next_run: str | None) -> None:
        self._con.execute(
            "UPDATE schedules SET next_run = ? WHERE id = ?",
            (next_run, schedule_id),
        )

    def cancel_schedule(self, schedule_id: int) -> None:
        """將排程標為 done（終態）。"""
        self._con.execute(
            "UPDATE schedules SET status = 'done' WHERE id = ?",
            (schedule_id,),
        )


def _project(row: sqlite3.Row) -> Project:
    return Project(
        id=int(row["id"]),
        name=row["name"],
        path=row["path"],
        writable=bool(row["writable"]),
        description=row["description"],
    )


def _run(row: sqlite3.Row) -> Run:
    payload: dict[str, Any] = {}
    if raw := row["payload"]:
        with contextlib.suppress(ValueError, TypeError):
            payload = json.loads(raw)
    return Run(
        id=int(row["id"]),
        source=row["source"],
        project_id=row["project_id"],
        origin_chat_id=row["origin_chat_id"],
        message_thread_id=row["message_thread_id"],
        status_message_id=row["status_message_id"],
        interactive=bool(row["interactive"]),
        action_type=row["action_type"],
        status=row["status"],
        agent=row["agent"],
        acp_session_id=row["acp_session_id"],
        resume_session_id=row["resume_session_id"],
        payload=payload,
    )
