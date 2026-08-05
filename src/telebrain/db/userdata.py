"""MCP server 那一側的 DB 存取：todos / schedules / projects（D15）。

與 `Store` 分責；交集僅 `create_run`（派工交接）。

約束：`check_same_thread=False` + 語句級 lock（MCP SDK 在 worker thread 呼叫同步工具）。
"""

from __future__ import annotations

import json
import sqlite3
import threading
from pathlib import Path
from typing import Any, Sequence

from .store import SCHEMA_PATH

_SCHEDULE_EDITABLE_COLUMNS = frozenset({
    "title", "kind", "prompt", "cron", "is_recurring", "next_run",
    "chat_id", "message_thread_id", "sphere", "project_id",
    "agent_type", "agent_model",
})


class UserDataStore:
    def __init__(self, path: str | Path) -> None:
        self._lock = threading.Lock()
        self._con = sqlite3.connect(
            Path(path), isolation_level=None, check_same_thread=False
        )
        self._con.row_factory = sqlite3.Row
        # schema 兩側皆可能先啟動；使用 IF NOT EXISTS。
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
        title: str,
        kind: str,
        prompt: str,
        cron: str,
        is_recurring: bool,
        next_run: str,
        chat_id: str,
        sphere: str,
        message_thread_id: str | None = None,
        project_id: int | None = None,
        agent_type: str | None = None,
        agent_model: str | None = None,
    ) -> int:
        cur = self._write(
            "INSERT INTO schedules (title, kind, prompt, cron, is_recurring,"
            " next_run, chat_id, message_thread_id, sphere, project_id,"
            " agent_type, agent_model)"
            " VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
            (
                title,
                kind,
                prompt,
                cron,
                int(is_recurring),
                next_run,
                chat_id,
                message_thread_id,
                sphere,
                project_id,
                agent_type,
                agent_model,
            ),
        )
        return int(cur.lastrowid)

    def get_schedule(self, schedule_id: int) -> sqlite3.Row | None:
        return self._row("SELECT * FROM schedules WHERE id = ?", (schedule_id,))

    def update_schedule(self, schedule_id: int, **fields: Any) -> bool:
        """部分更新一筆 active 排程；fields 的 key 必須是 schedules 的欄位名。"""
        unknown = set(fields) - _SCHEDULE_EDITABLE_COLUMNS
        if unknown:
            raise ValueError(f"不能更新這些欄位：{sorted(unknown)}")
        if not fields:
            return False
        set_clause = ", ".join(f"{k} = ?" for k in fields)
        params = [*fields.values(), schedule_id]
        cur = self._write(
            f"UPDATE schedules SET {set_clause} WHERE id = ? AND status = 'active'",
            params,
        )
        return cur.rowcount > 0

    def list_schedules(self, limit: int = 50) -> list[sqlite3.Row]:
        return self._rows(
            "SELECT * FROM schedules ORDER BY status = 'done',"
            " next_run IS NULL, next_run LIMIT ?",
            (limit,),
        )

    def cancel_schedule(self, schedule_id: int) -> bool:
        """把 status 設為 done；列不存在或已是 done 時回 False。"""
        return (
            self._write(
                "UPDATE schedules SET status = 'done'"
                " WHERE id = ? AND status = 'active'",
                (schedule_id,),
            ).rowcount
            > 0
        )

    def remove_schedule(self, schedule_id: int) -> bool:
        return self._write("DELETE FROM schedules WHERE id = ?", (schedule_id,)).rowcount > 0

    # ---- projects（只讀）----
    # 無 add / update（D11：註冊由人手動完成）。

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
        message_thread_id: str | None = None,
        resume_session_id: str | None = None,
    ) -> int:
        cur = self._write(
            "INSERT INTO runs (source, project_id, origin_chat_id, interactive,"
            " action_type, agent, status, payload, message_thread_id,"
            " resume_session_id)"
            " VALUES ('chat', ?, ?, 1, ?, ?, 'pending', ?, ?, ?)",
            (
                project_id,
                origin_chat_id,
                action_type,
                agent,
                json.dumps(payload, ensure_ascii=False),
                message_thread_id,
                resume_session_id,
            ),
        )
        return int(cur.lastrowid)

    def get_run(self, run_id: int) -> sqlite3.Row | None:
        return self._row("SELECT * FROM runs WHERE id = ?", (run_id,))

    def latest_run_in_thread(self, thread_id: str) -> sqlite3.Row | None:
        """topic 最後一筆 run，附上專案名稱供錯誤訊息使用。"""
        return self._row(
            "SELECT r.*, p.name AS project_name FROM runs r"
            " LEFT JOIN projects p ON p.id = r.project_id"
            " WHERE r.message_thread_id = ? ORDER BY r.id DESC LIMIT 1",
            (thread_id,),
        )

    def active_run_in_thread(self, thread_id: str) -> int | None:
        row = self._row(
            "SELECT id FROM runs WHERE message_thread_id = ?"
            " AND status IN ('pending', 'running', 'waiting_input')"
            " ORDER BY id DESC LIMIT 1",
            (thread_id,),
        )
        return int(row["id"]) if row else None

    def first_run_id_in_thread(self, thread_id: str) -> int | None:
        """topic 第一筆 run 的編號，也就是對外顯示用的編號。"""
        row = self._row(
            "SELECT min(id) AS first_id FROM runs WHERE message_thread_id = ?",
            (thread_id,),
        )
        return int(row["first_id"]) if row and row["first_id"] is not None else None
