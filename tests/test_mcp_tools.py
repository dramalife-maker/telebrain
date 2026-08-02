"""MCP 工具。

重點不在 CRUD 會不會動，在於**工具表面**：大腦只能透過這些方法碰到系統，
所以「哪些工具存在」跟「錯誤的參數會不會被擋下」才是要鎖住的東西。
"""

import pytest

from telebrain.db.userdata import UserDataStore
from telebrain.mcp.tools import Tools

GROUP = "-1001234567890"


@pytest.fixture
def store(tmp_path):
    s = UserDataStore(tmp_path / "t.db")
    # 專案沒有新增用的 API（那是刻意的），測試直接寫 DB 模擬人手動註冊。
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
    """哪些工具存在是安全決策，不是實作細節。"""

    def test_只有查詢與提議兩個_project_工具(self, tools):
        surface = [n for n in dir(tools) if not n.startswith("_")]
        assert [n for n in surface if n.startswith("project_")] == [
            "project_list",
            "project_propose",
        ]

    def test_模型碰得到的存取層寫不了_projects(self, store):
        """註冊專案就是授予檔案存取權（D11）。

        project_propose 只寫 project_proposals，實際寫 projects 的程式碼
        在 projects.py，只有指令列與 approvals 那條確認過的路徑用得到。
        UserDataStore 這一側連方法都不該有。
        """
        writers = [
            n
            for n in dir(store)
            if not n.startswith("_")
            and "project" in n
            and n not in ("list_projects", "find_project")
        ]
        assert writers == []

    async def test_記錄用的包裝不會弄壞工具_schema(self):
        """build_mcp 會把每個方法包一層 logging。

        schema 是從 signature 推出來的，包裝沒處理好的話會變成 (*args, **kwargs)，
        模型就完全不知道該傳什麼——而且是安靜地壞掉。
        """
        from telebrain.mcp.server import build_mcp

        stub = Tools(store=None, group_id=GROUP, agent_names=[])
        tools_by_name = {t.name: t for t in await build_mcp(stub).list_tools()}

        dispatch = tools_by_name["dispatch"]
        assert set(dispatch.input_schema.get("required") or []) == {"task", "project"}
        assert "agent" in dispatch.input_schema["properties"]
        assert "不會等 agent 做完" in (dispatch.description or "")

        propose = tools_by_name["project_propose"].input_schema
        assert "writable" not in propose["properties"]

    async def test_註冊到_mcp_的工具就是預期的那幾個(self):
        from telebrain.mcp.server import build_mcp

        stub = Tools(store=None, group_id=GROUP, agent_names=[])
        names = {t.name for t in await build_mcp(stub).list_tools()}
        assert names == {
            "todo_add",
            "todo_list",
            "todo_complete",
            "todo_cancel",
            "schedule_add",
            "schedule_list",
            "schedule_remove",
            "project_list",
            "project_propose",
            "dispatch",
        }


class TestThreading:
    def test_可以從別的執行緒呼叫(self, tools, store):
        """MCP SDK 把同步的工具函式丟到 worker thread pool 跑。

        sqlite 連線預設綁死建立它的那條執行緒，所以少了 check_same_thread=False
        的話**每一次**工具呼叫都會失敗——而且是在真的接上 agent 之後才會發現。
        """
        import threading

        errors: list[Exception] = []

        def call() -> None:
            try:
                tools.dispatch(task="從別的執行緒", project="web")
            except Exception as exc:  # noqa: BLE001
                errors.append(exc)

        t = threading.Thread(target=call)
        t.start()
        t.join()

        assert errors == []
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 1


class TestDispatch:
    def test_派工建出一筆_pending_run(self, tools, store):
        out = tools.dispatch(task="修 login bug", project="web")
        assert "run #1" in out and "web" in out

        row = store._con.execute("SELECT * FROM runs WHERE id = 1").fetchone()
        assert row["status"] == "pending"
        assert row["action_type"] == "agent"
        assert row["interactive"] == 1

    def test_結果只會送到設定裡的群組(self, tools, store):
        """origin_chat_id 不是參數——大腦不能指定輸出要送去哪裡。"""
        tools.dispatch(task="x", project="web")
        row = store._con.execute("SELECT origin_chat_id FROM runs").fetchone()
        assert row["origin_chat_id"] == GROUP

    def test_沒註冊的專案不會建出_run(self, tools, store):
        out = tools.dispatch(task="rm -rf", project="C:/Windows")
        assert "錯誤" in out
        assert "web" in out  # 順便告訴它有哪些可用的
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 0

    def test_investigate_會標成不同的_action_type(self, tools, store):
        """executor 靠這個欄位決定要不要用 PLAN 模式（完全不執行工具）。"""
        tools.dispatch(task="看看為什麼慢", project="web", mode="investigate")
        row = store._con.execute("SELECT action_type FROM runs").fetchone()
        assert row["action_type"] == "investigate"

    def test_唯讀專案要在回覆裡講清楚(self, tools):
        """否則大腦會跟使用者說「開始改了」，實際上每個動作都被擋下。"""
        assert "唯讀" in tools.dispatch(task="改 typo", project="docs")

    def test_不存在的_agent_當場擋下(self, tools, store):
        out = tools.dispatch(task="x", project="web", agent="gpt")
        assert "錯誤" in out and "claude-code" in out
        assert store._con.execute("SELECT count(*) c FROM runs").fetchone()["c"] == 0

    @pytest.mark.parametrize("task", ["", "   "])
    def test_空任務擋下(self, tools, task):
        assert "錯誤" in tools.dispatch(task=task, project="web")

    def test_未知的_mode_擋下(self, tools):
        assert "錯誤" in tools.dispatch(task="x", project="web", mode="yolo")


class TestSchedule:
    def test_notify_排程算得出下次時間(self, tools, store):
        out = tools.schedule_add(
            trigger_type="cron", spec="0 9 * * *", action="notify", content="起床"
        )
        assert "#1" in out
        row = store._con.execute("SELECT * FROM schedules").fetchone()
        assert row["next_run_at"] is not None
        assert row["action_type"] == "notify"

    def test_不開放_shell(self, tools):
        """schema 裡有 shell 這個值，但排程的裸 shell 沒有專案範圍，
        等於繞過 permissions.decide()。工具層直接不收。"""
        assert "錯誤" in tools.schedule_add(
            trigger_type="cron", spec="0 9 * * *", action="shell", content="rm -rf /"
        )

    def test_agent_排程要指定專案(self, tools, store):
        out = tools.schedule_add(
            trigger_type="cron", spec="0 3 * * *", action="agent", content="跑測試"
        )
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_agent_排程存的是_project_id(self, tools, store):
        import json

        tools.schedule_add(
            trigger_type="cron",
            spec="0 3 * * *",
            action="agent",
            content="跑測試",
            project="web",
        )
        row = store._con.execute("SELECT action_payload FROM schedules").fetchone()
        assert json.loads(row["action_payload"])["project_id"] == 1

    def test_排在過去的一次性排程會被擋下(self, tools, store):
        """不擋的話 next_run_at 會是 NULL，排程安安靜靜地永遠不觸發。"""
        out = tools.schedule_add(
            trigger_type="once", spec="2020-01-01 09:00", action="notify", content="x"
        )
        assert "錯誤" in out
        assert store._con.execute("SELECT count(*) c FROM schedules").fetchone()["c"] == 0

    def test_綁到不存在的待辦會被擋下(self, tools):
        out = tools.schedule_add(
            trigger_type="cron",
            spec="0 9 * * *",
            action="notify",
            content="x",
            todo_id=999,
        )
        assert "錯誤" in out

    def test_刪不存在的排程(self, tools):
        assert "錯誤" in tools.schedule_remove(999)


class TestTodo:
    def test_新增後列得出來(self, tools):
        tools.todo_add("買牛奶", due_at="2026-08-05")
        listing = tools.todo_list()
        assert "買牛奶" in listing and "2026-08-05" in listing

    def test_完成後不在_open_裡(self, tools):
        tools.todo_add("買牛奶")
        assert "完成" in tools.todo_complete(1)
        assert "買牛奶" not in tools.todo_list()
        assert "買牛奶" in tools.todo_list(status="all")

    def test_重複標記不會假裝成功也不會假裝找不到(self, tools):
        tools.todo_add("買牛奶")
        tools.todo_complete(1)
        assert "沒有改動" in tools.todo_complete(1)

    def test_不存在的待辦(self, tools):
        assert "找不到" in tools.todo_complete(999)

    def test_空內容擋下(self, tools):
        assert "錯誤" in tools.todo_add("   ")


class TestProjectList:
    def test_標示可寫與唯讀(self, tools):
        out = tools.project_list()
        assert "web [可寫]" in out
        assert "docs [唯讀]" in out
