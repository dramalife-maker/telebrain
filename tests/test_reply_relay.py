"""ReplyRelay 與內部 HTTP 路由。"""

from __future__ import annotations

import httpx
import pytest

from telebrain.mcp.relay import (
    RELAY_PATH,
    RelayRouter,
    ReplyRelay,
    normalize_thread_id,
)


@pytest.fixture
def relay():
    return ReplyRelay(max_entries=3)


class TestReplyRelay:
    def test_pop_回傳並清除(self, relay):
        relay.put("c1", "t1", "hello", "markdown")
        got = relay.pop("c1", "t1")
        assert got is not None
        assert got.text == "hello"
        assert got.format == "markdown"
        assert relay.pop("c1", "t1") is None

    def test_無資料回_None(self, relay):
        assert relay.pop("c1", None) is None

    def test_超過上限淘汰最舊(self, relay):
        relay.put("c1", None, "a", "plain")
        relay.put("c2", None, "b", "plain")
        relay.put("c3", None, "c", "plain")
        relay.put("c4", None, "d", "plain")
        assert len(relay) == 3
        assert relay.pop("c1", None) is None
        assert relay.pop("c2", None) is not None
        assert relay.pop("c4", None).text == "d"

    def test_thread_字面_None_或_1_正規成一般對話(self, relay):
        assert normalize_thread_id("None") is None
        assert normalize_thread_id("1") is None
        relay.put("c1", "None", "hi", "plain")
        assert relay.pop("c1", None).text == "hi"

    def test_精確_key_沒命中時回退同_chat_最新一筆(self, relay):
        """General 收訊但 agent 誤帶 topic id 時仍可送達。"""
        relay.put("c1", "174999", "晨報", "html")
        got = relay.pop("c1", None)
        assert got is not None
        assert got.text == "晨報"
        assert relay.pop("c1", "174999") is None



async def _asgi_get(app, path: str) -> httpx.Response:
    transport = httpx.ASGITransport(app=app)
    async with httpx.AsyncClient(
        transport=transport, base_url="http://test"
    ) as client:
        return await client.get(path)


@pytest.mark.asyncio
async def test_http_pop_回傳並清除():
    relay = ReplyRelay()
    relay.put("c1", "9", "msg", "html")
    app = RelayRouter(_noop_asgi, relay)
    resp = await _asgi_get(app, f"{RELAY_PATH}?chat_id=c1&thread_id=9")
    assert resp.status_code == 200
    assert resp.json() == {"text": "msg", "format": "html"}
    assert relay.pop("c1", "9") is None


@pytest.mark.asyncio
async def test_http_無資料回_no_pending_reply():
    app = RelayRouter(_noop_asgi, ReplyRelay())
    resp = await _asgi_get(app, f"{RELAY_PATH}?chat_id=c1")
    assert resp.status_code == 404
    assert resp.json() == {"error": "no_pending_reply"}


@pytest.mark.asyncio
async def test_http_空字串內容與無資料可區分():
    relay = ReplyRelay()
    relay.put("c1", None, "", "plain")
    app = RelayRouter(_noop_asgi, relay)
    resp = await _asgi_get(app, f"{RELAY_PATH}?chat_id=c1")
    assert resp.status_code == 200
    assert resp.json() == {"text": "", "format": "plain"}


async def _noop_asgi(scope, receive, send):
    body = b"mcp"
    await send(
        {
            "type": "http.response.start",
            "status": 200,
            "headers": [(b"content-length", b"3")],
        }
    )
    await send({"type": "http.response.body", "body": body})
