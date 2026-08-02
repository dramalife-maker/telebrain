"""D5 的權限決策核心。純函式，無 I/O。

三層策略：
  1. projects 表——沒註冊的路徑 in_scope=False
  2. 逐專案 writable，預設 false
  3. 這裡的動作分級

沒有獨立的 shell 旗標，`writable: true` 即可跑任意 shell。
"""

from __future__ import annotations

from dataclasses import dataclass
from enum import Enum


class Action(str, Enum):
    READ = "read"
    WRITE = "write"
    SHELL = "shell"


class Trigger(str, Enum):
    CHAT = "chat"
    SCHEDULE = "schedule"


class Decision(str, Enum):
    ALLOW = "allow"
    ASK = "ask"
    DENY = "deny"


@dataclass(frozen=True, slots=True)
class Context:
    action: Action
    trigger: Trigger
    writable: bool
    """目標專案的 projects.writable。"""

    is_self: bool = False
    """目標是 telebrain 自己的原始碼。"""

    in_scope: bool = True
    """目標路徑落在某個已註冊的專案裡。"""


def decide(ctx: Context) -> Decision:
    if not ctx.in_scope:
        return Decision.DENY

    if ctx.action is Action.READ:
        return Decision.ALLOW

    # 改自己是硬編特例，不看 writable。
    if ctx.is_self:
        if ctx.trigger is Trigger.SCHEDULE:
            return Decision.DENY
        return Decision.ASK

    if ctx.writable:
        return Decision.ALLOW

    # 以下皆 writable=false。
    if ctx.action is Action.WRITE:
        return Decision.DENY

    return Decision.ASK if ctx.trigger is Trigger.CHAT else Decision.DENY


def requires_human(decision: Decision) -> bool:
    return decision is Decision.ASK
