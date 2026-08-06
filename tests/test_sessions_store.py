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
            "system_prompt",
        }


class TestSystemPromptColumn:
    def test_session_未設定時_system_prompt_為_none(self, store):
        store.upsert_session(
            chat_id="-100",
            thread_id="t1",
            acp_session_id="s1",
            agent="claude-code",
            project_id=None,
        )
        row = store.get_session("-100", "t1")
        assert row is not None
        assert row.system_prompt is None

    def test_session_可讀回寫入的_system_prompt(self, store):
        store.upsert_session(
            chat_id="-100",
            thread_id="t1",
            acp_session_id="s1",
            agent="claude-code",
            project_id=None,
        )
        store._con.execute(
            "UPDATE sessions SET system_prompt = ? WHERE chat_id = ? AND thread_id = ?",
            ("先看 CHANGELOG", "-100", "t1"),
        )
        assert store.get_session("-100", "t1").system_prompt == "先看 CHANGELOG"

    def test_project_未設定時_system_prompt_為_none(self, store, tmp_path):
        path = tmp_path / "p"
        path.mkdir()
        store._con.execute(
            "INSERT INTO projects (name, path, writable, description)"
            " VALUES ('crm', ?, 0, '')",
            (str(path),),
        )
        proj = store.find_project("crm")
        assert proj is not None
        assert proj.system_prompt is None

    def test_project_可讀回寫入的_system_prompt(self, store, tmp_path):
        path = tmp_path / "p"
        path.mkdir()
        store._con.execute(
            "INSERT INTO projects (name, path, writable, description, system_prompt)"
            " VALUES ('crm', ?, 0, '', ?)",
            (str(path), "這個專案是 CRM 工具"),
        )
        assert store.get_project(store.find_project("crm").id).system_prompt == (
            "這個專案是 CRM 工具"
        )

    def test_既有庫無欄位時連接後可遷移並讀_none(self, tmp_path):
        """舊 schema 無 system_prompt 時，開 Store 後欄位存在且讀回 None。"""
        db = tmp_path / "legacy.db"
        con = sqlite3.connect(db)
        con.executescript(
            """
            CREATE TABLE projects (
                id INTEGER PRIMARY KEY,
                name TEXT NOT NULL UNIQUE,
                path TEXT NOT NULL,
                aliases TEXT NOT NULL DEFAULT '[]',
                writable INTEGER NOT NULL DEFAULT 0,
                description TEXT NOT NULL DEFAULT '',
                enabled INTEGER NOT NULL DEFAULT 1,
                created_at TEXT NOT NULL DEFAULT (datetime('now'))
            );
            CREATE TABLE sessions (
                chat_id TEXT NOT NULL,
                thread_id TEXT,
                acp_session_id TEXT NOT NULL,
                agent TEXT NOT NULL,
                project_id INTEGER,
                updated_at TEXT NOT NULL DEFAULT (datetime('now')),
                PRIMARY KEY (chat_id, thread_id)
            );
            INSERT INTO projects (name, path) VALUES ('old', '/tmp/old');
            INSERT INTO sessions (chat_id, thread_id, acp_session_id, agent)
            VALUES ('-100', 't1', 's1', 'claude-code');
            """
        )
        con.close()

        store = Store(db)
        try:
            cols_p = {
                r[1] for r in store._con.execute("PRAGMA table_info(projects)")
            }
            cols_s = {
                r[1] for r in store._con.execute("PRAGMA table_info(sessions)")
            }
            assert "system_prompt" in cols_p
            assert "system_prompt" in cols_s
            assert store.find_project("old").system_prompt is None
            assert store.get_session("-100", "t1").system_prompt is None
        finally:
            store.close()


class TestSetSessionSystemPrompt:
    def test_寫入與清除(self, store):
        store.upsert_session(
            chat_id="-100",
            thread_id="t1",
            acp_session_id="s1",
            agent="claude-code",
            project_id=None,
        )
        store.set_session_system_prompt("-100", "t1", "這次先不要動 migration")
        row = store.get_session("-100", "t1")
        assert row.system_prompt == "這次先不要動 migration"
        assert row.acp_session_id == "s1"
        assert row.agent == "claude-code"
        assert row.project_id is None

        store.set_session_system_prompt("-100", "t1", "")
        assert store.get_session("-100", "t1").system_prompt is None
        assert store.get_session("-100", "t1").acp_session_id == "s1"

    def test_none_也清除且不動其他欄位(self, store, tmp_path):
        path = tmp_path / "p"
        path.mkdir()
        store._con.execute(
            "INSERT INTO projects (name, path) VALUES ('crm', ?)",
            (str(path),),
        )
        pid = store.find_project("crm").id
        store.upsert_session("-100", "t1", "s1", "cursor", pid)
        store.set_session_system_prompt("-100", "t1", "A")
        store.set_session_system_prompt("-100", "t1", None)
        row = store.get_session("-100", "t1")
        assert row.system_prompt is None
        assert row.acp_session_id == "s1"
        assert row.agent == "cursor"
        assert row.project_id == pid

    def test_upsert_保留既有_system_prompt(self, store):
        store.upsert_session("-100", "t1", "s1", "claude-code", None)
        store.set_session_system_prompt("-100", "t1", "keep-me")
        store.upsert_session(
            "-100",
            "t1",
            "s2",
            "claude-code",
            None,
            system_prompt=store.get_session("-100", "t1").system_prompt,
        )
        assert store.get_session("-100", "t1").system_prompt == "keep-me"
        assert store.get_session("-100", "t1").acp_session_id == "s2"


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
