"""聊天軟體上的指令。

`/` 開頭由這裡確定性解析，不進大腦。writable 只能經由此路徑切換。
"""

from __future__ import annotations

import shlex
import sqlite3

from . import projects
from .projects import ProjectError

USAGE = """可用指令：

/project list
/project add <名稱> <路徑>
/project writable <名稱> on|off
/project remove <名稱>
/task [說明]
  在目前這個群組開新 topic（不能指定其他群組）
/reset
  重載目前 chat/thread 對應的 session
/bypass on|off
  全域跳過權限詢問，重開會重置

其他訊息都會交給我。"""

RESET_USAGE = "用法：/reset"
BYPASS_USAGE = "用法：/bypass on|off"
TASK_USAGE = "用法：/task [說明]（只能開在目前這個群組）"


def looks_like_command(text: str) -> bool:
    return text.lstrip().startswith("/")


def _unquote(token: str) -> str:
    if len(token) >= 2 and token[0] == token[-1] and token[0] in "\"'":
        return token[1:-1]
    return token


def _parts(text: str) -> list[str] | None:
    """解析指令 token；引號沒對齊時回 None。"""
    try:
        # posix=False：保留 Windows 路徑反斜線；引號需自行剝除。
        return [_unquote(p) for p in shlex.split(text.strip(), posix=False)]
    except ValueError:
        return None


def take_reset(text: str) -> str | None:
    """辨識 /reset：'do' 執行、'usage' 參數錯、None 不是 reset。

    副作用（重開 session）由 App／Brain 處理，不在 commands.run。
    """
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "reset":
        return None
    return "usage" if parts[1:] else "do"


def take_bypass(text: str) -> str | None:
    """辨識 /bypass on|off：'on'/'off' 切換、'usage' 參數錯、None 不是 bypass。

    副作用（切換 Executor 的旗標）由 App 處理，不在 commands.run。
    """
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "bypass":
        return None
    args = parts[1:]
    if len(args) == 1 and args[0].lower() in ("on", "off"):
        return args[0].lower()
    return "usage"


def take_task(text: str) -> str | None:
    """辨識 /task：回傳任務說明字串（可為空）、'usage' 不該出現的參數、None 不是 task。

    不能帶其他 chat_id；開 topic 的副作用由 App 處理。
    """
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "task":
        return None
    # 其餘 token 全當說明；沒有「指定 chat_id」參數。
    return " ".join(parts[1:]).strip()


def run(con: sqlite3.Connection, text: str) -> str:
    """執行一則指令，回傳要送回去的文字。呼叫端要先用 looks_like_command 判斷。"""
    parts = _parts(text)
    if parts is None:
        return f"指令解析失敗（引號沒對齊？）：{_parse_error(text)}"
    if not parts:
        return USAGE

    # Telegram 群組指令可帶 @botname 後綴。
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    args = parts[1:]

    if verb in ("help", "start"):
        return USAGE
    if verb == "reset":
        return RESET_USAGE
    if verb == "bypass":
        return BYPASS_USAGE
    if verb == "task":
        return TASK_USAGE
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


def _parse_error(text: str) -> str:
    try:
        shlex.split(text.strip(), posix=False)
    except ValueError as exc:
        return str(exc)
    return "未知錯誤"
