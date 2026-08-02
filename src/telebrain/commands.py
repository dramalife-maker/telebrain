"""聊天軟體上的指令。

`/` 開頭的訊息由這裡確定性地解析，不進大腦。所以「使用者在 Telegram 打指令」
跟「使用者在終端機打指令」信任層級相同——模型沒辦法偽造一則來自使用者的訊息，
也沒辦法讓自己送出的訊息被當成指令。

writable 因此可以開放在這裡設定：它從頭到尾不經過模型。
"""

from __future__ import annotations

import shlex
import sqlite3

from . import projects
from .projects import ProjectError

USAGE = """可用指令：

/project list
/project add <名稱> <路徑> [--writable]
/project writable <名稱> on|off
/project remove <名稱>

其他訊息都會交給大腦。"""


def looks_like_command(text: str) -> bool:
    return text.lstrip().startswith("/")


def _unquote(token: str) -> str:
    if len(token) >= 2 and token[0] == token[-1] and token[0] in "\"'":
        return token[1:-1]
    return token


def run(con: sqlite3.Connection, text: str) -> str:
    """執行一則指令，回傳要送回去的文字。呼叫端要先用 looks_like_command 判斷。"""
    try:
        # posix=False 才不會把 Windows 路徑的反斜線當跳脫字元吃掉
        # （C:\Users\me\repo 會變成 C:Usersmerepo）。代價是引號留在 token 裡。
        parts = [_unquote(p) for p in shlex.split(text.strip(), posix=False)]
    except ValueError as exc:
        return f"指令解析失敗（引號沒對齊？）：{exc}"
    if not parts:
        return USAGE

    # 群組裡的指令會帶 @botname 後綴。
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    args = parts[1:]

    if verb in ("help", "start"):
        return USAGE
    if verb != "project":
        return f"不認得的指令 /{verb}。\n\n{USAGE}"

    try:
        return _project(con, args)
    except ProjectError as exc:
        return f"錯誤：{exc}"


def _project(con: sqlite3.Connection, args: list[str]) -> str:
    if not args:
        return USAGE
    action, rest = args[0].lower(), args[1:]

    if action == "list":
        return projects.listing(con)

    if action == "add":
        writable = "--writable" in rest
        rest = [a for a in rest if a != "--writable"]
        if len(rest) < 2:
            return "用法：/project add <名稱> <路徑> [--writable]"
        name, path = rest[0], " ".join(rest[1:])
        return projects.add(con, name=name, path=path, writable=writable)

    if action == "writable":
        if len(rest) != 2 or rest[1].lower() not in ("on", "off"):
            return "用法：/project writable <名稱> on|off"
        return projects.set_writable(con, rest[0], rest[1].lower() == "on")

    if action == "remove":
        if len(rest) != 1:
            return "用法：/project remove <名稱>"
        return projects.remove(con, rest[0])

    return f"不認得的動作 {action!r}。\n\n{USAGE}"
