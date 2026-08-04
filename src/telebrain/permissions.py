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

    bypass: bool = False
    """全域 bypass 開啟時，原本會 ASK 的情況一律視同 ALLOW；不影響 DENY。"""


def decide(ctx: Context) -> Decision:
    if not ctx.in_scope:
        return Decision.DENY

    if ctx.action is Action.READ:
        return Decision.ALLOW

    # 改自己：硬編特例，不看 writable。
    if ctx.is_self:
        if ctx.trigger is Trigger.SCHEDULE:
            return Decision.DENY
        return Decision.ALLOW if ctx.bypass else Decision.ASK

    if ctx.writable:
        return Decision.ALLOW

    # writable=false。
    if ctx.action is Action.WRITE:
        return Decision.DENY

    if ctx.trigger is not Trigger.CHAT:
        return Decision.DENY
    return Decision.ALLOW if ctx.bypass else Decision.ASK


def requires_human(decision: Decision) -> bool:
    return decision is Decision.ASK
