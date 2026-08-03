"""AgentConfig.profile：預設值與非法值 fail fast。"""

import pytest
from pydantic import ValidationError

from telebrain.config import AgentConfig


class TestAgentConfigProfile:
    def test_舊_config_不填_profile_預設_claude_code(self):
        agent = AgentConfig(command="claude-agent-acp")
        assert agent.profile == "claude-code"

    def test_可以明確設成_cursor(self):
        agent = AgentConfig(command="agent", args=["acp"], profile="cursor")
        assert agent.profile == "cursor"

    def test_未知_profile_拋出含合法值清單的錯誤(self):
        with pytest.raises(ValidationError) as exc:
            AgentConfig(command="agent", profile="nope")
        message = str(exc.value)
        assert "claude-code" in message
        assert "cursor" in message
