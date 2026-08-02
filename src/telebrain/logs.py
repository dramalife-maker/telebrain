"""Logging 設定。telebrain 與 MCP server 兩個進入點共用。"""

from __future__ import annotations

import logging
import sys

FORMAT = "%(asctime)s %(levelname)-7s %(name)-22s %(message)s"
DATEFMT = "%H:%M:%S"

# 這幾個在 DEBUG 下會把每個 HTTP 請求都印出來，淹掉自己的訊息。
_NOISY = ("httpx", "httpcore", "telegram", "urllib3", "asyncio", "uvicorn.access")


def setup(verbose: bool = False) -> None:
    logging.basicConfig(
        level=logging.DEBUG if verbose else logging.INFO,
        format=FORMAT,
        datefmt=DATEFMT,
        stream=sys.stderr,
        force=True,
    )
    noisy_level = logging.INFO if verbose else logging.WARNING
    for name in _NOISY:
        logging.getLogger(name).setLevel(noisy_level)
