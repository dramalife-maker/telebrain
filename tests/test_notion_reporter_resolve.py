"""resolve_notion_reporter_ref：專案覆寫與 Claude Code user MCP。"""

from __future__ import annotations

import json
from pathlib import Path

import pytest

from telebrain.brain import NOTION_REPORTER_NAME
from telebrain.config import NotionReporterConfig
from telebrain.notion_reporter import (
    claude_json_candidates,
    resolve_notion_reporter_ref,
)


def _write_claude_json(path: Path, servers: dict) -> Path:
    path.write_text(
        json.dumps({"mcpServers": servers}, ensure_ascii=False),
        encoding="utf-8",
    )
    return path


def _http_entry(
    url: str = "https://notion.example/mcp",
    token: str = "secret-token",
    *,
    type_: str = "http",
    auth_header: str | None = None,
) -> dict:
    headers = {}
    if auth_header is not None:
        headers["Authorization"] = auth_header
    elif token is not None:
        headers["Authorization"] = f"Bearer {token}"
    return {"type": type_, "url": url, "headers": headers}


class TestResolveFromClaudeJson:
    def test_valid_http_entry(self, tmp_path: Path):
        path = _write_claude_json(
            tmp_path / ".claude.json",
            {NOTION_REPORTER_NAME: _http_entry()},
        )
        ref = resolve_notion_reporter_ref(claude_json_path=path)
        assert ref is not None
        assert ref.name == NOTION_REPORTER_NAME
        assert ref.url == "https://notion.example/mcp"
        assert ref.token == "secret-token"

    def test_streamable_http_alias(self, tmp_path: Path):
        path = _write_claude_json(
            tmp_path / ".claude.json",
            {NOTION_REPORTER_NAME: _http_entry(type_="streamable-http")},
        )
        ref = resolve_notion_reporter_ref(claude_json_path=path)
        assert ref is not None
        assert ref.token == "secret-token"

    def test_authorization_header_case_insensitive(self, tmp_path: Path):
        entry = _http_entry()
        entry["headers"] = {"authorization": "bearer  AbC "}
        path = _write_claude_json(tmp_path / ".claude.json", {NOTION_REPORTER_NAME: entry})
        ref = resolve_notion_reporter_ref(claude_json_path=path)
        assert ref is not None
        assert ref.token == "AbC"

    def test_missing_server(self, tmp_path: Path):
        path = _write_claude_json(tmp_path / ".claude.json", {"other": _http_entry()})
        assert resolve_notion_reporter_ref(claude_json_path=path) is None

    def test_stdio_type_rejected(self, tmp_path: Path):
        path = _write_claude_json(
            tmp_path / ".claude.json",
            {
                NOTION_REPORTER_NAME: {
                    "type": "stdio",
                    "command": "notion-reporter",
                }
            },
        )
        assert resolve_notion_reporter_ref(claude_json_path=path) is None

    def test_missing_authorization(self, tmp_path: Path):
        entry = {"type": "http", "url": "https://notion.example/mcp", "headers": {}}
        path = _write_claude_json(tmp_path / ".claude.json", {NOTION_REPORTER_NAME: entry})
        assert resolve_notion_reporter_ref(claude_json_path=path) is None

    def test_invalid_json(self, tmp_path: Path, caplog: pytest.LogCaptureFixture):
        path = tmp_path / ".claude.json"
        path.write_text("{not json", encoding="utf-8")
        with caplog.at_level("WARNING"):
            assert resolve_notion_reporter_ref(claude_json_path=path) is None
        assert any("claude" in r.message.lower() or "json" in r.message.lower() for r in caplog.records)

    def test_missing_file(self, tmp_path: Path):
        assert resolve_notion_reporter_ref(claude_json_path=tmp_path / "nope.json") is None


class TestResolvePrecedence:
    def test_project_override_wins(self, tmp_path: Path):
        path = _write_claude_json(
            tmp_path / ".claude.json",
            {NOTION_REPORTER_NAME: _http_entry(url="https://from-claude/mcp", token="claude")},
        )
        project = NotionReporterConfig(url="https://from-project/mcp", token="project")
        ref = resolve_notion_reporter_ref(project=project, claude_json_path=path)
        assert ref is not None
        assert ref.url == "https://from-project/mcp"
        assert ref.token == "project"

    def test_project_incomplete_falls_back_to_claude(self, tmp_path: Path):
        path = _write_claude_json(
            tmp_path / ".claude.json",
            {NOTION_REPORTER_NAME: _http_entry(url="https://from-claude/mcp", token="claude")},
        )
        project = NotionReporterConfig(url="https://only-url/mcp", token=None)
        ref = resolve_notion_reporter_ref(project=project, claude_json_path=path)
        assert ref is not None
        assert ref.url == "https://from-claude/mcp"
        assert ref.token == "claude"

    def test_project_only(self):
        project = NotionReporterConfig(url="https://from-project/mcp", token="project")
        ref = resolve_notion_reporter_ref(
            project=project, claude_json_path=Path("/nonexistent/.claude.json")
        )
        assert ref is not None
        assert ref.url == "https://from-project/mcp"
        assert ref.token == "project"

    def test_neither(self, tmp_path: Path):
        assert (
            resolve_notion_reporter_ref(claude_json_path=tmp_path / "missing.json") is None
        )


class TestClaudeJsonCandidates:
    def test_default_home(self, monkeypatch: pytest.MonkeyPatch, tmp_path: Path):
        monkeypatch.delenv("CLAUDE_CONFIG_DIR", raising=False)
        monkeypatch.setattr("telebrain.notion_reporter.Path.home", lambda: tmp_path)
        assert claude_json_candidates() == [tmp_path / ".claude.json"]

    def test_claude_config_dir(self, monkeypatch: pytest.MonkeyPatch, tmp_path: Path):
        cfg = tmp_path / "custom"
        cfg.mkdir()
        home = tmp_path / "home"
        home.mkdir()
        monkeypatch.setenv("CLAUDE_CONFIG_DIR", str(cfg))
        monkeypatch.setattr("telebrain.notion_reporter.Path.home", lambda: home)
        cands = claude_json_candidates()
        assert cands[0] == cfg / ".claude.json"
        assert home / ".claude.json" in cands

    def test_claude_config_dir_named_dot_claude(
        self, monkeypatch: pytest.MonkeyPatch, tmp_path: Path
    ):
        cfg = tmp_path / ".claude"
        cfg.mkdir()
        home = tmp_path / "home"
        home.mkdir()
        monkeypatch.setenv("CLAUDE_CONFIG_DIR", str(cfg))
        monkeypatch.setattr("telebrain.notion_reporter.Path.home", lambda: home)
        cands = claude_json_candidates()
        assert cfg / ".claude.json" in cands
        assert tmp_path / ".claude.json" in cands
        assert home / ".claude.json" in cands
