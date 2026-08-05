"""工人相關輔助：權限略過旗標與完成回報組裝。

佇列式 `run_forever` / `runs` 表消費已移除；topic 訊息由 session 直接 prompt。
"""

from __future__ import annotations

import logging
from pathlib import Path

from .agents.base import AgentBackend, McpServerRef
from .chat.base import ChatAdapter
from .db.store import Store
from .sessions import SessionRegistry

log = logging.getLogger(__name__)

# ToolCall kind → 用於仍可能引用的分類常數（scheduler / 測試）。
from .permissions import Action  # noqa: E402

_ACTION_BY_KIND = {
    "read": Action.READ,
    "search": Action.READ,
    "fetch": Action.READ,
    "think": Action.READ,
    "execute": Action.SHELL,
    "edit": Action.WRITE,
    "delete": Action.WRITE,
    "move": Action.WRITE,
}


class Executor:
    """保留 bypass 旗標與 registry 掛點；不再消費 pending runs。"""

    def __init__(
        self,
        *,
        store: Store,
        chat: ChatAdapter,
        backends: dict[str, AgentBackend],
        group_id: str,
        self_repo: Path,
        bypass_default: bool = False,
        mcp: McpServerRef | None = None,
        mcp_base_url: str | None = None,
        registry: SessionRegistry | None = None,
    ) -> None:
        self._store = store
        self._chat = chat
        self._backends = backends
        self._group_id = group_id
        self._self_repo = self_repo.resolve()
        self._bypass = bypass_default
        self._mcp = mcp
        self._mcp_base = mcp_base_url
        self._registry = registry if registry is not None else SessionRegistry()

    @property
    def registry(self) -> SessionRegistry:
        return self._registry

    @property
    def bypass(self) -> bool:
        return self._bypass

    def set_bypass(self, value: bool) -> None:
        """切換全域 bypass 旗標；只存記憶體，process 重開即消失。"""
        self._bypass = value


def _compose_report(label: str, status: str, body: str, audit: list[str]) -> str:
    """組裝完成回報；label 用 (chat, thread) 或 topic 標題，不寫入 DB。"""
    mark = {"ok": "完成", "failed": "失敗"}.get(status, status)
    parts = [f"{label} {mark}", "", body]
    if audit:
        parts += ["", "— 執行過的動作 —", *audit]
    return "\n".join(parts)


def _fit(text: str, limit: int) -> str:
    if len(text) <= limit:
        return text
    return text[: limit - 40] + "\n…（截斷，完整內容見聊天紀錄）"
