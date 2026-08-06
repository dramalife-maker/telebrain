"""MCP 工具。

驗證工具表面、執行緒安全與參數擋下行為。
"""

import pytest

from telebrain.db.userdata import UserDataStore
from telebrain.mcp.tools import Tools, _SCHEDULE_PROMPT_LIST_LIMIT, _schedule_line

GROUP = "-1001234567890"


@pytest.fixture
def store(tmp_path):
    s = UserDataStore(tmp_path / "t.db")
    # 無 projects 寫入 API；測試直接寫 DB。
    s._con.execute(
        "INSERT INTO projects (name, path, writable, description)"
        " VALUES ('web', 'D:/repo/web', 1, '前端'), ('docs', 'D:/repo/docs', 0, '文件')"
    )
    yield s
    s.close()


@pytest.fixture
def tools(store):
    return Tools(store=store, group_id=GROUP, agent_names=["claude-code", "gemini"])


class TestToolSurface:
    """工具名單與存取層寫面約束。"""

    def test_只有查詢與提議兩個_project_工具(self, tools):
        surface = [n for n in dir(tools) if not n.startswith("_")]
        assert [n for n in surface if n.startswith("project_")] == [
            "project_list",
            "project_propose",
        ]

    def test_模型碰得到的存取層寫不了_projects(self, store):
        """UserDataStore 無 projects 寫入方法（D11）。"""
        writers = [
            n
            for n in dir(store)
            if not n.startswith("_")
            and "project" in n
            and n not in ("list_projects", "find_project")
        ]
        assert writers == []

    async def test_記錄用的包裝不會弄壞工具_schema(self):
        """_logged 包裝後 MCP schema 仍正確。"""
        from telebrain.mcp.server import build_mcp

        stub = Tools(store=None, group_id=GROUP, agent_names=[])
        tools_by_name = {t.name: t for t in await build_mcp(stub).list_tools()}

        send = tools_by_name["send_message"]
        assert "chat_id" in send.input_schema["properties"]
        assert "format" in send.input_schema["properties"]
        assert "dispatch" not in tools_by_name

        propose = tools_by_name["project_propose"].input_schema
        assert "writable" not in propose["properties"]

    async def test_註冊到_mcp_的工具就是預期的那幾個(self):
        from telebrain.mcp.server import build_mcp

        stub = Tools(store=None, group_id=GROUP, agent_names=[])
        names = {t.name for t in await build_mcp(stub).list_tools()}
        assert names == {
            "mytodo_add",
            "mytodo_list",
            "mytodo_complete",
            "mytodo_cancel",
            "schedule_add",
            "schedule_list",
            "schedule_get",
            "schedule_edit",
            "schedule_remove",
            "project_list",
            "project_propose",
            "send_message",
        }
        assert "dispatch" not in names
        assert "todo_list" not in names
        assert "todo_add" not in names
        assert "todo_complete" not in names
        assert "todo_cancel" not in names


class TestThreading:
    def test_可以從別的執行緒呼叫(self, tools):
        """工具可從非建立連線的執行緒呼叫。"""
        import threading

        errors: list[Exception] = []

        def call() -> None:
            try:
                tools.send_message(chat_id=GROUP, text="從別的執行緒")
            except Exception as exc:  # noqa: BLE001
                errors.append(exc)

        t = threading.Thread(target=call)
        t.start()
        t.join()

        assert errors == []
        assert tools._relay.pop(GROUP, None) is not None


class TestDispatchRemoved:
    def test_dispatch_不在已註冊工具清單(self, tools):
        from telebrain.mcp.tools import TOOL_NAMES

        assert "dispatch" not in TOOL_NAMES
        assert not hasattr(tools, "dispatch")


class TestSchedule:
    def test_static_排程算得出下次時間(self, tools, store):
        out = tools.schedule_add(
            title="起床",
            kind="static",
            prompt="起床",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        assert "#1" in out
        row = store._con.execute("SELECT * FROM schedules").fetchone()
        assert row["next_run"] is not None
        assert row["kind"] == "static"
        assert row["title"] == "起床"

    def test_排程回報到呼叫時帶入的_chat_id(self, tools, store):
        """chat_id 不是寫死的設定值，是呼叫端傳入什麼就存什麼（可以是別的群組）。"""
        other_group = "-1009999999999"
        tools.schedule_add(
            title="別的群組",
            kind="static",
            prompt="hi",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=other_group,
        )
        row = store._con.execute("SELECT chat_id FROM schedules").fetchone()
        assert row["chat_id"] == other_group

    def test_空_chat_id_被擋下(self, tools, store):
        out = tools.schedule_add(
            title="x",
            kind="static",
            prompt="x",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id="  ",
        )
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_static_帶_agent_type_被擋下(self, tools, store):
        out = tools.schedule_add(
            title="x",
            kind="static",
            prompt="hi",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
            agent_type="claude-code",
        )
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_agent_未知_agent_type_被擋下(self, tools, store):
        out = tools.schedule_add(
            title="x",
            kind="agent",
            prompt="跑測試",
            cron="0 3 * * *",
            is_recurring=True,
            sphere="work",
            chat_id=GROUP,
            agent_type="nope",
            project="web",
        )
        assert "錯誤" in out and "claude-code" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_agent_合法_agent_type_可建立(self, tools, store):
        out = tools.schedule_add(
            title="夜跑測試",
            kind="agent",
            prompt="跑測試",
            cron="0 3 * * *",
            is_recurring=True,
            sphere="work",
            chat_id=GROUP,
            agent_type="claude-code",
            project="web",
        )
        assert "#1" in out
        row = store._con.execute("SELECT * FROM schedules").fetchone()
        assert row["agent_type"] == "claude-code"
        assert row["project_id"] == 1
        assert row["sphere"] == "work"

    def test_排在過去的一次性排程會被擋下(self, tools, store):
        out = tools.schedule_add(
            title="x",
            kind="static",
            prompt="x",
            cron="2020-01-01 09:00",
            is_recurring=False,
            sphere="personal",
            chat_id=GROUP,
        )
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_add_回覆含完整_prompt(self, tools):
        prompt = "完整確認用 prompt " + ("x" * 80)
        out = tools.schedule_add(
            title="確認",
            kind="static",
            prompt=prompt,
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        assert prompt in out

    def test_list_長_prompt_截斷短_prompt_完整(self, tools):
        short = "s" * 40
        long = "L" * 80
        tools.schedule_add(
            title="短",
            kind="static",
            prompt=short,
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        tools.schedule_add(
            title="長",
            kind="static",
            prompt=long,
            cron="0 10 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        listing = tools.schedule_list()
        assert short in listing
        assert f"{short}…" not in listing
        shown = long[:_SCHEDULE_PROMPT_LIST_LIMIT]
        assert f"{shown}…" in listing
        assert long not in listing

    def test_list_含新欄位不含_todo_id(self, tools):
        tools.schedule_add(
            title="早報",
            kind="static",
            prompt="hi",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        listing = tools.schedule_list()
        assert "早報" in listing
        assert "static" in listing
        assert "personal" in listing
        assert "todo_id" not in listing

    def test_取消後_status_變_done(self, tools, store):
        tools.schedule_add(
            title="x",
            kind="static",
            prompt="x",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        assert "取消" in tools.schedule_remove(1)
        row = store._con.execute("SELECT status FROM schedules WHERE id = 1").fetchone()
        assert row["status"] == "done"

    def test_取消失敗的排程(self, tools):
        assert "錯誤" in tools.schedule_remove(999)


class TestScheduleLine:
    """`_schedule_line()` 對 prompt 的截斷／完整輸出。"""

    def _row(self, tools, store, prompt: str):
        tools.schedule_add(
            title="t",
            kind="static",
            prompt=prompt,
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        return store.get_schedule(1)

    @pytest.mark.parametrize(
        "length",
        [40, 60, 61, 200],
        ids=["40", "60", "61", "200"],
    )
    def test_truncate_true_依長度截斷(self, tools, store, length):
        prompt = "p" * length
        line = _schedule_line(self._row(tools, store, prompt), truncate=True)
        if length <= _SCHEDULE_PROMPT_LIST_LIMIT:
            assert prompt in line
            assert f"{prompt}…" not in line
        else:
            shown = prompt[:_SCHEDULE_PROMPT_LIST_LIMIT]
            assert shown in line
            assert f"{shown}…" in line
            assert prompt not in line

    def test_truncate_false_輸出完整_prompt(self, tools, store):
        prompt = "q" * 200
        line = _schedule_line(self._row(tools, store, prompt), truncate=False)
        assert prompt in line


class TestScheduleGet:
    def _add(self, tools, prompt: str, **overrides) -> None:
        kwargs = dict(
            title="早報",
            kind="static",
            prompt=prompt,
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        kwargs.update(overrides)
        tools.schedule_add(**kwargs)

    def test_回傳完整未截斷的_prompt(self, tools):
        prompt = "L" * 80
        self._add(tools, prompt)
        out = tools.schedule_get(1)
        assert "#1" in out
        assert "早報" in out
        assert "static" in out
        assert prompt in out
        assert f"{prompt[:_SCHEDULE_PROMPT_LIST_LIMIT]}…" not in out

    def test_找不到的_id_回錯誤(self, tools):
        assert "錯誤" in (out := tools.schedule_get(999))
        assert "999" in out

    def test_已取消的排程仍查得到且看得到狀態(self, tools):
        self._add(tools, "x")
        tools.schedule_remove(1)
        out = tools.schedule_get(1)
        assert "#1" in out
        assert "done" in out


class TestScheduleEdit:
    def _static(self, tools, **overrides) -> None:
        kwargs = dict(
            title="起床",
            kind="static",
            prompt="起床",
            cron="0 9 * * *",
            is_recurring=True,
            sphere="personal",
            chat_id=GROUP,
        )
        kwargs.update(overrides)
        tools.schedule_add(**kwargs)

    def test_只改有帶的欄位(self, tools, store):
        self._static(tools)
        out = tools.schedule_edit(1, title="起床（改）")
        assert "已更新" in out and "起床（改）" in out
        row = store._con.execute("SELECT * FROM schedules WHERE id = 1").fetchone()
        assert row["title"] == "起床（改）"
        assert row["prompt"] == "起床"
        assert row["cron"] == "0 9 * * *"

    def test_改_cron_會重算下次觸發時間(self, tools, store):
        self._static(tools)
        before = store._con.execute("SELECT next_run FROM schedules WHERE id = 1").fetchone()[0]
        tools.schedule_edit(1, cron="0 10 * * *")
        row = store._con.execute("SELECT cron, next_run FROM schedules WHERE id = 1").fetchone()
        assert row["cron"] == "0 10 * * *"
        assert row["next_run"] != before

    def test_改成過去的一次性時間被擋下且不寫入(self, tools, store):
        self._static(tools)
        out = tools.schedule_edit(1, cron="2020-01-01 09:00", is_recurring=False)
        assert "錯誤" in out
        row = store._con.execute("SELECT cron FROM schedules WHERE id = 1").fetchone()
        assert row["cron"] == "0 9 * * *"

    def test_static_改成_agent_需要_agent_type(self, tools, store):
        self._static(tools)
        out = tools.schedule_edit(1, kind="agent")
        assert "錯誤" in out and "agent_type" in out
        row = store._con.execute("SELECT kind FROM schedules WHERE id = 1").fetchone()
        assert row["kind"] == "static"

    def test_static_改成_agent_帶合法_agent_type_成功(self, tools, store):
        self._static(tools)
        out = tools.schedule_edit(1, kind="agent", agent_type="claude-code", project="web")
        assert "已更新" in out
        row = store._con.execute("SELECT * FROM schedules WHERE id = 1").fetchone()
        assert row["kind"] == "agent"
        assert row["agent_type"] == "claude-code"
        assert row["project_id"] == 1

    def test_agent_改回_static_會清掉_agent_欄位(self, tools, store):
        self._static(
            tools, kind="agent", agent_type="claude-code", project="web",
        )
        tools.schedule_edit(1, kind="static")
        row = store._con.execute("SELECT * FROM schedules WHERE id = 1").fetchone()
        assert row["kind"] == "static"
        assert row["agent_type"] is None
        assert row["agent_model"] is None
        assert row["project_id"] is None

    def test_空字串清掉_project(self, tools, store):
        self._static(tools, kind="agent", agent_type="claude-code", project="web")
        tools.schedule_edit(1, project="")
        row = store._con.execute("SELECT project_id FROM schedules WHERE id = 1").fetchone()
        assert row["project_id"] is None

    def test_空字串清掉_message_thread_id(self, tools, store):
        self._static(tools, message_thread_id="42")
        tools.schedule_edit(1, message_thread_id="")
        row = store._con.execute(
            "SELECT message_thread_id FROM schedules WHERE id = 1"
        ).fetchone()
        assert row["message_thread_id"] is None

    def test_找不到排程(self, tools):
        assert "錯誤" in tools.schedule_edit(999, title="x")

    def test_已取消的排程不能編輯(self, tools):
        self._static(tools)
        tools.schedule_remove(1)
        assert "錯誤" in tools.schedule_edit(1, title="x")

    def test_沒帶任何欄位(self, tools):
        self._static(tools)
        assert "沒有帶任何要改的欄位" in tools.schedule_edit(1)

    def test_edit_回覆含目前完整_prompt(self, tools):
        long_prompt = "編輯前的 prompt " + ("y" * 90)
        self._static(tools, prompt=long_prompt)
        out = tools.schedule_edit(1, title="起床（改）")
        assert long_prompt in out
        new_prompt = "改過後的完整 prompt " + ("z" * 70)
        out2 = tools.schedule_edit(1, prompt=new_prompt)
        assert new_prompt in out2
        assert long_prompt not in out2


class TestTodo:
    def test_新增後列得出來(self, tools):
        tools.mytodo_add("買牛奶", due_at="2026-08-05")
        listing = tools.mytodo_list()
        assert "買牛奶" in listing and "2026-08-05" in listing

    def test_完成後不在_open_裡(self, tools):
        tools.mytodo_add("買牛奶")
        assert "完成" in tools.mytodo_complete(1)
        assert "買牛奶" not in tools.mytodo_list()
        assert "買牛奶" in tools.mytodo_list(status="all")

    def test_重複標記不會假裝成功也不會假裝找不到(self, tools):
        tools.mytodo_add("買牛奶")
        tools.mytodo_complete(1)
        assert "沒有改動" in tools.mytodo_complete(1)

    def test_不存在的待辦(self, tools):
        assert "找不到" in tools.mytodo_complete(999)

    def test_空內容擋下(self, tools):
        assert "錯誤" in tools.mytodo_add("   ")


class TestProjectList:
    def test_標示可寫與唯讀(self, tools):
        out = tools.project_list()
        assert "web [可寫]" in out
        assert "docs [唯讀]" in out


class TestSendMessage:
    def test_合法_format_寫入_relay(self, tools):
        out = tools.send_message(chat_id=GROUP, text="你好", format="markdown")
        assert "錯誤" not in out
        reply = tools._relay.pop(GROUP, None)
        assert reply is not None
        assert reply.text == "你好"
        assert reply.format == "markdown"

    def test_省略_format_預設_plain(self, tools):
        tools.send_message(chat_id=GROUP, text="hi")
        reply = tools._relay.pop(GROUP, None)
        assert reply is not None
        assert reply.format == "plain"

    def test_非法_format_不寫入_relay(self, tools):
        out = tools.send_message(chat_id=GROUP, text="x", format="latex")
        assert "錯誤" in out
        assert "format" in out
        assert tools._relay.pop(GROUP, None) is None

    def test_同一_key_後寫覆蓋先寫(self, tools):
        tools.send_message(chat_id=GROUP, thread_id="9", text="第一", format="plain")
        tools.send_message(chat_id=GROUP, thread_id="9", text="第二", format="html")
        reply = tools._relay.pop(GROUP, "9")
        assert reply is not None
        assert reply.text == "第二"
        assert reply.format == "html"
        assert tools._relay.pop(GROUP, "9") is None

    def test_不檢查白名單(self, tools, monkeypatch):
        called: list[str] = []

        def boom(*_a, **_k):
            called.append("allowed")
            raise AssertionError("不應查白名單")

        monkeypatch.setattr(
            "telebrain.config.ChatConfig",
            type("X", (), {"allowed": property(boom)}),
            raising=False,
        )
        out = tools.send_message(chat_id="-999", text="任意")
        assert "錯誤" not in out
        assert called == []
        reply = tools._relay.pop("-999", None)
        assert reply is not None
        assert reply.text == "任意"

    def test_send_message_不查_thread_ids(self, tools, monkeypatch):
        """Outbound paths do not re-check the chat allowlist / thread_ids。"""
        accessed: list[str] = []

        class BoomAccess:
            @property
            def thread_ids(self):
                accessed.append("thread_ids")
                raise AssertionError("不應查 thread_ids")

            @property
            def user_ids(self):
                accessed.append("user_ids")
                raise AssertionError("不應查 user_ids")

        monkeypatch.setattr(
            "telebrain.config.ChatAccess",
            BoomAccess,
            raising=False,
        )
        out = tools.send_message(chat_id=GROUP, thread_id="99", text="出站")
        assert "錯誤" not in out
        assert accessed == []
        reply = tools._relay.pop(GROUP, "99")
        assert reply is not None
        assert reply.text == "出站"
