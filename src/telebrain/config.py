"""設定檔載入。所有可調的東西集中在 config.yaml，驗證一律 fail fast。"""

from __future__ import annotations

from pathlib import Path
from typing import Literal

import yaml
from pydantic import BaseModel, ConfigDict, Field, field_validator, model_validator


class _Strict(BaseModel):
    # 未知欄位名視為錯誤。
    model_config = ConfigDict(extra="forbid")


class ChatAccess(_Strict):
    user_ids: list[int] = Field(min_length=1)
    require_mention: bool = False
    """一般對話需先 @ 機器人才會進大腦；未 @ 則靜默丟棄。指令（/開頭）不受影響。"""
    thread_ids: list[int | None] | None = None
    """可選：僅允許清單內的 forum topic；null 元素 = General。省略 = 不限 thread。"""

    @field_validator("thread_ids")
    @classmethod
    def _validate_thread_ids(
        cls, value: list[int | None] | None
    ) -> list[int | None] | None:
        if value is None:
            return None
        if len(value) < 1:
            raise ValueError("thread_ids 不得為空清單；省略該欄表示不限制 topic")
        if any(tid == 1 for tid in value):
            raise ValueError(
                "thread_ids 不得含字面 1；允許 General（主話題）請寫 null"
            )
        return value


class ChatConfig(_Strict):
    platform: Literal["telegram"] = "telegram"
    token: str
    allowed: dict[int, ChatAccess] = Field(min_length=1)
    """哪些 chat_id 允許互動，及各自的白名單使用者與 mention 規則。"""
    group_id: int
    """個人 admin supergroup；能開任務 topic。必須也出現在 allowed 裡。"""
    admin_id: int
    """唯一能下 slash 指令的 Telegram user id；須出現在某個 allowed chat 的 user_ids。"""

    @model_validator(mode="after")
    def _check_group_id_in_allowed(self) -> ChatConfig:
        if self.group_id not in self.allowed:
            raise ValueError(
                f"chat.group_id = {self.group_id} 沒有出現在 chat.allowed 裡；"
                "group_id 也要有自己的白名單設定"
            )
        return self

    @model_validator(mode="after")
    def _check_admin_id_in_user_ids(self) -> ChatConfig:
        if not any(
            self.admin_id in access.user_ids for access in self.allowed.values()
        ):
            raise ValueError(
                f"chat.admin_id = {self.admin_id} 沒有出現在任何 "
                "chat.allowed.*.user_ids 裡"
            )
        return self

    def require_mention_for(self, chat_id: int) -> bool:
        access = self.allowed.get(chat_id)
        return access.require_mention if access else False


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
