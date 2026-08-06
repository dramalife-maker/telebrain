"""telebrain 這一側的 SQLite 存取：sessions / audit_log，外加 schedules.next_run。

使用者資料（todos / schedules / projects）由 MCP server 那一側寫，見 userdata.py。
兩個行程同時寫，所以 schema 裡的 WAL + busy_timeout 是必要的。

方法都是同步的。單使用者、每次操作在毫秒以下。
"""

from __future__ import annotations

import sqlite3
from dataclasses import dataclass
from pathlib import Path
from typing import Iterable

SCHEMA_PATH = Path(__file__).with_name("schema.sql")


def apply_schema(con: sqlite3.Connection) -> None:
    """套用 schema.sql，並對既有庫補上可空的 system_prompt 欄位。"""
    con.executescript(SCHEMA_PATH.read_text(encoding="utf-8"))
    _ensure_column(con, "projects", "system_prompt", "TEXT")
    _ensure_column(con, "sessions", "system_prompt", "TEXT")


def _ensure_column(
    con: sqlite3.Connection, table: str, column: str, decl: str
) -> None:
    cols = {row[1] for row in con.execute(f"PRAGMA table_info({table})")}
    if column not in cols:
        con.execute(f"ALTER TABLE {table} ADD COLUMN {column} {decl}")


@dataclass(frozen=True, slots=True)
class Project:
    id: int
    name: str
    path: str
    writable: bool
    description: str
    system_prompt: str | None = None


@dataclass(frozen=True, slots=True)
class SessionRecord:
    """sessions 表一筆紀錄。"""

    chat_id: str
    thread_id: str | None
    acp_session_id: str
    agent: str
    project_id: int | None
    system_prompt: str | None = None


class Store:
    def __init__(self, path: str | Path) -> None:
        self._path = Path(path)
        self._con = sqlite3.connect(self._path, isolation_level=None)
        self._con.row_factory = sqlite3.Row
        apply_schema(self._con)

    def close(self) -> None:
        self._con.close()

    # ---- projects ----

    def get_project(self, project_id: int) -> Project | None:
        row = self._con.execute(
            "SELECT id, name, path, writable, description, system_prompt"
            " FROM projects WHERE id = ? AND enabled = 1",
            (project_id,),
        ).fetchone()
        return _project(row) if row else None

    def find_project(self, name: str) -> Project | None:
        row = self._con.execute(
            "SELECT id, name, path, writable, description, system_prompt"
            " FROM projects WHERE enabled = 1 AND lower(name) = lower(?)",
            (name,),
        ).fetchone()
        return _project(row) if row else None

    def list_enabled_project_candidates(self) -> list[sqlite3.Row]:
        """enabled 專案的 name / description / aliases，供 /task 抽取用。"""
        return list(
            self._con.execute(
                "SELECT name, description, aliases FROM projects"
                " WHERE enabled = 1 ORDER BY name"
            )
        )

    # ---- sessions ----

    def upsert_session(
        self,
        chat_id: str,
        thread_id: str | None,
        acp_session_id: str,
        agent: str,
        project_id: int | None,
        system_prompt: str | None = None,
    ) -> None:
        """寫入或覆寫一筆 session；一般對話（thread_id IS NULL）每個 chat 至多一筆。"""
        if thread_id is None:
            existing = self._con.execute(
                "SELECT rowid FROM sessions"
                " WHERE chat_id = ? AND thread_id IS NULL",
                (chat_id,),
            ).fetchone()
            if existing is not None:
                self._con.execute(
                    "UPDATE sessions SET acp_session_id = ?, agent = ?,"
                    " project_id = ?, system_prompt = ?,"
                    " updated_at = datetime('now')"
                    " WHERE rowid = ?",
                    (
                        acp_session_id,
                        agent,
                        project_id,
                        system_prompt,
                        existing["rowid"],
                    ),
                )
                return
            self._con.execute(
                "INSERT INTO sessions"
                " (chat_id, thread_id, acp_session_id, agent, project_id,"
                " system_prompt)"
                " VALUES (?, NULL, ?, ?, ?, ?)",
                (chat_id, acp_session_id, agent, project_id, system_prompt),
            )
            return

        self._con.execute(
            "INSERT INTO sessions"
            " (chat_id, thread_id, acp_session_id, agent, project_id,"
            " system_prompt)"
            " VALUES (?, ?, ?, ?, ?, ?)"
            " ON CONFLICT(chat_id, thread_id) DO UPDATE SET"
            " acp_session_id = excluded.acp_session_id,"
            " agent = excluded.agent,"
            " project_id = excluded.project_id,"
            " system_prompt = excluded.system_prompt,"
            " updated_at = datetime('now')",
            (chat_id, thread_id, acp_session_id, agent, project_id, system_prompt),
        )

    def set_session_system_prompt(
        self, chat_id: str, thread_id: str | None, text: str | None
    ) -> None:
        """只更新 sessions.system_prompt；空字串／None 存 NULL。"""
        value = text if text else None
        if thread_id is None:
            self._con.execute(
                "UPDATE sessions SET system_prompt = ?,"
                " updated_at = datetime('now')"
                " WHERE chat_id = ? AND thread_id IS NULL",
                (value, chat_id),
            )
        else:
            self._con.execute(
                "UPDATE sessions SET system_prompt = ?,"
                " updated_at = datetime('now')"
                " WHERE chat_id = ? AND thread_id = ?",
                (value, chat_id, thread_id),
            )

    def get_session(
        self, chat_id: str, thread_id: str | None
    ) -> SessionRecord | None:
        if thread_id is None:
            row = self._con.execute(
                "SELECT chat_id, thread_id, acp_session_id, agent, project_id,"
                " system_prompt FROM sessions"
                " WHERE chat_id = ? AND thread_id IS NULL",
                (chat_id,),
            ).fetchone()
        else:
            row = self._con.execute(
                "SELECT chat_id, thread_id, acp_session_id, agent, project_id,"
                " system_prompt FROM sessions"
                " WHERE chat_id = ? AND thread_id = ?",
                (chat_id, thread_id),
            ).fetchone()
        return _session(row) if row else None

    def delete_session(self, chat_id: str, thread_id: str | None) -> None:
        if thread_id is None:
            self._con.execute(
                "DELETE FROM sessions WHERE chat_id = ? AND thread_id IS NULL",
                (chat_id,),
            )
        else:
            self._con.execute(
                "DELETE FROM sessions WHERE chat_id = ? AND thread_id = ?",
                (chat_id, thread_id),
            )

    def has_session(self, chat_id: str, thread_id: str | None) -> bool:
        return self.get_session(chat_id, thread_id) is not None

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
        system_prompt=row["system_prompt"],
    )


def _session(row: sqlite3.Row) -> SessionRecord:
    return SessionRecord(
        chat_id=row["chat_id"],
        thread_id=row["thread_id"],
        acp_session_id=row["acp_session_id"],
        agent=row["agent"],
        project_id=row["project_id"],
        system_prompt=row["system_prompt"],
    )
