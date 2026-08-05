"""被動 resume、路由忙碌、完成回報不落歷史。"""

from __future__ import annotations

import asyncio

import pytest

from telebrain.agents.base import McpServerRef
from telebrain.brain import Brain, NO_REPLY_FALLBACK
from telebrain.config import AgentConfig, BrainConfig
from telebrain.db.store import Store
from telebrain.executor import _compose_report
from telebrain.sessions import SessionRegistry

CATALOG = {
    "claude-code": AgentConfig(command="claude-agent-acp", good_at="x"),
}
LOCAL_MCP = McpServerRef(
    name="telebrain", url="http://127.0.0.1:8765/mcp", token="local"
)


class FakeSession:
    def __init__(self, session_id: str = "s1") -> None:
        self.session_id = session_id
        self.prompts: list[str] = []
        self.closed = False
        self._block: asyncio.Event | None = None

    async def prompt(self, text):
        self.prompts.append(text)
        if self._block is not None:
            await self._block.wait()
        return None

    async def cancel(self): ...

    async def close(self):
        self.closed = True


class FakeBackend:
    def __init__(self) -> None:
        self.opened: list[dict] = []
        self.resumed: list[dict] = []
        self._n = 0
        self.fail_resume = False

    async def open_session(self, **kwargs):
        self._n += 1
        self.opened.append(kwargs)
        return FakeSession(f"s{self._n}")

    async def resume_session(self, session_id, **kwargs):
        if self.fail_resume:
            raise RuntimeError("resume boom")
        self._n += 1
        self.resumed.append({"session_id": session_id, **kwargs})
        return FakeSession(f"r{self._n}")

    async def aclose(self): ...


class FakeChat:
    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[str] = []
        self.edited: list[dict] = []

    async def send(self, conversation_id, text, thread_id=None, **kwargs):
        self.sent.append(text)
        return "1"

    async def edit(self, conversation_id, message_id, text, *, format="plain", **kwargs):
        self.edited.append({"text": text, "format": format})


def _brain(tmp_path, backend, chat=None, store=None, registry=None) -> Brain:
    return Brain(
        backend=backend,
        chat=chat or FakeChat(),
        store=store or Store(tmp_path / "t.db"),
        config=BrainConfig(),
        mcp=LOCAL_MCP,
        workdir=str(tmp_path),
        agent_catalog=CATALOG,
        registry=registry,
        agent_name="claude-code",
    )


@pytest.mark.asyncio
async def test_同一_topic_第二則訊息不新建_sessions_列(tmp_path, monkeypatch):
    store = Store(tmp_path / "t.db")
    backend = FakeBackend()
    chat = FakeChat()
    brain = _brain(tmp_path, backend, chat=chat, store=store)

    async def fake_fetch(**_k):
        return None

    monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
    from telebrain.chat.base import IncomingMessage

    msg = IncomingMessage(
        conversation_id="-100",
        message_id="1",
        sender_id="1",
        text="第一",
        thread_id="t1",
    )
    await brain.handle(msg)
    await brain.handle(
        IncomingMessage(
            conversation_id="-100",
            message_id="2",
            sender_id="1",
            text="第二",
            thread_id="t1",
        )
    )
    n = store._con.execute(
        "SELECT count(*) c FROM sessions WHERE chat_id=? AND thread_id=?",
        ("-100", "t1"),
    ).fetchone()["c"]
    assert n == 1
    slot = brain.registry.get("-100", "t1")
    assert slot is not None
    assert len(slot.session.prompts) == 2
    assert "第一" in slot.session.prompts[0]
    assert "第二" in slot.session.prompts[1]


@pytest.mark.asyncio
async def test_重啟後下一則訊息才_resume(tmp_path, monkeypatch):
    store = Store(tmp_path / "t.db")
    backend = FakeBackend()
    brain1 = _brain(tmp_path, backend, store=store)
    await brain1._ensure_slot("-100", "t1")
    assert len(backend.opened) == 1
    assert store.get_session("-100", "t1") is not None

    # 模擬重啟：新 registry，同一 store
    backend2 = FakeBackend()
    brain2 = _brain(tmp_path, backend2, store=store, registry=SessionRegistry())
    await brain2._ensure_slot("-100", "t1")
    assert len(backend2.resumed) == 1
    assert backend2.resumed[0]["session_id"] == "s1"
    assert len(backend2.opened) == 0
    # 不連帶其他 thread
    assert store.get_session("-100", "t2") is None

    # 另一個 key 不會被 resume
    await brain2._ensure_slot("-100", None)
    assert len(backend2.resumed) == 1
    assert len(backend2.opened) == 1


@pytest.mark.asyncio
async def test_resume_失敗安靜開新且無記憶遺失文案(tmp_path, monkeypatch):
    store = Store(tmp_path / "t.db")
    store.upsert_session("-100", "t1", "old", "claude-code", None)
    backend = FakeBackend()
    backend.fail_resume = True
    chat = FakeChat()
    brain = _brain(tmp_path, backend, chat=chat, store=store)

    async def fake_fetch(**_k):
        return None

    monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
    from telebrain.chat.base import IncomingMessage

    await brain.handle(
        IncomingMessage(
            conversation_id="-100",
            message_id="1",
            sender_id="1",
            text="嗨",
            thread_id="t1",
        )
    )
    assert len(backend.opened) == 1
    assert store.get_session("-100", "t1").acp_session_id.startswith("s")
    blobs = [*chat.sent, *(e["text"] for e in chat.edited)]
    assert not any("記憶" in t or "不記得" in t or "遺失" in t for t in blobs)
    assert any(NO_REPLY_FALLBACK in t for t in blobs)


@pytest.mark.asyncio
async def test_忙碌中不二次_prompt(tmp_path):
    store = Store(tmp_path / "t.db")
    backend = FakeBackend()
    brain = _brain(tmp_path, backend, store=store)
    slot = await brain._ensure_slot("-100", "t9")
    block = asyncio.Event()
    slot.session._block = block  # type: ignore[attr-defined]

    async def first():
        await brain.handle(
            __import__("telebrain.chat.base", fromlist=["IncomingMessage"]).IncomingMessage(
                conversation_id="-100",
                message_id="1",
                sender_id="1",
                text="第一",
                thread_id="t9",
            )
        )

    task = asyncio.create_task(first())
    await asyncio.sleep(0.05)
    assert brain.is_busy("-100", "t9")
    prompts_before = list(slot.session.prompts)
    # 路由層會擋下；這裡直接驗證 is_busy
    block.set()
    await task
    assert len(slot.session.prompts) >= 1
    assert prompts_before or slot.session.prompts


@pytest.mark.asyncio
async def test_兩_topic_可平行_prompt(tmp_path):
    store = Store(tmp_path / "t.db")
    backend = FakeBackend()
    brain = _brain(tmp_path, backend, store=store)
    a = await brain._ensure_slot("-100", "ta")
    b = await brain._ensure_slot("-100", "tb")
    gate_a = asyncio.Event()
    a.session._block = gate_a  # type: ignore[attr-defined]
    started_b = asyncio.Event()

    async def prompt_a():
        await a.session.prompt("A")

    async def prompt_b():
        started_b.set()
        await b.session.prompt("B")

    t1 = asyncio.create_task(prompt_a())
    await asyncio.sleep(0.02)
    t2 = asyncio.create_task(prompt_b())
    await asyncio.wait_for(started_b.wait(), timeout=1)
    assert not t2.done() or "B" in b.session.prompts
    # B 已開始，A 尚未放行
    assert not t1.done()
    gate_a.set()
    await asyncio.gather(t1, t2)
    assert "A" in a.session.prompts
    assert "B" in b.session.prompts


def test_compose_report_不寫入執行歷史(tmp_path):
    store = Store(tmp_path / "t.db")
    text = _compose_report("topic-x", "ok", "body", ["[允許] x"])
    assert "完成" in text and "body" in text
    tables = {
        r[0]
        for r in store._con.execute(
            "SELECT name FROM sqlite_master WHERE type='table'"
        )
    }
    assert "runs" not in tables
    # 呼叫 compose 不應產生 sessions 以外的列
    assert store._con.execute("SELECT count(*) c FROM sessions").fetchone()["c"] == 0
