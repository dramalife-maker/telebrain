"""send_message 用的 memory relay：process 內、不落 DB。"""

from __future__ import annotations

import json
import threading
from collections import OrderedDict
from dataclasses import dataclass
from typing import Any, Callable, Literal
from urllib.parse import parse_qs, urlencode

import httpx

ReplyFormat = Literal["plain", "markdown", "html"]

ALLOWED_FORMATS: frozenset[str] = frozenset({"plain", "markdown", "html"})
MAX_RELAY_ENTRIES = 256
RELAY_PATH = "/internal/reply-relay"

RelayKey = tuple[str, str | None]


def normalize_thread_id(thread_id: str | None) -> str | None:
    """正規化 send_message / relay 用的 thread_id。

    空字串、字面 'None'/'null'、Forum General 的 '1' 皆視為一般對話（None）。
    """
    if thread_id is None:
        return None
    text = thread_id.strip()
    if not text or text.lower() in {"none", "null"} or text == "1":
        return None
    return text


@dataclass(frozen=True, slots=True)
class RelayedReply:
    text: str
    format: ReplyFormat


class ReplyRelay:
    """以 (chat_id, thread_id) 為 key 的待送回覆字典；超過上限淘汰最舊未取值項目。"""

    def __init__(self, *, max_entries: int = MAX_RELAY_ENTRIES) -> None:
        self._max = max_entries
        self._lock = threading.Lock()
        self._entries: OrderedDict[RelayKey, RelayedReply] = OrderedDict()

    def put(
        self, chat_id: str, thread_id: str | None, text: str, format: ReplyFormat
    ) -> None:
        key: RelayKey = (chat_id, normalize_thread_id(thread_id))
        with self._lock:
            if key in self._entries:
                del self._entries[key]
            elif len(self._entries) >= self._max:
                self._entries.popitem(last=False)
            self._entries[key] = RelayedReply(text=text, format=format)

    def pop(self, chat_id: str, thread_id: str | None) -> RelayedReply | None:
        """先對精確 (chat_id, thread_id)；沒命中則取同 chat 最新一筆。

        Agent 常把錯誤 thread_id（例如舊 topic）寫進 send_message，
        而使用者其實在一般對話；嚴格精確匹配會整輪落到「沒有回應」。
        """
        key: RelayKey = (chat_id, normalize_thread_id(thread_id))
        with self._lock:
            hit = self._entries.pop(key, None)
            if hit is not None:
                return hit
            for candidate in reversed(self._entries):
                if candidate[0] == chat_id:
                    return self._entries.pop(candidate)
            return None

    def __len__(self) -> int:
        with self._lock:
            return len(self._entries)


class RelayRouter:
    """HTTP GET /internal/reply-relay?chat_id=&thread_id= → pop relay；其餘轉下游 ASGI app。"""

    def __init__(self, mcp_app: Callable, relay: ReplyRelay) -> None:
        self._mcp = mcp_app
        self._relay = relay

    async def __call__(self, scope: dict, receive: Callable, send: Callable) -> None:
        if scope["type"] == "http" and scope.get("path") == RELAY_PATH:
            await self._handle_relay(scope, send)
            return
        await self._mcp(scope, receive, send)

    async def _handle_relay(self, scope: dict, send: Callable) -> None:
        if scope.get("method") != "GET":
            await _json_response(send, 405, {"error": "method_not_allowed"})
            return
        qs = parse_qs(scope.get("query_string", b"").decode())
        chat_ids = qs.get("chat_id") or []
        if not chat_ids or not chat_ids[0]:
            await _json_response(send, 400, {"error": "chat_id_required"})
            return
        chat_id = chat_ids[0]
        thread_vals = qs.get("thread_id") or []
        if not thread_vals:
            thread_id: str | None = None
        else:
            thread_id = normalize_thread_id(thread_vals[0])
        reply = self._relay.pop(chat_id, thread_id)
        if reply is None:
            await _json_response(send, 404, {"error": "no_pending_reply"})
            return
        await _json_response(
            send, 200, {"text": reply.text, "format": reply.format}
        )


async def _json_response(send: Callable, status: int, payload: dict[str, Any]) -> None:
    body = json.dumps(payload).encode("utf-8")
    await send(
        {
            "type": "http.response.start",
            "status": status,
            "headers": [
                (b"content-type", b"application/json; charset=utf-8"),
                (b"content-length", str(len(body)).encode()),
            ],
        }
    )
    await send({"type": "http.response.body", "body": body})


async def fetch_relayed_reply(
    *,
    base_url: str,
    token: str,
    chat_id: str,
    thread_id: str | None,
) -> RelayedReply | None:
    """從 telebrain-mcp 的內部 relay 路由 pop 一筆待送回覆。

    base_url：`http://host:port`（不含 /mcp）。查無資料回 None。
    """
    params = {"chat_id": chat_id}
    if thread_id is not None:
        params["thread_id"] = thread_id
    url = f"{base_url.rstrip('/')}{RELAY_PATH}?{urlencode(params)}"
    async with httpx.AsyncClient() as client:
        resp = await client.get(
            url, headers={"Authorization": f"Bearer {token}"}, timeout=5.0
        )
    if resp.status_code == 404:
        return None
    resp.raise_for_status()
    data = resp.json()
    return RelayedReply(text=data["text"], format=data["format"])
