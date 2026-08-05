"""Executor 的分類與 Store 的狀態流轉。

未知 tool kind 保守歸類為 WRITE。
"""

from pathlib import Path

import pytest

from telebrain.agents.base import Finished, PermissionAsk, TextChunk
from telebrain.db.store import Store
from telebrain.executor import _ACTION_BY_KIND, Executor, _compose_report, _fit
from telebrain.permissions import Action, Context, Decision, Trigger, decide


def classify(kind: str) -> Action:
    return _ACTION_BY_KIND.get(kind.lower(), Action.WRITE)


class TestActionClassification:
    @pytest.mark.parametrize("kind", ["execute", "EXECUTE", "Execute"])
    def test_execute_是_shell(self, kind):
        assert classify(kind) is Action.SHELL

    @pytest.mark.parametrize("kind", ["read", "search", "fetch"])
    def test_無副作用的都是_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["", "something_new", "未知", "delete_everything"])
    def test_認不得的一律當成_write(self, kind):
        """未知 kind → WRITE。"""
        assert classify(kind) is Action.WRITE

    def test_未知種類在唯讀專案會被擋下(self):
        """未知 kind 在 writable=False 下為 DENY。"""
        decision = decide(
            Context(
                action=classify("brand_new_tool"),
                trigger=Trigger.CHAT,
                writable=False,
            )
        )
        assert decision is Decision.DENY


class TestWorkerHasNoMcp:
    """工人 open_session 不帶 mcp_servers。"""

    def test_開_session_時不帶_mcp_servers(self):
        import inspect

        from telebrain.executor import Executor

        source = inspect.getsource(Executor._execute)
        assert "mcp_servers" not in source

    def test_建構時不收_mcp_參數(self):
        import inspect

        from telebrain.executor import Executor

        assert "mcp" not in inspect.signature(Executor.__init__).parameters

    def test_kind_other_仍然落到_write(self):
        """kind=other → WRITE。"""
        assert classify("other") is Action.WRITE


class TestTranscriptFilter:
    """READ 類動作不進進度內文。"""

    @pytest.mark.parametrize("kind", ["read", "search", "fetch", "think"])
    def test_無副作用的動作被歸類成_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["execute", "edit", "delete", "未知"])
    def test_有副作用的都留著(self, kind):
        assert classify(kind) is not Action.READ

    def test_有讀取時標題列要顯示次數(self):
        """reads > 0 時標題含讀取次數。"""
        from telebrain.executor import _header

        assert "讀取 12 次" in _header(3, "claude-code", 12)

    def test_沒讀取時不加括號(self):
        from telebrain.executor import _header

        assert _header(3, "claude-code", 0) == "#3 · claude-code 執行中"

    def test_bypass開啟時標題列有警告前綴(self):
        from telebrain.executor import _header

        assert _header(3, "claude-code", 0, bypass=True).startswith("⚠️ Bypass ·")

    def test_bypass關閉時標題列格式不變(self):
        from telebrain.executor import _header

        assert _header(3, "claude-code", 0, bypass=False) == "#3 · claude-code 執行中"


class TestTopicTitle:
    """topic 名稱格式與截斷。"""

    def test_帶編號與專案(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, "web", "修 bug") == "#3-web · 修 bug"

    def test_超過上限就截斷並標示(self):
        from telebrain.executor import TOPIC_TASK_CHARS, _topic_title

        title = _topic_title(3, "web", "請幫我找出 nats publish 的生產者邏輯")
        assert title.startswith("#3-web · ")
        assert title.endswith("…")
        assert len(title.removeprefix("#3-web · ")) == TOPIC_TASK_CHARS

    def test_沒有專案時只留編號(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, None, "修 bug") == "#3 · 修 bug"

    def test_多行任務只取第一行(self):
        """任務多行時標題不含換行。"""
        from telebrain.executor import _topic_title

        assert "\n" not in _topic_title(3, "web", "修 bug\n細節：\n- a\n- b")

    def test_開頭空行不會變成空標題(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, "web", "\n\n  修 bug") == "#3-web · 修 bug"

    def test_空任務也還是有編號與專案(self):
        from telebrain.executor import _topic_title

        assert _topic_title(7, "web", "   ") == "#7-web"


class TestReport:
    def test_被拒絕的動作要留在報告裡(self):
        """報告含 audit 條目。"""
        report = _compose_report(7, "ok", "做完了", ["[拒絕] rm -rf /"])
        assert "#7 完成" in report
        assert "rm -rf /" in report

    def test_沒有動作紀錄時不放空區塊(self):
        assert "執行過的動作" not in _compose_report(1, "ok", "嗨", [])


class TestFit:
    def test_短的原樣返回(self):
        assert _fit("hi", 100) == "hi"

    def test_超長的截到上限內(self):
        out = _fit("x" * 500, 100)
        assert len(out) <= 100
        assert "截斷" in out


class TestStore:
    def test_run_的狀態流轉(self, tmp_path):
        from telebrain.db.store import Store

        store = Store(tmp_path / "t.db")
        run_id = store.create_run(
            source="chat",
            origin_chat_id="-100",
            action_type="agent",
            payload={"task": "修 login bug"},
        )

        claimed = store.claim_next_pending()
        assert claimed is not None
        assert claimed.id == run_id
        assert claimed.payload["task"] == "修 login bug"
        assert claimed.status == "running"

        # claim 為原子；同一筆不會被領兩次。
        assert store.claim_next_pending() is None

        store.finish_run(run_id, status="ok", output="done", total_tokens=123)
        assert store.claim_next_pending() is None
        store.close()

    def test_重啟時把沒跑完的收屍(self, tmp_path):
        from telebrain.db.store import Store

        store = Store(tmp_path / "t.db")
        a = store.create_run(
            source="chat", origin_chat_id="-100", action_type="agent", payload={}
        )
        store.claim_next_pending()
        b = store.create_run(
            source="chat", origin_chat_id="-100", action_type="agent", payload={}
        )

        # reset_interrupted：running / pending → interrupted。
        assert sorted(store.reset_interrupted()) == sorted([a, b])
        assert store.claim_next_pending() is None
        store.close()

    def test_topic_第一筆_run_編號(self, tmp_path):
        from telebrain.db.store import Store

        store = Store(tmp_path / "t.db")
        first = store.create_run(
            source="chat",
            origin_chat_id="-100",
            action_type="agent",
            payload={},
            message_thread_id="t1",
        )
        store.create_run(
            source="chat",
            origin_chat_id="-100",
            action_type="agent",
            payload={},
            message_thread_id="t1",
        )
        assert store.first_run_id_in_thread("t1") == first
        assert store.first_run_id_in_thread("nope") is None
        store.close()


class FakeChat:
    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[str] = []
        self.edits: list[str] = []
        self.ask_calls: list[str] = []

    async def send(self, conversation_id, text, **kwargs):
        self.sent.append(text)
        return "status1"

    async def edit(self, conversation_id, message_id, text):
        self.edits.append(text)

    async def open_thread(self, conversation_id, title):
        return "thread1"

    async def ask(self, conversation_id, question, choices, **kwargs):
        """權限詢問；bypass 生效時不該被呼叫。"""
        self.ask_calls.append(question)
        return "allow"


class FakeSession:
    """`prompt` 時先送一段文字，再模擬一次權限徵詢。"""

    def __init__(self, session_id: str, on_event, on_permission) -> None:
        self.session_id = session_id
        self._on_event = on_event
        self._on_permission = on_permission
        self.closed = False

    async def prompt(self, text):
        await self._on_event(TextChunk(text="做事中"))
        allowed = await self._on_permission(
            PermissionAsk(kind="execute", title="跑指令", command="echo hi")
        )
        return Finished(stop_reason="end_turn" if allowed else "refused", total_tokens=1)

    async def cancel(self):
        pass

    async def close(self):
        self.closed = True


class FakeBackend:
    def __init__(self) -> None:
        self.session: FakeSession | None = None

    async def open_session(self, **kwargs):
        self.session = FakeSession("s1", kwargs["on_event"], kwargs["on_permission"])
        return self.session

    async def resume_session(self, session_id, **kwargs):
        self.session = FakeSession(
            session_id, kwargs["on_event"], kwargs["on_permission"]
        )
        return self.session


@pytest.fixture
def store(tmp_path):
    s = Store(tmp_path / "t.db")
    s._con.execute(
        "INSERT INTO projects (name, path, writable) VALUES ('web', ?, 0)",
        (str(tmp_path),),
    )
    yield s
    s.close()


def _make_run(store, *, message_thread_id: str | None = None) -> int:
    project_id = store.find_project("web").id
    return store.create_run(
        source="chat",
        origin_chat_id="-100",
        action_type="agent",
        payload={"task": "跑個指令"},
        project_id=project_id,
        interactive=True,
        message_thread_id=message_thread_id,
    )


class TestDisplayRunNumber:
    """對外顯示的編號收斂到 topic 第一筆 run。"""

    async def _execute_next(self, store, chat) -> None:
        executor = Executor(
            store=store,
            chat=chat,
            backends={"claude-code": FakeBackend()},
            group_id="-100",
            self_repo=Path("D:/nonexistent-self-repo"),
        )
        run = store.claim_next_pending()
        await executor._execute(run)

    async def test_第二輪沿用_topic_第一筆的編號(self, store):
        first = _make_run(store, message_thread_id="thread1")
        store.claim_next_pending()
        store.finish_run(first, status="ok", output="done")
        second = _make_run(store, message_thread_id="thread1")
        assert second != first

        chat = FakeChat()
        await self._execute_next(store, chat)

        surfaced = [*chat.sent, *chat.edits, *chat.ask_calls]
        assert all(f"#{first}" in text for text in surfaced)
        assert all(f"#{second}" not in text for text in surfaced)

    async def test_新_topic_顯示自己的編號(self, store):
        run_id = _make_run(store)

        chat = FakeChat()
        await self._execute_next(store, chat)

        surfaced = [*chat.sent, *chat.edits, *chat.ask_calls]
        assert all(f"#{run_id}" in text for text in surfaced)


class TestBypassExecution:
    """bypass 開啟時，原本會 ASK 的權限請求直接放行，不問使用者。"""

    async def _execute(self, store, chat, backend, *, bypass_default: bool) -> None:
        _make_run(store)
        executor = Executor(
            store=store,
            chat=chat,
            backends={"claude-code": backend},
            group_id="-100",
            self_repo=Path("D:/nonexistent-self-repo"),
            bypass_default=bypass_default,
        )
        run = store.claim_next_pending()
        await executor._execute(run)

    async def test_bypass開啟時不呼叫_chat_ask_且放行(self, store):
        chat = FakeChat()
        backend = FakeBackend()
        await self._execute(store, chat, backend, bypass_default=True)

        assert chat.ask_calls == []
        assert "[Bypass 允許]" in chat.sent[-1]

    async def test_bypass關閉時照常呼叫_chat_ask(self, store):
        chat = FakeChat()
        backend = FakeBackend()
        await self._execute(store, chat, backend, bypass_default=False)

        assert len(chat.ask_calls) == 1
        assert "[你允許]" in chat.sent[-1]
        assert "[Bypass 允許]" not in chat.sent[-1]

    def test_bypass_屬性反映建構時的預設值(self, store):
        chat = FakeChat()
        backend = FakeBackend()
        on = Executor(
            store=store, chat=chat, backends={"claude-code": backend},
            group_id="-100", self_repo=Path("D:/nonexistent-self-repo"),
            bypass_default=True,
        )
        off = Executor(
            store=store, chat=chat, backends={"claude-code": backend},
            group_id="-100", self_repo=Path("D:/nonexistent-self-repo"),
            bypass_default=False,
        )
        assert on.bypass is True
        assert off.bypass is False

    def test_bypass_屬性反映_set_bypass_切換後的值(self, store):
        chat = FakeChat()
        backend = FakeBackend()
        executor = Executor(
            store=store, chat=chat, backends={"claude-code": backend},
            group_id="-100", self_repo=Path("D:/nonexistent-self-repo"),
        )
        executor.set_bypass(True)
        assert executor.bypass is True

    async def test_set_bypass_可以在建構後切換(self, store):
        chat = FakeChat()
        backend = FakeBackend()
        _make_run(store)
        executor = Executor(
            store=store,
            chat=chat,
            backends={"claude-code": backend},
            group_id="-100",
            self_repo=Path("D:/nonexistent-self-repo"),
        )
        executor.set_bypass(True)
        run = store.claim_next_pending()
        await executor._execute(run)

        assert chat.ask_calls == []
        assert "[Bypass 允許]" in chat.sent[-1]
