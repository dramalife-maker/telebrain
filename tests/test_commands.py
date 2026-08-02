"""聊天軟體上的指令。

這條路的信任基礎是「訊息真的來自使用者」——模型偽造不出一則 incoming message。
所以這裡可以做 writable，但前提是**指令永遠不進大腦、大腦也碰不到這條路**。
"""

import pytest

from telebrain import commands, projects


@pytest.fixture
def con(tmp_path):
    c = projects.connect(tmp_path / "t.db")
    yield c
    c.close()


@pytest.fixture
def repo(tmp_path):
    d = tmp_path / "repo"
    d.mkdir()
    return d


class TestDetection:
    @pytest.mark.parametrize("text", ["/project list", "  /help", "/"])
    def test_認得出指令(self, text):
        assert commands.looks_like_command(text) is True

    @pytest.mark.parametrize(
        "text", ["幫我看一下 login", "路徑是 /repo/web", "", "  "]
    )
    def test_一般對話不會被誤判(self, text):
        """誤判的話使用者講一半的話會被吃掉，還以為 bot 壞了。"""
        assert commands.looks_like_command(text) is False


class TestWritable:
    def test_可以在聊天上開關(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        out = commands.run(con, "/project writable web on")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 1
        assert "改檔" in out and "指令" in out

        commands.run(con, "/project writable web off")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0

    def test_值只能是_on_或_off(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        assert "用法" in commands.run(con, "/project writable web yes")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0

    def test_找不到專案會講(self, con):
        assert "找不到" in commands.run(con, "/project writable nope on")


class TestAdd:
    def test_預設唯讀(self, con, repo):
        commands.run(con, f"/project add web {repo}")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0

    def test_可以直接指定可寫(self, con, repo):
        commands.run(con, f"/project add web {repo} --writable")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 1

    def test_路徑有空白時用引號(self, con, tmp_path):
        d = tmp_path / "my repo"
        d.mkdir()
        commands.run(con, f'/project add web "{d}"')
        assert con.execute("SELECT path FROM projects").fetchone()[0] == str(
            d.resolve()
        )

    def test_路徑不存在會講而不是丟例外(self, con, tmp_path):
        out = commands.run(con, f"/project add web {tmp_path / 'nope'}")
        assert "錯誤" in out and "不是一個存在的目錄" in out

    def test_參數不夠時給用法(self, con):
        assert "用法" in commands.run(con, "/project add web")

    def test_windows_路徑的反斜線不會被吃掉(self, con, tmp_path):
        """shlex 預設的 posix 模式會把 C:\\Users\\me 變成 C:Usersme。"""
        d = tmp_path / "winrepo"
        d.mkdir()
        commands.run(con, f"/project add web {str(d).replace('/', chr(92))}")
        stored = con.execute("SELECT path FROM projects").fetchone()
        assert stored is not None, "反斜線被吃掉的話這裡會是空的"
        assert stored[0] == str(d.resolve())


class TestMisc:
    def test_群組裡的_at_後綴要吃掉(self, con):
        """Telegram 在群組會把指令寫成 /project@mybot。"""
        assert "還沒有註冊" in commands.run(con, "/project@telebrain_bot list")

    def test_不認得的指令給用法而不是沉默(self, con):
        out = commands.run(con, "/nope")
        assert "不認得" in out and "/project" in out

    def test_help(self, con):
        assert "/project writable" in commands.run(con, "/help")

    def test_引號沒對齊不會丟例外(self, con):
        assert "解析失敗" in commands.run(con, '/project add web "D:/a')

    def test_remove(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        commands.run(con, "/project remove web")
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0


class TestRouting:
    """指令不能進大腦，否則模型就看得到、也可能學著模仿。"""

    @pytest.fixture
    def app(self, tmp_path):
        from telebrain.__main__ import App
        from telebrain.db.store import Store

        class FakeChat:
            max_message_length = 4096

            def __init__(self):
                self.sent = []

            async def send(self, conversation_id, text, **kwargs):
                self.sent.append(text)
                return "1"

        class FakeBrain:
            def __init__(self):
                self.handled = []

            async def handle(self, msg):
                self.handled.append(msg.text)

        app = App.__new__(App)
        app._store = Store(tmp_path / "t.db")
        app._projects_con = projects.connect(tmp_path / "t.db")
        app._chat = FakeChat()
        app._brain = FakeBrain()
        return app

    def msg(self, text: str):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id="-100", message_id="1", sender_id="1", text=text
        )

    async def test_指令不轉給大腦(self, app):
        await app._route(self.msg("/project list"))
        assert app._brain.handled == []
        assert app._chat.sent

    async def test_一般訊息照常給大腦(self, app):
        await app._route(self.msg("幫我看一下 login"))
        assert app._brain.handled == ["幫我看一下 login"]
