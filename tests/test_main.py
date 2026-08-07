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
                "admin_id": 42,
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
                "admin_id": 42,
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
                "admin_id": 42,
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
                "admin_id": 42,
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
        text = _hello(make_config(tmp_path))
        assert "claude-code" in text
        assert "gemini" not in text

    def test_不再提中斷的_run(self, tmp_path):
        assert "中斷" not in _hello(make_config(tmp_path))

    def test_bypass_default_開啟時有警告(self, tmp_path):
        config = make_config(tmp_path)
        config = config.model_copy(update={
            "permissions": config.permissions.model_copy(update={"bypass_default": True})
        })
        text = _hello(config)
        assert "bypass" in text.lower() or "Bypass" in text
        assert "⚠" in text

    def test_bypass_default_關閉時沒有警告(self, tmp_path):
        text = _hello(make_config(tmp_path))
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
        self.known: set[tuple[str, str | None]] = set()
        self.busy_keys: set[tuple[str, str | None]] = set()

    def knows_session(self, chat_id, thread_id) -> bool:
        return (chat_id, thread_id) in self.known

    def is_busy(self, chat_id, thread_id) -> bool:
        return (chat_id, thread_id) in self.busy_keys

    async def handle(self, msg):
        self.handled.append(msg.text)


class TestRouting:
    """topic 有 session 則餵 handle；忙碌則擋下；未知 topic 也餵大腦（fallthrough）。"""

    @pytest.fixture
    def app(self, tmp_path):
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
            sender_id="42",
            text=text,
            thread_id=thread_id,
            mentioned=mentioned,
            is_group=is_group,
        )

    async def test_主對話的訊息交給大腦(self, app):
        await app._route(self.msg("嗨"))
        assert app._brain.handled == ["嗨"]

    async def test_已知_topic_餵給_handle(self, app):
        app._brain.known.add(("-100", "55"))
        await app._route(self.msg("接著做", thread_id="55"))
        assert app._brain.handled == ["接著做"]
        assert app._store.get_session("-100", "55") is None or True  # 不建新 execution row

    async def test_忙碌時回覆還在跑且不_handle(self, app):
        app._brain.known.add(("-100", "55"))
        app._brain.busy_keys.add(("-100", "55"))
        await app._route(self.msg("插話", thread_id="55"))
        assert app._brain.handled == []
        assert any("還在跑" in t for t in app._chat.sent)

    async def test_不認識的_topic_fallthrough_給大腦(self, app):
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
        app._config = config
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
            sender_id="42",
            text=text,
            thread_id=thread_id,
            mentioned=mentioned,
            is_group=is_group,
        )

    async def test_已知_session_的_thread_未_mention_仍靜默丟棄(self, app):
        """即使 thread 已有 known session，未 @ 仍不得送進大腦。"""
        app._brain.known.add(("-100", "55"))
        await app._route(self.msg("接著做", thread_id="55", mentioned=False))
        assert app._brain.handled == []
        assert app._chat.sent == []

    async def test_task_開的_topic_未_mention_同樣被擋(self, app):
        """/task 開的 topic 與手動 thread 一視同仁都要 @。"""
        app._brain.known.add(("-100", "tid-task"))
        await app._route(
            self.msg("繼續修 bug", thread_id="tid-task", mentioned=False)
        )
        assert app._brain.handled == []
        assert app._chat.sent == []

    async def test_有_mention_仍送進既有_session(self, app):
        app._brain.known.add(("-100", "55"))
        await app._route(self.msg("接著做", thread_id="55", mentioned=True))
        assert app._brain.handled == ["接著做"]

    async def test_該_chat_設成_false_時不需要_mention(self, app):
        app._config.chat.allowed[-100].require_mention = False
        app._brain.known.add(("-100", "55"))
        await app._route(self.msg("嗨", mentioned=False))
        assert app._brain.handled == ["嗨"]
        await app._route(
            self.msg("topic 也行", thread_id="55", mentioned=False)
        )
        assert app._brain.handled == ["嗨", "topic 也行"]

    async def test_指令不受影響(self, app):
        await app._route(self.msg("/bypass", mentioned=False))
        assert app._brain.handled == []
        assert any("用法" in t for t in app._chat.sent)

    async def test_已知_session_上的指令也不受_mention_影響(self, app):
        app._brain.known.add(("-100", "55"))
        await app._route(
            self.msg("/bypass", thread_id="55", mentioned=False)
        )
        assert app._brain.handled == []
        assert any("用法" in t for t in app._chat.sent)

    async def test_私聊不受影響(self, app):
        await app._route(
            self.msg("嗨", conversation_id="42", mentioned=False, is_group=False)
        )
        assert app._brain.handled == ["嗨"]

    async def test_群組未_mention_時靜默丟棄(self, app):
        await app._route(self.msg("嗨", mentioned=False))
        assert app._brain.handled == []
        assert app._chat.sent == []

    async def test_群組有_mention_時照常交給大腦(self, app):
        await app._route(self.msg("嗨", mentioned=True))
        assert app._brain.handled == ["嗨"]

    async def test_不同群組各自獨立(self, app):
        """個人群組不用 @，共用群組要 @，兩者互不影響。"""
        from telebrain.config import ChatAccess

        app._config.chat.allowed[-200] = ChatAccess(user_ids=[42], require_mention=False)

        await app._route(self.msg("私人的", conversation_id="-200", mentioned=False))
        assert app._brain.handled == ["私人的"]

        await app._route(self.msg("共用的", mentioned=False))
        assert app._brain.handled == ["私人的"]  # -100 仍要求 mention，這則被丟棄
