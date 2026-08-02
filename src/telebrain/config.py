"""設定檔載入。所有可調的東西集中在 config.yaml，驗證一律 fail fast。"""

from __future__ import annotations

from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, Field, model_validator


class _Strict(BaseModel):
    # 打錯的欄位名要當成錯誤，不能安靜忽略。
    model_config = ConfigDict(extra="forbid")


class ChatConfig(_Strict):
    platform: Literal["telegram"] = "telegram"
    token: str
    allowed_chat_ids: list[int] = Field(min_length=1)
    # 兩層都必填。空清單當成「誰都可以」是最不該有的預設值——
    # 群組裡任何一個人都能派工，等於能在可寫專案裡跑任意指令。
    allowed_user_ids: list[int] = Field(min_length=1)
    group_id: int


class McpConfig(_Strict):
    host: str = "127.0.0.1"
    port: int = 8765
    token: str

    @property
    def url(self) -> str:
        # streamable HTTP 掛在 /mcp，不是根路徑。
        return f"http://{self.host}:{self.port}/mcp"


class AgentConfig(_Strict):
    command: str
    args: list[str] = Field(default_factory=list)
    model: str | None = None
    effort: str | None = None
    good_at: str = ""
    enabled: bool = True


class SchedulerConfig(_Strict):
    poll_interval_seconds: int = 30
    max_lateness_minutes: int = 30
    """遲到超過這個時間就跳過不執行，只通知。"""


class BrainConfig(_Strict):
    agent: str = "claude-code"
    model: str | None = None
    effort: str | None = None
    session_reset_after_hours: int = 6


class Config(_Strict):
    database: Path
    chat: ChatConfig
    mcp: McpConfig
    brain: BrainConfig
    scheduler: SchedulerConfig = Field(default_factory=SchedulerConfig)
    agents: dict[str, AgentConfig]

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
