"""schedules 表結構與 sessions 存在性。"""

from pathlib import Path

import pytest

from telebrain.db.store import SCHEMA_PATH, Store

EXPECTED_SCHEDULE_COLUMNS = {
    "id",
    "title",
    "kind",
    "prompt",
    "cron",
    "is_recurring",
    "next_run",
    "status",
    "chat_id",
    "message_thread_id",
    "sphere",
    "project_id",
    "agent_type",
    "agent_model",
    "created_at",
}


@pytest.fixture
def store(tmp_path: Path):
    s = Store(tmp_path / "schema.db")
    yield s
    s.close()


def test_schema_sql_loads_without_error(store: Store):
    assert store._con.execute("SELECT 1").fetchone()[0] == 1


def test_schedules_columns_match_redesign(store: Store):
    cols = {
        row["name"]
        for row in store._con.execute("PRAGMA table_info(schedules)").fetchall()
    }
    assert cols == EXPECTED_SCHEDULE_COLUMNS


def test_sessions_table_exists_and_runs_absent(store: Store):
    names = {
        row["name"]
        for row in store._con.execute(
            "SELECT name FROM sqlite_master WHERE type='table'"
        ).fetchall()
    }
    assert "sessions" in names
    assert "runs" not in names


def test_due_index_used_for_active_next_run(store: Store):
    plan = store._con.execute(
        "EXPLAIN QUERY PLAN SELECT * FROM schedules"
        " WHERE status = 'active' AND next_run IS NOT NULL"
    ).fetchall()
    detail = " ".join(row["detail"] for row in plan)
    assert "idx_schedules_due" in detail


def test_schema_path_exists():
    assert SCHEMA_PATH.is_file()
