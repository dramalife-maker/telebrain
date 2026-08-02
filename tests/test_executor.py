"""Executor 的分類與 Store 的狀態流轉。

重點在動作分類：agent 送來的 tool kind 是字串，我們照它決定要不要放行。
認不得的字串必須落到最嚴格的那一類，否則 agent 換個名字就繞過權限。
"""

import pytest

from telebrain.executor import _ACTION_BY_KIND, _compose_report, _fit
from telebrain.permissions import Action, Context, Decision, Trigger, decide


def classify(kind: str) -> Action:
    return _ACTION_BY_KIND.get(kind.lower(), Action.WRITE)


class TestActionClassification:
    @pytest.mark.parametrize("kind", ["execute", "EXECUTE", "Execute"])
    def test_execute_是_shell(self, kind):
        assert classify(kind) is Action.SHELL

    @pytest.mark.parametrize("kind", ["read", "search", "fetch"])
    def test_無副作用的都是_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["", "something_new", "未知", "delete_everything"])
    def test_認不得的一律當成_write(self, kind):
        """保守預設：agent 換個 kind 名稱不該讓它從唯讀專案裡取得寫入權。"""
        assert classify(kind) is Action.WRITE

    def test_未知種類在唯讀專案會被擋下(self):
        """把分類跟決策串起來看，確認保守預設真的有防護效果。"""
        decision = decide(
            Context(
                action=classify("brand_new_tool"),
                trigger=Trigger.CHAT,
                writable=False,
            )
        )
        assert decision is Decision.DENY


class TestWorkerHasNoMcp:
    """工人不掛 telebrain 的 MCP。

    掛上去工人手上就有 dispatch，工人能再生工人——那條遞迴沒有人在看著。
    工人的職責是在指定 repo 裡做事然後回報，其餘都是大腦的事。
    """

    def test_開_session_時不帶_mcp_servers(self):
        import inspect

        from telebrain.executor import Executor

        source = inspect.getsource(Executor._execute)
        assert "mcp_servers" not in source

    def test_建構時不收_mcp_參數(self):
        import inspect

        from telebrain.executor import Executor

        assert "mcp" not in inspect.signature(Executor.__init__).parameters

    def test_kind_other_仍然落到_write(self):
        """實測 MCP 工具的 kind 是 'other'，agent 自己的工具也可能是。

        認不得就當 WRITE 這條保守預設不因為工人不掛 MCP 而放寬。
        """
        assert classify("other") is Action.WRITE


class TestTranscriptFilter:
    """讀檔、搜尋不進進度訊息。

    agent 一個任務可能讀幾十次檔，全貼出來的話真正重要的
    「它改了什麼、跑了什麼指令」會被淹掉。
    """

    @pytest.mark.parametrize("kind", ["read", "search", "fetch", "think"])
    def test_無副作用的動作被歸類成_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["execute", "edit", "delete", "未知"])
    def test_有副作用的都留著(self, kind):
        assert classify(kind) is not Action.READ

    def test_有讀取時標題列要顯示次數(self):
        """全濾掉的話，只讀不寫的任務看起來像卡住了。"""
        from telebrain.executor import _header

        assert "讀取 12 次" in _header(3, "claude-code", 12)

    def test_沒讀取時不加括號(self):
        from telebrain.executor import _header

        assert _header(3, "claude-code", 0) == "#3 · claude-code 執行中"


class TestTopicTitle:
    """topic 名稱在手機上是一行清單，太長會被截掉反而看不出是哪個任務。"""

    def test_帶編號與專案(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, "web", "修 bug") == "#3-web · 修 bug"

    def test_超過上限就截斷並標示(self):
        from telebrain.executor import TOPIC_TASK_CHARS, _topic_title

        title = _topic_title(3, "web", "請幫我找出 nats publish 的生產者邏輯")
        assert title.startswith("#3-web · ")
        assert title.endswith("…")
        assert len(title.removeprefix("#3-web · ")) == TOPIC_TASK_CHARS

    def test_沒有專案時只留編號(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, None, "修 bug") == "#3 · 修 bug"

    def test_多行任務只取第一行(self):
        """換行跑進標題會讓 topic 名稱在 Telegram 上壞掉。"""
        from telebrain.executor import _topic_title

        assert "\n" not in _topic_title(3, "web", "修 bug\n細節：\n- a\n- b")

    def test_開頭空行不會變成空標題(self):
        from telebrain.executor import _topic_title

        assert _topic_title(3, "web", "\n\n  修 bug") == "#3-web · 修 bug"

    def test_空任務也還是有編號與專案(self):
        from telebrain.executor import _topic_title

        assert _topic_title(7, "web", "   ") == "#7-web"


class TestReport:
    def test_被拒絕的動作要留在報告裡(self):
        """否則你看到「完成」，其實它半路被擋下來放棄了。"""
        report = _compose_report(7, "ok", "做完了", ["[拒絕] rm -rf /"])
        assert "#7 完成" in report
        assert "rm -rf /" in report

    def test_沒有動作紀錄時不放空區塊(self):
        assert "執行過的動作" not in _compose_report(1, "ok", "嗨", [])


class TestFit:
    def test_短的原樣返回(self):
        assert _fit("hi", 100) == "hi"

    def test_超長的截到上限內(self):
        out = _fit("x" * 500, 100)
        assert len(out) <= 100
        assert "截斷" in out


class TestStore:
    def test_run_的狀態流轉(self, tmp_path):
        from telebrain.db.store import Store

        store = Store(tmp_path / "t.db")
        run_id = store.create_run(
            source="chat",
            origin_chat_id="-100",
            action_type="agent",
            payload={"task": "修 login bug"},
        )

        claimed = store.claim_next_pending()
        assert claimed is not None
        assert claimed.id == run_id
        assert claimed.payload["task"] == "修 login bug"
        assert claimed.status == "running"

        # 已經被領走，第二次要撈不到——否則多個 worker 會重複執行。
        assert store.claim_next_pending() is None

        store.finish_run(run_id, status="ok", output="done", total_tokens=123)
        assert store.claim_next_pending() is None
        store.close()

    def test_重啟時把沒跑完的收屍(self, tmp_path):
        from telebrain.db.store import Store

        store = Store(tmp_path / "t.db")
        a = store.create_run(
            source="chat", origin_chat_id="-100", action_type="agent", payload={}
        )
        store.claim_next_pending()
        b = store.create_run(
            source="schedule", origin_chat_id="-100", action_type="agent", payload={}
        )

        # ACP agent 是 telebrain 的子行程，telebrain 一死它們就沒了，
        # DB 裡卻還停在 running——不清掉會永遠卡在那個狀態。
        assert sorted(store.reset_interrupted()) == sorted([a, b])
        assert store.claim_next_pending() is None
        store.close()
