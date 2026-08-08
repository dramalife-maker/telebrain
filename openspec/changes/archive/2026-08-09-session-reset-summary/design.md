## Context

一般對話的 ACP session 逾時（`session_reset_after_hours`）或 `/reset` 後，若 resume 失敗或強制開新，大腦只會再收到 system prompt 與 briefing，談話脈絡會丟。`sessions` 表已持久化綁定（`acp_session_id`／agent／project／`system_prompt`），但沒有可覆寫的對話摘要欄位。摘要必須在關掉前向**仍活著的** ACP session 索取，並在新建底層 session（`is_new`）時注入。

## Goals / Non-Goals

**Goals:**

- 一般對話（`thread_id` 為空）在 TTL 到期關閉或 `/reset` 關閉前，嘗試產出一段可覆寫摘要並寫入 `sessions.summary`
- 新建底層 session 時，在專案／thread system prompt 與 briefing 之後注入該摘要（若非空）
- resume 成功時不注入摘要
- 摘要對使用者靜默；失敗／超時不擋關閉，也不清掉既有 summary
- 不做逐則訊息落庫

**Non-Goals:**

- 長期 memory 工具或 `/remember`（B，另 change）
- 記錄每一則使用者／agent 訊息
- task topic（非空 `thread_id`）的摘要
- process 關機／崩潰前的摘要保證
- `/agent`、`/project switch` 重建路徑的摘要（本 change 不擴到這些關閉原因）
- 改變 `session_reset_after_hours` 的語意為「只壓縮不重開」——仍會關舊開新，只是開新時帶摘要

## Decisions

### 在 `sessions` 表新增可空 `summary` 欄位，由 Store 讀寫

與既有 `system_prompt` 相同：schema 宣告 + 既有庫 `ensure_column` 補欄。`upsert_session` 寫回時保留 `recorded.summary`（除非這次剛寫入新摘要）。另提供 `set_session_summary` 專責 UPDATE，避免呼叫端為了改一個欄位重填整列。

替代方案：獨立 `memory` 表。捨棄原因：A 只需每 `(chat_id, thread_id)` 一筆可覆寫摘要，同列最淺。

### 關閉前摘要只掛在 TTL 到期與 `/reset` 兩條一般對話路徑

抽出共用步驟（概念上 `summarize_before_close`）：僅當 `thread_id` 為空且記憶體有活著的 slot 時執行——取得 session 鎖（必要時先 `cancel` 進行中 turn）、對 session `prompt` 一段固定「只產出純文字摘要、禁止呼叫 send_message」指示、用 `stream_buf`（或同等收集）取回文字、trim／長度上限後 `set_session_summary`，再 `close_slot`。TTL 路徑在 `ensure_slot` 判定 expired 後、關閉前呼叫；`/reset` 在 `reload_session` 關閉前呼叫。

替代方案：所有 `close_slot` 都摘要。捨棄原因：範圍已收斂為 TTL + `/reset`；switch 路徑語意不同。

### 新 session 注入順序：system prompts → briefing → summary

沿用 `is_new` 旗標。僅一般對話在 briefing 之後若 `recorded.summary` 非空再送一輪靜默 `prompt`（回應不轉發使用者）。resume 成功（`is_new=false`）不送。

替代方案：把摘要併進 briefing 字串。可接受但較難單獨測試與覆寫；獨立一輪與 system prompt 層一致。

### 摘要失敗採軟失敗；並排空意外的 relay

`prompt` 錯誤、超時、或空白結果：記 warn log，不更新 summary（保留舊值），繼續關閉。摘要指示須明確禁止 `send_message`；若仍寫入 MCP relay，關閉前丟棄該 `(chat_id, thread_id)` 的 pending relay，避免摘要文字被下一輪使用者訊息當成回覆。

### 摘要長度與超時用程式常數（本 change 不新增 config 欄位）

例如文字上限約 2–4KB、摘要 `prompt` 超時數十秒級。之後若要調再加 config。

## Implementation Contract

**Behavior**

- 一般對話活著的 session 因 TTL 到期被替換，或使用者在一般對話打 `/reset`：關閉前 telebrain 嘗試向該 session 索取摘要並寫入 DB；之後新開的底層 session（非成功 resume）會在開場序列末收到該摘要。
- 使用者在 Telegram **看不到**「正在摘要」類訊息；`/reset` 仍只回既有成功確認。
- task topic 的 TTL／`/reset` 行為與今日相同（不摘要、不注入 summary）。
- 不建立任何 per-message 歷史表或寫入。

**Interface / data shape**

- `sessions.summary`：可空 TEXT；每列至多一筆可覆寫摘要。
- Store：讀取 session 時帶回 `summary`；能單獨設定／清除 summary；`upsert_session` 不因無關更新而清掉既有 summary。
- 摘要指示為 telebrain 固定字串（實作常數），要求短、可續聊的進行中脈絡、禁止工具呼叫。

**Failure modes**

- 摘要 `prompt` 失敗／超時／空白 → 保留舊 `summary`（若有）、繼續關閉／重開。
- 意外 `send_message` → 丟棄該次 relay，不送到使用者。

**Acceptance criteria**

- Store／schema 單元測試：summary 寫入、覆寫、`upsert` 保留、既有 DB 補欄。
- Brain 單元測試（mock session）：TTL／`/reset` 一般對話會先 prompt 摘要再 close；新 session 注入順序含 summary；resume 成功不注入；topic 不摘要；摘要失敗仍能 close／reload。
- README「現況」更新：寫明一般對話有關閉前摘要，且仍不記錄每則訊息。

**Scope boundaries**

- In：TTL + `/reset` + `sessions.summary` + 新 session 注入（一般對話）
- Out：B 長期 memory、逐則訊息、topic 摘要、關機摘要、switch agent／project 摘要、新 config 鍵

## Risks / Trade-offs

- [摘要輪次多一次 LLM 花費與延遲] → 僅一般對話、僅 TTL／reset；設超時與長度上限
- [模型仍可能呼叫 send_message 或產出過長廢話] → 指示禁止工具；丟棄 relay；截斷寫入
- [resume 成功時舊摘要可能過期但仍留在 DB] → 可接受；下次真正開新才注入；之後成功摘要會覆寫
- [TTL 以 `opened_at` 計，非最後活動時間] → 既有行為，本 change 不改；摘要掛在既有到期路徑即可

## Migration Plan

- 啟動時 `ensure_column(..., "summary", "TEXT")`；舊列為 NULL，行為等同今日
- 回滾：忽略 `summary` 欄位即可，不影響 ACP／權限

## Open Questions

- （無）討論已收斂：先做 A、不做 4、B 另案；觸發為 TTL + `/reset`；僅一般對話；靜默軟失敗
