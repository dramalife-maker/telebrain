"""從專案 config 或 Claude Code user MCP 解析 notion-reporter 連線。"""

from __future__ import annotations

import json
import logging
import os
import re
from pathlib import Path
from typing import Any

from .agents.base import McpServerRef
from .config import NotionReporterConfig

log = logging.getLogger(__name__)

NOTION_REPORTER_NAME = "notion-reporter"
_HTTP_TYPES = frozenset({"http", "streamable-http"})
_BEARER_RE = re.compile(r"^\s*[Bb][Ee][Aa][Rr][Ee][Rr]\s+(.+)$")


def claude_json_candidates(*, env: dict[str, str] | None = None) -> list[Path]:
    """Claude JSON 路徑候選（先到先試）。"""
    environ = os.environ if env is None else env
    candidates: list[Path] = []
    raw = environ.get("CLAUDE_CONFIG_DIR")
    if raw:
        cfg = Path(raw).expanduser()
        candidates.append(cfg / ".claude.json")
        if cfg.name == ".claude":
            candidates.append(cfg.parent / ".claude.json")
    candidates.append(Path.home() / ".claude.json")
    # 去重並保持順序。
    seen: set[Path] = set()
    out: list[Path] = []
    for p in candidates:
        key = p.resolve() if p.exists() else p
        if key in seen:
            continue
        seen.add(key)
        out.append(p)
    return out


def resolve_notion_reporter_ref(
    *,
    project: NotionReporterConfig | None = None,
    claude_json_path: Path | None = None,
    env: dict[str, str] | None = None,
) -> McpServerRef | None:
    """專案覆寫優先，其次 Claude Code user MCP；皆無則 None。"""
    if project is not None and project.enabled:
        assert project.url is not None and project.token is not None
        return McpServerRef(
            name=NOTION_REPORTER_NAME,
            url=project.url.strip(),
            token=project.token.strip(),
        )

    if claude_json_path is not None:
        return _from_claude_json_file(claude_json_path)

    for path in claude_json_candidates(env=env):
        ref = _from_claude_json_file(path)
        if ref is not None:
            return ref
    return None


def _from_claude_json_file(path: Path) -> McpServerRef | None:
    if not path.is_file():
        return None
    try:
        data = json.loads(path.read_text(encoding="utf-8"))
    except (OSError, UnicodeError, json.JSONDecodeError) as exc:
        log.warning("無法讀取 Claude JSON %s：%s", path, exc)
        return None
    if not isinstance(data, dict):
        return None
    servers = data.get("mcpServers")
    if not isinstance(servers, dict):
        return None
    entry = servers.get(NOTION_REPORTER_NAME)
    if not isinstance(entry, dict):
        return None
    return _from_claude_entry(entry)


def _from_claude_entry(entry: dict[str, Any]) -> McpServerRef | None:
    typ = entry.get("type")
    if typ not in _HTTP_TYPES:
        return None
    url = entry.get("url")
    if not isinstance(url, str) or not url.strip():
        return None
    token = _bearer_token(entry.get("headers"))
    if token is None:
        return None
    return McpServerRef(
        name=NOTION_REPORTER_NAME,
        url=url.strip(),
        token=token,
    )


def _bearer_token(headers: Any) -> str | None:
    if not isinstance(headers, dict):
        return None
    auth: str | None = None
    for key, value in headers.items():
        if isinstance(key, str) and key.lower() == "authorization":
            if isinstance(value, str):
                auth = value
            break
    if auth is None:
        return None
    match = _BEARER_RE.match(auth)
    if match:
        token = match.group(1).strip()
    else:
        token = auth.strip()
    return token or None
