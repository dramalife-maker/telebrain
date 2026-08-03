"""大腦的開場說明。

驗證 briefing 內容與工具／dispatch 參數一致。
"""

import pytest

from telebrain.agents.base import PermissionAsk
from telebrain.brain import Brain, _briefing
from telebrain.config import AgentConfig, BrainConfig
from telebrain.db.store import Store
from telebrain.mcp.tools import qualified_name

CATALOG = {
    "claude-code": AgentConfig(command="claude-agent-acp", good_at="重構、寫測試"),
    "gemini": AgentConfig(command="gemini", args=["--experimental-acp"], enabled=False),
}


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


@pytest.fixture
def brain(tmp_path):
    return Brain(
        backend=None,
        chat=None,
        store=Store(tmp_path / "t.db"),
        config=BrainConfig(),
        mcp=None,
        workdir=str(tmp_path),
        agent_catalog=CATALOG,
    )


def ask(title: str, kind: str = "other", command: str | None = None) -> PermissionAsk:
    return PermissionAsk(kind=kind, title=title, command=command)


class FakeSession:
    session_id = "s1"

    def __init__(self) -> None:
        self.prompts: list[str] = []

    async def prompt(self, text):
        self.prompts.append(text)
        return None

    async def cancel(self): ...

    async def close(self): ...


class FakeBackend:
    def __init__(self, fail: Exception | None = None) -> None:
        self.fail = fail
        self.session = FakeSession()
        self.opened: list[dict] = []

    async def open_session(self, **kwargs):
        if self.fail:
            raise self.fail
        self.opened.append(kwargs)
        return self.session

    async def aclose(self): ...


class TestStart:
    """start() 開啟 session；設定錯誤於啟動時拋出。"""

    async def test_啟動時就開_session_並送_briefing(self, tmp_path):
        backend = FakeBackend()
        brain = Brain(
            backend=backend,
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(model="haiku"),
            mcp=None,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        await brain.start()

        assert len(backend.opened) == 1
        assert backend.opened[0]["model"] == "haiku"
        assert "telebrain 的協調者" in backend.session.prompts[0]

    async def test_開不起來就往外丟(self, tmp_path):
        brain = Brain(
            backend=FakeBackend(fail=RuntimeError("agent 拒絕了設定 effort='low'")),
            chat=None,
            store=Store(tmp_path / "t.db"),
            config=BrainConfig(),
            mcp=None,
            workdir=str(tmp_path),
            agent_catalog=CATALOG,
        )
        with pytest.raises(RuntimeError, match="effort"):
            await brain.start()


class TestGate:
    """大腦權限閘門：白名單 MCP 工具放行，其餘拒絕。"""

    async def test_放行自己的_mcp_工具(self, brain):
        """白名單內工具回 True。"""
        for tool in ("todo_add", "project_list", "dispatch"):
            assert await brain._gate(ask(qualified_name(tool))) is True

    @pytest.mark.parametrize(
        "title",
        [
            "Bash",
            "Read",
            "mcp__other__todo_add",          # 別人掛的同名工具
            "mcp__telebrain__project_add",   # 不存在的工具，名字裝得像
            "mcp__telebrain__",
            "",
        ],
    )
    async def test_其餘一律拒絕(self, brain, title):
        """非精確白名單標題一律拒絕。"""
        assert await brain._gate(ask(title)) is False

    async def test_越權嘗試會留下紀錄(self, brain):
        """拒絕時寫入 messages 稽核紀錄。"""
        await brain._gate(ask("Bash", kind="execute", command="rm -rf /"))
        rows = brain._store.recent_messages(None)
        assert any("rm -rf /" in r["content"] for r in rows)

    async def test_放行的不會被記成越權(self, brain):
        await brain._gate(ask(qualified_name("todo_add")))
        assert brain._store.recent_messages(None) == []
