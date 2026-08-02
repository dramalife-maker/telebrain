"""啟動接線。

這裡的東西壞掉的症狀都很難查：不是噴錯，是「大腦看起來活著但沒有手」、
「排程從此不再觸發」、「改自己的保護悄悄失效」。所以測的是那幾個沉默的失敗。
"""

import threading

import pytest
import uvicorn

from telebrain.__main__ import (
    App,
    _brain_workdir,
    _detect_self_repo,
    _hello,
    _wait_for_mcp,
)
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
                "allowed_chat_ids": [-100],
                "allowed_user_ids": [42],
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


class TestSelfRepo:
    def test_找得到自己的_repo(self):
        assert (_detect_self_repo() / "pyproject.toml").exists()


class TestBrainWorkdir:
    def test_是空目錄而不是_repo(self, tmp_path):
        """指到任何 repo 都會讓大腦讀到別人的 CLAUDE.md，或以為自己該去改那裡的檔案。"""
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
        """不講的話你會以為它們跑完了。"""
        text = _hello(make_config(tmp_path), [3, 7])
        assert "#3" in text and "#7" in text and "中斷" in text

    def test_沒有中斷時不提(self, tmp_path):
        assert "中斷" not in _hello(make_config(tmp_path), [])


class TestWaitForMcp:
    """啟動時確認 MCP 真的活著。

    實測過：URL 指錯時 agent 不會報錯，new_session 照樣成功，只是工具一個都不出現。
    大腦會變成沒有手的聊天機器人，而且要等到它答不出「我的待辦有哪些」才會發現。
    """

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
        """指到根目錄是最容易犯的錯——streamable HTTP 掛在 /mcp。"""
        with pytest.raises(RuntimeError, match="路徑"):
            await _wait_for_mcp(f"http://127.0.0.1:{PORT}/", TOKEN, timeout=15.0)

    async def test_認證沒接上時不放行(self, server):
        """帶錯 token 也應該被擋——擋不下來就是認證整條沒生效。"""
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
    """任務 topic 裡的訊息不能轉給大腦——它對那筆 run 一無所知。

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
        return app

    def msg(self, text: str, thread_id: str | None = None):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id="-100",
            message_id="1",
            sender_id="1",
            text=text,
            thread_id=thread_id,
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
        """接續要回到原本那個 agent，它才記得剛剛做過什麼。"""
        self.finished_run(app, session_id="sess-abc")

        await app._route(self.msg("那把它改成用 batch publish", thread_id="55"))

        assert app._brain.handled == [], "接續不該交給大腦，它不知道那筆 run 的事"
        run = app._store.claim_next_pending()
        assert run is not None
        assert run.resume_session_id == "sess-abc"
        assert run.payload["task"] == "那把它改成用 batch publish"

    async def test_接續沿用原本的_topic_專案與_agent(self, app):
        self.finished_run(app, session_id="sess-abc")
        await app._route(self.msg("再看一下", thread_id="55"))

        run = app._store.claim_next_pending()
        assert run is not None
        assert run.message_thread_id == "55", "不該再開一個新 topic"
        assert run.agent == "claude-code"
        assert run.interactive is True

    async def test_接不回時照樣開新的一輪(self, app):
        """先前那輪沒能啟動 session（例如 agent 起不來）。

        工作照樣做得下去，只是沒有記憶——比叫使用者回主對話重講一次有用。
        """
        self.finished_run(app, session_id=None)

        await app._route(self.msg("再看一下", thread_id="55"))

        run = app._store.claim_next_pending()
        assert run is not None
        assert run.resume_session_id is None
        assert run.message_thread_id == "55", "還是留在同一個 topic"

    async def test_接不回時要講清楚沒有記憶(self, app):
        """不講的話使用者會以為它記得，然後對著答非所問的回覆困惑。"""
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
