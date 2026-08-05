"""啟動接線。

驗證 self-repo 偵測、brain workdir、MCP 就緒檢查與 topic 路由。
"""

import threading
from types import SimpleNamespace

import pytest
import uvicorn

from telebrain.__main__ import (
    App,
    _brain_workdir,
    _build_backends,
    _detect_self_repo,
    _hello,
    _wait_for_mcp,
)
from telebrain.agents.profiles import CLAUDE_CODE, CURSOR, KIRO
from telebrain.config import Config
from telebrain.db.store import Store
from telebrain.mcp.server import build_app

PORT = 8794
TOKEN = "test-token"


def make_config(tmp_path) -> Config:
    return Config.model_validate(
        {
            "database": str(tmp_path / "t.db"),
            "chat": {
                "token": "x",
                "allowed": {-100: {"user_ids": [42]}},
                "group_id": -100,
            },
            "mcp": {"host": "127.0.0.1", "port": PORT, "token": TOKEN},
            "brain": {"agent": "claude-code", "model": "haiku"},
            "agents": {
                "claude-code": {"command": "claude-agent-acp"},
                "gemini": {"command": "gemini", "enabled": False},
            },
        }
    )


class TestBuildBackends:
    def test_每個_enabled_agent_帶正確的_profile(self, tmp_path):
        config = Config.model_validate(
            {
                "database": str(tmp_path / "t.db"),
                "chat": {
                    "token": "x",
                    "allowed": {-100: {"user_ids": [42]}},
                    "group_id": -100,
                },
                "mcp": {"host": "127.0.0.1", "port": PORT, "token": TOKEN},
                "brain": {"agent": "claude-code", "model": "haiku"},
                "agents": {
                    "claude-code": {"command": "claude-agent-acp"},
                    "cursor": {"command": "agent", "args": ["acp"], "profile": "cursor"},
                },
            }
        )
        backends = _build_backends(config)
        assert backends["claude-code"]._profile is CLAUDE_CODE
        assert backends["cursor"]._profile is CURSOR

    def test_enabled_kiro_用_kiro_profile_建構(self, tmp_path):
        config = Config.model_validate(
            {
                "database": str(tmp_path / "t.db"),
                "chat": {
                    "token": "x",
                    "allowed": {-100: {"user_ids": [42]}},
                    "group_id": -100,
                },
                "mcp": {"host": "127.0.0.1", "port": PORT, "token": TOKEN},
                "brain": {"agent": "claude-code", "model": "haiku"},
                "agents": {
                    "claude-code": {"command": "claude-agent-acp"},
                    "kiro": {"command": "kiro-cli", "args": ["acp"], "profile": "kiro"},
                },
            }
        )
        backends = _build_backends(config)
        assert backends["kiro"]._profile is KIRO

    def test_disabled_kiro_不出現在_backend_清單中(self, tmp_path):
        config = Config.model_validate(
            {
                "database": str(tmp_path / "t.db"),
                "chat": {
                    "token": "x",
                    "allowed": {-100: {"user_ids": [42]}},
                    "group_id": -100,
                },
                "mcp": {"host": "127.0.0.1", "port": PORT, "token": TOKEN},
                "brain": {"agent": "claude-code", "model": "haiku"},
                "agents": {
                    "claude-code": {"command": "claude-agent-acp"},
                    "kiro": {
                        "command": "kiro-cli",
                        "args": ["acp"],
                        "profile": "kiro",
                        "enabled": False,
                    },
                },
            }
        )
        backends = _build_backends(config)
        assert "kiro" not in backends


class TestSelfRepo:
    def test_找得到自己的_repo(self):
        assert (_detect_self_repo() / "pyproject.toml").exists()


class TestBrainWorkdir:
    def test_是空目錄而不是_repo(self, tmp_path):
        """workdir 為空目錄。"""
        from pathlib import Path

        workdir = Path(_brain_workdir(tmp_path / "t.db"))
        assert workdir.is_dir()
        assert list(workdir.iterdir()) == []

    def test_重複呼叫不會炸(self, tmp_path):
        assert _brain_workdir(tmp_path / "t.db") == _brain_workdir(tmp_path / "t.db")


class TestHello:
    def test_只列啟用的_agent(self, tmp_path):
        text = _hello(make_config(tmp_path), [])
        assert "claude-code" in text
        assert "gemini" not in text

    def test_被中斷的工作要講出來(self, tmp_path):
        """hello 列出 interrupted run id。"""
        text = _hello(make_config(tmp_path), [3, 7])
        assert "#3" in text and "#7" in text and "中斷" in text

    def test_沒有中斷時不提(self, tmp_path):
        assert "中斷" not in _hello(make_config(tmp_path), [])

    def test_bypass_default_開啟時有警告(self, tmp_path):
        config = make_config(tmp_path)
        config = config.model_copy(update={
            "permissions": config.permissions.model_copy(update={"bypass_default": True})
        })
        text = _hello(config, [])
        assert "bypass" in text.lower() or "Bypass" in text
        assert "⚠" in text

    def test_bypass_default_關閉時沒有警告(self, tmp_path):
        text = _hello(make_config(tmp_path), [])
        assert "⚠" not in text


class TestWaitForMcp:
    """_wait_for_mcp：路徑與認證驗證。"""

    @pytest.fixture
    def server(self, tmp_path):
        config = make_config(tmp_path)
        srv = uvicorn.Server(
            uvicorn.Config(
                build_app(config), host="127.0.0.1", port=PORT, log_level="error"
            )
        )
        thread = threading.Thread(target=srv.run, daemon=True)
        thread.start()
        yield srv
        srv.should_exit = True
        thread.join(timeout=5)

    async def test_伺服器活著時通過(self, server):
        await _wait_for_mcp(f"http://127.0.0.1:{PORT}/mcp", TOKEN, timeout=15.0)

    async def test_路徑錯了會說是路徑錯(self, server):
        """非 /mcp 路徑回路徑錯誤。"""
        with pytest.raises(RuntimeError, match="路徑"):
            await _wait_for_mcp(f"http://127.0.0.1:{PORT}/", TOKEN, timeout=15.0)

    async def test_認證沒接上時不放行(self, server):
        """錯誤 token 被拒絕。"""
        with pytest.raises(RuntimeError):
            await _wait_for_mcp(f"http://127.0.0.1:{PORT}/mcp", "wrong", timeout=5.0)

    async def test_沒人在聽的時候會逾時(self):
        with pytest.raises(RuntimeError, match="沒有就緒"):
            await _wait_for_mcp("http://127.0.0.1:8799/mcp", TOKEN, timeout=1.0)


class FakeChat:
    max_message_length = 4096

    def __init__(self) -> None:
        self.sent: list[str] = []

    async def send(self, conversation_id, text, **kwargs):
        self.sent.append(text)
        return "1"


class FakeBrain:
    def __init__(self) -> None:
        self.handled: list[str] = []

    async def handle(self, msg):
        self.handled.append(msg.text)


class TestRouting:
    """任務 topic 訊息不轉給大腦；接續建新 run。

    App 用 __new__ 建起來、只塞路由用得到的欄位：正常建構會去連 Telegram。
    """

    @pytest.fixture
    def app(self, tmp_path):
        from telebrain.chat.base import IncomingMessage  # noqa: F401

        app = App.__new__(App)
        app._store = Store(tmp_path / "t.db")
        app._chat = FakeChat()
        app._brain = FakeBrain()
        app._group_id = "-100"
        app._config = SimpleNamespace(chat=make_config(tmp_path).chat)
        return app

    def msg(
        self,
        text: str,
        thread_id: str | None = None,
        *,
        conversation_id: str = "-100",
        mentioned: bool = False,
        is_group: bool = False,
    ):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id=conversation_id,
            message_id="1",
            sender_id="1",
            text=text,
            thread_id=thread_id,
            mentioned=mentioned,
            is_group=is_group,
        )

    async def test_主對話的訊息交給大腦(self, app):
        await app._route(self.msg("嗨"))
        assert app._brain.handled == ["嗨"]

    def finished_run(self, app, *, session_id: str | None, thread: str = "55"):
        run_id = app._store.create_run(
            source="chat",
            origin_chat_id="-100",
            action_type="agent",
            payload={"task": "原本的任務"},
            agent="claude-code",
        )
        app._store.claim_next_pending()
        app._store.attach_thread(
            run_id, message_thread_id=thread, status_message_id="1"
        )
        if session_id:
            app._store.set_session(run_id, session_id)
        app._store.finish_run(run_id, status="ok", output="done")
        return run_id

    async def test_執行中的任務_topic_不轉給大腦(self, app):
        run_id = app._store.create_run(
            source="chat", origin_chat_id="-100", action_type="agent", payload={}
        )
        app._store.claim_next_pending()
        app._store.attach_thread(run_id, message_thread_id="55", status_message_id="1")

        await app._route(self.msg("等一下別改那個檔", thread_id="55"))

        assert app._brain.handled == []
        assert any(f"run #{run_id}" in t for t in app._chat.sent)

    async def test_跑完的_topic_裡接著問會接回同一條_session(self, app):
        """接續 run 帶 resume_session_id。"""
        self.finished_run(app, session_id="sess-abc")

        await app._route(self.msg("那把它改成用 batch publish", thread_id="55"))

        assert app._brain.handled == []
        run = app._store.claim_next_pending()
        assert run is not None
        assert run.resume_session_id == "sess-abc"
        assert run.payload["task"] == "那把它改成用 batch publish"

    async def test_接續沿用原本的_topic_專案與_agent(self, app):
        self.finished_run(app, session_id="sess-abc")
        await app._route(self.msg("再看一下", thread_id="55"))

        run = app._store.claim_next_pending()
        assert run is not None
        assert run.message_thread_id == "55"
        assert run.agent == "claude-code"
        assert run.interactive is True

    async def test_接不回時照樣開新的一輪(self, app):
        """無 session 可接回時仍建新 run（同 topic）。"""
        self.finished_run(app, session_id=None)

        await app._route(self.msg("再看一下", thread_id="55"))

        run = app._store.claim_next_pending()
        assert run is not None
        assert run.resume_session_id is None
        assert run.message_thread_id == "55"

    async def test_接不回時要講清楚沒有記憶(self, app):
        """無 session 時通知使用者無記憶。"""
        self.finished_run(app, session_id=None)
        await app._route(self.msg("再看一下", thread_id="55"))
        assert any("不記得" in t for t in app._chat.sent)

    async def test_接得回時不要多嘴(self, app):
        self.finished_run(app, session_id="sess-abc")
        await app._route(self.msg("再看一下", thread_id="55"))
        assert not any("不記得" in t for t in app._chat.sent)

    async def test_不屬於任何_run_的_topic_照常給大腦(self, app):
        await app._route(self.msg("隨便聊聊", thread_id="99"))
        assert app._brain.handled == ["隨便聊聊"]


class TestMentionGate:
    """群組裡未 @ 機器人的一般對話不轉給大腦；每個 chat 的 require_mention 各自獨立。"""

    @pytest.fixture
    def app(self, tmp_path):
        app = App.__new__(App)
        app._store = Store(tmp_path / "t.db")
        app._chat = FakeChat()
        app._brain = FakeBrain()
        app._group_id = "-100"
        config = make_config(tmp_path)
        config.chat.allowed[-100].require_mention = True
        app._config = SimpleNamespace(chat=config.chat)
        return app

    def msg(
        self,
        text: str,
        thread_id: str | None = None,
        *,
        conversation_id: str = "-100",
        mentioned: bool = False,
        is_group: bool = True,
    ):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id=conversation_id,
            message_id="1",
            sender_id="1",
            text=text,
            thread_id=thread_id,
            mentioned=mentioned,
            is_group=is_group,
        )

    async def test_群組未_mention_時靜默丟棄(self, app):
        await app._route(self.msg("嗨", mentioned=False))
        assert app._brain.handled == []
        assert app._chat.sent == []

    async def test_群組有_mention_時照常交給大腦(self, app):
        await app._route(self.msg("嗨", mentioned=True))
        assert app._brain.handled == ["嗨"]

    async def test_指令不受影響(self, app):
        await app._route(self.msg("/bypass", mentioned=False))
        assert app._brain.handled == []
        assert any("用法" in t for t in app._chat.sent)

    async def test_私聊不受影響(self, app):
        await app._route(
            self.msg("嗨", conversation_id="42", mentioned=False, is_group=False)
        )
        assert app._brain.handled == ["嗨"]

    async def test_任務_topic_接續不受影響(self, app):
        run_id = app._store.create_run(
            source="chat", origin_chat_id="-100", action_type="agent", payload={}
        )
        app._store.claim_next_pending()
        app._store.attach_thread(run_id, message_thread_id="55", status_message_id="1")
        app._store.finish_run(run_id, status="ok", output="done")

        await app._route(self.msg("接著做", thread_id="55", mentioned=False))

        assert app._brain.handled == []
        run = app._store.claim_next_pending()
        assert run is not None
        assert run.payload["task"] == "接著做"

    async def test_該_chat_設成_false_時不需要_mention(self, app):
        app._config.chat.allowed[-100].require_mention = False
        await app._route(self.msg("嗨", mentioned=False))
        assert app._brain.handled == ["嗨"]

    async def test_不同群組各自獨立(self, app):
        """個人群組不用 @，共用群組要 @，兩者互不影響。"""
        from telebrain.config import ChatAccess

        app._config.chat.allowed[-200] = ChatAccess(user_ids=[42], require_mention=False)

        await app._route(self.msg("私人的", conversation_id="-200", mentioned=False))
        assert app._brain.handled == ["私人的"]

        await app._route(self.msg("共用的", mentioned=False))
        assert app._brain.handled == ["私人的"]  # -100 仍要求 mention，這則被丟棄
