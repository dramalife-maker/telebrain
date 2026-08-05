"""Spike: Kiro ACP as brain — session + telebrain MCP injection.

Run with MCP already up: python -m telebrain.mcp.server --config config.yaml
Usage: .venv/Scripts/python.exe scripts/spike_kiro_brain.py
"""

from __future__ import annotations

import asyncio
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "src"))

from telebrain.agents.acp import AcpBackend
from telebrain.agents.base import (
    Finished,
    McpServerRef,
    PermissionAsk,
    SessionMode,
    TextChunk,
    ToolEvent,
)
from telebrain.agents.profiles import KIRO
from telebrain.config import load
from telebrain.mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles, qualified_name


async def main() -> int:
    config = load(ROOT / "config.yaml")
    agent = config.agents.get("kiro")
    command = agent.command if agent else "kiro-cli"
    args = list(agent.args) if agent else ["acp"]

    mcp = McpServerRef(
        name=MCP_SERVER_NAME,
        url=config.mcp.url,
        token=config.mcp.token,
    )
    allowed: set[str] = set()
    for name in TOOL_NAMES:
        allowed.update(permission_titles(MCP_SERVER_NAME, name))

    transcript: list[str] = []
    tools_seen: list[str] = []
    perms: list[str] = []

    async def on_event(event) -> None:
        if isinstance(event, TextChunk):
            transcript.append(event.text)
            print(event.text, end="", flush=True)
        elif isinstance(event, ToolEvent):
            tools_seen.append(f"{event.kind}:{event.title}")
            print(f"\n[tool {event.kind}] {event.title}", flush=True)

    async def on_permission(ask: PermissionAsk) -> bool:
        perms.append(f"{ask.kind}:{ask.title}")
        print(f"\n[permission] kind={ask.kind!r} title={ask.title!r}", flush=True)
        if ask.title in allowed:
            return True
        lowered = ask.title.lower()
        if (
            ask.title in TOOL_NAMES
            or "telebrain" in lowered
            or any(n in ask.title for n in TOOL_NAMES)
        ):
            print("[permission] provisional ALLOW for discovery", flush=True)
            return True
        return False

    backend = AcpBackend(command, args, profile=KIRO)
    cwd = tempfile.mkdtemp(prefix="telebrain-kiro-brain-")
    print(
        f"=== spike start command={command!r} args={args} cwd={cwd} mcp={mcp.url} ===",
        flush=True,
    )

    try:
        session = await backend.open_session(
            cwd=cwd,
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            mcp_servers=[mcp],
        )
        print(f"\n=== session opened id={session.session_id} ===", flush=True)

        prompt = (
            "You are connected to MCP server telebrain.\n"
            "1) Call the telebrain MCP tool named exactly project_list "
            "(description starts with '(MCP tool from telebrain)').\n"
            "2) Call the telebrain MCP tool named exactly mytodo_list "
            "with status='open'.\n"
            "3) Reply with the raw tool results. Do not edit files."
        )
        result: Finished = await session.prompt(prompt)
        print(
            f"\n=== finished stop_reason={result.stop_reason} "
            f"tokens={result.total_tokens} ===",
            flush=True,
        )
        await session.close()
    except Exception as exc:
        print(f"\n=== SPIKE FAILED: {type(exc).__name__}: {exc} ===", flush=True)
        return 1
    finally:
        await backend.aclose()

    text = "".join(transcript)
    events = tools_seen + perms
    mcp_tools_mentioned = any(
        name in text or qualified_name(name) in text or f"telebrain__{name}" in text
        for name in ("mytodo_list", "project_list", "dispatch", "schedule_list")
    )
    project_called = any("project_list" in t for t in events)
    mytodo_called = any("mytodo_list" in t for t in events)
    denied = "被拒絕" in text or "denied" in text.lower() or "拒絕" in text

    print("\n=== SPIKE SUMMARY ===")
    print(f"tools_seen={tools_seen}")
    print(f"perms={perms}")
    print(f"mcp_tools_mentioned_in_text={mcp_tools_mentioned}")
    print(f"project_list_invoked={project_called}")
    print(f"mytodo_list_invoked={mytodo_called}")
    print(f"transcript_chars={len(text)}")

    if project_called and mytodo_called and not denied:
        print("RESULT: PASS — Kiro brain called project_list and mytodo_list")
        return 0
    if (project_called or mytodo_called) and denied:
        print("RESULT: PARTIAL — tool invoked but reported denied")
        return 2
    if project_called or mytodo_called:
        print("RESULT: PARTIAL — only one of project_list / mytodo_list was called")
        return 2
    if mcp_tools_mentioned or "telebrain" in text.lower() or "project_list" in text:
        print("RESULT: PARTIAL — Kiro saw/mentioned MCP tools but did not call targets")
        return 2
    print("RESULT: FAIL — no clear MCP tool visibility/use")
    return 3


if __name__ == "__main__":
    raise SystemExit(asyncio.run(main()))
