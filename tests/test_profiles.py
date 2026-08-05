"""Agent profile 表：mode mapping、auth 欄位、未知名稱查表拒絕。"""

import pytest

from telebrain.agents.base import SessionMode
from telebrain.agents.profiles import CLAUDE_CODE, CURSOR, KIRO, get_profile


class TestClaudeCodeProfile:
    def test_mode_對應_default_與_plan(self):
        assert CLAUDE_CODE.mode_ids == {
            SessionMode.ASK: "default",
            SessionMode.PLAN: "plan",
        }

    def test_不需要_auth(self):
        assert CLAUDE_CODE.auth_method_id is None


class TestCursorProfile:
    def test_mode_對應_agent_與_plan(self):
        assert CURSOR.mode_ids == {
            SessionMode.ASK: "agent",
            SessionMode.PLAN: "plan",
        }

    def test_需要_cursor_login(self):
        assert CURSOR.auth_method_id == "cursor_login"


class TestKiroProfile:
    def test_mode_對應_kiro_default_與_kiro_planner(self):
        assert KIRO.mode_ids == {
            SessionMode.ASK: "kiro_default",
            SessionMode.PLAN: "kiro_planner",
        }

    def test_不需要_auth(self):
        assert KIRO.auth_method_id is None

    def test_resume_使用_load_session(self):
        assert KIRO.resume_kind == "load_session"

    def test_session_config_走_cli(self):
        assert KIRO.session_config_via == "cli"


class TestGetProfile:
    def test_查得到已知名稱(self):
        assert get_profile("claude-code") is CLAUDE_CODE
        assert get_profile("cursor") is CURSOR
        assert get_profile("kiro") is KIRO

    def test_未知名稱拋出含合法值清單的錯誤(self):
        with pytest.raises(ValueError, match="claude-code") as exc:
            get_profile("nope")
        assert "cursor" in str(exc.value)
