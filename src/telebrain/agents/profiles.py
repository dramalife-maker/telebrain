"""Agent profile：ACP 協定差異（auth、mode 對應、resume 方式）的單一來源。

`resume_kind` 是 `AcpConnection` 上的方法名，供 `acp.py` 用 `getattr(conn, resume_kind)`
呼叫，值必須是 `resume_session` 或 `load_session`。
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

from .base import SessionMode

ResumeKind = Literal["resume_session", "load_session"]
# rpc：session 建立後用 setConfigOption；cli：spawn 時加 --model / --effort。
SessionConfigVia = Literal["rpc", "cli"]


@dataclass(frozen=True, slots=True)
class AgentProfile:
    name: str
    auth_method_id: str | None
    """`authenticate` 的 method id；`None` 表示 initialize 後不呼叫 authenticate。"""

    mode_ids: dict[SessionMode, str]
    resume_kind: ResumeKind
    session_config_via: SessionConfigVia = "rpc"


CLAUDE_CODE = AgentProfile(
    name="claude-code",
    auth_method_id=None,
    mode_ids={SessionMode.ASK: "default", SessionMode.PLAN: "plan"},
    resume_kind="resume_session",
)

CURSOR = AgentProfile(
    name="cursor",
    auth_method_id="cursor_login",
    mode_ids={SessionMode.ASK: "agent", SessionMode.PLAN: "plan"},
    resume_kind="load_session",
)

KIRO = AgentProfile(
    name="kiro",
    auth_method_id=None,
    mode_ids={SessionMode.ASK: "kiro_default", SessionMode.PLAN: "kiro_planner"},
    resume_kind="load_session",
    session_config_via="cli",
)

PROFILES: dict[str, AgentProfile] = {p.name: p for p in (CLAUDE_CODE, CURSOR, KIRO)}


def get_profile(name: str) -> AgentProfile:
    try:
        return PROFILES[name]
    except KeyError:
        raise ValueError(
            f"未知的 agent profile {name!r}；可用的有 {sorted(PROFILES)}"
        ) from None
