"""MCP 工具。

驗證工具表面、執行緒安全與參數擋下行為。
"""

import pytest

from telebrain.db.userdata import UserDataStore
from telebrain.mcp.tools import Tools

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

        dispatch = tools_by_name["dispatch"]
        assert set(dispatch.input_schema.get("required") or []) == {
            "task", "project", "chat_id",
        }
        assert "agent" in dispatch.input_schema["properties"]
        assert "不會等 agent 做完" in (dispatch.description or "")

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
            "schedule_edit",
            "schedule_remove",
            "project_list",
            "project_propose",
            "dispatch",
        }
        assert "todo_list" not in names
        assert "todo_add" not in names
        assert "todo_complete" not in names
        assert "todo_cancel" not in names


class TestThreading:
    def test_可以從別的執行緒呼叫(self, tools, store):
        """工具可從非建立連線的執行緒呼叫。"""
        import threading

        errors: list[Exception] = []

        def call() -> None:
            try:
                tools.dispatch(task="從別的執行緒", project="web", chat_id=GROUP)
            except Exception as exc:  # noqa: BLE001
                errors.append(exc)

        t = threading.Thread(target=call)
        t.start()
        t.join()

        assert errors == []
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 1


class TestDispatch:
    def test_派工建出一筆_pending_run(self, tools, store):
        out = tools.dispatch(task="修 login bug", project="web", chat_id=GROUP)
        assert "run #1" in out and "web" in out

        row = store._con.execute("SELECT * FROM runs WHERE id = 1").fetchone()
        assert row["status"] == "pending"
        assert row["action_type"] == "agent"
        assert row["interactive"] == 1

    def test_結果回報到呼叫時帶入的_chat_id(self, tools, store):
        """origin_chat_id 不是寫死的設定值，是呼叫端傳入什麼就存什麼。"""
        other_group = "-1009999999999"
        tools.dispatch(task="x", project="web", chat_id=other_group)
        row = store._con.execute("SELECT origin_chat_id FROM runs").fetchone()
        assert row["origin_chat_id"] == other_group

    def test_空_chat_id_被擋下(self, tools, store):
        out = tools.dispatch(task="x", project="web", chat_id="  ")
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 0

    def test_沒註冊的專案不會建出_run(self, tools, store):
        out = tools.dispatch(task="rm -rf", project="C:/Windows", chat_id=GROUP)
        assert "錯誤" in out
        assert "web" in out  # 順便告訴它有哪些可用的
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 0

    def test_investigate_會標成不同的_action_type(self, tools, store):
        """mode=investigate → action_type=investigate。"""
        tools.dispatch(task="看看為什麼慢", project="web", chat_id=GROUP, mode="investigate")
        row = store._con.execute("SELECT action_type FROM runs").fetchone()
        assert row["action_type"] == "investigate"

    def test_唯讀專案要在回覆裡講清楚(self, tools):
        """唯讀專案回覆含「唯讀」。"""
        assert "唯讀" in tools.dispatch(task="改 typo", project="docs", chat_id=GROUP)

    def test_不存在的_agent_當場擋下(self, tools, store):
        out = tools.dispatch(task="x", project="web", chat_id=GROUP, agent="gpt")
        assert "錯誤" in out and "claude-code" in out
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 0

    @pytest.mark.parametrize("task", ["", "   "])
    def test_空任務擋下(self, tools, task):
        assert "錯誤" in tools.dispatch(task=task, project="web", chat_id=GROUP)

    def test_未知的_mode_擋下(self, tools):
        assert "錯誤" in tools.dispatch(task="x", project="web", chat_id=GROUP, mode="yolo")


class TestUserDataRuns:
    """派工交接點：runs 的寫入與 topic 查詢。"""

    def _run(self, store, **overrides) -> int:
        kwargs = dict(
            origin_chat_id=GROUP,
            action_type="agent",
            payload={"task": "x"},
            project_id=1,
            agent="claude-code",
        )
        kwargs.update(overrides)
        return store.create_run(**kwargs)

    def test_帶入_topic_與_session_時如實寫入(self, store):
        run_id = self._run(store, message_thread_id="t1", resume_session_id="s1")
        row = store._con.execute("SELECT * FROM runs WHERE id = ?", (run_id,)).fetchone()
        assert row["message_thread_id"] == "t1"
        assert row["resume_session_id"] == "s1"

    def test_不帶_topic_與_session_時兩欄為空(self, store):
        run_id = self._run(store)
        row = store._con.execute("SELECT * FROM runs WHERE id = ?", (run_id,)).fetchone()
        assert row["message_thread_id"] is None
        assert row["resume_session_id"] is None

    def test_topic_查詢在同一_topic_多筆_run_上的回傳值(self, store):
        first = self._run(store, message_thread_id="t1")
        store._con.execute(
            "UPDATE runs SET status = 'ok', acp_session_id = 's1' WHERE id = ?",
            (first,),
        )
        middle = self._run(store, message_thread_id="t1")
        store._con.execute(
            "UPDATE runs SET status = 'ok', acp_session_id = 's2' WHERE id = ?",
            (middle,),
        )
        last = self._run(store, message_thread_id="t1")
        store._con.execute("UPDATE runs SET status = 'running' WHERE id = ?", (last,))
        # 另一個 topic 不該被算進來。
        self._run(store, message_thread_id="t2")

        assert store.get_run(middle)["id"] == middle
        latest = store.latest_run_in_thread("t1")
        assert latest["id"] == last
        assert latest["project_name"] == "web"
        assert store.active_run_in_thread("t1") == last
        assert store.first_run_id_in_thread("t1") == first

    def test_topic_沒有_run_時查詢回_None(self, store):
        assert store.get_run(999) is None
        assert store.latest_run_in_thread("nope") is None
        assert store.active_run_in_thread("nope") is None
        assert store.first_run_id_in_thread("nope") is None


class TestDispatchResume:
    """resume_run：接回既有 topic 與 session。"""

    def _previous(
        self,
        store,
        *,
        thread="t1",
        project_id=1,
        agent="claude-code",
        session="s1",
        status="ok",
        action_type="agent",
    ) -> int:
        run_id = store.create_run(
            origin_chat_id=GROUP,
            action_type=action_type,
            payload={"task": "前一輪"},
            project_id=project_id,
            agent=agent,
            message_thread_id=thread,
        )
        store._con.execute(
            "UPDATE runs SET status = ?, acp_session_id = ? WHERE id = ?",
            (status, session, run_id),
        )
        return run_id

    def _created(self, store, after: int):
        return store._con.execute(
            "SELECT * FROM runs WHERE id > ? ORDER BY id DESC LIMIT 1", (after,)
        ).fetchone()

    def test_接續時建出的_run_帶原_topic_與_session(self, tools, store):
        previous = self._previous(store)
        out = tools.dispatch(
            task="繼續看 login", project="web", chat_id=GROUP, resume_run=previous
        )
        assert "錯誤" not in out
        row = self._created(store, previous)
        assert row["message_thread_id"] == "t1"
        assert row["resume_session_id"] == "s1"
        assert row["status"] == "pending"

    def test_不帶_resume_run_時不接_topic(self, tools, store):
        previous = self._previous(store)
        tools.dispatch(task="另一件事", project="web", chat_id=GROUP)
        row = self._created(store, previous)
        assert row["message_thread_id"] is None
        assert row["resume_session_id"] is None

    def _at(self, store, run_id: int, *, session: str | None, thread="t1") -> None:
        """指定編號插入一筆已結束的 run，對齊 spec 例子的編號。"""
        store._con.execute(
            "INSERT INTO runs (id, source, project_id, origin_chat_id, action_type,"
            " payload, status, agent, acp_session_id, message_thread_id)"
            " VALUES (?, 'chat', 1, ?, 'agent', '{}', 'ok', 'claude-code', ?, ?)",
            (run_id, GROUP, session, thread),
        )

    def test_帶_topic_內任一編號都接到最後一筆的_session(self, tools, store):
        self._at(store, 7, session="s1")
        self._at(store, 9, session="s2")
        self._at(store, 12, session="s3")

        tools.dispatch(task="接舊編號", project="web", chat_id=GROUP, resume_run=7)
        by_old = self._created(store, 12)
        assert by_old["resume_session_id"] == "s3"
        assert by_old["message_thread_id"] == "t1"
        store._con.execute("UPDATE runs SET status = 'ok' WHERE id = ?", (by_old["id"],))

        tools.dispatch(task="接最後一筆", project="web", chat_id=GROUP, resume_run=12)
        by_latest = self._created(store, by_old["id"])
        assert by_latest["resume_session_id"] == "s3"
        assert by_latest["message_thread_id"] == "t1"

    def test_接續後的回覆用_topic_第一筆的編號(self, tools, store):
        self._at(store, 7, session="s1")
        self._at(store, 9, session="s2")
        out = tools.dispatch(task="接續", project="web", chat_id=GROUP, resume_run=9)
        assert "#7" in out
        assert "#9" not in out

    def test_最後一筆沒有_session_時照樣接_topic(self, tools, store):
        previous = self._previous(store, session=None)
        out = tools.dispatch(
            task="再試一次", project="web", chat_id=GROUP, resume_run=previous
        )
        assert "錯誤" not in out
        row = self._created(store, previous)
        assert row["message_thread_id"] == "t1"
        assert row["resume_session_id"] is None

    def test_agent_衝突時沿用_topic_現有的_agent(self, tools, store):
        previous = self._previous(store, agent="claude-code")
        out = tools.dispatch(
            task="繼續",
            project="web",
            chat_id=GROUP,
            agent="gemini",
            resume_run=previous,
        )
        assert "錯誤" not in out
        assert self._created(store, previous)["agent"] == "claude-code"

    def test_接續時無效的_agent_參數被忽略(self, tools, store):
        previous = self._previous(store, agent="claude-code")
        out = tools.dispatch(
            task="繼續",
            project="web",
            chat_id=GROUP,
            agent="no-such-agent",
            resume_run=previous,
        )
        assert "錯誤" not in out
        assert self._created(store, previous)["agent"] == "claude-code"

    def test_mode_以本次呼叫為準(self, tools, store):
        previous = self._previous(store, action_type="agent")
        tools.dispatch(
            task="只看不動",
            project="web",
            chat_id=GROUP,
            mode="investigate",
            resume_run=previous,
        )
        assert self._created(store, previous)["action_type"] == "investigate"

    def _count(self, store) -> int:
        return store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"]

    def test_找不到的_resume_run_被擋下(self, tools, store):
        out = tools.dispatch(task="x", project="web", chat_id=GROUP, resume_run=999)
        assert "錯誤" in out and "999" in out
        assert self._count(store) == 0

    def test_沒有_topic_的_run_不能接續(self, tools, store):
        previous = store.create_run(
            origin_chat_id=GROUP,
            action_type="agent",
            payload={},
            project_id=1,
            agent="claude-code",
        )
        out = tools.dispatch(task="x", project="web", chat_id=GROUP, resume_run=previous)
        assert "錯誤" in out and "topic" in out
        assert self._count(store) == 1

    def test_專案不符被擋下(self, tools, store):
        previous = self._previous(store, project_id=1)
        out = tools.dispatch(task="x", project="docs", chat_id=GROUP, resume_run=previous)
        assert "錯誤" in out and "web" in out
        assert self._count(store) == 1

    @pytest.mark.parametrize("status", ["pending", "running", "waiting_input"])
    def test_topic_還有未結束的_run_時被擋下(self, tools, store, status):
        previous = self._previous(store, status=status)
        out = tools.dispatch(task="x", project="web", chat_id=GROUP, resume_run=previous)
        assert "錯誤" in out and "還在跑" in out
        assert self._count(store) == 1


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
