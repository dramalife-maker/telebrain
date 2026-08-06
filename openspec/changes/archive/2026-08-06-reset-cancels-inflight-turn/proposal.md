## Why

`/reset`（`Brain.reload_session()`，`brain.py:170-181`）關閉舊 session 時，透過 `SessionRegistry.remove()`（`sessions.py:42-47`）直接把 slot 從登記表拿掉、呼叫 `session.close()`，完全不檢查、也不等待該 slot 的 `lock`（代表「這條 session 目前是否正在處理一輪 `prompt()`」）。如果使用者在 agent 還沒回完這一輪時就送出 `/reset`，底層 ACP 連線會在那個進行中的 `prompt()` 呼叫還沒完成時被硬關掉；那個舊呼叫之後拋出的例外會被 `Brain.handle()` 的 `except Exception` 接住，過一陣子送出一則「大腦出錯：...」，插在使用者已經看到「大腦 session 已重載」之後、新對話已經開始的中間，造成困惑——使用者搞不清楚這則錯誤是新對話的還是舊的殘留。

## Problem

`/reset` 在對應 session 忙碌（正在處理一輪 `prompt()`）時執行，會把底層連線關在該次呼叫的中途，導致：
1. 舊呼叫之後才拋出的例外／錯誤訊息，時間點錯亂地出現在新 session 已經開始之後。
2. 沒有正常機會讓 agent 知道這輪被中止（連線是被動關閉，不是正常的取消流程）。

## Root Cause

`SessionRegistry.remove()`（`sessions.py:42-47`）與 `Brain._close_slot()`（`brain.py:272-277`）在移除／關閉一個 slot 前，不檢查該 slot 的 `lock.locked()`，也不呼叫 `AgentSession.cancel()` 先讓進行中的 `prompt()` 有機會正常結束。既有的 `Brain.handle()` 逾時路徑（`brain.py:139-145`）已經示範了正確作法——`asyncio.wait_for` 逾時後呼叫 `session.cancel()`——但 `reload_session()` 沒有比照辦理。

## Proposed Solution

`Brain.reload_session()` 在關閉 slot 前，先確認該 slot 是否忙碌（`slot.lock.locked()`）：
- 忙碌：呼叫 `await slot.session.cancel()`（沿用 `agents/acp.py:191-193` 既有的 ACP cancel 語意，讓底層 agent 正常中止目前這輪，`self._conn.prompt(...)` 會回傳而不是被硬中斷），接著 `async with slot.lock:` 等待進行中的 `handle()` 呼叫真正釋放鎖（此時它會拿到一個空的／被取消的回覆，走既有的 `_take_reply()` fallback 邏輯正常收尾），再繼續原本的關閉／刪除／重開流程。
- 不忙碌：行為不變，直接關閉／重開。

## Non-Goals

- 不改變 `handle()` 本身處理逾時（`asyncio.TimeoutError`）的既有邏輯，只補上 `/reset` 這條路徑沒有比照辦理的部分。
- 不改變「被取消的那一輪最終顯示什麼內容給使用者」的既有 fallback 文案（`NO_REPLY_FALLBACK`／`_take_reply()`），沿用現有行為，不特別為「因為 reset 被取消」加一個新的專屬訊息。
- 不處理其他可能同時發生的併發情境（例如兩個使用者同時對同一個 thread 送指令）；只處理「`/reset` 打斷同一個 slot 正在跑的那一輪」這個具體情境。

## Success Criteria

- 使用者在某個 `(chat_id, thread_id)` 的 session 正在處理一輪 `prompt()` 時送出 `/reset`：該輪呼叫透過 `cancel()` 正常結束（`slot.lock` 被釋放），沒有殘留的「大腦出錯」訊息在新 session 開始後才出現。
- `/reset` 在對應 session 不忙碌時的既有行為（成功重載、無 session 時直接開新的等）維持不變。

## Capabilities

### New Capabilities

(none)

### Modified Capabilities

- `brain-session-reload`: `/reset` 在目標 session 正忙碌時，先取消該進行中的一輪再關閉重開，而不是直接關閉底層連線。

## Impact

- Affected code:
  - Modified: `src/telebrain/brain.py`（`reload_session()`／`_close_slot()`）
