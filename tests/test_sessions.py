"""SessionRegistry：同一 key 重用、不同 key 開新。"""

from __future__ import annotations

import pytest

from telebrain.sessions import SessionRegistry


class FakeSession:
    def __init__(self, session_id: str) -> None:
        self.session_id = session_id
        self.closed = False

    async def close(self) -> None:
        self.closed = True


@pytest.mark.asyncio
async def test_same_key_reuses_slot():
    reg = SessionRegistry()
    s1 = FakeSession("a")
    slot1 = await reg.put("c1", None, s1)
    assert reg.get("c1", None) is slot1
    assert reg.get("c1", None).session is s1


@pytest.mark.asyncio
async def test_different_keys_are_independent():
    reg = SessionRegistry()
    await reg.put("c1", None, FakeSession("a"))
    await reg.put("c1", "t9", FakeSession("b"))
    await reg.put("c2", None, FakeSession("c"))
    assert reg.get("c1", None).session.session_id == "a"
    assert reg.get("c1", "t9").session.session_id == "b"
    assert reg.get("c2", None).session.session_id == "c"
    assert len(reg) == 3


@pytest.mark.asyncio
async def test_fresh_registry_has_no_prior_sessions():
    """新登記表實例（模擬重啟）不含舊 key。"""
    old = SessionRegistry()
    await old.put("c1", None, FakeSession("old"))
    fresh = SessionRegistry()
    assert fresh.get("c1", None) is None
    assert len(fresh) == 0


@pytest.mark.asyncio
async def test_remove_clears_key():
    reg = SessionRegistry()
    await reg.put("c1", "t1", FakeSession("x"))
    removed = await reg.remove("c1", "t1")
    assert removed is not None
    assert reg.get("c1", "t1") is None
