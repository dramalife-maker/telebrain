"""Spike: mcp_servers 是附加還是覆寫？user-scope 還在不在？

比對兩種開 session：
  A) mcp_servers=[]（現行排程路徑）
  B) mcp_servers=[telebrain]（只附加 telebrain）

對每個 agent（cursor / claude-code）問模型：能不能看到
notion-reporter / telebrain / context7。

前置：telebrain MCP 已在 config 的 url 上 listen。
Usage: .venv/Scripts/python.exe scripts/spike_mcp_add_vs_replace.py [--agent cursor|claude-code|all]
"""

from __future__ import annotations

import argparse
import asyncio
import re
import sys
import tempfile
from dataclasses import dataclass, field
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
from telebrain.agents.profiles import get_profile
from telebrain.config import load
from telebrain.mcp.tools import MCP_SERVER_NAME

MARKER_PROMPT = """\
Answer ONLY with this exact template (fill YES or NO). Do not call tools.
Do not explain beyond the template.

MCP_VISIBILITY:
notion-reporter=<YES|NO>
telebrain=<YES|NO>
context7=<YES|NO>
"""


@dataclass
class CaseResult:
    agent: str
    case: str
    stop_reason: str = ""
    transcript: str = ""
    tools: list[str] = field(default_factory=list)
    perms: list[str] = field(default_factory=list)
    error: str | None = None

    def visibility(self) -> dict[str, str | None]:
        out: dict[str, str | None] = {
            "notion-reporter": None,
            "telebrain": None,
            "context7": None,
        }
        text = self.transcript
        for name in out:
            m = re.search(
                rf"(?im)^\s*{re.escape(name)}\s*[:=]\s*(YES|NO)\b",
                text,
            )
            if m:
                out[name] = m.group(1).upper()
                continue
            # fallback：粗判文內提到
            if name.lower() in text.lower():
                out[name] = "MENTIONED"
        return out


async def run_case(
    *,
    agent_name: str,
    command: str,
    args: list[str],
    profile_name: str,
    case: str,
    mcp_servers: list[McpServerRef],
    cwd: str,
) -> CaseResult:
    result = CaseResult(agent=agent_name, case=case)
    transcript: list[str] = []

    async def on_event(event) -> None:
        if isinstance(event, TextChunk):
            transcript.append(event.text)
            print(event.text, end="", flush=True)
        elif isinstance(event, ToolEvent):
            result.tools.append(f"{event.kind}:{event.title}")
            print(f"\n[tool {event.kind}] {event.title}", flush=True)

    async def on_permission(ask: PermissionAsk) -> bool:
        # spike：全放行，避免權限閘挡住工具可見性以外的行為。
        result.perms.append(f"{ask.kind}:{ask.title}")
        print(f"\n[permission allow] {ask.kind}:{ask.title}", flush=True)
        return True

    backend = AcpBackend(command, args, profile=get_profile(profile_name))
    print(
        f"\n=== {agent_name}/{case} cwd={cwd} "
        f"mcp_servers={[m.name for m in mcp_servers]} ===",
        flush=True,
    )
    try:
        session = await backend.open_session(
            cwd=cwd,
            mode=SessionMode.ASK,
            on_event=on_event,
            on_permission=on_permission,
            mcp_servers=mcp_servers,
        )
        print(f"\n=== opened session={session.session_id} ===", flush=True)
        finished: Finished = await session.prompt(MARKER_PROMPT)
        result.stop_reason = finished.stop_reason
        await session.close()
    except Exception as exc:  # noqa: BLE001
        result.error = f"{type(exc).__name__}: {exc}"
        print(f"\n=== FAILED {result.error} ===", flush=True)
    finally:
        await backend.aclose()

    result.transcript = "".join(transcript)
    return result


async def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--agent",
        choices=("cursor", "claude-code", "all"),
        default="all",
    )
    args = parser.parse_args()

    config = load(ROOT / "config.yaml")
    telebrain = McpServerRef(
        name=MCP_SERVER_NAME,
        url=config.mcp.url,
        token=config.mcp.token,
    )
    # 用專案根當 cwd，讓 Cursor 有機會讀 project／user mcp.json。
    cwd = str(ROOT)

    want = (
        ["cursor", "claude-code"]
        if args.agent == "all"
        else [args.agent]
    )
    cases = (
        ("empty", []),
        ("inject_telebrain", [telebrain]),
    )

    results: list[CaseResult] = []
    for name in want:
        agent = config.agents.get(name)
        if agent is None or not agent.enabled:
            print(f"skip {name}: missing or disabled")
            continue
        for case_name, servers in cases:
            results.append(
                await run_case(
                    agent_name=name,
                    command=agent.command,
                    args=list(agent.args),
                    profile_name=agent.profile,
                    case=case_name,
                    mcp_servers=servers,
                    cwd=cwd,
                )
            )

    print("\n\n========== SPIKE SUMMARY ==========")
    for r in results:
        vis = r.visibility()
        print(f"\n[{r.agent}/{r.case}]")
        if r.error:
            print(f"  ERROR {r.error}")
            continue
        print(f"  stop_reason={r.stop_reason}")
        print(f"  visibility={vis}")
        print(f"  tools={r.tools[:8]}")
        # 摘一句模板附近
        m = re.search(r"MCP_VISIBILITY:[\s\S]{0,200}", r.transcript)
        if m:
            print("  excerpt:")
            for line in m.group(0).splitlines()[:8]:
                print(f"    {line}")

    print(
        "\nInterpretation guide:\n"
        "- empty + notion YES → agent 自載 user-scope（至少 HTTP）有在做事\n"
        "- empty + notion NO → ACP 路徑基本看不到 user mcp.json（需 inject 或修 agent）\n"
        "- inject_telebrain + telebrain YES + notion YES → 附加（merge）\n"
        "- inject_telebrain + telebrain YES + notion NO（但 empty 時 notion YES）→ 覆寫\n"
        "- inject_telebrain + telebrain YES + notion NO（empty 也 NO）→ 無自載，只能靠 inject\n"
    )
    return 0


if __name__ == "__main__":
    # tempfile import kept for potential future isolated cwd spikes
    _ = tempfile
    raise SystemExit(asyncio.run(main()))
