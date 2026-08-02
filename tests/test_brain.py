"""大腦的開場說明。

briefing 是大腦對整個系統的唯一認知來源，所以它講的東西必須跟工具真的收的
參數一致。這裡測的不是文字好不好看，是那個對應關係。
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
        """dispatch 驗的是鍵名。

        briefing 如果列 command，大腦會拿 'claude-agent-acp' 去填 agent 參數，
        然後每次派工都被「沒有這個 agent」擋下——而且錯的是我們不是它。
        """
        text = _briefing(CATALOG)
        assert "claude-code：重構、寫測試" in text
        assert "claude-agent-acp" not in text

    def test_停用的_agent_不出現(self):
        assert "gemini" not in _briefing(CATALOG)

    def test_有講清楚註冊專案要走提議與確認(self):
        """不講的話它會去試不存在的 project_add，再把失敗當成系統壞掉回報。"""
        text = _briefing(CATALOG)
        assert "project_propose" in text
        assert "唯讀" in text, "要讓它知道自己拿不到可寫權限，不用白費力氣要"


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
    """設定錯誤要在啟動時炸，不是等到使用者講第一句話。"""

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
    """大腦的權限閘門。

    實測（spike）：Claude Code 對 MCP 工具的每一次呼叫都會走 request_permission。
    所以這個閘門既不能全開也不能全關——兩邊都會讓大腦壞掉，只是壞法不同。
    """

    async def test_放行自己的_mcp_工具(self, brain):
        """全部拒絕的話大腦連 todo_add 都叫不動，整個系統等於沒有大腦。"""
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
        """白名單而不是前綴比對：'看起來像我們的' 不算數。"""
        assert await brain._gate(ask(title)) is False

    async def test_越權嘗試會留下紀錄(self, brain):
        """不留紀錄的話，大腦想跑 rm -rf 這件事永遠不會有人知道。"""
        await brain._gate(ask("Bash", kind="execute", command="rm -rf /"))
        rows = brain._store.recent_messages(None)
        assert any("rm -rf /" in r["content"] for r in rows)

    async def test_放行的不會被記成越權(self, brain):
        await brain._gate(ask(qualified_name("todo_add")))
        assert brain._store.recent_messages(None) == []
