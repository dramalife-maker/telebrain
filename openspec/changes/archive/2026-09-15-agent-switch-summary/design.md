## Context

`Brain::summarize_before_close` 已能向活著的 ACP session 要延續摘要、寫入 `sessions.summary`、丟棄意外 relay；`Brain::inject_summary` 會把非空摘要靜默 prompt 進新 session。兩者目前都只服務主對話（`is_main_chat`），且關閉前摘要只掛在 TTL 到期與 `/reset`。

`Brain::switch_agent` 驗證名稱後 cancel、直接 `close_slot`、再開新 ACP。主對話重建後會 briefing／記憶／inject 舊的 `sessions.summary`（若有），但不會先向即將關掉的 session 要新摘要。topic 完全不摘要也不注入。`/agent` 原本被 `session-reset-summary` 列為 Non-Goal。

## Goals / Non-Goals

**Goals:**

- 成功的 `/agent` 在關舊 session 前嘗試關閉前摘要；主對話與 topic 都寫入該 key 的 `sessions.summary`
- 新 session 注入該摘要（topic 在系統 prompt 之後；主對話維持系統 prompt → briefing → 長期記憶 → summary）
- 沿用既有摘要指示、長度上限、超時、靜默與軟失敗
- TTL 與 `/reset` 的 topic 行為不變（仍不摘要）

**Non-Goals:**

- `/project switch` 重建路徑的摘要
- topic 的 TTL 或 `/reset` 摘要／注入
- 新 config 鍵、改 `SUMMARY_TIMEOUT`／`SUMMARY_MAX_CHARS`
- 逐則訊息落庫或長期 memory
- 改變非法 `/agent` 名稱的既有拒絕行為

## Decisions

### 關閉前摘要 helper 拿掉主對話閘，由呼叫端決定

`summarize_before_close` 不再內部 `return` 於 `!is_main_chat`。TTL 路徑（`ensure_slot` 到期）與 `reload_session` 在呼叫前自行檢查 `is_main_chat`。`switch_agent` 驗證 agent 成功且記憶體有活 slot 時無條件呼叫。

備選：幫 helper 加 `force` 布林。否決——閘的語意屬於觸發路徑，不是摘要步驟本身。

### switch_agent 在 close 前摘要、close 後再讀 recorded

成功驗證後順序固定為：必要時 cancel 進行中 turn → `summarize_before_close` → `close_slot` → `get_session`（此時 `summary` 已是剛寫入值）→ `open_session` → `upsert_session` → `send_system_prompts` → 主對話才 briefing 與 `inject_memories` → 任何 key 都 `inject_summary`。

`inject_summary` 本身已在空摘要時 no-op。沒有活 slot 時摘要步驟 no-op，仍開新 session；若 DB 已有非空 `summary` 仍注入。

備選：關完才摘要。否決——關掉後 ACP session 已死，要不到進行中脈絡。

### 切 agent 後任何 key 都注入 summary

`switch_agent` 把 `inject_summary` 移出 `is_main_chat` 區塊。`ensure_slot` 的新建路徑維持只對主對話注入——topic 只在交接時需要把摘要交給新 backend，TTL／`/reset` 不因此開始注入 topic。

主對話注入順序不變：系統 prompt → briefing → 長期記憶 → summary。topic：系統 prompt → summary。

### 失敗政策沿用既有軟失敗

摘要 prompt 失敗、超時、空白：保留舊 `sessions.summary`、繼續切換；不另送摘要錯誤。意外 `send_message`／`send_file` relay 仍丟棄。非法名稱在摘要之前就拒絕，活 session 不動。

## Implementation Contract

**Behavior**

- 使用者在主對話或 topic 打成功的 `/agent <name>`：若該 key 有活 session，先靜默摘要再重建；新 agent 收到延續摘要（若非空）。
- 使用者只看到既有成功句（已切換到 agent … 並重建 session）；看不到「正在摘要」。
- 摘要失敗仍切換成功。
- `/project switch`、topic 的 TTL／`/reset` 與今日相同。

**Interface / data shape**

- 沿用 `sessions.summary`、`SUMMARY_PROMPT`、`SUMMARY_INJECT_PREFIX`、`set_session_summary`。
- `Brain::switch_agent(chat_id, thread_id, agent_name)` 回傳字串不變。
- `summarize_before_close(chat_id, thread_id)` 可對非主對話 key 執行；TTL／`/reset` 呼叫端負責主對話閘。

**Failure modes**

- 摘要失敗／超時／空白 → 舊 summary 不動、切換繼續。
- 無活 slot → 不跑摘要 turn，仍開新 session；有舊 summary 則注入。
- 非法／停用 agent → 不摘要、不關 session。
- 意外 relay → 丟棄，不當作使用者回覆。

**Acceptance criteria**

- Brain mock-session 測試：topic `/agent` 先出現 `[telebrain-session-summary]` 再注入 `SUMMARY_INJECT_PREFIX`；`sessions.summary` 為新摘要；成功回覆不依賴摘要成敗。
- 主對話 `/agent`：摘要在 close 前；注入在 briefing／記憶之後。
- topic 的 `/reset` 或 TTL 仍不出現摘要 prompt。
- 摘要失敗仍切換且舊 summary 保留。
- 非法 `/agent` 名稱不出現摘要 prompt。
- 既有 TTL／`/reset` 主對話摘要測試維持綠燈。

**Scope boundaries**

- In：`switch_agent` 摘要與注入；`summarize_before_close` 閘改由呼叫端負責；README 補一句 `/agent` 會先摘要。
- Out：`switch_project`、topic TTL／`/reset`、新設定欄位。

## Risks / Trade-offs

- [摘要最多等約 45 秒] → 沿用既有 `SUMMARY_TIMEOUT`；失敗不擋切換。僅成功 `/agent` 且有活 slot 才跑。
- [topic 寫入的 summary 之後被 TTL／reset 忽略] → 刻意：那些路徑不是交接。下次 `/agent` 會再摘要或注入殘留值。
- [upsert 清掉剛寫的 summary] → 既有契約：`upsert_session` 保留 `sessions.summary`。測試斷言切換後 summary 仍在。

## Migration Plan

- 無需 schema 或設定遷移；舊 topic 列 `summary` 為 NULL，行為等同今日直到第一次成功摘要。
- 回滾：還原 `switch_agent` 與 `summarize_before_close` 呼叫閘即可。

## Open Questions

（無）討論已收斂：topic 要交接摘要；`/project switch` 不納入。
