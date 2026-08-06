"""大腦的開場說明。

驗證 briefing 內容與工具／dispatch 參數一致。
"""

import asyncio

import pytest

from telebrain.agents.base import McpServerRef, PermissionAsk
from telebrain.brain import (
    NOTION_ALLOWED_TOOLS,
    NOTION_REPORTER_NAME,
    Brain,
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
    def __init__(self, session_id: str = "s1") -> None:
        self.session_id = session_id
        self.prompts: list[str] = []
        self.closed = False
        self.cancel_calls = 0

    async def prompt(self, text):
        self.prompts.append(text)
        return None

    async def cancel(self):
        self.cancel_calls += 1

    async def close(self):
        self.closed = True


class BlockingFakeSession(FakeSession):
    """prompt() 卡住直到 cancel() 放行。"""

    def __init__(self, session_id: str = "s1") -> None:
        super().__init__(session_id=session_id)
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
    def __init__(self, fail: Exception | None = None) -> None:
        self.fail = fail
        self.session = FakeSession()
        self.opened: list[dict] = []
        self.resumed: list[dict] = []
        self._n = 0

    async def open_session(self, **kwargs):
        if self.fail:
            raise self.fail
        self._n += 1
        self.session = FakeSession(session_id=f"s{self._n}")
        self.opened.append(kwargs)
        return self.session

    async def resume_session(self, session_id, **kwargs):
        if self.fail:
            raise self.fail
        self._n += 1
        self.session = FakeSession(session_id=f"r{self._n}")
        self.resumed.append({"session_id": session_id, **kwargs})
        return self.session

    async def aclose(self): ...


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
        assert chat.edited[-1]["text"] == "（沒有回應）"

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
        blocking = BlockingFakeSession(session_id=slot.session.session_id)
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
