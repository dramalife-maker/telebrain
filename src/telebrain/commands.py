"""聊天軟體上的指令。

`/` 開頭由這裡確定性解析，不進大腦。writable 只能經由此路徑切換。
"""

from __future__ import annotations

import shlex
import sqlite3
from collections.abc import Collection
from typing import Literal, NamedTuple

from . import projects
from .projects import ProjectError

USAGE = """可用指令：

/project list
/project add <名稱> <路徑>
/project writable <名稱> on|off
/project system <名稱> <文字>
/project remove <名稱>
/project switch <名稱>|none
  切換目前 chat/thread 的專案並重建 session（保留 agent 綁定；none 清除）
/task [--agent <名稱>] [說明]
  在目前這個群組開新 topic（不能指定其他群組）
/agent <名稱>
  切換目前 chat/thread 的 agent 並重建 session（保留專案綁定）
/system [文字]
  設定目前 chat/thread 的 system prompt（空文字清除）
/reset
  重載目前 chat/thread 對應的 session
/bypass on|off
  全域跳過權限詢問，重開會重置

其他訊息都會交給我。"""

RESET_USAGE = "用法：/reset"
BYPASS_USAGE = "用法：/bypass on|off"
TASK_USAGE = "用法：/task [--agent <名稱>] [說明]（只能開在目前這個群組）"
AGENT_USAGE = "用法：/agent <名稱>"
SYSTEM_USAGE = "用法：/system [文字]"
PROJECT_SWITCH_USAGE = "用法：/project switch <名稱>|none"

# Telegram／手機輸入常把 -- 轉成 em/en dash；正規化後再比對。
_DASH_TRANSLATION = str.maketrans({
    "\u2014": "-",  # —
    "\u2013": "-",  # –
    "\u2212": "-",  # −
})


def _is_agent_flag(token: str) -> bool:
    """辨識 --agent；含 Telegram 常見的 —agent／–agent（一個 dash 取代兩個減號）。"""
    normalized = token.translate(_DASH_TRANSLATION)
    return normalized in {"--agent", "-agent"}


class TaskCommand(NamedTuple):
    """/task 解析結果：可選 agent，以及扣除 --agent flag 後的說明。"""

    agent: str | None
    description: str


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


def take_task(
    text: str, agent_names: Collection[str]
) -> TaskCommand | Literal["usage"] | None:
    """辨識 /task [--agent <名稱>] [說明]。

    回傳 TaskCommand、'usage'（agent 不合法或 --agent 缺值）、None（不是 task）。
    `--agent` 必須緊接在 /task 之後；其餘位置視為說明文字。
    """
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "task":
        return None
    rest = parts[1:]
    agent: str | None = None
    if rest and _is_agent_flag(rest[0]):
        if len(rest) < 2:
            return "usage"
        agent = rest[1]
        if agent not in agent_names:
            return "usage"
        rest = rest[2:]
    return TaskCommand(agent=agent, description=" ".join(rest).strip())


def task_usage(agent_names: Collection[str]) -> str:
    """無效 --agent 時回給使用者的用法（含目前可用 agent）。"""
    available = ", ".join(sorted(agent_names)) or "（沒有）"
    return f"{TASK_USAGE}\n可用 agent：{available}"


def take_agent(
    text: str, agent_names: Collection[str]
) -> str | Literal["usage"] | None:
    """辨識 /agent <名稱>：回傳合法名稱、'usage'、或 None（不是 agent）。"""
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "agent":
        return None
    args = parts[1:]
    if len(args) != 1:
        return "usage"
    name = args[0]
    if name not in agent_names:
        return "usage"
    return name


def agent_usage(agent_names: Collection[str]) -> str:
    """無效 /agent 時回給使用者的用法（含目前可用 agent）。"""
    available = ", ".join(sorted(agent_names)) or "（沒有）"
    return f"{AGENT_USAGE}\n可用 agent：{available}"


def take_project_switch(
    text: str, project_names: Collection[str]
) -> str | Literal["usage"] | None:
    """辨識 /project switch <名稱>：合法名稱、'none'、'usage'、或 None。

    `none`（大小寫不拘）是清除專案綁定的 sentinel，不需出現在 project_names。
    """
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "project":
        return None
    if len(parts) < 2 or parts[1].lower() != "switch":
        return None
    args = parts[2:]
    if len(args) != 1:
        return "usage"
    name = args[0]
    if name.lower() == "none":
        return "none"
    by_lower = {n.lower(): n for n in project_names}
    matched = by_lower.get(name.lower())
    if matched is None:
        return "usage"
    return matched


def project_switch_usage(project_names: Collection[str]) -> str:
    """無效 /project switch 時回給使用者的用法（含目前可用專案）。"""
    available = ", ".join(sorted(project_names)) or "（沒有）"
    return f"{PROJECT_SWITCH_USAGE}\n可用專案：{available}"


def take_system(text: str) -> str | None:
    """辨識 /system [文字]：回傳 trim 後文字（空字串＝清除）、或 None（不是 system）。"""
    if not looks_like_command(text):
        return None
    parts = _parts(text)
    if not parts:
        return None
    verb = parts[0].lstrip("/").split("@", 1)[0].lower()
    if verb != "system":
        return None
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
    if verb == "agent":
        return AGENT_USAGE
    if verb == "system":
        return SYSTEM_USAGE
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

    if action == "system":
        if len(rest) < 2:
            return "用法：/project system <名稱> <文字>"
        name, text = rest[0], " ".join(rest[1:])
        return projects.set_system_prompt(con, name, text)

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
