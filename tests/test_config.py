"""AgentConfig.profile：預設值與非法值 fail fast。"""

import pytest
from pydantic import ValidationError

from telebrain.config import AgentConfig, Config


def _minimal_config(**overrides) -> Config:
    base = dict(
        database="telebrain.db",
        chat={
            "token": "t",
            "allowed_chat_ids": [1],
            "allowed_user_ids": [1],
            "group_id": 1,
        },
        mcp={"token": "t"},
        brain={"agent": "claude-code"},
        agents={"claude-code": {"command": "claude-agent-acp"}},
    )
    return Config(**{**base, **overrides})


class TestPermissionsConfig:
    def test_未提供_permissions_區塊時_bypass_default_為_False(self):
        assert _minimal_config().permissions.bypass_default is False

    def test_提供_bypass_default_true_時正確解析(self):
        config = _minimal_config(permissions={"bypass_default": True})
        assert config.permissions.bypass_default is True


class TestAgentConfigProfile:
    def test_舊_config_不填_profile_預設_claude_code(self):
        agent = AgentConfig(command="claude-agent-acp")
        assert agent.profile == "claude-code"

    def test_可以明確設成_cursor(self):
        agent = AgentConfig(command="agent", args=["acp"], profile="cursor")
        assert agent.profile == "cursor"

    def test_可以明確設成_kiro(self):
        agent = AgentConfig(command="kiro-cli", args=["acp"], profile="kiro")
        assert agent.profile == "kiro"

    def test_未知_profile_拋出含合法值清單的錯誤(self):
        with pytest.raises(ValidationError) as exc:
            AgentConfig(command="agent", profile="nope")
        message = str(exc.value)
        assert "claude-code" in message
        assert "cursor" in message
