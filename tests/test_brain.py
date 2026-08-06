"""大腦的開場說明。

驗證 briefing 內容與工具／dispatch 參數一致。
"""

import asyncio

import pytest

from telebrain.agents.base import McpServerRef, PermissionAsk, TextChunk
from telebrain.brain import (
    NOTION_ALLOWED_TOOLS,
    NOTION_REPORTER_NAME,
    Brain,
    NO_REPLY_FALLBACK,
    _briefing,
    notion_qualified_name,
)
from telebrain.config import AgentConfig, BrainConfig
from telebrain.db.store import Store
from telebrain.mcp.tools import MCP_SERVER_NAME, permission_titles, qualified_name

CATALOG = {
    "claude-code": AgentConfig(command="claude-agent-acp", good_at="重構、寫測試"),
    "gemini": AgentConfig(command="gemini", args=["--experimental-acp"], enabled=False),
}

LOCAL_MCP = McpServerRef(name="telebrain", url="http://127.0.0.1:8765/mcp", token="local")
NOTION_MCP = McpServerRef(
    name=NOTION_REPORTER_NAME,
    url="https://notion.example/mcp",
    token="notion-token",
)


class TestBriefing:
    def test_列的是_config_鍵名不是執行檔名稱(self):
        """briefing 列出 config 鍵名，不含 command。"""
        text = _briefing(CATALOG)
        assert "claude-code：重構、寫測試" in text
        assert "claude-agent-acp" not in text

    def test_停用的_agent_不出現(self):
        assert "gemini" not in _briefing(CATALOG)

    def test_有講清楚註冊專案要走提議與確認(self):
        """briefing 提及 project_propose 與唯讀。"""
        text = _briefing(CATALOG)
        assert "project_propose" in text
        assert "唯讀" in text

    def test_有講清楚用_send_message_回覆(self):
        text = _briefing(CATALOG)
        assert "send_message" in text
        assert "resume_run" not in text
        assert "dispatch" not in text

    def test_未啟用_notion_時不提_notion_reporter(self):
        text = _briefing(CATALOG, notion_enabled=False)
        assert "notion-reporter" not in text
        assert "create_task" not in text

    def test_啟用_notion_時有分流準則(self):
        """工作→create_task、個人→mytodo_add、不確定先問。"""
        text = _briefing(CATALOG, notion_enabled=True)
        assert "notion-reporter" in text
        assert "create_task" in text
        assert "mytodo_add" in text
        assert "既有 todo_add" not in text
        assert "呼叫 todo_add" not in text
        assert "客戶" in text or "會議" in text
        assert "問" in text


@pytest.fixture
def brain(tmp_path):
    return Brain(
        backend=None,
        chat=None,
        store=Store(tmp_path / "t.db"),
        config=BrainConfig(),
        mcp=LOCAL_MCP,
        workdir=str(tmp_path),
        agent_catalog=CATALOG,
    )


@pytest.fixture
def brain_with_notion(tmp_path):
    return Brain(
        backend=None,
        chat=None,
        store=Store(tmp_path / "t.db"),
        config=BrainConfig(),
        mcp=LOCAL_MCP,
        notion_mcp=NOTION_MCP,
        workdir=str(tmp_path),
        agent_catalog=CATALOG,
    )


def ask(title: str, kind: str = "other", command: str | None = None) -> PermissionAsk:
    return PermissionAsk(kind=kind, title=title, command=command)


class FakeSession:
    def __init__(
        self, session_id: str = "s1", *, on_event=None, backend=None
    ) -> None:
        self.session_id = session_id
        self.prompts: list[str] = []
        self.closed = False
        self.cancel_calls = 0
        self._on_event = on_event
        self._backend = backend
        self.stream_chunks: list[str] = []

    async def prompt(self, text):
        self.prompts.append(text)
        if self._on_event is not None:
            for chunk in self.stream_chunks:
                await self._on_event(TextChunk(text=chunk))
        return None

    async def cancel(self):
        self.cancel_calls += 1

    async def close(self):
        self.closed = True
        if self._backend is not None:
            self._backend.closed_ids.add(self.session_id)


class BlockingFakeSession(FakeSession):
    """prompt() 卡住直到 cancel() 放行。"""

    def __init__(self, session_id: str = "s1", *, on_event=None, backend=None) -> None:
        super().__init__(session_id=session_id, on_event=on_event, backend=backend)
        self.prompt_started = asyncio.Event()
        self._release = asyncio.Event()

    async def prompt(self, text):
        self.prompts.append(text)
        self.prompt_started.set()
        await self._release.wait()
        return None

    async def cancel(self):
        await super().cancel()
        self._release.set()


class FakeBackend:
    def __init__(
        self,
        fail: Exception | None = None,
        *,
        extract_reply: str | None = None,
        extract_fail: Exception | None = None,
    ) -> None:
        self.fail = fail
        self.extract_reply = extract_reply
        self.extract_fail = extract_fail
        self.session = FakeSession(backend=self)
        self.opened: list[dict] = []
        self.resumed: list[dict] = []
        self.closed_ids: set[str] = set()
        self._n = 0

    async def open_session(self, **kwargs):
        from telebrain.agents.base import SessionMode

        if kwargs.get("mode") is SessionMode.PLAN:
            if self.extract_fail is not None:
                raise self.extract_fail
            self._n += 1
            session = FakeSession(
                session_id=f"plan{self._n}",
                on_event=kwargs.get("on_event"),
                backend=self,
            )
            if self.extract_reply is not None:
                session.stream_chunks = [self.extract_reply]
            self.opened.append(kwargs)
            self.session = session
            return session
        if self.fail:
            raise self.fail
        self._n += 1
        self.session = FakeSession(
            session_id=f"s{self._n}",
            on_event=kwargs.get("on_event"),
            backend=self,
        )
        self.opened.append(kwargs)
        return self.session

    async def resume_session(self, session_id, **kwargs):
        if session_id in self.closed_ids:
            raise RuntimeError(f"session {session_id} already closed")
        if self.fail:
            raise self.fail
        self._n += 1
        self.session = FakeSession(
            session_id=f"r{self._n}",
            on_event=kwargs.get("on_event"),
            backend=self,
        )
        self.resumed.append({"session_id": session_id, **kwargs})
        return self.session

    async def aclose(self): ...


def _insert_project(
    store: Store,
    *,
    name: str,
    path: str,
    writable: int = 0,
    description: str = "",
    aliases: str = "[]",
) -> int:
    cur = store._con.execute(
        "INSERT INTO projects (name, path, writable, description, aliases)"
        " VALUES (?, ?, ?, ?, ?)",
        (name, path, writable, description, aliases),
    )
    return int(cur.lastrowid)


class FakeChat:
    max_message_length = 4096

    def __init__(self, *, fail_edit: bool = False) -> None:
        self.sent: list[str] = []
        self.edited: list[dict] = []
        self.events: list[tuple[str, str]] = []
        self._fail_edit = fail_edit

    async def send(self, conversation_id, text, thread_id=None, **kwargs):
        self.sent.append(text)
        self.events.append(("send", text))
        return "placeholder1"

    async def edit(self, conversation_id, message_id, text, *, format="plain", **kwargs):
        if self._fail_edit:
            raise RuntimeError("Message is not modified")
        self.edited.append({"text": text, "format": format})
        self.events.append(("edit", text))


class TestHandle:
    """handle() 收尾改走 relay；edit 失敗不該讓整輪炸掉。"""

    def _brain(self, tmp_path, chat) -> Brain:
        return Brain(
            backend=FakeBackend(),
            chat=chat,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )

    async def test_最後一次_edit_失敗不會讓整輪處理出錯(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage

        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat(fail_edit=True)
        brain = self._brain(tmp_path, chat)
        msg = IncomingMessage(
            conversation_id="-100", message_id="1", sender_id="1", text="嗨"
        )
        await brain.handle(msg)

    async def test_有_relay_內容時套用格式(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage
        from telebrain.mcp.relay import RelayedReply

        async def fake_fetch(**_k):
            return RelayedReply(text="你好", format="markdown")

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat(fail_edit=False)
        brain = self._brain(tmp_path, chat)
        msg = IncomingMessage(
            conversation_id="-100", message_id="1", sender_id="1", text="嗨"
        )
        await brain.handle(msg)
        assert chat.edited[-1]["text"] == "你好"
        assert chat.edited[-1]["format"] == "markdown"

    async def test_無_relay_時送固定_fallback(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage

        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        brain = self._brain(tmp_path, chat)
        msg = IncomingMessage(
            conversation_id="-100", message_id="1", sender_id="1", text="嗨"
        )
        await brain.handle(msg)
        assert chat.edited[-1]["text"] == NO_REPLY_FALLBACK

    async def test_無_relay_有串流文字時當作回覆(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage

        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=chat,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.open_thread_session("-100", "250")
        slot = brain.registry.get("-100", "250")
        assert slot is not None
        slot.session.stream_chunks = ["碼/配置？\n", "請告訴我你具體想達成什麼目標。"]
        await brain.handle(
            IncomingMessage(
                conversation_id="-100",
                message_id="1",
                sender_id="1",
                text="嗨",
                thread_id="250",
            )
        )
        assert chat.edited[-1]["text"] == "碼/配置？\n請告訴我你具體想達成什麼目標。"
        assert chat.edited[-1]["format"] == "plain"

    async def test_有_relay_時優先於串流文字(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage
        from telebrain.mcp.relay import RelayedReply

        async def fake_fetch(**_k):
            return RelayedReply(text="來自工具", format="html")

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=chat,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.open_thread_session("-100", "250")
        slot = brain.registry.get("-100", "250")
        assert slot is not None
        slot.session.stream_chunks = ["不該出現"]
        await brain.handle(
            IncomingMessage(
                conversation_id="-100",
                message_id="1",
                sender_id="1",
                text="嗨",
                thread_id="250",
            )
        )
        assert chat.edited[-1]["text"] == "來自工具"
        assert chat.edited[-1]["format"] == "html"

    async def test_送給_agent_的_prompt_前面帶著來源標記(self, tmp_path, monkeypatch):
        from telebrain.chat.base import IncomingMessage

        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        brain = self._brain(tmp_path, chat)
        msg = IncomingMessage(
            conversation_id="-100", message_id="1", sender_id="1", text="嗨",
            thread_id="42",
        )
        await brain.handle(msg)

        slot = brain.registry.get("-100", "42")
        assert slot is not None
        prompted = slot.session.prompts[-1]
        assert prompted.startswith("[chat_id=-100 thread=42]\n")
        assert prompted.endswith("嗨")
        assert chat.edited


class TestReloadSession:
    """Brain.reload_session：只重載指定 (chat_id, thread_id)。"""

    def _brain(self, tmp_path, backend):
        return Brain(
            backend=backend,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )

    async def test_已有_session_時關掉再開(self, tmp_path):
        """GIVEN old-1 open; WHEN reload; THEN old closed, new id, success text."""
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        await brain._ensure_slot("-100", None)
        old = brain.registry.get("-100", None).session
        assert old.session_id == "s1"

        reply = await brain.reload_session("-100", None)

        assert old.closed is True
        new = brain.registry.get("-100", None).session
        assert new.session_id == "s2"
        assert "已重載" in reply
        assert any("telebrain 的協調者" in p for p in new.prompts)

    async def test_尚無_session_仍成功開新(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)

        reply = await brain.reload_session("-100", None)

        assert len(backend.opened) == 1
        assert brain.registry.get("-100", None).session.session_id == "s1"
        assert "已重載" in reply
        assert any(
            "telebrain 的協調者" in p
            for p in brain.registry.get("-100", None).session.prompts
        )

    async def test_只影響下指令的_chat_thread(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        await brain._ensure_slot("-100", None)
        await brain._ensure_slot("-200", None)
        other = brain.registry.get("-200", None).session

        await brain.reload_session("-100", None)

        assert brain.registry.get("-200", None).session is other
        assert not other.closed

    async def test_開不起來回錯誤摘要(self, tmp_path):
        backend = FakeBackend(fail=RuntimeError("boom"))
        brain = self._brain(tmp_path, backend)

        reply = await brain.reload_session("-100", None)

        assert "錯誤" in reply or "boom" in reply
        assert "已重載" not in reply
        assert brain.registry.get("-100", None) is None

    async def test_忙碌時先_cancel_並等鎖釋放(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        await brain._ensure_slot("-100", None)
        slot = brain.registry.get("-100", None)
        old = slot.session
        await slot.lock.acquire()
        order: list[str] = []

        async def hold_then_release() -> None:
            for _ in range(200):
                if old.cancel_calls:
                    break
                await asyncio.sleep(0.01)
            else:
                order.append("cancel_missing")
                slot.lock.release()
                return
            order.append("cancel_seen")
            await asyncio.sleep(0.05)
            order.append("releasing_lock")
            slot.lock.release()

        orig_close = old.close

        async def tracked_close() -> None:
            order.append("close")
            await orig_close()

        old.close = tracked_close  # type: ignore[method-assign]
        holder = asyncio.create_task(hold_then_release())
        reply = await brain.reload_session("-100", None)
        order.append("reload_returned")
        await holder

        assert old.cancel_calls == 1
        assert "cancel_missing" not in order
        assert order.index("cancel_seen") < order.index("releasing_lock")
        assert order.index("releasing_lock") < order.index("close")
        assert order.index("close") < order.index("reload_returned")
        assert "已重載" in reply

    async def test_取消中的_handle_先收尾且無殘留錯誤(self, tmp_path, monkeypatch):
        """cancel 後舊 handle 的 edit 在 reload 回傳確認前完成，且無「大腦出錯」。"""
        from telebrain.chat.base import IncomingMessage

        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=chat,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain._ensure_slot("-100", None)
        slot = brain.registry.get("-100", None)
        blocking = BlockingFakeSession(
            session_id=slot.session.session_id, backend=backend
        )
        slot.session = blocking

        handle_task = asyncio.create_task(
            brain.handle(
                IncomingMessage(
                    conversation_id="-100",
                    message_id="1",
                    sender_id="1",
                    text="嗨",
                )
            )
        )
        await asyncio.wait_for(blocking.prompt_started.wait(), timeout=2.0)

        reply = await brain.reload_session("-100", None)
        assert chat.edited, "placeholder edit must finish before reload returns"
        assert all("大腦出錯" not in e["text"] for e in chat.edited)
        assert all("大腦出錯" not in t for t in chat.sent)
        assert "已重載" in reply
        assert blocking.cancel_calls == 1

        await handle_task
        assert all("大腦出錯" not in e["text"] for e in chat.edited)

    async def test_reset_保留_project_綁定(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(proj_path), writable=1
        )
        project = brain._store.get_project(pid)
        await brain.open_thread_session("-100", "tid-1", project=project)

        await brain.reload_session("-100", "tid-1")

        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.project_id == pid
        assert backend.opened[-1]["cwd"] == str(proj_path)

    async def test_reset_即使可_resume_也強制開新並送最新專案_system_prompt(
        self, tmp_path, monkeypatch
    ):
        """agent 若仍能 resume 舊 id，/reset 仍必須開新並重送目前 projects.system_prompt。"""
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(proj_path), writable=1
        )
        brain._store._con.execute(
            "UPDATE projects SET system_prompt = ? WHERE id = ?",
            ("舊指示", pid),
        )
        project = brain._store.get_project(pid)
        await brain.open_thread_session("-100", "tid-1", project=project)
        assert "舊指示" in brain.registry.get("-100", "tid-1").session.prompts

        brain._store._con.execute(
            "UPDATE projects SET system_prompt = ? WHERE id = ?",
            ("新指示", pid),
        )

        async def always_resume(session_id, **kwargs):
            backend._n += 1
            session = FakeSession(
                session_id=f"r{backend._n}",
                on_event=kwargs.get("on_event"),
                backend=backend,
            )
            backend.session = session
            backend.resumed.append({"session_id": session_id, **kwargs})
            return session

        monkeypatch.setattr(backend, "resume_session", always_resume)

        await brain.reload_session("-100", "tid-1")

        new = brain.registry.get("-100", "tid-1").session
        assert backend.resumed == []
        assert "新指示" in new.prompts
        assert "舊指示" not in new.prompts

    async def test_reset_保留非預設_agent(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = Brain(
            backend=default,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="brain-model", effort="brain-effort"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default, "cursor": cursor},
        )
        await brain.open_thread_session("-100", "tid-1", agent_name="cursor")

        await brain.reload_session("-100", "tid-1")

        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.agent == "cursor"
        assert cursor.opened[-1]["model"] == "sonnet"
        assert cursor.opened[-1]["effort"] == "high"


class TestStart:
    """start() 驗證可開 session；不寫入登記表。"""

    async def test_啟動時就開_session_驗證設定(self, tmp_path):
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="haiku"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.start()

        assert len(backend.opened) == 1
        assert backend.opened[0]["model"] == "haiku"
        assert len(backend.resumed) == 0
        assert len(brain.registry) == 0
        assert backend.session.closed

    async def test_開不起來就往外丟(self, tmp_path):
        brain = Brain(
            backend=FakeBackend(fail=RuntimeError("agent 拒絕了設定 effort='low'")),
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        with pytest.raises(RuntimeError, match="effort"):
            await brain.start()

    async def test_未啟用_notion_時只掛一個_mcp(self, tmp_path):
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.start()
        servers = backend.opened[0]["mcp_servers"]
        assert len(servers) == 1
        assert servers[0] is LOCAL_MCP
        assert len(brain.registry) == 0

    async def test_啟用_notion_時掛兩個_mcp(self, tmp_path):
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            notion_mcp=NOTION_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.start()
        servers = backend.opened[0]["mcp_servers"]
        assert len(servers) == 2
        assert servers[0] is LOCAL_MCP
        assert servers[1] is NOTION_MCP
        assert servers[1].name == NOTION_REPORTER_NAME
        assert len(brain.registry) == 0


class TestPermissionTitles:
    """MCP tool title 由 (server, tool) 展開成多種 agent 回報形態。"""

    def test_project_list_含_claude_cursor_與_kiro_形態(self):
        titles = permission_titles(MCP_SERVER_NAME, "project_list")
        assert "mcp__telebrain__project_list" in titles
        assert "telebrain-project_list: project_list" in titles
        assert "telebrain-project_list" in titles
        assert "Running: @telebrain/project_list" in titles
        assert "@telebrain/project_list" in titles
        assert "project_list" in titles

    def test_無關字串不在集合內(self):
        titles = permission_titles(MCP_SERVER_NAME, "project_list")
        assert "mcp__evil__project_list" not in titles
        assert "telebrain-unknown: unknown" not in titles
        assert "Running: @telebrain/unknown" not in titles
        assert "Bash" not in titles


class TestGate:
    """大腦權限閘門：白名單 MCP 工具放行，其餘拒絕。"""

    async def test_放行自己的_mcp_工具(self, brain):
        """白名單內工具回 True。"""
        for tool in ("mytodo_add", "project_list", "send_message"):
            assert await brain._gate(ask(qualified_name(tool))) is True

    async def test_放行_cursor_形態的_telebrain_title(self, brain):
        assert await brain._gate(ask("telebrain-mytodo_list: mytodo_list")) is True
        assert await brain._gate(ask("telebrain-send_message: send_message")) is True

    @pytest.mark.parametrize(
        "kind,title,allowed",
        [
            ("", "Running: @telebrain/project_list", True),
            ("other", "Running: @telebrain/project_list", True),
            ("other", "mcp__telebrain__project_list", True),
            ("other", "telebrain-project_list: project_list", True),
            ("other", "Running: @telebrain/mytodo_list", True),
            ("other", "mcp__evil__project_list", False),
            ("", "Running: @telebrain/unknown", False),
        ],
    )
    async def test_kiro_形態與空_kind_依白名單決策(self, brain, kind, title, allowed):
        """title 命中白名單即放行，不強制 kind == other。"""
        assert await brain._gate(ask(title, kind=kind)) is allowed

    @pytest.mark.parametrize(
        "title",
        [
            "Bash",
            "Read",
            "mcp__other__mytodo_add",          # 別人掛的同名工具
            "mcp__telebrain__project_add",   # 不存在的工具，名字裝得像
            "mcp__telebrain__",
            "mcp__evil__mytodo_list",
            "telebrain-unknown: unknown",
            "",
        ],
    )
    async def test_其餘一律拒絕(self, brain, title):
        """非精確白名單標題一律拒絕。"""
        assert await brain._gate(ask(title)) is False

    async def test_越權嘗試會留下紀錄(self, brain):
        """拒絕時寫入 audit_log 稽核紀錄。"""
        await brain._gate(ask("Bash", kind="execute", command="rm -rf /"))
        rows = brain._store.recent_audit_log()
        assert any("rm -rf /" in r["content"] for r in rows)

    async def test_放行的不會被記成越權(self, brain):
        await brain._gate(ask(qualified_name("mytodo_add")))
        assert brain._store.recent_audit_log() == []

    async def test_未啟用時白名單不含_notion_工具(self, brain):
        for tool in NOTION_ALLOWED_TOOLS:
            assert notion_qualified_name(tool) not in brain._allowed_titles
            assert await brain._gate(ask(notion_qualified_name(tool))) is False

    async def test_啟用時白名單含五個_notion_工具(self, brain_with_notion):
        for tool in NOTION_ALLOWED_TOOLS:
            title = notion_qualified_name(tool)
            assert title in brain_with_notion._allowed_titles
            assert await brain_with_notion._gate(ask(title)) is True

    async def test_啟用時放行_cursor_形態的_notion_title(self, brain_with_notion):
        assert (
            await brain_with_notion._gate(
                ask(f"{NOTION_REPORTER_NAME}-create_task: create_task")
            )
            is True
        )

    async def test_啟用時仍擋下_update_task(self, brain_with_notion):
        """白名單外的 notion-reporter 工具（如 update_task）被 _gate 阻擋。"""
        title = notion_qualified_name("update_task")
        assert await brain_with_notion._gate(ask(title)) is False
        rows = brain_with_notion._store.recent_audit_log()
        assert any("越權被拒" in r["content"] for r in rows)

    async def test_啟用時仍擋下_get_task(self, brain_with_notion):
        assert await brain_with_notion._gate(ask(notion_qualified_name("get_task"))) is False


class TestGateBypass:
    """非 MCP kind（execute/edit 等）依全域 bypass 值放行或拒絕；MCP 工具白名單不受影響。"""

    def _brain(self, tmp_path, *, bypass: bool) -> Brain:
        return Brain(
            backend=None,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
            bypass_source=lambda: bypass,
        )

    async def test_bypass_開啟時非_mcp_動作放行(self, tmp_path):
        brain = self._brain(tmp_path, bypass=True)
        assert await brain._gate(ask("Bash", kind="execute", command="rm -rf /")) is True

    async def test_bypass_關閉時非_mcp_動作仍拒絕(self, tmp_path):
        brain = self._brain(tmp_path, bypass=False)
        assert await brain._gate(ask("Bash", kind="execute", command="rm -rf /")) is False

    async def test_bypass_開啟時仍記錄拒絕以外的行為不影響白名單外_mcp_工具(self, tmp_path):
        """kind="other" 的 MCP 工具，即使 bypass 開著，白名單外的工具仍被拒絕。"""
        brain = self._brain(tmp_path, bypass=True)
        assert await brain._gate(ask("mcp__telebrain__project_add")) is False

    async def test_bypass_開啟時白名單內的_mcp_工具照常放行(self, tmp_path):
        brain = self._brain(tmp_path, bypass=True)
        assert await brain._gate(ask(qualified_name("mytodo_add"))) is True

    async def test_未設定_bypass_來源時預設等同關閉(self, brain):
        """既有 fixture 不帶 bypass_source，行為跟 bypass=False 一致（向後相容）。"""
        assert await brain._gate(ask("Bash", kind="execute", command="rm -rf /")) is False


class TestExtractTask:
    """extract_task：一次性 PLAN session 抽出 project 與濃縮標題。"""

    def _brain(self, tmp_path, backend) -> Brain:
        return Brain(
            backend=backend,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=CATALOG,
        )

    async def test_描述提到已註冊專案名稱(self, tmp_path):
        backend = FakeBackend(
            extract_reply='{"project": "crm-tool", "title": "執行 crm 更新"}'
        )
        brain = self._brain(tmp_path, backend)
        _insert_project(
            brain._store,
            name="crm-tool",
            path=str(tmp_path / "crm"),
            description="CRM",
            aliases='["crm"]',
        )
        (tmp_path / "crm").mkdir()

        project, title = await brain.extract_task(
            "到 crm-tool 專案中，執行 crm 更新流程"
        )

        assert project is not None
        assert project.name == "crm-tool"
        assert title == "執行 crm 更新"
        assert title != "到 crm-tool 專案中，執行 crm 更新流程"[:128]
        plan_opens = [
            o for o in backend.opened
            if o.get("mode").value == "plan"
        ]
        assert len(plan_opens) == 1
        assert plan_opens[0]["mcp_servers"] == ()
        # prompt 含候選與原句；session 已關閉且未進 registry
        assert backend.session.closed is True
        assert not brain.registry._slots
        assert any("crm-tool" in p for p in backend.session.prompts)
        assert any(
            "到 crm-tool 專案中，執行 crm 更新流程" in p
            for p in backend.session.prompts
        )

    async def test_描述未提及任何專案(self, tmp_path):
        backend = FakeBackend(
            extract_reply='{"project": null, "title": "看一下今天行程"}'
        )
        brain = self._brain(tmp_path, backend)
        _insert_project(
            brain._store, name="crm-tool", path=str(tmp_path / "crm")
        )
        (tmp_path / "crm").mkdir()

        project, title = await brain.extract_task("幫我看一下今天的行程")

        assert project is None
        assert title == "看一下今天行程"

    async def test_json_解析失敗回退截斷標題(self, tmp_path):
        long = "x" * 200
        backend = FakeBackend(extract_reply="不是 JSON")
        brain = self._brain(tmp_path, backend)

        project, title = await brain.extract_task(long)

        assert project is None
        assert title == long[:128]

    async def test_專案名稱查無回退截斷標題(self, tmp_path):
        desc = "到 ghost 專案做點事"
        backend = FakeBackend(
            extract_reply='{"project": "ghost", "title": "做點事"}'
        )
        brain = self._brain(tmp_path, backend)

        project, title = await brain.extract_task(desc)

        assert project is None
        assert title == desc[:128]

    async def test_呼叫拋例外回退且不往外傳播(self, tmp_path):
        backend = FakeBackend(extract_fail=RuntimeError("boom"))
        brain = self._brain(tmp_path, backend)
        desc = "到 crm-tool 做事"

        project, title = await brain.extract_task(desc)

        assert project is None
        assert title == desc[:128]

    async def test_空描述跳過抽取(self, tmp_path):
        backend = FakeBackend(extract_reply='{"project": null, "title": "x"}')
        brain = self._brain(tmp_path, backend)

        project, title = await brain.extract_task("")

        assert project is None
        assert title == "任務"
        assert backend.opened == []


class TestEnsureSlotProject:
    """_ensure_slot / open_thread_session 的 cwd 與 project_id。"""

    def _brain(self, tmp_path, backend) -> Brain:
        return Brain(
            backend=backend,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=CATALOG,
        )

    async def test_傳入_project_時_cwd_與_project_id_正確(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(proj_path), writable=1
        )
        project = brain._store.find_project("crm-tool")
        assert project is not None

        await brain.open_thread_session("-100", "tid-1", project=project)

        assert backend.opened[-1]["cwd"] == str(proj_path)
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.project_id == pid

    async def test_open_thread_session_轉傳_project_進_ensure_slot(
        self, tmp_path, monkeypatch
    ):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        _insert_project(brain._store, name="crm-tool", path=str(proj_path))
        project = brain._store.find_project("crm-tool")
        seen: list = []

        async def spy(chat_id, thread_id, project=None, agent_name=None):
            seen.append((chat_id, thread_id, project))
            return await Brain._ensure_slot(
                brain, chat_id, thread_id, project=project, agent_name=agent_name
            )

        monkeypatch.setattr(brain, "_ensure_slot", spy)
        await brain.open_thread_session("-100", "tid-2", project=project)
        assert seen == [("-100", "tid-2", project)]

    async def test_resume_依_project_id_推回_cwd(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(proj_path)
        )
        brain._store.upsert_session(
            chat_id="-100",
            thread_id="tid-r",
            acp_session_id="old-acp",
            agent="claude-code",
            project_id=pid,
        )

        await brain._ensure_slot("-100", "tid-r")

        assert backend.resumed[-1]["cwd"] == str(proj_path)
        assert backend.resumed[-1]["session_id"] == "old-acp"

    async def test_resume_專案已移除時回退_workdir(self, tmp_path):
        backend = FakeBackend()
        brain = self._brain(tmp_path, backend)
        workdir = str(tmp_path / "workdir")
        path = tmp_path / "gone"
        path.mkdir()
        pid = _insert_project(brain._store, name="gone", path=str(path))
        brain._store._con.execute(
            "UPDATE projects SET enabled = 0 WHERE id = ?", (pid,)
        )
        brain._store.upsert_session(
            chat_id="-100",
            thread_id="tid-gone",
            acp_session_id="old-acp",
            agent="claude-code",
            project_id=pid,
        )

        slot = await brain._ensure_slot("-100", "tid-gone")

        assert backend.resumed[-1]["cwd"] == workdir
        assert slot is not None


class TestGateForProject:
    """_gate_for：writable × bypass 與 MCP 白名單。"""

    def _project(self, tmp_path, *, writable: bool):
        store = Store(tmp_path / "t.db")
        path = tmp_path / ("w" if writable else "r")
        path.mkdir(exist_ok=True)
        _insert_project(
            store,
            name="p",
            path=str(path),
            writable=1 if writable else 0,
        )
        return store.find_project("p")

    def _brain(self, tmp_path, *, bypass: bool) -> Brain:
        return Brain(
            backend=None,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
            bypass_source=lambda: bypass,
        )

    @pytest.mark.parametrize(
        "writable,bypass,kind,allowed",
        [
            (False, False, "read", True),
            (False, False, "edit", False),
            (False, False, "execute", False),
            (False, True, "execute", True),
            (True, False, "edit", True),
            (True, False, "execute", True),
            (True, True, "edit", True),
        ],
    )
    async def test_非白名單動作依_writable_與_bypass(
        self, tmp_path, writable, bypass, kind, allowed
    ):
        brain = self._brain(tmp_path, bypass=bypass)
        project = self._project(tmp_path, writable=writable)
        assert project is not None
        gate = brain._gate_for(project)
        assert await gate(ask("Bash", kind=kind, command="ls")) is allowed

    async def test_writable_0_寫入被拒時寫入_audit(self, tmp_path):
        brain = self._brain(tmp_path, bypass=False)
        project = self._project(tmp_path, writable=False)
        gate = brain._gate_for(project)
        assert await gate(ask("Edit", kind="edit")) is False
        assert any(
            "越權被拒" in r["content"] for r in brain._store.recent_audit_log()
        )

    async def test_mcp_白名單不受_writable_影響(self, tmp_path):
        brain = self._brain(tmp_path, bypass=False)
        project = self._project(tmp_path, writable=False)
        gate = brain._gate_for(project)
        assert await gate(ask(qualified_name("mytodo_add"))) is True

    async def test_project_為_none_等同_gate(self, tmp_path):
        brain = self._brain(tmp_path, bypass=False)
        gate = brain._gate_for(None)
        assert await gate(ask("Bash", kind="execute")) is False
        assert await gate(ask(qualified_name("mytodo_add"))) is True
        brain_on = self._brain(tmp_path, bypass=True)
        assert await brain_on._gate_for(None)(ask("Bash", kind="execute")) is True

    async def test_ensure_slot_專案已知時用_gate_for(self, tmp_path):
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=CATALOG,
            bypass_source=lambda: False,
        )
        path = tmp_path / "crm"
        path.mkdir()
        _insert_project(brain._store, name="crm", path=str(path), writable=0)
        project = brain._store.find_project("crm")
        await brain.open_thread_session("-100", "t1", project=project)
        on_perm = backend.opened[-1]["on_permission"]
        assert await on_perm(ask("Edit", kind="edit")) is False
        assert await on_perm(ask(qualified_name("send_message"))) is True


class TestRunInThread:
    """run_in_thread：佔位 → prompt → edit。"""

    async def test_佔位後編輯成執行結果(self, tmp_path, monkeypatch):
        async def fake_fetch(**_k):
            return None

        monkeypatch.setattr("telebrain.brain.fetch_relayed_reply", fake_fetch)
        chat = FakeChat()
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=chat,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.open_thread_session("-100", "250")
        slot = brain.registry.get("-100", "250")
        assert slot is not None
        slot.session.stream_chunks = ["做完了"]

        await brain.run_in_thread("-100", "250", "到 crm-tool 專案中，執行更新")

        assert chat.events[0] == ("send", "…")
        assert chat.edited[-1]["text"] == "做完了"
        assert slot.session.prompts[-1] == "到 crm-tool 專案中，執行更新"
        assert not any(
            p.startswith("[chat_id=") for p in slot.session.prompts
        )


MULTI_CATALOG = {
    "claude-code": AgentConfig(
        command="claude-agent-acp",
        model="haiku",
        effort="low",
        good_at="協調",
    ),
    "cursor": AgentConfig(
        command="agent",
        args=["acp"],
        model="sonnet",
        effort="high",
        good_at="改碼",
        profile="cursor",
    ),
}


class TestEnsureSlotAgent:
    """_ensure_slot / open_thread_session 的 agent_name 與 resume。"""

    def _brain(self, tmp_path, *, default: FakeBackend, cursor: FakeBackend) -> Brain:
        return Brain(
            backend=default,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="brain-model", effort="brain-effort"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default, "cursor": cursor},
        )

    async def test_指定_agent_用對應_backend_model_effort(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)

        await brain.open_thread_session("-100", "tid-a", agent_name="cursor")

        assert default.opened == []
        assert len(cursor.opened) == 1
        assert cursor.opened[-1]["model"] == "sonnet"
        assert cursor.opened[-1]["effort"] == "high"
        recorded = brain._store.get_session("-100", "tid-a")
        assert recorded is not None
        assert recorded.agent == "cursor"

    async def test_open_thread_session_轉傳_agent_name(
        self, tmp_path, monkeypatch
    ):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        seen: list = []

        async def spy(chat_id, thread_id, project=None, agent_name=None):
            seen.append((chat_id, thread_id, agent_name))
            return await Brain._ensure_slot(
                brain, chat_id, thread_id, project=project, agent_name=agent_name
            )

        monkeypatch.setattr(brain, "_ensure_slot", spy)
        await brain.open_thread_session("-100", "tid-b", agent_name="cursor")
        assert seen == [("-100", "tid-b", "cursor")]

    async def test_resume_依_sessions_agent_選_backend(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        brain._store.upsert_session(
            chat_id="-100",
            thread_id="tid-r",
            acp_session_id="old-acp",
            agent="cursor",
            project_id=None,
        )

        await brain._ensure_slot("-100", "tid-r")

        assert default.resumed == []
        assert cursor.resumed[-1]["session_id"] == "old-acp"
        assert cursor.resumed[-1]["model"] == "sonnet"
        assert cursor.resumed[-1]["effort"] == "high"

    async def test_resume_agent_失效回退預設(self, tmp_path):
        default = FakeBackend()
        brain = Brain(
            backend=default,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="brain-model", effort="brain-effort"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default},
        )
        brain._store.upsert_session(
            chat_id="-100",
            thread_id="tid-gone",
            acp_session_id="old-acp",
            agent="cursor",
            project_id=None,
        )

        slot = await brain._ensure_slot("-100", "tid-gone")

        assert default.resumed[-1]["session_id"] == "old-acp"
        assert default.resumed[-1]["model"] == "brain-model"
        assert default.resumed[-1]["effort"] == "brain-effort"
        assert slot is not None
        recorded = brain._store.get_session("-100", "tid-gone")
        assert recorded is not None
        assert recorded.agent == "claude-code"

    async def test_抽取一律用預設_backend(self, tmp_path):
        default = FakeBackend(
            extract_reply='{"project": null, "title": "更新"}'
        )
        cursor = FakeBackend(
            extract_reply='{"project": null, "title": "不該用這個"}'
        )
        brain = self._brain(tmp_path, default=default, cursor=cursor)

        await brain.extract_task("到 crm-tool 專案中，執行更新")

        plan = [o for o in default.opened if o.get("mode").value == "plan"]
        assert len(plan) == 1
        assert cursor.opened == []
        assert any(
            "--agent" not in p for p in default.session.prompts
        )
        assert any(
            "到 crm-tool 專案中，執行更新" in p for p in default.session.prompts
        )


class TestSwitchAgent:
    """Brain.switch_agent：換 backend、保留 project_id、不 delete_session。"""

    def _brain(self, tmp_path, *, default: FakeBackend, cursor: FakeBackend) -> Brain:
        return Brain(
            backend=default,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="brain-model", effort="brain-effort"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default, "cursor": cursor},
        )

    async def test_切到_cursor_並寫入_sessions_agent(self, tmp_path, monkeypatch):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        await brain.open_thread_session("-100", "tid-1", agent_name="claude-code")
        deleted: list[tuple] = []
        orig = brain._store.delete_session

        def spy_delete(chat_id, thread_id=None):
            deleted.append((chat_id, thread_id))
            return orig(chat_id, thread_id)

        monkeypatch.setattr(brain._store, "delete_session", spy_delete)
        old = brain.registry.get("-100", "tid-1").session

        reply = await brain.switch_agent("-100", "tid-1", "cursor")

        assert "cursor" in reply
        assert deleted == []
        assert old.closed is True
        assert default.opened  # initial open
        assert len(cursor.opened) == 1
        assert cursor.opened[-1]["model"] == "sonnet"
        assert cursor.opened[-1]["effort"] == "high"
        assert cursor.resumed == []
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.agent == "cursor"
        assert brain.registry.get("-100", "tid-1").session is cursor.session

    async def test_保留_project_id_與_cwd(self, tmp_path, monkeypatch):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        proj_path = tmp_path / "crm"
        proj_path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(proj_path), writable=1
        )
        project = brain._store.find_project("crm-tool")
        await brain.open_thread_session(
            "-100", "tid-p", project=project, agent_name="claude-code"
        )
        deleted: list = []
        orig = brain._store.delete_session

        def spy_delete(chat_id, thread_id=None):
            deleted.append((chat_id, thread_id))
            return orig(chat_id, thread_id)

        monkeypatch.setattr(brain._store, "delete_session", spy_delete)

        await brain.switch_agent("-100", "tid-p", "cursor")

        assert deleted == []
        recorded = brain._store.get_session("-100", "tid-p")
        assert recorded is not None
        assert recorded.project_id == pid
        assert recorded.agent == "cursor"
        assert cursor.opened[-1]["cwd"] == str(proj_path)

    async def test_一般對話也可切換(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        await brain._ensure_slot("-100", None)

        await brain.switch_agent("-100", None, "cursor")

        assert cursor.opened[-1]["model"] == "sonnet"
        recorded = brain._store.get_session("-100", None)
        assert recorded is not None
        assert recorded.agent == "cursor"


class TestSwitchProject:
    """Brain.switch_project：換專案 cwd、保留 agent、不 resume、送兩層 prompt。"""

    def _brain(self, tmp_path, *, default: FakeBackend, cursor: FakeBackend) -> Brain:
        return Brain(
            backend=default,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="brain-model", effort="brain-effort"),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default, "cursor": cursor},
        )

    def _two_projects(self, brain: Brain, tmp_path):
        a = tmp_path / "crm"
        b = tmp_path / "other"
        a.mkdir()
        b.mkdir()
        pid_a = _insert_project(
            brain._store, name="crm-tool", path=str(a), writable=1
        )
        pid_b = _insert_project(
            brain._store, name="other-tool", path=str(b), writable=0
        )
        brain._store._con.execute(
            "UPDATE projects SET system_prompt = ? WHERE id = ?",
            ("這個專案是 CRM 工具", pid_a),
        )
        brain._store._con.execute(
            "UPDATE projects SET system_prompt = ? WHERE id = ?",
            ("other 專案指示", pid_b),
        )
        return pid_a, pid_b, a, b

    async def test_切到另一個已註冊專案(self, tmp_path, monkeypatch):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        pid_a, pid_b, path_a, path_b = self._two_projects(brain, tmp_path)
        project_a = brain._store.get_project(pid_a)
        await brain.open_thread_session(
            "-100", "tid-1", project=project_a, agent_name="claude-code"
        )
        old = brain.registry.get("-100", "tid-1").session
        deleted: list = []
        orig = brain._store.delete_session

        def spy_delete(chat_id, thread_id=None):
            deleted.append((chat_id, thread_id))
            return orig(chat_id, thread_id)

        monkeypatch.setattr(brain._store, "delete_session", spy_delete)
        opens_before = len(default.opened)

        reply = await brain.switch_project("-100", "tid-1", "other-tool")

        assert "other-tool" in reply
        assert deleted == []
        assert old.closed is True
        assert default.resumed == []
        assert len(default.opened) == opens_before + 1
        assert default.opened[-1]["cwd"] == str(path_b)
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.project_id == pid_b
        assert recorded.agent == "claude-code"
        assert brain.registry.get("-100", "tid-1").session is default.session

    async def test_切到_none_清除綁定(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        (tmp_path / "workdir").mkdir()
        pid_a, _pid_b, path_a, _path_b = self._two_projects(brain, tmp_path)
        project_a = brain._store.get_project(pid_a)
        await brain.open_thread_session(
            "-100", "tid-1", project=project_a, agent_name="claude-code"
        )

        reply = await brain.switch_project("-100", "tid-1", "none")

        assert "清除" in reply or "none" in reply.lower() or "已" in reply
        assert default.resumed == []
        assert default.opened[-1]["cwd"] == str(tmp_path / "workdir")
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.project_id is None
        assert recorded.agent == "claude-code"

    async def test_保留原本非預設_agent(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        pid_a, pid_b, _path_a, path_b = self._two_projects(brain, tmp_path)
        project_a = brain._store.get_project(pid_a)
        await brain.open_thread_session(
            "-100", "tid-1", project=project_a, agent_name="cursor"
        )

        await brain.switch_project("-100", "tid-1", "other-tool")

        assert cursor.resumed == []
        assert cursor.opened[-1]["cwd"] == str(path_b)
        assert cursor.opened[-1]["model"] == "sonnet"
        assert cursor.opened[-1]["effort"] == "high"
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.agent == "cursor"
        assert recorded.project_id == pid_b
        assert brain.registry.get("-100", "tid-1").session is cursor.session

    async def test_重建後依序送兩層_system_prompt(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        pid_a, pid_b, _path_a, _path_b = self._two_projects(brain, tmp_path)
        project_a = brain._store.get_project(pid_a)
        await brain.open_thread_session(
            "-100", "tid-1", project=project_a, agent_name="claude-code"
        )
        brain._store.set_session_system_prompt("-100", "tid-1", "S")

        await brain.switch_project("-100", "tid-1", "other-tool")

        assert default.session.prompts == ["other 專案指示", "S"]
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.system_prompt == "S"
        assert recorded.project_id == pid_b

    async def test_查無專案不重建(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = self._brain(tmp_path, default=default, cursor=cursor)
        pid_a, _pid_b, path_a, _path_b = self._two_projects(brain, tmp_path)
        project_a = brain._store.get_project(pid_a)
        await brain.open_thread_session(
            "-100", "tid-1", project=project_a, agent_name="claude-code"
        )
        old = brain.registry.get("-100", "tid-1").session
        opens_before = len(default.opened)

        reply = await brain.switch_project("-100", "tid-1", "not-a-real-project")

        assert "找不到" in reply or "錯誤" in reply
        assert old.closed is False
        assert len(default.opened) == opens_before
        recorded = brain._store.get_session("-100", "tid-1")
        assert recorded is not None
        assert recorded.project_id == pid_a


class TestSystemPromptInjection:
    """新建底層 session 時依序送出專案／thread system prompt。"""

    def _brain(self, tmp_path) -> tuple[Brain, FakeBackend]:
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=CATALOG,
            agent_name="claude-code",
            backends={"claude-code": backend},
        )
        return brain, backend

    def _project_with_prompt(self, brain: Brain, tmp_path, text: str):
        path = tmp_path / "crm"
        path.mkdir()
        pid = _insert_project(
            brain._store, name="crm-tool", path=str(path), writable=1
        )
        brain._store._con.execute(
            "UPDATE projects SET system_prompt = ? WHERE id = ?",
            (text, pid),
        )
        return brain._store.get_project(pid)

    async def test_只有專案預設(self, tmp_path):
        brain, backend = self._brain(tmp_path)
        project = self._project_with_prompt(
            brain, tmp_path, "這個專案是 CRM 工具"
        )
        await brain.open_thread_session("-100", "tid-1", project=project)
        assert backend.session.prompts == ["這個專案是 CRM 工具"]

    async def test_只有_thread_自己的(self, tmp_path, monkeypatch):
        brain, backend = self._brain(tmp_path)
        await brain.open_thread_session("-100", "tid-1")
        brain._store.set_session_system_prompt("-100", "tid-1", "S")
        await brain._close_slot("-100", "tid-1")

        async def boom(*_a, **_k):
            raise RuntimeError("resume fail")

        monkeypatch.setattr(backend, "resume_session", boom)
        await brain._ensure_slot("-100", "tid-1")
        assert backend.session.prompts == ["S"]

    async def test_兩者都有順序專案先(self, tmp_path, monkeypatch):
        brain, backend = self._brain(tmp_path)
        project = self._project_with_prompt(brain, tmp_path, "P")
        await brain.open_thread_session("-100", "tid-1", project=project)
        brain._store.set_session_system_prompt("-100", "tid-1", "S")
        await brain._close_slot("-100", "tid-1")

        async def boom(*_a, **_k):
            raise RuntimeError("resume fail")

        monkeypatch.setattr(backend, "resume_session", boom)
        await brain._ensure_slot("-100", "tid-1")
        assert backend.session.prompts == ["P", "S"]

    async def test_resume_成功不重送(self, tmp_path):
        brain, backend = self._brain(tmp_path)
        project = self._project_with_prompt(brain, tmp_path, "P")
        await brain.open_thread_session("-100", "tid-1", project=project)
        brain._store.set_session_system_prompt("-100", "tid-1", "S")
        # 只清記憶體登記、不 close：模擬行程重啟後仍可 resume
        brain._registry._slots.pop(("-100", "tid-1"), None)
        await brain._ensure_slot("-100", "tid-1")
        assert backend.session.prompts == []
        assert backend.resumed

    async def test_switch_agent_重建也送兩層(self, tmp_path):
        default = FakeBackend()
        cursor = FakeBackend()
        brain = Brain(
            backend=default,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=MULTI_CATALOG,
            agent_name="claude-code",
            backends={"claude-code": default, "cursor": cursor},
        )
        project = self._project_with_prompt(brain, tmp_path, "P")
        await brain.open_thread_session(
            "-100", "tid-1", project=project, agent_name="claude-code"
        )
        brain._store.set_session_system_prompt("-100", "tid-1", "S")

        await brain.switch_agent("-100", "tid-1", "cursor")

        assert cursor.session.prompts == ["P", "S"]


    async def test_一般對話_system_prompt_在_briefing_之前(self, tmp_path, monkeypatch):
        brain, backend = self._brain(tmp_path)
        (tmp_path / "workdir").mkdir(exist_ok=True)
        project = self._project_with_prompt(brain, tmp_path, "P")
        # 綁定一般對話到專案：先開 thread 寫入 project，再改用 null thread
        brain._store.upsert_session(
            "-100", None, "seed", "claude-code", project.id, system_prompt="S"
        )

        async def boom(*_a, **_k):
            raise RuntimeError("resume fail")

        monkeypatch.setattr(backend, "resume_session", boom)
        await brain._ensure_slot("-100", None)

        prompts = backend.session.prompts
        assert prompts[0] == "P"
        assert prompts[1] == "S"
        assert any("telebrain 的協調者" in p for p in prompts)
        assert prompts.index("P") < prompts.index("S")
        briefing_i = next(i for i, p in enumerate(prompts) if "telebrain 的協調者" in p)
        assert briefing_i > prompts.index("S")


class TestSetSystemPrompt:
    """Brain.set_system_prompt：寫入 DB、非空文字立刻 prompt。"""

    def _brain(self, tmp_path) -> tuple[Brain, FakeBackend]:
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=FakeChat(),
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=LOCAL_MCP,
            workdir=str(tmp_path / "workdir"),
            agent_catalog=CATALOG,
            agent_name="claude-code",
            backends={"claude-code": backend},
        )
        return brain, backend

    async def test_已有_session_時寫入並_prompt(self, tmp_path):
        brain, backend = self._brain(tmp_path)
        await brain.open_thread_session("-100", "tid-1")
        session = brain.registry.get("-100", "tid-1").session
        before = list(session.prompts)

        reply = await brain.set_system_prompt(
            "-100", "tid-1", "這次先不要動 migration"
        )

        assert "已" in reply
        assert brain._store.get_session("-100", "tid-1").system_prompt == (
            "這次先不要動 migration"
        )
        assert session.prompts[len(before) :] == ["這次先不要動 migration"]

    async def test_尚無_session_時先開再寫(self, tmp_path):
        brain, backend = self._brain(tmp_path)
        (tmp_path / "workdir").mkdir()

        reply = await brain.set_system_prompt("-100", None, "一般對話指示")

        assert "已" in reply
        assert len(backend.opened) == 1
        assert backend.opened[0]["cwd"] == str(tmp_path / "workdir")
        recorded = brain._store.get_session("-100", None)
        assert recorded is not None
        assert recorded.system_prompt == "一般對話指示"
        assert "一般對話指示" in backend.session.prompts

    async def test_二次覆蓋不累加(self, tmp_path):
        brain, _backend = self._brain(tmp_path)
        await brain.open_thread_session("-100", "tid-1")
        await brain.set_system_prompt("-100", "tid-1", "A")
        await brain.set_system_prompt("-100", "tid-1", "B")
        assert brain._store.get_session("-100", "tid-1").system_prompt == "B"

    async def test_空文字清除且不送_prompt(self, tmp_path):
        brain, _backend = self._brain(tmp_path)
        await brain.open_thread_session("-100", "tid-1")
        await brain.set_system_prompt("-100", "tid-1", "先有值")
        session = brain.registry.get("-100", "tid-1").session
        before = len(session.prompts)

        reply = await brain.set_system_prompt("-100", "tid-1", "")

        assert "清除" in reply or "已" in reply
        assert brain._store.get_session("-100", "tid-1").system_prompt is None
        assert len(session.prompts) == before
