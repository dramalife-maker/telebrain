"""sessions 表取代 runs：schema 內省與 store CRUD。"""

from __future__ import annotations

import sqlite3

import pytest

from telebrain.db.store import Store


@pytest.fixture
def store(tmp_path):
    s = Store(tmp_path / "t.db")
    yield s
    s.close()


class TestSessionsSchema:
    def test_sessions_表存在且_runs_不存在(self, store):
        tables = {
            r[0]
            for r in store._con.execute(
                "SELECT name FROM sqlite_master WHERE type='table'"
            )
        }
        assert "sessions" in tables
        assert "runs" not in tables

    def test_sessions_欄位齊全(self, store):
        cols = {
            r[1]
            for r in store._con.execute("PRAGMA table_info(sessions)")
        }
        assert cols >= {
            "chat_id",
            "thread_id",
            "acp_session_id",
            "agent",
            "project_id",
            "updated_at",
        }


class TestSessionStore:
    def test_upsert_get_delete(self, store):
        store.upsert_session(
            chat_id="-100",
            thread_id="t1",
            acp_session_id="s1",
            agent="claude-code",
            project_id=None,
        )
        row = store.get_session("-100", "t1")
        assert row is not None
        assert row.acp_session_id == "s1"
        assert row.agent == "claude-code"

        store.upsert_session(
            chat_id="-100",
            thread_id="t1",
            acp_session_id="s2",
            agent="claude-code",
            project_id=None,
        )
        assert store.get_session("-100", "t1").acp_session_id == "s2"

        store.delete_session("-100", "t1")
        assert store.get_session("-100", "t1") is None

    def test_一般對話_thread_null_同_chat_只留一筆(self, store):
        store.upsert_session(
            chat_id="-100",
            thread_id=None,
            acp_session_id="old",
            agent="claude-code",
            project_id=None,
        )
        store.upsert_session(
            chat_id="-100",
            thread_id=None,
            acp_session_id="new",
            agent="claude-code",
            project_id=None,
        )
        rows = store._con.execute(
            "SELECT acp_session_id FROM sessions"
            " WHERE chat_id = ? AND thread_id IS NULL",
            ("-100",),
        ).fetchall()
        assert len(rows) == 1
        assert rows[0]["acp_session_id"] == "new"

    def test_不同_thread_互不覆蓋(self, store):
        store.upsert_session(
            "-100", None, "g", "claude-code", None
        )
        store.upsert_session(
            "-100", "t9", "w", "claude-code", None
        )
        assert store.get_session("-100", None).acp_session_id == "g"
        assert store.get_session("-100", "t9").acp_session_id == "w"
