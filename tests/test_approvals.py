"""專案提議與確認。

大腦提議、使用者按鈕確認、telebrain 寫入。這條路最關鍵的性質是
「模型永遠拿不到 writable」——確認鈕被習慣性按過的最壞結果只是多一個唯讀目錄。
"""

import pytest

from telebrain import projects
from telebrain.approvals import Approvals
from telebrain.db.store import Store
from telebrain.db.userdata import UserDataStore
from telebrain.mcp.tools import TOOL_NAMES, Tools

GROUP = "-100"


class FakeChat:
    max_message_length = 4096

    def __init__(self, answer: str | None = "allow") -> None:
        self.answer = answer
        self.questions: list[str] = []
        self.sent: list[str] = []

    async def send(self, conversation_id, text, **kwargs):
        self.sent.append(text)
        return "1"

    async def ask(self, conversation_id, question, choices, **kwargs):
        self.questions.append(question)
        return self.answer


@pytest.fixture
def db(tmp_path):
    return tmp_path / "t.db"


@pytest.fixture
def repo(tmp_path):
    d = tmp_path / "myrepo"
    d.mkdir()
    return d


@pytest.fixture
def tools(db):
    return Tools(
        store=UserDataStore(db), group_id=GROUP, agent_names=["claude-code"]
    )


def approvals(db, chat):
    return Approvals(
        con=projects.connect(db), store=Store(db), chat=chat, group_id=GROUP
    )


class TestToolSurface:
    def test_只有查詢與提議兩個_project_工具(self):
        """propose 不會直接寫入，所以它存在不等於模型能註冊專案。"""
        assert [n for n in TOOL_NAMES if n.startswith("project_")] == [
            "project_list",
            "project_propose",
        ]

    def test_提議工具收不了_writable(self, tools):
        """簽名裡沒有這個參數，模型連要求都要求不了。"""
        import inspect

        params = inspect.signature(tools.project_propose).parameters
        assert "writable" not in params


class TestPropose:
    def test_提議不會直接建立專案(self, tools, repo):
        out = tools.project_propose(
            name="web", path=str(repo), reason="使用者要我處理前端"
        )
        assert "已送出提議" in out
        assert tools.project_list().startswith("還沒有註冊")

    def test_路徑不存在當場擋下(self, tools, tmp_path):
        out = tools.project_propose(
            name="web", path=str(tmp_path / "nope"), reason="想加"
        )
        assert "錯誤" in out

    def test_沒有理由就擋下(self, tools, repo):
        """使用者要知道自己在同意什麼，不能只看到一個路徑。"""
        assert "錯誤" in tools.project_propose(name="web", path=str(repo), reason="  ")

    def test_已經註冊過的名字擋下(self, tools, repo, db):
        con = projects.connect(db)
        projects.add(con, name="web", path=str(repo))
        con.close()
        assert "已經有一個" in tools.project_propose(
            name="web", path=str(repo), reason="想加"
        )

    def test_重複提議不會塞爆確認訊息(self, tools, repo):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        out = tools.project_propose(name="web", path=str(repo), reason="再問一次")
        assert "已經有一則待確認" in out


class TestApprovalFlow:
    async def test_允許之後才真的註冊而且是唯讀(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="使用者要求")
        chat = FakeChat("allow")

        assert await approvals(db, chat).tick() is True

        con = projects.connect(db)
        row = con.execute("SELECT * FROM projects").fetchone()
        assert row["name"] == "web"
        assert row["writable"] == 0, "提議永遠只能註冊成唯讀"

    async def test_確認訊息要講清楚路徑與權限(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="使用者要求")
        chat = FakeChat("allow")
        await approvals(db, chat).tick()

        question = chat.questions[0]
        assert str(repo.resolve()) in question, "要看得到完整路徑"
        assert "唯讀" in question
        assert "使用者要求" in question, "要看得到大腦給的理由"

    async def test_拒絕就不註冊(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        chat = FakeChat("deny")
        await approvals(db, chat).tick()

        con = projects.connect(db)
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0
        assert con.execute(
            "SELECT status FROM project_proposals"
        ).fetchone()[0] == "rejected"

    async def test_逾時當成拒絕(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        chat = FakeChat(None)
        await approvals(db, chat).tick()

        con = projects.connect(db)
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0
        assert con.execute(
            "SELECT status FROM project_proposals"
        ).fetchone()[0] == "expired"

    async def test_決定過的不會再問一次(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        chat = FakeChat("allow")
        a = approvals(db, chat)
        await a.tick()
        assert await a.tick() is False
        assert len(chat.questions) == 1

    async def test_沒有提議時不打擾使用者(self, db):
        chat = FakeChat("allow")
        assert await approvals(db, chat).tick() is False
        assert chat.questions == []

    async def test_註冊之後告訴使用者怎麼放開權限(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        chat = FakeChat("allow")
        await approvals(db, chat).tick()
        assert any("project writable web on" in t for t in chat.sent)

    async def test_路徑在確認前被刪掉不會炸掉迴圈(self, tools, repo, db):
        tools.project_propose(name="web", path=str(repo), reason="想加")
        repo.rmdir()

        chat = FakeChat("allow")
        assert await approvals(db, chat).tick() is True

        con = projects.connect(db)
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0
        assert any("註冊失敗" in t for t in chat.sent)
