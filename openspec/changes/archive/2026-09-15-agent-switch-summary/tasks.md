<!--
Each task description MUST state behavior/contract + verification target.
File paths are locator context only.
-->

## 1. 失敗測試（TDD）

- [x] 1.1 先寫失敗測試：topic 有活 session 時成功 `/agent` 會先對舊 session 送 `[telebrain-session-summary]`，非空結果寫入該 key 的 `sessions.summary`，新 session 在系統 prompt 之後收到 `SUMMARY_INJECT_PREFIX`，且沒有 briefing／長期記憶 prompt（Successful /agent summarizes the live session then injects the stored summary；Agent switch summarizes any live session key before close；Agent-switch rebuilt sessions receive the stored summary；decision「切 agent 後任何 key 都注入 summary」）。測試夾具須在 `agents` 表插入 enabled 列，因為 `switch_agent` 經 `load_enabled_agent` 驗證。驗證：`cargo test` 內對應 Brain mock-session 測試先紅。
- [x] 1.2 先寫失敗測試：主對話成功 `/agent` 在 close 前摘要；注入發生在 briefing 與長期記憶之後；`get_session` 讀到的是剛寫入的摘要而非切換前舊值（decision「switch_agent 在 close 前摘要、close 後再讀 recorded」）。驗證：注入順序 mock 測試先紅。
- [x] 1.3 先寫失敗測試：摘要失敗／超時／空白時 `/agent` 仍切換成功且舊 `sessions.summary` 不變（Summary failures do not block close or clear prior summary；decision「失敗政策沿用既有軟失敗」）；非法 `/agent` 名稱不跑摘要 turn、活 session 仍開（Invalid or missing /agent name is rejected without mutating the session）；無活 slot 時 `/agent` 不跑摘要 turn 但仍切換，既有非空 summary 仍注入；topic 的 `/reset` 與 TTL 仍不出現 `[telebrain-session-summary]`。驗證：上述測試先紅。

## 2. 實作

- [x] 2.1 實作「關閉前摘要 helper 拿掉主對話閘，由呼叫端決定」：`summarize_before_close` 不再因非主對話直接 return；`ensure_slot` TTL 路徑與 `reload_session` 在呼叫前檢查 `is_main_chat`。驗證：既有主對話 TTL／`/reset` 摘要測試與 1.3 的 topic TTL／`/reset` 不摘要測試轉綠。
- [x] 2.2 實作 `switch_agent`：驗證成功後 cancel（若需要）→ `summarize_before_close` → `close_slot` → `get_session` → 開新 session → 系統 prompt → 主對話 briefing／記憶 → 任何 key `inject_summary`。驗證：1.1、1.2、1.3 轉綠；`cargo test --lib brain` 通過。

## 3. 文件

- [x] 3.1 README 在 slash／`/reset` 附近補一句：成功的 `/agent` 會先向舊 session 要延續摘要再重建，主對話與 topic 皆然；失敗仍切換。驗證：人工對照該段與 design Non-Goals（不含 `/project switch`、不含 topic TTL／`/reset` 摘要）。
