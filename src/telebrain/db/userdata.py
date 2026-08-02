"""MCP server 那一側的 DB 存取：todos / schedules / projects（D15）。

跟 `Store` 分成兩個類別，各自只拿得到自己該寫的表。
唯一的交集是 `create_run`——派工的交接點。

MCP SDK 會把同步的工具函式丟到 worker thread pool，連線不會待在建立它的
那條執行緒上，所以要 `check_same_thread=False` 並自己用 lock 串起每個語句。
"""

from __future__ import annotations

import json
import sqlite3
import threading
from pathlib import Path
from typing import Any, Sequence

from .store import SCHEMA_PATH


class UserDataStore:
    def __init__(self, path: str | Path) -> None:
        self._lock = threading.Lock()
        self._con = sqlite3.connect(
            Path(path), isolation_level=None, check_same_thread=False
        )
        self._con.row_factory = sqlite3.Row
        # 兩個行程誰先起來都可能，各自都要能建 schema（IF NOT EXISTS）。
        self._con.executescript(SCHEMA_PATH.read_text(encoding="utf-8"))

    def close(self) -> None:
        with self._lock:
            self._con.close()

    # ---- 所有 SQL 都走這三個，沒有例外 ----

    def _write(self, sql: str, params: Sequence[Any] = ()) -> sqlite3.Cursor:
        with self._lock:
            return self._con.execute(sql, params)

    def _rows(self, sql: str, params: Sequence[Any] = ()) -> list[sqlite3.Row]:
        with self._lock:
            return self._con.execute(sql, params).fetchall()

    def _row(self, sql: str, params: Sequence[Any] = ()) -> sqlite3.Row | None:
        with self._lock:
            return self._con.execute(sql, params).fetchone()

    # ---- todos ----

    def add_todo(self, content: str, due_at: str | None) -> int:
        cur = self._write(
            "INSERT INTO todos (content, due_at) VALUES (?, ?)", (content, due_at)
        )
        return int(cur.lastrowid)

    def list_todos(self, status: str | None, limit: int = 50) -> list[sqlite3.Row]:
        if status:
            return self._rows(
                "SELECT * FROM todos WHERE status = ?"
                " ORDER BY due_at IS NULL, due_at, id LIMIT ?",
                (status, limit),
            )
        return self._rows(
            "SELECT * FROM todos ORDER BY due_at IS NULL, due_at, id LIMIT ?", (limit,)
        )

    def set_todo_status(self, todo_id: int, status: str) -> bool:
        cur = self._write(
            "UPDATE todos SET status = ?, updated_at = datetime('now')"
            " WHERE id = ? AND status != ?",
            (status, todo_id, status),
        )
        return cur.rowcount > 0

    def todo_exists(self, todo_id: int) -> bool:
        return self._row("SELECT 1 FROM todos WHERE id = ?", (todo_id,)) is not None

    # ---- schedules ----

    def add_schedule(
        self,
        *,
        trigger_type: str,
        trigger_spec: str,
        timezone: str,
        action_type: str,
        action_payload: dict[str, Any],
        next_run_at: str,
        todo_id: int | None = None,
    ) -> int:
        cur = self._write(
            "INSERT INTO schedules (todo_id, trigger_type, trigger_spec, timezone,"
            " action_type, action_payload, next_run_at)"
            " VALUES (?, ?, ?, ?, ?, ?, ?)",
            (
                todo_id,
                trigger_type,
                trigger_spec,
                timezone,
                action_type,
                json.dumps(action_payload, ensure_ascii=False),
                next_run_at,
            ),
        )
        return int(cur.lastrowid)

    def list_schedules(self, limit: int = 50) -> list[sqlite3.Row]:
        return self._rows(
            "SELECT * FROM schedules ORDER BY enabled DESC,"
            " next_run_at IS NULL, next_run_at LIMIT ?",
            (limit,),
        )

    def remove_schedule(self, schedule_id: int) -> bool:
        return self._write("DELETE FROM schedules WHERE id = ?", (schedule_id,)).rowcount > 0

    # ---- projects（只讀） ----
    #
    # 沒有 add / update：註冊專案等於授予檔案存取權（D11），由人手動註冊。

    def list_projects(self) -> list[sqlite3.Row]:
        return self._rows(
            "SELECT id, name, path, writable, description FROM projects"
            " WHERE enabled = 1 ORDER BY name"
        )

    def add_proposal(
        self, *, name: str, path: str, description: str, reason: str
    ) -> int:
        cur = self._write(
            "INSERT INTO project_proposals (name, path, description, reason)"
            " VALUES (?, ?, ?, ?)",
            (name, path, description, reason),
        )
        return int(cur.lastrowid)

    def has_pending_proposal(self, name: str) -> bool:
        return (
            self._row(
                "SELECT 1 FROM project_proposals"
                " WHERE status = 'pending' AND lower(name) = lower(?)",
                (name,),
            )
            is not None
        )

    def find_project(self, name: str) -> sqlite3.Row | None:
        return self._row(
            "SELECT id, name, path, writable FROM projects"
            " WHERE enabled = 1 AND lower(name) = lower(?)",
            (name,),
        )

    # ---- runs（交接點） ----

    def create_run(
        self,
        *,
        origin_chat_id: str,
        action_type: str,
        payload: dict[str, Any],
        project_id: int | None,
        agent: str | None,
    ) -> int:
        cur = self._write(
            "INSERT INTO runs (source, project_id, origin_chat_id, interactive,"
            " action_type, agent, status, payload)"
            " VALUES ('chat', ?, ?, 1, ?, ?, 'pending', ?)",
            (
                project_id,
                origin_chat_id,
                action_type,
                agent,
                json.dumps(payload, ensure_ascii=False),
            ),
        )
        return int(cur.lastrowid)
