"""把內建工具用 MCP 掛出去（D14：獨立行程）。

三道防線，缺一不可：
  1. 綁 127.0.0.1
  2. 每個請求驗 bearer token（compare_digest）
  3. 擋掉帶 Origin 標頭的請求——防 DNS rebinding，正常的 MCP client 不會帶
"""

from __future__ import annotations

import argparse
import functools
import logging
import secrets
from typing import Any, Callable

import uvicorn

# SDK 2.0：FastMCP 更名為 MCPServer；import 路徑變更，API 相同。
from mcp.server.mcpserver import MCPServer

from .. import logs
from ..config import Config, load
from ..db.userdata import UserDataStore
from .relay import RELAY_PATH, RelayRouter
from .tools import MCP_SERVER_NAME, TOOL_NAMES, Tools

log = logging.getLogger("telebrain.mcp")

# 供測試／呼叫端引用同一路徑常數。
__all__ = ["RELAY_PATH", "BearerAuth", "RelayRouter", "build_app", "build_mcp", "main"]


def build_mcp(tools: Tools) -> MCPServer:
    """名稱取自方法名、說明取自 docstring、參數 schema 取自 type hints。"""
    mcp = MCPServer(MCP_SERVER_NAME)
    for name in TOOL_NAMES:
        mcp.tool()(_logged(getattr(tools, name)))
    return mcp


def _logged(method: Callable) -> Callable:
    """記錄每次工具呼叫與回傳。

    functools.wraps 保留 __wrapped__；inspect.signature 走原函式，MCP schema 不變。
    """

    @functools.wraps(method)
    def wrapper(*args, **kwargs):
        log.info("← %s(%s)", method.__name__, _brief(kwargs or args))
        try:
            result = method(*args, **kwargs)
        except Exception:
            log.exception("→ %s 丟出例外", method.__name__)
            raise
        log.info("→ %s", _brief(result))
        return result

    return wrapper


def _brief(value: Any, limit: int = 200) -> str:
    text = str(value).replace("\n", " ")
    return text if len(text) <= limit else text[:limit] + "…"


class BearerAuth:
    """純 ASGI middleware。

    不緩衝請求主體（streamable HTTP）；lifespan 原樣通過。
    """

    def __init__(self, app: Callable, token: str) -> None:
        self._app = app
        self._expected = f"Bearer {token}".encode()

    async def __call__(self, scope: dict, receive: Callable, send: Callable) -> None:
        if scope["type"] != "http":
            await self._app(scope, receive, send)
            return

        headers = {k.lower(): v for k, v in scope.get("headers") or []}

        if b"origin" in headers:
            log.warning("擋下帶 Origin 的請求：%s", headers.get(b"origin"))
            await _deny(send, 403, "不接受帶 Origin 的請求")
            return

        if not secrets.compare_digest(headers.get(b"authorization", b""), self._expected):
            log.warning("擋下沒有正確 token 的請求：%s", scope.get("path"))
            await _deny(send, 401, "unauthorized")
            return

        await self._app(scope, receive, send)


async def _deny(send: Callable, status: int, message: str) -> None:
    body = message.encode("utf-8")
    await send(
        {
            "type": "http.response.start",
            "status": status,
            "headers": [
                (b"content-type", b"text/plain; charset=utf-8"),
                (b"content-length", str(len(body)).encode()),
            ],
        }
    )
    await send({"type": "http.response.body", "body": body})


def build_app(config: Config) -> Any:
    store = UserDataStore(config.database)
    tools = Tools(
        store=store,
        group_id=str(config.chat.group_id),
        agent_names=sorted(config.enabled_agents()),
        timezone=config.scheduler.timezone,
    )
    inner = RelayRouter(build_mcp(tools).streamable_http_app(), tools._relay)
    return BearerAuth(inner, config.mcp.token)


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(prog="telebrain-mcp")
    parser.add_argument("--config", default="config.yaml")
    parser.add_argument("-v", "--verbose", action="store_true")
    args = parser.parse_args(argv)

    logs.setup(args.verbose)
    config = load(args.config)
    log.info("MCP server 監聽 %s，工具：%s", config.mcp.url, list(TOOL_NAMES))
    uvicorn.run(
        build_app(config),
        host=config.mcp.host,
        port=config.mcp.port,
        log_level="warning",
    )


if __name__ == "__main__":
    main()
