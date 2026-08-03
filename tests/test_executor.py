"""Executor 的分類與 Store 的狀態流轉。

未知 tool kind 保守歸類為 WRITE。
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
        """未知 kind → WRITE。"""
        assert classify(kind) is Action.WRITE

    def test_未知種類在唯讀專案會被擋下(self):
        """未知 kind 在 writable=False 下為 DENY。"""
        decision = decide(
            Context(
                action=classify("brand_new_tool"),
                trigger=Trigger.CHAT,
                writable=False,
            )
        )
        assert decision is Decision.DENY


class TestWorkerHasNoMcp:
    """工人 open_session 不帶 mcp_servers。"""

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
        """kind=other → WRITE。"""
        assert classify("other") is Action.WRITE


class TestTranscriptFilter:
    """READ 類動作不進進度內文。"""

    @pytest.mark.parametrize("kind", ["read", "search", "fetch", "think"])
    def test_無副作用的動作被歸類成_read(self, kind):
        assert classify(kind) is Action.READ

    @pytest.mark.parametrize("kind", ["execute", "edit", "delete", "未知"])
    def test_有副作用的都留著(self, kind):
        assert classify(kind) is not Action.READ

    def test_有讀取時標題列要顯示次數(self):
        """reads > 0 時標題含讀取次數。"""
        from telebrain.executor import _header

        assert "讀取 12 次" in _header(3, "claude-code", 12)

    def test_沒讀取時不加括號(self):
        from telebrain.executor import _header

        assert _header(3, "claude-code", 0) == "#3 · claude-code 執行中"


class TestTopicTitle:
    """topic 名稱格式與截斷。"""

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
        """任務多行時標題不含換行。"""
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
        """報告含 audit 條目。"""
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

        # claim 為原子；同一筆不會被領兩次。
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

        # reset_interrupted：running / pending → interrupted。
        assert sorted(store.reset_interrupted()) == sorted([a, b])
        assert store.claim_next_pending() is None
        store.close()
