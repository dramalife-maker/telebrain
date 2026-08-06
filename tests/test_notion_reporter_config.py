"""notion_reporter 設定：可選、兩者皆有才啟用。"""

from __future__ import annotations

import pytest
from pydantic import ValidationError

from telebrain.config import Config, NotionReporterConfig, load


def _base_data(tmp_path, **extra) -> dict:
    data = {
        "database": str(tmp_path / "t.db"),
        "chat": {
            "token": "x",
            "allowed": {-100: {"user_ids": [42]}},
            "group_id": -100,
            "admin_id": 42,
        },
        "mcp": {"host": "127.0.0.1", "port": 8765, "token": "t"},
        "brain": {"agent": "claude-code"},
        "agents": {"claude-code": {"command": "claude-agent-acp"}},
    }
    data.update(extra)
    return data


class TestNotionReporterEnabled:
    """當 url 與 token 皆存在時才視為已啟用。"""

    @pytest.mark.parametrize(
        "cfg, expected",
        [
            (NotionReporterConfig(url="https://n.example/mcp", token="secret"), True),
            (NotionReporterConfig(url="https://n.example/mcp", token=None), False),
            (NotionReporterConfig(url=None, token="secret"), False),
            (NotionReporterConfig(), False),
            (NotionReporterConfig(url="", token="secret"), False),
            (NotionReporterConfig(url="https://n.example/mcp", token=""), False),
            (NotionReporterConfig(url="  ", token="secret"), False),
        ],
    )
    def test_enabled_flag(self, cfg: NotionReporterConfig, expected: bool):
        assert cfg.enabled is expected


class TestConfigLoadsOptionalNotionReporter:
    """未設定或部分設定時不拋設定錯誤。"""

    def test_absent_is_none(self, tmp_path):
        cfg = Config.model_validate(_base_data(tmp_path))
        assert cfg.notion_reporter is None

    def test_only_url_loads_disabled(self, tmp_path):
        cfg = Config.model_validate(
            _base_data(tmp_path, notion_reporter={"url": "https://n.example/mcp"})
        )
        assert cfg.notion_reporter is not None
        assert cfg.notion_reporter.enabled is False

    def test_only_token_loads_disabled(self, tmp_path):
        cfg = Config.model_validate(
            _base_data(tmp_path, notion_reporter={"token": "secret"})
        )
        assert cfg.notion_reporter is not None
        assert cfg.notion_reporter.enabled is False

    def test_both_present_enabled(self, tmp_path):
        cfg = Config.model_validate(
            _base_data(
                tmp_path,
                notion_reporter={
                    "url": "https://n.example/mcp",
                    "token": "secret",
                },
            )
        )
        assert cfg.notion_reporter is not None
        assert cfg.notion_reporter.enabled is True
        assert cfg.notion_reporter.url == "https://n.example/mcp"
        assert cfg.notion_reporter.token == "secret"

    def test_load_from_yaml_without_notion_reporter(self, tmp_path):
        path = tmp_path / "config.yaml"
        path.write_text(
            """
database: ./t.db
chat:
  token: x
  allowed:
    -100:
      user_ids: [42]
  group_id: -100
  admin_id: 42
mcp:
  host: 127.0.0.1
  port: 8765
  token: t
brain:
  agent: claude-code
agents:
  claude-code:
    command: claude-agent-acp
""",
            encoding="utf-8",
        )
        cfg = load(path)
        assert cfg.notion_reporter is None

    def test_unknown_notion_field_rejected(self, tmp_path):
        with pytest.raises(ValidationError):
            Config.model_validate(
                _base_data(
                    tmp_path,
                    notion_reporter={"url": "https://x", "token": "t", "extra": 1},
                )
            )
