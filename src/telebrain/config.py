"""設定檔載入。所有可調的東西集中在 config.yaml，驗證一律 fail fast。"""

from __future__ import annotations

from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, Field, model_validator


class _Strict(BaseModel):
    # 未知欄位名視為錯誤。
    model_config = ConfigDict(extra="forbid")


class ChatConfig(_Strict):
    platform: Literal["telegram"] = "telegram"
    token: str
    allowed_chat_ids: list[int] = Field(min_length=1)
    # chat 與 user 兩層白名單皆必填且非空。
    allowed_user_ids: list[int] = Field(min_length=1)
    group_id: int


class McpConfig(_Strict):
    host: str = "127.0.0.1"
    port: int = 8765
    token: str

    @property
    def url(self) -> str:
        # streamable HTTP 路徑為 /mcp。
        return f"http://{self.host}:{self.port}/mcp"


class AgentConfig(_Strict):
    command: str
    args: list[str] = Field(default_factory=list)
    model: str | None = None
    effort: str | None = None
    good_at: str = ""
    enabled: bool = True
    profile: Literal["claude-code", "cursor", "kiro"] = "claude-code"


class SchedulerConfig(_Strict):
    poll_interval_seconds: int = 30
    max_lateness_minutes: int = 30
    """遲到超過這個時間就跳過不執行，只通知。"""

    timezone: str = "Asia/Taipei"
    """全域排程時區；所有排程共用，不再逐筆指定。"""


class BrainConfig(_Strict):
    agent: str = "claude-code"
    model: str | None = None
    effort: str | None = None
    session_reset_after_hours: int = 6


class NotionReporterConfig(_Strict):
    """外部 notion-reporter MCP；url 與 token 皆非空才視為已啟用。"""

    url: str | None = None
    token: str | None = None

    @property
    def enabled(self) -> bool:
        return bool(
            self.url
            and self.url.strip()
            and self.token
            and self.token.strip()
        )


class PermissionsConfig(_Strict):
    bypass_default: bool = False
    """開機時 bypass 旗標的初始值；重開 process 後一律以此為準，不看上次關閉前的狀態。"""


class Config(_Strict):
    database: Path
    chat: ChatConfig
    mcp: McpConfig
    brain: BrainConfig
    scheduler: SchedulerConfig = Field(default_factory=SchedulerConfig)
    agents: dict[str, AgentConfig]
    notion_reporter: NotionReporterConfig | None = None
    permissions: PermissionsConfig = Field(default_factory=PermissionsConfig)

    @model_validator(mode="after")
    def _check_brain_agent_exists(self) -> Config:
        if self.brain.agent not in self.agents:
            raise ValueError(
                f"brain.agent = {self.brain.agent!r} 在 agents 裡找不到；"
                f"可用的有 {sorted(self.agents)}"
            )
        if not self.agents[self.brain.agent].enabled:
            raise ValueError(f"brain.agent = {self.brain.agent!r} 被設成 enabled: false")
        return self

    def enabled_agents(self) -> dict[str, AgentConfig]:
        return {n: a for n, a in self.agents.items() if a.enabled}


def load(path: str | Path = "config.yaml") -> Config:
    path = Path(path)
    if not path.exists():
        raise FileNotFoundError(f"找不到設定檔 {path}，可以從 config.example.yaml 複製一份")
    data = yaml.safe_load(path.read_text(encoding="utf-8")) or {}
    return Config.model_validate(data)
