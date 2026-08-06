"""AgentConfig.profile：預設值與非法值 fail fast。"""

import pytest
from pydantic import ValidationError

from telebrain.config import AgentConfig, Config


def _minimal_config(**overrides) -> Config:
    base = dict(
        database="telebrain.db",
        chat={
            "token": "t",
            "allowed": {1: {"user_ids": [1]}},
            "group_id": 1,
            "admin_id": 1,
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


class TestRequireMentionFor:
    def test_未設定時預設不需要_mention(self):
        assert _minimal_config().chat.require_mention_for(1) is False

    def test_該_chat_設成_true_時需要_mention(self):
        config = _minimal_config(chat={
            "token": "t",
            "allowed": {1: {"user_ids": [1], "require_mention": True}},
            "group_id": 1,
            "admin_id": 1,
        })
        assert config.chat.require_mention_for(1) is True

    def test_不同_chat_各自獨立(self):
        config = _minimal_config(chat={
            "token": "t",
            "allowed": {
                1: {"user_ids": [1], "require_mention": True},
                2: {"user_ids": [1], "require_mention": False},
            },
            "group_id": 1,
            "admin_id": 1,
        })
        assert config.chat.require_mention_for(1) is True
        assert config.chat.require_mention_for(2) is False

    def test_不在_allowed_裡的_chat_視為不需要_mention(self):
        assert _minimal_config().chat.require_mention_for(999) is False


class TestChatAllowed:
    def test_allowed_不得為空(self):
        with pytest.raises(ValidationError, match="allowed"):
            _minimal_config(chat={
                "token": "t", "allowed": {}, "group_id": 1, "admin_id": 1,
            })

    def test_每個_chat_的_user_ids_不得為空(self):
        with pytest.raises(ValidationError):
            _minimal_config(chat={
                "token": "t",
                "allowed": {1: {"user_ids": []}},
                "group_id": 1,
                "admin_id": 1,
            })

    def test_group_id_沒出現在_allowed_裡就_fail_fast(self):
        with pytest.raises(ValueError, match="group_id"):
            _minimal_config(chat={
                "token": "t",
                "allowed": {1: {"user_ids": [1]}},
                "group_id": 2,
                "admin_id": 1,
            })


class TestAdminIdConfig:
    """config.chat.admin_id is required and must be a member of some chat's user_ids。"""

    def test_缺少_admin_id_載入失敗(self):
        with pytest.raises(ValidationError):
            Config(
                database="telebrain.db",
                chat={
                    "token": "t",
                    "allowed": {1: {"user_ids": [1]}},
                    "group_id": 1,
                },
                mcp={"token": "t"},
                brain={"agent": "claude-code"},
                agents={"claude-code": {"command": "claude-agent-acp"}},
            )

    def test_admin_id_不在任何_user_ids_載入失敗(self):
        with pytest.raises(ValueError, match="admin_id"):
            _minimal_config(chat={
                "token": "t",
                "allowed": {1: {"user_ids": [1]}},
                "group_id": 1,
                "admin_id": 999,
            })

    def test_admin_id_出現在某個_user_ids_可載入(self):
        config = _minimal_config(chat={
            "token": "t",
            "allowed": {
                1: {"user_ids": [1]},
                2: {"user_ids": [42]},
            },
            "group_id": 1,
            "admin_id": 42,
        })
        assert config.chat.admin_id == 42


class TestThreadIdsConfig:
    """thread_ids configuration shape and validation。"""

    def test_省略_thread_ids_仍可載入(self):
        config = _minimal_config()
        assert config.chat.allowed[1].thread_ids is None

    def test_接受_null_與_topic_id(self):
        config = _minimal_config(chat={
            "token": "t",
            "allowed": {1: {"user_ids": [1], "thread_ids": [None, 42]}},
            "group_id": 1,
            "admin_id": 1,
        })
        assert config.chat.allowed[1].thread_ids == [None, 42]

    def test_拒絕空_thread_ids_清單(self):
        with pytest.raises(ValidationError):
            _minimal_config(chat={
                "token": "t",
                "allowed": {1: {"user_ids": [1], "thread_ids": []}},
                "group_id": 1,
                "admin_id": 1,
            })

    def test_拒絕字面_1(self):
        with pytest.raises(ValidationError):
            _minimal_config(chat={
                "token": "t",
                "allowed": {1: {"user_ids": [1], "thread_ids": [1]}},
                "group_id": 1,
                "admin_id": 1,
            })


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


class TestBrainAgentCursor:
    def test_brain_agent_可指向_enabled_的_cursor_catalog(self):
        config = _minimal_config(
            brain={"agent": "cursor"},
            agents={
                "claude-code": {"command": "claude-agent-acp"},
                "cursor": {
                    "command": "agent",
                    "args": ["acp"],
                    "profile": "cursor",
                    "enabled": True,
                },
            },
        )
        assert config.brain.agent == "cursor"
        assert config.agents["cursor"].profile == "cursor"

    def test_brain_agent_指向_disabled_cursor_會失敗(self):
        with pytest.raises(ValueError, match="enabled: false"):
            _minimal_config(
                brain={"agent": "cursor"},
                agents={
                    "claude-code": {"command": "claude-agent-acp"},
                    "cursor": {
                        "command": "agent",
                        "args": ["acp"],
                        "profile": "cursor",
                        "enabled": False,
                    },
                },
            )


class TestBrainAgentKiro:
    def test_brain_agent_可指向_enabled_的_kiro_catalog(self):
        config = _minimal_config(
            brain={"agent": "kiro"},
            agents={
                "claude-code": {"command": "claude-agent-acp"},
                "kiro": {
                    "command": "kiro-cli",
                    "args": ["acp"],
                    "profile": "kiro",
                    "enabled": True,
                },
            },
        )
        assert config.brain.agent == "kiro"
        assert config.agents["kiro"].profile == "kiro"

    def test_brain_agent_指向_disabled_kiro_會失敗(self):
        with pytest.raises(ValueError, match="enabled: false"):
            _minimal_config(
                brain={"agent": "kiro"},
                agents={
                    "claude-code": {"command": "claude-agent-acp"},
                    "kiro": {
                        "command": "kiro-cli",
                        "args": ["acp"],
                        "profile": "kiro",
                        "enabled": False,
                    },
                },
            )
