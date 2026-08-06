"""聊天軟體上的指令。

驗證指令解析、writable 路徑，及指令不進大腦。
"""

import asyncio
from types import SimpleNamespace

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
        assert "/reset" in out

        out_off = commands.run(con, "/project writable web off")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0
        assert "/reset" in out_off

    def test_值只能是_on_或_off(self, con, repo):
        projects.add(con, name="web", path=str(repo))
        assert "用法" in commands.run(con, "/project writable web yes")
        assert con.execute("SELECT writable FROM projects").fetchone()[0] == 0

    def test_找不到專案會講(self, con):
        assert "找不到" in commands.run(con, "/project writable nope on")


class TestProjectSystem:
    def test_設定文字(self, con, repo):
        projects.add(con, name="crm-tool", path=str(repo))
        out = commands.run(
            con,
            "/project system crm-tool 這個專案是 CRM 工具，改動前先看 CHANGELOG.md",
        )
        assert "錯誤" not in out
        assert "已設定" in out
        row = con.execute(
            "SELECT system_prompt FROM projects WHERE name = 'crm-tool'"
        ).fetchone()
        assert row["system_prompt"] == (
            "這個專案是 CRM 工具，改動前先看 CHANGELOG.md"
        )

    def test_空字串清除(self, con, repo):
        projects.add(con, name="crm-tool", path=str(repo))
        commands.run(con, "/project system crm-tool 先有值")
        out = commands.run(con, '/project system crm-tool ""')
        assert "已清除" in out
        row = con.execute(
            "SELECT system_prompt FROM projects WHERE name = 'crm-tool'"
        ).fetchone()
        assert row["system_prompt"] is None

    def test_查無專案(self, con):
        out = commands.run(con, "/project system not-a-real-project hello")
        assert "錯誤" in out and "找不到" in out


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


class TestReset:
    """/reset 判定：裸指令可執行；多餘參數回用法。"""

    @pytest.mark.parametrize("text", ["/reset", "  /reset", "/reset@SomeBot"])
    def test_裸_reset_要執行(self, text):
        assert commands.take_reset(text) == "do"

    def test_多餘參數回用法且不重載(self):
        assert commands.take_reset("/reset now") == "usage"
        assert commands.take_reset("/reset@SomeBot extra") == "usage"

    @pytest.mark.parametrize("text", ["/project list", "/help", "reset", "/resetting"])
    def test_其他訊息不是_reset(self, text):
        assert commands.take_reset(text) is None


class TestBypass:
    """/bypass 判定：on/off 回對應值；缺參數或參數錯回用法；非 /bypass 回 None。"""

    def test_bypass_on(self):
        assert commands.take_bypass("/bypass on") == "on"

    def test_bypass_off(self):
        assert commands.take_bypass("/bypass off") == "off"

    @pytest.mark.parametrize("text", ["/bypass", "/bypass foo", "/bypass on off"])
    def test_參數錯或缺參數回用法(self, text):
        assert commands.take_bypass(text) == "usage"

    @pytest.mark.parametrize("text", ["/project list", "/help", "bypass on", "/bypassing"])
    def test_其他訊息不是_bypass(self, text):
        assert commands.take_bypass(text) is None

    def test_at_後綴也認得(self):
        assert commands.take_bypass("/bypass@SomeBot on") == "on"


class TestTakeSystem:
    def test_有文字(self):
        assert commands.take_system("/system 這次先不要動 migration") == (
            "這次先不要動 migration"
        )

    def test_空文字清除(self):
        assert commands.take_system("/system") == ""

    def test_空白等同清除(self):
        assert commands.take_system("/system   ") == ""

    def test_at_後綴也認得(self):
        assert commands.take_system("/system@SomeBot hello") == "hello"

    @pytest.mark.parametrize("text", ["/project list", "/help", "system x", "/systematic"])
    def test_其他訊息不是_system(self, text):
        assert commands.take_system(text) is None


class TestMisc:
    def test_群組裡的_at_後綴要吃掉(self, con):
        """指令動詞可含 @botname 後綴。"""
        assert "還沒有註冊" in commands.run(con, "/project@telebrain_bot list")

    def test_不認得的指令給用法而不是沉默(self, con):
        out = commands.run(con, "/nope")
        assert "不認得" in out and "/project" in out

    def test_help(self, con):
        assert "/project writable" in commands.run(con, "/help")

    def test_help_列出_reset(self, con):
        """USAGE 含 /reset 與重載目前 chat/thread session 說明。"""
        for verb in ("/help", "/start"):
            out = commands.run(con, verb)
            assert "/reset" in out
            assert "目前 chat/thread" in out or "對應的 session" in out
            assert "/task" in out
            assert "session" in out.lower() or "大腦" in out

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
                self.threads = []

            async def send(self, conversation_id, text, **kwargs):
                self.sent.append(text)
                return "1"

            async def open_thread(self, conversation_id, title):
                self.threads.append((conversation_id, title))
                return "tid-9"

        class FakeBrain:
            def __init__(self):
                self.handled = []
                self.reloads = []
                self.opened_topics = []
                self.run_in_thread_calls = []
                self.extract_calls = []
                self.switch_calls = []
                self.project_switch_calls = []

            async def handle(self, msg):
                self.handled.append(msg.text)

            async def reload_session(self, chat_id, thread_id=None):
                self.reloads.append((chat_id, thread_id))
                return "大腦 session 已重載。"

            async def switch_agent(self, chat_id, thread_id, agent_name):
                self.switch_calls.append((chat_id, thread_id, agent_name))
                return f"已切換到 agent {agent_name} 並重建 session。"

            async def switch_project(self, chat_id, thread_id, name):
                self.project_switch_calls.append((chat_id, thread_id, name))
                return f"已切換到專案 {name} 並重建 session。"

            async def extract_task(self, description):
                self.extract_calls.append(description)
                return None, (description or "任務")[:128]

            async def open_thread_session(
                self, chat_id, thread_id, project=None, agent_name=None
            ):
                self.opened_topics.append(
                    (chat_id, thread_id, project, agent_name)
                )

            async def run_in_thread(self, chat_id, thread_id, text):
                self.run_in_thread_calls.append((chat_id, thread_id, text))

        class FakeExecutor:
            def __init__(self):
                self.bypass_calls = []

            def set_bypass(self, value):
                self.bypass_calls.append(value)

        class FakeConfig:
            def __init__(self):
                self.chat = SimpleNamespace(
                    admin_id=1,
                    require_mention_for=lambda _chat_id: False,
                )

            def enabled_agents(self):
                return {
                    "claude-code": object(),
                    "cursor": object(),
                }

        app = App.__new__(App)
        app._store = Store(tmp_path / "t.db")
        app._projects_con = projects.connect(tmp_path / "t.db")
        app._chat = FakeChat()
        app._brain = FakeBrain()
        app._executor = FakeExecutor()
        app._config = FakeConfig()
        app._group_id = "-100"
        return app

    def msg(self, text: str, thread_id: str | None = None, sender_id: str = "1"):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id="-100",
            message_id="1",
            sender_id=sender_id,
            text=text,
            thread_id=thread_id,
        )

    async def test_指令不轉給大腦(self, app):
        await app._route(self.msg("/project list"))
        assert app._brain.handled == []
        assert app._chat.sent

    async def test_一般訊息照常給大腦(self, app):
        await app._route(self.msg("幫我看一下 login"))
        assert app._brain.handled == ["幫我看一下 login"]

    async def test_reset_呼叫大腦重載且不進_handle(self, app):
        await app._route(self.msg("/reset"))
        assert app._brain.reloads == [("-100", None)]
        assert app._brain.handled == []
        assert any("已重載" in t for t in app._chat.sent)

    async def test_reset_at_後綴也重載(self, app):
        await app._route(self.msg("/reset@SomeBot"))
        assert app._brain.reloads == [("-100", None)]
        assert app._brain.handled == []

    async def test_reset_多餘參數不重載(self, app):
        await app._route(self.msg("/reset now"))
        assert app._brain.reloads == []
        assert app._brain.handled == []
        assert any("用法" in t for t in app._chat.sent)

    async def test_task_在目前群組開_topic(self, app):
        await app._route(self.msg("/task 修 bug"))
        assert app._chat.threads == [("-100", "修 bug")]
        assert app._brain.opened_topics == [("-100", "tid-9", None, None)]
        assert app._brain.handled == []
        assert any("tid-9" in t for t in app._chat.sent)
        # create_task 非同步；讓其跑完再斷言
        await asyncio.sleep(0)
        assert app._brain.run_in_thread_calls == [
            ("-100", "tid-9", "修 bug")
        ]

    async def test_task_比對到專案時帶_project_並自動執行(self, app, tmp_path):
        from telebrain.db.store import Project

        proj = Project(
            id=1,
            name="crm-tool",
            path=str(tmp_path / "crm"),
            writable=True,
            description="",
        )

        async def extract(description):
            return proj, "執行 crm 更新"

        app._brain.extract_task = extract
        await app._route(self.msg("/task 到 crm-tool 專案中，執行 crm 更新流程"))
        assert app._chat.threads == [("-100", "執行 crm 更新")]
        assert app._brain.opened_topics == [("-100", "tid-9", proj, None)]
        await asyncio.sleep(0)
        assert app._brain.run_in_thread_calls == [
            ("-100", "tid-9", "到 crm-tool 專案中，執行 crm 更新流程")
        ]
        assert any("tid-9" in t for t in app._chat.sent)
        assert app._brain.handled == []

    async def test_task_合法_agent_傳入_open_thread_session(self, app):
        await app._route(
            self.msg("/task --agent cursor 到 crm-tool 專案中，執行更新")
        )
        assert app._brain.opened_topics == [
            ("-100", "tid-9", None, "cursor")
        ]
        assert app._brain.extract_calls == ["到 crm-tool 專案中，執行更新"]
        await asyncio.sleep(0)
        assert app._brain.run_in_thread_calls == [
            ("-100", "tid-9", "到 crm-tool 專案中，執行更新")
        ]
        assert any("--agent" not in c for c in app._brain.extract_calls)

    async def test_task_不合法_agent_不開_topic(self, app):
        await app._route(self.msg("/task --agent nope 做點事"))
        assert app._chat.threads == []
        assert app._brain.opened_topics == []
        assert app._brain.extract_calls == []
        assert app._brain.run_in_thread_calls == []
        assert any("可用 agent" in t for t in app._chat.sent)
        assert any("cursor" in t for t in app._chat.sent)

    async def test_task_指令沒有跨群_chat_id_參數(self):
        """take_task 只吃說明文字，沒有獨立 chat_id 參數。"""
        names = {"claude-code", "cursor"}
        assert commands.take_task("/task 說明", names) == commands.TaskCommand(
            None, "說明"
        )
        assert commands.take_task("/task@Bot", names) == commands.TaskCommand(
            None, ""
        )
        assert "chat_id" not in commands.TASK_USAGE.lower()

    async def test_bypass_on_呼叫_executor_set_bypass(self, app):
        await app._route(self.msg("/bypass on"))
        assert app._executor.bypass_calls == [True]
        assert app._brain.handled == []

    async def test_bypass_off_呼叫_executor_set_bypass(self, app):
        await app._route(self.msg("/bypass off"))
        assert app._executor.bypass_calls == [False]
        assert app._brain.handled == []

    async def test_bypass_缺參數不呼叫_set_bypass_且回用法(self, app):
        await app._route(self.msg("/bypass"))
        assert app._executor.bypass_calls == []
        assert app._brain.handled == []
        assert any("用法" in t for t in app._chat.sent)

    async def test_agent_合法時切換且不開_topic(self, app):
        await app._route(self.msg("/agent cursor", thread_id="55"))
        assert app._brain.switch_calls == [("-100", "55", "cursor")]
        assert app._chat.threads == []
        assert app._brain.opened_topics == []
        assert any("cursor" in t for t in app._chat.sent)

    async def test_agent_一般對話也可切換(self, app):
        await app._route(self.msg("/agent cursor"))
        assert app._brain.switch_calls == [("-100", None, "cursor")]
        assert app._chat.threads == []

    async def test_agent_非法不呼叫_brain(self, app):
        await app._route(self.msg("/agent nope"))
        assert app._brain.switch_calls == []
        assert app._chat.threads == []
        assert any("可用 agent" in t for t in app._chat.sent)
        assert any("cursor" in t for t in app._chat.sent)

    def _seed_projects(self, app, tmp_path):
        a = tmp_path / "crm"
        b = tmp_path / "other"
        a.mkdir()
        b.mkdir()
        app._store._con.execute(
            "INSERT INTO projects (name, path, writable) VALUES (?, ?, 1)",
            ("crm-tool", str(a)),
        )
        app._store._con.execute(
            "INSERT INTO projects (name, path, writable) VALUES (?, ?, 0)",
            ("other-tool", str(b)),
        )
        return a, b

    async def test_project_switch_手動_topic_首次綁定(self, app, tmp_path):
        self._seed_projects(app, tmp_path)
        await app._route(
            self.msg("/project switch crm-tool", thread_id="manual-1")
        )
        assert app._brain.project_switch_calls == [
            ("-100", "manual-1", "crm-tool")
        ]
        assert app._chat.threads == []
        assert app._brain.opened_topics == []
        assert app._brain.handled == []

    async def test_project_switch_已綁定_topic_切換(self, app, tmp_path):
        self._seed_projects(app, tmp_path)
        app._store.upsert_session(
            "-100", "tid-task", "old-acp", "claude-code", 1
        )
        await app._route(
            self.msg("/project switch other-tool", thread_id="tid-task")
        )
        assert app._brain.project_switch_calls == [
            ("-100", "tid-task", "other-tool")
        ]
        assert app._chat.threads == []

    async def test_project_switch_一般對話(self, app, tmp_path):
        self._seed_projects(app, tmp_path)
        await app._route(self.msg("/project switch crm-tool"))
        assert app._brain.project_switch_calls == [
            ("-100", None, "crm-tool")
        ]
        assert app._chat.threads == []

    async def test_project_switch_無效名稱不呼叫_brain_也不改_sessions(
        self, app, tmp_path
    ):
        self._seed_projects(app, tmp_path)
        app._store.upsert_session(
            "-100", "tid-1", "acp-1", "claude-code", 1, system_prompt="S"
        )
        before = app._store.get_session("-100", "tid-1")

        await app._route(
            self.msg("/project switch not-a-real-project", thread_id="tid-1")
        )

        assert app._brain.project_switch_calls == []
        after = app._store.get_session("-100", "tid-1")
        assert after is not None
        assert after.project_id == before.project_id
        assert after.agent == before.agent
        assert after.acp_session_id == before.acp_session_id
        assert after.system_prompt == before.system_prompt
        assert any("可用專案" in t for t in app._chat.sent)
        assert any("crm-tool" in t for t in app._chat.sent)


class TestAdminOnlyCommands:
    """Only the configured admin can trigger slash commands。"""

    @pytest.fixture
    def app(self, tmp_path):
        from telebrain.__main__ import App
        from telebrain.db.store import Store

        class FakeChat:
            max_message_length = 4096

            def __init__(self):
                self.sent = []
                self.threads = []

            async def send(self, conversation_id, text, **kwargs):
                self.sent.append(text)
                return "1"

            async def open_thread(self, conversation_id, title):
                self.threads.append((conversation_id, title))
                return "tid-9"

        class FakeBrain:
            def __init__(self):
                self.handled = []

            async def handle(self, msg):
                self.handled.append(msg.text)

            async def reload_session(self, chat_id, thread_id=None):
                return "大腦 session 已重載。"

            async def extract_task(self, description):
                return None, (description or "任務")[:128]

            async def open_thread_session(
                self, chat_id, thread_id, project=None, agent_name=None
            ):
                return None

            async def run_in_thread(self, chat_id, thread_id, text):
                return None

        class FakeConfig:
            def __init__(self):
                self.chat = SimpleNamespace(
                    admin_id=1,
                    require_mention_for=lambda _chat_id: False,
                )

            def enabled_agents(self):
                return {"claude-code": object(), "cursor": object()}

        app = App.__new__(App)
        app._store = Store(tmp_path / "t.db")
        app._projects_con = projects.connect(tmp_path / "t.db")
        app._chat = FakeChat()
        app._brain = FakeBrain()
        app._executor = SimpleNamespace(set_bypass=lambda _v: None)
        app._config = FakeConfig()
        app._group_id = "-100"
        return app

    def msg(self, text: str, sender_id: str = "1"):
        from telebrain.chat.base import IncomingMessage

        return IncomingMessage(
            conversation_id="-100",
            message_id="1",
            sender_id=sender_id,
            text=text,
        )

    @pytest.mark.parametrize(
        "text",
        [
            "/task 到 crm-tool 專案中，執行 crm 更新流程",
            "/project list",
            "/reset",
            "/bypass on",
        ],
    )
    async def test_admin_可送出指令(self, app, text, monkeypatch):
        take_calls: list[str] = []
        real_take_reset = commands.take_reset

        def wrap_reset(t):
            take_calls.append("take_reset")
            return real_take_reset(t)

        monkeypatch.setattr(commands, "take_reset", wrap_reset)
        await app._route(self.msg(text, sender_id="1"))
        assert take_calls or app._chat.sent
        assert app._brain.handled == []

    async def test_非_admin_指令靜默丟棄(self, app, monkeypatch, caplog):
        import logging

        take_calls: list[str] = []

        def boom(*_a, **_k):
            take_calls.append("called")
            raise AssertionError("不應解析指令")

        monkeypatch.setattr(commands, "take_reset", boom)
        monkeypatch.setattr(commands, "take_bypass", boom)
        monkeypatch.setattr(commands, "take_agent", boom)
        monkeypatch.setattr(commands, "take_task", boom)
        monkeypatch.setattr(commands, "take_system", boom)
        monkeypatch.setattr(commands, "run", boom)

        with caplog.at_level(logging.WARNING):
            await app._route(self.msg("/task 修 bug", sender_id="999"))

        assert take_calls == []
        assert app._chat.sent == []
        assert app._brain.handled == []
        assert "999" in caplog.text or "admin" in caplog.text.lower()

    async def test_非_admin_一般對話不受影響(self, app):
        await app._route(self.msg("幫我看一下 login", sender_id="999"))
        assert app._brain.handled == ["幫我看一下 login"]
        assert app._chat.sent == []


class TestTakeAgent:
    """take_agent：/agent <名稱> 解析與驗證。"""

    NAMES = {"claude-code", "cursor"}

    def test_合法名稱(self):
        assert commands.take_agent("/agent cursor", self.NAMES) == "cursor"

    def test_未知名稱(self):
        assert commands.take_agent("/agent nope", self.NAMES) == "usage"

    def test_缺參數(self):
        assert commands.take_agent("/agent", self.NAMES) == "usage"

    def test_at_後綴(self):
        assert commands.take_agent("/agent@Bot cursor", self.NAMES) == "cursor"

    def test_不是_agent_指令(self):
        assert commands.take_agent("/reset", self.NAMES) is None
        assert commands.take_agent("普通訊息", self.NAMES) is None

    def test_usage_含可用清單(self):
        text = commands.agent_usage(self.NAMES)
        assert "用法" in text
        assert "cursor" in text
        assert "claude-code" in text


class TestTakeProjectSwitch:
    """take_project_switch：/project switch <名稱>|none 解析與驗證。"""

    NAMES = {"crm-tool", "other-tool"}

    def test_合法專案名稱(self):
        assert (
            commands.take_project_switch("/project switch crm-tool", self.NAMES)
            == "crm-tool"
        )

    def test_none_各種大小寫(self):
        for token in ("none", "NONE", "None"):
            assert (
                commands.take_project_switch(
                    f"/project switch {token}", self.NAMES
                )
                == "none"
            )

    def test_查無名稱(self):
        assert (
            commands.take_project_switch(
                "/project switch not-a-real-project", self.NAMES
            )
            == "usage"
        )

    def test_缺名稱(self):
        assert (
            commands.take_project_switch("/project switch", self.NAMES)
            == "usage"
        )

    def test_不是_project_switch(self):
        assert commands.take_project_switch("/project list", self.NAMES) is None
        assert commands.take_project_switch("/agent cursor", self.NAMES) is None
        assert commands.take_project_switch("普通訊息", self.NAMES) is None

    def test_usage_含可用清單與_none(self):
        text = commands.project_switch_usage(self.NAMES)
        assert "/project switch" in text
        assert "none" in text
        assert "crm-tool" in text
        assert "other-tool" in text

    def test_USAGE_列出_project_switch(self):
        assert "/project switch" in commands.USAGE
        assert "none" in commands.USAGE


class TestTakeTaskAgent:
    """take_task：--agent flag 解析與驗證。"""

    NAMES = {"claude-code", "cursor"}

    def test_無_agent(self):
        assert commands.take_task("/task 修 bug", self.NAMES) == commands.TaskCommand(
            None, "修 bug"
        )

    def test_合法_agent(self):
        assert commands.take_task(
            "/task --agent cursor 到 crm 做更新", self.NAMES
        ) == commands.TaskCommand("cursor", "到 crm 做更新")

    def test_em_dash_agent_也辨識(self):
        """Telegram／輸入法常把 -- 轉成 —。"""
        assert commands.take_task(
            "/task —agent cursor 我的待辦事項", self.NAMES
        ) == commands.TaskCommand("cursor", "我的待辦事項")

    def test_en_dash_agent_也辨識(self):
        assert commands.take_task(
            "/task –agent cursor 做點事", self.NAMES
        ) == commands.TaskCommand("cursor", "做點事")

    def test_不合法_agent(self):
        assert (
            commands.take_task("/task --agent nope 做點事", self.NAMES) == "usage"
        )

    def test_停用的_agent_視為不合法(self):
        # agent_names 只含 enabled；停用者不在集合內。
        assert (
            commands.take_task("/task --agent gemini 做點事", self.NAMES) == "usage"
        )

    def test_agent_沒接值(self):
        assert commands.take_task("/task --agent", self.NAMES) == "usage"

    def test_agent_出現在非緊接位置視為描述(self):
        result = commands.take_task(
            "/task 修 --agent cursor 那個 bug", self.NAMES
        )
        assert result == commands.TaskCommand(
            None, "修 --agent cursor 那個 bug"
        )

    def test_不是_task_回_none(self):
        assert commands.take_task("/reset", self.NAMES) is None
        assert commands.take_task("普通訊息", self.NAMES) is None


class TestWhitelistBlocksCommands:
    """白名單在 adapter；指令執行在 App。不在白名單則不進 inbox。"""

    @pytest.fixture
    def adapter(self):
        from telebrain.chat.telegram import TelegramAdapter

        return TelegramAdapter(
            "123456:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", {-100: [42]}
        )

    def update(self, chat_id: int, text: str, user_id: int = 42):
        from types import SimpleNamespace

        return SimpleNamespace(
            effective_chat=SimpleNamespace(id=chat_id, type="supergroup"),
            effective_message=SimpleNamespace(
                message_id=1,
                text=text,
                message_thread_id=None,
                from_user=SimpleNamespace(id=user_id),
                reply_to_message=None,
                parse_entities=lambda _types: {},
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
