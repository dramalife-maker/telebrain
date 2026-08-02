"""專案註冊。只有人操作得到——沒有對應的 MCP 工具，大腦叫不動。

寫入邏輯不放在 Store 或 UserDataStore 裡，那兩個類別刻意都沒有 projects 的寫入面。
"""

from __future__ import annotations

import sqlite3
from pathlib import Path

from .db.store import SCHEMA_PATH


class ProjectError(ValueError):
    pass


def connect(database: str | Path) -> sqlite3.Connection:
    con = sqlite3.connect(Path(database), isolation_level=None)
    con.row_factory = sqlite3.Row
    con.executescript(SCHEMA_PATH.read_text(encoding="utf-8"))
    return con


def resolve_path(path: str) -> str:
    """檢查並轉成絕對路徑。

    路徑打錯的話註冊得起來但每次派工都會怪怪地失敗，所以在這裡擋。
    executor 的 _is_self 是拿 resolve 過的路徑比對的，相對路徑比不出來。
    """
    target = Path(path).expanduser()
    if not target.is_dir():
        raise ProjectError(f"{target} 不是一個存在的目錄。")
    return str(target.resolve())


def add(
    con: sqlite3.Connection,
    *,
    name: str,
    path: str,
    writable: bool = False,
    description: str = "",
) -> str:
    name = name.strip()
    if not name:
        raise ProjectError("name 不能是空的。")

    resolved = resolve_path(path)

    try:
        con.execute(
            "INSERT INTO projects (name, path, writable, description)"
            " VALUES (?, ?, ?, ?)",
            (name, resolved, int(writable), description),
        )
    except sqlite3.IntegrityError as exc:
        raise ProjectError(f"已經有一個專案叫 {name!r} 了。") from exc

    lines = [f"已註冊 {name} → {resolved}"]
    lines.append(
        "  可寫：agent 可以改檔也可以跑任意指令。"
        if writable
        else "  唯讀：agent 只能讀跟分析。要放開用 `project writable`。"
    )
    return "\n".join(lines)


def listing(con: sqlite3.Connection) -> str:
    rows = con.execute(
        "SELECT name, path, writable, enabled, description FROM projects ORDER BY name"
    ).fetchall()
    if not rows:
        return "還沒有註冊任何專案。"
    return "\n".join(
        f"{r['name']:<16} {'可寫' if r['writable'] else '唯讀'}"
        f"{'' if r['enabled'] else ' [停用]'}  {r['path']}"
        + (f"  ({r['description']})" if r["description"] else "")
        for r in rows
    )


def set_writable(con: sqlite3.Connection, name: str, value: bool) -> str:
    cur = con.execute(
        "UPDATE projects SET writable = ? WHERE lower(name) = lower(?)",
        (int(value), name),
    )
    if cur.rowcount == 0:
        raise ProjectError(f"找不到專案 {name!r}。")
    if value:
        return f"{name} 現在可寫——agent 在這個專案裡可以改檔並執行任意指令。"
    return f"{name} 現在唯讀。"


def next_proposal(con: sqlite3.Connection) -> sqlite3.Row | None:
    """最舊的一筆待確認提議。"""
    return con.execute(
        "SELECT * FROM project_proposals WHERE status = 'pending'"
        " ORDER BY id LIMIT 1"
    ).fetchone()


def decide_proposal(con: sqlite3.Connection, proposal_id: int, status: str) -> None:
    con.execute(
        "UPDATE project_proposals SET status = ?, decided_at = datetime('now')"
        " WHERE id = ?",
        (status, proposal_id),
    )


def remove(con: sqlite3.Connection, name: str) -> str:
    cur = con.execute("DELETE FROM projects WHERE lower(name) = lower(?)", (name,))
    if cur.rowcount == 0:
        raise ProjectError(f"找不到專案 {name!r}。")
    # runs.project_id 是 ON DELETE SET NULL，歷史紀錄留著但失去專案關聯。
    return f"已移除 {name}。相關的排程下次觸發時會自動停用。"
