"""聊天軟體上的指令。

驗證指令解析、writable 路徑，及指令不進大腦。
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
        """非 / 開頭文字不算指令。"""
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
        """posix=False 時 Windows 反斜線路徑可正確註冊。"""
        d = tmp_path / "winrepo"
        d.mkdir()
        commands.run(con, f"/project add web {str(d).replace('/', chr(92))}")
        stored = con.execute("SELECT path FROM projects").fetchone()
        assert stored is not None
        assert stored[0] == str(d.resolve())


class TestMisc:
    def test_群組裡的_at_後綴要吃掉(self, con):
        """指令動詞可含 @botname 後綴。"""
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
    """指令不進大腦。"""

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


class TestWhitelistBlocksCommands:
    """白名單在 adapter；指令執行在 App。不在白名單則不進 inbox。"""

    @pytest.fixture
    def adapter(self):
        from telebrain.chat.telegram import TelegramAdapter

        return TelegramAdapter(
            "123456:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", [-100], [42]
        )

    def update(self, chat_id: int, text: str, user_id: int = 42):
        from types import SimpleNamespace

        return SimpleNamespace(
            effective_chat=SimpleNamespace(id=chat_id),
            effective_message=SimpleNamespace(
                message_id=1,
                text=text,
                message_thread_id=None,
                from_user=SimpleNamespace(id=user_id),
                reply_to_message=None,
            ),
        )

    @pytest.mark.parametrize(
        "text",
        [
            "/project add evil C:/ --writable",
            "/project writable web on",
            "/project list",
            "/project remove web",
            "/help",
        ],
    )
    async def test_名單外的指令進不了收件匣(self, adapter, text):
        await adapter._on_message(self.update(-999, text), None)
        assert adapter._inbox.empty(), f"{text} 沒有被擋下來"

    async def test_名單內的才進得來(self, adapter):
        await adapter._on_message(self.update(-100, "/project list"), None)
        assert not adapter._inbox.empty()

    @pytest.mark.parametrize(
        "text",
        [
            "/project add evil C:/ --writable",
            "/project writable web on",
            "/help",
        ],
    )
    async def test_群組裡的其他人也擋掉(self, adapter, text):
        """chat 通過但 user 不在白名單時丟棄。"""
        await adapter._on_message(self.update(-100, text, user_id=999), None)
        assert adapter._inbox.empty(), f"{text} 沒有被擋下來"

    async def test_名單外的惡意指令動不到_db(self, adapter, tmp_path):
        """被擋下的訊息不觸及 projects 表。"""
        con = projects.connect(tmp_path / "t.db")
        await adapter._on_message(
            self.update(-999, "/project add evil C:/ --writable"), None
        )
        assert adapter._inbox.empty()
        assert con.execute("SELECT count(*) FROM projects").fetchone()[0] == 0
        con.close()
