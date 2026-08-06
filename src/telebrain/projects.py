"""專案註冊。僅人手操作；無對應 MCP 寫入工具。

寫入邏輯不在 Store / UserDataStore。
"""

from __future__ import annotations

import sqlite3
from pathlib import Path

from .db.store import apply_schema


class ProjectError(ValueError):
    pass


def connect(database: str | Path) -> sqlite3.Connection:
    con = sqlite3.connect(Path(database), isolation_level=None)
    con.row_factory = sqlite3.Row
    apply_schema(con)
    return con


def resolve_path(path: str) -> str:
    """檢查並轉成絕對路徑；目錄必須存在。"""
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
    hint = "\n若大腦還記得舊權限，打 /reset 清脈絡。"
    if value:
        return (
            f"{name} 現在可寫——agent 在這個專案裡可以改檔並執行任意指令。"
            f"{hint}"
        )
    return f"{name} 現在唯讀。{hint}"


def set_system_prompt(con: sqlite3.Connection, name: str, text: str) -> str:
    value = text if text else None
    cur = con.execute(
        "UPDATE projects SET system_prompt = ? WHERE lower(name) = lower(?)",
        (value, name),
    )
    if cur.rowcount == 0:
        raise ProjectError(f"找不到專案 {name!r}。")
    if value is None:
        return f"{name} 的 project system prompt 已清除。"
    return f"{name} 的 project system prompt 已設定。"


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
    # schedules.project_id：ON DELETE SET NULL。
    return f"已移除 {name}。相關的排程下次觸發時會自動停用。"
