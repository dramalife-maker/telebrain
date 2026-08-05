"""Spike: Cursor ACP as brain — auth + telebrain MCP injection.

Run with MCP already up: python -m telebrain.mcp.server --config config.yaml
Usage: .venv/Scripts/python.exe scripts/spike_cursor_brain.py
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
from telebrain.agents.profiles import CURSOR
from telebrain.config import load
from telebrain.mcp.tools import MCP_SERVER_NAME, TOOL_NAMES, permission_titles, qualified_name


async def main() -> int:
    config = load(ROOT / "config.yaml")
    agent = config.agents["cursor"]
    mcp = McpServerRef(
        name=MCP_SERVER_NAME,
        url=config.mcp.url,
        token=config.mcp.token,
    )
    # 與 Brain._allowed_titles 同一套 title 展開。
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
        print(f"\n[permission] kind={ask.kind} title={ask.title}", flush=True)
        if ask.kind == "other" and ask.title in allowed:
            return True
        # Brain gate: deny non-MCP without bypass for this spike.
        return False

    backend = AcpBackend(agent.command, agent.args, profile=CURSOR)
    cwd = tempfile.mkdtemp(prefix="telebrain-cursor-brain-")
    print(f"=== spike start cwd={cwd} mcp={mcp.url} ===", flush=True)

    try:
        session = await backend.open_session(
            cwd=cwd,
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            mcp_servers=[mcp],
        )
        print(f"\n=== session opened id={session.session_id} ===", flush=True)

        # Ask Cursor to list MCP tools and call a harmless telebrain tool.
        prompt = (
            "You are the telebrain brain. You MUST only use telebrain MCP tools.\n"
            "1) Briefly list the telebrain MCP tool names you can see.\n"
            "2) Call the tool mcp__telebrain__mytodo_list with status='open'.\n"
            "3) Reply with the tool result. Do not edit files."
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
    mcp_tools_mentioned = any(
        name in text or qualified_name(name) in text or f"telebrain__{name}" in text
        for name in ("mytodo_list", "project_list", "dispatch", "schedule_list")
    )
    todo_called = any("mytodo_list" in t for t in tools_seen + perms)

    print("\n=== SPIKE SUMMARY ===")
    print(f"tools_seen={tools_seen}")
    print(f"perms={perms}")
    print(f"mcp_tools_mentioned_in_text={mcp_tools_mentioned}")
    print(f"mytodo_list_invoked={todo_called}")
    print(f"transcript_chars={len(text)}")

    if todo_called:
        print("RESULT: PASS — Cursor brain called telebrain MCP tool")
        return 0
    if mcp_tools_mentioned:
        print("RESULT: PARTIAL — Cursor saw/mentioned MCP tools but did not call mytodo_list")
        return 2
    print("RESULT: FAIL — no clear MCP tool visibility/use")
    return 3


if __name__ == "__main__":
    raise SystemExit(asyncio.run(main()))
